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

func TestCurriculumPrivateCourseFileIsIdempotentAndNeverExposesStoragePath(t *testing.T) {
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
	privateMarker := "private-course-path-" + uuid.NewString()
	checksum := strings.Repeat("b", 64)
	cleanup := func() {
		queries := []struct {
			sql  string
			args []any
		}{
			{`DELETE FROM platform.outbox_events WHERE aggregate_id=$1`, []any{courseID}},
			{`DELETE FROM platform.audit_events WHERE actor_public_id IN ($1::uuid,$2::uuid)`, []any{ownerID, outsiderID}},
			{`DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ($1::uuid,$2::uuid)`, []any{ownerID, outsiderID}},
			{`DELETE FROM learning.courses WHERE id=$1::uuid`, []any{courseID}},
			{`DELETE FROM identity.accounts WHERE id IN ($1::uuid,$2::uuid)`, []any{ownerID, outsiderID}},
		}
		for _, query := range queries {
			if _, err := pool.Exec(context.Background(), query.sql, query.args...); err != nil {
				t.Errorf("cleanup: %v", err)
			}
		}
	}
	cleanup()
	defer cleanup()
	for id, email := range map[string]string{ownerID: "upload-owner-" + courseID[:8] + "@example.test", outsiderID: "upload-outsider-" + courseID[:8] + "@example.test"} {
		if _, err := pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES($1::uuid,$2,$3,'active',true)`, id, email, email); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.courses(id,legacy_id,creator_id,teacher_id,slug,type,status,duration_minutes,price_minor,currency,created_at,updated_at) VALUES($1::uuid,NULL,$2::uuid,$2::uuid,$3,'course','is_draft',60,0,'USD',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, courseID, ownerID, "upload-course-"+courseID[:8]); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.course_translations(legacy_id,course_id,locale,title) VALUES(NULL,$1::uuid,'fr','Cours fichier privé')`, courseID); err != nil {
		t.Fatal(err)
	}
	command := func(resource string) CurriculumCommand {
		return CurriculumCommand{ActorID: ownerID, CourseID: courseID, ResourceID: resource, IdempotencyKey: uuid.NewString(), Locale: "fr"}
	}
	chapterResult, err := repository.CreateCurriculumChapter(ctx, command(""), CurriculumChapterInput{Title: "Ressources"})
	if err != nil {
		t.Fatal(err)
	}
	chapterID := chapterResult.Curriculum.Chapters[0].PublicID
	input := CurriculumUploadedFileInput{
		CurriculumUploadedFileMetadataInput: CurriculumUploadedFileMetadataInput{Title: "Guide privé", Description: "Ressource", Accessibility: "paid", Downloadable: true, OnlineViewer: true, AccessAfterDays: 1, CheckPreviousParts: true},
		OriginalName:                        "guide.pdf", StorageDisk: "private_local", StoragePath: privateMarker + "/guide.pdf", MIMEType: "application/pdf", SizeBytes: 1024, Checksum: checksum, ScanStatus: "ready",
	}
	createCommand := command(chapterID)
	created, err := repository.CreateCurriculumUploadedFile(ctx, createCommand, input)
	if err != nil {
		t.Fatal(err)
	}
	file := findCurriculumItem(t, created.Curriculum, "file")
	if file.SourceKind != "private_local" || file.OriginalName != "guide.pdf" || file.MIMEType != "application/pdf" || file.SizeBytes != 1024 || file.ExternalURL != "" {
		t.Fatalf("safe uploaded metadata missing: %+v", file)
	}
	serialized, err := json.Marshal(created)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(serialized), privateMarker) || strings.Contains(string(serialized), checksum) || strings.Contains(string(serialized), "storage_path") || strings.Contains(string(serialized), "storage_disk") {
		t.Fatalf("private storage metadata leaked: %s", serialized)
	}
	replayInput := input
	replayInput.StoragePath = privateMarker + "/duplicate.pdf"
	replayed, err := repository.CreateCurriculumUploadedFile(ctx, createCommand, replayInput)
	if err != nil || !replayed.Reused {
		t.Fatalf("same upload content must replay independently of random path: result=%+v err=%v", replayed, err)
	}
	metadata := input.CurriculumUploadedFileMetadataInput
	metadata.Title, metadata.Accessibility, metadata.AccessAfterDays = "Guide révisé", "free", 0
	updateCommand := command(file.PublicID)
	updated, err := repository.UpdateCurriculumUploadedFile(ctx, updateCommand, metadata)
	if err != nil {
		t.Fatal(err)
	}
	updatedFile := findCurriculumItem(t, updated.Curriculum, "file")
	if updatedFile.Title != "Guide révisé" || updatedFile.Accessibility != "free" || updatedFile.OriginalName != "guide.pdf" {
		t.Fatalf("uploaded file metadata update lost storage metadata: %+v", updatedFile)
	}
	if _, err := repository.GetCourseCurriculum(ctx, CurriculumCommand{ActorID: outsiderID, CourseID: courseID, Locale: "fr"}); !errors.Is(err, ErrCourseAuthoringNotFound) {
		t.Fatalf("outsider must not read uploaded course metadata: %v", err)
	}
	archiveCommand := command(file.PublicID)
	if _, err := repository.ArchiveCurriculumCourseFile(ctx, archiveCommand); err != nil {
		t.Fatal(err)
	}

	var resources, audits, events, auditLeaks, eventLeaks int
	if err := pool.QueryRow(ctx, `SELECT
(SELECT count(*) FROM learning.course_files resource JOIN learning.chapter_items item ON item.id=resource.chapter_item_id JOIN learning.chapters chapter ON chapter.id=item.chapter_id WHERE chapter.course_id=$2::uuid AND resource.legacy_id IS NULL),
(SELECT count(*) FROM platform.audit_events WHERE actor_public_id=$1::uuid),
(SELECT count(*) FROM platform.outbox_events WHERE aggregate_id=$2::text),
(SELECT count(*) FROM platform.audit_events WHERE actor_public_id=$1::uuid AND changes::text LIKE '%'||$3||'%'),
(SELECT count(*) FROM platform.outbox_events WHERE aggregate_id=$2::text AND (payload::text LIKE '%'||$3||'%' OR metadata::text LIKE '%'||$3||'%'))`, ownerID, courseID, privateMarker).Scan(&resources, &audits, &events, &auditLeaks, &eventLeaks); err != nil {
		t.Fatal(err)
	}
	if resources != 1 || audits != 4 || events != 4 || auditLeaks != 0 || eventLeaks != 0 {
		t.Fatalf("unexpected upload proof resources=%d audits=%d events=%d leaks=%d/%d", resources, audits, events, auditLeaks, eventLeaks)
	}
}
