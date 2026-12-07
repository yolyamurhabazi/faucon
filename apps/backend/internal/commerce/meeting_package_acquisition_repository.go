package commerce

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	platformdatabase "lms.local/platform/internal/platform/database"
)

func (repository *PostgresRepository) AcquireMeetingPackage(ctx context.Context, accountID, identifier, requestID, locale string) (MeetingPackageAcquisition, error) {
	payload, err := json.Marshal(map[string]string{"meeting_package_identifier": strings.TrimSpace(identifier), "locale": normalizeLocale(locale)})
	if err != nil {
		return MeetingPackageAcquisition{}, err
	}
	digest := sha256.Sum256(payload)
	requestHash := hex.EncodeToString(digest[:])
	return platformdatabase.RetrySerializable(ctx, func() (MeetingPackageAcquisition, error) {
		tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
		if err != nil {
			return MeetingPackageAcquisition{}, err
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('commerce.meeting-package.acquire:'||$1::text,0))`, requestID); err != nil {
			return MeetingPackageAcquisition{}, err
		}
		var storedHash, storedOwner string
		var responseBody []byte
		var completedAt *time.Time
		err = tx.QueryRow(ctx, `SELECT request_hash,COALESCE(owner_public_id::text,''),response_body,completed_at FROM platform.idempotency_keys WHERE scope='commerce.meeting_package.acquire' AND idempotency_key=$1`, requestID).Scan(&storedHash, &storedOwner, &responseBody, &completedAt)
		if err == nil {
			if storedHash != requestHash || storedOwner != accountID || completedAt == nil || len(responseBody) == 0 {
				return MeetingPackageAcquisition{}, ErrIdempotencyConflict
			}
			var replay MeetingPackageAcquisition
			if err := json.Unmarshal(responseBody, &replay); err != nil {
				return MeetingPackageAcquisition{}, err
			}
			replay.Reused = true
			if err := tx.Commit(ctx); err != nil {
				return MeetingPackageAcquisition{}, err
			}
			return replay, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return MeetingPackageAcquisition{}, err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO platform.idempotency_keys(scope,idempotency_key,request_hash,owner_public_id,expires_at) VALUES('commerce.meeting_package.acquire',$1,$2,$3::uuid,CURRENT_TIMESTAMP+INTERVAL '24 hours')`, requestID, requestHash, accountID); err != nil {
			return MeetingPackageAcquisition{}, err
		}

		var packageID, creatorID, currency, durationUnit string
		var durationQuantity, sessionCount, sessionDuration int
		var effectivePrice int64
		err = tx.QueryRow(ctx, `SELECT package.id::text,package.creator_id::text,package.currency,package.duration_unit,
package.duration_quantity,package.session_count,package.session_duration_minutes,
(COALESCE(package.price_minor,0)*(100-COALESCE(package.discount_percent,0))/100)::bigint
FROM learning.meeting_packages package JOIN identity.accounts creator ON creator.id=package.creator_id
WHERE package.id::text=$1 AND package.enabled AND creator.status='active' AND creator.deleted_at IS NULL
  AND (NOT creator.banned OR creator.banned_from IS NOT NULL AND creator.banned_from>CURRENT_TIMESTAMP OR creator.banned_until IS NOT NULL AND creator.banned_until<=CURRENT_TIMESTAMP)
FOR UPDATE OF package`, strings.TrimSpace(identifier)).Scan(&packageID, &creatorID, &currency, &durationUnit, &durationQuantity, &sessionCount, &sessionDuration, &effectivePrice)
		if errors.Is(err, pgx.ErrNoRows) {
			return MeetingPackageAcquisition{}, ErrNotFound
		}
		if err != nil {
			return MeetingPackageAcquisition{}, err
		}
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('learning.meeting-package-access:'||$1::text||':'||$2::text,0))`, accountID, packageID); err != nil {
			return MeetingPackageAcquisition{}, err
		}
		if accountID == creatorID {
			return MeetingPackageAcquisition{}, ErrMeetingPackageOwner
		}
		if effectivePrice > 0 {
			return MeetingPackageAcquisition{}, ErrMeetingPackagePaid
		}
		var blocked, alreadyOwned bool
		if err := tx.QueryRow(ctx, `SELECT
EXISTS(SELECT 1 FROM professional.blocks block WHERE (block.blocker_id=$1::uuid AND block.blocked_id=$2::uuid) OR (block.blocked_id=$1::uuid AND block.blocker_id=$2::uuid)),
EXISTS(SELECT 1 FROM learning.meeting_package_sales sale WHERE sale.learner_id=$1::uuid AND sale.meeting_package_id=$3::uuid AND sale.expires_at>CURRENT_TIMESTAMP)`, accountID, creatorID, packageID).Scan(&blocked, &alreadyOwned); err != nil {
			return MeetingPackageAcquisition{}, err
		}
		if blocked {
			return MeetingPackageAcquisition{}, ErrMeetingPackageUnavailable
		}
		if alreadyOwned {
			return MeetingPackageAcquisition{}, ErrMeetingPackageAlreadyOwned
		}

		saleID := uuid.NewString()
		var expiresAt time.Time
		if err := tx.QueryRow(ctx, `INSERT INTO learning.meeting_package_sales(id,meeting_package_id,learner_id,session_duration_minutes,currency,paid_amount_minor,paid_at,expires_at)
VALUES($1::uuid,$2::uuid,$3::uuid,$4,$5,0,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP+CASE $6
  WHEN 'day' THEN $7*INTERVAL '1 day' WHEN 'week' THEN $7*INTERVAL '1 week'
  WHEN 'month' THEN $7*INTERVAL '1 month' ELSE $7*INTERVAL '1 year' END) RETURNING expires_at`,
			saleID, packageID, accountID, sessionDuration, currency, durationUnit, durationQuantity).Scan(&expiresAt); err != nil {
			return MeetingPackageAcquisition{}, err
		}
		command, err := tx.Exec(ctx, `INSERT INTO learning.meeting_package_sessions(meeting_package_sale_id,creator_id,sequence_number,duration_minutes,status)
SELECT $1::uuid,$2::uuid,sequence,$3,'draft' FROM generate_series(1,$4) sequence`, saleID, creatorID, sessionDuration, sessionCount)
		if err != nil {
			return MeetingPackageAcquisition{}, err
		}
		if command.RowsAffected() != int64(sessionCount) {
			return MeetingPackageAcquisition{}, ErrPaymentState
		}
		if _, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata)
VALUES('learning_meeting_package_sale',$1,'MeetingPackageAccessGranted',jsonb_build_object('meeting_package_sale_public_id',$1::text,'meeting_package_public_id',$2::text,'acquisition_kind','free'),' {"contains_private_data":false}'::jsonb)`, saleID, packageID); err != nil {
			return MeetingPackageAcquisition{}, err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes)
VALUES($1::uuid,'learning.meeting_package.acquired_free','learning_meeting_package_sale',$2,jsonb_build_object('meeting_package_public_id',$3::text,'session_count',$4::int,'currency',$5::text,'paid_amount_minor',0))`, accountID, saleID, packageID, sessionCount, currency); err != nil {
			return MeetingPackageAcquisition{}, err
		}
		result := MeetingPackageAcquisition{SalePublicID: saleID, SessionsURL: "/panel/meetings/purchased-packages/" + saleID + "/sessions", ExpiresAt: expiresAt.UTC().Format(time.RFC3339Nano)}
		encoded, err := json.Marshal(result)
		if err != nil {
			return MeetingPackageAcquisition{}, err
		}
		if _, err := tx.Exec(ctx, `UPDATE platform.idempotency_keys SET response_status=201,response_body=$3::jsonb,completed_at=CURRENT_TIMESTAMP WHERE scope='commerce.meeting_package.acquire' AND idempotency_key=$1 AND owner_public_id=$2::uuid`, requestID, accountID, encoded); err != nil {
			return MeetingPackageAcquisition{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return MeetingPackageAcquisition{}, err
		}
		return result, nil
	})
}
