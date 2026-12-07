package learning

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/jackc/pgx/v5"
)

// GetInstructorCourseReport returns a pedagogical report only when the actor
// owns or teaches the course, unless an explicit administrative permission was
// resolved by the HTTP layer. Contact details and assessment answers are never
// projected by this query.
func (repository *PostgresRepository) GetInstructorCourseReport(
	ctx context.Context,
	actorID string,
	identifier string,
	query InstructorCourseReportQuery,
) (InstructorCourseReport, error) {
	query = normalizeInstructorCourseReportQuery(query)
	var report InstructorCourseReport
	var courseID string
	err := repository.pool.QueryRow(ctx, `
SELECT course.id::text, course.slug, COALESCE(translation.title, ''), course.type, course.status
FROM learning.courses course
LEFT JOIN LATERAL (`+localizedCourseTranslationSQL("course.id", "$1")+`) translation ON true
WHERE course.deleted_at IS NULL
  AND (course.id::text = $2 OR course.slug = $2)
  AND ($4::boolean OR course.creator_id = $3::uuid OR course.teacher_id = $3::uuid)
LIMIT 1`, query.Locale, strings.TrimSpace(identifier), actorID, query.CanManageAll).Scan(
		&courseID, &report.Course.Slug, &report.Course.Title, &report.Course.Type, &report.Course.Status,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return InstructorCourseReport{}, ErrNotFound
	}
	if err != nil {
		return InstructorCourseReport{}, fmt.Errorf("authorize instructor course report: %w", err)
	}
	report.Course.PublicID = courseID
	report.Course.ReportPath = "/panel/courses/" + report.Course.Slug + "/report"

	if err := repository.loadInstructorCourseReportSummary(ctx, courseID, &report.Summary); err != nil {
		return InstructorCourseReport{}, err
	}
	activity, err := repository.loadInstructorCourseMonthlyActivity(ctx, courseID)
	if err != nil {
		return InstructorCourseReport{}, err
	}
	report.MonthlyActivity = activity
	learners, page, err := repository.loadInstructorCourseLearners(ctx, courseID, query)
	if err != nil {
		return InstructorCourseReport{}, err
	}
	report.Learners, report.Page = learners, page
	return report, nil
}

func (repository *PostgresRepository) loadInstructorCourseReportSummary(ctx context.Context, courseID string, summary *InstructorCourseReportSummary) error {
	err := repository.pool.QueryRow(ctx, instructorReportLearnerCTE()+`,
quiz_stats AS (
    SELECT count(*) FILTER (WHERE attempt.status = 'passed')::int AS passed,
           count(*) FILTER (WHERE attempt.status = 'failed')::int AS failed,
           count(*) FILTER (WHERE attempt.status = 'waiting')::int AS pending,
           round(avg((attempt.user_grade * 100.0) / NULLIF(quiz.total_mark, 0))
                 FILTER (WHERE attempt.status IN ('passed', 'failed') AND attempt.user_grade IS NOT NULL), 2) AS average_percent
    FROM learning.quiz_attempts attempt
    JOIN active_enrollments enrollment ON enrollment.account_id = attempt.account_id
    JOIN learning.quizzes quiz ON quiz.chapter_item_id = attempt.quiz_item_id
    JOIN learning.chapter_items item ON item.id = quiz.chapter_item_id
    JOIN learning.chapters chapter ON chapter.id = item.chapter_id AND chapter.course_id = $1::uuid
),
assignment_stats AS (
    SELECT count(*) FILTER (WHERE attempt.status = 'passed')::int AS passed,
           count(*) FILTER (WHERE attempt.status = 'not_passed')::int AS failed,
           count(*) FILTER (WHERE attempt.status = 'pending')::int AS pending,
           round(avg((attempt.grade * 100.0) / NULLIF(assignment.grade, 0))
                 FILTER (WHERE attempt.status IN ('passed', 'not_passed') AND attempt.grade IS NOT NULL), 2) AS average_percent
    FROM learning.assignment_attempts attempt
    JOIN active_enrollments enrollment ON enrollment.account_id = attempt.account_id
    JOIN learning.assignments assignment ON assignment.chapter_item_id = attempt.assignment_item_id
    JOIN learning.chapter_items item ON item.id = assignment.chapter_item_id
    JOIN learning.chapters chapter ON chapter.id = item.chapter_id AND chapter.course_id = $1::uuid
),
attendance_stats AS (
    SELECT count(*) FILTER (WHERE attendance.status = 'present')::int AS present,
           count(*) FILTER (WHERE attendance.status = 'late')::int AS late,
           count(*) FILTER (WHERE attendance.status = 'absent')::int AS absent,
           count(DISTINCT attendance.account_id) FILTER (WHERE attendance.status IN ('present', 'late'))::int AS unique_attendees
    FROM learning.live_session_attendance attendance
    JOIN active_enrollments enrollment ON enrollment.account_id = attendance.account_id
    JOIN learning.live_sessions session ON session.chapter_item_id = attendance.session_item_id
    JOIN learning.chapter_items item ON item.id = session.chapter_item_id
    JOIN learning.chapters chapter ON chapter.id = item.chapter_id AND chapter.course_id = $1::uuid
),
session_stats AS (
    SELECT count(*)::int AS total
    FROM learning.live_sessions session
    JOIN learning.chapter_items item ON item.id = session.chapter_item_id
    JOIN learning.chapters chapter ON chapter.id = item.chapter_id
    WHERE chapter.course_id = $1::uuid AND chapter.status = 'active'
      AND session.status = 'active' AND session.deleted_at IS NULL
)
SELECT count(progress.account_id)::int,
       count(*) FILTER (WHERE progress.total_items > 0 AND progress.completed_items >= progress.total_items)::int,
       count(*) FILTER (WHERE progress.completed_items > 0 AND (progress.total_items = 0 OR progress.completed_items < progress.total_items))::int,
       count(*) FILTER (WHERE progress.completed_items = 0)::int,
       COALESCE(round(avg(progress.progress_percent), 2), 0),
       COALESCE(round(sum(progress.learning_minutes), 1), 0),
       quiz_stats.passed, quiz_stats.failed, quiz_stats.pending, quiz_stats.average_percent,
       assignment_stats.passed, assignment_stats.failed, assignment_stats.pending, assignment_stats.average_percent,
       session_stats.total, attendance_stats.present, attendance_stats.late, attendance_stats.absent, attendance_stats.unique_attendees
FROM learner_progress progress
CROSS JOIN quiz_stats
CROSS JOIN assignment_stats
CROSS JOIN attendance_stats
CROSS JOIN session_stats
GROUP BY quiz_stats.passed, quiz_stats.failed, quiz_stats.pending, quiz_stats.average_percent,
         assignment_stats.passed, assignment_stats.failed, assignment_stats.pending, assignment_stats.average_percent,
         session_stats.total, attendance_stats.present, attendance_stats.late, attendance_stats.absent, attendance_stats.unique_attendees`, courseID).Scan(
		&summary.LearnersTotal, &summary.CompletedLearners, &summary.InProgressLearners, &summary.NotStartedLearners,
		&summary.AverageProgressPercent, &summary.LearningMinutes,
		&summary.QuizPassed, &summary.QuizFailed, &summary.QuizPending, &summary.QuizAveragePercent,
		&summary.AssignmentPassed, &summary.AssignmentFailed, &summary.AssignmentPending, &summary.AssignmentAveragePercent,
		&summary.LiveSessionsTotal, &summary.AttendancePresent, &summary.AttendanceLate, &summary.AttendanceAbsent, &summary.UniqueAttendees,
	)
	if err != nil {
		return fmt.Errorf("query instructor course report summary: %w", err)
	}
	return nil
}

func (repository *PostgresRepository) loadInstructorCourseMonthlyActivity(ctx context.Context, courseID string) ([]InstructorCourseMonthlyActivity, error) {
	rows, err := repository.pool.Query(ctx, `
WITH months AS (
    SELECT generate_series(
        date_trunc('year', CURRENT_DATE),
        date_trunc('year', CURRENT_DATE) + interval '11 months',
        interval '1 month'
    ) AS month_start
)
SELECT to_char(month.month_start, 'YYYY-MM'),
       round(COALESCE(sum(activity.seconds_spent), 0) / 60.0, 1)
FROM months month
LEFT JOIN learning.activity_sessions activity
       ON activity.course_id = $1::uuid
      AND activity.entered_at >= month.month_start
      AND activity.entered_at < month.month_start + interval '1 month'
GROUP BY month.month_start
ORDER BY month.month_start`, courseID)
	if err != nil {
		return nil, fmt.Errorf("query instructor course monthly activity: %w", err)
	}
	defer rows.Close()
	items := make([]InstructorCourseMonthlyActivity, 0, 12)
	for rows.Next() {
		var item InstructorCourseMonthlyActivity
		if err := rows.Scan(&item.Month, &item.Minutes); err != nil {
			return nil, fmt.Errorf("scan instructor course monthly activity: %w", err)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (repository *PostgresRepository) loadInstructorCourseLearners(ctx context.Context, courseID string, query InstructorCourseReportQuery) ([]InstructorCourseLearner, PageMetadata, error) {
	arguments := []any{courseID, query.Search, query.Status, query.PerPage, (query.Page - 1) * query.PerPage}
	rows, err := repository.pool.Query(ctx, instructorReportLearnerCTE()+`,
quiz_by_learner AS (
    SELECT attempt.account_id,
           count(*)::int AS attempts,
           count(*) FILTER (WHERE attempt.status = 'passed')::int AS passed
    FROM learning.quiz_attempts attempt
    JOIN learning.quizzes quiz ON quiz.chapter_item_id = attempt.quiz_item_id
    JOIN learning.chapter_items item ON item.id = quiz.chapter_item_id
    JOIN learning.chapters chapter ON chapter.id = item.chapter_id AND chapter.course_id = $1::uuid
    GROUP BY attempt.account_id
),
assignment_by_learner AS (
    SELECT attempt.account_id,
           count(*)::int AS attempts,
           count(*) FILTER (WHERE attempt.status = 'passed')::int AS passed
    FROM learning.assignment_attempts attempt
    JOIN learning.assignments assignment ON assignment.chapter_item_id = attempt.assignment_item_id
    JOIN learning.chapter_items item ON item.id = assignment.chapter_item_id
    JOIN learning.chapters chapter ON chapter.id = item.chapter_id AND chapter.course_id = $1::uuid
    GROUP BY attempt.account_id
),
attendance_by_learner AS (
    SELECT attendance.account_id,
           count(*) FILTER (WHERE attendance.status IN ('present', 'late'))::int AS attended
    FROM learning.live_session_attendance attendance
    JOIN learning.live_sessions session ON session.chapter_item_id = attendance.session_item_id
    JOIN learning.chapter_items item ON item.id = session.chapter_item_id
    JOIN learning.chapters chapter ON chapter.id = item.chapter_id AND chapter.course_id = $1::uuid
    GROUP BY attendance.account_id
)
SELECT progress.account_id::text, account.display_name, progress.enrollment_status,
       progress.enrolled_at, progress.access_expires_at,
       progress.completed_items, progress.total_items, progress.progress_percent,
       progress.learning_minutes,
       COALESCE(quiz.passed, 0), COALESCE(quiz.attempts, 0),
       COALESCE(assignment.passed, 0), COALESCE(assignment.attempts, 0),
       COALESCE(attendance.attended, 0), progress.last_activity_at,
       count(*) OVER()::int
FROM learner_progress progress
JOIN identity.accounts account ON account.id = progress.account_id
LEFT JOIN quiz_by_learner quiz ON quiz.account_id = progress.account_id
LEFT JOIN assignment_by_learner assignment ON assignment.account_id = progress.account_id
LEFT JOIN attendance_by_learner attendance ON attendance.account_id = progress.account_id
WHERE ($2::text = '' OR account.display_name ILIKE '%' || $2 || '%')
  AND ($3::text = '' OR progress.progress_status = $3)
ORDER BY `+instructorCourseLearnerOrder(query.Sort)+`
LIMIT $4 OFFSET $5`, arguments...)
	if err != nil {
		return nil, PageMetadata{}, fmt.Errorf("query instructor course learners: %w", err)
	}
	defer rows.Close()
	items := make([]InstructorCourseLearner, 0, query.PerPage)
	total := 0
	for rows.Next() {
		var item InstructorCourseLearner
		if err := rows.Scan(
			&item.PublicID, &item.DisplayName, &item.EnrollmentStatus, &item.EnrolledAt, &item.AccessExpiresAt,
			&item.CompletedItems, &item.TotalItems, &item.ProgressPercent, &item.LearningMinutes,
			&item.PassedQuizzes, &item.QuizAttempts, &item.PassedAssignments, &item.AssignmentAttempts,
			&item.AttendedSessions, &item.LastActivityAt, &total,
		); err != nil {
			return nil, PageMetadata{}, fmt.Errorf("scan instructor course learner: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, PageMetadata{}, err
	}
	lastPage := 1
	if total > 0 {
		lastPage = int(math.Ceil(float64(total) / float64(query.PerPage)))
	}
	return items, PageMetadata{CurrentPage: query.Page, LastPage: lastPage, PerPage: query.PerPage, Total: total}, nil
}

func instructorReportLearnerCTE() string {
	return `
WITH course_items AS (
    SELECT count(item.id)::int AS total
    FROM learning.chapters chapter
    JOIN learning.chapter_items item ON item.chapter_id = chapter.id
    WHERE chapter.course_id = $1::uuid AND chapter.status = 'active'
),
active_enrollments AS (
    SELECT DISTINCT ON (enrollment.account_id)
           enrollment.account_id, enrollment.status, enrollment.access_granted_at,
           enrollment.access_expires_at, enrollment.completed_at
    FROM learning.enrollments enrollment
    WHERE enrollment.course_id = $1::uuid
      AND enrollment.revoked_at IS NULL
      AND enrollment.status IN ('active', 'completed', 'expired')
    ORDER BY enrollment.account_id, enrollment.access_granted_at DESC, enrollment.id DESC
),
completion_by_learner AS (
    SELECT enrollment.account_id, count(completion.id)::int AS completed
    FROM active_enrollments enrollment
    LEFT JOIN learning.item_completions completion
           ON completion.account_id = enrollment.account_id
          AND EXISTS (
              SELECT 1
              FROM learning.chapter_items item
              JOIN learning.chapters chapter ON chapter.id = item.chapter_id
              WHERE item.id = completion.chapter_item_id
                AND chapter.course_id = $1::uuid AND chapter.status = 'active'
          )
    GROUP BY enrollment.account_id
),
activity_by_learner AS (
    SELECT enrollment.account_id,
           COALESCE(round(sum(activity.seconds_spent) / 60.0, 1), 0) AS minutes,
           max(COALESCE(activity.exited_at, activity.entered_at)) AS last_activity_at
    FROM active_enrollments enrollment
    LEFT JOIN learning.activity_sessions activity
           ON activity.account_id = enrollment.account_id AND activity.course_id = $1::uuid
    GROUP BY enrollment.account_id
),
learner_progress AS (
    SELECT enrollment.account_id, enrollment.status AS enrollment_status,
           enrollment.access_granted_at AS enrolled_at, enrollment.access_expires_at,
           COALESCE(completion.completed, 0)::int AS completed_items,
           course_items.total AS total_items,
           CASE WHEN course_items.total < 1 THEN 0
                ELSE round(COALESCE(completion.completed, 0) * 100.0 / course_items.total, 2) END AS progress_percent,
           CASE WHEN course_items.total > 0 AND COALESCE(completion.completed, 0) >= course_items.total THEN 'completed'
                WHEN COALESCE(completion.completed, 0) > 0 THEN 'in_progress'
                ELSE 'not_started' END AS progress_status,
           activity.minutes AS learning_minutes, activity.last_activity_at
    FROM active_enrollments enrollment
    CROSS JOIN course_items
    LEFT JOIN completion_by_learner completion ON completion.account_id = enrollment.account_id
    LEFT JOIN activity_by_learner activity ON activity.account_id = enrollment.account_id
)`
}

func normalizeInstructorCourseReportQuery(query InstructorCourseReportQuery) InstructorCourseReportQuery {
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

func instructorCourseLearnerOrder(sortValue string) string {
	switch sortValue {
	case "oldest":
		return "progress.enrolled_at ASC, progress.account_id"
	case "progress_high":
		return "progress.progress_percent DESC, lower(account.display_name), progress.account_id"
	case "progress_low":
		return "progress.progress_percent ASC, lower(account.display_name), progress.account_id"
	case "activity_high":
		return "progress.learning_minutes DESC, lower(account.display_name), progress.account_id"
	case "name":
		return "lower(account.display_name), progress.account_id"
	default:
		return "progress.enrolled_at DESC, progress.account_id"
	}
}
