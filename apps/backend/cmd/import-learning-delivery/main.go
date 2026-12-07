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

type importStep struct {
	name string
	sql  string
}

func main() {
	runID := flag.String("run", "", "loaded/reconciled migration run UUID")
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg := config.Load()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	pool, err := pgxpool.New(ctx, cfg.PostgresURL)
	if err != nil {
		logger.Error("open PostgreSQL pool", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	selectedRun, generatedAt, err := resolveRun(ctx, pool, strings.TrimSpace(*runID))
	if err != nil {
		logger.Error("resolve migration run", "error", err)
		os.Exit(1)
	}
	if err := importDelivery(ctx, pool, selectedRun, generatedAt, logger); err != nil {
		logger.Error("import learning delivery", "run_id", selectedRun, "error", err)
		os.Exit(1)
	}
	logger.Info("learning delivery imported", "run_id", selectedRun, "generated_at", generatedAt)
}

func resolveRun(ctx context.Context, pool *pgxpool.Pool, requested string) (string, time.Time, error) {
	query := `SELECT run.id::text, run.generated_at
FROM migration.runs run
WHERE run.status IN ('loaded', 'reconciled')
  AND EXISTS (SELECT 1 FROM migration.active_source_rows row WHERE row.run_id = run.id)`
	arguments := []any{}
	if requested != "" {
		query += ` AND run.id = $1::uuid`
		arguments = append(arguments, requested)
	}
	query += ` ORDER BY run.started_at DESC LIMIT 1`
	var id string
	var generatedAt time.Time
	if err := pool.QueryRow(ctx, query, arguments...).Scan(&id, &generatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", time.Time{}, errors.New("no loaded or reconciled migration run is available")
		}
		return "", time.Time{}, err
	}
	return id, generatedAt, nil
}

func importDelivery(ctx context.Context, pool *pgxpool.Pool, runID string, generatedAt time.Time, logger *slog.Logger) error {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('learning-delivery-import'))`); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `SET LOCAL TIME ZONE 'UTC'`); err != nil {
		return err
	}
	for _, step := range importSteps() {
		arguments := []any{}
		if strings.Contains(step.sql, "$1") {
			arguments = append(arguments, runID)
			if strings.Contains(step.sql, "$2") {
				arguments = append(arguments, generatedAt)
			}
		}
		result, err := tx.Exec(ctx, step.sql, arguments...)
		if err != nil {
			return fmt.Errorf("import %s: %w", step.name, err)
		}
		logger.Info("learning delivery table imported", "step", step.name, "affected", result.RowsAffected())
	}
	if err := reconcile(ctx, tx, runID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func importSteps() []importStep {
	return []importStep{
		{"enrollments", `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id = $1::uuid AND table_name = 'sales' AND NULLIF(payload->>'webinar_id', '') IS NOT NULL
)
INSERT INTO learning.enrollments (
    id, legacy_sale_id, account_id, course_id, source_kind, status,
    access_granted_at, access_expires_at, revoked_at, created_at, updated_at
)
SELECT md5('learning-enrollment:' || (payload->>'id'))::uuid,
       (payload->>'id')::bigint, account.id, course.id,
       CASE
           WHEN COALESCE((payload->>'manual_added')::integer, 0) <> 0 THEN 'manual'
           WHEN COALESCE(NULLIF(payload->>'amount', '')::numeric, 0) = 0 THEN 'free'
           WHEN payload->>'payment_method' = 'subscribe' THEN 'subscription'
           ELSE 'purchase'
       END,
       CASE
           WHEN NULLIF(payload->>'refund_at', '') IS NOT NULL
             OR COALESCE((payload->>'access_to_purchased_item')::integer, 1) = 0 THEN 'revoked'
           ELSE 'active'
       END,
       COALESCE(to_timestamp(NULLIF(payload->>'created_at', '')::double precision), $2::timestamptz),
       CASE WHEN course.access_days IS NULL OR course.access_days = 0 THEN NULL
            ELSE COALESCE(to_timestamp(NULLIF(payload->>'created_at', '')::double precision), $2::timestamptz)
                 + make_interval(days => course.access_days) END,
       CASE WHEN NULLIF(payload->>'refund_at', '') IS NULL THEN NULL
            ELSE to_timestamp((payload->>'refund_at')::double precision) END,
       COALESCE(to_timestamp(NULLIF(payload->>'created_at', '')::double precision), $2::timestamptz),
       $2::timestamptz
FROM source
JOIN identity.accounts account ON account.legacy_id = (payload->>'buyer_id')::bigint
JOIN learning.courses course ON course.legacy_id = (payload->>'webinar_id')::bigint
ON CONFLICT (legacy_sale_id) DO UPDATE SET
    account_id = EXCLUDED.account_id, course_id = EXCLUDED.course_id,
    source_kind = EXCLUDED.source_kind, status = EXCLUDED.status,
    access_granted_at = EXCLUDED.access_granted_at,
    access_expires_at = EXCLUDED.access_expires_at,
    revoked_at = EXCLUDED.revoked_at, updated_at = EXCLUDED.updated_at`},
		{"text_lessons", `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id = $1::uuid AND table_name = 'text_lessons'
)
INSERT INTO learning.text_lessons (
    chapter_item_id, legacy_id, creator_id, status, accessibility,
    study_time_minutes, access_after_days, check_previous_parts, image, created_at, updated_at
)
SELECT item.id, (payload->>'id')::bigint, creator.id,
       COALESCE(NULLIF(payload->>'status', ''), 'active'), NULLIF(payload->>'accessibility', ''),
       NULLIF(payload->>'study_time', '')::integer,
       GREATEST(0, COALESCE(NULLIF(payload->>'access_after_day', '')::integer, 0)),
       COALESCE((payload->>'check_previous_parts')::integer, 0) <> 0,
       NULLIF(payload->>'image', ''),
       COALESCE(to_timestamp(NULLIF(payload->>'created_at', '')::double precision), $2::timestamptz),
       COALESCE(to_timestamp(NULLIF(payload->>'updated_at', '')::double precision), to_timestamp(NULLIF(payload->>'created_at', '')::double precision), $2::timestamptz)
FROM source
JOIN learning.chapter_items item ON item.item_type = 'text_lesson' AND item.item_legacy_id = (payload->>'id')::bigint
JOIN identity.accounts creator ON creator.legacy_id = (payload->>'creator_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET
    chapter_item_id = EXCLUDED.chapter_item_id, creator_id = EXCLUDED.creator_id,
    status = EXCLUDED.status, accessibility = EXCLUDED.accessibility,
    study_time_minutes = EXCLUDED.study_time_minutes, access_after_days = EXCLUDED.access_after_days,
    check_previous_parts = EXCLUDED.check_previous_parts, image = EXCLUDED.image,
    updated_at = EXCLUDED.updated_at`},
		{"text_lesson_translations", `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id = $1::uuid AND table_name = 'text_lesson_translations'
)
INSERT INTO learning.text_lesson_translations
    (id, legacy_id, chapter_item_id, locale, title, summary, content_html)
SELECT md5('learning-text-translation:' || (payload->>'id'))::uuid,
       (payload->>'id')::bigint, lesson.chapter_item_id, payload->>'locale', payload->>'title',
       NULLIF(payload->>'summary', ''), NULLIF(payload->>'content', '')
FROM source JOIN learning.text_lessons lesson ON lesson.legacy_id = (payload->>'text_lesson_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET
    chapter_item_id = EXCLUDED.chapter_item_id, locale = EXCLUDED.locale,
    title = EXCLUDED.title, summary = EXCLUDED.summary, content_html = EXCLUDED.content_html`},
		{"course_files", `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id = $1::uuid AND table_name = 'files'
)
INSERT INTO learning.course_files (
    chapter_item_id, legacy_id, creator_id, accessibility, downloadable,
    source_kind, storage_disk, storage_path, external_url, original_name,
    volume_label, file_type, online_viewer, access_after_days,
    check_previous_parts, scan_status, status, created_at, updated_at, deleted_at
)
SELECT item.id, (payload->>'id')::bigint, creator.id,
       COALESCE(NULLIF(payload->>'accessibility', ''), 'paid'),
       COALESCE((payload->>'downloadable')::integer, 1) <> 0,
       COALESCE(NULLIF(payload->>'storage', ''), 'upload'),
       CASE WHEN COALESCE(payload->>'file', '') ~* '^https?://' THEN NULL ELSE 'legacy_public' END,
       CASE WHEN COALESCE(payload->>'file', '') ~* '^https?://' THEN NULL
            ELSE COALESCE(NULLIF(payload->>'file', ''), 'legacy-unavailable/' || (payload->>'id')) END,
       CASE WHEN COALESCE(payload->>'file', '') ~* '^https?://' THEN payload->>'file' ELSE NULL END,
       COALESCE(NULLIF(regexp_replace(replace(payload->>'file', E'\\\\', '/'), '^.*/', ''), ''), 'course-file'),
       NULLIF(payload->>'volume', ''), NULLIF(payload->>'file_type', ''),
       COALESCE((payload->>'online_viewer')::integer, 0) <> 0,
       GREATEST(0, COALESCE(NULLIF(payload->>'access_after_day', '')::integer, 0)),
       COALESCE((payload->>'check_previous_parts')::integer, 0) <> 0,
       CASE WHEN NULLIF(payload->>'file', '') IS NULL THEN 'unavailable' ELSE 'ready' END,
       COALESCE(NULLIF(payload->>'status', ''), 'active'),
       COALESCE(to_timestamp(NULLIF(payload->>'created_at', '')::double precision), $2::timestamptz),
       COALESCE(to_timestamp(NULLIF(payload->>'updated_at', '')::double precision),
                to_timestamp(NULLIF(payload->>'created_at', '')::double precision), $2::timestamptz),
       CASE WHEN NULLIF(payload->>'deleted_at', '') IS NULL THEN NULL
            ELSE to_timestamp((payload->>'deleted_at')::double precision) END
FROM source
JOIN learning.chapter_items item ON item.item_type = 'file' AND item.item_legacy_id = (payload->>'id')::bigint
JOIN identity.accounts creator ON creator.legacy_id = (payload->>'creator_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET
    chapter_item_id = EXCLUDED.chapter_item_id, creator_id = EXCLUDED.creator_id,
    accessibility = EXCLUDED.accessibility, downloadable = EXCLUDED.downloadable,
    source_kind = EXCLUDED.source_kind, storage_disk = EXCLUDED.storage_disk,
    storage_path = EXCLUDED.storage_path, external_url = EXCLUDED.external_url,
    original_name = EXCLUDED.original_name, volume_label = EXCLUDED.volume_label,
    file_type = EXCLUDED.file_type, online_viewer = EXCLUDED.online_viewer,
    access_after_days = EXCLUDED.access_after_days,
    check_previous_parts = EXCLUDED.check_previous_parts,
    scan_status = EXCLUDED.scan_status, status = EXCLUDED.status,
    updated_at = EXCLUDED.updated_at, deleted_at = EXCLUDED.deleted_at`},
		{"course_file_translations", `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id = $1::uuid AND table_name = 'file_translations'
)
INSERT INTO learning.course_file_translations
    (id, legacy_id, chapter_item_id, locale, title, description)
SELECT md5('learning-course-file-translation:' || (payload->>'id'))::uuid,
       (payload->>'id')::bigint, resource.chapter_item_id, payload->>'locale',
       payload->>'title', NULLIF(payload->>'description', '')
FROM source
JOIN learning.course_files resource ON resource.legacy_id = (payload->>'file_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET
    chapter_item_id = EXCLUDED.chapter_item_id, locale = EXCLUDED.locale,
    title = EXCLUDED.title, description = EXCLUDED.description`},
		{"live_sessions", `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id = $1::uuid AND table_name = 'sessions'
)
INSERT INTO learning.live_sessions (
    chapter_item_id, legacy_id, creator_id, status, provider, scheduled_at,
    duration_minutes, access_after_days, check_previous_parts, attendance_enabled,
    extra_join_minutes, created_at, updated_at, deleted_at
)
SELECT item.id, (payload->>'id')::bigint, creator.id,
       COALESCE(NULLIF(payload->>'status', ''), 'active'), NULLIF(payload->>'session_api', ''),
       CASE WHEN NULLIF(payload->>'date', '') IS NULL THEN NULL ELSE to_timestamp((payload->>'date')::double precision) END,
       NULLIF(payload->>'duration', '')::integer,
       GREATEST(0, COALESCE(NULLIF(payload->>'access_after_day', '')::integer, 0)),
       COALESCE((payload->>'check_previous_parts')::integer, 0) <> 0,
       COALESCE((payload->>'enable_attendance')::integer, 0) <> 0,
       GREATEST(0, COALESCE(NULLIF(payload->>'extra_time_to_join', '')::integer, 0)),
       COALESCE(to_timestamp(NULLIF(payload->>'created_at', '')::double precision), $2::timestamptz),
       COALESCE(to_timestamp(NULLIF(payload->>'updated_at', '')::double precision), to_timestamp(NULLIF(payload->>'created_at', '')::double precision), $2::timestamptz),
       CASE WHEN NULLIF(payload->>'deleted_at', '') IS NULL THEN NULL ELSE to_timestamp((payload->>'deleted_at')::double precision) END
FROM source
JOIN learning.chapter_items item ON item.item_type = 'session' AND item.item_legacy_id = (payload->>'id')::bigint
JOIN identity.accounts creator ON creator.legacy_id = (payload->>'creator_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET
    chapter_item_id = EXCLUDED.chapter_item_id, creator_id = EXCLUDED.creator_id,
    status = EXCLUDED.status, provider = EXCLUDED.provider, scheduled_at = EXCLUDED.scheduled_at,
    duration_minutes = EXCLUDED.duration_minutes, access_after_days = EXCLUDED.access_after_days,
    check_previous_parts = EXCLUDED.check_previous_parts,
    attendance_enabled = EXCLUDED.attendance_enabled, extra_join_minutes = EXCLUDED.extra_join_minutes,
    updated_at = EXCLUDED.updated_at, deleted_at = EXCLUDED.deleted_at`},
		{"live_session_translations", `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id = $1::uuid AND table_name = 'session_translations'
)
INSERT INTO learning.live_session_translations
    (id, legacy_id, chapter_item_id, locale, title, description)
SELECT md5('learning-session-translation:' || (payload->>'id'))::uuid,
       (payload->>'id')::bigint, session.chapter_item_id, payload->>'locale', payload->>'title',
       NULLIF(payload->>'description', '')
FROM source JOIN learning.live_sessions session ON session.legacy_id = (payload->>'session_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET
    chapter_item_id = EXCLUDED.chapter_item_id, locale = EXCLUDED.locale,
    title = EXCLUDED.title, description = EXCLUDED.description`},
		{"live_session_access", `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id = $1::uuid AND table_name = 'sessions'
)
INSERT INTO learning.live_session_access
    (chapter_item_id, legacy_id, join_url, created_at, updated_at)
SELECT session.chapter_item_id, session.legacy_id,
       CASE WHEN NULLIF(payload->>'link', '') ~* '^https?://' THEN NULLIF(payload->>'link', '') ELSE NULL END,
       session.created_at, session.updated_at
FROM source
JOIN learning.live_sessions session ON session.legacy_id = (payload->>'id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET
    chapter_item_id = EXCLUDED.chapter_item_id, join_url = EXCLUDED.join_url,
    updated_at = EXCLUDED.updated_at`},
		{"live_session_attendance", `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id = $1::uuid AND table_name = 'session_attendance'
)
INSERT INTO learning.live_session_attendance
    (id, legacy_id, session_item_id, account_id, status, source_kind, joined_at, edited_at)
SELECT md5('learning-live-session-attendance:' || (payload->>'id'))::uuid,
       (payload->>'id')::bigint, session.chapter_item_id, account.id,
       CASE WHEN payload->>'status' IN ('present', 'late', 'absent') THEN payload->>'status' ELSE 'present' END,
       'imported', to_timestamp((payload->>'joined_at')::double precision),
       CASE WHEN NULLIF(payload->>'edited_at', '') IS NULL THEN NULL ELSE to_timestamp((payload->>'edited_at')::double precision) END
FROM source
JOIN learning.live_sessions session ON session.legacy_id = (payload->>'session_id')::bigint
JOIN identity.accounts account ON account.legacy_id = (payload->>'student_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET
    session_item_id = EXCLUDED.session_item_id, account_id = EXCLUDED.account_id,
    status = EXCLUDED.status, source_kind = EXCLUDED.source_kind,
    joined_at = EXCLUDED.joined_at, edited_at = EXCLUDED.edited_at`},
		{"personal_notes", `
WITH source AS (
    SELECT payload,
           CASE payload->>'targetable_type'
               WHEN E'App\\Models\\Session' THEN 'session'
               WHEN E'App\\Models\\File' THEN 'file'
               WHEN E'App\\Models\\Quiz' THEN 'quiz'
               WHEN E'App\\Models\\TextLesson' THEN 'text_lesson'
               WHEN E'App\\Models\\WebinarAssignment' THEN 'assignment'
               ELSE ''
           END AS item_type
    FROM migration.active_source_rows
    WHERE run_id = $1::uuid AND table_name = 'course_personal_notes'
)
INSERT INTO learning.personal_notes (
    id, legacy_id, account_id, course_id, chapter_item_id, body,
    attachment_original_name, attachment_storage_disk, attachment_storage_path,
    attachment_scan_status, created_at, updated_at
)
SELECT md5('learning-personal-note:' || (source.payload->>'id'))::uuid,
       (source.payload->>'id')::bigint, account.id, course.id, item.id,
       source.payload->>'note',
       CASE WHEN NULLIF(source.payload->>'attachment', '') IS NULL THEN NULL
            ELSE regexp_replace(source.payload->>'attachment', '^.*/', '') END,
       CASE WHEN NULLIF(source.payload->>'attachment', '') IS NULL THEN NULL ELSE 'legacy_public' END,
       CASE WHEN NULLIF(source.payload->>'attachment', '') IS NULL THEN NULL
            ELSE regexp_replace(source.payload->>'attachment', '^/+', '') END,
       CASE WHEN NULLIF(source.payload->>'attachment', '') IS NULL THEN NULL ELSE 'ready' END,
       COALESCE(to_timestamp(NULLIF(source.payload->>'created_at', '')::double precision), $2::timestamptz),
       COALESCE(to_timestamp(NULLIF(source.payload->>'created_at', '')::double precision), $2::timestamptz)
FROM source
JOIN identity.accounts account ON account.legacy_id = (source.payload->>'user_id')::bigint
JOIN learning.courses course ON course.legacy_id = (source.payload->>'course_id')::bigint
JOIN learning.chapters chapter ON chapter.course_id = course.id
JOIN learning.chapter_items item ON item.chapter_id = chapter.id
    AND item.item_type = source.item_type
    AND item.item_legacy_id = (source.payload->>'targetable_id')::bigint
WHERE source.item_type <> '' AND NULLIF(btrim(source.payload->>'note'), '') IS NOT NULL
ON CONFLICT (legacy_id) DO UPDATE SET
    account_id = EXCLUDED.account_id, course_id = EXCLUDED.course_id,
    chapter_item_id = EXCLUDED.chapter_item_id, body = EXCLUDED.body,
    attachment_original_name = EXCLUDED.attachment_original_name,
    attachment_storage_disk = EXCLUDED.attachment_storage_disk,
    attachment_storage_path = EXCLUDED.attachment_storage_path,
    attachment_scan_status = EXCLUDED.attachment_scan_status,
    updated_at = EXCLUDED.updated_at`},
		{"quizzes", `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id = $1::uuid AND table_name = 'quizzes'
)
INSERT INTO learning.quizzes (
    chapter_item_id, legacy_id, creator_id, status, time_limit_minutes,
    attempt_limit, pass_mark, total_mark, expiry_days, certificate_enabled,
    randomize_questions, display_question_count, display_limited_questions,
    icon, created_at, updated_at
)
SELECT item.id, (payload->>'id')::bigint, creator.id,
       COALESCE(NULLIF(payload->>'status', ''), 'active'), NULLIF(payload->>'time', '')::integer,
       NULLIF(payload->>'attempt', '')::integer,
       COALESCE(NULLIF(payload->>'pass_mark', '')::numeric, 0),
       COALESCE(NULLIF(payload->>'total_mark', '')::numeric, 0),
       NULLIF(payload->>'expiry_days', '')::integer,
       COALESCE((payload->>'certificate')::integer, 0) <> 0,
       COALESCE((payload->>'display_questions_randomly')::integer, 0) <> 0,
       NULLIF(payload->>'display_number_of_questions', '')::integer,
       COALESCE((payload->>'display_limited_questions')::integer, 0) <> 0,
       NULLIF(payload->>'icon', ''),
       COALESCE(to_timestamp(NULLIF(payload->>'created_at', '')::double precision), $2::timestamptz),
       COALESCE(to_timestamp(NULLIF(payload->>'updated_at', '')::double precision), to_timestamp(NULLIF(payload->>'created_at', '')::double precision), $2::timestamptz)
FROM source
JOIN learning.chapter_items item ON item.item_type = 'quiz' AND item.item_legacy_id = (payload->>'id')::bigint
JOIN identity.accounts creator ON creator.legacy_id = (payload->>'creator_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET
    chapter_item_id = EXCLUDED.chapter_item_id, creator_id = EXCLUDED.creator_id,
    status = EXCLUDED.status, time_limit_minutes = EXCLUDED.time_limit_minutes,
    attempt_limit = EXCLUDED.attempt_limit, pass_mark = EXCLUDED.pass_mark,
    total_mark = EXCLUDED.total_mark, expiry_days = EXCLUDED.expiry_days,
    certificate_enabled = EXCLUDED.certificate_enabled,
    randomize_questions = EXCLUDED.randomize_questions,
    display_question_count = EXCLUDED.display_question_count,
    display_limited_questions = EXCLUDED.display_limited_questions,
    icon = EXCLUDED.icon, updated_at = EXCLUDED.updated_at`},
		{"quiz_translations", `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id = $1::uuid AND table_name = 'quiz_translations'
)
INSERT INTO learning.quiz_translations
    (id, legacy_id, chapter_item_id, locale, title, description)
SELECT md5('learning-quiz-translation:' || (payload->>'id'))::uuid,
       (payload->>'id')::bigint, quiz.chapter_item_id, payload->>'locale', payload->>'title',
       NULLIF(payload->>'description', '')
FROM source JOIN learning.quizzes quiz ON quiz.legacy_id = (payload->>'quiz_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET
    chapter_item_id = EXCLUDED.chapter_item_id, locale = EXCLUDED.locale,
    title = EXCLUDED.title, description = EXCLUDED.description`},
		{"quiz_questions", `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id = $1::uuid AND table_name = 'quizzes_questions'
)
INSERT INTO learning.quiz_questions (
    id, legacy_id, quiz_item_id, creator_id, question_type, grade, negative_grade,
    display_order, image, video, created_at, updated_at
)
SELECT md5('learning-quiz-question:' || (payload->>'id'))::uuid,
       (payload->>'id')::bigint, quiz.chapter_item_id, creator.id,
       COALESCE(NULLIF(payload->>'type', ''), 'multiple'),
       COALESCE(NULLIF(payload->>'grade', '')::numeric, 0),
       COALESCE(NULLIF(payload->>'negative_grade', '')::numeric, 0),
       COALESCE(NULLIF(payload->>'order', '')::integer, 0),
       NULLIF(payload->>'image', ''), NULLIF(payload->>'video', ''),
       COALESCE(to_timestamp(NULLIF(payload->>'created_at', '')::double precision), $2::timestamptz),
       COALESCE(to_timestamp(NULLIF(payload->>'updated_at', '')::double precision), to_timestamp(NULLIF(payload->>'created_at', '')::double precision), $2::timestamptz)
FROM source
JOIN learning.quizzes quiz ON quiz.legacy_id = (payload->>'quiz_id')::bigint
JOIN identity.accounts creator ON creator.legacy_id = (payload->>'creator_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET
    quiz_item_id = EXCLUDED.quiz_item_id, creator_id = EXCLUDED.creator_id,
    question_type = EXCLUDED.question_type, grade = EXCLUDED.grade,
    negative_grade = EXCLUDED.negative_grade, display_order = EXCLUDED.display_order,
    image = EXCLUDED.image, video = EXCLUDED.video, updated_at = EXCLUDED.updated_at`},
		{"quiz_question_translations", `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id = $1::uuid AND table_name = 'quiz_question_translations'
)
INSERT INTO learning.quiz_question_translations
    (id, legacy_id, question_id, locale, title, correct_text)
SELECT md5('learning-question-translation:' || (payload->>'id'))::uuid,
       (payload->>'id')::bigint, question.id, payload->>'locale', payload->>'title',
       NULLIF(payload->>'correct', '')
FROM source JOIN learning.quiz_questions question ON question.legacy_id = (payload->>'quizzes_question_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET
    question_id = EXCLUDED.question_id, locale = EXCLUDED.locale,
    title = EXCLUDED.title, correct_text = EXCLUDED.correct_text`},
		{"quiz_answers", `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id = $1::uuid AND table_name = 'quizzes_questions_answers'
)
INSERT INTO learning.quiz_answers
    (id, legacy_id, question_id, creator_id, is_correct, image, created_at, updated_at)
SELECT md5('learning-quiz-answer:' || (payload->>'id'))::uuid,
       (payload->>'id')::bigint, question.id, creator.id,
       COALESCE((payload->>'correct')::integer, 0) <> 0, NULLIF(payload->>'image', ''),
       COALESCE(to_timestamp(NULLIF(payload->>'created_at', '')::double precision), $2::timestamptz),
       COALESCE(to_timestamp(NULLIF(payload->>'updated_at', '')::double precision), to_timestamp(NULLIF(payload->>'created_at', '')::double precision), $2::timestamptz)
FROM source
JOIN learning.quiz_questions question ON question.legacy_id = (payload->>'question_id')::bigint
JOIN identity.accounts creator ON creator.legacy_id = (payload->>'creator_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET
    question_id = EXCLUDED.question_id, creator_id = EXCLUDED.creator_id,
    is_correct = EXCLUDED.is_correct, image = EXCLUDED.image, updated_at = EXCLUDED.updated_at`},
		{"quiz_answer_translations", `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id = $1::uuid AND table_name = 'quizzes_questions_answer_translations'
)
INSERT INTO learning.quiz_answer_translations
    (id, legacy_id, answer_id, locale, title)
SELECT md5('learning-answer-translation:' || (payload->>'id'))::uuid,
       (payload->>'id')::bigint, answer.id, payload->>'locale', payload->>'title'
FROM source JOIN learning.quiz_answers answer ON answer.legacy_id = (payload->>'quizzes_questions_answer_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET
    answer_id = EXCLUDED.answer_id, locale = EXCLUDED.locale, title = EXCLUDED.title`},
		{"assignments", `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id = $1::uuid AND table_name = 'webinar_assignments'
)
INSERT INTO learning.assignments (
    chapter_item_id, legacy_id, creator_id, status, grade, pass_grade,
    attempt_limit, deadline_days, access_after_days, check_previous_parts, created_at
)
SELECT item.id, (payload->>'id')::bigint, creator.id,
       COALESCE(NULLIF(payload->>'status', ''), 'active'),
       COALESCE(NULLIF(payload->>'grade', '')::numeric, 0),
       COALESCE(NULLIF(payload->>'pass_grade', '')::numeric, 0),
       NULLIF(payload->>'attempts', '')::integer, NULLIF(payload->>'deadline', '')::integer,
       GREATEST(0, COALESCE(NULLIF(payload->>'access_after_day', '')::integer, 0)),
       COALESCE((payload->>'check_previous_parts')::integer, 0) <> 0,
       COALESCE(to_timestamp(NULLIF(payload->>'created_at', '')::double precision), $2::timestamptz)
FROM source
JOIN learning.chapter_items item ON item.item_type = 'assignment' AND item.item_legacy_id = (payload->>'id')::bigint
JOIN identity.accounts creator ON creator.legacy_id = (payload->>'creator_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET
    chapter_item_id = EXCLUDED.chapter_item_id, creator_id = EXCLUDED.creator_id,
    status = EXCLUDED.status, grade = EXCLUDED.grade, pass_grade = EXCLUDED.pass_grade,
    attempt_limit = EXCLUDED.attempt_limit, deadline_days = EXCLUDED.deadline_days,
    access_after_days = EXCLUDED.access_after_days,
    check_previous_parts = EXCLUDED.check_previous_parts`},
		{"assignment_translations", `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id = $1::uuid AND table_name = 'webinar_assignment_translations'
)
INSERT INTO learning.assignment_translations
    (id, legacy_id, chapter_item_id, locale, title, description)
SELECT md5('learning-assignment-translation:' || (payload->>'id'))::uuid,
       (payload->>'id')::bigint, assignment.chapter_item_id, payload->>'locale', payload->>'title',
       NULLIF(payload->>'description', '')
FROM source JOIN learning.assignments assignment ON assignment.legacy_id = (payload->>'webinar_assignment_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET
    chapter_item_id = EXCLUDED.chapter_item_id, locale = EXCLUDED.locale,
    title = EXCLUDED.title, description = EXCLUDED.description`},
		{"assignment_resources", `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id = $1::uuid AND table_name = 'webinar_assignment_attachments'
)
INSERT INTO learning.assignment_resources (
    id, legacy_id, assignment_item_id, creator_id, title, storage_disk,
    storage_path, original_name, scan_status, created_at
)
SELECT md5('learning-assignment-resource:' || (payload->>'id'))::uuid,
       (payload->>'id')::bigint, assignment.chapter_item_id, creator.id,
       COALESCE(NULLIF(payload->>'title', ''), 'attachment'), 'legacy_public',
       COALESCE(NULLIF(payload->>'attach', ''), 'legacy-unavailable/' || (payload->>'id')),
       COALESCE(NULLIF(regexp_replace(replace(payload->>'attach', E'\\\\', '/'), '^.*/', ''), ''),
                NULLIF(payload->>'title', ''), 'attachment'),
       CASE WHEN NULLIF(payload->>'attach', '') IS NULL THEN 'unavailable' ELSE 'ready' END,
       $2::timestamptz
FROM source
JOIN learning.assignments assignment ON assignment.legacy_id = (payload->>'assignment_id')::bigint
JOIN identity.accounts creator ON creator.legacy_id = (payload->>'creator_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET
    assignment_item_id = EXCLUDED.assignment_item_id, creator_id = EXCLUDED.creator_id,
    title = EXCLUDED.title, storage_disk = EXCLUDED.storage_disk,
    storage_path = EXCLUDED.storage_path, original_name = EXCLUDED.original_name,
    scan_status = EXCLUDED.scan_status`},
		{"quiz_attempts", `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id = $1::uuid AND table_name = 'quizzes_results'
), numbered AS (
    SELECT payload,
           row_number() OVER (
               PARTITION BY payload->>'quiz_id', payload->>'user_id'
               ORDER BY NULLIF(payload->>'created_at', '')::bigint, (payload->>'id')::bigint
           )::integer AS attempt_number
    FROM source
)
INSERT INTO learning.quiz_attempts
    (id, legacy_id, quiz_item_id, account_id, status, user_grade, result_payload,
     attempt_number, started_at, submitted_at, completed_at)
SELECT md5('learning-quiz-attempt:' || (payload->>'id'))::uuid,
       (payload->>'id')::bigint, quiz.chapter_item_id, account.id,
       COALESCE(NULLIF(payload->>'status', ''), 'waiting'),
       NULLIF(payload->>'user_grade', '')::numeric,
       CASE WHEN payload ? 'results' THEN payload->'results' ELSE NULL END,
       numbered.attempt_number,
       COALESCE(to_timestamp(NULLIF(payload->>'created_at', '')::double precision), $2::timestamptz),
       COALESCE(to_timestamp(NULLIF(payload->>'created_at', '')::double precision), $2::timestamptz),
       COALESCE(to_timestamp(NULLIF(payload->>'created_at', '')::double precision), $2::timestamptz)
FROM numbered
JOIN learning.quizzes quiz ON quiz.legacy_id = (payload->>'quiz_id')::bigint
JOIN identity.accounts account ON account.legacy_id = (payload->>'user_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET
    quiz_item_id = EXCLUDED.quiz_item_id, account_id = EXCLUDED.account_id,
    status = EXCLUDED.status, user_grade = EXCLUDED.user_grade,
    result_payload = EXCLUDED.result_payload, attempt_number = EXCLUDED.attempt_number,
    started_at = EXCLUDED.started_at, submitted_at = EXCLUDED.submitted_at,
    completed_at = EXCLUDED.completed_at`},
		{"assignment_attempts", `
WITH source AS (
    SELECT payload, changed_at AS source_changed_at FROM migration.active_source_rows
    WHERE run_id = $1::uuid AND table_name = 'webinar_assignment_history'
)
INSERT INTO learning.assignment_attempts (
    id, legacy_id, assignment_item_id, account_id, instructor_id, status, grade,
    submitted_at, updated_at, graded_at, reviewed_by
)
SELECT md5('learning-assignment-attempt:' || (payload->>'id'))::uuid,
       (payload->>'id')::bigint, assignment.chapter_item_id, student.id, instructor.id,
       COALESCE(NULLIF(payload->>'status', ''), 'not_submitted'),
       NULLIF(payload->>'grade', '')::numeric,
       COALESCE(to_timestamp(NULLIF(payload->>'created_at', '')::double precision), $2::timestamptz),
       source_changed_at,
       CASE WHEN payload->>'status' IN ('passed', 'not_passed')
            THEN source_changed_at
            ELSE NULL END,
       CASE WHEN payload->>'status' IN ('passed', 'not_passed') THEN instructor.id ELSE NULL END
FROM source
JOIN learning.assignments assignment ON assignment.legacy_id = (payload->>'assignment_id')::bigint
JOIN identity.accounts student ON student.legacy_id = (payload->>'student_id')::bigint
LEFT JOIN identity.accounts instructor ON instructor.legacy_id = NULLIF(payload->>'instructor_id', '')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET
    assignment_item_id = EXCLUDED.assignment_item_id, account_id = EXCLUDED.account_id,
    instructor_id = EXCLUDED.instructor_id, status = EXCLUDED.status,
    grade = EXCLUDED.grade, submitted_at = EXCLUDED.submitted_at,
    updated_at = EXCLUDED.updated_at, graded_at = EXCLUDED.graded_at,
    reviewed_by = EXCLUDED.reviewed_by
WHERE learning.assignment_attempts.updated_at < EXCLUDED.updated_at`},
		{"assignment_messages", `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id = $1::uuid AND table_name = 'webinar_assignment_history_messages'
)
INSERT INTO learning.assignment_messages (
    id, legacy_id, assignment_attempt_id, sender_id, message_kind, message,
    file_title, storage_disk, storage_path, original_name, scan_status, created_at
)
SELECT md5('learning-assignment-message:' || (payload->>'id'))::uuid,
       (payload->>'id')::bigint, attempt.id, sender.id,
       CASE WHEN sender.id = attempt.account_id THEN 'learner_submission' ELSE 'instructor_feedback' END,
       NULLIF(payload->>'message', ''), NULLIF(payload->>'file_title', ''),
       CASE WHEN NULLIF(payload->>'file_path', '') IS NOT NULL THEN 'legacy_public' ELSE NULL END,
       NULLIF(payload->>'file_path', ''), NULLIF(payload->>'file_title', ''),
       CASE WHEN NULLIF(payload->>'file_path', '') IS NOT NULL THEN 'ready' ELSE NULL END,
       COALESCE(to_timestamp(NULLIF(payload->>'created_at', '')::double precision), $2::timestamptz)
FROM source
JOIN learning.assignment_attempts attempt ON attempt.legacy_id = (payload->>'assignment_history_id')::bigint
JOIN identity.accounts sender ON sender.legacy_id = (payload->>'sender_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET
    assignment_attempt_id = EXCLUDED.assignment_attempt_id, sender_id = EXCLUDED.sender_id,
    message_kind = EXCLUDED.message_kind, message = EXCLUDED.message,
    file_title = EXCLUDED.file_title, storage_disk = EXCLUDED.storage_disk,
    storage_path = EXCLUDED.storage_path, original_name = EXCLUDED.original_name,
    scan_status = EXCLUDED.scan_status, created_at = EXCLUDED.created_at`},
		{"manual_completions", `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id = $1::uuid AND table_name = 'course_learning'
), resolved AS (
    SELECT source.payload, account.id AS account_id, item.id AS item_id
    FROM source
    JOIN identity.accounts account ON account.legacy_id = (payload->>'user_id')::bigint
    JOIN learning.chapter_items item ON
        (item.item_type = 'file' AND item.item_legacy_id = NULLIF(payload->>'file_id', '')::bigint) OR
        (item.item_type = 'session' AND item.item_legacy_id = NULLIF(payload->>'session_id', '')::bigint) OR
        (item.item_type = 'text_lesson' AND item.item_legacy_id = NULLIF(payload->>'text_lesson_id', '')::bigint)
)
INSERT INTO learning.item_completions
    (id, account_id, chapter_item_id, source_kind, legacy_source_id, completed_at)
SELECT md5('learning-completion:manual:' || (payload->>'id'))::uuid,
       account_id, item_id, 'manual', (payload->>'id')::bigint,
       COALESCE(to_timestamp(NULLIF(payload->>'created_at', '')::double precision), $2::timestamptz)
FROM resolved
ON CONFLICT (account_id, chapter_item_id) DO UPDATE SET
    completed_at = LEAST(learning.item_completions.completed_at, EXCLUDED.completed_at)`},
		{"quiz_completions", `
INSERT INTO learning.item_completions
    (id, account_id, chapter_item_id, source_kind, legacy_source_id, completed_at)
SELECT md5('learning-completion:quiz:' || attempt.legacy_id)::uuid,
       attempt.account_id, attempt.quiz_item_id, 'quiz_passed', attempt.legacy_id, attempt.submitted_at
FROM learning.quiz_attempts attempt
WHERE attempt.status = 'passed'
ON CONFLICT (account_id, chapter_item_id) DO UPDATE SET
    completed_at = LEAST(learning.item_completions.completed_at, EXCLUDED.completed_at)`},
		{"assignment_completions", `
INSERT INTO learning.item_completions
    (id, account_id, chapter_item_id, source_kind, legacy_source_id, completed_at)
SELECT md5('learning-completion:assignment:' || attempt.legacy_id)::uuid,
       attempt.account_id, attempt.assignment_item_id, 'assignment_passed', attempt.legacy_id, attempt.submitted_at
FROM learning.assignment_attempts attempt
WHERE attempt.status = 'passed'
ON CONFLICT (account_id, chapter_item_id) DO UPDATE SET
    completed_at = LEAST(learning.item_completions.completed_at, EXCLUDED.completed_at)`},
		{"certificate_templates", `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id = $1::uuid AND table_name = 'certificates_templates'
)
INSERT INTO learning.certificate_templates (
    id, legacy_id, kind, status, background_image, configuration, created_at, updated_at
)
SELECT md5('learning-certificate-template:' || (payload->>'id'))::uuid,
       (payload->>'id')::bigint,
       CASE WHEN payload->>'type' IN ('course', 'quiz', 'bundle') THEN payload->>'type' ELSE 'course' END,
       CASE WHEN payload->>'status' = 'publish' THEN 'published' ELSE 'draft' END,
       NULLIF(payload->>'image', ''),
       jsonb_strip_nulls(jsonb_build_object(
           'position_x', NULLIF(payload->>'position_x', ''),
           'position_y', NULLIF(payload->>'position_y', ''),
           'font_size', NULLIF(payload->>'font_size', ''),
           'text_color', NULLIF(payload->>'text_color', '')
       )),
       COALESCE(to_timestamp(NULLIF(payload->>'created_at', '')::double precision), $2::timestamptz),
       COALESCE(to_timestamp(NULLIF(payload->>'updated_at', '')::double precision),
                to_timestamp(NULLIF(payload->>'created_at', '')::double precision), $2::timestamptz)
FROM source
ON CONFLICT (legacy_id) DO UPDATE SET
    kind = EXCLUDED.kind, status = EXCLUDED.status,
    background_image = EXCLUDED.background_image,
    configuration = EXCLUDED.configuration, updated_at = EXCLUDED.updated_at`},
		{"certificate_template_translations", `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id = $1::uuid AND table_name = 'certificate_template_translations'
)
INSERT INTO learning.certificate_template_translations (
    id, legacy_id, template_id, locale, title, body, rtl, elements
)
SELECT md5('learning-certificate-template-translation:' || (payload->>'id'))::uuid,
       (payload->>'id')::bigint, template.id, payload->>'locale',
       NULLIF(payload->>'title', ''), NULLIF(payload->>'body', ''),
       COALESCE((payload->>'rtl')::integer, 0) <> 0,
       CASE WHEN NULLIF(payload->>'elements', '') IS NULL THEN '{}'::jsonb
            ELSE jsonb_build_object('legacy_serialized', payload->>'elements') END
FROM source
JOIN learning.certificate_templates template
  ON template.legacy_id = (payload->>'certificate_template_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET
    template_id = EXCLUDED.template_id, locale = EXCLUDED.locale,
    title = EXCLUDED.title, body = EXCLUDED.body, rtl = EXCLUDED.rtl,
    elements = EXCLUDED.elements`},
		{"certificates", `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id = $1::uuid AND table_name = 'certificates'
), resolved AS (
    SELECT source.payload, learner.id AS account_id,
           CASE WHEN source.payload->>'type' = 'quiz' THEN quiz_course.id ELSE course.id END AS course_id,
           quiz.chapter_item_id AS quiz_item_id, attempt.id AS quiz_attempt_id,
           CASE WHEN source.payload->>'type' = 'bundle' THEN NULLIF(source.payload->>'bundle_id', '')::bigint END AS legacy_bundle_id,
           COALESCE(quiz_translation.title, course_translation.title,
                    bundle_translation.payload->>'title', 'Certificate #' || (source.payload->>'id')) AS title,
           learner.display_name AS learner_name,
           COALESCE(quiz_teacher.display_name, course_teacher.display_name,
                    bundle_teacher.display_name, 'LMS') AS issuer_name
    FROM source
    JOIN identity.accounts learner ON learner.legacy_id = (source.payload->>'student_id')::bigint
    LEFT JOIN learning.courses course
      ON source.payload->>'type' = 'course' AND course.legacy_id = NULLIF(source.payload->>'webinar_id', '')::bigint
    LEFT JOIN identity.accounts course_teacher ON course_teacher.id = course.teacher_id
    LEFT JOIN LATERAL (
        SELECT value.title FROM learning.course_translations value
        WHERE value.course_id = course.id
        ORDER BY CASE value.locale WHEN 'fr' THEN 0 WHEN 'en' THEN 1 ELSE 2 END, value.id LIMIT 1
    ) course_translation ON course.id IS NOT NULL
    LEFT JOIN learning.quizzes quiz
      ON source.payload->>'type' = 'quiz' AND quiz.legacy_id = NULLIF(source.payload->>'quiz_id', '')::bigint
    LEFT JOIN learning.quiz_attempts attempt
      ON attempt.legacy_id = NULLIF(source.payload->>'quiz_result_id', '')::bigint
     AND attempt.quiz_item_id = quiz.chapter_item_id AND attempt.account_id = learner.id
    LEFT JOIN learning.chapter_items quiz_item ON quiz_item.id = quiz.chapter_item_id
    LEFT JOIN learning.chapters quiz_chapter ON quiz_chapter.id = quiz_item.chapter_id
    LEFT JOIN learning.courses quiz_course ON quiz_course.id = quiz_chapter.course_id
    LEFT JOIN identity.accounts quiz_teacher ON quiz_teacher.id = quiz_course.teacher_id
    LEFT JOIN LATERAL (
        SELECT value.title FROM learning.quiz_translations value
        WHERE value.chapter_item_id = quiz.chapter_item_id
        ORDER BY CASE value.locale WHEN 'fr' THEN 0 WHEN 'en' THEN 1 ELSE 2 END, value.id LIMIT 1
    ) quiz_translation ON quiz.chapter_item_id IS NOT NULL
    LEFT JOIN migration.active_source_rows bundle
      ON bundle.run_id = $1::uuid AND bundle.table_name = 'bundles'
     AND (bundle.payload->>'id')::bigint = NULLIF(source.payload->>'bundle_id', '')::bigint
    LEFT JOIN identity.accounts bundle_teacher
      ON bundle_teacher.legacy_id = NULLIF(bundle.payload->>'teacher_id', '')::bigint
    LEFT JOIN LATERAL (
        SELECT value.payload FROM migration.active_source_rows value
        WHERE value.run_id = $1::uuid AND value.table_name = 'bundle_translations'
          AND (value.payload->>'bundle_id')::bigint = NULLIF(source.payload->>'bundle_id', '')::bigint
        ORDER BY CASE value.payload->>'locale' WHEN 'fr' THEN 0 WHEN 'en' THEN 1 ELSE 2 END,
                 (value.payload->>'id')::bigint LIMIT 1
    ) bundle_translation ON source.payload->>'type' = 'bundle'
    WHERE (source.payload->>'type' = 'course' AND course.id IS NOT NULL)
       OR (source.payload->>'type' = 'quiz' AND quiz.chapter_item_id IS NOT NULL
                                          AND attempt.id IS NOT NULL AND quiz_course.id IS NOT NULL)
       OR (source.payload->>'type' = 'bundle' AND NULLIF(source.payload->>'bundle_id', '') IS NOT NULL)
)
INSERT INTO learning.certificates (
    id, legacy_id, verification_code, account_id, course_id, quiz_item_id,
    quiz_attempt_id, legacy_bundle_id, kind, status, title, learner_name,
    issuer_name, grade, issued_at, metadata, created_at, updated_at
)
SELECT md5('learning-certificate:' || (payload->>'id'))::uuid,
       (payload->>'id')::bigint,
       md5('learning-certificate-verification:' || (payload->>'id'))::uuid,
       account_id, course_id, quiz_item_id, quiz_attempt_id, legacy_bundle_id,
       payload->>'type', 'active', title, learner_name, issuer_name,
       NULLIF(payload->>'user_grade', '')::numeric,
       COALESCE(to_timestamp(NULLIF(payload->>'created_at', '')::double precision), $2::timestamptz),
       jsonb_build_object('source', 'laravel_legacy_import'),
       COALESCE(to_timestamp(NULLIF(payload->>'created_at', '')::double precision), $2::timestamptz),
       $2::timestamptz
FROM resolved
ON CONFLICT (legacy_id) DO UPDATE SET
    account_id = EXCLUDED.account_id, course_id = EXCLUDED.course_id,
    quiz_item_id = EXCLUDED.quiz_item_id, quiz_attempt_id = EXCLUDED.quiz_attempt_id,
    legacy_bundle_id = EXCLUDED.legacy_bundle_id, kind = EXCLUDED.kind,
    title = EXCLUDED.title, learner_name = EXCLUDED.learner_name,
    issuer_name = EXCLUDED.issuer_name, grade = EXCLUDED.grade,
    issued_at = EXCLUDED.issued_at, metadata = EXCLUDED.metadata,
    updated_at = EXCLUDED.updated_at`},
		{"last_views", `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id = $1::uuid AND table_name = 'course_learning_last_views'
)
INSERT INTO learning.last_views (account_id, course_id, chapter_item_id, viewed_at)
SELECT account.id, course.id, item.id,
       COALESCE(to_timestamp(NULLIF(payload->>'visited_at', '')::double precision), $2::timestamptz)
FROM source
JOIN identity.accounts account ON account.legacy_id = (payload->>'user_id')::bigint
JOIN learning.courses course ON course.legacy_id = (payload->>'webinar_id')::bigint
JOIN learning.chapter_items item ON item.item_type = (payload->>'item_type')
                                AND item.item_legacy_id = (payload->>'item_id')::bigint
ON CONFLICT (account_id, course_id) DO UPDATE SET
    chapter_item_id = EXCLUDED.chapter_item_id, viewed_at = EXCLUDED.viewed_at`},
		{"activity_sessions", `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id = $1::uuid AND table_name = 'time_spent_on_courses'
)
INSERT INTO learning.activity_sessions (
    id, legacy_id, account_id, course_id, page, entered_at, exited_at, seconds_spent
)
SELECT md5('learning-activity:' || (payload->>'id'))::uuid,
       (payload->>'id')::bigint, account.id, course.id, NULLIF(payload->>'page', ''),
       CASE WHEN NULLIF(payload->>'entry_time', '') IS NULL THEN NULL ELSE to_timestamp((payload->>'entry_time')::double precision) END,
       CASE WHEN NULLIF(payload->>'exit_time', '') IS NULL THEN NULL ELSE to_timestamp((payload->>'exit_time')::double precision) END,
       GREATEST(0, COALESCE(NULLIF(payload->>'seconds_spent', '')::integer, 0))
FROM source
JOIN identity.accounts account ON account.legacy_id = (payload->>'user_id')::bigint
JOIN learning.courses course ON course.legacy_id = (payload->>'course_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET
    account_id = EXCLUDED.account_id, course_id = EXCLUDED.course_id,
    page = EXCLUDED.page, entered_at = EXCLUDED.entered_at,
    exited_at = EXCLUDED.exited_at, seconds_spent = EXCLUDED.seconds_spent`},
	}
}

func reconcile(ctx context.Context, tx pgx.Tx, runID string) error {
	pairs := []struct {
		source string
		target string
	}{
		{"text_lessons", "learning.text_lessons"},
		{"text_lesson_translations", "learning.text_lesson_translations"},
		{"files", "learning.course_files"},
		{"file_translations", "learning.course_file_translations"},
		{"sessions", "learning.live_sessions"},
		{"session_translations", "learning.live_session_translations"},
		{"sessions", "learning.live_session_access"},
		{"session_attendance", "learning.live_session_attendance"},
		{"quizzes", "learning.quizzes"},
		{"quiz_translations", "learning.quiz_translations"},
		{"quizzes_questions", "learning.quiz_questions"},
		{"quiz_question_translations", "learning.quiz_question_translations"},
		{"quizzes_questions_answers", "learning.quiz_answers"},
		{"quizzes_questions_answer_translations", "learning.quiz_answer_translations"},
		{"webinar_assignments", "learning.assignments"},
		{"webinar_assignment_translations", "learning.assignment_translations"},
		{"webinar_assignment_attachments", "learning.assignment_resources"},
		{"quizzes_results", "learning.quiz_attempts"},
		{"webinar_assignment_history", "learning.assignment_attempts"},
		{"webinar_assignment_history_messages", "learning.assignment_messages"},
		{"certificates_templates", "learning.certificate_templates"},
		{"certificate_template_translations", "learning.certificate_template_translations"},
		{"certificates", "learning.certificates"},
		{"time_spent_on_courses", "learning.activity_sessions"},
	}
	for _, pair := range pairs {
		var expected, actual int
		if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM migration.active_source_rows WHERE run_id = $1::uuid AND table_name = $2`, runID, pair.source).Scan(&expected); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM `+pair.target+` WHERE legacy_id IS NOT NULL`).Scan(&actual); err != nil {
			return err
		}
		if expected != actual {
			return fmt.Errorf("learning reconciliation failed for %s: source=%d target=%d", pair.source, expected, actual)
		}
	}

	custom := []struct {
		name     string
		expected string
		actual   string
	}{
		{
			"enrollments",
			`SELECT count(*)::int FROM migration.active_source_rows source
              JOIN identity.accounts account ON account.legacy_id = (source.payload->>'buyer_id')::bigint
              JOIN learning.courses course ON course.legacy_id = NULLIF(source.payload->>'webinar_id', '')::bigint
             WHERE source.run_id = $1::uuid AND source.table_name = 'sales'`,
			`SELECT count(*)::int FROM learning.enrollments WHERE legacy_sale_id IS NOT NULL`,
		},
		{
			"last_views",
			`SELECT count(*)::int FROM migration.active_source_rows source
              JOIN identity.accounts account ON account.legacy_id = (source.payload->>'user_id')::bigint
              JOIN learning.courses course ON course.legacy_id = (source.payload->>'webinar_id')::bigint
              JOIN learning.chapter_items item ON item.item_type = source.payload->>'item_type'
                                               AND item.item_legacy_id = (source.payload->>'item_id')::bigint
             WHERE source.run_id = $1::uuid AND source.table_name = 'course_learning_last_views'`,
			`SELECT count(*)::int FROM learning.last_views`,
		},
		{
			"personal_notes",
			`SELECT count(*)::int
               FROM migration.active_source_rows source
               JOIN identity.accounts account ON account.legacy_id = (source.payload->>'user_id')::bigint
               JOIN learning.courses course ON course.legacy_id = (source.payload->>'course_id')::bigint
               JOIN learning.chapters chapter ON chapter.course_id = course.id
               JOIN learning.chapter_items item ON item.chapter_id = chapter.id
                AND item.item_legacy_id = (source.payload->>'targetable_id')::bigint
                AND item.item_type = CASE source.payload->>'targetable_type'
                    WHEN E'App\\Models\\Session' THEN 'session'
                    WHEN E'App\\Models\\File' THEN 'file'
                    WHEN E'App\\Models\\Quiz' THEN 'quiz'
                    WHEN E'App\\Models\\TextLesson' THEN 'text_lesson'
                    WHEN E'App\\Models\\WebinarAssignment' THEN 'assignment'
                    ELSE '' END
              WHERE source.run_id = $1::uuid AND source.table_name = 'course_personal_notes'
                AND NULLIF(btrim(source.payload->>'note'), '') IS NOT NULL`,
			`SELECT count(*)::int FROM learning.personal_notes WHERE legacy_id IS NOT NULL`,
		},
	}
	for _, check := range custom {
		var expected, actual int
		if err := tx.QueryRow(ctx, check.expected, runID).Scan(&expected); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, check.actual).Scan(&actual); err != nil {
			return err
		}
		if expected != actual {
			return fmt.Errorf("learning reconciliation failed for %s: source=%d target=%d", check.name, expected, actual)
		}
	}
	return nil
}
