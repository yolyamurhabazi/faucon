package learning

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresRepositoryEnrollsFreeCourseWithAdmissionRules(t *testing.T) {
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
	instructorID, learnerID, secondLearnerID := accounts[0], accounts[1], accounts[2]
	now := time.Now().UTC().Truncate(time.Second)
	legacy := -time.Now().UnixNano()
	suffix := fmt.Sprintf("%d", -legacy)
	keys := make([]string, 0, 8)
	newKey := func() string { key := uuid.NewString(); keys = append(keys, key); return key }
	var prerequisiteID, targetID, paidID, targetEnrollmentID string
	t.Cleanup(func() {
		for _, key := range keys {
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.idempotency_keys WHERE idempotency_key = $1`, key)
		}
		if targetEnrollmentID != "" {
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.audit_events WHERE resource_type = 'learning_enrollment' AND resource_public_id = $1`, targetEnrollmentID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.outbox_events WHERE aggregate_type = 'learning_enrollment' AND aggregate_id = $1`, targetEnrollmentID)
		}
		for _, courseID := range []string{targetID, prerequisiteID, paidID} {
			if courseID != "" {
				_, _ = pool.Exec(context.Background(), `DELETE FROM learning.enrollments WHERE course_id = $1::uuid`, courseID)
			}
		}
		for _, courseID := range []string{targetID, prerequisiteID, paidID} {
			if courseID != "" {
				_, _ = pool.Exec(context.Background(), `DELETE FROM learning.courses WHERE id = $1::uuid`, courseID)
			}
		}
		pool.Close()
	})

	insertCourse := func(offset int64, slug, title string, price int64, capacity *int, accessDays *int) string {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, `
INSERT INTO learning.courses (
    legacy_id, creator_id, teacher_id, slug, type, status, capacity, access_days,
    duration_minutes, price_minor, currency, created_at, updated_at
) VALUES ($1, $2::uuid, $2::uuid, $3, 'course', 'active', $4, $5, 30, $6, 'USD', $7, $7)
RETURNING id::text`, legacy-offset, instructorID, slug, capacity, accessDays, price, now).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO learning.course_translations (legacy_id, course_id, locale, title) VALUES ($1, $2::uuid, 'fr', $3)`, legacy-offset, id, title); err != nil {
			t.Fatal(err)
		}
		return id
	}
	one, tenDays := 1, 10
	prerequisiteID = insertCourse(1, "qa-free-prerequisite-"+suffix, "Fondation obligatoire "+suffix, 0, nil, nil)
	targetID = insertCourse(2, "qa-free-target-"+suffix, "Cours gratuit contrôlé "+suffix, 0, &one, &tenDays)
	paidID = insertCourse(3, "qa-paid-target-"+suffix, "Cours payant contrôlé "+suffix, 2500, nil, nil)
	if _, err := pool.Exec(ctx, `INSERT INTO learning.course_prerequisites (legacy_id, course_id, prerequisite_course_id, required, display_order) VALUES ($1, $2::uuid, $3::uuid, true, 1)`, legacy-4, targetID, prerequisiteID); err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool)
	detail, err := repository.FindPublic(ctx, targetID, "fr")
	if err != nil || len(detail.Prerequisites) != 1 || detail.Prerequisites[0].PublicID != prerequisiteID || !detail.Prerequisites[0].Required {
		t.Fatalf("public prerequisite projection = %#v, %v", detail.Prerequisites, err)
	}
	if _, err := repository.EnrollFreeCourse(ctx, learnerID, targetID, newKey()); !errors.Is(err, ErrFreeEnrollmentRequired) {
		t.Fatalf("missing prerequisite was not enforced: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.enrollments (account_id, course_id, source_kind, status, access_granted_at, status_changed_at) VALUES ($1::uuid, $2::uuid, 'manual', 'active', $3, $3)`, learnerID, prerequisiteID, now); err != nil {
		t.Fatal(err)
	}

	createKey := newKey()
	created, err := repository.EnrollFreeCourse(ctx, learnerID, targetID, createKey)
	if err != nil {
		t.Fatal(err)
	}
	targetEnrollmentID = created.Enrollment.PublicID
	if created.Enrollment.Status != "active" || created.Enrollment.ExpiresAt == nil || created.LearningPath != "/course/qa-free-target-"+suffix+"/learning" {
		t.Fatalf("unexpected free enrollment %#v", created)
	}
	expectedExpiry := now.AddDate(0, 0, 10)
	if delta := created.Enrollment.ExpiresAt.Sub(expectedExpiry); delta < 0 || delta > 5*time.Second {
		t.Fatalf("unexpected access expiry %s around %s", created.Enrollment.ExpiresAt, expectedExpiry)
	}
	replayed, err := repository.EnrollFreeCourse(ctx, learnerID, targetID, createKey)
	if err != nil || replayed.Enrollment.PublicID != targetEnrollmentID {
		t.Fatalf("free enrollment replay = %#v, %v", replayed, err)
	}
	if _, err := repository.EnrollFreeCourse(ctx, learnerID, prerequisiteID, createKey); !errors.Is(err, ErrEnrollmentIdempotency) {
		t.Fatalf("expected idempotency payload conflict, got %v", err)
	}
	if _, err := repository.EnrollFreeCourse(ctx, learnerID, targetID, newKey()); !errors.Is(err, ErrEnrollmentExists) {
		t.Fatalf("expected duplicate access refusal, got %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.enrollments (account_id, course_id, source_kind, status, access_granted_at, status_changed_at) VALUES ($1::uuid, $2::uuid, 'manual', 'active', $3, $3)`, secondLearnerID, prerequisiteID, now); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.EnrollFreeCourse(ctx, secondLearnerID, targetID, newKey()); !errors.Is(err, ErrFreeEnrollmentCapacity) {
		t.Fatalf("expected capacity refusal, got %v", err)
	}
	if _, err := repository.EnrollFreeCourse(ctx, learnerID, paidID, newKey()); !errors.Is(err, ErrFreeEnrollmentPaid) {
		t.Fatalf("expected paid course refusal, got %v", err)
	}
	if _, err := repository.EnrollFreeCourse(ctx, instructorID, prerequisiteID, newKey()); !errors.Is(err, ErrEnrollmentOwner) {
		t.Fatalf("expected owner refusal, got %v", err)
	}

	items, err := repository.ListEnrolled(ctx, learnerID, "fr")
	if err != nil || !enrollmentSummariesContain(items, targetID) {
		t.Fatalf("free access is absent from learning space: %#v, %v", items, err)
	}
	var enrollments, events, audits int
	_ = pool.QueryRow(ctx, `SELECT count(*)::int FROM learning.enrollments WHERE account_id = $1::uuid AND course_id = $2::uuid`, learnerID, targetID).Scan(&enrollments)
	_ = pool.QueryRow(ctx, `SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type = 'learning_enrollment' AND aggregate_id = $1`, targetEnrollmentID).Scan(&events)
	_ = pool.QueryRow(ctx, `SELECT count(*)::int FROM platform.audit_events WHERE resource_type = 'learning_enrollment' AND resource_public_id = $1`, targetEnrollmentID).Scan(&audits)
	if enrollments != 1 || events != 1 || audits != 1 {
		t.Fatalf("free enrollment replay duplicated state: enrollments=%d events=%d audits=%d", enrollments, events, audits)
	}
}
