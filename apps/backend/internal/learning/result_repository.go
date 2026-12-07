package learning

import (
	"context"
	"fmt"
	"net/url"
	"strings"
)

func (repository *PostgresRepository) ListResults(ctx context.Context, accountID string, query LearningResultQuery) (LearningResultsPage, error) {
	query.Kind = strings.TrimSpace(query.Kind)
	query.Status = strings.TrimSpace(query.Status)
	query.Search = strings.TrimSpace(query.Search)
	query.Course = strings.TrimSpace(query.Course)
	query.Sort = strings.TrimSpace(query.Sort)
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
	if query.Sort == "" {
		query.Sort = "newest"
	}
	offset := (query.Page - 1) * query.PerPage
	base := learningResultsCTE("$2")
	filters := `
WHERE ($3::text = '' OR kind = $3::text)
  AND ($4::text = '' OR status = $4::text)
  AND ($5::text = '' OR strpos(lower(course_title || ' ' || title || ' ' || instructor_name), lower($5::text)) > 0)
  AND ($6::text = '' OR course_id::text = $6::text OR course_slug = $6::text)`

	var total int
	if err := repository.pool.QueryRow(ctx, base+` SELECT count(*)::int FROM results `+filters,
		accountID, query.Locale, query.Kind, query.Status, query.Search, query.Course,
	).Scan(&total); err != nil {
		return LearningResultsPage{}, fmt.Errorf("count learning results: %w", err)
	}

	rows, err := repository.pool.Query(ctx, base+`
SELECT id::text, kind, resource_id::text, course_id::text, course_slug,
       course_title, title, instructor_name, status, grade, maximum_grade,
       pass_grade, grade_percent, attempt_number, attempted_at, completed_at
FROM results `+filters+`
ORDER BY
  CASE WHEN $7::text = 'oldest' THEN attempted_at END ASC,
  CASE WHEN $7::text = 'grade_high' THEN grade_percent END DESC NULLS LAST,
  CASE WHEN $7::text = 'grade_low' THEN grade_percent END ASC NULLS LAST,
  CASE WHEN $7::text = 'newest' THEN attempted_at END DESC,
  attempted_at DESC, id DESC
LIMIT $8 OFFSET $9`, accountID, query.Locale, query.Kind, query.Status, query.Search,
		query.Course, query.Sort, query.PerPage, offset)
	if err != nil {
		return LearningResultsPage{}, fmt.Errorf("list learning results: %w", err)
	}
	defer rows.Close()
	items := make([]LearningResult, 0, query.PerPage)
	for rows.Next() {
		var item LearningResult
		if err := rows.Scan(
			&item.PublicID, &item.Kind, &item.ResourceID, &item.CoursePublicID,
			&item.CourseSlug, &item.CourseTitle, &item.Title, &item.InstructorName,
			&item.Status, &item.Grade, &item.MaximumGrade, &item.PassGrade,
			&item.GradePercent, &item.AttemptNumber, &item.AttemptedAt, &item.CompletedAt,
		); err != nil {
			return LearningResultsPage{}, fmt.Errorf("scan learning result: %w", err)
		}
		item.ActionPath = "/course/" + url.PathEscape(item.CourseSlug) + "/learning"
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return LearningResultsPage{}, fmt.Errorf("iterate learning results: %w", err)
	}

	var stats LearningResultStats
	if err := repository.pool.QueryRow(ctx, base+`
SELECT count(*)::int,
       count(*) FILTER (WHERE status = 'passed')::int,
       count(*) FILTER (WHERE status = 'failed')::int,
       count(*) FILTER (WHERE status = 'pending')::int,
       count(*) FILTER (WHERE status = 'in_progress')::int,
       count(*) FILTER (WHERE status = 'expired')::int,
       round((avg(grade_percent) FILTER (WHERE grade_percent IS NOT NULL))::numeric, 2)::float8
FROM results`, accountID, query.Locale).Scan(
		&stats.Total, &stats.Passed, &stats.Failed, &stats.Pending,
		&stats.InProgress, &stats.Expired, &stats.AveragePercent,
	); err != nil {
		return LearningResultsPage{}, fmt.Errorf("summarize learning results: %w", err)
	}

	lastPage := 1
	if total > 0 {
		lastPage = (total + query.PerPage - 1) / query.PerPage
	}
	return LearningResultsPage{Items: items, Page: PageMetadata{
		CurrentPage: query.Page, LastPage: lastPage, PerPage: query.PerPage, Total: total,
	}, Stats: stats}, nil
}

func learningResultsCTE(localeParameter string) string {
	return `
WITH results AS (
    SELECT attempt.id, 'quiz'::text AS kind, quiz.chapter_item_id AS resource_id,
           course.id AS course_id, course.slug AS course_slug,
           COALESCE(course_translation.title, '') AS course_title,
           COALESCE(quiz_translation.title, '') AS title,
           COALESCE(NULLIF(teacher.display_name, ''), 'Formateur') AS instructor_name,
           CASE attempt.status
             WHEN 'waiting' THEN 'pending'
             WHEN 'passed' THEN 'passed'
             WHEN 'failed' THEN 'failed'
             WHEN 'expired' THEN 'expired'
             ELSE 'in_progress'
           END AS status,
           attempt.user_grade::float8 AS grade, quiz.total_mark::float8 AS maximum_grade,
           quiz.pass_mark::float8 AS pass_grade,
           CASE WHEN attempt.user_grade IS NULL OR quiz.total_mark <= 0 THEN NULL
                ELSE round((attempt.user_grade * 100 / quiz.total_mark)::numeric, 2)::float8 END AS grade_percent,
           attempt.attempt_number, attempt.started_at AS attempted_at,
           COALESCE(attempt.completed_at, attempt.submitted_at) AS completed_at
    FROM learning.quiz_attempts attempt
    JOIN learning.quizzes quiz ON quiz.chapter_item_id = attempt.quiz_item_id
    JOIN learning.chapter_items item ON item.id = quiz.chapter_item_id
    JOIN learning.chapters chapter ON chapter.id = item.chapter_id
    JOIN learning.courses course ON course.id = chapter.course_id
    LEFT JOIN identity.accounts teacher ON teacher.id = course.teacher_id
    LEFT JOIN LATERAL (` + localizedCourseTranslationSQL("course.id", localeParameter) + `) course_translation ON true
    LEFT JOIN LATERAL (` + localizedTranslationSQL("learning.quiz_translations", "chapter_item_id", "quiz.chapter_item_id", localeParameter, "title") + `) quiz_translation ON true
    WHERE attempt.account_id = $1::uuid

    UNION ALL

    SELECT attempt.id, 'assignment', assignment.chapter_item_id, course.id, course.slug,
           COALESCE(course_translation.title, ''), COALESCE(assignment_translation.title, ''),
           COALESCE(NULLIF(teacher.display_name, ''), 'Formateur'),
           CASE attempt.status
             WHEN 'passed' THEN 'passed'
             WHEN 'not_passed' THEN 'failed'
             WHEN 'pending' THEN 'pending'
             ELSE 'in_progress'
           END,
           attempt.grade::float8, assignment.grade::float8, assignment.pass_grade::float8,
           CASE WHEN attempt.grade IS NULL OR assignment.grade <= 0 THEN NULL
                ELSE round((attempt.grade * 100 / assignment.grade)::numeric, 2)::float8 END,
           GREATEST(1, (
               SELECT count(*)::int FROM learning.assignment_messages message
               WHERE message.assignment_attempt_id = attempt.id
                 AND message.sender_id = attempt.account_id
                 AND message.message_kind = 'learner_submission'
           )),
           attempt.submitted_at, attempt.graded_at
    FROM learning.assignment_attempts attempt
    JOIN learning.assignments assignment ON assignment.chapter_item_id = attempt.assignment_item_id
    JOIN learning.chapter_items item ON item.id = assignment.chapter_item_id
    JOIN learning.chapters chapter ON chapter.id = item.chapter_id
    JOIN learning.courses course ON course.id = chapter.course_id
    LEFT JOIN identity.accounts teacher ON teacher.id = course.teacher_id
    LEFT JOIN LATERAL (` + localizedCourseTranslationSQL("course.id", localeParameter) + `) course_translation ON true
    LEFT JOIN LATERAL (` + localizedTranslationSQL("learning.assignment_translations", "chapter_item_id", "assignment.chapter_item_id", localeParameter, "title") + `) assignment_translation ON true
    WHERE attempt.account_id = $1::uuid
)
`
}
