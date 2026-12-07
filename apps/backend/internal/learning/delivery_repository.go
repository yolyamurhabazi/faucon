package learning

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"math"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
)

var htmlTagPattern = regexp.MustCompile(`(?s)<[^>]*>`)

func (repository *PostgresRepository) ListEnrolled(ctx context.Context, accountID, locale string) ([]EnrollmentSummary, error) {
	rows, err := repository.pool.Query(ctx, `
WITH active_enrollments AS (
    SELECT DISTINCT ON (enrollment.course_id)
           enrollment.id, enrollment.course_id, enrollment.access_granted_at, enrollment.access_expires_at
    FROM learning.enrollments enrollment
    WHERE enrollment.account_id = $1::uuid
      AND enrollment.status IN ('active', 'completed')
      AND enrollment.revoked_at IS NULL
      AND (enrollment.access_expires_at IS NULL OR enrollment.access_expires_at > CURRENT_TIMESTAMP)
    ORDER BY enrollment.course_id, enrollment.access_granted_at DESC, enrollment.id DESC
)
SELECT course.id::text, course.slug, COALESCE(translation.title, ''),
       COALESCE(translation.summary, ''), COALESCE(course.thumbnail, course.cover_image, ''),
       enrollment.access_granted_at, enrollment.access_expires_at,
       count(item.id)::int AS total_items,
       count(completion.id)::int AS completed_items,
       COALESCE(last_view.chapter_item_id::text, '')
FROM active_enrollments enrollment
JOIN learning.courses course ON course.id = enrollment.course_id
LEFT JOIN LATERAL (`+localizedCourseTranslationSQL("course.id", "$2")+`) translation ON true
LEFT JOIN learning.chapters chapter ON chapter.course_id = course.id AND chapter.status = 'active'
LEFT JOIN learning.chapter_items item ON item.chapter_id = chapter.id
LEFT JOIN learning.item_completions completion
       ON completion.chapter_item_id = item.id AND completion.account_id = $1::uuid
LEFT JOIN learning.last_views last_view
       ON last_view.course_id = course.id AND last_view.account_id = $1::uuid
WHERE course.deleted_at IS NULL AND course.status = 'active'
GROUP BY course.id, translation.title, translation.summary,
         enrollment.access_granted_at, enrollment.access_expires_at, last_view.chapter_item_id
ORDER BY enrollment.access_granted_at DESC, course.id`, accountID, normalizeLocale(locale))
	if err != nil {
		return nil, fmt.Errorf("query enrolled courses: %w", err)
	}
	defer rows.Close()
	items := make([]EnrollmentSummary, 0)
	for rows.Next() {
		var item EnrollmentSummary
		if err := rows.Scan(
			&item.CoursePublicID, &item.Slug, &item.Title, &item.Summary, &item.Thumbnail,
			&item.AccessGrantedAt, &item.AccessExpiresAt, &item.TotalItems, &item.CompletedItems,
			&item.LastViewedItem,
		); err != nil {
			return nil, fmt.Errorf("scan enrolled course: %w", err)
		}
		item.ProgressPercent = progressPercent(item.CompletedItems, item.TotalItems)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	certificates, err := repository.loadCourseCertificateMap(ctx, repository.pool, accountID)
	if err != nil {
		return nil, err
	}
	for index := range items {
		if certificate, exists := certificates[items[index].CoursePublicID]; exists {
			value := certificate
			items[index].Certificate = &value
		}
	}
	return items, nil
}

func (repository *PostgresRepository) FindLearning(ctx context.Context, accountID, identifier, locale string) (LearningView, error) {
	locale = normalizeLocale(locale)
	row := repository.pool.QueryRow(ctx, courseSelectSQL()+`
WHERE course.deleted_at IS NULL AND course.status = 'active'
  AND (course.id::text = $2 OR course.slug = $2)
  AND EXISTS (
      SELECT 1 FROM learning.enrollments enrollment
      WHERE enrollment.course_id = course.id AND enrollment.account_id = $3::uuid
        AND enrollment.status IN ('active', 'completed') AND enrollment.revoked_at IS NULL
        AND (enrollment.access_expires_at IS NULL OR enrollment.access_expires_at > CURRENT_TIMESTAMP)
  )
LIMIT 1`, locale, strings.TrimSpace(identifier), accountID)
	course, _, err := scanCourse(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return LearningView{}, ErrAccessDenied
	}
	if err != nil {
		return LearningView{}, fmt.Errorf("find learning course: %w", err)
	}

	view := LearningView{Course: course}
	if err := repository.pool.QueryRow(ctx, `
SELECT enrollment.id::text, enrollment.status, enrollment.access_granted_at,
       enrollment.access_expires_at, COALESCE(last_view.chapter_item_id::text, '')
FROM learning.enrollments enrollment
LEFT JOIN learning.last_views last_view
       ON last_view.account_id = enrollment.account_id AND last_view.course_id = enrollment.course_id
WHERE enrollment.account_id = $1::uuid AND enrollment.course_id = $2::uuid
  AND enrollment.status IN ('active', 'completed') AND enrollment.revoked_at IS NULL
  AND (enrollment.access_expires_at IS NULL OR enrollment.access_expires_at > CURRENT_TIMESTAMP)
ORDER BY enrollment.access_granted_at DESC, enrollment.id DESC LIMIT 1`, accountID, course.PublicID).Scan(
		&view.Enrollment.PublicID, &view.Enrollment.Status, &view.Enrollment.GrantedAt,
		&view.Enrollment.ExpiresAt, &view.Enrollment.LastViewedItem,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return LearningView{}, ErrAccessDenied
		}
		return LearningView{}, fmt.Errorf("find course enrollment: %w", err)
	}

	chapters, completed, total, err := repository.learningChapters(ctx, accountID, course.PublicID, locale)
	if err != nil {
		return LearningView{}, err
	}
	view.Chapters = chapters
	view.CompletedItems = completed
	view.TotalItems = total
	view.ProgressPercent = progressPercent(completed, total)
	view.Certificates, err = repository.loadCertificatesForCourse(ctx, repository.pool, accountID, course.PublicID)
	if err != nil {
		return LearningView{}, err
	}
	view.Course.Chapters = nil
	return view, nil
}

func (repository *PostgresRepository) learningChapters(ctx context.Context, accountID, courseID, locale string) ([]LearningChapter, int, int, error) {
	rows, err := repository.pool.Query(ctx, `
SELECT chapter.id::text, COALESCE(chapter_translation.title, ''), chapter.display_order,
       chapter.require_all_contents, item.id::text, item.item_type, item.display_order,
       COALESCE(
           text_translation.title, session_translation.title,
           quiz_translation.title, assignment_translation.title,
           file_translation.title, ''
       ) AS item_title,
       COALESCE(
           text_translation.summary, session_translation.description,
           quiz_translation.description, assignment_translation.description,
           file_translation.description, ''
       ) AS item_summary,
       COALESCE(text_translation.content_html, '') AS content_html,
       completion.id IS NOT NULL,
       CASE item.item_type
           WHEN 'text_lesson' THEN jsonb_build_object(
               'study_time_minutes', lesson.study_time_minutes,
               'access_after_days', lesson.access_after_days,
               'accessibility', lesson.accessibility)
           WHEN 'session' THEN jsonb_build_object(
               'scheduled_at', session.scheduled_at,
               'duration_minutes', session.duration_minutes,
               'provider', session.provider,
               'attendance_enabled', session.attendance_enabled,
               'access_after_days', session.access_after_days)
           WHEN 'quiz' THEN jsonb_build_object(
               'time_limit_minutes', quiz.time_limit_minutes,
               'attempt_limit', quiz.attempt_limit,
               'pass_mark', quiz.pass_mark,
               'total_mark', quiz.total_mark)
           WHEN 'assignment' THEN jsonb_build_object(
               'grade', assignment.grade,
               'pass_grade', assignment.pass_grade,
               'attempt_limit', assignment.attempt_limit,
               'deadline_days', assignment.deadline_days)
           WHEN 'file' THEN jsonb_strip_nulls(jsonb_build_object(
               'accessibility', course_file.accessibility,
               'downloadable', course_file.downloadable,
               'file_type', course_file.file_type,
               'volume_label', course_file.volume_label,
               'online_viewer', course_file.online_viewer,
               'access_after_days', course_file.access_after_days,
               'available', course_file.downloadable
                    AND course_file.scan_status = 'ready'
                    AND enrollment.access_granted_at + make_interval(days => course_file.access_after_days) <= CURRENT_TIMESTAMP,
               'download_path', CASE
                    WHEN course_file.downloadable
                     AND course_file.scan_status = 'ready'
                     AND enrollment.access_granted_at + make_interval(days => course_file.access_after_days) <= CURRENT_TIMESTAMP
                    THEN '/api/v3/learning/course/' || $2::text || '/files/' || item.id::text || '/download'
                    ELSE NULL END))
           ELSE '{}'::jsonb
       END
FROM learning.chapters chapter
JOIN LATERAL (
    SELECT access_granted_at
    FROM learning.enrollments value
    WHERE value.account_id = $1::uuid AND value.course_id = chapter.course_id
      AND value.status IN ('active', 'completed') AND value.revoked_at IS NULL
      AND (value.access_expires_at IS NULL OR value.access_expires_at > CURRENT_TIMESTAMP)
    ORDER BY value.access_granted_at DESC, value.id DESC LIMIT 1
) enrollment ON true
LEFT JOIN LATERAL (`+localizedChapterTranslationSQL("chapter.id", "$3")+`) chapter_translation ON true
JOIN learning.chapter_items item ON item.chapter_id = chapter.id
LEFT JOIN learning.text_lessons lesson ON lesson.chapter_item_id = item.id AND lesson.status = 'active'
LEFT JOIN LATERAL (`+localizedTranslationSQL("learning.text_lesson_translations", "chapter_item_id", "lesson.chapter_item_id", "$3", "title, summary, content_html")+`) text_translation ON lesson.chapter_item_id IS NOT NULL
LEFT JOIN learning.live_sessions session ON session.chapter_item_id = item.id AND session.status = 'active' AND session.deleted_at IS NULL
LEFT JOIN LATERAL (`+localizedTranslationSQL("learning.live_session_translations", "chapter_item_id", "session.chapter_item_id", "$3", "title, description")+`) session_translation ON session.chapter_item_id IS NOT NULL
LEFT JOIN learning.quizzes quiz ON quiz.chapter_item_id = item.id AND quiz.status = 'active'
LEFT JOIN LATERAL (`+localizedTranslationSQL("learning.quiz_translations", "chapter_item_id", "quiz.chapter_item_id", "$3", "title, description")+`) quiz_translation ON quiz.chapter_item_id IS NOT NULL
LEFT JOIN learning.assignments assignment ON assignment.chapter_item_id = item.id AND assignment.status = 'active'
LEFT JOIN LATERAL (`+localizedTranslationSQL("learning.assignment_translations", "chapter_item_id", "assignment.chapter_item_id", "$3", "title, description")+`) assignment_translation ON assignment.chapter_item_id IS NOT NULL
LEFT JOIN learning.course_files course_file ON course_file.chapter_item_id = item.id
    AND course_file.status = 'active' AND course_file.deleted_at IS NULL
LEFT JOIN LATERAL (`+localizedTranslationSQL("learning.course_file_translations", "chapter_item_id", "course_file.chapter_item_id", "$3", "title, description")+`) file_translation ON course_file.chapter_item_id IS NOT NULL
LEFT JOIN learning.item_completions completion
       ON completion.chapter_item_id = item.id AND completion.account_id = $1::uuid
WHERE chapter.course_id = $2::uuid AND chapter.status = 'active'
  AND (lesson.chapter_item_id IS NOT NULL OR session.chapter_item_id IS NOT NULL
       OR quiz.chapter_item_id IS NOT NULL OR assignment.chapter_item_id IS NOT NULL
       OR course_file.chapter_item_id IS NOT NULL)
ORDER BY chapter.display_order, chapter.id, item.display_order, item.id`, accountID, courseID, locale)
	if err != nil {
		return nil, 0, 0, fmt.Errorf("query learning chapters: %w", err)
	}
	defer rows.Close()

	chapters := make([]LearningChapter, 0)
	chapterIndex := make(map[string]int)
	completed, total := 0, 0
	for rows.Next() {
		var chapter LearningChapter
		var item LearningItem
		var contentHTML string
		var metadataJSON []byte
		if err := rows.Scan(
			&chapter.PublicID, &chapter.Title, &chapter.DisplayOrder, &chapter.RequireAllContent,
			&item.PublicID, &item.Type, &item.DisplayOrder, &item.Title, &item.Summary,
			&contentHTML, &item.Completed, &metadataJSON,
		); err != nil {
			return nil, 0, 0, fmt.Errorf("scan learning item: %w", err)
		}
		item.ContentText = plainText(contentHTML)
		if err := json.Unmarshal(metadataJSON, &item.Metadata); err != nil {
			return nil, 0, 0, fmt.Errorf("decode learning metadata: %w", err)
		}
		index, exists := chapterIndex[chapter.PublicID]
		if !exists {
			chapter.Items = []LearningItem{}
			chapters = append(chapters, chapter)
			index = len(chapters) - 1
			chapterIndex[chapter.PublicID] = index
		}
		chapters[index].Items = append(chapters[index].Items, item)
		total++
		if item.Completed {
			completed++
		}
	}
	return chapters, completed, total, rows.Err()
}

func (repository *PostgresRepository) SetCompletion(ctx context.Context, accountID, courseIdentifier, itemID string, completed bool) (CompletionResult, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return CompletionResult{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	var courseID, resolvedItemID string
	err = tx.QueryRow(ctx, `
SELECT course.id::text, item.id::text
FROM learning.courses course
JOIN learning.chapters chapter ON chapter.course_id = course.id AND chapter.status = 'active'
JOIN learning.chapter_items item ON item.chapter_id = chapter.id
WHERE (course.id::text = $2 OR course.slug = $2) AND item.id = $3::uuid
  AND course.deleted_at IS NULL AND course.status = 'active'
  AND item.item_type IN ('file', 'session', 'text_lesson')
  AND EXISTS (
      SELECT 1 FROM learning.enrollments enrollment
      WHERE enrollment.course_id = course.id AND enrollment.account_id = $1::uuid
        AND enrollment.status IN ('active', 'completed') AND enrollment.revoked_at IS NULL
        AND (enrollment.access_expires_at IS NULL OR enrollment.access_expires_at > CURRENT_TIMESTAMP)
  )
FOR UPDATE OF course`, accountID, strings.TrimSpace(courseIdentifier), strings.TrimSpace(itemID)).Scan(&courseID, &resolvedItemID)
	if errors.Is(err, pgx.ErrNoRows) {
		return CompletionResult{}, ErrItemInvalid
	}
	if err != nil {
		return CompletionResult{}, fmt.Errorf("resolve completable item: %w", err)
	}

	var changed bool
	if completed {
		result, executionErr := tx.Exec(ctx, `
INSERT INTO learning.item_completions (account_id, chapter_item_id, source_kind, completed_at)
VALUES ($1::uuid, $2::uuid, 'manual', CURRENT_TIMESTAMP)
ON CONFLICT (account_id, chapter_item_id) DO NOTHING`, accountID, resolvedItemID)
		err = executionErr
		changed = executionErr == nil && result.RowsAffected() > 0
	} else {
		result, executionErr := tx.Exec(ctx, `
DELETE FROM learning.item_completions
WHERE account_id = $1::uuid AND chapter_item_id = $2::uuid AND source_kind = 'manual'`, accountID, resolvedItemID)
		err = executionErr
		changed = executionErr == nil && result.RowsAffected() > 0
	}
	if err != nil {
		return CompletionResult{}, fmt.Errorf("store item completion: %w", err)
	}

	if changed {
		eventType := "LearningItemCompleted"
		action := "learning.item.completed"
		if !completed {
			eventType = "LearningItemReopened"
			action = "learning.item.reopened"
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO platform.outbox_events (aggregate_type, aggregate_id, event_type, payload, metadata)
VALUES ('learning_item', $1::text, $2::text, jsonb_build_object(
    'account_public_id', $3::text,
    'course_public_id', $4::text,
    'item_public_id', $1,
    'completed', $5::boolean
), '{"contains_private_data":false}'::jsonb)`, resolvedItemID, eventType, accountID, courseID, completed); err != nil {
			return CompletionResult{}, fmt.Errorf("record completion event: %w", err)
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO platform.audit_events (
    actor_public_id, action, resource_type, resource_public_id, changes, context
) VALUES (
    $1::uuid, $2::text, 'learning_item', $3::text,
    jsonb_build_object('completed', $4::boolean),
    jsonb_build_object('course_public_id', $5::text)
)`, accountID, action, resolvedItemID, completed, courseID); err != nil {
			return CompletionResult{}, fmt.Errorf("audit completion change: %w", err)
		}
	}

	result := CompletionResult{ItemPublicID: resolvedItemID, Completed: completed}
	if err := tx.QueryRow(ctx, `
SELECT count(item.id)::int,
       count(completion.id)::int
FROM learning.chapters chapter
JOIN learning.chapter_items item ON item.chapter_id = chapter.id
LEFT JOIN learning.item_completions completion
       ON completion.chapter_item_id = item.id AND completion.account_id = $1::uuid
WHERE chapter.course_id = $2::uuid AND chapter.status = 'active'`, accountID, courseID).Scan(&result.TotalItems, &result.CompletedItems); err != nil {
		return CompletionResult{}, fmt.Errorf("calculate learning progress: %w", err)
	}
	result.Progress = progressPercent(result.CompletedItems, result.TotalItems)
	if result.Progress >= 100 {
		if _, err := repository.ensureCourseCertificate(ctx, tx, accountID, courseID); err != nil {
			return CompletionResult{}, err
		}
	}
	result.Certificates, err = repository.loadCertificatesForCourse(ctx, tx, accountID, courseID)
	if err != nil {
		return CompletionResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return CompletionResult{}, err
	}
	return result, nil
}

func progressPercent(completed, total int) float64 {
	if total < 1 || completed < 1 {
		return 0
	}
	return math.Round((float64(completed)*100/float64(total))*100) / 100
}

func plainText(value string) string {
	if value == "" {
		return ""
	}
	return strings.Join(strings.Fields(html.UnescapeString(htmlTagPattern.ReplaceAllString(value, " "))), " ")
}
