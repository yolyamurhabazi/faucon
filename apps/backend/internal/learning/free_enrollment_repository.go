package learning

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	platformdatabase "lms.local/platform/internal/platform/database"
)

func (repository *PostgresRepository) EnrollFreeCourse(ctx context.Context, accountID, identifier, requestID string) (FreeEnrollmentResult, error) {
	return platformdatabase.RetrySerializable(ctx, func() (FreeEnrollmentResult, error) {
		return repository.enrollFreeCourse(ctx, accountID, identifier, requestID)
	})
}

func (repository *PostgresRepository) enrollFreeCourse(ctx context.Context, accountID, identifier, requestID string) (FreeEnrollmentResult, error) {
	payload := map[string]string{"course_identifier": strings.TrimSpace(identifier)}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return FreeEnrollmentResult{}, err
	}
	digest := sha256.Sum256(encoded)
	requestHash := hex.EncodeToString(digest[:])
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return FreeEnrollmentResult{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('learning.enrollment.free:' || $1::text, 0))`, requestID); err != nil {
		return FreeEnrollmentResult{}, err
	}

	var storedHash, storedOwner string
	var responseBody []byte
	var completedAt *time.Time
	err = tx.QueryRow(ctx, `SELECT request_hash, COALESCE(owner_public_id::text, ''), response_body, completed_at FROM platform.idempotency_keys WHERE scope = 'learning.enrollment.free' AND idempotency_key = $1`, requestID).Scan(&storedHash, &storedOwner, &responseBody, &completedAt)
	if err == nil {
		if storedHash != requestHash || storedOwner != accountID || completedAt == nil || len(responseBody) == 0 {
			return FreeEnrollmentResult{}, ErrEnrollmentIdempotency
		}
		var replay FreeEnrollmentResult
		if err := json.Unmarshal(responseBody, &replay); err != nil {
			return FreeEnrollmentResult{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return FreeEnrollmentResult{}, err
		}
		return replay, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return FreeEnrollmentResult{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform.idempotency_keys (scope, idempotency_key, request_hash, owner_public_id, expires_at) VALUES ('learning.enrollment.free', $1, $2, $3::uuid, CURRENT_TIMESTAMP + INTERVAL '24 hours')`, requestID, requestHash, accountID); err != nil {
		return FreeEnrollmentResult{}, err
	}

	var courseID, slug, creatorID, teacherID, courseType string
	var priceMinor int64
	var capacity, accessDays *int
	var startsAt *time.Time
	err = tx.QueryRow(ctx, `
SELECT id::text, slug, creator_id::text, teacher_id::text, type, price_minor,
       capacity, access_days, starts_at
FROM learning.courses
WHERE deleted_at IS NULL AND status = 'active' AND NOT is_private AND NOT only_for_students
  AND (id::text = $1 OR slug = $1)
FOR UPDATE`, strings.TrimSpace(identifier)).Scan(&courseID, &slug, &creatorID, &teacherID, &courseType, &priceMinor, &capacity, &accessDays, &startsAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return FreeEnrollmentResult{}, ErrNotFound
	}
	if err != nil {
		return FreeEnrollmentResult{}, err
	}
	if accountID == creatorID || accountID == teacherID {
		return FreeEnrollmentResult{}, ErrEnrollmentOwner
	}
	if priceMinor != 0 {
		return FreeEnrollmentResult{}, ErrFreeEnrollmentPaid
	}
	if courseType == "webinar" && (startsAt == nil || !startsAt.After(time.Now())) {
		return FreeEnrollmentResult{}, ErrFreeEnrollmentClosed
	}

	if _, err := tx.Exec(ctx, `
UPDATE learning.enrollments
SET status = 'expired', status_changed_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP
WHERE account_id = $1::uuid AND course_id = $2::uuid
  AND status IN ('active', 'completed') AND access_expires_at <= CURRENT_TIMESTAMP`, accountID, courseID); err != nil {
		return FreeEnrollmentResult{}, err
	}
	var alreadyEnrolled bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (
    SELECT 1 FROM learning.enrollments
    WHERE account_id = $1::uuid AND course_id = $2::uuid
      AND status IN ('active', 'completed') AND revoked_at IS NULL
      AND (access_expires_at IS NULL OR access_expires_at > CURRENT_TIMESTAMP)
)`, accountID, courseID).Scan(&alreadyEnrolled); err != nil {
		return FreeEnrollmentResult{}, err
	}
	if alreadyEnrolled {
		return FreeEnrollmentResult{}, ErrEnrollmentExists
	}

	if capacity != nil {
		var enrolled int
		if err := tx.QueryRow(ctx, `SELECT count(DISTINCT account_id)::int FROM learning.enrollments WHERE course_id = $1::uuid AND status IN ('active', 'completed') AND revoked_at IS NULL AND (access_expires_at IS NULL OR access_expires_at > CURRENT_TIMESTAMP)`, courseID).Scan(&enrolled); err != nil {
			return FreeEnrollmentResult{}, err
		}
		if enrolled >= *capacity {
			return FreeEnrollmentResult{}, ErrFreeEnrollmentCapacity
		}
	}
	var missingPrerequisites int
	if err := tx.QueryRow(ctx, `
SELECT count(*)::int
FROM learning.course_prerequisites relation
WHERE relation.course_id = $1::uuid AND relation.required
  AND NOT EXISTS (
      SELECT 1 FROM learning.enrollments enrollment
      WHERE enrollment.account_id = $2::uuid
        AND enrollment.course_id = relation.prerequisite_course_id
        AND enrollment.status IN ('active', 'completed') AND enrollment.revoked_at IS NULL
        AND (enrollment.access_expires_at IS NULL OR enrollment.access_expires_at > CURRENT_TIMESTAMP)
  )`, courseID, accountID).Scan(&missingPrerequisites); err != nil {
		return FreeEnrollmentResult{}, err
	}
	if missingPrerequisites > 0 {
		return FreeEnrollmentResult{}, ErrFreeEnrollmentRequired
	}

	var expiresAt *time.Time
	if accessDays != nil && *accessDays > 0 {
		value := time.Now().UTC().AddDate(0, 0, *accessDays)
		expiresAt = &value
	}
	result := FreeEnrollmentResult{LearningPath: "/course/" + slug + "/learning"}
	err = tx.QueryRow(ctx, `
INSERT INTO learning.enrollments (
    account_id, course_id, source_kind, status, access_granted_at,
    access_expires_at, status_changed_at
) VALUES ($1::uuid, $2::uuid, 'free', 'active', CURRENT_TIMESTAMP, $3, CURRENT_TIMESTAMP)
RETURNING id::text, status, access_granted_at, access_expires_at`, accountID, courseID, expiresAt).Scan(&result.Enrollment.PublicID, &result.Enrollment.Status, &result.Enrollment.GrantedAt, &result.Enrollment.ExpiresAt)
	if err != nil {
		return FreeEnrollmentResult{}, fmt.Errorf("create free enrollment: %w", err)
	}
	if err := recordEnrollmentMutation(ctx, tx, accountID, result.Enrollment.PublicID, courseID, accountID, "FreeCourseEnrollmentGranted", "learning.enrollment.free_granted", map[string]any{"source_kind": "free", "status": "active", "access_expires_at": expiresAt}); err != nil {
		return FreeEnrollmentResult{}, err
	}

	response, err := json.Marshal(result)
	if err != nil {
		return FreeEnrollmentResult{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE platform.idempotency_keys SET response_status = 201, response_body = $2::jsonb, completed_at = CURRENT_TIMESTAMP WHERE scope = 'learning.enrollment.free' AND idempotency_key = $1`, requestID, response); err != nil {
		return FreeEnrollmentResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return FreeEnrollmentResult{}, err
	}
	return result, nil
}
