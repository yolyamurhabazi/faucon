package learning

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresRepositoryDerivesPrivateLearningCalendar(t *testing.T) {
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

	var accountID string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM identity.accounts WHERE status = 'active' AND deleted_at IS NULL ORDER BY legacy_id NULLS LAST LIMIT 1`).Scan(&accountID); err != nil {
		t.Fatal(err)
	}
	var unrelatedID string
	_ = pool.QueryRow(ctx, `SELECT id::text FROM identity.accounts WHERE status = 'active' AND deleted_at IS NULL AND id <> $1::uuid ORDER BY legacy_id NULLS LAST LIMIT 1`, accountID).Scan(&unrelatedID)

	now := time.Now().UTC().Truncate(time.Second)
	legacy := -time.Now().UnixNano()
	suffix := fmt.Sprintf("%d", -legacy)
	var courseID, chapterID, sessionID, quizID, assignmentID string

	t.Cleanup(func() {
		defer pool.Close()
		if quizID != "" {
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.quiz_attempts WHERE account_id = $1::uuid AND quiz_item_id = $2::uuid`, accountID, quizID)
		}
		if assignmentID != "" {
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.assignment_attempts WHERE account_id = $1::uuid AND assignment_item_id = $2::uuid`, accountID, assignmentID)
		}
		if courseID != "" {
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.enrollments WHERE account_id = $1::uuid AND course_id = $2::uuid`, accountID, courseID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.courses WHERE id = $1::uuid`, courseID)
		}
	})

	if err := pool.QueryRow(ctx, `
INSERT INTO learning.courses (
    legacy_id, creator_id, teacher_id, slug, type, status, starts_at,
    duration_minutes, price_minor, currency, created_at, updated_at
) VALUES ($1, $2::uuid, $2::uuid, $3, 'webinar', 'active', $4,
          90, 0, 'USD', $5, $5)
RETURNING id::text`, legacy, accountID, "qa-calendar-"+suffix, now.Add(2*time.Hour), now).Scan(&courseID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.course_translations (legacy_id, course_id, locale, title) VALUES ($1, $2::uuid, 'fr', 'Cours calendrier QA')`, legacy, courseID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO learning.chapters (legacy_id, course_id, author_id, status, created_at) VALUES ($1, $2::uuid, $3::uuid, 'active', $4) RETURNING id::text`, legacy, courseID, accountID, now).Scan(&chapterID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.chapter_translations (legacy_id, chapter_id, locale, title) VALUES ($1, $2::uuid, 'fr', 'Agenda')`, legacy, chapterID); err != nil {
		t.Fatal(err)
	}
	grantedAt := now.Add(-12 * time.Hour)
	if _, err := pool.Exec(ctx, `
INSERT INTO learning.enrollments (account_id, course_id, source_kind, status, access_granted_at, access_expires_at)
VALUES ($1::uuid, $2::uuid, 'manual', 'active', $3, $4)`, accountID, courseID, grantedAt, now.Add(10*24*time.Hour)); err != nil {
		t.Fatal(err)
	}

	insertItem := func(kind string, itemLegacy int64) string {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, `INSERT INTO learning.chapter_items (legacy_id, chapter_id, author_id, item_type, item_legacy_id, created_at) VALUES ($1, $2::uuid, $3::uuid, $4, $1, $5) RETURNING id::text`, itemLegacy, chapterID, accountID, kind, now).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}

	sessionID = insertItem("session", legacy-1)
	if _, err := pool.Exec(ctx, `INSERT INTO learning.live_sessions (chapter_item_id, legacy_id, creator_id, status, provider, scheduled_at, duration_minutes, attendance_enabled, created_at, updated_at) VALUES ($1::uuid, $2, $3::uuid, 'active', 'zoom', $4, 60, true, $5, $5)`, sessionID, legacy-1, accountID, now.Add(24*time.Hour), now); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.live_session_translations (legacy_id, chapter_item_id, locale, title) VALUES ($1, $2::uuid, 'fr', 'Session privée QA')`, legacy-1, sessionID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.live_session_attendance (session_item_id, account_id, status, source_kind, joined_at) VALUES ($1::uuid, $2::uuid, 'present', 'manual', $3)`, sessionID, accountID, now); err != nil {
		t.Fatal(err)
	}

	quizID = insertItem("quiz", legacy-2)
	if _, err := pool.Exec(ctx, `INSERT INTO learning.quizzes (chapter_item_id, legacy_id, creator_id, status, pass_mark, total_mark, expiry_days, created_at, updated_at) VALUES ($1::uuid, $2, $3::uuid, 'active', 5, 10, 3, $4, $4)`, quizID, legacy-2, accountID, now); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.quiz_translations (legacy_id, chapter_item_id, locale, title) VALUES ($1, $2::uuid, 'fr', 'Quiz privé QA')`, legacy-2, quizID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.quiz_attempts (quiz_item_id, account_id, status, user_grade, submitted_at, attempt_number, started_at, completed_at) VALUES ($1::uuid, $2::uuid, 'passed', 8, $3, 1, $4, $3)`, quizID, accountID, now.Add(-30*time.Minute), now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}

	assignmentID = insertItem("assignment", legacy-3)
	if _, err := pool.Exec(ctx, `INSERT INTO learning.assignments (chapter_item_id, legacy_id, creator_id, status, grade, pass_grade, deadline_days, created_at) VALUES ($1::uuid, $2, $3::uuid, 'active', 20, 10, 5, $4)`, assignmentID, legacy-3, accountID, now); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.assignment_translations (legacy_id, chapter_item_id, locale, title) VALUES ($1, $2::uuid, 'fr', 'Devoir privé QA')`, legacy-3, assignmentID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.assignment_attempts (assignment_item_id, account_id, instructor_id, status, grade, submitted_at, updated_at, graded_at, reviewed_by) VALUES ($1::uuid, $2::uuid, $2::uuid, 'passed', 16, $3, $3, $3, $2::uuid)`, assignmentID, accountID, now); err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool)
	events, err := repository.ListCalendar(ctx, accountID, CalendarQuery{From: now.Add(-24 * time.Hour), To: now.Add(15 * 24 * time.Hour), Locale: "fr"})
	if err != nil {
		t.Fatal(err)
	}
	byType := make(map[string]LearningCalendarEvent)
	for _, event := range events {
		if event.CoursePublicID == courseID {
			byType[event.Type] = event
			if event.ActionPath != "/course/qa-calendar-"+suffix+"/learning" {
				t.Fatalf("unsafe or unexpected action path %#v", event)
			}
		}
	}
	for _, expected := range []string{"course_start", "course_access_expiry", "live_session", "quiz_expiry", "assignment_deadline"} {
		if _, ok := byType[expected]; !ok {
			t.Errorf("missing %s in %#v", expected, byType)
		}
	}
	if byType["course_start"].Completed || byType["course_access_expiry"].Completed {
		t.Fatalf("active enrollment events must not be marked complete: %#v", byType)
	}
	for _, completed := range []string{"live_session", "quiz_expiry", "assignment_deadline"} {
		if !byType[completed].Completed {
			t.Errorf("expected %s evidence to mark event complete", completed)
		}
	}

	results, err := repository.ListResults(ctx, accountID, LearningResultQuery{
		Status: "passed", Search: "privé QA", Course: courseID, Sort: "grade_high", Locale: "fr", Page: 1, PerPage: 12,
	})
	if err != nil {
		t.Fatal(err)
	}
	if results.Page.Total != 2 || len(results.Items) != 2 || results.Stats.Total < 2 || results.Stats.Passed < 2 || results.Stats.AveragePercent == nil {
		t.Fatalf("unexpected unified learning results %#v", results)
	}
	for _, result := range results.Items {
		if result.CoursePublicID != courseID || result.ActionPath != "/course/qa-calendar-"+suffix+"/learning" || result.GradePercent == nil || *result.GradePercent != 80 {
			t.Fatalf("unexpected result projection %#v", result)
		}
	}
	quizResults, err := repository.ListResults(ctx, accountID, LearningResultQuery{Kind: "quiz", Course: courseID, Locale: "fr", Page: 1, PerPage: 12})
	if err != nil || quizResults.Page.Total != 1 || len(quizResults.Items) != 1 || quizResults.Items[0].Kind != "quiz" {
		t.Fatalf("quiz result filter = %#v, %v", quizResults, err)
	}

	if unrelatedID != "" {
		otherEvents, err := repository.ListCalendar(ctx, unrelatedID, CalendarQuery{From: now.Add(-24 * time.Hour), To: now.Add(15 * 24 * time.Hour), Locale: "fr"})
		if err != nil {
			t.Fatal(err)
		}
		for _, event := range otherEvents {
			if event.CoursePublicID == courseID {
				t.Fatalf("calendar leaked enrolled course to unrelated account: %#v", event)
			}
		}
		otherResults, err := repository.ListResults(ctx, unrelatedID, LearningResultQuery{Locale: "fr", Page: 1, PerPage: 12})
		if err != nil {
			t.Fatal(err)
		}
		for _, result := range otherResults.Items {
			if result.CoursePublicID == courseID {
				t.Fatalf("results leaked enrolled course to unrelated account: %#v", result)
			}
		}
	}
}
