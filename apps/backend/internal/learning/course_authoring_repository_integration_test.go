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

func TestCourseAuthoringDraftWorkflowIsOwnedIdempotentAndAudited(t *testing.T) {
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
	t.Cleanup(pool.Close)

	repository := NewPostgresRepository(pool)
	suffix := fmt.Sprint(time.Now().UnixNano())
	teacherID, otherID := uuid.NewString(), uuid.NewString()
	createKey, updateKey, submitKey := uuid.NewString(), uuid.NewString(), uuid.NewString()
	keys := []string{createKey, updateKey, submitKey}
	var courseID string
	t.Cleanup(func() {
		cleanup := context.Background()
		if courseID != "" {
			_, _ = pool.Exec(cleanup, `DELETE FROM platform.outbox_events WHERE aggregate_type='learning_course' AND aggregate_id=$1`, courseID)
			_, _ = pool.Exec(cleanup, `DELETE FROM learning.courses WHERE id=$1::uuid`, courseID)
		}
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.audit_events WHERE actor_public_id=ANY($1::uuid[])`, []string{teacherID, otherID})
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.idempotency_keys WHERE idempotency_key=ANY($1::text[])`, keys)
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.accounts WHERE id=ANY($1::uuid[])`, []string{teacherID, otherID})
	})

	if _, err := pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES
($1::uuid,$2,'Formateur auteur QA','active',true),($3::uuid,$4,'Autre auteur QA','active',true)`,
		teacherID, "course-author-"+suffix+"@example.test", otherID, "course-other-"+suffix+"@example.test"); err != nil {
		t.Fatal(err)
	}
	input := CourseAuthoringInput{
		Type: "course", Title: "Architecture distribuée QA", Summary: "Un brouillon de cours contrôlé.",
		Description: "Contenu privé qui ne doit jamais apparaître dans l’audit.", SEODescription: "Cours QA",
		DurationMinutes: 180, Timezone: "Africa/Johannesburg", PriceMinor: 2500, Currency: "USD",
		Certificate: true, Support: true, Forum: true, Downloadable: true,
	}
	created, err := repository.CreateCourseDraft(ctx, CourseAuthoringCommand{ActorID: teacherID, IdempotencyKey: createKey, Locale: "fr", Input: input})
	if err != nil {
		t.Fatal(err)
	}
	courseID = created.Course.PublicID
	if created.Reused || created.Course.Status != "is_draft" || !created.Course.CanEdit || !created.Course.CanSubmit || created.Course.Title != input.Title || created.Course.PriceMinor != 2500 {
		t.Fatalf("created course=%#v", created)
	}
	replayed, err := repository.CreateCourseDraft(ctx, CourseAuthoringCommand{ActorID: teacherID, IdempotencyKey: createKey, Locale: "fr", Input: input})
	if err != nil || !replayed.Reused || replayed.Course.PublicID != courseID {
		t.Fatalf("replayed create=%#v err=%v", replayed, err)
	}
	changedInput := input
	changedInput.Title = "Autre titre"
	if _, err := repository.CreateCourseDraft(ctx, CourseAuthoringCommand{ActorID: teacherID, IdempotencyKey: createKey, Locale: "fr", Input: changedInput}); !errors.Is(err, ErrCourseAuthoringIdempotency) {
		t.Fatalf("idempotency conflict=%v", err)
	}
	if _, err := repository.GetCourseDraft(ctx, otherID, courseID, "fr", false); !errors.Is(err, ErrCourseAuthoringNotFound) {
		t.Fatalf("other account accessed course: %v", err)
	}

	input.Title = "Architecture distribuée avancée QA"
	input.PriceMinor = 3200
	updated, err := repository.UpdateCourseDraft(ctx, CourseAuthoringCommand{ActorID: teacherID, Identifier: courseID, IdempotencyKey: updateKey, Locale: "fr", Input: input})
	if err != nil || updated.Course.Title != input.Title || updated.Course.PriceMinor != 3200 || updated.Course.Status != "is_draft" {
		t.Fatalf("updated course=%#v err=%v", updated, err)
	}
	submitted, err := repository.SubmitCourseDraft(ctx, CourseAuthoringCommand{ActorID: teacherID, Identifier: courseID, IdempotencyKey: submitKey, Locale: "fr"})
	if err != nil || submitted.Course.Status != "pending" || submitted.Course.CanEdit || submitted.Course.CanSubmit {
		t.Fatalf("submitted course=%#v err=%v", submitted, err)
	}
	if _, err := repository.UpdateCourseDraft(ctx, CourseAuthoringCommand{ActorID: teacherID, Identifier: courseID, IdempotencyKey: uuid.NewString(), Locale: "fr", Input: input}); !errors.Is(err, ErrCourseAuthoringLocked) {
		t.Fatalf("pending course update=%v", err)
	}
	var audits, events, privateLeaks, nullLegacy int
	if err := pool.QueryRow(ctx, `SELECT
 (SELECT count(*)::int FROM platform.audit_events WHERE actor_public_id=$1::uuid AND resource_type='learning_course' AND resource_public_id=$2),
 (SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='learning_course' AND aggregate_id=$2),
 (SELECT count(*)::int FROM platform.audit_events WHERE resource_type='learning_course' AND resource_public_id=$2 AND changes::text ILIKE '%Contenu privé%')+
 (SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='learning_course' AND aggregate_id=$2 AND payload::text ILIKE '%Contenu privé%'),
 (SELECT count(*)::int FROM learning.courses WHERE id=$2::uuid AND legacy_id IS NULL)+
 (SELECT count(*)::int FROM learning.course_translations WHERE course_id=$2::uuid AND legacy_id IS NULL)`, teacherID, courseID).Scan(&audits, &events, &privateLeaks, &nullLegacy); err != nil {
		t.Fatal(err)
	}
	if audits != 3 || events != 3 || privateLeaks != 0 || nullLegacy != 2 {
		t.Fatalf("evidence audits=%d events=%d private_leaks=%d null_legacy=%d", audits, events, privateLeaks, nullLegacy)
	}
}
