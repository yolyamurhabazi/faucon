package learning

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestCurriculumAssignmentResourcesArePrivateOrderedAndIdempotent(t *testing.T) {
	databaseURL := os.Getenv("LMS_TEST_POSTGRES_URL")
	if databaseURL == "" {
		t.Skip("LMS_TEST_POSTGRES_URL is not configured")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	repository := NewPostgresRepository(pool)
	ownerID, outsiderID, courseID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	privateMarker := "assignment-private-" + uuid.NewString()
	cleanup := func() {
		for _, query := range []struct {
			sql  string
			args []any
		}{
			{`DELETE FROM platform.outbox_events WHERE aggregate_id=$1`, []any{courseID}},
			{`DELETE FROM platform.audit_events WHERE actor_public_id IN ($1::uuid,$2::uuid)`, []any{ownerID, outsiderID}},
			{`DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ($1::uuid,$2::uuid)`, []any{ownerID, outsiderID}},
			{`DELETE FROM learning.courses WHERE id=$1::uuid`, []any{courseID}},
			{`DELETE FROM identity.accounts WHERE id IN ($1::uuid,$2::uuid)`, []any{ownerID, outsiderID}},
		} {
			if _, err := pool.Exec(context.Background(), query.sql, query.args...); err != nil {
				t.Errorf("cleanup: %v", err)
			}
		}
	}
	cleanup()
	defer cleanup()
	for id, email := range map[string]string{ownerID: "assignment-resource-owner-" + courseID[:8] + "@example.test", outsiderID: "assignment-resource-outsider-" + courseID[:8] + "@example.test"} {
		if _, err := pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES($1::uuid,$2,$3,'active',true)`, id, email, email); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.courses(id,legacy_id,creator_id,teacher_id,slug,type,status,duration_minutes,price_minor,currency,created_at,updated_at) VALUES($1::uuid,NULL,$2::uuid,$2::uuid,$3,'course','is_draft',60,0,'USD',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, courseID, ownerID, "assignment-resource-"+courseID[:8]); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.course_translations(legacy_id,course_id,locale,title) VALUES(NULL,$1::uuid,'fr','Cours devoir documenté')`, courseID); err != nil {
		t.Fatal(err)
	}
	command := func(resource string) CurriculumCommand {
		return CurriculumCommand{ActorID: ownerID, CourseID: courseID, ResourceID: resource, IdempotencyKey: uuid.NewString(), Locale: "fr"}
	}
	chapterMutation, err := repository.CreateCurriculumChapter(ctx, command(""), CurriculumChapterInput{Title: "Projet"})
	if err != nil {
		t.Fatal(err)
	}
	chapterID := chapterMutation.Curriculum.Chapters[0].PublicID
	assignmentMutation, err := repository.CreateCurriculumAssignment(ctx, command(chapterID), CurriculumAssignmentInput{Title: "Projet final", Description: "Consignes", Grade: 20, PassGrade: 10})
	if err != nil {
		t.Fatal(err)
	}
	assignmentID := findCurriculumItem(t, assignmentMutation.Curriculum, "assignment").PublicID
	input := func(title, name, suffix string) CurriculumAssignmentResourceInput {
		return CurriculumAssignmentResourceInput{Title: title, OriginalName: name, StorageDisk: "private_local", StoragePath: privateMarker + "/" + suffix, MIMEType: "application/pdf", SizeBytes: 1024, Checksum: strings.Repeat(suffix[:1], 64), ScanStatus: "ready"}
	}
	firstCommand := command(assignmentID)
	first, err := repository.CreateCurriculumAssignmentResource(ctx, firstCommand, input("Brief", "brief.pdf", "a.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	firstResource := findCurriculumItem(t, first.Curriculum, "assignment").AssignmentResources[0]
	replayInput := input("Brief", "brief.pdf", "duplicate.pdf")
	replayInput.Checksum = strings.Repeat("a", 64)
	replayed, err := repository.CreateCurriculumAssignmentResource(ctx, firstCommand, replayInput)
	if err != nil || !replayed.Reused {
		t.Fatalf("assignment resource replay failed: result=%+v err=%v", replayed, err)
	}
	second, err := repository.CreateCurriculumAssignmentResource(ctx, command(assignmentID), input("Données", "data.pdf", "b.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	resources := findCurriculumItem(t, second.Curriculum, "assignment").AssignmentResources
	if len(resources) != 2 || resources[0].Title != "Brief" || resources[1].Title != "Données" {
		t.Fatalf("unexpected assignment resources: %+v", resources)
	}
	secondID := resources[1].PublicID
	updated, err := repository.UpdateCurriculumAssignmentResource(ctx, CurriculumCommand{ActorID: ownerID, CourseID: courseID, ResourceID: assignmentID, SubresourceID: firstResource.PublicID, IdempotencyKey: uuid.NewString(), Locale: "fr"}, CurriculumAssignmentResourceMetadataInput{Title: "Brief révisé"})
	if err != nil || findCurriculumItem(t, updated.Curriculum, "assignment").AssignmentResources[0].Title != "Brief révisé" {
		t.Fatalf("assignment resource update failed: result=%+v err=%v", updated, err)
	}
	moved, err := repository.ReorderCurriculumAssignmentResource(ctx, CurriculumCommand{ActorID: ownerID, CourseID: courseID, ResourceID: assignmentID, SubresourceID: secondID, IdempotencyKey: uuid.NewString(), Locale: "fr"}, CurriculumAssignmentResourceMoveInput{Direction: "up"})
	if err != nil || findCurriculumItem(t, moved.Curriculum, "assignment").AssignmentResources[0].PublicID != secondID {
		t.Fatalf("assignment resource reorder failed: result=%+v err=%v", moved, err)
	}
	archived, err := repository.ArchiveCurriculumAssignmentResource(ctx, CurriculumCommand{ActorID: ownerID, CourseID: courseID, ResourceID: assignmentID, SubresourceID: firstResource.PublicID, IdempotencyKey: uuid.NewString(), Locale: "fr"})
	if err != nil || len(findCurriculumItem(t, archived.Curriculum, "assignment").AssignmentResources) != 1 {
		t.Fatalf("assignment resource archive failed: result=%+v err=%v", archived, err)
	}
	if _, err := repository.GetCourseCurriculum(ctx, CurriculumCommand{ActorID: outsiderID, CourseID: courseID, Locale: "fr"}); !errors.Is(err, ErrCourseAuthoringNotFound) {
		t.Fatalf("outsider read assignment resource metadata: %v", err)
	}
	serialized, err := json.Marshal(archived)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(serialized), privateMarker) || strings.Contains(string(serialized), "storage_path") || strings.Contains(string(serialized), "checksum") {
		t.Fatalf("private assignment storage leaked: %s", serialized)
	}

	var total, active, audits, events, auditLeaks, eventLeaks int
	if err := pool.QueryRow(ctx, `SELECT
(SELECT count(*) FROM learning.assignment_resources WHERE assignment_item_id=$2::uuid),
(SELECT count(*) FROM learning.assignment_resources WHERE assignment_item_id=$2::uuid AND status='active' AND deleted_at IS NULL),
(SELECT count(*) FROM platform.audit_events WHERE actor_public_id=$1::uuid),
(SELECT count(*) FROM platform.outbox_events WHERE aggregate_id=$3::text),
(SELECT count(*) FROM platform.audit_events WHERE actor_public_id=$1::uuid AND changes::text LIKE '%'||$4||'%'),
(SELECT count(*) FROM platform.outbox_events WHERE aggregate_id=$3::text AND (payload::text LIKE '%'||$4||'%' OR metadata::text LIKE '%'||$4||'%'))`, ownerID, assignmentID, courseID, privateMarker).Scan(&total, &active, &audits, &events, &auditLeaks, &eventLeaks); err != nil {
		t.Fatal(err)
	}
	if total != 2 || active != 1 || audits != 7 || events != 7 || auditLeaks != 0 || eventLeaks != 0 {
		t.Fatalf("unexpected assignment resource proof total=%d active=%d audits=%d events=%d leaks=%d/%d", total, active, audits, events, auditLeaks, eventLeaks)
	}
}
