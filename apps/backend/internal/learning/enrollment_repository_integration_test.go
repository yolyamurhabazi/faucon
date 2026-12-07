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

func TestPostgresRepositoryGovernsEnrollmentLifecycleIdempotently(t *testing.T) {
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
	instructorID, learnerID, adminID := accounts[0], accounts[1], accounts[2]

	now := time.Now().UTC().Truncate(time.Second)
	legacy := -time.Now().UnixNano()
	suffix := fmt.Sprintf("%d", -legacy)
	requestIDs := []string{uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()}
	var courseID, enrollmentID string
	t.Cleanup(func() {
		for _, requestID := range requestIDs {
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.idempotency_keys WHERE idempotency_key = $1`, requestID)
		}
		if enrollmentID != "" {
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.audit_events WHERE resource_type = 'learning_enrollment' AND resource_public_id = $1`, enrollmentID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.outbox_events WHERE aggregate_type = 'learning_enrollment' AND aggregate_id = $1`, enrollmentID)
		}
		if courseID != "" {
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.enrollments WHERE course_id = $1::uuid`, courseID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.courses WHERE id = $1::uuid`, courseID)
		}
		pool.Close()
	})

	if err := pool.QueryRow(ctx, `
INSERT INTO learning.courses (
    legacy_id, creator_id, teacher_id, slug, type, status, access_days,
    duration_minutes, price_minor, currency, created_at, updated_at
) VALUES ($1, $2::uuid, $2::uuid, $3, 'course', 'active', 30, 45, 0, 'USD', $4, $4)
RETURNING id::text`, legacy, instructorID, "qa-enrollment-governance-"+suffix, now).Scan(&courseID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.course_translations (legacy_id, course_id, locale, title) VALUES ($1, $2::uuid, 'fr', $3)`, legacy, courseID, "Gouvernance inscription QA "+suffix); err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool)
	created, err := repository.CreateManualEnrollment(ctx, adminID, requestIDs[0], AdminEnrollmentCreate{CoursePublicID: courseID, LearnerPublicID: learnerID})
	if err != nil {
		t.Fatal(err)
	}
	enrollmentID = created.PublicID
	if created.Status != "active" || created.SourceKind != "manual" || created.AccessExpiresAt == nil || created.LearnerPublicID != learnerID {
		t.Fatalf("unexpected created enrollment %#v", created)
	}
	replayed, err := repository.CreateManualEnrollment(ctx, adminID, requestIDs[0], AdminEnrollmentCreate{CoursePublicID: courseID, LearnerPublicID: learnerID})
	if err != nil || replayed.PublicID != enrollmentID {
		t.Fatalf("unexpected idempotent replay %#v, %v", replayed, err)
	}

	var enrollmentCount, createEvents, createAudits int
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM learning.enrollments WHERE course_id = $1::uuid AND account_id = $2::uuid`, courseID, learnerID).Scan(&enrollmentCount); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type = 'learning_enrollment' AND aggregate_id = $1`, enrollmentID).Scan(&createEvents); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM platform.audit_events WHERE resource_type = 'learning_enrollment' AND resource_public_id = $1`, enrollmentID).Scan(&createAudits); err != nil {
		t.Fatal(err)
	}
	if enrollmentCount != 1 || createEvents != 1 || createAudits != 1 {
		t.Fatalf("replay duplicated state: enrollments=%d events=%d audits=%d", enrollmentCount, createEvents, createAudits)
	}

	mismatchExpiry := now.Add(10 * 24 * time.Hour)
	if _, err := repository.CreateManualEnrollment(ctx, adminID, requestIDs[0], AdminEnrollmentCreate{CoursePublicID: courseID, LearnerPublicID: learnerID, AccessExpiresAt: &mismatchExpiry}); !errors.Is(err, ErrEnrollmentIdempotency) {
		t.Fatalf("expected idempotency mismatch, got %v", err)
	}
	if _, err := repository.CreateManualEnrollment(ctx, adminID, requestIDs[1], AdminEnrollmentCreate{CoursePublicID: courseID, LearnerPublicID: learnerID}); !errors.Is(err, ErrEnrollmentExists) {
		t.Fatalf("expected active duplicate refusal, got %v", err)
	}
	if _, err := repository.CreateManualEnrollment(ctx, adminID, requestIDs[2], AdminEnrollmentCreate{CoursePublicID: courseID, LearnerPublicID: instructorID}); !errors.Is(err, ErrEnrollmentOwner) {
		t.Fatalf("expected owner refusal, got %v", err)
	}

	page, err := repository.ListAdminEnrollments(ctx, AdminEnrollmentQuery{Course: courseID, Search: "Gouvernance inscription", Status: "active", Source: "manual", Locale: "fr", Page: 1, PerPage: 12})
	if err != nil || page.Page.Total != 1 || len(page.Items) != 1 || page.Items[0].PublicID != enrollmentID {
		t.Fatalf("unexpected admin enrollment page %#v, %v", page, err)
	}
	enrolled, err := repository.ListEnrolled(ctx, learnerID, "fr")
	if err != nil || !enrollmentSummariesContain(enrolled, courseID) {
		t.Fatalf("learner access was not granted: %#v, %v", enrolled, err)
	}

	updatedExpiry := now.Add(60 * 24 * time.Hour)
	updated, err := repository.UpdateEnrollmentAccess(ctx, adminID, enrollmentID, requestIDs[3], AdminEnrollmentAccess{AccessExpiresAt: &updatedExpiry})
	if err != nil || updated.AccessExpiresAt == nil || !updated.AccessExpiresAt.Equal(updatedExpiry) {
		t.Fatalf("unexpected access update %#v, %v", updated, err)
	}
	revoked, err := repository.RevokeEnrollment(ctx, adminID, enrollmentID, requestIDs[4], AdminEnrollmentRevoke{Reason: "Contrôle qualité QA"})
	if err != nil || revoked.Status != "revoked" || revoked.RevocationReason == "" {
		t.Fatalf("unexpected revocation %#v, %v", revoked, err)
	}
	enrolled, err = repository.ListEnrolled(ctx, learnerID, "fr")
	if err != nil || enrollmentSummariesContain(enrolled, courseID) {
		t.Fatalf("revoked learner retained access: %#v, %v", enrolled, err)
	}

	restored, err := repository.RestoreEnrollment(ctx, adminID, enrollmentID, requestIDs[5], AdminEnrollmentRestore{})
	if err != nil || restored.Status != "active" || restored.RevokedAt != nil || restored.RevocationReason != "" {
		t.Fatalf("unexpected restoration %#v, %v", restored, err)
	}
	enrolled, err = repository.ListEnrolled(ctx, learnerID, "fr")
	if err != nil || !enrollmentSummariesContain(enrolled, courseID) {
		t.Fatalf("restored learner access missing: %#v, %v", enrolled, err)
	}

	var eventCount, auditCount int
	_ = pool.QueryRow(ctx, `SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type = 'learning_enrollment' AND aggregate_id = $1`, enrollmentID).Scan(&eventCount)
	_ = pool.QueryRow(ctx, `SELECT count(*)::int FROM platform.audit_events WHERE resource_type = 'learning_enrollment' AND resource_public_id = $1`, enrollmentID).Scan(&auditCount)
	if eventCount != 4 || auditCount != 4 {
		t.Fatalf("expected complete immutable trace, events=%d audits=%d", eventCount, auditCount)
	}
}

func enrollmentSummariesContain(items []EnrollmentSummary, courseID string) bool {
	for _, item := range items {
		if item.CoursePublicID == courseID {
			return true
		}
	}
	return false
}
