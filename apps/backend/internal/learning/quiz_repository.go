package learning

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type quizQuerier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

type quizAccess struct {
	CourseID                string
	CourseSlug              string
	QuizID                  string
	Title                   string
	Description             string
	TimeLimitMinutes        *int
	AttemptLimit            *int
	PassMark                float64
	TotalMark               float64
	ExpiryDays              *int
	RandomizeQuestions      bool
	DisplayQuestionCount    *int
	DisplayLimitedQuestions bool
	QuestionCount           int
	AccessValid             bool
}

type quizAnswerDefinition struct {
	QuestionID string
	Correct    bool
}

type quizAttemptAnswerRow struct {
	QuestionID     string
	SelectedAnswer any
	WrittenAnswer  any
	Correct        any
	AwardedGrade   any
	MaxGrade       float64
	NegativeGrade  float64
}

func (repository *PostgresRepository) GetQuizOverview(ctx context.Context, accountID, courseIdentifier, itemID, locale string) (QuizOverview, error) {
	access, err := repository.resolveQuizAccess(ctx, repository.pool, accountID, courseIdentifier, itemID, locale)
	if err != nil {
		return QuizOverview{}, err
	}
	return repository.quizOverview(ctx, repository.pool, accountID, access)
}

func (repository *PostgresRepository) StartQuizAttempt(ctx context.Context, accountID, courseIdentifier, itemID, locale string) (QuizAttempt, error) {
	// The advisory lock serializes starts per learner/quiz. Read committed is
	// intentional: a waiter must see the attempt committed by the lock holder.
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return QuizAttempt{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1::text || ':' || $2::text, 0))`, accountID, itemID); err != nil {
		return QuizAttempt{}, fmt.Errorf("lock quiz attempt: %w", err)
	}
	access, err := repository.resolveQuizAccess(ctx, tx, accountID, courseIdentifier, itemID, locale)
	if err != nil {
		return QuizAttempt{}, err
	}
	if !access.AccessValid {
		return QuizAttempt{}, ErrQuizAttemptExpired
	}

	if _, err := tx.Exec(ctx, `
UPDATE learning.quiz_attempts
SET status = 'expired', completed_at = CURRENT_TIMESTAMP
WHERE account_id = $1::uuid AND quiz_item_id = $2::uuid
  AND status = 'in_progress' AND expires_at IS NOT NULL AND expires_at <= CURRENT_TIMESTAMP`, accountID, access.QuizID); err != nil {
		return QuizAttempt{}, fmt.Errorf("expire stale quiz attempt: %w", err)
	}

	overview, err := repository.quizOverview(ctx, tx, accountID, access)
	if err != nil {
		return QuizAttempt{}, err
	}
	if overview.ActiveAttemptID != "" {
		attempt, err := repository.loadQuizAttempt(ctx, tx, accountID, access, overview.ActiveAttemptID, locale)
		if err != nil {
			return QuizAttempt{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return QuizAttempt{}, err
		}
		return attempt, nil
	}
	if !overview.CanStart {
		return QuizAttempt{}, ErrQuizCannotStart
	}

	var attemptID string
	err = tx.QueryRow(ctx, `
INSERT INTO learning.quiz_attempts (
    quiz_item_id, account_id, status, user_grade, result_payload,
    attempt_number, started_at, expires_at
) VALUES (
    $1::uuid, $2::uuid, 'in_progress', NULL, NULL,
    $3, CURRENT_TIMESTAMP,
    CASE WHEN $4::integer IS NULL OR $4::integer <= 0
         THEN NULL ELSE CURRENT_TIMESTAMP + make_interval(mins => $4::integer) END
)
RETURNING id::text`, access.QuizID, accountID, overview.AttemptsUsed+1, access.TimeLimitMinutes).Scan(&attemptID)
	if err != nil {
		return QuizAttempt{}, fmt.Errorf("create quiz attempt: %w", err)
	}

	questionLimit := access.QuestionCount
	if access.DisplayLimitedQuestions && access.DisplayQuestionCount != nil && *access.DisplayQuestionCount > 0 && *access.DisplayQuestionCount < questionLimit {
		questionLimit = *access.DisplayQuestionCount
	}
	result, err := tx.Exec(ctx, `
INSERT INTO learning.quiz_attempt_questions (attempt_id, question_id, display_order)
SELECT $1::uuid, selected.id, selected.position - 1
FROM (
    SELECT question.id,
           row_number() OVER (
               ORDER BY CASE WHEN $3::boolean THEN md5(question.id::text || $1::text) END,
                        question.display_order, question.id
           )::integer AS position
    FROM learning.quiz_questions question
    WHERE question.quiz_item_id = $2::uuid
    ORDER BY CASE WHEN $3::boolean THEN md5(question.id::text || $1::text) END,
             question.display_order, question.id
    LIMIT $4
) selected`, attemptID, access.QuizID, access.RandomizeQuestions, questionLimit)
	if err != nil {
		return QuizAttempt{}, fmt.Errorf("select quiz questions: %w", err)
	}
	if result.RowsAffected() == 0 {
		return QuizAttempt{}, ErrQuizCannotStart
	}

	if _, err := tx.Exec(ctx, `
INSERT INTO platform.outbox_events (aggregate_type, aggregate_id, event_type, payload, metadata)
VALUES ('quiz_attempt', $1::text, 'QuizAttemptStarted', jsonb_build_object(
    'account_public_id', $2::text, 'course_public_id', $3::text,
    'quiz_public_id', $4::text, 'attempt_public_id', $1::text,
    'attempt_number', $5::integer
), '{"contains_private_data":false}'::jsonb)`, attemptID, accountID, access.CourseID, access.QuizID, overview.AttemptsUsed+1); err != nil {
		return QuizAttempt{}, fmt.Errorf("record quiz start event: %w", err)
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO platform.audit_events (actor_public_id, action, resource_type, resource_public_id, changes, context)
VALUES ($1::uuid, 'learning.quiz.started', 'quiz_attempt', $2,
        jsonb_build_object('attempt_number', $3::integer),
        jsonb_build_object('course_public_id', $4::text, 'quiz_public_id', $5::text))`, accountID, attemptID, overview.AttemptsUsed+1, access.CourseID, access.QuizID); err != nil {
		return QuizAttempt{}, fmt.Errorf("audit quiz start: %w", err)
	}

	attempt, err := repository.loadQuizAttempt(ctx, tx, accountID, access, attemptID, locale)
	if err != nil {
		return QuizAttempt{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return QuizAttempt{}, err
	}
	return attempt, nil
}

func (repository *PostgresRepository) GetQuizAttempt(ctx context.Context, accountID, courseIdentifier, itemID, attemptID, locale string) (QuizAttempt, error) {
	access, err := repository.resolveQuizAccess(ctx, repository.pool, accountID, courseIdentifier, itemID, locale)
	if err != nil {
		return QuizAttempt{}, err
	}
	attempt, err := repository.loadQuizAttempt(ctx, repository.pool, accountID, access, attemptID, locale)
	if err != nil {
		return QuizAttempt{}, err
	}
	progress, err := repository.completionProgress(ctx, repository.pool, accountID, access.CourseID, access.QuizID, attempt.Attempt.Status == "passed")
	if err != nil {
		return QuizAttempt{}, err
	}
	progress.Certificates, err = repository.loadCertificatesForCourse(ctx, repository.pool, accountID, access.CourseID)
	if err != nil {
		return QuizAttempt{}, err
	}
	attempt.Progress = &progress
	return attempt, nil
}

func (repository *PostgresRepository) SubmitQuizAttempt(ctx context.Context, accountID, courseIdentifier, itemID, attemptID, locale string, submission QuizSubmission) (QuizAttempt, error) {
	// The advisory lock and row lock make submission atomic while allowing a
	// concurrent replay to observe the already committed result.
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return QuizAttempt{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1::text || ':' || $2::text, 0))`, accountID, itemID); err != nil {
		return QuizAttempt{}, fmt.Errorf("lock quiz submission: %w", err)
	}
	access, err := repository.resolveQuizAccess(ctx, tx, accountID, courseIdentifier, itemID, locale)
	if err != nil {
		return QuizAttempt{}, err
	}
	if !access.AccessValid {
		return QuizAttempt{}, ErrQuizAttemptExpired
	}

	var status string
	var expiresAt *time.Time
	err = tx.QueryRow(ctx, `
SELECT status, expires_at
FROM learning.quiz_attempts
WHERE id = $1::uuid AND account_id = $2::uuid AND quiz_item_id = $3::uuid
FOR UPDATE`, attemptID, accountID, access.QuizID).Scan(&status, &expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return QuizAttempt{}, ErrQuizAttemptNotFound
	}
	if err != nil {
		return QuizAttempt{}, fmt.Errorf("lock quiz attempt: %w", err)
	}
	if status != "in_progress" {
		if status == "expired" {
			return QuizAttempt{}, ErrQuizAttemptExpired
		}
		attempt, err := repository.loadQuizAttempt(ctx, tx, accountID, access, attemptID, locale)
		if err != nil {
			return QuizAttempt{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return QuizAttempt{}, err
		}
		return attempt, nil
	}
	if expiresAt != nil && !expiresAt.After(time.Now()) {
		if _, err := tx.Exec(ctx, `UPDATE learning.quiz_attempts SET status = 'expired', completed_at = CURRENT_TIMESTAMP WHERE id = $1::uuid`, attemptID); err != nil {
			return QuizAttempt{}, fmt.Errorf("expire quiz attempt: %w", err)
		}
		if err := tx.Commit(ctx); err != nil {
			return QuizAttempt{}, err
		}
		return QuizAttempt{}, ErrQuizAttemptExpired
	}

	questionRows, err := tx.Query(ctx, `
SELECT question.id::text, question.question_type, question.grade::float8,
       question.negative_grade::float8
FROM learning.quiz_attempt_questions selected
JOIN learning.quiz_questions question ON question.id = selected.question_id
WHERE selected.attempt_id = $1::uuid
ORDER BY selected.display_order`, attemptID)
	if err != nil {
		return QuizAttempt{}, fmt.Errorf("load submitted quiz questions: %w", err)
	}
	type definition struct {
		kind            string
		grade, negative float64
	}
	definitions := make(map[string]definition)
	for questionRows.Next() {
		var id string
		var value definition
		if err := questionRows.Scan(&id, &value.kind, &value.grade, &value.negative); err != nil {
			questionRows.Close()
			return QuizAttempt{}, fmt.Errorf("scan submitted quiz question: %w", err)
		}
		definitions[id] = value
	}
	if err := questionRows.Err(); err != nil {
		questionRows.Close()
		return QuizAttempt{}, err
	}
	questionRows.Close()
	if len(definitions) == 0 {
		return QuizAttempt{}, ErrQuizSubmissionInvalid
	}

	answerRows, err := tx.Query(ctx, `
SELECT answer.id::text, answer.question_id::text, answer.is_correct
FROM learning.quiz_attempt_questions selected
JOIN learning.quiz_answers answer ON answer.question_id = selected.question_id
WHERE selected.attempt_id = $1::uuid`, attemptID)
	if err != nil {
		return QuizAttempt{}, fmt.Errorf("load quiz answer definitions: %w", err)
	}
	answerDefinitions := make(map[string]quizAnswerDefinition)
	for answerRows.Next() {
		var id string
		var value quizAnswerDefinition
		if err := answerRows.Scan(&id, &value.QuestionID, &value.Correct); err != nil {
			answerRows.Close()
			return QuizAttempt{}, fmt.Errorf("scan quiz answer definition: %w", err)
		}
		answerDefinitions[id] = value
	}
	if err := answerRows.Err(); err != nil {
		answerRows.Close()
		return QuizAttempt{}, err
	}
	answerRows.Close()

	provided := make(map[string]QuizAnswerInput, len(submission.Answers))
	for _, answer := range submission.Answers {
		if _, exists := definitions[answer.QuestionPublicID]; !exists {
			return QuizAttempt{}, ErrQuizSubmissionInvalid
		}
		if _, duplicate := provided[answer.QuestionPublicID]; duplicate {
			return QuizAttempt{}, ErrQuizSubmissionInvalid
		}
		provided[answer.QuestionPublicID] = answer
	}

	answerData := make([][]any, 0, len(provided))
	totalGrade := 0.0
	waitingReview := false
	for questionID, question := range definitions {
		answer, answered := provided[questionID]
		if question.kind == "descriptive" {
			if answered && strings.TrimSpace(answer.WrittenAnswer) != "" && answer.AnswerPublicID == "" {
				waitingReview = true
				answerData = append(answerData, []any{attemptID, questionID, nil, strings.TrimSpace(answer.WrittenAnswer), nil, nil, question.grade, question.negative, nil, time.Now()})
			} else if answered && (answer.AnswerPublicID != "" || strings.TrimSpace(answer.WrittenAnswer) != "") {
				return QuizAttempt{}, ErrQuizSubmissionInvalid
			} else {
				// An omitted descriptive answer is a reviewed zero, not a review
				// request that can keep the whole attempt waiting forever.
				answerData = append(answerData, []any{attemptID, questionID, nil, "", false, 0.0, question.grade, question.negative, time.Now(), time.Now()})
			}
			continue
		}
		if !answered || answer.AnswerPublicID == "" {
			if answered && strings.TrimSpace(answer.WrittenAnswer) != "" {
				return QuizAttempt{}, ErrQuizSubmissionInvalid
			}
			continue
		}
		if strings.TrimSpace(answer.WrittenAnswer) != "" {
			return QuizAttempt{}, ErrQuizSubmissionInvalid
		}
		selected, exists := answerDefinitions[answer.AnswerPublicID]
		if !exists || selected.QuestionID != questionID {
			return QuizAttempt{}, ErrQuizSubmissionInvalid
		}
		awarded := 0.0
		if selected.Correct {
			awarded = question.grade
			totalGrade += question.grade
		} else if question.negative > 0 {
			awarded = -question.negative
			totalGrade -= question.negative
		}
		answerData = append(answerData, []any{attemptID, questionID, answer.AnswerPublicID, nil, selected.Correct, awarded, question.grade, question.negative, time.Now(), time.Now()})
	}

	if len(answerData) > 0 {
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{"learning", "quiz_attempt_answers"}, []string{
			"attempt_id", "question_id", "selected_answer_id", "written_answer", "is_correct",
			"awarded_grade", "max_grade", "negative_grade", "reviewed_at", "created_at",
		}, pgx.CopyFromRows(answerData)); err != nil {
			return QuizAttempt{}, fmt.Errorf("store quiz answers: %w", err)
		}
	}

	resultStatus := "failed"
	if waitingReview {
		resultStatus = "waiting"
	} else if totalGrade >= access.PassMark {
		resultStatus = "passed"
	}
	resultPayload, err := json.Marshal(submission)
	if err != nil {
		return QuizAttempt{}, fmt.Errorf("encode quiz submission: %w", err)
	}
	if _, err := tx.Exec(ctx, `
UPDATE learning.quiz_attempts
SET status = $2, user_grade = $3, result_payload = $4::jsonb,
    submitted_at = CURRENT_TIMESTAMP, completed_at = CURRENT_TIMESTAMP
WHERE id = $1::uuid`, attemptID, resultStatus, totalGrade, resultPayload); err != nil {
		return QuizAttempt{}, fmt.Errorf("complete quiz attempt: %w", err)
	}

	if resultStatus == "passed" {
		if _, err := tx.Exec(ctx, `
INSERT INTO learning.item_completions (account_id, chapter_item_id, source_kind, completed_at)
VALUES ($1::uuid, $2::uuid, 'quiz_passed', CURRENT_TIMESTAMP)
ON CONFLICT (account_id, chapter_item_id) DO NOTHING`, accountID, access.QuizID); err != nil {
			return QuizAttempt{}, fmt.Errorf("complete passed quiz item: %w", err)
		}
	}

	eventType := "QuizAttemptSubmitted"
	if resultStatus == "passed" {
		eventType = "QuizPassed"
	} else if resultStatus == "waiting" {
		eventType = "QuizReviewRequested"
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO platform.outbox_events (aggregate_type, aggregate_id, event_type, payload, metadata)
VALUES ('quiz_attempt', $1::text, $2::text, jsonb_build_object(
    'account_public_id', $3::text, 'course_public_id', $4::text,
    'quiz_public_id', $5::text, 'attempt_public_id', $1::text,
    'status', $6::text, 'grade', $7::numeric
), '{"contains_private_data":false}'::jsonb)`, attemptID, eventType, accountID, access.CourseID, access.QuizID, resultStatus, totalGrade); err != nil {
		return QuizAttempt{}, fmt.Errorf("record quiz result event: %w", err)
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO platform.audit_events (actor_public_id, action, resource_type, resource_public_id, changes, context)
VALUES ($1::uuid, 'learning.quiz.submitted', 'quiz_attempt', $2,
        jsonb_build_object('status', $3::text, 'grade', $4::numeric),
        jsonb_build_object('course_public_id', $5::text, 'quiz_public_id', $6::text))`, accountID, attemptID, resultStatus, totalGrade, access.CourseID, access.QuizID); err != nil {
		return QuizAttempt{}, fmt.Errorf("audit quiz submission: %w", err)
	}

	attempt, err := repository.loadQuizAttempt(ctx, tx, accountID, access, attemptID, locale)
	if err != nil {
		return QuizAttempt{}, err
	}
	progress, err := repository.completionProgress(ctx, tx, accountID, access.CourseID, access.QuizID, resultStatus == "passed")
	if err != nil {
		return QuizAttempt{}, err
	}
	if resultStatus == "passed" {
		if _, err := repository.ensureQuizCertificate(ctx, tx, accountID, access.QuizID, attemptID); err != nil {
			return QuizAttempt{}, err
		}
	}
	if progress.Progress >= 100 {
		if _, err := repository.ensureCourseCertificate(ctx, tx, accountID, access.CourseID); err != nil {
			return QuizAttempt{}, err
		}
	}
	progress.Certificates, err = repository.loadCertificatesForCourse(ctx, tx, accountID, access.CourseID)
	if err != nil {
		return QuizAttempt{}, err
	}
	attempt.Progress = &progress
	if err := tx.Commit(ctx); err != nil {
		return QuizAttempt{}, err
	}
	return attempt, nil
}

func (repository *PostgresRepository) resolveQuizAccess(ctx context.Context, query quizQuerier, accountID, courseIdentifier, itemID, locale string) (quizAccess, error) {
	var access quizAccess
	err := query.QueryRow(ctx, `
SELECT course.id::text, course.slug, quiz.chapter_item_id::text,
       COALESCE(translation.title, ''), COALESCE(translation.description, ''),
       quiz.time_limit_minutes, quiz.attempt_limit, quiz.pass_mark::float8,
       quiz.total_mark::float8, quiz.expiry_days, quiz.randomize_questions,
       quiz.display_question_count, quiz.display_limited_questions,
       (SELECT count(*)::int FROM learning.quiz_questions question WHERE question.quiz_item_id = quiz.chapter_item_id),
       (quiz.expiry_days IS NULL OR
        date_trunc('day', enrollment.access_granted_at) + interval '1 day' + make_interval(days => quiz.expiry_days) > CURRENT_TIMESTAMP)
FROM learning.courses course
JOIN learning.chapters chapter ON chapter.course_id = course.id AND chapter.status = 'active'
JOIN learning.chapter_items item ON item.chapter_id = chapter.id AND item.item_type = 'quiz'
JOIN learning.quizzes quiz ON quiz.chapter_item_id = item.id AND quiz.status = 'active'
JOIN LATERAL (
    SELECT access_granted_at
    FROM learning.enrollments value
    WHERE value.course_id = course.id AND value.account_id = $1::uuid
      AND value.status IN ('active', 'completed') AND value.revoked_at IS NULL
      AND (value.access_expires_at IS NULL OR value.access_expires_at > CURRENT_TIMESTAMP)
    ORDER BY value.access_granted_at DESC, value.id DESC LIMIT 1
) enrollment ON true
LEFT JOIN LATERAL (`+localizedTranslationSQL("learning.quiz_translations", "chapter_item_id", "quiz.chapter_item_id", "$4", "title, description")+`) translation ON true
WHERE course.deleted_at IS NULL AND course.status = 'active'
  AND (course.id::text = $2 OR course.slug = $2)
  AND item.id = $3::uuid
LIMIT 1`, accountID, strings.TrimSpace(courseIdentifier), strings.TrimSpace(itemID), normalizeLocale(locale)).Scan(
		&access.CourseID, &access.CourseSlug, &access.QuizID, &access.Title, &access.Description,
		&access.TimeLimitMinutes, &access.AttemptLimit, &access.PassMark, &access.TotalMark,
		&access.ExpiryDays, &access.RandomizeQuestions, &access.DisplayQuestionCount,
		&access.DisplayLimitedQuestions, &access.QuestionCount, &access.AccessValid,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return quizAccess{}, ErrAccessDenied
	}
	if err != nil {
		return quizAccess{}, fmt.Errorf("resolve quiz access: %w", err)
	}
	return access, nil
}

func (repository *PostgresRepository) quizOverview(ctx context.Context, query quizQuerier, accountID string, access quizAccess) (QuizOverview, error) {
	overview := QuizOverview{
		QuizPublicID: access.QuizID, CoursePublicID: access.CourseID, CourseSlug: access.CourseSlug,
		Title: access.Title, Description: access.Description, QuestionCount: access.QuestionCount,
		TimeLimitMinutes: access.TimeLimitMinutes, AttemptLimit: access.AttemptLimit,
		PassMark: access.PassMark, TotalMark: access.TotalMark, AccessExpired: !access.AccessValid,
	}
	if access.DisplayLimitedQuestions && access.DisplayQuestionCount != nil && *access.DisplayQuestionCount > 0 && *access.DisplayQuestionCount < overview.QuestionCount {
		overview.QuestionCount = *access.DisplayQuestionCount
	}
	if err := query.QueryRow(ctx, `
SELECT count(*)::int, COALESCE(bool_or(status = 'passed'), false),
       COALESCE(max(id::text) FILTER (
           WHERE status = 'in_progress' AND (expires_at IS NULL OR expires_at > CURRENT_TIMESTAMP)
       ), '')
FROM learning.quiz_attempts
WHERE account_id = $1::uuid AND quiz_item_id = $2::uuid`, accountID, access.QuizID).Scan(
		&overview.AttemptsUsed, &overview.Passed, &overview.ActiveAttemptID,
	); err != nil {
		return QuizOverview{}, fmt.Errorf("summarize quiz attempts: %w", err)
	}

	var latest QuizAttemptSummary
	err := query.QueryRow(ctx, `
SELECT id::text, attempt_number,
       CASE WHEN status = 'in_progress' AND expires_at IS NOT NULL AND expires_at <= CURRENT_TIMESTAMP
            THEN 'expired' ELSE status END,
       user_grade::float8, started_at, expires_at, submitted_at
FROM learning.quiz_attempts
WHERE account_id = $1::uuid AND quiz_item_id = $2::uuid
ORDER BY started_at DESC, id DESC LIMIT 1`, accountID, access.QuizID).Scan(
		&latest.PublicID, &latest.AttemptNumber, &latest.Status, &latest.Grade,
		&latest.StartedAt, &latest.ExpiresAt, &latest.SubmittedAt,
	)
	if err == nil {
		overview.LatestAttempt = &latest
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return QuizOverview{}, fmt.Errorf("load latest quiz attempt: %w", err)
	}
	if access.AttemptLimit != nil {
		remaining := *access.AttemptLimit - overview.AttemptsUsed
		if remaining < 0 {
			remaining = 0
		}
		overview.AttemptsRemaining = &remaining
	}
	limitAvailable := access.AttemptLimit == nil || overview.AttemptsUsed < *access.AttemptLimit
	overview.CanStart = access.AccessValid && !overview.Passed && (overview.ActiveAttemptID != "" || limitAvailable) && overview.QuestionCount > 0
	return overview, nil
}

func (repository *PostgresRepository) loadQuizAttempt(ctx context.Context, query quizQuerier, accountID string, access quizAccess, attemptID, locale string) (QuizAttempt, error) {
	attempt := QuizAttempt{Questions: make([]QuizQuestion, 0)}
	err := query.QueryRow(ctx, `
SELECT id::text, attempt_number,
       CASE WHEN status = 'in_progress' AND expires_at IS NOT NULL AND expires_at <= CURRENT_TIMESTAMP
            THEN 'expired' ELSE status END,
       user_grade::float8, started_at, expires_at, submitted_at
FROM learning.quiz_attempts
WHERE id = $1::uuid AND account_id = $2::uuid AND quiz_item_id = $3::uuid`, attemptID, accountID, access.QuizID).Scan(
		&attempt.Attempt.PublicID, &attempt.Attempt.AttemptNumber, &attempt.Attempt.Status,
		&attempt.Attempt.Grade, &attempt.Attempt.StartedAt, &attempt.Attempt.ExpiresAt,
		&attempt.Attempt.SubmittedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return QuizAttempt{}, ErrQuizAttemptNotFound
	}
	if err != nil {
		return QuizAttempt{}, fmt.Errorf("load quiz attempt: %w", err)
	}
	overview, err := repository.quizOverview(ctx, query, accountID, access)
	if err != nil {
		return QuizAttempt{}, err
	}
	attempt.Quiz = overview
	if attempt.Attempt.Status == "in_progress" && attempt.Attempt.ExpiresAt != nil {
		seconds := int(time.Until(*attempt.Attempt.ExpiresAt).Seconds())
		if seconds < 0 {
			seconds = 0
		}
		attempt.SecondsRemaining = &seconds
	}

	rows, err := query.Query(ctx, `
SELECT selected.question_id::text, question.question_type,
       COALESCE(question_translation.title, ''), question.grade::float8,
       COALESCE(question.image, ''), COALESCE(question.video, ''), selected.display_order,
       answer.id::text, COALESCE(answer_translation.title, ''), COALESCE(answer.image, ''),
       result.selected_answer_id::text, result.written_answer, result.is_correct,
       result.awarded_grade::float8, COALESCE(result.review_feedback, ''),
       CASE WHEN attempt.status <> 'in_progress' THEN question_translation.correct_text ELSE NULL END
FROM learning.quiz_attempt_questions selected
JOIN learning.quiz_attempts attempt ON attempt.id = selected.attempt_id
JOIN learning.quiz_questions question ON question.id = selected.question_id
LEFT JOIN LATERAL (`+localizedTranslationSQL("learning.quiz_question_translations", "question_id", "question.id", "$3", "title, correct_text")+`) question_translation ON true
LEFT JOIN learning.quiz_answers answer ON answer.question_id = question.id
LEFT JOIN LATERAL (`+localizedTranslationSQL("learning.quiz_answer_translations", "answer_id", "answer.id", "$3", "title")+`) answer_translation ON answer.id IS NOT NULL
LEFT JOIN learning.quiz_attempt_answers result
       ON result.attempt_id = selected.attempt_id AND result.question_id = question.id
WHERE selected.attempt_id = $1::uuid AND attempt.account_id = $2::uuid
ORDER BY selected.display_order, answer.created_at, answer.id`, attemptID, accountID, normalizeLocale(locale))
	if err != nil {
		return QuizAttempt{}, fmt.Errorf("load quiz attempt questions: %w", err)
	}
	defer rows.Close()
	questionIndex := make(map[string]int)
	for rows.Next() {
		var question QuizQuestion
		var answerID, answerTitle, answerImage *string
		var selectedAnswerID, writtenAnswer, correctText *string
		var feedback string
		var correct *bool
		var awarded *float64
		if err := rows.Scan(
			&question.PublicID, &question.Type, &question.Title, &question.Grade,
			&question.Image, &question.Video, &question.DisplayOrder,
			&answerID, &answerTitle, &answerImage, &selectedAnswerID, &writtenAnswer,
			&correct, &awarded, &feedback, &correctText,
		); err != nil {
			return QuizAttempt{}, fmt.Errorf("scan quiz attempt question: %w", err)
		}
		index, exists := questionIndex[question.PublicID]
		if !exists {
			question.Answers = make([]QuizAnswerChoice, 0)
			if attempt.Attempt.Status != "in_progress" {
				question.Result = &QuizQuestionResult{Correct: correct, AwardedGrade: awarded}
				question.Result.Feedback = plainText(feedback)
				if selectedAnswerID != nil {
					question.Result.SelectedAnswerID = *selectedAnswerID
				}
				if writtenAnswer != nil {
					question.Result.WrittenAnswer = *writtenAnswer
				}
				if correctText != nil {
					question.Result.CorrectText = *correctText
				}
			}
			attempt.Questions = append(attempt.Questions, question)
			index = len(attempt.Questions) - 1
			questionIndex[question.PublicID] = index
		}
		if answerID != nil {
			choice := QuizAnswerChoice{PublicID: *answerID}
			if answerTitle != nil {
				choice.Title = *answerTitle
			}
			if answerImage != nil {
				choice.Image = *answerImage
			}
			attempt.Questions[index].Answers = append(attempt.Questions[index].Answers, choice)
		}
	}
	if err := rows.Err(); err != nil {
		return QuizAttempt{}, err
	}
	return attempt, nil
}

func (repository *PostgresRepository) completionProgress(ctx context.Context, query quizQuerier, accountID, courseID, itemID string, completed bool) (CompletionResult, error) {
	result := CompletionResult{ItemPublicID: itemID, Completed: completed}
	if err := query.QueryRow(ctx, `
SELECT count(item.id)::int, count(completion.id)::int
FROM learning.chapters chapter
JOIN learning.chapter_items item ON item.chapter_id = chapter.id
LEFT JOIN learning.item_completions completion
       ON completion.chapter_item_id = item.id AND completion.account_id = $1::uuid
WHERE chapter.course_id = $2::uuid AND chapter.status = 'active'`, accountID, courseID).Scan(&result.TotalItems, &result.CompletedItems); err != nil {
		return CompletionResult{}, fmt.Errorf("calculate quiz progress: %w", err)
	}
	result.Progress = progressPercent(result.CompletedItems, result.TotalItems)
	return result, nil
}
