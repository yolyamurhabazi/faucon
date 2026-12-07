package meetingbookings

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	platformdatabase "lms.local/platform/internal/platform/database"
)

const defaultPageSize = 12
const maximumPageSize = 48

type PostgresRepository struct {
	pool         *pgxpool.Pool
	publicWebURL string
	cipher       *bookingAccessCipher
	cipherError  error
}

func NewPostgresRepository(pool *pgxpool.Pool, publicWebURL, encryptionKey string) *PostgresRepository {
	protector, err := newBookingAccessCipher(encryptionKey)
	return &PostgresRepository{pool: pool, publicWebURL: strings.TrimRight(publicWebURL, "/"), cipher: protector, cipherError: err}
}

func (repository *PostgresRepository) List(ctx context.Context, query Query) (Workspace, error) {
	query = normalizeQuery(query)
	where, arguments := bookingWhere(query)
	joins := ` FROM learning.meeting_bookings booking
JOIN learning.instructor_meeting_times slot ON slot.id=booking.meeting_time_id
JOIN learning.instructor_meetings meeting ON meeting.id=slot.meeting_id
JOIN identity.accounts instructor ON instructor.id=meeting.creator_id
JOIN identity.accounts learner ON learner.id=booking.learner_id
LEFT JOIN identity.account_profiles instructor_profile ON instructor_profile.account_id=instructor.id
LEFT JOIN identity.account_profiles learner_profile ON learner_profile.account_id=learner.id`

	var summary Summary
	if err := repository.pool.QueryRow(ctx, `SELECT count(*)::int,
		count(*) FILTER(WHERE booking.status='pending')::int,count(*) FILTER(WHERE booking.status='open')::int,
		count(*) FILTER(WHERE booking.status='finished')::int,count(*) FILTER(WHERE booking.status='canceled')::int,
		COALESCE(sum(EXTRACT(EPOCH FROM (booking.ends_at-booking.starts_at))/60) FILTER(WHERE booking.status IN ('pending','open')),0)::bigint,
		COALESCE(sum(booking.paid_amount_minor),0)::bigint`+joins+` WHERE `+where, arguments...).Scan(
		&summary.Total, &summary.Pending, &summary.Open, &summary.Finished, &summary.Canceled, &summary.ActiveMinutes, &summary.PaidAmountMinor,
	); err != nil {
		return Workspace{}, fmt.Errorf("summarize meeting bookings: %w", err)
	}

	counterpartID, counterpartName, counterpartUsername, counterpartAvatar := "instructor.id", "instructor.display_name", "COALESCE(instructor.username::text,'')", "COALESCE(instructor_profile.avatar_path,'')"
	if query.View == RequestsView {
		counterpartID, counterpartName, counterpartUsername, counterpartAvatar = "learner.id", "learner.display_name", "COALESCE(learner.username::text,'')", "COALESCE(learner_profile.avatar_path,'')"
	}
	offset := (query.Page - 1) * query.PerPage
	arguments = append(arguments, query.PerPage, offset)
	rows, err := repository.pool.Query(ctx, `SELECT booking.id::text,`+counterpartID+`::text,`+counterpartUsername+`,`+counterpartName+`,`+counterpartAvatar+`,
		booking.booking_date::text,booking.starts_at,booking.ends_at,slot.time_label,booking.meeting_type,booking.participant_count,
		booking.currency,booking.paid_amount_minor,booking.discount_percent,COALESCE(booking.description,''),booking.status,
		booking.access_details_encrypted IS NOT NULL,booking.reserved_at,booking.created_at
		`+joins+` WHERE `+where+` ORDER BY booking.starts_at DESC,booking.id DESC LIMIT $`+strconv.Itoa(len(arguments)-1)+` OFFSET $`+strconv.Itoa(len(arguments)), arguments...)
	if err != nil {
		return Workspace{}, fmt.Errorf("query meeting bookings: %w", err)
	}
	defer rows.Close()
	items := make([]Booking, 0, query.PerPage)
	for rows.Next() {
		item, scanErr := repository.scanBooking(rows)
		if scanErr != nil {
			return Workspace{}, scanErr
		}
		item.Capabilities.CanConfigure = query.View == RequestsView && item.Capabilities.CanConfigure
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		return Workspace{}, fmt.Errorf("iterate meeting bookings: %w", err)
	}
	return Workspace{View: query.View, Items: items, Summary: summary, Pagination: pagination(query.Page, query.PerPage, summary.Total)}, nil
}

func (repository *PostgresRepository) scanBooking(row pgx.Row) (Booking, error) {
	var item Booking
	var startsAt, endsAt, createdAt time.Time
	var reservedAt *time.Time
	if err := row.Scan(&item.PublicID, &item.Counterpart.PublicID, &item.Counterpart.Username, &item.Counterpart.DisplayName, &item.Counterpart.Avatar,
		&item.BookingDate, &startsAt, &endsAt, &item.TimeLabel, &item.MeetingType, &item.ParticipantCount, &item.Currency,
		&item.PaidAmountMinor, &item.DiscountPercent, &item.Description, &item.Status, &item.Capabilities.AccessConfigured, &reservedAt, &createdAt); err != nil {
		return Booking{}, fmt.Errorf("scan meeting booking: %w", err)
	}
	item.StartsAt = startsAt.UTC().Format(time.RFC3339)
	item.EndsAt = endsAt.UTC().Format(time.RFC3339)
	item.CreatedAt = createdAt.UTC().Format(time.RFC3339)
	if reservedAt != nil {
		item.ReservedAt = reservedAt.UTC().Format(time.RFC3339)
	}
	if item.Counterpart.Username != "" {
		item.Counterpart.ProfileURL = repository.publicWebURL + "/users/" + url.PathEscape(item.Counterpart.Username) + "/profile"
	}
	item.PaidAmountLabel = formatMinorAmount(item.Currency, item.PaidAmountMinor)
	item.Capabilities.CanConfigure = item.MeetingType == "online" && (item.Status == "pending" || item.Status == "open")
	item.Capabilities.CanJoin = item.MeetingType == "online" && item.Status == "open" && item.Capabilities.AccessConfigured
	item.Capabilities.CanFinish = item.Status == "pending" || item.Status == "open"
	return item, nil
}

type accessPayload struct {
	Link     string `json:"link"`
	Password string `json:"password,omitempty"`
}

type lifecycleMarker struct {
	reused bool
}

const (
	accessConfigureScope = "learning.meeting_booking.access.configure"
	finishScope          = "learning.meeting_booking.finish"
)

func (repository *PostgresRepository) Access(ctx context.Context, actorID, bookingID, view string) (AccessDetails, error) {
	if repository.cipherError != nil {
		return AccessDetails{}, repository.cipherError
	}
	condition := "booking.learner_id=$2::uuid"
	if view == RequestsView {
		condition = "meeting.creator_id=$2::uuid"
	}
	var status, meetingType string
	var encrypted []byte
	var configuredAt *time.Time
	err := repository.pool.QueryRow(ctx, `SELECT booking.status,booking.meeting_type,booking.access_details_encrypted,booking.access_configured_at
FROM learning.meeting_bookings booking
JOIN learning.instructor_meeting_times slot ON slot.id=booking.meeting_time_id
JOIN learning.instructor_meetings meeting ON meeting.id=slot.meeting_id
WHERE booking.id=$1::uuid AND `+condition, bookingID, actorID).Scan(&status, &meetingType, &encrypted, &configuredAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return AccessDetails{}, ErrBookingNotFound
	}
	if err != nil {
		return AccessDetails{}, fmt.Errorf("load meeting access: %w", err)
	}
	if status != "open" || meetingType != "online" || len(encrypted) == 0 {
		return AccessDetails{}, ErrAccessUnavailable
	}
	plain, err := repository.cipher.open(bookingID, encrypted)
	if err != nil {
		return AccessDetails{}, fmt.Errorf("decrypt meeting access: %w", err)
	}
	var payload accessPayload
	if err = json.Unmarshal(plain, &payload); err != nil {
		return AccessDetails{}, fmt.Errorf("decode meeting access details: %w", err)
	}
	if !validMeetingAccessURL(strings.TrimSpace(payload.Link)) {
		return AccessDetails{}, errors.New("decoded meeting access link is invalid")
	}
	result := AccessDetails{BookingPublicID: bookingID, Link: payload.Link, Password: payload.Password}
	if configuredAt != nil {
		result.ConfiguredAt = configuredAt.UTC().Format(time.RFC3339Nano)
	}
	if _, err = repository.pool.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes)
VALUES($1::uuid,'learning.meeting_booking.access_viewed','meeting_booking',$2,'{}'::jsonb)`, actorID, bookingID); err != nil {
		return AccessDetails{}, fmt.Errorf("audit meeting access disclosure: %w", err)
	}
	return result, nil
}

func (repository *PostgresRepository) ConfigureAccess(ctx context.Context, command ConfigureAccessCommand) (MutationResult, error) {
	if repository.cipherError != nil {
		return MutationResult{}, repository.cipherError
	}
	hash, err := lifecycleHash(struct{ BookingID, Link, Password string }{command.BookingID, command.Link, command.Password})
	if err != nil {
		return MutationResult{}, err
	}
	marker, err := platformdatabase.RetrySerializable(ctx, func() (lifecycleMarker, error) {
		tx, beginErr := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
		if beginErr != nil {
			return lifecycleMarker{}, beginErr
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		reused, reserveErr := reserveLifecycleIdempotency(ctx, tx, accessConfigureScope, command.IdempotencyKey, hash, command.ActorID)
		if reserveErr != nil {
			return lifecycleMarker{}, reserveErr
		}
		if reused {
			if commitErr := tx.Commit(ctx); commitErr != nil {
				return lifecycleMarker{}, commitErr
			}
			return lifecycleMarker{reused: true}, nil
		}
		var status, meetingType string
		err = tx.QueryRow(ctx, `SELECT booking.status,booking.meeting_type
FROM learning.meeting_bookings booking
JOIN learning.instructor_meeting_times slot ON slot.id=booking.meeting_time_id
JOIN learning.instructor_meetings meeting ON meeting.id=slot.meeting_id
WHERE booking.id=$1::uuid AND meeting.creator_id=$2::uuid FOR UPDATE OF booking`, command.BookingID, command.ActorID).Scan(&status, &meetingType)
		if errors.Is(err, pgx.ErrNoRows) {
			return lifecycleMarker{}, ErrBookingNotFound
		}
		if err != nil {
			return lifecycleMarker{}, err
		}
		if meetingType != "online" || (status != "pending" && status != "open") {
			return lifecycleMarker{}, ErrInvalidTransition
		}
		plain, marshalErr := json.Marshal(accessPayload{Link: command.Link, Password: command.Password})
		if marshalErr != nil {
			return lifecycleMarker{}, marshalErr
		}
		sealed, sealErr := repository.cipher.seal(command.BookingID, plain)
		if sealErr != nil {
			return lifecycleMarker{}, sealErr
		}
		digestBytes := sha256.Sum256(plain)
		if _, err = tx.Exec(ctx, `UPDATE learning.meeting_bookings SET access_details_encrypted=$2,access_details_digest=$3,
access_configured_at=CURRENT_TIMESTAMP,status='open',updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, command.BookingID, sealed, hex.EncodeToString(digestBytes[:])); err != nil {
			return lifecycleMarker{}, err
		}
		if err = recordLifecycleChange(ctx, tx, command.ActorID, command.BookingID, "learning.meeting_booking.access_configured", "MeetingBookingAccessConfigured"); err != nil {
			return lifecycleMarker{}, err
		}
		if err = completeLifecycleIdempotency(ctx, tx, accessConfigureScope, command.IdempotencyKey, command.BookingID, "open"); err != nil {
			return lifecycleMarker{}, err
		}
		if err = tx.Commit(ctx); err != nil {
			return lifecycleMarker{}, err
		}
		return lifecycleMarker{}, nil
	})
	if err != nil {
		return MutationResult{}, err
	}
	status, configured, err := repository.lifecycleState(ctx, command.BookingID, command.ActorID, RequestsView)
	return MutationResult{BookingPublicID: command.BookingID, Status: status, AccessConfigured: configured, Reused: marker.reused}, err
}

func (repository *PostgresRepository) Finish(ctx context.Context, command FinishCommand) (MutationResult, error) {
	hash, err := lifecycleHash(struct{ BookingID, View string }{command.BookingID, command.View})
	if err != nil {
		return MutationResult{}, err
	}
	marker, err := platformdatabase.RetrySerializable(ctx, func() (lifecycleMarker, error) {
		tx, beginErr := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
		if beginErr != nil {
			return lifecycleMarker{}, beginErr
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		reused, reserveErr := reserveLifecycleIdempotency(ctx, tx, finishScope, command.IdempotencyKey, hash, command.ActorID)
		if reserveErr != nil {
			return lifecycleMarker{}, reserveErr
		}
		if reused {
			if commitErr := tx.Commit(ctx); commitErr != nil {
				return lifecycleMarker{}, commitErr
			}
			return lifecycleMarker{reused: true}, nil
		}
		condition := "booking.learner_id=$2::uuid"
		if command.View == RequestsView {
			condition = "meeting.creator_id=$2::uuid"
		}
		var status string
		err = tx.QueryRow(ctx, `SELECT booking.status FROM learning.meeting_bookings booking
JOIN learning.instructor_meeting_times slot ON slot.id=booking.meeting_time_id
JOIN learning.instructor_meetings meeting ON meeting.id=slot.meeting_id
WHERE booking.id=$1::uuid AND `+condition+` FOR UPDATE OF booking`, command.BookingID, command.ActorID).Scan(&status)
		if errors.Is(err, pgx.ErrNoRows) {
			return lifecycleMarker{}, ErrBookingNotFound
		}
		if err != nil {
			return lifecycleMarker{}, err
		}
		if status != "pending" && status != "open" {
			return lifecycleMarker{}, ErrInvalidTransition
		}
		if _, err = tx.Exec(ctx, `UPDATE learning.meeting_bookings SET status='finished',finished_at=CURRENT_TIMESTAMP,
finished_by=$2::uuid,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, command.BookingID, command.ActorID); err != nil {
			return lifecycleMarker{}, err
		}
		if err = recordLifecycleChange(ctx, tx, command.ActorID, command.BookingID, "learning.meeting_booking.finished", "MeetingBookingFinished"); err != nil {
			return lifecycleMarker{}, err
		}
		if err = completeLifecycleIdempotency(ctx, tx, finishScope, command.IdempotencyKey, command.BookingID, "finished"); err != nil {
			return lifecycleMarker{}, err
		}
		if err = tx.Commit(ctx); err != nil {
			return lifecycleMarker{}, err
		}
		return lifecycleMarker{}, nil
	})
	if err != nil {
		return MutationResult{}, err
	}
	status, configured, err := repository.lifecycleState(ctx, command.BookingID, command.ActorID, command.View)
	return MutationResult{BookingPublicID: command.BookingID, Status: status, AccessConfigured: configured, Reused: marker.reused}, err
}

func (repository *PostgresRepository) lifecycleState(ctx context.Context, bookingID, actorID, view string) (string, bool, error) {
	condition := "booking.learner_id=$2::uuid"
	if view == RequestsView {
		condition = "meeting.creator_id=$2::uuid"
	}
	var status string
	var configured bool
	err := repository.pool.QueryRow(ctx, `SELECT booking.status,booking.access_details_encrypted IS NOT NULL
FROM learning.meeting_bookings booking JOIN learning.instructor_meeting_times slot ON slot.id=booking.meeting_time_id
JOIN learning.instructor_meetings meeting ON meeting.id=slot.meeting_id
WHERE booking.id=$1::uuid AND `+condition, bookingID, actorID).Scan(&status, &configured)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, ErrBookingNotFound
	}
	return status, configured, err
}

func reserveLifecycleIdempotency(ctx context.Context, tx pgx.Tx, scope, key, hash, actorID string) (bool, error) {
	result, err := tx.Exec(ctx, `INSERT INTO platform.idempotency_keys(scope,idempotency_key,request_hash,owner_public_id,expires_at)
VALUES($1,$2,$3,$4::uuid,CURRENT_TIMESTAMP+INTERVAL '24 hours') ON CONFLICT DO NOTHING`, scope, key, hash, actorID)
	if err != nil {
		return false, err
	}
	if result.RowsAffected() == 1 {
		return false, nil
	}
	var storedHash, storedOwner string
	var completedAt *time.Time
	if err = tx.QueryRow(ctx, `SELECT request_hash,COALESCE(owner_public_id::text,''),completed_at FROM platform.idempotency_keys
WHERE scope=$1 AND idempotency_key=$2 FOR UPDATE`, scope, key).Scan(&storedHash, &storedOwner, &completedAt); err != nil {
		return false, err
	}
	if storedHash != hash || storedOwner != actorID || completedAt == nil {
		return false, ErrIdempotencyConflict
	}
	return true, nil
}

func completeLifecycleIdempotency(ctx context.Context, tx pgx.Tx, scope, key, bookingID, status string) error {
	body, _ := json.Marshal(map[string]string{"booking_public_id": bookingID, "status": status})
	_, err := tx.Exec(ctx, `UPDATE platform.idempotency_keys SET response_status=200,response_body=$3::jsonb,completed_at=CURRENT_TIMESTAMP
WHERE scope=$1 AND idempotency_key=$2`, scope, key, body)
	return err
}

func recordLifecycleChange(ctx context.Context, tx pgx.Tx, actorID, bookingID, action, eventType string) error {
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes)
VALUES($1::uuid,$2,'meeting_booking',$3,'{}'::jsonb)`, actorID, action, bookingID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata)
VALUES('meeting_booking',$1::text,$2::text,jsonb_build_object('booking_public_id',$1::text,'actor_public_id',$3::text),'{"contains_private_data":false}'::jsonb)`, bookingID, eventType, actorID)
	return err
}

func lifecycleHash(value any) (string, error) {
	payload, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(payload)
	return hex.EncodeToString(digest[:]), nil
}

type bookingAccessCipher struct{ aead cipher.AEAD }

func newBookingAccessCipher(secret string) (*bookingAccessCipher, error) {
	secret = strings.TrimSpace(secret)
	if len(secret) < 32 {
		return nil, errors.New("LMS_ORDER_DATA_ENCRYPTION_KEY must contain at least 32 characters before meeting access can be used")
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
		return nil, errors.New("encrypted meeting access details are invalid")
	}
	return value.aead.Open(nil, sealed[:value.aead.NonceSize()], sealed[value.aead.NonceSize():], []byte(associatedID))
}

func bookingWhere(query Query) (string, []any) {
	arguments := []any{query.AccountID}
	clauses := []string{"booking.learner_id=$1::uuid", "booking.reserved_at IS NOT NULL"}
	searchAccount := "instructor"
	if query.View == RequestsView {
		clauses = []string{"meeting.creator_id=$1::uuid"}
		searchAccount = "learner"
	}
	add := func(value any) string {
		arguments = append(arguments, value)
		return "$" + strconv.Itoa(len(arguments))
	}
	if query.Search != "" {
		placeholder := add("%" + escapeLike(query.Search) + "%")
		clauses = append(clauses, `(`+searchAccount+`.display_name ILIKE `+placeholder+` ESCAPE '\' OR COALESCE(`+searchAccount+`.username::text,'') ILIKE `+placeholder+` ESCAPE '\' OR COALESCE(booking.description,'') ILIKE `+placeholder+` ESCAPE '\')`)
	}
	if query.Status != "" {
		clauses = append(clauses, "booking.status="+add(query.Status))
	}
	if query.MeetingType != "" {
		clauses = append(clauses, "booking.meeting_type="+add(query.MeetingType))
	}
	if query.From != "" {
		clauses = append(clauses, "booking.booking_date>="+add(query.From)+"::date")
	}
	if query.To != "" {
		clauses = append(clauses, "booking.booking_date<="+add(query.To)+"::date")
	}
	return strings.Join(clauses, " AND "), arguments
}

func normalizeQuery(query Query) Query {
	if query.View != RequestsView {
		query.View = ReservationsView
	}
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PerPage < 1 {
		query.PerPage = defaultPageSize
	}
	if query.PerPage > maximumPageSize {
		query.PerPage = maximumPageSize
	}
	return query
}

func pagination(page, perPage, total int) Pagination {
	lastPage := int(math.Ceil(float64(total) / float64(perPage)))
	if lastPage < 1 {
		lastPage = 1
	}
	return Pagination{CurrentPage: page, PerPage: perPage, Total: total, LastPage: lastPage}
}

func escapeLike(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `%`, `\%`)
	return strings.ReplaceAll(value, `_`, `\_`)
}

func formatMinorAmount(currency string, amount int64) string {
	return fmt.Sprintf("%s %d.%02d", strings.ToUpper(strings.TrimSpace(currency)), amount/100, amount%100)
}
