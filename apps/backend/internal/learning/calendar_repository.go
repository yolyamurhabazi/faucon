package learning

import (
	"context"
	"fmt"
	"net/url"
	"strings"
)

// ListCalendar derives the learner calendar from the authoritative learning
// records. No second mutable calendar table is introduced, so changes to an
// enrollment, session, quiz or assignment are immediately reflected.
func (repository *PostgresRepository) ListCalendar(ctx context.Context, accountID string, query CalendarQuery) ([]LearningCalendarEvent, error) {
	locale := normalizeLocale(query.Locale)
	rows, err := repository.pool.Query(ctx, `
WITH enrolled AS (
    SELECT DISTINCT ON (enrollment.course_id)
           enrollment.id, enrollment.status, enrollment.access_granted_at,
           enrollment.access_expires_at, course.id AS course_id, course.slug,
           COALESCE(course_translation.title, '') AS course_title,
           course.starts_at
    FROM learning.enrollments enrollment
    JOIN learning.courses course
      ON course.id = enrollment.course_id
     AND course.status = 'active' AND course.deleted_at IS NULL
    LEFT JOIN LATERAL (`+localizedCourseTranslationSQL("course.id", "$2")+`) course_translation ON true
    WHERE enrollment.account_id = $1::uuid
      AND enrollment.status IN ('active', 'completed')
      AND enrollment.revoked_at IS NULL
    ORDER BY enrollment.course_id, enrollment.access_granted_at DESC, enrollment.id DESC
), calendar_events AS (
    SELECT 'course_start'::text AS event_type, enrolled.course_id AS resource_id,
           enrolled.course_id, enrolled.slug, enrolled.course_title,
           enrolled.course_title AS title, enrolled.starts_at AS starts_at,
           NULL::timestamptz AS ends_at, false AS all_day,
           (enrolled.status = 'completed') AS completed
    FROM enrolled
    WHERE enrolled.starts_at IS NOT NULL

    UNION ALL

    SELECT 'course_access_expiry', enrolled.id, enrolled.course_id, enrolled.slug,
           enrolled.course_title, enrolled.course_title, enrolled.access_expires_at,
           NULL::timestamptz, true, (enrolled.status = 'completed')
    FROM enrolled
    WHERE enrolled.access_expires_at IS NOT NULL

    UNION ALL

    SELECT 'live_session', session.chapter_item_id, enrolled.course_id, enrolled.slug,
           enrolled.course_title, COALESCE(session_translation.title, enrolled.course_title),
           session.scheduled_at,
           CASE WHEN session.duration_minutes IS NULL OR session.duration_minutes <= 0
                THEN NULL ELSE session.scheduled_at + make_interval(mins => session.duration_minutes) END,
           false,
           EXISTS (
               SELECT 1 FROM learning.live_session_attendance attendance
               WHERE attendance.session_item_id = session.chapter_item_id
                 AND attendance.account_id = $1::uuid AND attendance.status IN ('present', 'late')
           )
    FROM enrolled
    JOIN learning.chapters chapter ON chapter.course_id = enrolled.course_id AND chapter.status = 'active'
    JOIN learning.chapter_items item ON item.chapter_id = chapter.id AND item.item_type = 'session'
    JOIN learning.live_sessions session
      ON session.chapter_item_id = item.id AND session.status = 'active' AND session.deleted_at IS NULL
    LEFT JOIN LATERAL (`+localizedTranslationSQL("learning.live_session_translations", "chapter_item_id", "session.chapter_item_id", "$2", "title")+`) session_translation ON true
    WHERE session.scheduled_at IS NOT NULL

    UNION ALL

    SELECT 'quiz_expiry', quiz.chapter_item_id, enrolled.course_id, enrolled.slug,
           enrolled.course_title, COALESCE(quiz_translation.title, enrolled.course_title),
           date_trunc('day', enrolled.access_granted_at) + interval '1 day' + make_interval(days => quiz.expiry_days),
           NULL::timestamptz, true,
           EXISTS (
               SELECT 1 FROM learning.quiz_attempts attempt
               WHERE attempt.quiz_item_id = quiz.chapter_item_id
                 AND attempt.account_id = $1::uuid AND attempt.status = 'passed'
           )
    FROM enrolled
    JOIN learning.chapters chapter ON chapter.course_id = enrolled.course_id AND chapter.status = 'active'
    JOIN learning.chapter_items item ON item.chapter_id = chapter.id AND item.item_type = 'quiz'
    JOIN learning.quizzes quiz ON quiz.chapter_item_id = item.id AND quiz.status = 'active'
    LEFT JOIN LATERAL (`+localizedTranslationSQL("learning.quiz_translations", "chapter_item_id", "quiz.chapter_item_id", "$2", "title")+`) quiz_translation ON true
    WHERE quiz.expiry_days IS NOT NULL

    UNION ALL

    SELECT 'assignment_deadline', assignment.chapter_item_id, enrolled.course_id, enrolled.slug,
           enrolled.course_title, COALESCE(assignment_translation.title, enrolled.course_title),
           enrolled.access_granted_at + make_interval(days => assignment.deadline_days),
           NULL::timestamptz, true,
           EXISTS (
               SELECT 1 FROM learning.assignment_attempts attempt
               WHERE attempt.assignment_item_id = assignment.chapter_item_id
                 AND attempt.account_id = $1::uuid AND attempt.status = 'passed'
           )
    FROM enrolled
    JOIN learning.chapters chapter ON chapter.course_id = enrolled.course_id AND chapter.status = 'active'
    JOIN learning.chapter_items item ON item.chapter_id = chapter.id AND item.item_type = 'assignment'
    JOIN learning.assignments assignment
      ON assignment.chapter_item_id = item.id AND assignment.status = 'active'
    LEFT JOIN LATERAL (`+localizedTranslationSQL("learning.assignment_translations", "chapter_item_id", "assignment.chapter_item_id", "$2", "title")+`) assignment_translation ON true
    WHERE assignment.deadline_days IS NOT NULL
)
SELECT event_type || ':' || resource_id::text, event_type, resource_id::text,
       course_id::text, slug, course_title, title, starts_at, ends_at,
       all_day, completed
FROM calendar_events
WHERE starts_at >= $3::timestamptz AND starts_at < $4::timestamptz
ORDER BY starts_at, event_type, resource_id`, accountID, locale, query.From, query.To)
	if err != nil {
		return nil, fmt.Errorf("list learning calendar: %w", err)
	}
	defer rows.Close()

	events := make([]LearningCalendarEvent, 0)
	for rows.Next() {
		var event LearningCalendarEvent
		if err := rows.Scan(
			&event.PublicID, &event.Type, &event.ResourceID, &event.CoursePublicID,
			&event.CourseSlug, &event.CourseTitle, &event.Title, &event.StartsAt,
			&event.EndsAt, &event.AllDay, &event.Completed,
		); err != nil {
			return nil, fmt.Errorf("scan learning calendar event: %w", err)
		}
		event.Title = strings.TrimSpace(event.Title)
		event.CourseTitle = strings.TrimSpace(event.CourseTitle)
		event.ActionPath = "/course/" + url.PathEscape(event.CourseSlug) + "/learning"
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate learning calendar: %w", err)
	}
	return events, nil
}
