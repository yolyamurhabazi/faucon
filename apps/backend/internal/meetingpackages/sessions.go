package meetingpackages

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
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	platformdatabase "lms.local/platform/internal/platform/database"
)

const (
	scheduleSessionScope = "learning.meeting_package_session.schedule"
	accessSessionScope   = "learning.meeting_package_session.access"
	finishSessionScope   = "learning.meeting_package_session.finish"
)

type sessionMutationMarker struct {
	reused bool
}

type sessionAccessPayload struct {
	Link     string `json:"link"`
	Password string `json:"password,omitempty"`
}

func (repository *PostgresRepository) ListSessions(ctx context.Context, actorID, saleID, view, locale string) (SessionWorkspace, error) {
	sale, err := repository.loadSaleForAccount(ctx, repository.pool, actorID, saleID, view, locale)
	if err != nil {
		return SessionWorkspace{}, err
	}
	workspace := SessionWorkspace{View: view, Sale: sale, Sessions: make([]PackageSession, 0), ServerTime: time.Now().UTC().Format(time.RFC3339Nano)}
	rows, err := repository.pool.Query(ctx, `SELECT id::text,sequence_number,scheduled_at,duration_minutes,COALESCE(provider,''),status,
access_details_encrypted IS NOT NULL,finished_at FROM learning.meeting_package_sessions
WHERE meeting_package_sale_id=$1::uuid ORDER BY sequence_number,id`, saleID)
	if err != nil {
		return SessionWorkspace{}, fmt.Errorf("list meeting package sessions: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		item, scanErr := scanPackageSession(rows, view, sale.ExpiresAt)
		if scanErr != nil {
			return SessionWorkspace{}, scanErr
		}
		workspace.Sessions = append(workspace.Sessions, item)
	}
	return workspace, rows.Err()
}

func (repository *PostgresRepository) SessionAccess(ctx context.Context, actorID, saleID, sessionID, view string) (SessionAccess, error) {
	condition := "package.creator_id=$3::uuid"
	if view == PurchasedView {
		condition = "sale.learner_id=$3::uuid"
	}
	var sealed []byte
	var configuredAt time.Time
	err := repository.pool.QueryRow(ctx, `SELECT session.access_details_encrypted,session.access_configured_at
FROM learning.meeting_package_sessions session
JOIN learning.meeting_package_sales sale ON sale.id=session.meeting_package_sale_id
JOIN learning.meeting_packages package ON package.id=sale.meeting_package_id
WHERE sale.id=$1::uuid AND session.id=$2::uuid AND `+condition+` AND session.status='active'
AND sale.expires_at>CURRENT_TIMESTAMP AND session.access_details_encrypted IS NOT NULL
AND session.access_configured_at IS NOT NULL`, saleID, sessionID, actorID).Scan(&sealed, &configuredAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return SessionAccess{}, ErrAccessUnavailable
	}
	if err != nil {
		return SessionAccess{}, err
	}
	cipherValue, err := newPackageAccessCipher(repository.accessSecret)
	if err != nil {
		return SessionAccess{}, err
	}
	plain, err := cipherValue.open(sessionID, sealed)
	if err != nil {
		return SessionAccess{}, fmt.Errorf("decrypt meeting package session access: %w", err)
	}
	var payload sessionAccessPayload
	if err := json.Unmarshal(plain, &payload); err != nil || payload.Link == "" {
		return SessionAccess{}, ErrAccessUnavailable
	}
	if _, err := repository.pool.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes)
VALUES($1::uuid,'learning.meeting_package_session.accessed','meeting_package_session',$2,'{}'::jsonb)`, actorID, sessionID); err != nil {
		return SessionAccess{}, err
	}
	return SessionAccess{SessionPublicID: sessionID, Link: payload.Link, Password: payload.Password, ConfiguredAt: configuredAt.UTC().Format(time.RFC3339Nano)}, nil
}

func (repository *PostgresRepository) ScheduleSession(ctx context.Context, command ScheduleSessionCommand) (SessionMutationResult, error) {
	return repository.mutateSession(ctx, scheduleSessionScope, command.ActorID, command.SaleID, command.SessionID, command.IdempotencyKey, command, func(ctx context.Context, tx pgx.Tx) error {
		var status string
		var expiresAt time.Time
		err := tx.QueryRow(ctx, `SELECT session.status,sale.expires_at FROM learning.meeting_package_sessions session
JOIN learning.meeting_package_sales sale ON sale.id=session.meeting_package_sale_id
JOIN learning.meeting_packages package ON package.id=sale.meeting_package_id
WHERE sale.id=$1::uuid AND session.id=$2::uuid AND package.creator_id=$3::uuid FOR UPDATE OF session`, command.SaleID, command.SessionID, command.ActorID).Scan(&status, &expiresAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrSessionNotFound
		}
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		if status == "finished" || status == "canceled" || !command.ScheduledAt.After(now) || command.ScheduledAt.After(expiresAt) {
			return ErrInvalidTransition
		}
		_, err = tx.Exec(ctx, `UPDATE learning.meeting_package_sessions SET scheduled_at=$2,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, command.SessionID, command.ScheduledAt.UTC())
		return err
	}, "learning.meeting_package_session.scheduled", "MeetingPackageSessionScheduled")
}

func (repository *PostgresRepository) ConfigureSessionAccess(ctx context.Context, command ConfigureSessionAccessCommand) (SessionMutationResult, error) {
	cipherValue, err := newPackageAccessCipher(repository.accessSecret)
	if err != nil {
		return SessionMutationResult{}, err
	}
	payload, _ := json.Marshal(sessionAccessPayload{Link: command.Link, Password: command.Password})
	sealed, err := cipherValue.seal(command.SessionID, payload)
	if err != nil {
		return SessionMutationResult{}, err
	}
	digest := sha256.Sum256(sealed)
	return repository.mutateSession(ctx, accessSessionScope, command.ActorID, command.SaleID, command.SessionID, command.IdempotencyKey, command, func(ctx context.Context, tx pgx.Tx) error {
		var status string
		var scheduledAt *time.Time
		err := tx.QueryRow(ctx, `SELECT session.status,session.scheduled_at FROM learning.meeting_package_sessions session
JOIN learning.meeting_package_sales sale ON sale.id=session.meeting_package_sale_id
JOIN learning.meeting_packages package ON package.id=sale.meeting_package_id
WHERE sale.id=$1::uuid AND session.id=$2::uuid AND package.creator_id=$3::uuid FOR UPDATE OF session`, command.SaleID, command.SessionID, command.ActorID).Scan(&status, &scheduledAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrSessionNotFound
		}
		if err != nil {
			return err
		}
		if scheduledAt == nil || status == "finished" || status == "canceled" {
			return ErrInvalidTransition
		}
		_, err = tx.Exec(ctx, `UPDATE learning.meeting_package_sessions SET provider='external',status='active',
access_details_encrypted=$2,access_details_digest=$3,access_configured_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, command.SessionID, sealed, hex.EncodeToString(digest[:]))
		return err
	}, "learning.meeting_package_session.access_configured", "MeetingPackageSessionAccessConfigured")
}

func (repository *PostgresRepository) FinishSession(ctx context.Context, command FinishSessionCommand) (SessionMutationResult, error) {
	condition := "package.creator_id=$3::uuid"
	if command.View == PurchasedView {
		condition = "sale.learner_id=$3::uuid"
	}
	return repository.mutateSession(ctx, finishSessionScope+"."+command.View, command.ActorID, command.SaleID, command.SessionID, command.IdempotencyKey, command, func(ctx context.Context, tx pgx.Tx) error {
		var status string
		err := tx.QueryRow(ctx, `SELECT session.status FROM learning.meeting_package_sessions session
JOIN learning.meeting_package_sales sale ON sale.id=session.meeting_package_sale_id
JOIN learning.meeting_packages package ON package.id=sale.meeting_package_id
WHERE sale.id=$1::uuid AND session.id=$2::uuid AND `+condition+` FOR UPDATE OF session`, command.SaleID, command.SessionID, command.ActorID).Scan(&status)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrSessionNotFound
		}
		if err != nil {
			return err
		}
		if status != "active" {
			return ErrInvalidTransition
		}
		_, err = tx.Exec(ctx, `UPDATE learning.meeting_package_sessions SET status='finished',finished_at=CURRENT_TIMESTAMP,
finished_by=$2::uuid,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, command.SessionID, command.ActorID)
		return err
	}, "learning.meeting_package_session.finished", "MeetingPackageSessionFinished")
}

func (repository *PostgresRepository) mutateSession(ctx context.Context, scope, actorID, saleID, sessionID, key string, command any, change func(context.Context, pgx.Tx) error, action, eventType string) (SessionMutationResult, error) {
	hash, err := hashCommand(command)
	if err != nil {
		return SessionMutationResult{}, err
	}
	marker, err := platformdatabase.RetrySerializable(ctx, func() (sessionMutationMarker, error) {
		tx, beginErr := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
		if beginErr != nil {
			return sessionMutationMarker{}, beginErr
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		reused, resourceID, reserveErr := reserveIdempotency(ctx, tx, scope, key, hash, actorID)
		if reserveErr != nil {
			return sessionMutationMarker{}, reserveErr
		}
		if reused {
			if resourceID != sessionID {
				return sessionMutationMarker{}, ErrIdempotencyConflict
			}
			if commitErr := tx.Commit(ctx); commitErr != nil {
				return sessionMutationMarker{}, commitErr
			}
			return sessionMutationMarker{reused: true}, nil
		}
		if changeErr := change(ctx, tx); changeErr != nil {
			return sessionMutationMarker{}, changeErr
		}
		if auditErr := recordSessionChange(ctx, tx, actorID, saleID, sessionID, action, eventType); auditErr != nil {
			return sessionMutationMarker{}, auditErr
		}
		if completeErr := completeIdempotency(ctx, tx, scope, key, sessionID); completeErr != nil {
			return sessionMutationMarker{}, completeErr
		}
		if commitErr := tx.Commit(ctx); commitErr != nil {
			return sessionMutationMarker{}, commitErr
		}
		return sessionMutationMarker{}, nil
	})
	if err != nil {
		return SessionMutationResult{}, err
	}
	item, err := repository.loadSessionForAccount(ctx, actorID, saleID, sessionID, commandView(command))
	return SessionMutationResult{Session: item, Reused: marker.reused}, err
}

func commandView(command any) string {
	if finish, ok := command.(FinishSessionCommand); ok {
		return finish.View
	}
	return SoldView
}

func (repository *PostgresRepository) loadSessionForAccount(ctx context.Context, actorID, saleID, sessionID, view string) (PackageSession, error) {
	condition := "package.creator_id=$3::uuid"
	if view == PurchasedView {
		condition = "sale.learner_id=$3::uuid"
	}
	row := repository.pool.QueryRow(ctx, `SELECT session.id::text,session.sequence_number,session.scheduled_at,session.duration_minutes,
COALESCE(session.provider,''),session.status,session.access_details_encrypted IS NOT NULL,session.finished_at,sale.expires_at
FROM learning.meeting_package_sessions session JOIN learning.meeting_package_sales sale ON sale.id=session.meeting_package_sale_id
JOIN learning.meeting_packages package ON package.id=sale.meeting_package_id
WHERE sale.id=$1::uuid AND session.id=$2::uuid AND `+condition, saleID, sessionID, actorID)
	var expiresAt time.Time
	item, err := scanPackageSessionWithExpiry(row, view, &expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return PackageSession{}, ErrSessionNotFound
	}
	return item, err
}

func scanPackageSession(row rowScanner, view, expiresAt string) (PackageSession, error) {
	parsedExpiry, _ := time.Parse(time.RFC3339Nano, expiresAt)
	return scanPackageSessionWithExpiry(row, view, &parsedExpiry)
}

func scanPackageSessionWithExpiry(row rowScanner, view string, expiry *time.Time) (PackageSession, error) {
	var item PackageSession
	var scheduledAt, finishedAt *time.Time
	var expiresAt time.Time
	values := []any{&item.PublicID, &item.SequenceNumber, &scheduledAt, &item.DurationMinutes, &item.Provider, &item.Status, &item.AccessConfigured, &finishedAt}
	if expiry != nil && expiry.IsZero() {
		values = append(values, &expiresAt)
	}
	if err := row.Scan(values...); err != nil {
		return PackageSession{}, err
	}
	if expiry != nil && expiry.IsZero() {
		*expiry = expiresAt
	}
	if scheduledAt != nil {
		item.ScheduledAt = scheduledAt.UTC().Format(time.RFC3339Nano)
	}
	if finishedAt != nil {
		item.FinishedAt = finishedAt.UTC().Format(time.RFC3339Nano)
	}
	open := item.Status != "finished" && item.Status != "canceled" && expiry != nil && expiry.After(time.Now())
	item.Capabilities.CanSchedule = view == SoldView && open
	item.Capabilities.CanConfigureAccess = view == SoldView && open && scheduledAt != nil
	item.Capabilities.CanJoin = open && item.Status == "active" && item.AccessConfigured
	item.Capabilities.CanFinish = open && item.Status == "active"
	return item, nil
}

func (repository *PostgresRepository) loadSaleForAccount(ctx context.Context, database queryer, actorID, saleID, view, locale string) (PackageSale, error) {
	condition, counterpartCondition := "package.creator_id=$2::uuid", "sale.learner_id"
	if view == PurchasedView {
		condition, counterpartCondition = "sale.learner_id=$2::uuid", "package.creator_id"
	}
	statusExpression := `(CASE WHEN sale.expires_at<=CURRENT_TIMESTAMP OR NOT EXISTS(
SELECT 1 FROM learning.meeting_package_sessions pending WHERE pending.meeting_package_sale_id=sale.id AND pending.status<>'finished') THEN 'finished' ELSE 'open' END)`
	row := database.QueryRow(ctx, `SELECT sale.id::text,package.id::text,COALESCE(translation.title,''),counterpart.id::text,
counterpart.display_name,COALESCE(counterpart_profile.avatar_path,''),COALESCE(counterpart.username,''),
counts.total,counts.finished,counts.scheduled,counts.unscheduled,sale.session_duration_minutes,sale.currency,
sale.paid_amount_minor,sale.paid_at,sale.expires_at,`+statusExpression+`
FROM learning.meeting_package_sales sale JOIN learning.meeting_packages package ON package.id=sale.meeting_package_id
JOIN identity.accounts counterpart ON counterpart.id=`+counterpartCondition+`
LEFT JOIN identity.account_profiles counterpart_profile ON counterpart_profile.account_id=counterpart.id
LEFT JOIN LATERAL (SELECT value.title FROM learning.meeting_package_translations value WHERE value.meeting_package_id=package.id
ORDER BY (value.locale=$3) DESC,(value.locale='en') DESC,(value.locale='fr') DESC,value.locale LIMIT 1) translation ON true
LEFT JOIN LATERAL (SELECT count(session.id)::int total,count(session.id) FILTER(WHERE session.status='finished')::int finished,
count(session.id) FILTER(WHERE session.status<>'finished' AND session.scheduled_at IS NOT NULL)::int scheduled,
count(session.id) FILTER(WHERE session.status<>'finished' AND session.scheduled_at IS NULL)::int unscheduled
FROM learning.meeting_package_sessions session WHERE session.meeting_package_sale_id=sale.id) counts ON true
WHERE sale.id=$1::uuid AND `+condition, saleID, actorID, locale)
	var item PackageSale
	var avatarPath, username string
	var paidAt, expiresAt time.Time
	err := row.Scan(&item.PublicID, &item.PackagePublicID, &item.PackageTitle, &item.Counterpart.PublicID, &item.Counterpart.Name,
		&avatarPath, &username, &item.SessionCount, &item.FinishedSessions, &item.ScheduledSessions, &item.UnscheduledSessions,
		&item.SessionDurationMinutes, &item.Currency, &item.PaidAmountMinor, &paidAt, &expiresAt, &item.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return PackageSale{}, ErrSaleNotFound
	}
	if err != nil {
		return PackageSale{}, err
	}
	item.Counterpart.AvatarURL = repository.publicAssetURL(avatarPath)
	if repository.publicWebURL != "" && username != "" {
		item.Counterpart.ProfileURL = repository.publicWebURL + "/users/" + username + "/profile"
	}
	item.PaidAt, item.ExpiresAt = paidAt.UTC().Format(time.RFC3339Nano), expiresAt.UTC().Format(time.RFC3339Nano)
	item.SessionsURL = "/panel/meetings/" + view + "-packages/" + saleID + "/sessions"
	return item, nil
}

func recordSessionChange(ctx context.Context, tx pgx.Tx, actorID, saleID, sessionID, action, eventType string) error {
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes)
VALUES($1::uuid,$2,'meeting_package_session',$3,jsonb_build_object('sale_public_id',$4::text))`, actorID, action, sessionID, saleID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata)
VALUES('meeting_package_session',$1::text,$2::text,jsonb_build_object('session_public_id',$1::text,'sale_public_id',$3::text,'actor_public_id',$4::text),'{"contains_private_data":false}'::jsonb)`, sessionID, eventType, saleID, actorID)
	return err
}

type packageAccessCipher struct{ aead cipher.AEAD }

func newPackageAccessCipher(secret string) (*packageAccessCipher, error) {
	secret = strings.TrimSpace(secret)
	if len(secret) < 32 {
		return nil, errors.New("LMS_ORDER_DATA_ENCRYPTION_KEY must contain at least 32 characters before package session access can be used")
	}
	key := sha256.Sum256([]byte("learning-meeting-package-session-access:v1:" + secret))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &packageAccessCipher{aead: aead}, nil
}

func (value *packageAccessCipher) seal(associatedID string, plain []byte) ([]byte, error) {
	nonce := make([]byte, value.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return append(nonce, value.aead.Seal(nil, nonce, plain, []byte(associatedID))...), nil
}

func (value *packageAccessCipher) open(associatedID string, sealed []byte) ([]byte, error) {
	if len(sealed) <= value.aead.NonceSize() {
		return nil, ErrAccessUnavailable
	}
	return value.aead.Open(nil, sealed[:value.aead.NonceSize()], sealed[value.aead.NonceSize():], []byte(associatedID))
}
