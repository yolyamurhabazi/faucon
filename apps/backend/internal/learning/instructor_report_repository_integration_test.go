package learning

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresRepositoryBuildsAuthorizedInstructorCourseReport(t *testing.T) {
	databaseURL := os.Getenv("LMS_TEST_POSTGRES_URL")
	if databaseURL == "" {
		t.Skip("LMS_TEST_POSTGRES_URL is not configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}

	rows, err := pool.Query(ctx, `SELECT id::text FROM identity.accounts WHERE status = 'active' AND deleted_at IS NULL ORDER BY legacy_id NULLS LAST LIMIT 4`)
	if err != nil {
		t.Fatal(err)
	}
	accounts := make([]string, 0, 4)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		accounts = append(accounts, id)
	}
	rows.Close()
	if len(accounts) < 4 {
		pool.Close()
		t.Skip("four active accounts are required")
	}
	instructorID, learnerID, secondLearnerID, unrelatedID := accounts[0], accounts[1], accounts[2], accounts[3]

	now := time.Now().UTC().Truncate(time.Second)
	legacy := -time.Now().UnixNano()
	suffix := fmt.Sprintf("%d", -legacy)
	var courseID, chapterID, sessionID, quizID, assignmentID string
	t.Cleanup(func() {
		if courseID != "" {
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.quiz_attempts WHERE quiz_item_id IN (SELECT item.id FROM learning.chapter_items item JOIN learning.chapters chapter ON chapter.id = item.chapter_id WHERE chapter.course_id = $1::uuid)`, courseID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.assignment_attempts WHERE assignment_item_id IN (SELECT item.id FROM learning.chapter_items item JOIN learning.chapters chapter ON chapter.id = item.chapter_id WHERE chapter.course_id = $1::uuid)`, courseID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.item_completions WHERE chapter_item_id IN (SELECT item.id FROM learning.chapter_items item JOIN learning.chapters chapter ON chapter.id = item.chapter_id WHERE chapter.course_id = $1::uuid)`, courseID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.activity_sessions WHERE course_id = $1::uuid`, courseID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.enrollments WHERE course_id = $1::uuid`, courseID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.courses WHERE id = $1::uuid`, courseID)
		}
		pool.Close()
	})

	if err := pool.QueryRow(ctx, `
INSERT INTO learning.courses (
    legacy_id, creator_id, teacher_id, slug, type, status,
    duration_minutes, price_minor, currency, created_at, updated_at
) VALUES ($1, $2::uuid, $2::uuid, $3, 'course', 'active', 120, 0, 'USD', $4, $4)
RETURNING id::text`, legacy, instructorID, "qa-instructor-report-"+suffix, now).Scan(&courseID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.course_translations (legacy_id, course_id, locale, title) VALUES ($1, $2::uuid, 'fr', 'Rapport pédagogique QA')`, legacy, courseID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO learning.chapters (legacy_id, course_id, author_id, status, created_at) VALUES ($1, $2::uuid, $3::uuid, 'active', $4) RETURNING id::text`, legacy, courseID, instructorID, now).Scan(&chapterID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.chapter_translations (legacy_id, chapter_id, locale, title) VALUES ($1, $2::uuid, 'fr', 'Progression')`, legacy, chapterID); err != nil {
		t.Fatal(err)
	}
	for index, accountID := range []string{learnerID, secondLearnerID} {
		if _, err := pool.Exec(ctx, `INSERT INTO learning.enrollments (account_id, course_id, source_kind, status, access_granted_at) VALUES ($1::uuid, $2::uuid, 'manual', 'active', $3)`, accountID, courseID, now.Add(time.Duration(-index-1)*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	insertItem := func(kind string, itemLegacy int64) string {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, `INSERT INTO learning.chapter_items (legacy_id, chapter_id, author_id, item_type, item_legacy_id, created_at) VALUES ($1, $2::uuid, $3::uuid, $4, $1, $5) RETURNING id::text`, itemLegacy, chapterID, instructorID, kind, now).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}

	sessionID = insertItem("session", legacy-1)
	if _, err := pool.Exec(ctx, `INSERT INTO learning.live_sessions (chapter_item_id, legacy_id, creator_id, status, scheduled_at, duration_minutes, attendance_enabled, created_at, updated_at) VALUES ($1::uuid, $2, $3::uuid, 'active', $4, 60, true, $5, $5)`, sessionID, legacy-1, instructorID, now.Add(time.Hour), now); err != nil {
		t.Fatal(err)
	}
	quizID = insertItem("quiz", legacy-2)
	if _, err := pool.Exec(ctx, `INSERT INTO learning.quizzes (chapter_item_id, legacy_id, creator_id, status, pass_mark, total_mark, created_at, updated_at) VALUES ($1::uuid, $2, $3::uuid, 'active', 5, 10, $4, $4)`, quizID, legacy-2, instructorID, now); err != nil {
		t.Fatal(err)
	}
	assignmentID = insertItem("assignment", legacy-3)
	if _, err := pool.Exec(ctx, `INSERT INTO learning.assignments (chapter_item_id, legacy_id, creator_id, status, grade, pass_grade, created_at) VALUES ($1::uuid, $2, $3::uuid, 'active', 20, 10, $4)`, assignmentID, legacy-3, instructorID, now); err != nil {
		t.Fatal(err)
	}

	for _, itemID := range []string{sessionID, quizID, assignmentID} {
		if _, err := pool.Exec(ctx, `INSERT INTO learning.item_completions (account_id, chapter_item_id, source_kind, completed_at) VALUES ($1::uuid, $2::uuid, 'system', $3)`, learnerID, itemID, now); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.activity_sessions (legacy_id, account_id, course_id, page, entered_at, exited_at, seconds_spent) VALUES ($1, $2::uuid, $3::uuid, 'learning_page', $4, $5, 3600)`, legacy, learnerID, courseID, now.Add(-time.Hour), now); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.quiz_attempts (quiz_item_id, account_id, status, user_grade, submitted_at, attempt_number, started_at, completed_at) VALUES ($1::uuid, $2::uuid, 'passed', 8, $3, 1, $4, $3)`, quizID, learnerID, now, now.Add(-10*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.assignment_attempts (assignment_item_id, account_id, instructor_id, status, grade, submitted_at, updated_at, graded_at, reviewed_by) VALUES ($1::uuid, $2::uuid, $3::uuid, 'passed', 16, $4, $4, $4, $3::uuid)`, assignmentID, learnerID, instructorID, now); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.live_session_attendance (session_item_id, account_id, status, source_kind, joined_at) VALUES ($1::uuid, $2::uuid, 'present', 'manual', $3)`, sessionID, learnerID, now); err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool)
	courses, err := repository.ListInstructorCourses(ctx, instructorID, InstructorCourseQuery{Locale: "fr", Search: "pédagogique QA", Status: "active", Type: "course", Sort: "learners_high", Page: 1, PerPage: 12})
	if err != nil {
		t.Fatal(err)
	}
	if courses.Page.Total != 1 || len(courses.Items) != 1 || courses.Items[0].PublicID != courseID || courses.Items[0].LearnersCount != 2 || courses.Items[0].CompletedLearners != 1 || courses.Items[0].PendingReviews != 0 || courses.Summary.TotalCourses < 1 || courses.Summary.LearnersTotal < 2 {
		t.Fatalf("unexpected instructor course list %#v", courses)
	}
	otherCourses, err := repository.ListInstructorCourses(ctx, unrelatedID, InstructorCourseQuery{Locale: "fr", Search: "pédagogique QA", Page: 1, PerPage: 12})
	if err != nil || otherCourses.Page.Total != 0 || len(otherCourses.Items) != 0 {
		t.Fatalf("instructor course list leaked to unrelated account: %#v, %v", otherCourses, err)
	}
	adminCourses, err := repository.ListInstructorCourses(ctx, unrelatedID, InstructorCourseQuery{Locale: "fr", Search: "pédagogique QA", CanManageAll: true, Page: 1, PerPage: 12})
	if err != nil || adminCourses.Page.Total != 1 || len(adminCourses.Items) != 1 {
		t.Fatalf("administrator course delegation failed: %#v, %v", adminCourses, err)
	}

	report, err := repository.GetInstructorCourseReport(ctx, instructorID, courseID, InstructorCourseReportQuery{Locale: "fr", Sort: "progress_high", Page: 1, PerPage: 12})
	if err != nil {
		t.Fatal(err)
	}
	if report.Course.PublicID != courseID || report.Course.Title != "Rapport pédagogique QA" || report.Summary.LearnersTotal != 2 || report.Summary.CompletedLearners != 1 || report.Summary.NotStartedLearners != 1 || report.Summary.AverageProgressPercent != 50 || report.Summary.LearningMinutes != 60 {
		t.Fatalf("unexpected report summary %#v", report)
	}
	if report.Summary.QuizPassed != 1 || report.Summary.QuizAveragePercent == nil || *report.Summary.QuizAveragePercent != 80 || report.Summary.AssignmentPassed != 1 || report.Summary.AssignmentAveragePercent == nil || *report.Summary.AssignmentAveragePercent != 80 || report.Summary.AttendancePresent != 1 || report.Summary.UniqueAttendees != 1 {
		t.Fatalf("unexpected assessment and attendance summary %#v", report.Summary)
	}
	if len(report.Learners) != 2 || report.Learners[0].PublicID != learnerID || report.Learners[0].ProgressPercent != 100 || report.Learners[0].LearningMinutes != 60 || report.Learners[0].QuizAttempts != 1 || report.Learners[0].AssignmentAttempts != 1 || report.Learners[0].AttendedSessions != 1 {
		t.Fatalf("unexpected learner projections %#v", report.Learners)
	}
	filtered, err := repository.GetInstructorCourseReport(ctx, instructorID, courseID, InstructorCourseReportQuery{Locale: "fr", Status: "completed", Page: 1, PerPage: 12})
	if err != nil || filtered.Page.Total != 1 || len(filtered.Learners) != 1 || filtered.Learners[0].PublicID != learnerID {
		t.Fatalf("unexpected filtered report %#v, %v", filtered, err)
	}
	if _, err := repository.GetInstructorCourseReport(ctx, unrelatedID, courseID, InstructorCourseReportQuery{Locale: "fr"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unrelated account accessed instructor report: %v", err)
	}
	if _, err := repository.GetInstructorCourseReport(ctx, unrelatedID, courseID, InstructorCourseReportQuery{Locale: "fr", CanManageAll: true}); err != nil {
		t.Fatalf("explicit administrator access failed: %v", err)
	}
}
