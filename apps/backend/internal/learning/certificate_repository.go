package learning

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type certificateQuerier interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

func (repository *PostgresRepository) ListCertificates(ctx context.Context, accountID string, query CertificateQuery) (CertificatePage, error) {
	query.Kind = strings.TrimSpace(query.Kind)
	query.Status = strings.TrimSpace(query.Status)
	query.Search = strings.TrimSpace(query.Search)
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
	rows, err := repository.pool.Query(ctx, certificateSelectSQL()+`
WHERE certificate.account_id = $1::uuid
  AND ($2::text = '' OR certificate.kind = $2::text)
  AND ($3::text = '' OR certificate.status = $3::text)
  AND ($4::text = '' OR strpos(lower(
      certificate.title || ' ' || certificate.issuer_name || ' ' || certificate.verification_code::text
  ), lower($4::text)) > 0)
ORDER BY certificate.issued_at DESC, certificate.id DESC
LIMIT $5 OFFSET $6`, accountID, query.Kind, query.Status, query.Search, query.PerPage, offset)
	if err != nil {
		return CertificatePage{}, fmt.Errorf("list certificates: %w", err)
	}
	defer rows.Close()
	items := make([]CertificateSummary, 0, query.PerPage)
	total := 0
	for rows.Next() {
		item, count, err := scanCertificate(rows)
		if err != nil {
			return CertificatePage{}, fmt.Errorf("scan certificate: %w", err)
		}
		total = count
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return CertificatePage{}, err
	}
	lastPage := 1
	if total > 0 {
		lastPage = (total + query.PerPage - 1) / query.PerPage
	}
	return CertificatePage{Items: items, Page: PageMetadata{
		CurrentPage: query.Page, LastPage: lastPage, PerPage: query.PerPage, Total: total,
	}}, nil
}

func (repository *PostgresRepository) FindCertificate(ctx context.Context, verificationCode string) (CertificateSummary, error) {
	item, _, err := scanCertificate(repository.pool.QueryRow(ctx, certificateSelectSQL()+`
WHERE certificate.verification_code = $1::uuid
LIMIT 1`, strings.TrimSpace(verificationCode)))
	if errors.Is(err, pgx.ErrNoRows) {
		return CertificateSummary{}, ErrCertificateNotFound
	}
	if err != nil {
		return CertificateSummary{}, fmt.Errorf("find certificate: %w", err)
	}
	return item, nil
}

func (repository *PostgresRepository) loadCertificatesForCourse(ctx context.Context, query certificateQuerier, accountID, courseID string) ([]CertificateSummary, error) {
	rows, err := query.Query(ctx, certificateSelectSQL()+`
WHERE certificate.account_id = $1::uuid AND certificate.course_id = $2::uuid
ORDER BY certificate.issued_at, certificate.id`, accountID, courseID)
	if err != nil {
		return nil, fmt.Errorf("load course certificates: %w", err)
	}
	defer rows.Close()
	items := make([]CertificateSummary, 0)
	for rows.Next() {
		item, _, err := scanCertificate(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (repository *PostgresRepository) loadCourseCertificateMap(ctx context.Context, query certificateQuerier, accountID string) (map[string]CertificateSummary, error) {
	rows, err := query.Query(ctx, certificateSelectSQL()+`
WHERE certificate.account_id = $1::uuid AND certificate.kind = 'course'
ORDER BY certificate.issued_at DESC, certificate.id DESC`, accountID)
	if err != nil {
		return nil, fmt.Errorf("load enrolled course certificates: %w", err)
	}
	defer rows.Close()
	items := make(map[string]CertificateSummary)
	for rows.Next() {
		item, _, err := scanCertificate(rows)
		if err != nil {
			return nil, err
		}
		if _, exists := items[item.CoursePublicID]; !exists {
			items[item.CoursePublicID] = item
		}
	}
	return items, rows.Err()
}

func (repository *PostgresRepository) ensureCourseCertificate(ctx context.Context, query certificateQuerier, accountID, courseID string) (*CertificateSummary, error) {
	row := query.QueryRow(ctx, `
WITH eligible AS (
    SELECT course.id, course.slug, course.teacher_id, course.certificate_enabled,
           COALESCE((
               SELECT translation.title FROM learning.course_translations translation
               WHERE translation.course_id = course.id
               ORDER BY CASE translation.locale WHEN 'fr' THEN 0 WHEN 'en' THEN 1 ELSE 2 END,
                        translation.id LIMIT 1
           ), course.slug) AS title,
           count(item.id)::int AS total_items,
           count(completion.id)::int AS completed_items
    FROM learning.courses course
    JOIN learning.chapters chapter ON chapter.course_id = course.id AND chapter.status = 'active'
    JOIN learning.chapter_items item ON item.chapter_id = chapter.id
    LEFT JOIN learning.item_completions completion
      ON completion.chapter_item_id = item.id AND completion.account_id = $1::uuid
    WHERE course.id = $2::uuid AND course.status = 'active' AND course.deleted_at IS NULL
    GROUP BY course.id
), inserted AS (
    INSERT INTO learning.certificates (
        account_id, course_id, kind, status, title, learner_name,
        issuer_name, issued_at, metadata
    )
    SELECT $1::uuid, eligible.id, 'course', 'active', eligible.title,
           learner.display_name, teacher.display_name, CURRENT_TIMESTAMP,
           jsonb_build_object('progress_percent', 100, 'source', 'course_completion')
    FROM eligible
    JOIN identity.accounts learner ON learner.id = $1::uuid AND learner.deleted_at IS NULL
    JOIN identity.accounts teacher ON teacher.id = eligible.teacher_id AND teacher.deleted_at IS NULL
    WHERE eligible.certificate_enabled AND eligible.total_items > 0
      AND eligible.completed_items = eligible.total_items
    ON CONFLICT (account_id, course_id) WHERE kind = 'course' DO NOTHING
    RETURNING id::text
)
SELECT id FROM inserted`, accountID, courseID)
	var insertedID string
	err := row.Scan(&insertedID)
	created := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("issue course certificate: %w", err)
	}
	if created {
		if err := repository.recordCertificateIssued(ctx, query, accountID, insertedID, courseID, "course"); err != nil {
			return nil, err
		}
	}
	item, _, err := scanCertificate(query.QueryRow(ctx, certificateSelectSQL()+`
WHERE certificate.account_id = $1::uuid AND certificate.course_id = $2::uuid
  AND certificate.kind = 'course'
LIMIT 1`, accountID, courseID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load issued course certificate: %w", err)
	}
	return &item, nil
}

func (repository *PostgresRepository) ensureQuizCertificate(ctx context.Context, query certificateQuerier, accountID, quizItemID, attemptID string) (*CertificateSummary, error) {
	var insertedID string
	err := query.QueryRow(ctx, `
WITH facts AS (
    SELECT quiz.chapter_item_id, quiz.certificate_enabled, attempt.user_grade,
           course.id AS course_id, course.slug, course.teacher_id,
           COALESCE((
               SELECT translation.title FROM learning.quiz_translations translation
               WHERE translation.chapter_item_id = quiz.chapter_item_id
               ORDER BY CASE translation.locale WHEN 'fr' THEN 0 WHEN 'en' THEN 1 ELSE 2 END,
                        translation.id LIMIT 1
           ), course.slug) AS title
    FROM learning.quiz_attempts attempt
    JOIN learning.quizzes quiz ON quiz.chapter_item_id = attempt.quiz_item_id AND quiz.status = 'active'
    JOIN learning.chapter_items item ON item.id = quiz.chapter_item_id
    JOIN learning.chapters chapter ON chapter.id = item.chapter_id
    JOIN learning.courses course ON course.id = chapter.course_id AND course.status = 'active' AND course.deleted_at IS NULL
    WHERE attempt.id = $3::uuid AND attempt.account_id = $1::uuid
      AND attempt.quiz_item_id = $2::uuid AND attempt.status = 'passed'
), inserted AS (
    INSERT INTO learning.certificates (
        account_id, course_id, quiz_item_id, quiz_attempt_id, kind, status,
        title, learner_name, issuer_name, grade, issued_at, metadata
    )
    SELECT $1::uuid, facts.course_id, facts.chapter_item_id, $3::uuid,
           'quiz', 'active', facts.title, learner.display_name,
           teacher.display_name, facts.user_grade, CURRENT_TIMESTAMP,
           jsonb_build_object('source', 'quiz_passed')
    FROM facts
    JOIN identity.accounts learner ON learner.id = $1::uuid AND learner.deleted_at IS NULL
    JOIN identity.accounts teacher ON teacher.id = facts.teacher_id AND teacher.deleted_at IS NULL
    WHERE facts.certificate_enabled
    ON CONFLICT (account_id, quiz_attempt_id) WHERE kind = 'quiz' DO NOTHING
    RETURNING id::text
)
SELECT id FROM inserted`, accountID, quizItemID, attemptID).Scan(&insertedID)
	created := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("issue quiz certificate: %w", err)
	}
	if created {
		if err := repository.recordCertificateIssued(ctx, query, accountID, insertedID, quizItemID, "quiz"); err != nil {
			return nil, err
		}
	}
	item, _, err := scanCertificate(query.QueryRow(ctx, certificateSelectSQL()+`
WHERE certificate.account_id = $1::uuid AND certificate.quiz_attempt_id = $2::uuid
  AND certificate.kind = 'quiz'
LIMIT 1`, accountID, attemptID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load issued quiz certificate: %w", err)
	}
	return &item, nil
}

func (repository *PostgresRepository) recordCertificateIssued(ctx context.Context, query certificateQuerier, accountID, certificateID, subjectID, kind string) error {
	if _, err := query.Exec(ctx, `
INSERT INTO platform.outbox_events (aggregate_type, aggregate_id, event_type, payload, metadata)
VALUES ('certificate', $1::text, 'CertificateIssued', jsonb_build_object(
    'account_public_id', $2::text, 'certificate_public_id', $1::text,
    'subject_public_id', $3::text, 'kind', $4::text
), '{"contains_private_data":false}'::jsonb)`, certificateID, accountID, subjectID, kind); err != nil {
		return fmt.Errorf("record certificate event: %w", err)
	}
	if _, err := query.Exec(ctx, `
INSERT INTO platform.audit_events (actor_public_id, action, resource_type, resource_public_id, changes, context)
VALUES ($1::uuid, 'learning.certificate.issued', 'certificate', $2,
        jsonb_build_object('kind', $3::text),
        jsonb_build_object('subject_public_id', $4::text))`, accountID, certificateID, kind, subjectID); err != nil {
		return fmt.Errorf("audit certificate issue: %w", err)
	}
	return nil
}

func certificateSelectSQL() string {
	return `
SELECT certificate.id::text, certificate.verification_code::text,
       certificate.kind, certificate.status, certificate.title,
       certificate.learner_name, certificate.issuer_name,
       COALESCE(certificate.course_id::text, ''), COALESCE(course.slug, ''),
       COALESCE(certificate.quiz_item_id::text, ''), certificate.grade::float8,
       certificate.issued_at, certificate.revoked_at,
       COALESCE(certificate.revocation_reason, ''),
       '/certificate_validation/' || certificate.verification_code::text,
       '/certificates/' || certificate.verification_code::text || '/print',
       count(*) OVER()::int
FROM learning.certificates certificate
LEFT JOIN learning.courses course ON course.id = certificate.course_id
`
}

type certificateScanner interface {
	Scan(...any) error
}

func scanCertificate(row certificateScanner) (CertificateSummary, int, error) {
	var item CertificateSummary
	var total int
	err := row.Scan(
		&item.PublicID, &item.VerificationCode, &item.Kind, &item.Status,
		&item.Title, &item.LearnerName, &item.IssuerName, &item.CoursePublicID,
		&item.CourseSlug, &item.QuizPublicID, &item.Grade, &item.IssuedAt,
		&item.RevokedAt, &item.RevocationReason, &item.VerificationPath,
		&item.PrintPath, &total,
	)
	return item, total, err
}
