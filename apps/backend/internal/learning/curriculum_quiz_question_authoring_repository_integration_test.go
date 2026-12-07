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

func TestCurriculumQuizQuestionWorkflowIsIdempotentPrivateAndLockedAfterAttempts(t *testing.T) {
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
	ownerID, learnerID, courseID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	privateMarker := "private-correct-answer-" + uuid.NewString()

	cleanup := func() {
		queries := []struct {
			sql  string
			args []any
		}{
			{`DELETE FROM learning.quiz_attempts WHERE account_id=$1::uuid`, []any{learnerID}},
			{`DELETE FROM platform.outbox_events WHERE aggregate_id=$1`, []any{courseID}},
			{`DELETE FROM platform.audit_events WHERE actor_public_id IN ($1::uuid,$2::uuid)`, []any{ownerID, learnerID}},
			{`DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ($1::uuid,$2::uuid)`, []any{ownerID, learnerID}},
			{`DELETE FROM learning.courses WHERE id=$1::uuid`, []any{courseID}},
			{`DELETE FROM identity.accounts WHERE id IN ($1::uuid,$2::uuid)`, []any{ownerID, learnerID}},
		}
		for _, query := range queries {
			if _, err := pool.Exec(context.Background(), query.sql, query.args...); err != nil {
				t.Errorf("cleanup: %v", err)
			}
		}
	}
	cleanup()
	defer cleanup()

	for id, email := range map[string]string{
		ownerID:   "quiz-author-" + courseID[:8] + "@example.test",
		learnerID: "quiz-learner-" + courseID[:8] + "@example.test",
	} {
		if _, err := pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES($1::uuid,$2,$3,'active',true)`, id, email, email); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.courses(id,legacy_id,creator_id,teacher_id,slug,type,status,duration_minutes,price_minor,currency,created_at,updated_at) VALUES($1::uuid,NULL,$2::uuid,$2::uuid,$3,'course','is_draft',60,0,'USD',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, courseID, ownerID, "quiz-authoring-"+courseID[:8]); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.course_translations(legacy_id,course_id,locale,title) VALUES(NULL,$1::uuid,'fr','Cours quiz natif')`, courseID); err != nil {
		t.Fatal(err)
	}
	command := func(resourceID string) CurriculumCommand {
		return CurriculumCommand{ActorID: ownerID, CourseID: courseID, ResourceID: resourceID, IdempotencyKey: uuid.NewString(), Locale: "fr"}
	}

	chapterResult, err := repository.CreateCurriculumChapter(ctx, command(""), CurriculumChapterInput{Title: "Évaluation"})
	if err != nil {
		t.Fatal(err)
	}
	chapterID := chapterResult.Curriculum.Chapters[0].PublicID
	limit, attempts := 20, 2
	quizResult, err := repository.CreateCurriculumQuiz(ctx, command(chapterID), CurriculumQuizInput{Title: "Quiz sécurisé", TimeLimitMinutes: &limit, AttemptLimit: &attempts, PassMark: 5, TotalMark: 10})
	if err != nil {
		t.Fatal(err)
	}
	quizID := findCurriculumItem(t, quizResult.Curriculum, "quiz").PublicID

	multipleInput := CurriculumQuizQuestionInput{
		Type: "multiple", Title: "Sélectionnez la bonne réponse", Grade: 4, NegativeGrade: 1,
		Answers: []CurriculumQuizAnswerInput{{Title: privateMarker, Correct: true}, {Title: "Réponse publique B"}, {Title: "Réponse publique C"}},
	}
	multipleCommand := command(quizID)
	multipleResult, err := repository.CreateCurriculumQuizQuestion(ctx, multipleCommand, multipleInput)
	if err != nil {
		t.Fatal(err)
	}
	multipleReplay, err := repository.CreateCurriculumQuizQuestion(ctx, multipleCommand, multipleInput)
	if err != nil || !multipleReplay.Reused {
		t.Fatalf("expected idempotent quiz question replay, result=%+v err=%v", multipleReplay, err)
	}
	multipleQuestion := findCurriculumQuestion(t, findCurriculumItem(t, multipleResult.Curriculum, "quiz"), "multiple")

	descriptiveInput := CurriculumQuizQuestionInput{Type: "descriptive", Title: "Décrivez votre raisonnement", CorrectText: privateMarker, Grade: 2}
	descriptiveResult, err := repository.CreateCurriculumQuizQuestion(ctx, command(quizID), descriptiveInput)
	if err != nil {
		t.Fatal(err)
	}
	descriptiveQuestion := findCurriculumQuestion(t, findCurriculumItem(t, descriptiveResult.Curriculum, "quiz"), "descriptive")
	if len(descriptiveQuestion.Answers) != 0 || descriptiveQuestion.CorrectText != privateMarker {
		t.Fatalf("descriptive question details were not preserved: %+v", descriptiveQuestion)
	}

	if _, err := repository.ReorderCurriculumQuizQuestion(ctx, command(quizID), CurriculumQuizQuestionReorderInput{QuestionID: descriptiveQuestion.PublicID, Direction: "up"}); err != nil {
		t.Fatal(err)
	}
	multipleInput.Title = "Sélectionnez la réponse validée"
	updateCommand := command(quizID)
	updateCommand.SubresourceID = multipleQuestion.PublicID
	updatedResult, err := repository.UpdateCurriculumQuizQuestion(ctx, updateCommand, multipleInput)
	if err != nil {
		t.Fatal(err)
	}
	updatedQuiz := findCurriculumItem(t, updatedResult.Curriculum, "quiz")
	if updatedQuiz.TotalMark != 6 || updatedQuiz.QuestionCount != 2 || len(updatedQuiz.Questions) != 2 || updatedQuiz.Questions[0].PublicID != descriptiveQuestion.PublicID {
		t.Fatalf("quiz totals or question order are incorrect: %+v", updatedQuiz)
	}
	updatedMultiple := findCurriculumQuestion(t, updatedQuiz, "multiple")
	if len(updatedMultiple.Answers) != 3 || !updatedMultiple.Answers[0].Correct || updatedMultiple.Answers[0].Title != privateMarker {
		t.Fatalf("multiple-choice answers were not persisted: %+v", updatedMultiple)
	}

	if _, err := repository.GetCourseCurriculum(ctx, CurriculumCommand{ActorID: learnerID, CourseID: courseID, Locale: "fr"}); !errors.Is(err, ErrCourseAuthoringNotFound) {
		t.Fatalf("non-owner must not read private quiz answers: %v", err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	if _, err := pool.Exec(ctx, `INSERT INTO learning.quiz_attempts(legacy_id,quiz_item_id,account_id,status,user_grade,submitted_at,attempt_number,started_at,completed_at) VALUES(NULL,$1::uuid,$2::uuid,'passed',6,$3,1,$4,$3)`, quizID, learnerID, now, now.Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	lockedUpdate := command(quizID)
	lockedUpdate.SubresourceID = multipleQuestion.PublicID
	if _, err := repository.UpdateCurriculumQuizQuestion(ctx, lockedUpdate, multipleInput); !errors.Is(err, ErrCurriculumQuizLocked) {
		t.Fatalf("question update must be locked after an attempt: %v", err)
	}
	lockedArchive := command(quizID)
	lockedArchive.SubresourceID = descriptiveQuestion.PublicID
	if _, err := repository.ArchiveCurriculumQuizQuestion(ctx, lockedArchive); !errors.Is(err, ErrCurriculumQuizLocked) {
		t.Fatalf("question archive must be locked after an attempt: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM learning.quiz_attempts WHERE account_id=$1::uuid AND quiz_item_id=$2::uuid`, learnerID, quizID); err != nil {
		t.Fatal(err)
	}
	archiveCommand := command(quizID)
	archiveCommand.SubresourceID = descriptiveQuestion.PublicID
	archivedResult, err := repository.ArchiveCurriculumQuizQuestion(ctx, archiveCommand)
	if err != nil {
		t.Fatal(err)
	}
	archivedQuiz := findCurriculumItem(t, archivedResult.Curriculum, "quiz")
	if archivedQuiz.TotalMark != 4 || archivedQuiz.QuestionCount != 1 || len(archivedQuiz.Questions) != 1 {
		t.Fatalf("question archive did not recalculate the quiz: %+v", archivedQuiz)
	}

	var questions, answers, audits, events, auditLeaks, eventLeaks int
	if err := pool.QueryRow(ctx, `SELECT
(SELECT count(*) FROM learning.quiz_questions WHERE quiz_item_id=$4::uuid),
(SELECT count(*) FROM learning.quiz_answers answer JOIN learning.quiz_questions question ON question.id=answer.question_id WHERE question.quiz_item_id=$4::uuid),
(SELECT count(*) FROM platform.audit_events WHERE actor_public_id=$1::uuid),
(SELECT count(*) FROM platform.outbox_events WHERE aggregate_id=$2::text),
(SELECT count(*) FROM platform.audit_events WHERE actor_public_id=$1::uuid AND changes::text LIKE '%'||$3||'%'),
(SELECT count(*) FROM platform.outbox_events WHERE aggregate_id=$2::text AND (payload::text LIKE '%'||$3||'%' OR metadata::text LIKE '%'||$3||'%'))`, ownerID, courseID, privateMarker, quizID).Scan(&questions, &answers, &audits, &events, &auditLeaks, &eventLeaks); err != nil {
		t.Fatal(err)
	}
	if questions != 1 || answers != 3 || audits != 7 || events != 7 || auditLeaks != 0 || eventLeaks != 0 {
		t.Fatalf("unexpected quiz proof questions=%d answers=%d audits=%d events=%d leaks=%d/%d", questions, answers, audits, events, auditLeaks, eventLeaks)
	}
}

func findCurriculumQuestion(t *testing.T, quiz CurriculumTextLesson, questionType string) CurriculumQuizQuestion {
	t.Helper()
	for _, question := range quiz.Questions {
		if question.Type == questionType {
			return question
		}
	}
	t.Fatalf("quiz question %s not found", questionType)
	return CurriculumQuizQuestion{}
}
