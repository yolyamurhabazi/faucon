package learning

import (
	"context"
	"fmt"
	"math"
	"strings"
)

func (repository *PostgresRepository) ListInstructorCourses(ctx context.Context, actorID string, query InstructorCourseQuery) (InstructorCoursePage, error) {
	query = normalizeInstructorCourseQuery(query)
	rows, err := repository.pool.Query(ctx, instructorCoursesCTE()+`
SELECT course.id::text, course.slug, course.title, course.summary,
       COALESCE(course.thumbnail, ''), course.type, course.status,
       COALESCE(course.duration_minutes, 0),
       COALESCE(learner.learners, 0), COALESCE(learner.completed, 0),
       COALESCE(review.pending, 0), course.updated_at,
       count(*) OVER()::int
FROM owned_courses course
LEFT JOIN learner_stats learner ON learner.course_id = course.id
LEFT JOIN review_stats review ON review.course_id = course.id
WHERE ($4::text = '' OR course.title ILIKE '%' || $4 || '%' OR course.summary ILIKE '%' || $4 || '%')
  AND ($5::text = '' OR course.status = $5)
  AND ($6::text = '' OR course.type = $6)
ORDER BY `+instructorCourseOrder(query.Sort)+`
LIMIT $7 OFFSET $8`, query.Locale, actorID, query.CanManageAll, query.Search, query.Status, query.Type, query.PerPage, (query.Page-1)*query.PerPage)
	if err != nil {
		return InstructorCoursePage{}, fmt.Errorf("query instructor courses: %w", err)
	}
	defer rows.Close()
	items := make([]InstructorCourseItem, 0, query.PerPage)
	total := 0
	for rows.Next() {
		var item InstructorCourseItem
		if err := rows.Scan(
			&item.PublicID, &item.Slug, &item.Title, &item.Summary, &item.Thumbnail,
			&item.Type, &item.Status, &item.DurationMinutes, &item.LearnersCount,
			&item.CompletedLearners, &item.PendingReviews, &item.UpdatedAt, &total,
		); err != nil {
			return InstructorCoursePage{}, fmt.Errorf("scan instructor course: %w", err)
		}
		item.PublicPath = "/course/" + item.Slug
		item.ReportPath = "/panel/courses/" + item.Slug + "/report"
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return InstructorCoursePage{}, err
	}
	var summary InstructorCourseListSummary
	if err := repository.pool.QueryRow(ctx, instructorCoursesCTE()+`
SELECT count(course.id)::int,
       count(course.id) FILTER (WHERE course.status = 'active')::int,
       count(course.id) FILTER (WHERE course.status = 'is_draft')::int,
       COALESCE(sum(course.duration_minutes), 0)::int,
       COALESCE(sum(learner.learners), 0)::int,
       COALESCE(sum(review.pending), 0)::int
FROM owned_courses course
LEFT JOIN learner_stats learner ON learner.course_id = course.id
LEFT JOIN review_stats review ON review.course_id = course.id`, query.Locale, actorID, query.CanManageAll).Scan(
		&summary.TotalCourses, &summary.ActiveCourses, &summary.DraftCourses,
		&summary.TotalDurationMinutes, &summary.LearnersTotal, &summary.PendingReviews,
	); err != nil {
		return InstructorCoursePage{}, fmt.Errorf("query instructor course list summary: %w", err)
	}
	lastPage := 1
	if total > 0 {
		lastPage = int(math.Ceil(float64(total) / float64(query.PerPage)))
	}
	return InstructorCoursePage{Items: items, Page: PageMetadata{CurrentPage: query.Page, LastPage: lastPage, PerPage: query.PerPage, Total: total}, Summary: summary}, nil
}

func instructorCoursesCTE() string {
	return `
WITH owned_courses AS (
    SELECT course.id, course.slug, course.type, course.status,
           COALESCE(course.duration_minutes, 0) AS duration_minutes,
           course.thumbnail, course.updated_at,
           COALESCE(translation.title, '') AS title,
           COALESCE(translation.summary, '') AS summary
    FROM learning.courses course
    LEFT JOIN LATERAL (` + localizedCourseTranslationSQL("course.id", "$1") + `) translation ON true
    WHERE course.deleted_at IS NULL
      AND ($3::boolean OR course.creator_id = $2::uuid OR course.teacher_id = $2::uuid)
),
course_items AS (
    SELECT course.id AS course_id, count(item.id)::int AS total_items
    FROM owned_courses course
    LEFT JOIN learning.chapters chapter ON chapter.course_id = course.id AND chapter.status = 'active'
    LEFT JOIN learning.chapter_items item ON item.chapter_id = chapter.id
    GROUP BY course.id
),
latest_enrollments AS (
    SELECT DISTINCT ON (enrollment.course_id, enrollment.account_id)
           enrollment.course_id, enrollment.account_id
    FROM learning.enrollments enrollment
    JOIN owned_courses course ON course.id = enrollment.course_id
    WHERE enrollment.revoked_at IS NULL AND enrollment.status IN ('active', 'completed', 'expired')
    ORDER BY enrollment.course_id, enrollment.account_id, enrollment.access_granted_at DESC, enrollment.id DESC
),
learner_progress AS (
    SELECT enrollment.course_id, enrollment.account_id, item_total.total_items,
           count(completion.id)::int AS completed_items
    FROM latest_enrollments enrollment
    JOIN course_items item_total ON item_total.course_id = enrollment.course_id
    LEFT JOIN learning.item_completions completion
           ON completion.account_id = enrollment.account_id
          AND EXISTS (
              SELECT 1 FROM learning.chapter_items item
              JOIN learning.chapters chapter ON chapter.id = item.chapter_id
              WHERE item.id = completion.chapter_item_id
                AND chapter.course_id = enrollment.course_id AND chapter.status = 'active'
          )
    GROUP BY enrollment.course_id, enrollment.account_id, item_total.total_items
),
learner_stats AS (
    SELECT course_id, count(*)::int AS learners,
           count(*) FILTER (WHERE total_items > 0 AND completed_items >= total_items)::int AS completed
    FROM learner_progress
    GROUP BY course_id
),
review_stats AS (
    SELECT candidate.course_id,
           sum(candidate.pending)::int AS pending
    FROM (
        SELECT chapter.course_id, count(*) FILTER (WHERE attempt.status = 'waiting')::int AS pending
        FROM learning.quiz_attempts attempt
        JOIN learning.quizzes quiz ON quiz.chapter_item_id = attempt.quiz_item_id
        JOIN learning.chapter_items item ON item.id = quiz.chapter_item_id
        JOIN learning.chapters chapter ON chapter.id = item.chapter_id
        JOIN owned_courses course ON course.id = chapter.course_id
        GROUP BY chapter.course_id
        UNION ALL
        SELECT chapter.course_id, count(*) FILTER (WHERE attempt.status = 'pending')::int AS pending
        FROM learning.assignment_attempts attempt
        JOIN learning.assignments assignment ON assignment.chapter_item_id = attempt.assignment_item_id
        JOIN learning.chapter_items item ON item.id = assignment.chapter_item_id
        JOIN learning.chapters chapter ON chapter.id = item.chapter_id
        JOIN owned_courses course ON course.id = chapter.course_id
        GROUP BY chapter.course_id
    ) candidate
    GROUP BY candidate.course_id
)`
}

func normalizeInstructorCourseQuery(query InstructorCourseQuery) InstructorCourseQuery {
	query.Search = strings.TrimSpace(query.Search)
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

func instructorCourseOrder(sortValue string) string {
	switch sortValue {
	case "oldest":
		return "course.updated_at ASC, course.id"
	case "title":
		return "lower(course.title), course.id"
	case "learners_high":
		return "COALESCE(learner.learners, 0) DESC, course.updated_at DESC, course.id"
	case "pending_reviews":
		return "COALESCE(review.pending, 0) DESC, course.updated_at DESC, course.id"
	default:
		return "course.updated_at DESC, course.id"
	}
}
