package learning

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type assignmentQuerier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

type assignmentAccess struct {
	CourseID     string
	CourseSlug   string
	AssignmentID string
	InstructorID string
	LearnerID    string
	Title        string
	Description  string
	MaximumGrade float64
	PassGrade    float64
	AttemptLimit *int
	DeadlineAt   *time.Time
}

func (repository *PostgresRepository) ListAssignmentReviews(ctx context.Context, reviewerID string, query AssignmentReviewQuery) (AssignmentReviewPage, error) {
	query.Status = strings.TrimSpace(query.Status)
	query.Search = strings.TrimSpace(query.Search)
	query.Locale = normalizeLocale(query.Locale)
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PerPage < 1 {
		query.PerPage = defaultPageSize
	}
	if query.PerPage > maximumPageSize {
		query.PerPage = maximumPageSize
	}
	offset := (query.Page - 1) * query.PerPage
	rows, err := repository.pool.Query(ctx, `
SELECT attempt.id::text, assignment.chapter_item_id::text,
       course.id::text, course.slug, COALESCE(course_translation.title, ''),
       COALESCE(assignment_translation.title, ''), learner.id::text, learner.display_name,
       attempt.status, attempt.grade::float8,
       count(message.id) FILTER (
           WHERE message.sender_id = attempt.account_id
             AND message.message_kind = 'learner_submission'
       )::int,
       attempt.updated_at, attempt.graded_at,
       count(*) OVER()::int
FROM learning.assignment_attempts attempt
JOIN learning.assignments assignment
  ON assignment.chapter_item_id = attempt.assignment_item_id
 AND assignment.creator_id = $1::uuid AND assignment.status = 'active'
JOIN learning.chapter_items item ON item.id = assignment.chapter_item_id
JOIN learning.chapters chapter ON chapter.id = item.chapter_id
JOIN learning.courses course ON course.id = chapter.course_id AND course.deleted_at IS NULL
JOIN identity.accounts learner ON learner.id = attempt.account_id AND learner.deleted_at IS NULL
LEFT JOIN learning.assignment_messages message ON message.assignment_attempt_id = attempt.id
LEFT JOIN LATERAL (`+localizedCourseTranslationSQL("course.id", "$4")+`) course_translation ON true
LEFT JOIN LATERAL (`+localizedTranslationSQL("learning.assignment_translations", "chapter_item_id", "assignment.chapter_item_id", "$4", "title")+`) assignment_translation ON true
WHERE ($2::text = '' OR attempt.status = $2::text)
  AND ($3::text = '' OR strpos(lower(
      learner.display_name || ' ' || COALESCE(course_translation.title, '') || ' ' ||
      COALESCE(assignment_translation.title, '')
  ), lower($3::text)) > 0)
GROUP BY attempt.id, assignment.chapter_item_id, course.id,
         course_translation.title, assignment_translation.title, learner.id
ORDER BY attempt.updated_at DESC, attempt.id DESC
LIMIT $5 OFFSET $6`, reviewerID, query.Status, query.Search, query.Locale, query.PerPage, offset)
	if err != nil {
		return AssignmentReviewPage{}, fmt.Errorf("list assignment reviews: %w", err)
	}
	defer rows.Close()
	items := make([]AssignmentReviewItem, 0, query.PerPage)
	total := 0
	for rows.Next() {
		var item AssignmentReviewItem
		if err := rows.Scan(
			&item.AttemptPublicID, &item.AssignmentPublicID, &item.CoursePublicID,
			&item.CourseSlug, &item.CourseTitle, &item.AssignmentTitle,
			&item.LearnerPublicID, &item.LearnerName, &item.Status, &item.Grade,
			&item.AttemptsUsed, &item.UpdatedAt, &item.GradedAt, &total,
		); err != nil {
			return AssignmentReviewPage{}, fmt.Errorf("scan assignment review: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return AssignmentReviewPage{}, err
	}
	lastPage := 1
	if total > 0 {
		lastPage = (total + query.PerPage - 1) / query.PerPage
	}
	return AssignmentReviewPage{Items: items, Page: PageMetadata{
		CurrentPage: query.Page, LastPage: lastPage, PerPage: query.PerPage, Total: total,
	}}, nil
}

func (repository *PostgresRepository) GetAssignmentReview(ctx context.Context, reviewerID, itemID, attemptID, locale string) (AssignmentOverview, error) {
	access, _, err := repository.resolveAssignmentReview(ctx, repository.pool, reviewerID, itemID, attemptID, locale)
	if err != nil {
		return AssignmentOverview{}, err
	}
	return repository.loadAssignment(ctx, repository.pool, access.LearnerID, access)
}

func (repository *PostgresRepository) GetAssignment(ctx context.Context, accountID, courseIdentifier, itemID, locale string) (AssignmentOverview, error) {
	access, err := repository.resolveAssignmentAccess(ctx, repository.pool, accountID, courseIdentifier, itemID, locale)
	if err != nil {
		return AssignmentOverview{}, err
	}
	return repository.loadAssignment(ctx, repository.pool, accountID, access)
}

func (repository *PostgresRepository) SubmitAssignment(
	ctx context.Context,
	accountID, courseIdentifier, itemID, locale, requestID string,
	submission AssignmentSubmission,
) (AssignmentOverview, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return AssignmentOverview{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1::text || ':' || $2::text, 0))`, accountID, itemID); err != nil {
		return AssignmentOverview{}, fmt.Errorf("lock assignment submission: %w", err)
	}
	access, err := repository.resolveAssignmentAccess(ctx, tx, accountID, courseIdentifier, itemID, locale)
	if err != nil {
		return AssignmentOverview{}, err
	}

	var attemptID, status string
	err = tx.QueryRow(ctx, `
SELECT id::text, status
FROM learning.assignment_attempts
WHERE account_id = $1::uuid AND assignment_item_id = $2::uuid
FOR UPDATE`, accountID, access.AssignmentID).Scan(&attemptID, &status)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return AssignmentOverview{}, fmt.Errorf("lock assignment attempt: %w", err)
	}
	if err == nil {
		var replayedMessage, replayedChecksum, replayedName, replayedTitle string
		scanErr := tx.QueryRow(ctx, `
SELECT COALESCE(message, ''), COALESCE(checksum_sha256, ''),
       COALESCE(original_name, ''), COALESCE(file_title, '')
FROM learning.assignment_messages
WHERE assignment_attempt_id = $1::uuid AND sender_id = $2::uuid
  AND client_request_id = $3::uuid`, attemptID, accountID, requestID).Scan(
			&replayedMessage, &replayedChecksum, &replayedName, &replayedTitle,
		)
		if scanErr != nil && !errors.Is(scanErr, pgx.ErrNoRows) {
			return AssignmentOverview{}, fmt.Errorf("check assignment replay: %w", scanErr)
		}
		if scanErr == nil {
			expectedChecksum, expectedName, expectedTitle := "", "", ""
			if submission.Attachment != nil {
				expectedChecksum = submission.Attachment.Checksum
				expectedName = submission.Attachment.OriginalName
				expectedTitle = submission.Attachment.Title
			}
			if replayedMessage != strings.TrimSpace(submission.Message) || replayedChecksum != expectedChecksum ||
				replayedName != expectedName || replayedTitle != expectedTitle {
				return AssignmentOverview{}, ErrAssignmentIdempotency
			}
			overview, loadErr := repository.loadAssignment(ctx, tx, accountID, access)
			if loadErr != nil {
				return AssignmentOverview{}, loadErr
			}
			if commitErr := tx.Commit(ctx); commitErr != nil {
				return AssignmentOverview{}, commitErr
			}
			return overview, nil
		}
	}

	if access.DeadlineAt != nil && !access.DeadlineAt.After(time.Now()) {
		return AssignmentOverview{}, ErrAssignmentDeadline
	}
	if status == "passed" {
		return AssignmentOverview{}, ErrAssignmentPassed
	}
	var used int
	if attemptID != "" {
		if err := tx.QueryRow(ctx, `
SELECT count(*)::int
FROM learning.assignment_messages
WHERE assignment_attempt_id = $1::uuid AND sender_id = $2::uuid
  AND message_kind = 'learner_submission'`, attemptID, accountID).Scan(&used); err != nil {
			return AssignmentOverview{}, fmt.Errorf("count assignment submissions: %w", err)
		}
	}
	if access.AttemptLimit != nil && *access.AttemptLimit > 0 && used >= *access.AttemptLimit {
		return AssignmentOverview{}, ErrAssignmentLimit
	}

	if attemptID == "" {
		err = tx.QueryRow(ctx, `
INSERT INTO learning.assignment_attempts (
    assignment_item_id, account_id, instructor_id, status, grade,
    submitted_at, updated_at
) VALUES ($1::uuid, $2::uuid, $3::uuid, 'not_submitted', NULL, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
RETURNING id::text`, access.AssignmentID, accountID, access.InstructorID).Scan(&attemptID)
		if err != nil {
			return AssignmentOverview{}, fmt.Errorf("create assignment attempt: %w", err)
		}
	}

	var attachment AssignmentAttachmentInput
	if submission.Attachment != nil {
		attachment = *submission.Attachment
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO learning.assignment_messages (
    assignment_attempt_id, sender_id, message_kind, message, file_title,
    storage_disk, storage_path, original_name, mime_type, size_bytes,
    checksum_sha256, scan_status, client_request_id, created_at
) VALUES (
    $1::uuid, $2::uuid, 'learner_submission', NULLIF($3, ''), NULLIF($4, ''),
    NULLIF($5, ''), NULLIF($6, ''), NULLIF($7, ''), NULLIF($8, ''),
    NULLIF($9::bigint, 0), NULLIF($10, ''), NULLIF($11, ''), $12::uuid,
    CURRENT_TIMESTAMP
)`, attemptID, accountID, strings.TrimSpace(submission.Message), attachment.Title,
		attachment.StorageDisk, attachment.StoragePath, attachment.OriginalName,
		attachment.MIMEType, attachment.SizeBytes, attachment.Checksum,
		attachment.ScanStatus, requestID,
	); err != nil {
		return AssignmentOverview{}, fmt.Errorf("store assignment submission: %w", err)
	}
	if _, err := tx.Exec(ctx, `
UPDATE learning.assignment_attempts
SET status = 'pending', grade = NULL, submitted_at = CURRENT_TIMESTAMP,
    updated_at = CURRENT_TIMESTAMP, graded_at = NULL, reviewed_by = NULL
WHERE id = $1::uuid`, attemptID); err != nil {
		return AssignmentOverview{}, fmt.Errorf("mark assignment pending: %w", err)
	}

	if _, err := tx.Exec(ctx, `
INSERT INTO platform.outbox_events (aggregate_type, aggregate_id, event_type, payload, metadata)
VALUES ('assignment_attempt', $1::text, 'AssignmentSubmitted', jsonb_build_object(
    'account_public_id', $2::text, 'course_public_id', $3::text,
    'assignment_public_id', $4::text, 'attempt_public_id', $1::text,
    'submission_number', $5::integer
), '{"contains_private_data":false}'::jsonb)`, attemptID, accountID, access.CourseID, access.AssignmentID, used+1); err != nil {
		return AssignmentOverview{}, fmt.Errorf("record assignment submission event: %w", err)
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO platform.audit_events (actor_public_id, action, resource_type, resource_public_id, changes, context)
VALUES ($1::uuid, 'learning.assignment.submitted', 'assignment_attempt', $2,
        jsonb_build_object('submission_number', $3::integer, 'status', 'pending'),
        jsonb_build_object('course_public_id', $4::text, 'assignment_public_id', $5::text))`,
		accountID, attemptID, used+1, access.CourseID, access.AssignmentID,
	); err != nil {
		return AssignmentOverview{}, fmt.Errorf("audit assignment submission: %w", err)
	}

	overview, err := repository.loadAssignment(ctx, tx, accountID, access)
	if err != nil {
		return AssignmentOverview{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return AssignmentOverview{}, err
	}
	if submission.Attachment != nil {
		submission.Attachment.Persisted = true
	}
	return overview, nil
}

func (repository *PostgresRepository) GradeAssignment(
	ctx context.Context,
	reviewerID, itemID, attemptID, locale, requestID string,
	grade AssignmentGrade,
) (AssignmentOverview, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return AssignmentOverview{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1::text || ':' || $2::text, 0))`, attemptID, itemID); err != nil {
		return AssignmentOverview{}, fmt.Errorf("lock assignment review: %w", err)
	}
	access, lastRequestID, err := repository.resolveAssignmentReview(ctx, tx, reviewerID, itemID, attemptID, locale)
	if err != nil {
		return AssignmentOverview{}, err
	}
	if lastRequestID == requestID {
		var persistedGrade *float64
		var persistedFeedback string
		if scanErr := tx.QueryRow(ctx, `
SELECT attempt.grade::float8,
       COALESCE((
           SELECT message FROM learning.assignment_messages
           WHERE assignment_attempt_id = attempt.id AND sender_id = $2::uuid
             AND client_request_id = $3::uuid
           LIMIT 1
       ), '')
FROM learning.assignment_attempts attempt
WHERE attempt.id = $1::uuid`, attemptID, reviewerID, requestID).Scan(&persistedGrade, &persistedFeedback); scanErr != nil {
			return AssignmentOverview{}, fmt.Errorf("check assignment grade replay: %w", scanErr)
		}
		if persistedGrade == nil || *persistedGrade != grade.Grade || persistedFeedback != strings.TrimSpace(grade.Feedback) {
			return AssignmentOverview{}, ErrAssignmentIdempotency
		}
		overview, loadErr := repository.loadAssignment(ctx, tx, access.LearnerID, access)
		if loadErr != nil {
			return AssignmentOverview{}, loadErr
		}
		if commitErr := tx.Commit(ctx); commitErr != nil {
			return AssignmentOverview{}, commitErr
		}
		return overview, nil
	}
	if grade.Grade < 0 || grade.Grade > access.MaximumGrade {
		return AssignmentOverview{}, ErrAssignmentGrade
	}
	var submissions int
	if err := tx.QueryRow(ctx, `
SELECT count(*)::int FROM learning.assignment_messages
WHERE assignment_attempt_id = $1::uuid AND sender_id = $2::uuid
  AND message_kind = 'learner_submission'`, attemptID, access.LearnerID).Scan(&submissions); err != nil {
		return AssignmentOverview{}, fmt.Errorf("count reviewable assignment submissions: %w", err)
	}
	if submissions == 0 {
		return AssignmentOverview{}, ErrAssignmentNotFound
	}

	status := "not_passed"
	eventType := "AssignmentReviewed"
	if grade.Grade >= access.PassGrade {
		status = "passed"
		eventType = "AssignmentPassed"
	}
	if _, err := tx.Exec(ctx, `
UPDATE learning.assignment_attempts
SET status = $2, grade = $3, updated_at = CURRENT_TIMESTAMP,
    graded_at = CURRENT_TIMESTAMP, reviewed_by = $4::uuid,
    last_grade_request_id = $5::uuid
WHERE id = $1::uuid`, attemptID, status, grade.Grade, reviewerID, requestID); err != nil {
		return AssignmentOverview{}, fmt.Errorf("grade assignment: %w", err)
	}
	if strings.TrimSpace(grade.Feedback) != "" {
		if _, err := tx.Exec(ctx, `
INSERT INTO learning.assignment_messages (
    assignment_attempt_id, sender_id, message_kind, message,
    client_request_id, created_at
) VALUES ($1::uuid, $2::uuid, 'instructor_feedback', $3, $4::uuid, CURRENT_TIMESTAMP)`,
			attemptID, reviewerID, strings.TrimSpace(grade.Feedback), requestID,
		); err != nil {
			return AssignmentOverview{}, fmt.Errorf("store assignment feedback: %w", err)
		}
	}

	if status == "passed" {
		if _, err := tx.Exec(ctx, `
INSERT INTO learning.item_completions (account_id, chapter_item_id, source_kind, completed_at)
VALUES ($1::uuid, $2::uuid, 'assignment_passed', CURRENT_TIMESTAMP)
ON CONFLICT (account_id, chapter_item_id) DO UPDATE
SET completed_at = EXCLUDED.completed_at
WHERE learning.item_completions.source_kind = 'assignment_passed'`, access.LearnerID, access.AssignmentID); err != nil {
			return AssignmentOverview{}, fmt.Errorf("complete passed assignment item: %w", err)
		}
	} else if _, err := tx.Exec(ctx, `
DELETE FROM learning.item_completions
WHERE account_id = $1::uuid AND chapter_item_id = $2::uuid
  AND source_kind = 'assignment_passed'`, access.LearnerID, access.AssignmentID); err != nil {
		return AssignmentOverview{}, fmt.Errorf("reopen failed assignment item: %w", err)
	}

	if _, err := tx.Exec(ctx, `
INSERT INTO platform.outbox_events (aggregate_type, aggregate_id, event_type, payload, metadata)
VALUES ('assignment_attempt', $1::text, $2::text, jsonb_build_object(
    'account_public_id', $3::text, 'reviewer_public_id', $4::text,
    'course_public_id', $5::text, 'assignment_public_id', $6::text,
    'attempt_public_id', $1::text, 'status', $7::text, 'grade', $8::numeric
), '{"contains_private_data":false}'::jsonb)`, attemptID, eventType, access.LearnerID, reviewerID,
		access.CourseID, access.AssignmentID, status, grade.Grade,
	); err != nil {
		return AssignmentOverview{}, fmt.Errorf("record assignment review event: %w", err)
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO platform.audit_events (actor_public_id, action, resource_type, resource_public_id, changes, context)
VALUES ($1::uuid, 'learning.assignment.graded', 'assignment_attempt', $2,
        jsonb_build_object('status', $3::text, 'grade', $4::numeric),
        jsonb_build_object('course_public_id', $5::text, 'assignment_public_id', $6::text,
                           'learner_public_id', $7::text))`,
		reviewerID, attemptID, status, grade.Grade, access.CourseID, access.AssignmentID, access.LearnerID,
	); err != nil {
		return AssignmentOverview{}, fmt.Errorf("audit assignment review: %w", err)
	}
	if status == "passed" {
		progress, err := repository.completionProgress(ctx, tx, access.LearnerID, access.CourseID, access.AssignmentID, true)
		if err != nil {
			return AssignmentOverview{}, err
		}
		if progress.Progress >= 100 {
			if _, err := repository.ensureCourseCertificate(ctx, tx, access.LearnerID, access.CourseID); err != nil {
				return AssignmentOverview{}, err
			}
		}
	}

	overview, err := repository.loadAssignment(ctx, tx, access.LearnerID, access)
	if err != nil {
		return AssignmentOverview{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return AssignmentOverview{}, err
	}
	return overview, nil
}

func (repository *PostgresRepository) resolveAssignmentAccess(
	ctx context.Context,
	query assignmentQuerier,
	accountID, courseIdentifier, itemID, locale string,
) (assignmentAccess, error) {
	var access assignmentAccess
	err := query.QueryRow(ctx, `
SELECT course.id::text, course.slug, assignment.chapter_item_id::text,
       assignment.creator_id::text, $1::uuid::text,
       COALESCE(translation.title, ''), COALESCE(translation.description, ''),
       assignment.grade::float8, assignment.pass_grade::float8,
       assignment.attempt_limit,
       CASE WHEN assignment.deadline_days IS NULL OR assignment.deadline_days <= 0 THEN NULL
            ELSE enrollment.access_granted_at + make_interval(days => assignment.deadline_days) END
FROM learning.courses course
JOIN learning.chapters chapter ON chapter.course_id = course.id AND chapter.status = 'active'
JOIN learning.chapter_items item ON item.chapter_id = chapter.id AND item.item_type = 'assignment'
JOIN learning.assignments assignment ON assignment.chapter_item_id = item.id AND assignment.status = 'active'
JOIN LATERAL (
    SELECT access_granted_at
    FROM learning.enrollments value
    WHERE value.course_id = course.id AND value.account_id = $1::uuid
      AND value.status IN ('active', 'completed') AND value.revoked_at IS NULL
      AND (value.access_expires_at IS NULL OR value.access_expires_at > CURRENT_TIMESTAMP)
    ORDER BY value.access_granted_at DESC, value.id DESC LIMIT 1
) enrollment ON true
LEFT JOIN LATERAL (`+localizedTranslationSQL("learning.assignment_translations", "chapter_item_id", "assignment.chapter_item_id", "$4", "title, description")+`) translation ON true
WHERE course.deleted_at IS NULL AND course.status = 'active'
  AND (course.id::text = $2 OR course.slug = $2)
  AND item.id = $3::uuid
  AND enrollment.access_granted_at + make_interval(days => assignment.access_after_days) <= CURRENT_TIMESTAMP
LIMIT 1`, accountID, strings.TrimSpace(courseIdentifier), strings.TrimSpace(itemID), normalizeLocale(locale)).Scan(
		&access.CourseID, &access.CourseSlug, &access.AssignmentID, &access.InstructorID, &access.LearnerID,
		&access.Title, &access.Description, &access.MaximumGrade, &access.PassGrade,
		&access.AttemptLimit, &access.DeadlineAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return assignmentAccess{}, ErrAccessDenied
	}
	if err != nil {
		return assignmentAccess{}, fmt.Errorf("resolve assignment access: %w", err)
	}
	return access, nil
}

func (repository *PostgresRepository) resolveAssignmentReview(
	ctx context.Context,
	query assignmentQuerier,
	reviewerID, itemID, attemptID, locale string,
) (assignmentAccess, string, error) {
	var access assignmentAccess
	var lastRequestID *string
	err := query.QueryRow(ctx, `
SELECT course.id::text, course.slug, assignment.chapter_item_id::text,
       assignment.creator_id::text, attempt.account_id::text,
       COALESCE(translation.title, ''), COALESCE(translation.description, ''),
       assignment.grade::float8, assignment.pass_grade::float8,
       assignment.attempt_limit,
       CASE WHEN assignment.deadline_days IS NULL OR assignment.deadline_days <= 0 THEN NULL
            ELSE enrollment.access_granted_at + make_interval(days => assignment.deadline_days) END,
       attempt.last_grade_request_id::text
FROM learning.assignment_attempts attempt
JOIN learning.assignments assignment ON assignment.chapter_item_id = attempt.assignment_item_id
JOIN learning.chapter_items item ON item.id = assignment.chapter_item_id AND item.item_type = 'assignment'
JOIN learning.chapters chapter ON chapter.id = item.chapter_id
JOIN learning.courses course ON course.id = chapter.course_id
LEFT JOIN LATERAL (
    SELECT access_granted_at FROM learning.enrollments value
    WHERE value.course_id = course.id AND value.account_id = attempt.account_id
    ORDER BY value.access_granted_at DESC, value.id DESC LIMIT 1
) enrollment ON true
LEFT JOIN LATERAL (`+localizedTranslationSQL("learning.assignment_translations", "chapter_item_id", "assignment.chapter_item_id", "$4", "title, description")+`) translation ON true
WHERE attempt.id = $1::uuid AND item.id = $2::uuid
  AND assignment.creator_id = $3::uuid AND assignment.status = 'active'
FOR UPDATE OF attempt`, attemptID, strings.TrimSpace(itemID), reviewerID, normalizeLocale(locale)).Scan(
		&access.CourseID, &access.CourseSlug, &access.AssignmentID, &access.InstructorID, &access.LearnerID,
		&access.Title, &access.Description, &access.MaximumGrade, &access.PassGrade,
		&access.AttemptLimit, &access.DeadlineAt, &lastRequestID,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return assignmentAccess{}, "", ErrAssignmentNotFound
	}
	if err != nil {
		return assignmentAccess{}, "", fmt.Errorf("resolve assignment review: %w", err)
	}
	if lastRequestID == nil {
		return access, "", nil
	}
	return access, *lastRequestID, nil
}

func (repository *PostgresRepository) loadAssignment(
	ctx context.Context,
	query assignmentQuerier,
	accountID string,
	access assignmentAccess,
) (AssignmentOverview, error) {
	overview := AssignmentOverview{
		AssignmentPublicID: access.AssignmentID,
		CoursePublicID:     access.CourseID,
		CourseSlug:         access.CourseSlug,
		Title:              access.Title,
		Description:        plainText(access.Description),
		MaximumGrade:       access.MaximumGrade,
		PassGrade:          access.PassGrade,
		AttemptLimit:       access.AttemptLimit,
		DeadlineAt:         access.DeadlineAt,
		Status:             "not_submitted",
		Messages:           make([]AssignmentMessage, 0),
		Resources:          make([]AssignmentResource, 0),
	}
	if access.DeadlineAt != nil {
		overview.DeadlineExpired = !access.DeadlineAt.After(time.Now())
	}

	var updatedAt time.Time
	err := query.QueryRow(ctx, `
SELECT attempt.id::text, attempt.status, attempt.grade::float8, attempt.updated_at,
       count(message.id) FILTER (
           WHERE message.sender_id = $1::uuid AND message.message_kind = 'learner_submission'
       )::int
FROM learning.assignment_attempts attempt
LEFT JOIN learning.assignment_messages message ON message.assignment_attempt_id = attempt.id
WHERE attempt.account_id = $1::uuid AND attempt.assignment_item_id = $2::uuid
GROUP BY attempt.id`, accountID, access.AssignmentID).Scan(
		&overview.AttemptPublicID, &overview.Status, &overview.Grade, &updatedAt, &overview.AttemptsUsed,
	)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return AssignmentOverview{}, fmt.Errorf("load assignment attempt: %w", err)
	}
	if err == nil {
		overview.UpdatedAt = &updatedAt
	}

	if access.AttemptLimit != nil && *access.AttemptLimit > 0 {
		remaining := *access.AttemptLimit - overview.AttemptsUsed
		if remaining < 0 {
			remaining = 0
		}
		overview.AttemptsRemaining = &remaining
	}
	overview.CanSubmit = !overview.DeadlineExpired && overview.Status != "passed" &&
		(access.AttemptLimit == nil || *access.AttemptLimit <= 0 || overview.AttemptsUsed < *access.AttemptLimit)

	if overview.AttemptPublicID != "" {
		rows, err := query.Query(ctx, `
SELECT message.id::text, message.sender_id::text, sender.display_name,
       CASE WHEN message.sender_id = $2::uuid THEN 'learner' ELSE 'instructor' END,
       message.message_kind, message.message,
       COALESCE(message.original_name, message.file_title, ''),
       message.storage_path IS NOT NULL AND message.scan_status = 'ready',
       COALESCE(message.mime_type, ''), COALESCE(message.size_bytes, 0),
       message.created_at
FROM learning.assignment_messages message
JOIN identity.accounts sender ON sender.id = message.sender_id
WHERE message.assignment_attempt_id = $1::uuid
ORDER BY message.created_at, message.id`, overview.AttemptPublicID, accountID)
		if err != nil {
			return AssignmentOverview{}, fmt.Errorf("load assignment messages: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var message AssignmentMessage
			var body *string
			if err := rows.Scan(
				&message.PublicID, &message.SenderPublicID, &message.SenderName,
				&message.SenderRole, &message.Kind, &body, &message.AttachmentName,
				&message.AttachmentReady, &message.AttachmentMIME, &message.AttachmentSize,
				&message.CreatedAt,
			); err != nil {
				return AssignmentOverview{}, fmt.Errorf("scan assignment message: %w", err)
			}
			if body != nil {
				message.Message = plainText(*body)
			}
			if message.AttachmentReady {
				message.DownloadPath = "/api/v3/assignments/messages/" + message.PublicID + "/attachment"
			}
			overview.Messages = append(overview.Messages, message)
		}
		if err := rows.Err(); err != nil {
			return AssignmentOverview{}, err
		}
	}
	resourceRows, err := query.Query(ctx, `
SELECT resource.id::text, resource.title, resource.original_name,
       COALESCE(resource.mime_type, ''), COALESCE(resource.size_bytes, 0),
       resource.scan_status = 'ready', resource.created_at
FROM learning.assignment_resources resource
WHERE resource.assignment_item_id = $1::uuid
  AND resource.status = 'active' AND resource.deleted_at IS NULL
ORDER BY resource.display_order, resource.id`, access.AssignmentID)
	if err != nil {
		return AssignmentOverview{}, fmt.Errorf("load assignment resources: %w", err)
	}
	defer resourceRows.Close()
	for resourceRows.Next() {
		var resource AssignmentResource
		if err := resourceRows.Scan(
			&resource.PublicID, &resource.Title, &resource.OriginalName,
			&resource.MIMEType, &resource.SizeBytes, &resource.Ready, &resource.CreatedAt,
		); err != nil {
			return AssignmentOverview{}, fmt.Errorf("scan assignment resource: %w", err)
		}
		if resource.Ready {
			resource.DownloadPath = "/api/v3/assignments/resources/" + resource.PublicID + "/attachment"
		}
		overview.Resources = append(overview.Resources, resource)
	}
	if err := resourceRows.Err(); err != nil {
		return AssignmentOverview{}, err
	}
	progress, err := repository.completionProgress(ctx, query, accountID, access.CourseID, access.AssignmentID, overview.Status == "passed")
	if err != nil {
		return AssignmentOverview{}, err
	}
	overview.Progress = &progress
	return overview, nil
}

func (repository *PostgresRepository) GetAssignmentAttachment(
	ctx context.Context,
	accountID string,
	privileged bool,
	kind string,
	publicID string,
) (AssignmentAttachmentDownload, error) {
	var attachment AssignmentAttachmentDownload
	var row pgx.Row
	switch kind {
	case "messages":
		row = repository.pool.QueryRow(ctx, `
SELECT COALESCE(message.original_name, message.file_title, 'attachment'),
       message.storage_disk, message.storage_path, COALESCE(message.mime_type, ''),
       COALESCE(message.size_bytes, 0)
FROM learning.assignment_messages message
JOIN learning.assignment_attempts attempt ON attempt.id = message.assignment_attempt_id
JOIN learning.assignments assignment ON assignment.chapter_item_id = attempt.assignment_item_id
WHERE message.id = $1::uuid AND message.scan_status = 'ready'
  AND message.storage_disk IS NOT NULL AND message.storage_path IS NOT NULL
  AND ($3::boolean OR attempt.account_id = $2::uuid OR assignment.creator_id = $2::uuid)
LIMIT 1`, publicID, accountID, privileged)
	case "resources":
		row = repository.pool.QueryRow(ctx, `
SELECT resource.original_name, resource.storage_disk, resource.storage_path,
       COALESCE(resource.mime_type, ''), COALESCE(resource.size_bytes, 0)
FROM learning.assignment_resources resource
JOIN learning.assignments assignment ON assignment.chapter_item_id = resource.assignment_item_id
JOIN learning.chapter_items item ON item.id = assignment.chapter_item_id
JOIN learning.chapters chapter ON chapter.id = item.chapter_id
WHERE resource.id = $1::uuid AND resource.scan_status = 'ready'
  AND resource.status = 'active' AND resource.deleted_at IS NULL
  AND assignment.status = 'active'
  AND ($3::boolean OR assignment.creator_id = $2::uuid OR EXISTS (
      SELECT 1 FROM learning.enrollments enrollment
      WHERE enrollment.account_id = $2::uuid AND enrollment.course_id = chapter.course_id
        AND enrollment.status IN ('active', 'completed') AND enrollment.revoked_at IS NULL
        AND (enrollment.access_expires_at IS NULL OR enrollment.access_expires_at > CURRENT_TIMESTAMP)
  ))
LIMIT 1`, publicID, accountID, privileged)
	default:
		return AssignmentAttachmentDownload{}, ErrAssignmentAttachment
	}
	if err := row.Scan(
		&attachment.OriginalName, &attachment.StorageDisk, &attachment.StoragePath,
		&attachment.MIMEType, &attachment.SizeBytes,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AssignmentAttachmentDownload{}, ErrAssignmentAttachment
		}
		return AssignmentAttachmentDownload{}, fmt.Errorf("load assignment attachment: %w", err)
	}
	return attachment, nil
}
