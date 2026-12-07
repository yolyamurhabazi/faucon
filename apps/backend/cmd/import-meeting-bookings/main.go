package main

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"lms.local/platform/internal/platform/config"
)

func main() {
	runID := flag.String("run", "", "loaded or reconciled source run UUID")
	strict := flag.Bool("strict-counts", true, "fail when source and target row counts differ")
	flag.Parse()

	cfg := config.Load()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	pool, err := pgxpool.New(ctx, cfg.PostgresURL)
	if err != nil {
		logger.Error("open PostgreSQL", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	selected, generatedAt, err := resolveRun(ctx, pool, strings.TrimSpace(*runID))
	if err != nil {
		logger.Error("resolve migration run", "error", err)
		os.Exit(1)
	}
	count, err := importMeetingBookings(ctx, pool, selected, generatedAt, cfg.OrderDataEncryptionKey, *strict)
	if err != nil {
		logger.Error("import meeting bookings", "run_id", selected, "error", err)
		os.Exit(1)
	}
	logger.Info("meeting bookings imported", "run_id", selected, "bookings", count)
}

func resolveRun(ctx context.Context, pool *pgxpool.Pool, requested string) (string, time.Time, error) {
	query := `SELECT run.id::text,run.generated_at FROM migration.runs run WHERE run.status IN ('loaded','reconciled') AND EXISTS(SELECT 1 FROM migration.active_source_rows row WHERE row.run_id=run.id)`
	arguments := []any{}
	if requested != "" {
		query += ` AND run.id=$1::uuid`
		arguments = append(arguments, requested)
	}
	query += ` ORDER BY run.started_at DESC LIMIT 1`
	var id string
	var generatedAt time.Time
	if err := pool.QueryRow(ctx, query, arguments...).Scan(&id, &generatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", time.Time{}, errors.New("no loaded or reconciled source run is available")
		}
		return "", time.Time{}, err
	}
	return id, generatedAt, nil
}

func importMeetingBookings(ctx context.Context, pool *pgxpool.Pool, runID string, generatedAt time.Time, encryptionKey string, strict bool) (int, error) {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('learning-meeting-bookings-import')); SET LOCAL TIME ZONE 'UTC'`); err != nil {
		return 0, err
	}

	var currency string
	if err = tx.QueryRow(ctx, `SELECT COALESCE((SELECT upper(((payload->>'value')::jsonb->>'currency')) FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='setting_translations' AND payload->>'setting_id'='2' ORDER BY (payload->>'locale'='en') DESC LIMIT 1),'USD')`, runID).Scan(&currency); err != nil {
		return 0, fmt.Errorf("resolve source currency: %w", err)
	}
	factor, ok := sourceCurrencyFactor(currency)
	if !ok {
		return 0, fmt.Errorf("legacy currency %s has no reviewed minor-unit mapping", currency)
	}
	if err = validateSourceBookings(ctx, tx, runID); err != nil {
		return 0, err
	}

	if _, err = tx.Exec(ctx, `
INSERT INTO learning.meeting_bookings(
	id,legacy_id,meeting_time_id,learner_id,sale_id,booking_date,starts_at,ends_at,currency,paid_amount_minor,
	meeting_type,participant_count,discount_percent,description,status,locked_at,reserved_at,created_at,updated_at,finished_at)
SELECT md5('learning-meeting-booking:'||(source.payload->>'id'))::uuid,(source.payload->>'id')::bigint,slot.id,learner.id,sale.id,
	to_date(source.payload->>'day','YYYY-MM-DD'),to_timestamp((source.payload->>'start_at')::double precision),
	to_timestamp((source.payload->>'end_at')::double precision),$3,
	round(COALESCE(NULLIF(source.payload->>'paid_amount','')::numeric,0)*$4)::bigint,
	COALESCE(NULLIF(source.payload->>'meeting_type',''),'online'),COALESCE(NULLIF(source.payload->>'student_count','')::integer,1),
	NULLIF(source.payload->>'discount','')::integer,NULLIF(source.payload->>'description',''),source.payload->>'status',
	CASE WHEN NULLIF(source.payload->>'locked_at','') IS NULL THEN NULL ELSE to_timestamp((source.payload->>'locked_at')::double precision) END,
	CASE WHEN NULLIF(source.payload->>'reserved_at','') IS NULL THEN NULL ELSE to_timestamp((source.payload->>'reserved_at')::double precision) END,
	COALESCE(to_timestamp(NULLIF(source.payload->>'created_at','')::double precision),$2::timestamptz),CURRENT_TIMESTAMP,
	CASE WHEN source.payload->>'status'='finished' THEN COALESCE(to_timestamp(NULLIF(source.payload->>'updated_at','')::double precision),CURRENT_TIMESTAMP) ELSE NULL END
FROM migration.active_source_rows source
JOIN learning.instructor_meeting_times slot ON slot.legacy_id=(source.payload->>'meeting_time_id')::bigint
JOIN identity.accounts learner ON learner.legacy_id=(source.payload->>'user_id')::bigint
LEFT JOIN commerce.sales sale ON NULLIF(source.payload->>'sale_id','') IS NOT NULL AND sale.legacy_id=(source.payload->>'sale_id')::bigint
WHERE source.run_id=$1::uuid AND source.table_name='reserve_meetings'
ON CONFLICT(legacy_id) DO UPDATE SET meeting_time_id=EXCLUDED.meeting_time_id,learner_id=EXCLUDED.learner_id,sale_id=EXCLUDED.sale_id,
	booking_date=EXCLUDED.booking_date,starts_at=EXCLUDED.starts_at,ends_at=EXCLUDED.ends_at,currency=EXCLUDED.currency,
	paid_amount_minor=EXCLUDED.paid_amount_minor,meeting_type=EXCLUDED.meeting_type,participant_count=EXCLUDED.participant_count,
	discount_percent=EXCLUDED.discount_percent,description=EXCLUDED.description,status=EXCLUDED.status,locked_at=EXCLUDED.locked_at,
	reserved_at=EXCLUDED.reserved_at,created_at=EXCLUDED.created_at,finished_at=EXCLUDED.finished_at,updated_at=CURRENT_TIMESTAMP`, runID, generatedAt, currency, factor); err != nil {
		return 0, fmt.Errorf("import legacy meeting bookings: %w", err)
	}

	if err = protectAccessDetails(ctx, tx, runID, encryptionKey); err != nil {
		return 0, err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM learning.meeting_bookings target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='reserve_meetings' AND (source.payload->>'id')::bigint=target.legacy_id)`, runID); err != nil {
		return 0, fmt.Errorf("delete stale meeting bookings: %w", err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO migration.id_map(run_id,domain,source_table,source_key,target_schema,target_table,target_id)
SELECT $1::uuid,'learning','reserve_meetings',legacy_id::text,'learning','meeting_bookings',id FROM learning.meeting_bookings WHERE legacy_id IS NOT NULL
ON CONFLICT(run_id,source_table,source_key) DO UPDATE SET target_schema=EXCLUDED.target_schema,target_table=EXCLUDED.target_table,target_id=EXCLUDED.target_id`, runID); err != nil {
		return 0, err
	}

	var expected, actual int
	if err = tx.QueryRow(ctx, `SELECT
		(SELECT count(*)::int FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='reserve_meetings'),
		(SELECT count(*)::int FROM learning.meeting_bookings WHERE legacy_id IS NOT NULL)`, runID).Scan(&expected, &actual); err != nil {
		return 0, err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM migration.reconciliation_results WHERE run_id=$1::uuid AND domain='learning' AND check_name='legacy_meeting_bookings_count'`, runID); err != nil {
		return 0, err
	}
	passed := expected == actual
	if _, err = tx.Exec(ctx, `INSERT INTO migration.reconciliation_results(run_id,domain,check_name,source_table,target_table,expected_value,actual_value,passed,details)
		VALUES($1::uuid,'learning','legacy_meeting_bookings_count','reserve_meetings','learning.meeting_bookings',jsonb_build_object('rows',$2::int),jsonb_build_object('rows',$3::int),$4,jsonb_build_object('currency',$5::text,'minor_factor',$6::bigint,'access_details','aes-gcm'))`, runID, expected, actual, passed, currency, factor); err != nil {
		return 0, err
	}
	if strict && !passed {
		return 0, fmt.Errorf("meeting booking reconciliation mismatch: source=%d target=%d", expected, actual)
	}
	if err = tx.Commit(ctx); err != nil {
		return 0, err
	}
	return actual, nil
}

func validateSourceBookings(ctx context.Context, tx pgx.Tx, runID string) error {
	rows, err := tx.Query(ctx, `SELECT payload->>'day' FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='reserve_meetings'`, runID)
	if err != nil {
		return fmt.Errorf("read legacy booking dates: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var day string
		if err = rows.Scan(&day); err != nil {
			return err
		}
		if _, err = time.Parse("2006-01-02", day); err != nil {
			return fmt.Errorf("legacy meeting booking has invalid day %q", day)
		}
	}
	if err = rows.Err(); err != nil {
		return err
	}

	var invalid int
	if err = tx.QueryRow(ctx, `SELECT count(*)::int FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='reserve_meetings' AND (
		COALESCE(NULLIF(source.payload->>'paid_amount','')::numeric,0)<0 OR
		(NULLIF(source.payload->>'discount','') IS NOT NULL AND (source.payload->>'discount')::integer NOT BETWEEN 0 AND 100) OR
		COALESCE(NULLIF(source.payload->>'student_count','')::integer,1)<1 OR
		COALESCE(NULLIF(source.payload->>'meeting_type',''),'online') NOT IN ('in_person','online') OR
		source.payload->>'status' NOT IN ('pending','open','finished','canceled') OR
		NULLIF(source.payload->>'start_at','') IS NULL OR NULLIF(source.payload->>'end_at','') IS NULL OR
		(source.payload->>'start_at')::double precision >= (source.payload->>'end_at')::double precision
	)`, runID).Scan(&invalid); err != nil {
		return fmt.Errorf("validate legacy meeting bookings: %w", err)
	}
	if invalid != 0 {
		return fmt.Errorf("%d legacy meeting bookings contain invalid amounts, ranges, types or statuses", invalid)
	}

	var orphaned int
	if err = tx.QueryRow(ctx, `SELECT count(*)::int FROM migration.active_source_rows source
		LEFT JOIN learning.instructor_meeting_times slot ON slot.legacy_id=(source.payload->>'meeting_time_id')::bigint
		LEFT JOIN identity.accounts learner ON learner.legacy_id=(source.payload->>'user_id')::bigint
		LEFT JOIN commerce.sales sale ON NULLIF(source.payload->>'sale_id','') IS NOT NULL AND sale.legacy_id=(source.payload->>'sale_id')::bigint
		WHERE source.run_id=$1::uuid AND source.table_name='reserve_meetings'
		AND (slot.id IS NULL OR learner.id IS NULL OR (NULLIF(source.payload->>'sale_id','') IS NOT NULL AND sale.id IS NULL))`, runID).Scan(&orphaned); err != nil {
		return fmt.Errorf("validate booking relationships: %w", err)
	}
	if orphaned != 0 {
		return fmt.Errorf("%d legacy meeting bookings reference a missing slot, learner or sale", orphaned)
	}

	var duplicateSlots int
	if err = tx.QueryRow(ctx, `SELECT count(*)::int FROM (
		SELECT source.payload->>'meeting_time_id',source.payload->>'day'
		FROM migration.active_source_rows source
		WHERE source.run_id=$1::uuid AND source.table_name='reserve_meetings' AND source.payload->>'status' IN ('pending','open')
		GROUP BY source.payload->>'meeting_time_id',source.payload->>'day' HAVING count(*)>1
	) duplicate`, runID).Scan(&duplicateSlots); err != nil {
		return fmt.Errorf("validate booking slot uniqueness: %w", err)
	}
	if duplicateSlots != 0 {
		return fmt.Errorf("%d active legacy meeting slots are booked more than once", duplicateSlots)
	}
	return nil
}

type accessDetails struct {
	Link     string `json:"link,omitempty"`
	Password string `json:"password,omitempty"`
}

func protectAccessDetails(ctx context.Context, tx pgx.Tx, runID, encryptionKey string) error {
	rows, err := tx.Query(ctx, `SELECT target.id::text,COALESCE(source.payload->>'link',''),COALESCE(source.payload->>'password',''),COALESCE(target.access_details_digest,'')
		FROM migration.active_source_rows source JOIN learning.meeting_bookings target ON target.legacy_id=(source.payload->>'id')::bigint
		WHERE source.run_id=$1::uuid AND source.table_name='reserve_meetings'`, runID)
	if err != nil {
		return fmt.Errorf("read booking access details: %w", err)
	}
	type item struct{ id, link, password, digest string }
	items := []item{}
	for rows.Next() {
		var value item
		if err = rows.Scan(&value.id, &value.link, &value.password, &value.digest); err != nil {
			rows.Close()
			return err
		}
		items = append(items, value)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return err
	}
	var protector *bookingAccessCipher
	for _, value := range items {
		if value.link == "" && value.password == "" {
			if _, err = tx.Exec(ctx, `UPDATE learning.meeting_bookings SET access_details_encrypted=NULL,access_details_digest=NULL,access_configured_at=NULL WHERE id=$1::uuid`, value.id); err != nil {
				return err
			}
			continue
		}
		plain, marshalErr := json.Marshal(accessDetails{Link: value.link, Password: value.password})
		if marshalErr != nil {
			return marshalErr
		}
		digestBytes := sha256.Sum256(plain)
		digest := hex.EncodeToString(digestBytes[:])
		if digest == value.digest {
			continue
		}
		if protector == nil {
			protector, err = newBookingAccessCipher(encryptionKey)
			if err != nil {
				return err
			}
		}
		sealed, sealErr := protector.seal(value.id, plain)
		if sealErr != nil {
			return sealErr
		}
		if _, err = tx.Exec(ctx, `UPDATE learning.meeting_bookings SET access_details_encrypted=$2,access_details_digest=$3,access_configured_at=COALESCE(access_configured_at,updated_at,CURRENT_TIMESTAMP) WHERE id=$1::uuid`, value.id, sealed, digest); err != nil {
			return err
		}
	}
	return nil
}

type bookingAccessCipher struct{ aead cipher.AEAD }

func newBookingAccessCipher(secret string) (*bookingAccessCipher, error) {
	secret = strings.TrimSpace(secret)
	if len(secret) < 32 {
		return nil, errors.New("LMS_ORDER_DATA_ENCRYPTION_KEY must contain at least 32 characters before importing booking access details")
	}
	key := sha256.Sum256([]byte("learning-meeting-booking-access:v1:" + secret))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &bookingAccessCipher{aead: aead}, nil
}

func (value *bookingAccessCipher) seal(associatedID string, plain []byte) ([]byte, error) {
	nonce := make([]byte, value.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return append(nonce, value.aead.Seal(nil, nonce, plain, []byte(associatedID))...), nil
}

func (value *bookingAccessCipher) open(associatedID string, sealed []byte) ([]byte, error) {
	if len(sealed) <= value.aead.NonceSize() {
		return nil, errors.New("encrypted booking access details are invalid")
	}
	return value.aead.Open(nil, sealed[:value.aead.NonceSize()], sealed[value.aead.NonceSize():], []byte(associatedID))
}

func sourceCurrencyFactor(currency string) (int64, bool) {
	if strings.EqualFold(strings.TrimSpace(currency), "USD") {
		return 100, true
	}
	return 0, false
}
