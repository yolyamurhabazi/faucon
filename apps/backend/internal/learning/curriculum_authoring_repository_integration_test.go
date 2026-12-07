package learning

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestCurriculumAuthoringWorkflowIsOrderedOwnedAndPrivate(t *testing.T) {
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
	privateContent := "private-curriculum-" + uuid.NewString()
	cleanup := func() {
		steps := []struct{ label, query string }{
			{"outbox", `DELETE FROM platform.outbox_events WHERE aggregate_id=$1`},
			{"audit", `DELETE FROM platform.audit_events WHERE actor_public_id IN ($1::uuid,$2::uuid)`},
			{"idempotency", `DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ($1::uuid,$2::uuid)`},
			{"course", `DELETE FROM learning.courses WHERE id=$1::uuid`},
			{"accounts", `DELETE FROM identity.accounts WHERE id IN ($1::uuid,$2::uuid)`},
		}
		for _, step := range steps {
			var resultErr error
			if step.label == "outbox" || step.label == "course" {
				_, resultErr = pool.Exec(context.Background(), step.query, courseID)
			} else {
				_, resultErr = pool.Exec(context.Background(), step.query, ownerID, outsiderID)
			}
			if resultErr != nil {
				t.Errorf("cleanup %s: %v", step.label, resultErr)
			}
		}
	}
	cleanup()
	defer cleanup()
	for id, email := range map[string]string{ownerID: "curriculum-owner@example.test", outsiderID: "curriculum-outsider@example.test"} {
		if _, err := pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES($1::uuid,$2,$3,'active',true)`, id, email, email); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.courses(id,legacy_id,creator_id,teacher_id,slug,type,status,duration_minutes,price_minor,currency,created_at,updated_at) VALUES($1::uuid,NULL,$2::uuid,$2::uuid,$3,'course','is_draft',60,0,'USD',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, courseID, ownerID, "curriculum-integration-"+courseID[:8]); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.course_translations(legacy_id,course_id,locale,title) VALUES(NULL,$1::uuid,'fr','Cours programme intégration')`, courseID); err != nil {
		t.Fatal(err)
	}
	command := func(resource string) CurriculumCommand {
		return CurriculumCommand{ActorID: ownerID, CourseID: courseID, ResourceID: resource, IdempotencyKey: uuid.NewString(), Locale: "fr"}
	}

	first, err := repository.CreateCurriculumChapter(ctx, command(""), CurriculumChapterInput{Title: "Fondations", RequireAllContent: true})
	if err != nil {
		t.Fatal(err)
	}
	firstID := first.Curriculum.Chapters[0].PublicID
	replayCommand := command("")
	replayInput := CurriculumChapterInput{Title: "Pratique", RequireAllContent: false}
	second, err := repository.CreateCurriculumChapter(ctx, replayCommand, replayInput)
	if err != nil {
		t.Fatal(err)
	}
	replayed, err := repository.CreateCurriculumChapter(ctx, replayCommand, replayInput)
	if err != nil || !replayed.Reused {
		t.Fatalf("expected stable replay, result=%+v err=%v", replayed, err)
	}
	secondID := second.Curriculum.Chapters[1].PublicID
	lessonInput := CurriculumTextLessonInput{Title: "Leçon privée", Summary: "Résumé privé", Content: privateContent, Accessibility: "paid", StudyTimeMinutes: intPointer(30), AccessAfterDays: 1, CheckPreviousParts: true}
	lessonResult, err := repository.CreateCurriculumTextLesson(ctx, command(firstID), lessonInput)
	if err != nil {
		t.Fatal(err)
	}
	lessonID := lessonResult.Curriculum.Chapters[0].Items[0].PublicID
	if _, err := repository.CreateCurriculumTextLesson(ctx, command(secondID), CurriculumTextLessonInput{Title: "Deuxième leçon", Accessibility: "free"}); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.ReorderCurriculum(ctx, command(""), CurriculumReorderInput{ResourceType: "chapter", ResourceID: secondID, Direction: "up"}); err != nil {
		t.Fatal(err)
	}
	loaded, err := repository.GetCourseCurriculum(ctx, CurriculumCommand{ActorID: ownerID, CourseID: courseID, Locale: "fr"})
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Chapters) != 2 || loaded.Chapters[0].PublicID != secondID || loaded.Chapters[1].PublicID != firstID {
		t.Fatalf("chapter order not persisted: %+v", loaded.Chapters)
	}
	lessonInput.Title = "Leçon modifiée"
	if _, err := repository.UpdateCurriculumTextLesson(ctx, command(lessonID), lessonInput); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.GetCourseCurriculum(ctx, CurriculumCommand{ActorID: outsiderID, CourseID: courseID, Locale: "fr"}); !errors.Is(err, ErrCourseAuthoringNotFound) {
		t.Fatalf("outsider must not read curriculum: %v", err)
	}
	if _, err := repository.ArchiveCurriculumTextLesson(ctx, command(lessonID)); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.ArchiveCurriculumChapter(ctx, command(secondID)); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE learning.courses SET status='pending' WHERE id=$1::uuid`, courseID); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.CreateCurriculumChapter(ctx, command(""), CurriculumChapterInput{Title: "Interdit"}); !errors.Is(err, ErrCourseAuthoringLocked) {
		t.Fatalf("pending course mutation must be locked: %v", err)
	}

	var audits, events, auditLeaks, eventLeaks, nativeChapters, nativeItems int
	if err := pool.QueryRow(ctx, `SELECT
(SELECT count(*) FROM platform.audit_events WHERE actor_public_id=$1::uuid),
(SELECT count(*) FROM platform.outbox_events WHERE aggregate_id=$2),
(SELECT count(*) FROM platform.audit_events WHERE actor_public_id=$1::uuid AND changes::text LIKE '%'||$3||'%'),
(SELECT count(*) FROM platform.outbox_events WHERE aggregate_id=$2 AND (payload::text LIKE '%'||$3||'%' OR metadata::text LIKE '%'||$3||'%')),
(SELECT count(*) FROM learning.chapters WHERE course_id=$2::uuid AND legacy_id IS NULL),
(SELECT count(*) FROM learning.chapter_items item JOIN learning.chapters chapter ON chapter.id=item.chapter_id WHERE chapter.course_id=$2::uuid AND item.legacy_id IS NULL AND item.item_legacy_id IS NULL)`, ownerID, courseID, privateContent).Scan(&audits, &events, &auditLeaks, &eventLeaks, &nativeChapters, &nativeItems); err != nil {
		t.Fatal(err)
	}
	if audits != 8 || events != 8 || auditLeaks != 0 || eventLeaks != 0 || nativeChapters != 2 || nativeItems != 2 {
		t.Fatalf("unexpected proof audits=%d events=%d leaks=%d/%d native=%d/%d", audits, events, auditLeaks, eventLeaks, nativeChapters, nativeItems)
	}
}

func intPointer(value int) *int { return &value }
