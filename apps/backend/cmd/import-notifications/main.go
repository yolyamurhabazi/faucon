package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"lms.local/platform/internal/platform/config"
)

func main() {
	runID := flag.String("run", "", "loaded/reconciled migration run UUID used as the notification source")
	strictCounts := flag.Bool("strict-counts", true, "require exact supported legacy row counts")
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	pool, err := pgxpool.New(ctx, config.Load().PostgresURL)
	if err != nil {
		logger.Error("open PostgreSQL pool", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	selectedRun, err := resolveRun(ctx, pool, strings.TrimSpace(*runID))
	if err != nil {
		logger.Error("resolve migration run", "error", err)
		os.Exit(1)
	}
	counts, err := importNotifications(ctx, pool, selectedRun, *strictCounts)
	if err != nil {
		logger.Error("import notifications", "run_id", selectedRun, "error", err)
		os.Exit(1)
	}
	logger.Info("notifications imported", "run_id", selectedRun, "notifications", counts.notifications, "receipts", counts.receipts)
}

type importedCounts struct{ notifications, receipts int }

func resolveRun(ctx context.Context, pool *pgxpool.Pool, requested string) (string, error) {
	query := `SELECT run.id::text FROM migration.runs run
WHERE run.status IN ('loaded','reconciled')
AND EXISTS(SELECT 1 FROM migration.active_source_rows row WHERE row.run_id=run.id)`
	arguments := []any{}
	if requested != "" {
		query += ` AND run.id=$1::uuid`
		arguments = append(arguments, requested)
	}
	query += ` ORDER BY run.started_at DESC LIMIT 1`
	var id string
	if err := pool.QueryRow(ctx, query, arguments...).Scan(&id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", errors.New("no loaded or reconciled migration run is available")
		}
		return "", err
	}
	return id, nil
}

func importNotifications(ctx context.Context, pool *pgxpool.Pool, runID string, strict bool) (importedCounts, error) {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return importedCounts{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('platform-notification-import'))`); err != nil {
		return importedCounts{}, err
	}
	if _, err := tx.Exec(ctx, `SET LOCAL TIME ZONE 'UTC'`); err != nil {
		return importedCounts{}, err
	}

	if strict {
		var unsupported int
		if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM migration.active_source_rows
WHERE run_id=$1::uuid AND table_name='notifications'
AND (payload->>'type'<>'single' OR NULLIF(payload->>'user_id','') IS NULL)`, runID).Scan(&unsupported); err != nil {
			return importedCounts{}, err
		}
		if unsupported > 0 {
			return importedCounts{}, fmt.Errorf("%d legacy broadcast notifications require an explicit audience expansion policy", unsupported)
		}
	}

	_, err = tx.Exec(ctx, `WITH source AS (
  SELECT payload FROM migration.active_source_rows
  WHERE run_id=$1::uuid AND table_name='notifications'
    AND payload->>'type'='single' AND NULLIF(payload->>'user_id','') IS NOT NULL
)
INSERT INTO platform.notifications(
  id,legacy_id,recipient_id,sender_id,sender_type,category,template_code,
  title_i18n,body_i18n,action_url,resource_type,resource_public_id,data,created_at
)
SELECT md5('platform-notification:'||(source.payload->>'id'))::uuid,
       (source.payload->>'id')::bigint,recipient.id,sender.id,
       CASE WHEN source.payload->>'sender'='admin' THEN 'administrator'
            WHEN sender.id IS NOT NULL THEN 'account' ELSE 'system' END,
       'legacy','legacy.'||COALESCE(NULLIF(source.payload->>'type',''),'single'),
       jsonb_build_object('fr',COALESCE(NULLIF(source.payload->>'title',''),'Notification'),'en',COALESCE(NULLIF(source.payload->>'title',''),'Notification')),
       jsonb_build_object('fr',COALESCE(source.payload->>'message',''),'en',COALESCE(source.payload->>'message','')),
       '/panel/notifications',
       CASE WHEN NULLIF(source.payload->>'webinar_id','') IS NOT NULL THEN 'course' END,
       course.id::text,
       jsonb_strip_nulls(jsonb_build_object(
         'legacy_type',source.payload->>'type',
         'legacy_group_id',NULLIF(source.payload->>'group_id','')::bigint,
         'legacy_webinar_id',NULLIF(source.payload->>'webinar_id','')::bigint
       )),
       COALESCE(to_timestamp(NULLIF(source.payload->>'created_at','')::double precision),CURRENT_TIMESTAMP)
FROM source
JOIN identity.accounts recipient ON recipient.legacy_id=(source.payload->>'user_id')::bigint
LEFT JOIN identity.accounts sender ON sender.legacy_id=NULLIF(source.payload->>'sender_id','')::bigint
LEFT JOIN learning.courses course ON course.legacy_id=NULLIF(source.payload->>'webinar_id','')::bigint
ON CONFLICT(legacy_id) DO UPDATE SET
  recipient_id=EXCLUDED.recipient_id,sender_id=EXCLUDED.sender_id,sender_type=EXCLUDED.sender_type,
  category=EXCLUDED.category,template_code=EXCLUDED.template_code,title_i18n=EXCLUDED.title_i18n,
  body_i18n=EXCLUDED.body_i18n,action_url=EXCLUDED.action_url,resource_type=EXCLUDED.resource_type,
  resource_public_id=EXCLUDED.resource_public_id,data=EXCLUDED.data,created_at=EXCLUDED.created_at,deleted_at=NULL`, runID)
	if err != nil {
		return importedCounts{}, fmt.Errorf("import notifications: %w", err)
	}

	_, err = tx.Exec(ctx, `WITH source AS (
  SELECT payload FROM migration.active_source_rows
  WHERE run_id=$1::uuid AND table_name='notifications_status'
)
INSERT INTO platform.notification_receipts(notification_id,account_id,read_at,created_at,updated_at)
SELECT notification.id,account.id,
       COALESCE(to_timestamp(NULLIF(source.payload->>'seen_at','')::double precision),notification.created_at),
       COALESCE(to_timestamp(NULLIF(source.payload->>'seen_at','')::double precision),notification.created_at),
       COALESCE(to_timestamp(NULLIF(source.payload->>'seen_at','')::double precision),notification.created_at)
FROM source
JOIN platform.notifications notification ON notification.legacy_id=(source.payload->>'notification_id')::bigint
JOIN identity.accounts account ON account.legacy_id=(source.payload->>'user_id')::bigint
WHERE notification.recipient_id=account.id
ON CONFLICT(notification_id,account_id) DO UPDATE SET
  read_at=EXCLUDED.read_at,updated_at=EXCLUDED.updated_at`, runID)
	if err != nil {
		return importedCounts{}, fmt.Errorf("import notification receipts: %w", err)
	}

	var sourceNotifications, targetNotifications, sourceReceipts, targetReceipts int
	if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='notifications' AND payload->>'type'='single' AND NULLIF(payload->>'user_id','') IS NOT NULL`, runID).Scan(&sourceNotifications); err != nil {
		return importedCounts{}, err
	}
	if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM platform.notifications WHERE legacy_id IS NOT NULL`).Scan(&targetNotifications); err != nil {
		return importedCounts{}, err
	}
	if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='notifications_status'`, runID).Scan(&sourceReceipts); err != nil {
		return importedCounts{}, err
	}
	if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM platform.notification_receipts receipt JOIN platform.notifications notification ON notification.id=receipt.notification_id WHERE notification.legacy_id IS NOT NULL`).Scan(&targetReceipts); err != nil {
		return importedCounts{}, err
	}
	if strict && (sourceNotifications != targetNotifications || sourceReceipts != targetReceipts) {
		return importedCounts{}, fmt.Errorf("notification reconciliation failed: notifications source=%d target=%d, receipts source=%d target=%d", sourceNotifications, targetNotifications, sourceReceipts, targetReceipts)
	}
	if !strict && (targetNotifications < sourceNotifications || targetReceipts < sourceReceipts) {
		return importedCounts{}, fmt.Errorf("notification reconciliation is incomplete: notifications source=%d target=%d, receipts source=%d target=%d", sourceNotifications, targetNotifications, sourceReceipts, targetReceipts)
	}
	if err := tx.Commit(ctx); err != nil {
		return importedCounts{}, err
	}
	return importedCounts{notifications: targetNotifications, receipts: targetReceipts}, nil
}
