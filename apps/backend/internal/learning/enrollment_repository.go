package learning

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func (repository *PostgresRepository) ListAdminEnrollments(ctx context.Context, query AdminEnrollmentQuery) (AdminEnrollmentPage, error) {
	query = normalizeAdminEnrollmentQuery(query)
	rows, err := repository.pool.Query(ctx, adminEnrollmentSelectCTE()+`
SELECT enrollment.id::text, enrollment.account_id::text, account.display_name,
       course.id::text, course.slug, enrollment.course_title,
       enrollment.source_kind, enrollment.effective_status,
       enrollment.access_granted_at, enrollment.access_expires_at,
       enrollment.revoked_at, COALESCE(enrollment.revocation_reason, ''),
       enrollment.updated_at,
       enrollment.effective_status IN ('active', 'completed'),
       enrollment.effective_status IN ('expired', 'revoked'),
       count(*) OVER()::int
FROM projected enrollment
JOIN identity.accounts account ON account.id = enrollment.account_id
JOIN learning.courses course ON course.id = enrollment.course_id
WHERE ($2::text = '' OR account.display_name ILIKE '%' || $2 || '%' OR enrollment.course_title ILIKE '%' || $2 || '%')
  AND ($3::text = '' OR enrollment.effective_status = $3)
  AND ($4::text = '' OR enrollment.source_kind = $4)
  AND ($5::text = '' OR course.id::text = $5 OR course.slug = $5)
ORDER BY enrollment.access_granted_at DESC, enrollment.id DESC
LIMIT $6 OFFSET $7`, query.Locale, query.Search, query.Status, query.Source, query.Course, query.PerPage, (query.Page-1)*query.PerPage)
	if err != nil {
		return AdminEnrollmentPage{}, fmt.Errorf("query admin enrollments: %w", err)
	}
	defer rows.Close()
	items := make([]AdminEnrollment, 0, query.PerPage)
	total := 0
	for rows.Next() {
		var item AdminEnrollment
		if err := rows.Scan(
			&item.PublicID, &item.LearnerPublicID, &item.LearnerName,
			&item.CoursePublicID, &item.CourseSlug, &item.CourseTitle,
			&item.SourceKind, &item.Status, &item.AccessGrantedAt, &item.AccessExpiresAt,
			&item.RevokedAt, &item.RevocationReason, &item.UpdatedAt,
			&item.CanRevoke, &item.CanRestore, &total,
		); err != nil {
			return AdminEnrollmentPage{}, fmt.Errorf("scan admin enrollment: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return AdminEnrollmentPage{}, err
	}
	var summary AdminEnrollmentSummary
	if err := repository.pool.QueryRow(ctx, adminEnrollmentSelectCTE()+`
SELECT count(*)::int,
       count(*) FILTER (WHERE effective_status IN ('active', 'completed'))::int,
       count(*) FILTER (WHERE effective_status = 'expired')::int,
       count(*) FILTER (WHERE effective_status = 'revoked')::int,
       count(*) FILTER (WHERE source_kind = 'manual')::int
FROM projected`, query.Locale).Scan(&summary.Total, &summary.Active, &summary.Expired, &summary.Revoked, &summary.Manual); err != nil {
		return AdminEnrollmentPage{}, fmt.Errorf("query admin enrollment summary: %w", err)
	}
	lastPage := 1
	if total > 0 {
		lastPage = int(math.Ceil(float64(total) / float64(query.PerPage)))
	}
	return AdminEnrollmentPage{Items: items, Page: PageMetadata{CurrentPage: query.Page, LastPage: lastPage, PerPage: query.PerPage, Total: total}, Summary: summary}, nil
}

func (repository *PostgresRepository) ListEnrollmentOptions(ctx context.Context, kind, search, locale string) ([]EnrollmentOption, error) {
	search = strings.TrimSpace(search)
	items := make([]EnrollmentOption, 0, 20)
	if kind == "accounts" {
		rows, err := repository.pool.Query(ctx, `
SELECT account.id::text, account.display_name, COALESCE(account.username::text, '')
FROM identity.accounts account
WHERE account.status = 'active' AND account.deleted_at IS NULL
  AND account.display_name ILIKE '%' || $1 || '%'
ORDER BY lower(account.display_name), account.id
LIMIT 20`, search)
		if err != nil {
			return nil, fmt.Errorf("query enrollment account options: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var item EnrollmentOption
			if err := rows.Scan(&item.PublicID, &item.Label, &item.Meta); err != nil {
				return nil, err
			}
			items = append(items, item)
		}
		return items, rows.Err()
	}
	rows, err := repository.pool.Query(ctx, `
SELECT course.id::text, COALESCE(translation.title, ''), course.status
FROM learning.courses course
LEFT JOIN LATERAL (`+localizedCourseTranslationSQL("course.id", "$1")+`) translation ON true
WHERE course.deleted_at IS NULL
  AND COALESCE(translation.title, '') ILIKE '%' || $2 || '%'
ORDER BY lower(COALESCE(translation.title, '')), course.id
LIMIT 20`, normalizeLocale(locale), search)
	if err != nil {
		return nil, fmt.Errorf("query enrollment course options: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var item EnrollmentOption
		if err := rows.Scan(&item.PublicID, &item.Label, &item.Meta); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (repository *PostgresRepository) CreateManualEnrollment(ctx context.Context, actorID, requestID string, input AdminEnrollmentCreate) (AdminEnrollment, error) {
	payload := map[string]any{"course_public_id": input.CoursePublicID, "learner_public_id": input.LearnerPublicID, "access_expires_at": input.AccessExpiresAt}
	return repository.withEnrollmentIdempotency(ctx, actorID, "learning.enrollment.create", requestID, payload, func(tx pgx.Tx) (AdminEnrollment, error) {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1::text || ':' || $2::text, 0))`, input.CoursePublicID, input.LearnerPublicID); err != nil {
			return AdminEnrollment{}, err
		}
		var ownerID, teacherID string
		var accessDays *int
		if err := tx.QueryRow(ctx, `SELECT creator_id::text, teacher_id::text, access_days FROM learning.courses WHERE id = $1::uuid AND deleted_at IS NULL`, input.CoursePublicID).Scan(&ownerID, &teacherID, &accessDays); errors.Is(err, pgx.ErrNoRows) {
			return AdminEnrollment{}, ErrEnrollmentNotFound
		} else if err != nil {
			return AdminEnrollment{}, err
		}
		var accountExists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM identity.accounts WHERE id = $1::uuid AND status = 'active' AND deleted_at IS NULL)`, input.LearnerPublicID).Scan(&accountExists); err != nil {
			return AdminEnrollment{}, err
		}
		if !accountExists {
			return AdminEnrollment{}, ErrEnrollmentNotFound
		}
		if input.LearnerPublicID == ownerID || input.LearnerPublicID == teacherID {
			return AdminEnrollment{}, ErrEnrollmentOwner
		}
		if input.AccessExpiresAt != nil && !input.AccessExpiresAt.After(time.Now()) {
			return AdminEnrollment{}, ErrEnrollmentInvalid
		}
		if _, err := tx.Exec(ctx, `
UPDATE learning.enrollments
SET status = 'expired', status_changed_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP
WHERE account_id = $1::uuid AND course_id = $2::uuid
  AND status IN ('active', 'completed') AND access_expires_at <= CURRENT_TIMESTAMP`, input.LearnerPublicID, input.CoursePublicID); err != nil {
			return AdminEnrollment{}, err
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM learning.enrollments WHERE account_id = $1::uuid AND course_id = $2::uuid AND status IN ('active', 'completed') AND revoked_at IS NULL)`, input.LearnerPublicID, input.CoursePublicID).Scan(&exists); err != nil {
			return AdminEnrollment{}, err
		}
		if exists {
			return AdminEnrollment{}, ErrEnrollmentExists
		}
		expiresAt := input.AccessExpiresAt
		if expiresAt == nil && accessDays != nil && *accessDays > 0 {
			value := time.Now().UTC().AddDate(0, 0, *accessDays)
			expiresAt = &value
		}
		var enrollmentID string
		if err := tx.QueryRow(ctx, `
INSERT INTO learning.enrollments (
    account_id, course_id, source_kind, status, access_granted_at,
    access_expires_at, access_updated_by, status_changed_at
) VALUES ($1::uuid, $2::uuid, 'manual', 'active', CURRENT_TIMESTAMP,
          $3, $4::uuid, CURRENT_TIMESTAMP)
RETURNING id::text`, input.LearnerPublicID, input.CoursePublicID, expiresAt, actorID).Scan(&enrollmentID); err != nil {
			return AdminEnrollment{}, fmt.Errorf("create manual enrollment: %w", err)
		}
		if err := recordEnrollmentMutation(ctx, tx, actorID, enrollmentID, input.CoursePublicID, input.LearnerPublicID, "EnrollmentGranted", "learning.enrollment.granted", map[string]any{"source_kind": "manual", "status": "active", "access_expires_at": expiresAt}); err != nil {
			return AdminEnrollment{}, err
		}
		return loadAdminEnrollment(ctx, tx, enrollmentID, "fr")
	})
}

func (repository *PostgresRepository) RevokeEnrollment(ctx context.Context, actorID, enrollmentID, requestID string, input AdminEnrollmentRevoke) (AdminEnrollment, error) {
	reason := strings.TrimSpace(input.Reason)
	return repository.withEnrollmentIdempotency(ctx, actorID, "learning.enrollment.revoke", requestID, map[string]any{"enrollment_public_id": enrollmentID, "reason": reason}, func(tx pgx.Tx) (AdminEnrollment, error) {
		if reason == "" || len([]rune(reason)) > 500 {
			return AdminEnrollment{}, ErrEnrollmentInvalid
		}
		var courseID, learnerID, status string
		if err := tx.QueryRow(ctx, `SELECT course_id::text, account_id::text, status FROM learning.enrollments WHERE id = $1::uuid FOR UPDATE`, enrollmentID).Scan(&courseID, &learnerID, &status); errors.Is(err, pgx.ErrNoRows) {
			return AdminEnrollment{}, ErrEnrollmentNotFound
		} else if err != nil {
			return AdminEnrollment{}, err
		}
		if status != "revoked" {
			if _, err := tx.Exec(ctx, `UPDATE learning.enrollments SET status = 'revoked', revoked_at = CURRENT_TIMESTAMP, revoked_by = $2::uuid, revocation_reason = $3, status_changed_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP WHERE id = $1::uuid`, enrollmentID, actorID, reason); err != nil {
				return AdminEnrollment{}, err
			}
			if err := recordEnrollmentMutation(ctx, tx, actorID, enrollmentID, courseID, learnerID, "EnrollmentRevoked", "learning.enrollment.revoked", map[string]any{"status": "revoked", "reason": reason}); err != nil {
				return AdminEnrollment{}, err
			}
		}
		return loadAdminEnrollment(ctx, tx, enrollmentID, "fr")
	})
}

func (repository *PostgresRepository) RestoreEnrollment(ctx context.Context, actorID, enrollmentID, requestID string, input AdminEnrollmentRestore) (AdminEnrollment, error) {
	return repository.withEnrollmentIdempotency(ctx, actorID, "learning.enrollment.restore", requestID, map[string]any{"enrollment_public_id": enrollmentID, "access_expires_at": input.AccessExpiresAt}, func(tx pgx.Tx) (AdminEnrollment, error) {
		var courseID, learnerID, status string
		var accessDays *int
		var currentExpiresAt *time.Time
		if err := tx.QueryRow(ctx, `SELECT enrollment.course_id::text, enrollment.account_id::text, enrollment.status, course.access_days, enrollment.access_expires_at FROM learning.enrollments enrollment JOIN learning.courses course ON course.id = enrollment.course_id WHERE enrollment.id = $1::uuid FOR UPDATE OF enrollment`, enrollmentID).Scan(&courseID, &learnerID, &status, &accessDays, &currentExpiresAt); errors.Is(err, pgx.ErrNoRows) {
			return AdminEnrollment{}, ErrEnrollmentNotFound
		} else if err != nil {
			return AdminEnrollment{}, err
		}
		if (status == "active" || status == "completed") && (currentExpiresAt == nil || currentExpiresAt.After(time.Now())) {
			return loadAdminEnrollment(ctx, tx, enrollmentID, "fr")
		}
		var duplicate bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM learning.enrollments WHERE account_id = $1::uuid AND course_id = $2::uuid AND id <> $3::uuid AND status IN ('active', 'completed') AND revoked_at IS NULL AND (access_expires_at IS NULL OR access_expires_at > CURRENT_TIMESTAMP))`, learnerID, courseID, enrollmentID).Scan(&duplicate); err != nil {
			return AdminEnrollment{}, err
		}
		if duplicate {
			return AdminEnrollment{}, ErrEnrollmentExists
		}
		expiresAt := input.AccessExpiresAt
		if expiresAt != nil && !expiresAt.After(time.Now()) {
			return AdminEnrollment{}, ErrEnrollmentInvalid
		}
		if expiresAt == nil && accessDays != nil && *accessDays > 0 {
			value := time.Now().UTC().AddDate(0, 0, *accessDays)
			expiresAt = &value
		}
		if _, err := tx.Exec(ctx, `UPDATE learning.enrollments SET status = 'active', access_granted_at = CURRENT_TIMESTAMP, access_expires_at = $2, revoked_at = NULL, revoked_by = NULL, revocation_reason = NULL, access_updated_by = $3::uuid, status_changed_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP WHERE id = $1::uuid`, enrollmentID, expiresAt, actorID); err != nil {
			return AdminEnrollment{}, err
		}
		if err := recordEnrollmentMutation(ctx, tx, actorID, enrollmentID, courseID, learnerID, "EnrollmentRestored", "learning.enrollment.restored", map[string]any{"status": "active", "access_expires_at": expiresAt}); err != nil {
			return AdminEnrollment{}, err
		}
		return loadAdminEnrollment(ctx, tx, enrollmentID, "fr")
	})
}

func (repository *PostgresRepository) UpdateEnrollmentAccess(ctx context.Context, actorID, enrollmentID, requestID string, input AdminEnrollmentAccess) (AdminEnrollment, error) {
	return repository.withEnrollmentIdempotency(ctx, actorID, "learning.enrollment.access", requestID, map[string]any{"enrollment_public_id": enrollmentID, "access_expires_at": input.AccessExpiresAt, "unlimited": input.Unlimited}, func(tx pgx.Tx) (AdminEnrollment, error) {
		if input.Unlimited == (input.AccessExpiresAt != nil) || (input.AccessExpiresAt != nil && !input.AccessExpiresAt.After(time.Now())) {
			return AdminEnrollment{}, ErrEnrollmentInvalid
		}
		var courseID, learnerID, status string
		if err := tx.QueryRow(ctx, `SELECT course_id::text, account_id::text, status FROM learning.enrollments WHERE id = $1::uuid FOR UPDATE`, enrollmentID).Scan(&courseID, &learnerID, &status); errors.Is(err, pgx.ErrNoRows) {
			return AdminEnrollment{}, ErrEnrollmentNotFound
		} else if err != nil {
			return AdminEnrollment{}, err
		}
		if status == "revoked" {
			return AdminEnrollment{}, ErrEnrollmentInvalid
		}
		if _, err := tx.Exec(ctx, `UPDATE learning.enrollments SET access_expires_at = $2, status = CASE WHEN status = 'expired' THEN 'active' ELSE status END, access_updated_by = $3::uuid, status_changed_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP WHERE id = $1::uuid`, enrollmentID, input.AccessExpiresAt, actorID); err != nil {
			return AdminEnrollment{}, err
		}
		if err := recordEnrollmentMutation(ctx, tx, actorID, enrollmentID, courseID, learnerID, "EnrollmentAccessUpdated", "learning.enrollment.access_updated", map[string]any{"access_expires_at": input.AccessExpiresAt, "unlimited": input.Unlimited}); err != nil {
			return AdminEnrollment{}, err
		}
		return loadAdminEnrollment(ctx, tx, enrollmentID, "fr")
	})
}

func (repository *PostgresRepository) withEnrollmentIdempotency(ctx context.Context, actorID, scope, requestID string, payload any, mutation func(pgx.Tx) (AdminEnrollment, error)) (AdminEnrollment, error) {
	const maximumAttempts = 8
	var result AdminEnrollment
	var err error
	for attempt := 0; attempt < maximumAttempts; attempt++ {
		result, err = repository.withEnrollmentIdempotencyOnce(ctx, actorID, scope, requestID, payload, mutation)
		if err == nil || !isRetryableEnrollmentTransaction(err) {
			return result, err
		}
		timer := time.NewTimer(time.Duration(5*(1<<attempt)) * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return AdminEnrollment{}, ctx.Err()
		case <-timer.C:
		}
	}
	return result, err
}

func (repository *PostgresRepository) withEnrollmentIdempotencyOnce(ctx context.Context, actorID, scope, requestID string, payload any, mutation func(pgx.Tx) (AdminEnrollment, error)) (AdminEnrollment, error) {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return AdminEnrollment{}, err
	}
	digest := sha256.Sum256(encoded)
	requestHash := hex.EncodeToString(digest[:])
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return AdminEnrollment{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1::text || ':' || $2::text, 0))`, scope, requestID); err != nil {
		return AdminEnrollment{}, err
	}
	var storedHash, storedOwner string
	var responseBody []byte
	var completedAt *time.Time
	err = tx.QueryRow(ctx, `SELECT request_hash, COALESCE(owner_public_id::text, ''), response_body, completed_at FROM platform.idempotency_keys WHERE scope = $1 AND idempotency_key = $2`, scope, requestID).Scan(&storedHash, &storedOwner, &responseBody, &completedAt)
	if err == nil {
		if storedHash != requestHash || storedOwner != actorID {
			return AdminEnrollment{}, ErrEnrollmentIdempotency
		}
		if completedAt == nil || len(responseBody) == 0 {
			return AdminEnrollment{}, ErrEnrollmentIdempotency
		}
		var replay AdminEnrollment
		if err := json.Unmarshal(responseBody, &replay); err != nil {
			return AdminEnrollment{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return AdminEnrollment{}, err
		}
		return replay, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return AdminEnrollment{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform.idempotency_keys (scope, idempotency_key, request_hash, owner_public_id, expires_at) VALUES ($1, $2, $3, $4::uuid, CURRENT_TIMESTAMP + INTERVAL '24 hours')`, scope, requestID, requestHash, actorID); err != nil {
		return AdminEnrollment{}, err
	}
	result, err := mutation(tx)
	if err != nil {
		return AdminEnrollment{}, err
	}
	response, err := json.Marshal(result)
	if err != nil {
		return AdminEnrollment{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE platform.idempotency_keys SET response_status = 200, response_body = $3::jsonb, completed_at = CURRENT_TIMESTAMP WHERE scope = $1 AND idempotency_key = $2`, scope, requestID, response); err != nil {
		return AdminEnrollment{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return AdminEnrollment{}, err
	}
	return result, nil
}

func isRetryableEnrollmentTransaction(err error) bool {
	var postgresError *pgconn.PgError
	return errors.As(err, &postgresError) && (postgresError.Code == "40001" || postgresError.Code == "40P01")
}

func recordEnrollmentMutation(ctx context.Context, tx pgx.Tx, actorID, enrollmentID, courseID, learnerID, eventType, action string, changes map[string]any) error {
	encoded, err := json.Marshal(changes)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO platform.outbox_events (aggregate_type, aggregate_id, event_type, payload, metadata)
VALUES ('learning_enrollment', $1::text, $2::text, jsonb_build_object(
    'enrollment_public_id', $1::text, 'course_public_id', $3::text, 'learner_public_id', $4::text
), '{"contains_private_data":false}'::jsonb)`, enrollmentID, eventType, courseID, learnerID); err != nil {
		return fmt.Errorf("record enrollment event: %w", err)
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO platform.audit_events (actor_public_id, action, resource_type, resource_public_id, changes, context)
VALUES ($1::uuid, $2::text, 'learning_enrollment', $3::text, $4::jsonb,
        jsonb_build_object('course_public_id', $5::text, 'learner_public_id', $6::text))`, actorID, action, enrollmentID, encoded, courseID, learnerID); err != nil {
		return fmt.Errorf("audit enrollment mutation: %w", err)
	}
	return nil
}

func loadAdminEnrollment(ctx context.Context, tx pgx.Tx, enrollmentID, locale string) (AdminEnrollment, error) {
	var item AdminEnrollment
	err := tx.QueryRow(ctx, adminEnrollmentSelectCTE()+`
SELECT enrollment.id::text, enrollment.account_id::text, account.display_name,
       course.id::text, course.slug, enrollment.course_title,
       enrollment.source_kind, enrollment.effective_status,
       enrollment.access_granted_at, enrollment.access_expires_at,
       enrollment.revoked_at, COALESCE(enrollment.revocation_reason, ''),
       enrollment.updated_at,
       enrollment.effective_status IN ('active', 'completed'),
       enrollment.effective_status IN ('expired', 'revoked')
FROM projected enrollment
JOIN identity.accounts account ON account.id = enrollment.account_id
JOIN learning.courses course ON course.id = enrollment.course_id
WHERE enrollment.id = $2::uuid`, normalizeLocale(locale), enrollmentID).Scan(
		&item.PublicID, &item.LearnerPublicID, &item.LearnerName,
		&item.CoursePublicID, &item.CourseSlug, &item.CourseTitle,
		&item.SourceKind, &item.Status, &item.AccessGrantedAt, &item.AccessExpiresAt,
		&item.RevokedAt, &item.RevocationReason, &item.UpdatedAt,
		&item.CanRevoke, &item.CanRestore,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return AdminEnrollment{}, ErrEnrollmentNotFound
	}
	return item, err
}

func adminEnrollmentSelectCTE() string {
	return `
WITH projected AS (
    SELECT enrollment.*,
           COALESCE(translation.title, '') AS course_title,
           CASE
               WHEN enrollment.status IN ('active', 'completed')
                AND enrollment.access_expires_at IS NOT NULL
                AND enrollment.access_expires_at <= CURRENT_TIMESTAMP THEN 'expired'
               ELSE enrollment.status
           END AS effective_status
    FROM learning.enrollments enrollment
    JOIN learning.courses course ON course.id = enrollment.course_id
    LEFT JOIN LATERAL (` + localizedCourseTranslationSQL("course.id", "$1") + `) translation ON true
)`
}

func normalizeAdminEnrollmentQuery(query AdminEnrollmentQuery) AdminEnrollmentQuery {
	query.Search = strings.TrimSpace(query.Search)
	query.Course = strings.TrimSpace(query.Course)
	query.Locale = normalizeLocale(query.Locale)
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PerPage < 1 {
		query.PerPage = 12
	} else if query.PerPage > maximumPageSize {
		query.PerPage = maximumPageSize
	}
	return query
}
