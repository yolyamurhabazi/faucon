package learning

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresRepositoryEnforcesCourseVisibility(t *testing.T) {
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

	var teacherID string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM identity.accounts WHERE status = 'active' ORDER BY legacy_id NULLS LAST LIMIT 1`).Scan(&teacherID); err != nil {
		t.Fatal(err)
	}
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	type fixture struct {
		id, slug, title       string
		legacyID              int64
		private, studentsOnly bool
	}
	legacyBase := -time.Now().UnixNano()
	fixtures := []fixture{
		{legacyID: legacyBase, slug: "qa-public-no-category-" + suffix, title: "QA public no category " + suffix},
		{legacyID: legacyBase - 1, slug: "qa-private-" + suffix, title: "QA private " + suffix, private: true},
		{legacyID: legacyBase - 2, slug: "qa-students-only-" + suffix, title: "QA students only " + suffix, studentsOnly: true},
	}
	t.Cleanup(func() {
		for _, item := range fixtures {
			if item.id != "" {
				_, _ = pool.Exec(context.Background(), `DELETE FROM learning.courses WHERE id = $1::uuid`, item.id)
			}
		}
		pool.Close()
	})
	for index := range fixtures {
		item := &fixtures[index]
		if err := pool.QueryRow(ctx, `INSERT INTO learning.courses (
    legacy_id, creator_id, teacher_id, slug, type, status, is_private,
    only_for_students, duration_minutes, price_minor, currency, created_at, updated_at
) VALUES (
    $1, $2::uuid, $2::uuid, $3, 'course', 'active',
    $4, $5, 30, 0, 'USD', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
) RETURNING id::text`, item.legacyID, teacherID, item.slug, item.private, item.studentsOnly).Scan(&item.id); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO learning.course_translations (
    legacy_id, course_id, locale, title
) VALUES ($1, $2::uuid, 'fr', $3)`, item.legacyID, item.id, item.title); err != nil {
			t.Fatal(err)
		}
	}
	repository := NewPostgresRepository(pool)
	page, err := repository.List(ctx, CatalogQuery{Search: suffix, Locale: "fr", PerPage: 12})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.Items[0].Slug != fixtures[0].slug || page.Items[0].Category != nil {
		t.Fatalf("public page = %#v", page.Items)
	}
	for _, hidden := range fixtures[1:] {
		if _, err := repository.FindPublic(ctx, hidden.slug, "fr"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("hidden course %s returned error %v", hidden.slug, err)
		}
	}
}

func TestPostgresRepositoryIssuesOneImmutableCourseCertificate(t *testing.T) {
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
	if err := pool.QueryRow(ctx, `SELECT id::text FROM identity.accounts WHERE status = 'active' ORDER BY legacy_id NULLS LAST LIMIT 1`).Scan(&accountID); err != nil {
		pool.Close()
		t.Fatal(err)
	}
	legacy := -time.Now().UnixNano()
	suffix := fmt.Sprintf("%d", -legacy)
	var courseID, chapterID, itemID, certificateID, verificationCode string
	t.Cleanup(func() {
		if certificateID != "" {
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.audit_events WHERE resource_type = 'certificate' AND resource_public_id = $1`, certificateID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.outbox_events WHERE aggregate_type = 'certificate' AND aggregate_id = $1`, certificateID)
		}
		if itemID != "" {
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.audit_events WHERE resource_type = 'learning_item' AND resource_public_id = $1`, itemID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.outbox_events WHERE aggregate_type = 'learning_item' AND aggregate_id = $1`, itemID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.item_completions WHERE account_id = $1::uuid AND chapter_item_id = $2::uuid`, accountID, itemID)
		}
		if courseID != "" {
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.certificates WHERE account_id = $1::uuid AND course_id = $2::uuid`, accountID, courseID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.enrollments WHERE account_id = $1::uuid AND course_id = $2::uuid`, accountID, courseID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.courses WHERE id = $1::uuid`, courseID)
		}
		pool.Close()
	})

	if err := pool.QueryRow(ctx, `
INSERT INTO learning.courses (
    legacy_id, creator_id, teacher_id, slug, type, status, certificate_enabled,
    duration_minutes, price_minor, currency, created_at, updated_at
) VALUES ($1, $2::uuid, $2::uuid, $3, 'course', 'active', true,
          30, 0, 'USD', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
RETURNING id::text`, legacy, accountID, "qa-certificate-"+suffix).Scan(&courseID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.course_translations (legacy_id, course_id, locale, title) VALUES ($1, $2::uuid, 'fr', $3)`, legacy, courseID, "Architecture vérifiable "+suffix); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
INSERT INTO learning.chapters (legacy_id, course_id, author_id, status, created_at)
VALUES ($1, $2::uuid, $3::uuid, 'active', CURRENT_TIMESTAMP) RETURNING id::text`, legacy, courseID, accountID).Scan(&chapterID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.chapter_translations (legacy_id, chapter_id, locale, title) VALUES ($1, $2::uuid, 'fr', 'Fondations')`, legacy, chapterID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
INSERT INTO learning.chapter_items (legacy_id, chapter_id, author_id, item_type, item_legacy_id, created_at)
VALUES ($1, $2::uuid, $3::uuid, 'text_lesson', $1, CURRENT_TIMESTAMP) RETURNING id::text`, legacy, chapterID, accountID).Scan(&itemID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
INSERT INTO learning.text_lessons (chapter_item_id, legacy_id, creator_id, status, created_at, updated_at)
VALUES ($1::uuid, $2, $3::uuid, 'active', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`, itemID, legacy, accountID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.text_lesson_translations (legacy_id, chapter_item_id, locale, title, content_html) VALUES ($1, $2::uuid, 'fr', 'Leçon finale', '<p>Terminez cette leçon.</p>')`, legacy, itemID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
INSERT INTO learning.enrollments (account_id, course_id, source_kind, status, access_granted_at)
VALUES ($1::uuid, $2::uuid, 'manual', 'active', CURRENT_TIMESTAMP)`, accountID, courseID); err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool)
	completed, err := repository.SetCompletion(ctx, accountID, courseID, itemID, true)
	if err != nil || completed.Progress != 100 || len(completed.Certificates) != 1 {
		t.Fatalf("completed course = %#v, %v", completed, err)
	}
	certificateID = completed.Certificates[0].PublicID
	verificationCode = completed.Certificates[0].VerificationCode
	if completed.Certificates[0].Status != "active" || completed.Certificates[0].Title == "" || completed.Certificates[0].VerificationPath == "" {
		t.Fatalf("issued certificate = %#v", completed.Certificates[0])
	}

	replayed, err := repository.SetCompletion(ctx, accountID, courseID, itemID, true)
	if err != nil || len(replayed.Certificates) != 1 || replayed.Certificates[0].PublicID != certificateID {
		t.Fatalf("certificate replay = %#v, %v", replayed, err)
	}
	reopened, err := repository.SetCompletion(ctx, accountID, courseID, itemID, false)
	if err != nil || reopened.Progress != 0 || len(reopened.Certificates) != 1 || reopened.Certificates[0].PublicID != certificateID {
		t.Fatalf("immutable certificate after reopen = %#v, %v", reopened, err)
	}
	verified, err := repository.FindCertificate(ctx, verificationCode)
	if err != nil || verified.PublicID != certificateID || verified.LearnerName == "" || verified.IssuerName == "" {
		t.Fatalf("public certificate = %#v, %v", verified, err)
	}
	page, err := repository.ListCertificates(ctx, accountID, CertificateQuery{Kind: "course", Status: "active", Search: "Architecture", PerPage: 12})
	if err != nil || page.Page.Total != 1 || len(page.Items) != 1 || page.Items[0].PublicID != certificateID {
		t.Fatalf("owner certificate page = %#v, %v", page, err)
	}
	enrolled, err := repository.ListEnrolled(ctx, accountID, "fr")
	if err != nil {
		t.Fatal(err)
	}
	foundEnrollmentCertificate := false
	for _, enrollment := range enrolled {
		if enrollment.CoursePublicID == courseID && enrollment.Certificate != nil && enrollment.Certificate.PublicID == certificateID {
			foundEnrollmentCertificate = true
		}
	}
	if !foundEnrollmentCertificate {
		t.Fatalf("enrolled course did not expose its certificate: %#v", enrolled)
	}

	var certificateCount, eventCount, auditCount int
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM learning.certificates WHERE account_id = $1::uuid AND course_id = $2::uuid`, accountID, courseID).Scan(&certificateCount); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type = 'certificate' AND aggregate_id = $1`, certificateID).Scan(&eventCount); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM platform.audit_events WHERE resource_type = 'certificate' AND resource_public_id = $1`, certificateID).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if certificateCount != 1 || eventCount != 1 || auditCount != 1 {
		t.Fatalf("certificate counts certificates=%d events=%d audits=%d", certificateCount, eventCount, auditCount)
	}
}

func TestPostgresRepositoryExecutesQuizAtomically(t *testing.T) {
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
	if err := pool.QueryRow(ctx, `SELECT id::text FROM identity.accounts WHERE status = 'active' ORDER BY legacy_id NULLS LAST LIMIT 1`).Scan(&accountID); err != nil {
		t.Fatal(err)
	}
	legacy := -time.Now().UnixNano()
	suffix := fmt.Sprintf("%d", -legacy)
	var courseID, chapterID, quizID, questionID, correctAnswerID, wrongAnswerID string
	attemptIDs := make([]string, 0, 2)
	t.Cleanup(func() {
		for _, attemptID := range attemptIDs {
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.audit_events WHERE resource_type = 'quiz_attempt' AND resource_public_id = $1`, attemptID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.outbox_events WHERE aggregate_type = 'quiz_attempt' AND aggregate_id = $1`, attemptID)
		}
		if quizID != "" {
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.item_completions WHERE account_id = $1::uuid AND chapter_item_id = $2::uuid`, accountID, quizID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.quiz_attempts WHERE account_id = $1::uuid AND quiz_item_id = $2::uuid`, accountID, quizID)
		}
		if courseID != "" {
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.enrollments WHERE account_id = $1::uuid AND course_id = $2::uuid`, accountID, courseID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.courses WHERE id = $1::uuid`, courseID)
		}
		pool.Close()
	})

	if err := pool.QueryRow(ctx, `
INSERT INTO learning.courses (
    legacy_id, creator_id, teacher_id, slug, type, status, duration_minutes,
    price_minor, currency, created_at, updated_at
) VALUES ($1, $2::uuid, $2::uuid, $3, 'course', 'active', 30, 0, 'USD', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
RETURNING id::text`, legacy, accountID, "qa-quiz-"+suffix).Scan(&courseID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.course_translations (legacy_id, course_id, locale, title) VALUES ($1, $2::uuid, 'fr', 'Quiz QA')`, legacy, courseID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
INSERT INTO learning.chapters (legacy_id, course_id, author_id, status, created_at)
VALUES ($1, $2::uuid, $3::uuid, 'active', CURRENT_TIMESTAMP) RETURNING id::text`, legacy, courseID, accountID).Scan(&chapterID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.chapter_translations (legacy_id, chapter_id, locale, title) VALUES ($1, $2::uuid, 'fr', 'Évaluation')`, legacy, chapterID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
INSERT INTO learning.chapter_items (legacy_id, chapter_id, author_id, item_type, item_legacy_id, created_at)
VALUES ($1, $2::uuid, $3::uuid, 'quiz', $1, CURRENT_TIMESTAMP) RETURNING id::text`, legacy, chapterID, accountID).Scan(&quizID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
INSERT INTO learning.quizzes (
    chapter_item_id, legacy_id, creator_id, status, time_limit_minutes,
    attempt_limit, pass_mark, total_mark, created_at, updated_at
) VALUES ($1::uuid, $2, $3::uuid, 'active', 10, 2, 6, 10, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`, quizID, legacy, accountID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.quiz_translations (legacy_id, chapter_item_id, locale, title, description) VALUES ($1, $2::uuid, 'fr', 'Quiz sécurisé', 'Choisissez une réponse.')`, legacy, quizID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
INSERT INTO learning.quiz_questions (
    legacy_id, quiz_item_id, creator_id, question_type, grade, negative_grade,
    created_at, updated_at
) VALUES ($1, $2::uuid, $3::uuid, 'multiple', 10, 2, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
RETURNING id::text`, legacy, quizID, accountID).Scan(&questionID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.quiz_question_translations (legacy_id, question_id, locale, title, correct_text) VALUES ($1, $2::uuid, 'fr', 'Deux plus deux ?', 'Quatre est la bonne réponse.')`, legacy, questionID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
INSERT INTO learning.quiz_answers (legacy_id, question_id, creator_id, is_correct, created_at, updated_at)
VALUES ($1, $2::uuid, $3::uuid, true, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) RETURNING id::text`, legacy, questionID, accountID).Scan(&correctAnswerID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.quiz_answer_translations (legacy_id, answer_id, locale, title) VALUES ($1, $2::uuid, 'fr', '4')`, legacy, correctAnswerID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
INSERT INTO learning.quiz_answers (legacy_id, question_id, creator_id, is_correct, created_at, updated_at)
VALUES ($1, $2::uuid, $3::uuid, false, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) RETURNING id::text`, legacy-1, questionID, accountID).Scan(&wrongAnswerID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.quiz_answer_translations (legacy_id, answer_id, locale, title) VALUES ($1, $2::uuid, 'fr', '5')`, legacy-1, wrongAnswerID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
INSERT INTO learning.enrollments (account_id, course_id, source_kind, status, access_granted_at)
VALUES ($1::uuid, $2::uuid, 'manual', 'active', CURRENT_TIMESTAMP)`, accountID, courseID); err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool)
	type startResult struct {
		attempt QuizAttempt
		err     error
	}
	starts := make(chan startResult, 2)
	var startGroup sync.WaitGroup
	for range 2 {
		startGroup.Add(1)
		go func() {
			defer startGroup.Done()
			attempt, startErr := repository.StartQuizAttempt(ctx, accountID, "qa-quiz-"+suffix, quizID, "fr")
			starts <- startResult{attempt: attempt, err: startErr}
		}()
	}
	startGroup.Wait()
	close(starts)
	started := make([]QuizAttempt, 0, 2)
	for result := range starts {
		if result.err != nil {
			t.Fatal(result.err)
		}
		started = append(started, result.attempt)
	}
	first := started[0]
	attemptIDs = append(attemptIDs, first.Attempt.PublicID)
	if first.Attempt.Status != "in_progress" || len(first.Questions) != 1 || len(first.Questions[0].Answers) != 2 || first.Questions[0].Result != nil {
		t.Fatalf("unexpected first attempt: %#v", first)
	}
	encoded, _ := json.Marshal(first)
	if strings.Contains(string(encoded), `"is_correct"`) || strings.Contains(string(encoded), `"correct":`) {
		t.Fatalf("in-progress attempt leaked correctness: %s", encoded)
	}
	if len(started) != 2 || started[1].Attempt.PublicID != first.Attempt.PublicID {
		t.Fatalf("concurrent start must create and return one active attempt: %#v", started)
	}

	failed, err := repository.SubmitQuizAttempt(ctx, accountID, courseID, quizID, first.Attempt.PublicID, "fr", QuizSubmission{Answers: []QuizAnswerInput{{
		QuestionPublicID: questionID, AnswerPublicID: wrongAnswerID,
	}}})
	if err != nil || failed.Attempt.Status != "failed" || failed.Attempt.Grade == nil || *failed.Attempt.Grade != -2 {
		t.Fatalf("wrong answer result: %#v, %v", failed, err)
	}
	replayed, err := repository.SubmitQuizAttempt(ctx, accountID, courseID, quizID, first.Attempt.PublicID, "fr", QuizSubmission{Answers: []QuizAnswerInput{{
		QuestionPublicID: questionID, AnswerPublicID: correctAnswerID,
	}}})
	if err != nil || replayed.Attempt.Status != "failed" || replayed.Attempt.Grade == nil || *replayed.Attempt.Grade != -2 {
		t.Fatalf("submission replay changed immutable result: %#v, %v", replayed, err)
	}

	second, err := repository.StartQuizAttempt(ctx, accountID, courseID, quizID, "fr")
	if err != nil {
		t.Fatal(err)
	}
	attemptIDs = append(attemptIDs, second.Attempt.PublicID)
	passed, err := repository.SubmitQuizAttempt(ctx, accountID, courseID, quizID, second.Attempt.PublicID, "fr", QuizSubmission{Answers: []QuizAnswerInput{{
		QuestionPublicID: questionID, AnswerPublicID: correctAnswerID,
	}}})
	if err != nil || passed.Attempt.Status != "passed" || passed.Progress == nil || !passed.Progress.Completed {
		t.Fatalf("correct answer result: %#v, %v", passed, err)
	}
	if _, err := repository.StartQuizAttempt(ctx, accountID, courseID, quizID, "fr"); !errors.Is(err, ErrQuizCannotStart) {
		t.Fatalf("passed quiz allowed another attempt: %v", err)
	}

	var attemptCount, answerCount, completionCount int
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM learning.quiz_attempts WHERE account_id = $1::uuid AND quiz_item_id = $2::uuid`, accountID, quizID).Scan(&attemptCount); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM learning.quiz_attempt_answers WHERE attempt_id = $1::uuid`, first.Attempt.PublicID).Scan(&answerCount); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM learning.item_completions WHERE account_id = $1::uuid AND chapter_item_id = $2::uuid`, accountID, quizID).Scan(&completionCount); err != nil {
		t.Fatal(err)
	}
	if attemptCount != 2 || answerCount != 1 || completionCount != 1 {
		t.Fatalf("unexpected persisted counts attempts=%d answers=%d completions=%d", attemptCount, answerCount, completionCount)
	}
}

func TestPostgresRepositoryReviewsDescriptiveQuizIdempotently(t *testing.T) {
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
	rows, err := pool.Query(ctx, `SELECT id::text FROM identity.accounts WHERE status = 'active' ORDER BY legacy_id NULLS LAST LIMIT 2`)
	if err != nil {
		t.Fatal(err)
	}
	accounts := make([]string, 0, 2)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		accounts = append(accounts, id)
	}
	rows.Close()
	if len(accounts) < 2 {
		pool.Close()
		t.Skip("two active accounts are required")
	}
	instructorID, learnerID := accounts[0], accounts[1]
	legacy := -time.Now().UnixNano()
	suffix := fmt.Sprintf("%d", -legacy)
	var courseID, chapterID, quizID, questionID, attemptID string
	t.Cleanup(func() {
		if attemptID != "" {
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.audit_events WHERE resource_type = 'quiz_attempt' AND resource_public_id = $1`, attemptID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.outbox_events WHERE aggregate_type = 'quiz_attempt' AND aggregate_id = $1`, attemptID)
		}
		if quizID != "" {
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.item_completions WHERE account_id = $1::uuid AND chapter_item_id = $2::uuid`, learnerID, quizID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.quiz_attempts WHERE account_id = $1::uuid AND quiz_item_id = $2::uuid`, learnerID, quizID)
		}
		if courseID != "" {
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.enrollments WHERE account_id = $1::uuid AND course_id = $2::uuid`, learnerID, courseID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.courses WHERE id = $1::uuid`, courseID)
		}
		pool.Close()
	})

	if err := pool.QueryRow(ctx, `
INSERT INTO learning.courses (
    legacy_id, creator_id, teacher_id, slug, type, status, duration_minutes,
    price_minor, currency, created_at, updated_at
) VALUES ($1, $2::uuid, $2::uuid, $3, 'course', 'active', 30, 0, 'USD', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
RETURNING id::text`, legacy, instructorID, "qa-descriptive-"+suffix).Scan(&courseID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.course_translations (legacy_id, course_id, locale, title) VALUES ($1, $2::uuid, 'fr', $3)`, legacy, courseID, "Quiz descriptif QA "+suffix); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
INSERT INTO learning.chapters (legacy_id, course_id, author_id, status, created_at)
VALUES ($1, $2::uuid, $3::uuid, 'active', CURRENT_TIMESTAMP) RETURNING id::text`, legacy, courseID, instructorID).Scan(&chapterID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.chapter_translations (legacy_id, chapter_id, locale, title) VALUES ($1, $2::uuid, 'fr', 'Évaluation descriptive')`, legacy, chapterID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
INSERT INTO learning.chapter_items (legacy_id, chapter_id, author_id, item_type, item_legacy_id, created_at)
VALUES ($1, $2::uuid, $3::uuid, 'quiz', $1, CURRENT_TIMESTAMP) RETURNING id::text`, legacy, chapterID, instructorID).Scan(&quizID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
INSERT INTO learning.quizzes (
    chapter_item_id, legacy_id, creator_id, status, attempt_limit,
    pass_mark, total_mark, created_at, updated_at
) VALUES ($1::uuid, $2, $3::uuid, 'active', 1, 6, 10, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`, quizID, legacy, instructorID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.quiz_translations (legacy_id, chapter_item_id, locale, title, description) VALUES ($1, $2::uuid, 'fr', 'Analyse argumentée', 'Rédigez votre analyse.')`, legacy, quizID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
INSERT INTO learning.quiz_questions (
    legacy_id, quiz_item_id, creator_id, question_type, grade, negative_grade,
    created_at, updated_at
) VALUES ($1, $2::uuid, $3::uuid, 'descriptive', 10, 0, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
RETURNING id::text`, legacy, quizID, instructorID).Scan(&questionID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.quiz_question_translations (legacy_id, question_id, locale, title, correct_text) VALUES ($1, $2::uuid, 'fr', 'Expliquez votre démarche.', 'La correction attend une démarche argumentée.')`, legacy, questionID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
INSERT INTO learning.enrollments (account_id, course_id, source_kind, status, access_granted_at)
VALUES ($1::uuid, $2::uuid, 'manual', 'active', CURRENT_TIMESTAMP)`, learnerID, courseID); err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool)
	started, err := repository.StartQuizAttempt(ctx, learnerID, courseID, quizID, "fr")
	if err != nil {
		t.Fatal(err)
	}
	attemptID = started.Attempt.PublicID
	submitted, err := repository.SubmitQuizAttempt(ctx, learnerID, courseID, quizID, attemptID, "fr", QuizSubmission{Answers: []QuizAnswerInput{{
		QuestionPublicID: questionID, WrittenAnswer: "Je justifie chaque étape de la solution.",
	}}})
	if err != nil || submitted.Attempt.Status != "waiting" || submitted.Attempt.Grade == nil || *submitted.Attempt.Grade != 0 {
		t.Fatalf("descriptive submission = %#v, %v", submitted, err)
	}
	if _, err := repository.GetQuizReview(ctx, learnerID, quizID, attemptID, "fr"); !errors.Is(err, ErrQuizReviewNotFound) {
		t.Fatalf("learner opened instructor review: %v", err)
	}
	queue, err := repository.ListQuizReviews(ctx, instructorID, QuizReviewQuery{Status: "waiting", Search: suffix, Locale: "fr", PerPage: 12})
	if err != nil || queue.Page.Total != 1 || len(queue.Items) != 1 || queue.Items[0].PendingAnswers != 1 {
		t.Fatalf("descriptive review queue = %#v, %v", queue, err)
	}
	detail, err := repository.GetQuizReview(ctx, instructorID, quizID, attemptID, "fr")
	if err != nil || len(detail.Questions) != 1 || detail.Questions[0].WrittenAnswer == "" {
		t.Fatalf("descriptive review detail = %#v, %v", detail, err)
	}
	requestID := "90000000-0017-4000-8000-000000000001"
	graded, err := repository.GradeQuizAnswer(ctx, instructorID, quizID, attemptID, questionID, "fr", requestID, QuizAnswerGrade{Grade: 8, Feedback: "Analyse solide."})
	if err != nil || graded.Status != "passed" || graded.Grade == nil || *graded.Grade != 8 || graded.PendingAnswers != 0 {
		t.Fatalf("descriptive grade = %#v, %v", graded, err)
	}
	replayed, err := repository.GradeQuizAnswer(ctx, instructorID, quizID, attemptID, questionID, "fr", requestID, QuizAnswerGrade{Grade: 8, Feedback: "Analyse solide."})
	if err != nil || replayed.Status != "passed" || replayed.Grade == nil || *replayed.Grade != 8 {
		t.Fatalf("descriptive grade replay = %#v, %v", replayed, err)
	}
	refreshed, err := repository.GetQuizAttempt(ctx, learnerID, courseID, quizID, attemptID, "fr")
	if err != nil || refreshed.Progress == nil || !refreshed.Progress.Completed || refreshed.Progress.Progress != 100 {
		t.Fatalf("reviewed quiz progress = %#v, %v", refreshed.Progress, err)
	}
	if _, err := repository.GradeQuizAnswer(ctx, instructorID, quizID, attemptID, questionID, "fr", requestID, QuizAnswerGrade{Grade: 7, Feedback: "Analyse solide."}); !errors.Is(err, ErrQuizReviewIdempotency) {
		t.Fatalf("reused descriptive grade key was accepted: %v", err)
	}

	var completionCount, eventCount, auditCount int
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM learning.item_completions WHERE account_id = $1::uuid AND chapter_item_id = $2::uuid`, learnerID, quizID).Scan(&completionCount); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type = 'quiz_attempt' AND aggregate_id = $1`, attemptID).Scan(&eventCount); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM platform.audit_events WHERE resource_type = 'quiz_attempt' AND resource_public_id = $1`, attemptID).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if completionCount != 1 || eventCount != 3 || auditCount != 3 {
		t.Fatalf("descriptive counts completion=%d events=%d audits=%d", completionCount, eventCount, auditCount)
	}
}

func TestPostgresRepositoryExecutesAssignmentWorkflowIdempotently(t *testing.T) {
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

	rows, err := pool.Query(ctx, `SELECT id::text FROM identity.accounts WHERE status = 'active' ORDER BY legacy_id NULLS LAST LIMIT 2`)
	if err != nil {
		t.Fatal(err)
	}
	accounts := make([]string, 0, 2)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		accounts = append(accounts, id)
	}
	rows.Close()
	if len(accounts) < 2 {
		t.Skip("two active accounts are required")
	}
	instructorID, learnerID := accounts[0], accounts[1]
	legacy := -time.Now().UnixNano()
	suffix := fmt.Sprintf("%d", -legacy)
	var courseID, chapterID, assignmentID, attemptID, resourceID string
	t.Cleanup(func() {
		if attemptID != "" {
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.audit_events WHERE resource_type = 'assignment_attempt' AND resource_public_id = $1`, attemptID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.outbox_events WHERE aggregate_type = 'assignment_attempt' AND aggregate_id = $1`, attemptID)
		}
		if assignmentID != "" {
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.item_completions WHERE account_id = $1::uuid AND chapter_item_id = $2::uuid`, learnerID, assignmentID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.assignment_attempts WHERE account_id = $1::uuid AND assignment_item_id = $2::uuid`, learnerID, assignmentID)
		}
		if courseID != "" {
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.enrollments WHERE account_id = $1::uuid AND course_id = $2::uuid`, learnerID, courseID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.courses WHERE id = $1::uuid`, courseID)
		}
		pool.Close()
	})

	if err := pool.QueryRow(ctx, `
INSERT INTO learning.courses (
    legacy_id, creator_id, teacher_id, slug, type, status, duration_minutes,
    price_minor, currency, created_at, updated_at
) VALUES ($1, $2::uuid, $2::uuid, $3, 'course', 'active', 30, 0, 'USD', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
RETURNING id::text`, legacy, instructorID, "qa-assignment-"+suffix).Scan(&courseID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.course_translations (legacy_id, course_id, locale, title) VALUES ($1, $2::uuid, 'fr', 'Devoir QA')`, legacy, courseID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
INSERT INTO learning.chapters (legacy_id, course_id, author_id, status, created_at)
VALUES ($1, $2::uuid, $3::uuid, 'active', CURRENT_TIMESTAMP) RETURNING id::text`, legacy, courseID, instructorID).Scan(&chapterID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.chapter_translations (legacy_id, chapter_id, locale, title) VALUES ($1, $2::uuid, 'fr', 'Travaux')`, legacy, chapterID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
INSERT INTO learning.chapter_items (legacy_id, chapter_id, author_id, item_type, item_legacy_id, created_at)
VALUES ($1, $2::uuid, $3::uuid, 'assignment', $1, CURRENT_TIMESTAMP) RETURNING id::text`, legacy, chapterID, instructorID).Scan(&assignmentID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
INSERT INTO learning.assignments (
    chapter_item_id, legacy_id, creator_id, status, grade, pass_grade,
    attempt_limit, deadline_days, access_after_days, created_at
) VALUES ($1::uuid, $2, $3::uuid, 'active', 20, 12, 2, 7, 0, CURRENT_TIMESTAMP)`, assignmentID, legacy, instructorID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.assignment_translations (legacy_id, chapter_item_id, locale, title, description) VALUES ($1, $2::uuid, 'fr', 'Étude pratique', '<p>Expliquez votre solution.</p>')`, legacy, assignmentID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
INSERT INTO learning.assignment_resources (
    legacy_id, assignment_item_id, creator_id, title, storage_disk, storage_path,
    original_name, mime_type, size_bytes, checksum_sha256, scan_status
) VALUES ($1, $2::uuid, $3::uuid, 'Consignes', 'private_local', 'qa/consignes.pdf',
          'consignes.pdf', 'application/pdf', 22, repeat('a', 64), 'ready')
RETURNING id::text`, legacy, assignmentID, instructorID).Scan(&resourceID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
INSERT INTO learning.enrollments (account_id, course_id, source_kind, status, access_granted_at)
VALUES ($1::uuid, $2::uuid, 'manual', 'active', CURRENT_TIMESTAMP)`, learnerID, courseID); err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool)
	overview, err := repository.GetAssignment(ctx, learnerID, "qa-assignment-"+suffix, assignmentID, "fr")
	if err != nil || overview.Status != "not_submitted" || !overview.CanSubmit || overview.Description != "Expliquez votre solution." || len(overview.Resources) != 1 || overview.Resources[0].DownloadPath == "" {
		t.Fatalf("initial assignment overview = %#v, %v", overview, err)
	}
	if _, err := repository.GetAssignmentAttachment(ctx, learnerID, false, "resources", resourceID); err != nil {
		t.Fatalf("learner could not authorize assignment resource: %v", err)
	}
	if _, err := repository.GetAssignmentAttachment(ctx, "00000000-0000-4000-8000-000000000099", false, "resources", resourceID); !errors.Is(err, ErrAssignmentAttachment) {
		t.Fatalf("unrelated account authorized assignment resource: %v", err)
	}

	requestID := "90000000-0016-4000-8000-000000000001"
	type submissionResult struct {
		overview AssignmentOverview
		err      error
	}
	results := make(chan submissionResult, 2)
	var group sync.WaitGroup
	for range 2 {
		group.Add(1)
		go func() {
			defer group.Done()
			value, submitErr := repository.SubmitAssignment(ctx, learnerID, courseID, assignmentID, "fr", requestID, AssignmentSubmission{
				Message: "Voici mon analyse.",
				Attachment: &AssignmentAttachmentInput{
					Title: "Rapport final", OriginalName: "rapport.pdf", StorageDisk: "private_local",
					StoragePath: "qa/rapport.pdf", MIMEType: "application/pdf", SizeBytes: 21,
					Checksum: strings.Repeat("b", 64), ScanStatus: "ready",
				},
			})
			results <- submissionResult{overview: value, err: submitErr}
		}()
	}
	group.Wait()
	close(results)
	for result := range results {
		if result.err != nil || result.overview.Status != "pending" || result.overview.AttemptsUsed != 1 {
			t.Fatalf("idempotent assignment submission = %#v, %v", result.overview, result.err)
		}
		attemptID = result.overview.AttemptPublicID
	}
	if _, err := repository.SubmitAssignment(ctx, learnerID, courseID, assignmentID, "fr", requestID, AssignmentSubmission{Message: "Un autre contenu."}); !errors.Is(err, ErrAssignmentIdempotency) {
		t.Fatalf("reused assignment key with another payload was accepted: %v", err)
	}
	reviews, err := repository.ListAssignmentReviews(ctx, instructorID, AssignmentReviewQuery{Status: "pending", Search: "Étude", Locale: "fr", Page: 1, PerPage: 12})
	if err != nil || len(reviews.Items) != 1 || reviews.Page.Total != 1 || reviews.Items[0].AttemptPublicID != attemptID || reviews.Items[0].LearnerPublicID != learnerID {
		t.Fatalf("instructor assignment queue = %#v, %v", reviews, err)
	}
	learnerReviews, err := repository.ListAssignmentReviews(ctx, learnerID, AssignmentReviewQuery{Locale: "fr"})
	if err != nil || len(learnerReviews.Items) != 0 {
		t.Fatalf("learner saw instructor assignment queue = %#v, %v", learnerReviews, err)
	}
	reviewDetail, err := repository.GetAssignmentReview(ctx, instructorID, assignmentID, attemptID, "fr")
	if err != nil || reviewDetail.AttemptPublicID != attemptID || len(reviewDetail.Messages) != 1 || !reviewDetail.Messages[0].AttachmentReady || reviewDetail.Messages[0].DownloadPath == "" {
		t.Fatalf("instructor assignment detail = %#v, %v", reviewDetail, err)
	}
	if _, err := repository.GetAssignmentAttachment(ctx, instructorID, false, "messages", reviewDetail.Messages[0].PublicID); err != nil {
		t.Fatalf("instructor could not authorize learner attachment: %v", err)
	}
	if _, err := repository.GetAssignmentAttachment(ctx, "00000000-0000-4000-8000-000000000099", false, "messages", reviewDetail.Messages[0].PublicID); !errors.Is(err, ErrAssignmentAttachment) {
		t.Fatalf("unrelated account authorized learner attachment: %v", err)
	}
	if _, err := repository.GetAssignmentReview(ctx, learnerID, assignmentID, attemptID, "fr"); !errors.Is(err, ErrAssignmentNotFound) {
		t.Fatalf("learner opened instructor assignment review: %v", err)
	}

	if _, err := repository.GradeAssignment(ctx, learnerID, assignmentID, attemptID, "fr", "90000000-0016-4000-8000-000000000002", AssignmentGrade{Grade: 20}); !errors.Is(err, ErrAssignmentNotFound) {
		t.Fatalf("learner graded own assignment: %v", err)
	}
	graded, err := repository.GradeAssignment(ctx, instructorID, assignmentID, attemptID, "fr", "90000000-0016-4000-8000-000000000003", AssignmentGrade{Grade: 15, Feedback: "Travail validé."})
	if err != nil || graded.Status != "passed" || graded.Grade == nil || *graded.Grade != 15 || graded.Progress == nil || !graded.Progress.Completed {
		t.Fatalf("assignment grade = %#v, %v", graded, err)
	}
	replayed, err := repository.GradeAssignment(ctx, instructorID, assignmentID, attemptID, "fr", "90000000-0016-4000-8000-000000000003", AssignmentGrade{Grade: 15, Feedback: "Travail validé."})
	if err != nil || replayed.Status != "passed" || replayed.Grade == nil || *replayed.Grade != 15 || len(replayed.Messages) != 2 {
		t.Fatalf("assignment grade replay changed state = %#v, %v", replayed, err)
	}
	if _, err := repository.GradeAssignment(ctx, instructorID, assignmentID, attemptID, "fr", "90000000-0016-4000-8000-000000000003", AssignmentGrade{Grade: 0, Feedback: "Autre correction."}); !errors.Is(err, ErrAssignmentIdempotency) {
		t.Fatalf("reused grade key with another payload was accepted: %v", err)
	}

	var attemptCount, messageCount, completionCount, eventCount, auditCount int
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM learning.assignment_attempts WHERE account_id = $1::uuid AND assignment_item_id = $2::uuid`, learnerID, assignmentID).Scan(&attemptCount); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM learning.assignment_messages WHERE assignment_attempt_id = $1::uuid`, attemptID).Scan(&messageCount); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM learning.item_completions WHERE account_id = $1::uuid AND chapter_item_id = $2::uuid AND source_kind = 'assignment_passed'`, learnerID, assignmentID).Scan(&completionCount); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type = 'assignment_attempt' AND aggregate_id = $1`, attemptID).Scan(&eventCount); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM platform.audit_events WHERE resource_type = 'assignment_attempt' AND resource_public_id = $1`, attemptID).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if attemptCount != 1 || messageCount != 2 || completionCount != 1 || eventCount != 2 || auditCount != 2 {
		t.Fatalf("unexpected assignment counts attempts=%d messages=%d completions=%d events=%d audits=%d", attemptCount, messageCount, completionCount, eventCount, auditCount)
	}
}

func TestPostgresRepositoryDeliversAuthorizedCourseFilesWithoutLeakingPaths(t *testing.T) {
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
	rows, err := pool.Query(ctx, `SELECT id::text FROM identity.accounts WHERE status = 'active' ORDER BY legacy_id NULLS LAST LIMIT 2`)
	if err != nil {
		t.Fatal(err)
	}
	accounts := make([]string, 0, 2)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		accounts = append(accounts, id)
	}
	rows.Close()
	if len(accounts) < 2 {
		t.Skip("two active accounts are required")
	}
	instructorID, learnerID := accounts[0], accounts[1]
	legacy := -time.Now().UnixNano()
	suffix := fmt.Sprintf("%d", -legacy)
	var courseID, chapterID, fileID string
	t.Cleanup(func() {
		if courseID != "" {
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.enrollments WHERE course_id = $1::uuid`, courseID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.courses WHERE id = $1::uuid`, courseID)
		}
		pool.Close()
	})
	if err := pool.QueryRow(ctx, `
INSERT INTO learning.courses (
    legacy_id, creator_id, teacher_id, slug, type, status, duration_minutes,
    price_minor, currency, created_at, updated_at
) VALUES ($1, $2::uuid, $2::uuid, $3, 'course', 'active', 10, 0, 'USD', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
RETURNING id::text`, legacy, instructorID, "qa-course-file-"+suffix).Scan(&courseID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.course_translations (legacy_id, course_id, locale, title) VALUES ($1, $2::uuid, 'fr', 'Ressource QA')`, legacy, courseID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO learning.chapters (legacy_id, course_id, author_id, status, created_at) VALUES ($1, $2::uuid, $3::uuid, 'active', CURRENT_TIMESTAMP) RETURNING id::text`, legacy, courseID, instructorID).Scan(&chapterID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.chapter_translations (legacy_id, chapter_id, locale, title) VALUES ($1, $2::uuid, 'fr', 'Documents')`, legacy, chapterID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO learning.chapter_items (legacy_id, chapter_id, author_id, item_type, item_legacy_id, created_at) VALUES ($1, $2::uuid, $3::uuid, 'file', $1, CURRENT_TIMESTAMP) RETURNING id::text`, legacy, chapterID, instructorID).Scan(&fileID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
INSERT INTO learning.course_files (
    chapter_item_id, legacy_id, creator_id, accessibility, downloadable,
    source_kind, storage_disk, storage_path, original_name, mime_type,
    size_bytes, checksum_sha256, volume_label, file_type, scan_status, status
) VALUES ($1::uuid, $2, $3::uuid, 'paid', true, 'private_local', 'private_local',
          'qa/support.pdf', 'support.pdf', 'application/pdf', 25, repeat('c', 64),
          '25 o', 'pdf', 'ready', 'active')`, fileID, legacy, instructorID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.course_file_translations (legacy_id, chapter_item_id, locale, title, description) VALUES ($1, $2::uuid, 'fr', 'Support PDF', 'Document réservé aux inscrits.')`, legacy, fileID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.enrollments (account_id, course_id, source_kind, status, access_granted_at) VALUES ($1::uuid, $2::uuid, 'manual', 'active', CURRENT_TIMESTAMP)`, learnerID, courseID); err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool)
	view, err := repository.FindLearning(ctx, learnerID, courseID, "fr")
	if err != nil || len(view.Chapters) != 1 || len(view.Chapters[0].Items) != 1 || view.Chapters[0].Items[0].Type != "file" {
		t.Fatalf("learning file view = %#v, %v", view, err)
	}
	metadata := view.Chapters[0].Items[0].Metadata
	if metadata["available"] != true || metadata["download_path"] == nil || view.Chapters[0].Items[0].Title != "Support PDF" {
		t.Fatalf("unexpected file metadata: %#v", metadata)
	}
	serialized, err := json.Marshal(view)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(serialized), "qa/support.pdf") || strings.Contains(string(serialized), "private_local") {
		t.Fatalf("storage details leaked in learning view: %s", serialized)
	}
	download, err := repository.GetCourseFile(ctx, learnerID, false, courseID, fileID)
	if err != nil || download.StoragePath != "qa/support.pdf" || download.OriginalName != "support.pdf" {
		t.Fatalf("authorized course file = %#v, %v", download, err)
	}
	legacyDownload, err := repository.GetCourseFile(ctx, learnerID, false, courseID, fmt.Sprint(legacy))
	if err != nil || legacyDownload.StoragePath != download.StoragePath {
		t.Fatalf("legacy course file reference = %#v, %v", legacyDownload, err)
	}
	legacyReference, err := repository.ResolveLegacyLearningItem(ctx, learnerID, false, courseID, fmt.Sprint(legacy))
	if err != nil || legacyReference.ItemPublicID != fileID || legacyReference.ItemType != "file" || legacyReference.CoursePublicID != courseID {
		t.Fatalf("legacy learning item reference = %#v, %v", legacyReference, err)
	}
	if _, err := repository.ResolveLegacyLearningItem(ctx, instructorID, false, courseID, fmt.Sprint(legacy)); err != nil {
		t.Fatalf("course creator could not resolve legacy learning item: %v", err)
	}
	if _, err := repository.ResolveLegacyLearningItem(ctx, "00000000-0000-4000-8000-000000000099", false, courseID, fmt.Sprint(legacy)); !errors.Is(err, ErrLegacyItemNotFound) {
		t.Fatalf("unrelated account resolved legacy learning item: %v", err)
	}
	if _, err := repository.GetCourseFile(ctx, instructorID, false, courseID, fileID); err != nil {
		t.Fatalf("course creator could not retrieve course file: %v", err)
	}
	if _, err := repository.GetCourseFile(ctx, "00000000-0000-4000-8000-000000000099", false, courseID, fileID); !errors.Is(err, ErrCourseFileNotFound) {
		t.Fatalf("unrelated account received course file: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE learning.course_files SET access_after_days = 2 WHERE chapter_item_id = $1::uuid`, fileID); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.GetCourseFile(ctx, learnerID, false, courseID, fileID); !errors.Is(err, ErrCourseFileNotFound) {
		t.Fatalf("future course file was delivered early: %v", err)
	}
}

func TestPostgresRepositoryProtectsLiveSessionJoinAndDeduplicatesAttendance(t *testing.T) {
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
	rows, err := pool.Query(ctx, `SELECT id::text FROM identity.accounts WHERE status = 'active' ORDER BY legacy_id NULLS LAST LIMIT 2`)
	if err != nil {
		t.Fatal(err)
	}
	accounts := make([]string, 0, 2)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		accounts = append(accounts, id)
	}
	rows.Close()
	if len(accounts) < 2 {
		pool.Close()
		t.Skip("two active accounts are required")
	}
	instructorID, learnerID := accounts[0], accounts[1]
	legacy := -time.Now().UnixNano()
	suffix := fmt.Sprintf("%d", -legacy)
	var courseID, chapterID, sessionID string
	t.Cleanup(func() {
		if sessionID != "" {
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.audit_events WHERE resource_type = 'live_session' AND resource_public_id = $1`, sessionID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.outbox_events WHERE aggregate_type = 'live_session_attendance' AND payload->>'session_public_id' = $1`, sessionID)
		}
		if courseID != "" {
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.enrollments WHERE course_id = $1::uuid`, courseID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.courses WHERE id = $1::uuid`, courseID)
		}
		pool.Close()
	})
	if err := pool.QueryRow(ctx, `
INSERT INTO learning.courses (
    legacy_id, creator_id, teacher_id, slug, type, status, duration_minutes,
    price_minor, currency, created_at, updated_at
) VALUES ($1, $2::uuid, $2::uuid, $3, 'course', 'active', 60, 0, 'USD', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
RETURNING id::text`, legacy, instructorID, "qa-live-session-"+suffix).Scan(&courseID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.course_translations (legacy_id, course_id, locale, title) VALUES ($1, $2::uuid, 'fr', 'Session QA')`, legacy, courseID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO learning.chapters (legacy_id, course_id, author_id, status, created_at) VALUES ($1, $2::uuid, $3::uuid, 'active', CURRENT_TIMESTAMP) RETURNING id::text`, legacy, courseID, instructorID).Scan(&chapterID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.chapter_translations (legacy_id, chapter_id, locale, title) VALUES ($1, $2::uuid, 'fr', 'Direct')`, legacy, chapterID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO learning.chapter_items (legacy_id, chapter_id, author_id, item_type, item_legacy_id, created_at) VALUES ($1, $2::uuid, $3::uuid, 'session', $1, CURRENT_TIMESTAMP) RETURNING id::text`, legacy, chapterID, instructorID).Scan(&sessionID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
INSERT INTO learning.live_sessions (
    chapter_item_id, legacy_id, creator_id, status, provider, scheduled_at,
    duration_minutes, attendance_enabled, extra_join_minutes, created_at, updated_at
) VALUES ($1::uuid, $2, $3::uuid, 'active', 'local', CURRENT_TIMESTAMP - INTERVAL '5 minutes',
          60, true, 10, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`, sessionID, legacy, instructorID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.live_session_translations (legacy_id, chapter_item_id, locale, title, description) VALUES ($1, $2::uuid, 'fr', 'Atelier protégé', 'Session réservée aux inscrits.')`, legacy, sessionID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.live_session_access (chapter_item_id, legacy_id, join_url) VALUES ($1::uuid, $2, 'https://meet.example.org/private-room')`, sessionID, legacy); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.enrollments (account_id, course_id, source_kind, status, access_granted_at) VALUES ($1::uuid, $2::uuid, 'manual', 'active', CURRENT_TIMESTAMP - INTERVAL '1 day')`, learnerID, courseID); err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool)
	overview, err := repository.GetLiveSession(ctx, learnerID, false, courseID, sessionID, "fr")
	if err != nil || !overview.Joinable || overview.Title != "Atelier protégé" || overview.JoinPath == "" {
		t.Fatalf("live session overview = %#v, %v", overview, err)
	}
	serialized, _ := json.Marshal(overview)
	if strings.Contains(string(serialized), "meet.example.org") {
		t.Fatalf("join destination leaked in overview: %s", serialized)
	}
	joined, err := repository.JoinLiveSession(ctx, learnerID, false, courseID, sessionID, "fr")
	if err != nil || joined.RedirectURL != "https://meet.example.org/private-room" || !joined.AttendanceRecorded {
		t.Fatalf("first live session join = %#v, %v", joined, err)
	}
	replayed, err := repository.JoinLiveSession(ctx, learnerID, false, courseID, sessionID, "fr")
	if err != nil || replayed.AttendanceRecorded {
		t.Fatalf("replayed live session join = %#v, %v", replayed, err)
	}
	if instructorJoin, err := repository.JoinLiveSession(ctx, instructorID, false, courseID, sessionID, "fr"); err != nil || instructorJoin.AttendanceRecorded {
		t.Fatalf("instructor live session join = %#v, %v", instructorJoin, err)
	}
	if _, err := repository.GetLiveSession(ctx, "00000000-0000-4000-8000-000000000099", false, courseID, sessionID, "fr"); !errors.Is(err, ErrLiveSessionNotFound) {
		t.Fatalf("unrelated account received live session: %v", err)
	}
	var attendanceCount, eventCount, auditCount int
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM learning.live_session_attendance WHERE session_item_id = $1::uuid AND account_id = $2::uuid`, sessionID, learnerID).Scan(&attendanceCount); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type = 'live_session_attendance' AND payload->>'session_public_id' = $1`, sessionID).Scan(&eventCount); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM platform.audit_events WHERE resource_type = 'live_session' AND resource_public_id = $1`, sessionID).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if attendanceCount != 1 || eventCount != 1 || auditCount != 1 {
		t.Fatalf("live session counts attendance=%d events=%d audits=%d", attendanceCount, eventCount, auditCount)
	}
	if _, err := pool.Exec(ctx, `UPDATE learning.live_sessions SET scheduled_at = CURRENT_TIMESTAMP + INTERVAL '2 days' WHERE chapter_item_id = $1::uuid`, sessionID); err != nil {
		t.Fatal(err)
	}
	future, err := repository.GetLiveSession(ctx, learnerID, false, courseID, sessionID, "fr")
	if err != nil || future.Status != "scheduled" || future.Joinable || future.JoinPath != "" {
		t.Fatalf("future live session overview = %#v, %v", future, err)
	}
	if _, err := repository.JoinLiveSession(ctx, learnerID, false, courseID, sessionID, "fr"); !errors.Is(err, ErrLiveSessionClosed) {
		t.Fatalf("future live session joined early: %v", err)
	}
}

func TestPostgresRepositoryKeepsPersonalNotesPrivateAndAudited(t *testing.T) {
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
	rows, err := pool.Query(ctx, `SELECT id::text FROM identity.accounts WHERE status = 'active' ORDER BY legacy_id NULLS LAST LIMIT 2`)
	if err != nil {
		t.Fatal(err)
	}
	accounts := make([]string, 0, 2)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		accounts = append(accounts, id)
	}
	rows.Close()
	if len(accounts) < 2 {
		pool.Close()
		t.Skip("two active accounts are required")
	}
	learnerID, unrelatedID := accounts[0], accounts[1]
	legacy := -time.Now().UnixNano()
	suffix := fmt.Sprintf("%d", -legacy)
	var courseID, chapterID, itemID, noteID string
	t.Cleanup(func() {
		if noteID != "" {
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.audit_events WHERE resource_type = 'personal_note' AND resource_public_id = $1`, noteID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.outbox_events WHERE aggregate_type = 'personal_note' AND aggregate_id = $1`, noteID)
		}
		if courseID != "" {
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.enrollments WHERE course_id = $1::uuid`, courseID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.courses WHERE id = $1::uuid`, courseID)
		}
		pool.Close()
	})
	if err := pool.QueryRow(ctx, `
INSERT INTO learning.courses (
    legacy_id, creator_id, teacher_id, slug, type, status, duration_minutes,
    price_minor, currency, created_at, updated_at
) VALUES ($1, $2::uuid, $2::uuid, $3, 'course', 'active', 20, 0, 'USD', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
RETURNING id::text`, legacy, learnerID, "qa-personal-note-"+suffix).Scan(&courseID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.course_translations (legacy_id, course_id, locale, title) VALUES ($1, $2::uuid, 'fr', 'Notes QA')`, legacy, courseID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO learning.chapters (legacy_id, course_id, author_id, status, created_at) VALUES ($1, $2::uuid, $3::uuid, 'active', CURRENT_TIMESTAMP) RETURNING id::text`, legacy, courseID, learnerID).Scan(&chapterID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.chapter_translations (legacy_id, chapter_id, locale, title) VALUES ($1, $2::uuid, 'fr', 'Chapitre')`, legacy, chapterID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO learning.chapter_items (legacy_id, chapter_id, author_id, item_type, item_legacy_id, created_at) VALUES ($1, $2::uuid, $3::uuid, 'text_lesson', $1, CURRENT_TIMESTAMP) RETURNING id::text`, legacy, chapterID, learnerID).Scan(&itemID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.text_lessons (chapter_item_id, legacy_id, creator_id, status, created_at, updated_at) VALUES ($1::uuid, $2, $3::uuid, 'active', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`, itemID, legacy, learnerID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.text_lesson_translations (legacy_id, chapter_item_id, locale, title, content_html) VALUES ($1, $2::uuid, 'fr', 'Leçon', '<p>Contenu</p>')`, legacy, itemID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.enrollments (account_id, course_id, source_kind, status, access_granted_at) VALUES ($1::uuid, $2::uuid, 'manual', 'active', CURRENT_TIMESTAMP)`, learnerID, courseID); err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool)
	legacyReference, err := repository.ResolveLegacyLearningItem(ctx, learnerID, false, courseID, fmt.Sprint(legacy))
	if err != nil || legacyReference.ItemPublicID != itemID || legacyReference.ItemType != "text_lesson" {
		t.Fatalf("legacy personal-note item reference = %#v, %v", legacyReference, err)
	}
	if _, err := repository.GetPersonalNote(ctx, learnerID, courseID, itemID); !errors.Is(err, ErrPersonalNoteNotFound) {
		t.Fatalf("missing personal note error = %v", err)
	}
	firstAttachment := AssignmentAttachmentInput{OriginalName: "premiere.pdf", StorageDisk: "private_local", StoragePath: "personal-notes/qa/first.pdf", MIMEType: "application/pdf", SizeBytes: 15, Checksum: strings.Repeat("a", 64), ScanStatus: "ready"}
	first, err := repository.SavePersonalNote(ctx, learnerID, courseID, itemID, PersonalNoteInput{Body: "Mon idée privée", Attachment: &firstAttachment})
	if err != nil || first.Note.Body != "Mon idée privée" || !first.Note.AttachmentReady || first.Note.AttachmentDownloadPath == "" || first.PreviousAttachment != nil {
		t.Fatalf("first personal note save = %#v, %v", first, err)
	}
	noteID = first.Note.PublicID
	serialized, _ := json.Marshal(first.Note)
	if strings.Contains(string(serialized), "personal-notes/qa/first.pdf") || strings.Contains(string(serialized), "private_local") {
		t.Fatalf("personal note storage leaked: %s", serialized)
	}
	if _, err := repository.GetPersonalNote(ctx, unrelatedID, courseID, itemID); !errors.Is(err, ErrPersonalNoteNotFound) {
		t.Fatalf("unrelated account read personal note: %v", err)
	}
	if _, err := repository.GetPersonalNoteAttachment(ctx, unrelatedID, courseID, noteID); !errors.Is(err, ErrPersonalNoteNotFound) {
		t.Fatalf("unrelated account read personal note attachment: %v", err)
	}
	attachment, err := repository.GetPersonalNoteAttachment(ctx, learnerID, courseID, noteID)
	if err != nil || attachment.StoragePath != firstAttachment.StoragePath {
		t.Fatalf("owner personal note attachment = %#v, %v", attachment, err)
	}

	secondAttachment := AssignmentAttachmentInput{OriginalName: "seconde.pdf", StorageDisk: "private_local", StoragePath: "personal-notes/qa/second.pdf", MIMEType: "application/pdf", SizeBytes: 16, Checksum: strings.Repeat("b", 64), ScanStatus: "ready"}
	updated, err := repository.SavePersonalNote(ctx, learnerID, courseID, itemID, PersonalNoteInput{Body: "Mon idée mise à jour", Attachment: &secondAttachment})
	if err != nil || updated.Note.PublicID != noteID || updated.PreviousAttachment == nil || updated.PreviousAttachment.StoragePath != firstAttachment.StoragePath {
		t.Fatalf("personal note replacement = %#v, %v", updated, err)
	}
	removedAttachment, err := repository.DeletePersonalNote(ctx, learnerID, courseID, itemID)
	if err != nil || removedAttachment == nil || removedAttachment.StoragePath != secondAttachment.StoragePath {
		t.Fatalf("personal note deletion = %#v, %v", removedAttachment, err)
	}
	if _, err := repository.GetPersonalNote(ctx, learnerID, courseID, itemID); !errors.Is(err, ErrPersonalNoteNotFound) {
		t.Fatalf("deleted personal note remains readable: %v", err)
	}
	var noteCount, eventCount, auditCount int
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM learning.personal_notes WHERE account_id = $1::uuid AND chapter_item_id = $2::uuid`, learnerID, itemID).Scan(&noteCount); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type = 'personal_note' AND aggregate_id = $1`, noteID).Scan(&eventCount); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM platform.audit_events WHERE resource_type = 'personal_note' AND resource_public_id = $1`, noteID).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if noteCount != 0 || eventCount != 3 || auditCount != 3 {
		t.Fatalf("personal note counts note=%d events=%d audits=%d", noteCount, eventCount, auditCount)
	}
}
