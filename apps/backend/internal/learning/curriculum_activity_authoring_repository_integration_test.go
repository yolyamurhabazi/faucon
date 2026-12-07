package learning

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestCurriculumActivityAuthoringWorkflowIsNativeOwnedAndPrivate(t *testing.T) {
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
	privateMarker := "private-activity-" + uuid.NewString()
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
	for id, email := range map[string]string{ownerID: "activity-owner-" + courseID[:8] + "@example.test", outsiderID: "activity-outsider-" + courseID[:8] + "@example.test"} {
		if _, err := pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES($1::uuid,$2,$3,'active',true)`, id, email, email); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.courses(id,legacy_id,creator_id,teacher_id,slug,type,status,duration_minutes,price_minor,currency,created_at,updated_at) VALUES($1::uuid,NULL,$2::uuid,$2::uuid,$3,'course','is_draft',60,0,'USD',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, courseID, ownerID, "activity-integration-"+courseID[:8]); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.course_translations(legacy_id,course_id,locale,title) VALUES(NULL,$1::uuid,'fr','Cours activités natives')`, courseID); err != nil {
		t.Fatal(err)
	}
	command := func(resource string) CurriculumCommand {
		return CurriculumCommand{ActorID: ownerID, CourseID: courseID, ResourceID: resource, IdempotencyKey: uuid.NewString(), Locale: "fr"}
	}
	chapterResult, err := repository.CreateCurriculumChapter(ctx, command(""), CurriculumChapterInput{Title: "Activités"})
	if err != nil {
		t.Fatal(err)
	}
	chapterID := chapterResult.Curriculum.Chapters[0].PublicID

	fileInput := CurriculumCourseFileInput{Title: "Documentation", Description: privateMarker, ExternalURL: "https://docs.example.test/" + privateMarker, Accessibility: "paid", Downloadable: true, AccessAfterDays: 1, CheckPreviousParts: true}
	fileCommand := command(chapterID)
	fileResult, err := repository.CreateCurriculumCourseFile(ctx, fileCommand, fileInput)
	if err != nil {
		t.Fatal(err)
	}
	fileReplay, err := repository.CreateCurriculumCourseFile(ctx, fileCommand, fileInput)
	if err != nil || !fileReplay.Reused {
		t.Fatalf("expected file replay, result=%+v err=%v", fileReplay, err)
	}
	fileID := findCurriculumItem(t, fileResult.Curriculum, "file").PublicID

	scheduledAt := time.Now().UTC().Add(48 * time.Hour).Truncate(time.Second)
	duration := 60
	sessionInput := CurriculumLiveSessionInput{Title: "Atelier", Description: privateMarker, Provider: "jitsi", ScheduledAt: &scheduledAt, DurationMinutes: &duration, AttendanceEnabled: true, ExtraJoinMinutes: 15, JoinBeforeMinutes: 10, JoinURL: "https://meet.example.test/" + privateMarker}
	sessionResult, err := repository.CreateCurriculumLiveSession(ctx, command(chapterID), sessionInput)
	if err != nil {
		t.Fatal(err)
	}
	sessionID := findCurriculumItem(t, sessionResult.Curriculum, "session").PublicID

	timeLimit, attemptLimit, expiryDays, displayCount := 30, 2, 30, 5
	quizInput := CurriculumQuizInput{Title: "Quiz", Description: privateMarker, TimeLimitMinutes: &timeLimit, AttemptLimit: &attemptLimit, PassMark: 12, TotalMark: 20, ExpiryDays: &expiryDays, CertificateEnabled: true, RandomizeQuestions: true, DisplayQuestionCount: &displayCount, DisplayLimitedQuestions: true}
	quizResult, err := repository.CreateCurriculumQuiz(ctx, command(chapterID), quizInput)
	if err != nil {
		t.Fatal(err)
	}
	quizID := findCurriculumItem(t, quizResult.Curriculum, "quiz").PublicID

	deadline := 14
	assignmentInput := CurriculumAssignmentInput{Title: "Projet", Description: privateMarker, Grade: 20, PassGrade: 10, AttemptLimit: &attemptLimit, DeadlineDays: &deadline, AccessAfterDays: 2, CheckPreviousParts: true}
	assignmentResult, err := repository.CreateCurriculumAssignment(ctx, command(chapterID), assignmentInput)
	if err != nil {
		t.Fatal(err)
	}
	assignmentID := findCurriculumItem(t, assignmentResult.Curriculum, "assignment").PublicID

	fileInput.Title = "Documentation modifiée"
	if _, err := repository.UpdateCurriculumCourseFile(ctx, command(fileID), fileInput); err != nil {
		t.Fatal(err)
	}
	sessionInput.Title = "Atelier modifié"
	sessionInput.JoinURL = ""
	sessionInput.RemoveJoinURL = true
	if _, err := repository.UpdateCurriculumLiveSession(ctx, command(sessionID), sessionInput); err != nil {
		t.Fatal(err)
	}
	quizInput.Title = "Quiz modifié"
	if _, err := repository.UpdateCurriculumQuiz(ctx, command(quizID), quizInput); err != nil {
		t.Fatal(err)
	}
	assignmentInput.Title = "Projet modifié"
	if _, err := repository.UpdateCurriculumAssignment(ctx, command(assignmentID), assignmentInput); err != nil {
		t.Fatal(err)
	}

	loaded, err := repository.GetCourseCurriculum(ctx, CurriculumCommand{ActorID: ownerID, CourseID: courseID, Locale: "fr"})
	if err != nil {
		t.Fatal(err)
	}
	if findCurriculumItem(t, loaded, "file").ExternalURL == "" || findCurriculumItem(t, loaded, "session").JoinURL != "" || findCurriculumItem(t, loaded, "quiz").TotalMark != 20 || findCurriculumItem(t, loaded, "assignment").Grade != 20 {
		t.Fatalf("activity details not persisted: %+v", loaded)
	}
	if _, err := repository.GetCourseCurriculum(ctx, CurriculumCommand{ActorID: outsiderID, CourseID: courseID, Locale: "fr"}); !errors.Is(err, ErrCourseAuthoringNotFound) {
		t.Fatalf("outsider must not read activity authoring data: %v", err)
	}

	for _, archive := range []struct {
		id  string
		run func(context.Context, CurriculumCommand) (CurriculumMutation, error)
	}{{fileID, repository.ArchiveCurriculumCourseFile}, {sessionID, repository.ArchiveCurriculumLiveSession}, {quizID, repository.ArchiveCurriculumQuiz}, {assignmentID, repository.ArchiveCurriculumAssignment}} {
		if _, err := archive.run(ctx, command(archive.id)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `UPDATE learning.courses SET status='pending' WHERE id=$1::uuid`, courseID); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.CreateCurriculumAssignment(ctx, command(chapterID), assignmentInput); !errors.Is(err, ErrCourseAuthoringLocked) {
		t.Fatalf("pending course activity mutation must be locked: %v", err)
	}

	var files, sessions, quizzes, assignments, audits, events, auditLeaks, eventLeaks int
	if err := pool.QueryRow(ctx, `SELECT
(SELECT count(*) FROM learning.course_files resource JOIN learning.chapter_items item ON item.id=resource.chapter_item_id JOIN learning.chapters chapter ON chapter.id=item.chapter_id WHERE chapter.course_id=$2::uuid AND resource.legacy_id IS NULL),
(SELECT count(*) FROM learning.live_sessions resource JOIN learning.chapter_items item ON item.id=resource.chapter_item_id JOIN learning.chapters chapter ON chapter.id=item.chapter_id WHERE chapter.course_id=$2::uuid AND resource.legacy_id IS NULL),
(SELECT count(*) FROM learning.quizzes resource JOIN learning.chapter_items item ON item.id=resource.chapter_item_id JOIN learning.chapters chapter ON chapter.id=item.chapter_id WHERE chapter.course_id=$2::uuid AND resource.legacy_id IS NULL),
(SELECT count(*) FROM learning.assignments resource JOIN learning.chapter_items item ON item.id=resource.chapter_item_id JOIN learning.chapters chapter ON chapter.id=item.chapter_id WHERE chapter.course_id=$2::uuid AND resource.legacy_id IS NULL),
(SELECT count(*) FROM platform.audit_events WHERE actor_public_id=$1::uuid),
(SELECT count(*) FROM platform.outbox_events WHERE aggregate_id=$2::text),
(SELECT count(*) FROM platform.audit_events WHERE actor_public_id=$1::uuid AND changes::text LIKE '%'||$3||'%'),
(SELECT count(*) FROM platform.outbox_events WHERE aggregate_id=$2::text AND (payload::text LIKE '%'||$3||'%' OR metadata::text LIKE '%'||$3||'%'))`, ownerID, courseID, privateMarker).Scan(&files, &sessions, &quizzes, &assignments, &audits, &events, &auditLeaks, &eventLeaks); err != nil {
		t.Fatal(err)
	}
	if files != 1 || sessions != 1 || quizzes != 1 || assignments != 1 || audits != 13 || events != 13 || auditLeaks != 0 || eventLeaks != 0 {
		t.Fatalf("unexpected proof resources=%d/%d/%d/%d audits=%d events=%d leaks=%d/%d", files, sessions, quizzes, assignments, audits, events, auditLeaks, eventLeaks)
	}
}

func findCurriculumItem(t *testing.T, curriculum CourseCurriculum, kind string) CurriculumTextLesson {
	t.Helper()
	for _, chapter := range curriculum.Chapters {
		for _, item := range chapter.Items {
			if item.Type == kind {
				return item
			}
		}
	}
	t.Fatalf("curriculum item %s not found", kind)
	return CurriculumTextLesson{}
}
