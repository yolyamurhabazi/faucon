package learning

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

func (repository *PostgresRepository) ListQuizReviews(ctx context.Context, reviewerID string, query QuizReviewQuery) (QuizReviewPage, error) {
	query.Status = strings.TrimSpace(query.Status)
	query.Search = strings.TrimSpace(query.Search)
	query.Locale = normalizeLocale(query.Locale)
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PerPage < 1 {
		query.PerPage = defaultPageSize
	}
	if query.PerPage > maximumPageSize {
		query.PerPage = maximumPageSize
	}
	offset := (query.Page - 1) * query.PerPage
	rows, err := repository.pool.Query(ctx, `
SELECT attempt.id::text, quiz.chapter_item_id::text, course.id::text, course.slug,
       COALESCE(course_translation.title, ''), COALESCE(quiz_translation.title, ''),
       learner.id::text, learner.display_name, attempt.status, attempt.user_grade::float8,
       count(answer.question_id) FILTER (WHERE answer.reviewed_at IS NULL)::int,
       attempt.submitted_at, max(answer.reviewed_at), count(*) OVER()::int
FROM learning.quiz_attempts attempt
JOIN learning.quizzes quiz
  ON quiz.chapter_item_id = attempt.quiz_item_id
 AND quiz.creator_id = $1::uuid AND quiz.status = 'active'
JOIN learning.chapter_items item ON item.id = quiz.chapter_item_id AND item.item_type = 'quiz'
JOIN learning.chapters chapter ON chapter.id = item.chapter_id
JOIN learning.courses course ON course.id = chapter.course_id AND course.deleted_at IS NULL
JOIN identity.accounts learner ON learner.id = attempt.account_id AND learner.deleted_at IS NULL
JOIN learning.quiz_attempt_answers answer
  ON answer.attempt_id = attempt.id AND NULLIF(btrim(answer.written_answer), '') IS NOT NULL
JOIN learning.quiz_questions question
  ON question.id = answer.question_id AND question.question_type = 'descriptive'
LEFT JOIN LATERAL (`+localizedCourseTranslationSQL("course.id", "$4")+`) course_translation ON true
LEFT JOIN LATERAL (`+localizedTranslationSQL("learning.quiz_translations", "chapter_item_id", "quiz.chapter_item_id", "$4", "title")+`) quiz_translation ON true
WHERE ($2::text = '' OR attempt.status = $2::text)
  AND ($3::text = '' OR strpos(lower(
      learner.display_name || ' ' || COALESCE(course_translation.title, '') || ' ' ||
      COALESCE(quiz_translation.title, '')
  ), lower($3::text)) > 0)
GROUP BY attempt.id, quiz.chapter_item_id, course.id,
         course_translation.title, quiz_translation.title, learner.id
ORDER BY CASE WHEN attempt.status = 'waiting' THEN 0 ELSE 1 END,
         attempt.submitted_at DESC, attempt.id DESC
LIMIT $5 OFFSET $6`, reviewerID, query.Status, query.Search, query.Locale, query.PerPage, offset)
	if err != nil {
		return QuizReviewPage{}, fmt.Errorf("list quiz reviews: %w", err)
	}
	defer rows.Close()
	items := make([]QuizReviewItem, 0, query.PerPage)
	total := 0
	for rows.Next() {
		var item QuizReviewItem
		if err := rows.Scan(
			&item.AttemptPublicID, &item.QuizPublicID, &item.CoursePublicID,
			&item.CourseSlug, &item.CourseTitle, &item.QuizTitle,
			&item.LearnerPublicID, &item.LearnerName, &item.Status, &item.Grade,
			&item.PendingAnswers, &item.SubmittedAt, &item.ReviewedAt, &total,
		); err != nil {
			return QuizReviewPage{}, fmt.Errorf("scan quiz review: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return QuizReviewPage{}, err
	}
	lastPage := 1
	if total > 0 {
		lastPage = (total + query.PerPage - 1) / query.PerPage
	}
	return QuizReviewPage{Items: items, Page: PageMetadata{
		CurrentPage: query.Page, LastPage: lastPage, PerPage: query.PerPage, Total: total,
	}}, nil
}

func (repository *PostgresRepository) GetQuizReview(ctx context.Context, reviewerID, itemID, attemptID, locale string) (QuizReviewDetail, error) {
	return repository.loadQuizReview(ctx, repository.pool, reviewerID, itemID, attemptID, locale)
}

func (repository *PostgresRepository) GradeQuizAnswer(
	ctx context.Context,
	reviewerID, itemID, attemptID, questionID, locale, requestID string,
	grade QuizAnswerGrade,
) (QuizReviewDetail, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return QuizReviewDetail{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1::text || ':' || $2::text, 0))`, attemptID, questionID); err != nil {
		return QuizReviewDetail{}, fmt.Errorf("lock quiz review: %w", err)
	}

	var learnerID, courseID, currentStatus string
	var maximumGrade, passMark float64
	var persistedGrade *float64
	var persistedFeedback *string
	var lastRequestID *string
	err = tx.QueryRow(ctx, `
SELECT attempt.account_id::text, course.id::text, attempt.status,
       question.grade::float8, quiz.pass_mark::float8,
       answer.awarded_grade::float8, answer.review_feedback,
       answer.last_review_request_id::text
FROM learning.quiz_attempt_answers answer
JOIN learning.quiz_attempts attempt ON attempt.id = answer.attempt_id
JOIN learning.quiz_questions question
  ON question.id = answer.question_id AND question.question_type = 'descriptive'
JOIN learning.quizzes quiz
  ON quiz.chapter_item_id = attempt.quiz_item_id
 AND quiz.creator_id = $1::uuid AND quiz.status = 'active'
JOIN learning.chapter_items item ON item.id = quiz.chapter_item_id AND item.item_type = 'quiz'
JOIN learning.chapters chapter ON chapter.id = item.chapter_id
JOIN learning.courses course ON course.id = chapter.course_id AND course.deleted_at IS NULL
WHERE attempt.id = $2::uuid AND quiz.chapter_item_id = $3::uuid
  AND question.id = $4::uuid AND NULLIF(btrim(answer.written_answer), '') IS NOT NULL
FOR UPDATE OF attempt, answer`, reviewerID, attemptID, itemID, questionID).Scan(
		&learnerID, &courseID, &currentStatus, &maximumGrade, &passMark,
		&persistedGrade, &persistedFeedback, &lastRequestID,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return QuizReviewDetail{}, ErrQuizReviewNotFound
	}
	if err != nil {
		return QuizReviewDetail{}, fmt.Errorf("resolve quiz answer review: %w", err)
	}
	feedback := strings.TrimSpace(grade.Feedback)
	if lastRequestID != nil && *lastRequestID == requestID {
		storedFeedback := ""
		if persistedFeedback != nil {
			storedFeedback = *persistedFeedback
		}
		if persistedGrade == nil || *persistedGrade != grade.Grade || storedFeedback != feedback {
			return QuizReviewDetail{}, ErrQuizReviewIdempotency
		}
		detail, err := repository.loadQuizReview(ctx, tx, reviewerID, itemID, attemptID, locale)
		if err != nil {
			return QuizReviewDetail{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return QuizReviewDetail{}, err
		}
		return detail, nil
	}
	if currentStatus != "waiting" && currentStatus != "passed" && currentStatus != "failed" {
		return QuizReviewDetail{}, ErrQuizReviewNotFound
	}
	if grade.Grade < 0 || grade.Grade > maximumGrade {
		return QuizReviewDetail{}, ErrQuizReviewGrade
	}
	if _, err := tx.Exec(ctx, `
UPDATE learning.quiz_attempt_answers
SET awarded_grade = $2, is_correct = ($2::numeric >= max_grade),
    reviewed_at = CURRENT_TIMESTAMP, reviewed_by = $3::uuid,
    review_feedback = NULLIF($4::text, ''), last_review_request_id = $5::uuid,
    updated_at = CURRENT_TIMESTAMP
WHERE attempt_id = $1::uuid AND question_id = $6::uuid`,
		attemptID, grade.Grade, reviewerID, feedback, requestID, questionID,
	); err != nil {
		return QuizReviewDetail{}, fmt.Errorf("grade descriptive answer: %w", err)
	}

	var totalGrade float64
	var pending int
	if err := tx.QueryRow(ctx, `
SELECT COALESCE(sum(COALESCE(answer.awarded_grade, 0)), 0)::float8,
       count(*) FILTER (
           WHERE question.question_type = 'descriptive'
             AND NULLIF(btrim(answer.written_answer), '') IS NOT NULL AND answer.reviewed_at IS NULL
       )::int
FROM learning.quiz_attempt_questions selected
JOIN learning.quiz_questions question ON question.id = selected.question_id
LEFT JOIN learning.quiz_attempt_answers answer
  ON answer.attempt_id = selected.attempt_id AND answer.question_id = selected.question_id
WHERE selected.attempt_id = $1::uuid`, attemptID).Scan(&totalGrade, &pending); err != nil {
		return QuizReviewDetail{}, fmt.Errorf("recalculate quiz review: %w", err)
	}
	status := "waiting"
	if pending == 0 {
		status = "failed"
		if totalGrade >= passMark {
			status = "passed"
		}
	}
	if _, err := tx.Exec(ctx, `
UPDATE learning.quiz_attempts
SET status = $2, user_grade = $3, completed_at = CURRENT_TIMESTAMP
WHERE id = $1::uuid`, attemptID, status, totalGrade); err != nil {
		return QuizReviewDetail{}, fmt.Errorf("finalize quiz review: %w", err)
	}
	if status == "passed" {
		if _, err := tx.Exec(ctx, `
INSERT INTO learning.item_completions (account_id, chapter_item_id, source_kind, completed_at)
VALUES ($1::uuid, $2::uuid, 'quiz_passed', CURRENT_TIMESTAMP)
ON CONFLICT (account_id, chapter_item_id) DO NOTHING`, learnerID, itemID); err != nil {
			return QuizReviewDetail{}, fmt.Errorf("complete reviewed quiz: %w", err)
		}
	} else if status == "failed" {
		if _, err := tx.Exec(ctx, `
DELETE FROM learning.item_completions
WHERE account_id = $1::uuid AND chapter_item_id = $2::uuid AND source_kind = 'quiz_passed'`, learnerID, itemID); err != nil {
			return QuizReviewDetail{}, fmt.Errorf("revoke reviewed quiz completion: %w", err)
		}
	}
	eventType := "QuizAnswerReviewed"
	if status == "passed" {
		eventType = "QuizPassed"
	} else if status == "failed" {
		eventType = "QuizFailed"
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO platform.outbox_events (aggregate_type, aggregate_id, event_type, payload, metadata)
VALUES ('quiz_attempt', $1::text, $2::text, jsonb_build_object(
    'account_public_id', $3::text, 'course_public_id', $4::text,
    'quiz_public_id', $5::text, 'attempt_public_id', $1::text,
    'question_public_id', $6::text, 'status', $7::text, 'grade', $8::numeric
), '{"contains_private_data":false}'::jsonb)`, attemptID, eventType, learnerID, courseID, itemID, questionID, status, totalGrade); err != nil {
		return QuizReviewDetail{}, fmt.Errorf("record quiz review event: %w", err)
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO platform.audit_events (actor_public_id, action, resource_type, resource_public_id, changes, context)
VALUES ($1::uuid, 'learning.quiz.answer_reviewed', 'quiz_attempt', $2,
        jsonb_build_object('question_public_id', $3::text, 'awarded_grade', $4::numeric,
                           'status', $5::text, 'total_grade', $6::numeric),
        jsonb_build_object('course_public_id', $7::text, 'quiz_public_id', $8::text,
                           'learner_public_id', $9::text))`,
		reviewerID, attemptID, questionID, grade.Grade, status, totalGrade, courseID, itemID, learnerID,
	); err != nil {
		return QuizReviewDetail{}, fmt.Errorf("audit quiz review: %w", err)
	}
	if status == "passed" {
		if _, err := repository.ensureQuizCertificate(ctx, tx, learnerID, itemID, attemptID); err != nil {
			return QuizReviewDetail{}, err
		}
		progress, err := repository.completionProgress(ctx, tx, learnerID, courseID, itemID, true)
		if err != nil {
			return QuizReviewDetail{}, err
		}
		if progress.Progress >= 100 {
			if _, err := repository.ensureCourseCertificate(ctx, tx, learnerID, courseID); err != nil {
				return QuizReviewDetail{}, err
			}
		}
	}
	detail, err := repository.loadQuizReview(ctx, tx, reviewerID, itemID, attemptID, locale)
	if err != nil {
		return QuizReviewDetail{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return QuizReviewDetail{}, err
	}
	return detail, nil
}

func (repository *PostgresRepository) loadQuizReview(
	ctx context.Context,
	query quizQuerier,
	reviewerID, itemID, attemptID, locale string,
) (QuizReviewDetail, error) {
	var detail QuizReviewDetail
	err := query.QueryRow(ctx, `
SELECT attempt.id::text, quiz.chapter_item_id::text, course.id::text, course.slug,
       COALESCE(course_translation.title, ''), COALESCE(quiz_translation.title, ''),
       learner.id::text, learner.display_name, attempt.status, attempt.user_grade::float8,
       count(answer.question_id) FILTER (WHERE answer.reviewed_at IS NULL)::int,
       attempt.submitted_at, max(answer.reviewed_at), quiz.pass_mark::float8,
       quiz.total_mark::float8
FROM learning.quiz_attempts attempt
JOIN learning.quizzes quiz
  ON quiz.chapter_item_id = attempt.quiz_item_id
 AND quiz.creator_id = $1::uuid AND quiz.status = 'active'
JOIN learning.chapter_items item ON item.id = quiz.chapter_item_id AND item.item_type = 'quiz'
JOIN learning.chapters chapter ON chapter.id = item.chapter_id
JOIN learning.courses course ON course.id = chapter.course_id AND course.deleted_at IS NULL
JOIN identity.accounts learner ON learner.id = attempt.account_id AND learner.deleted_at IS NULL
JOIN learning.quiz_attempt_answers answer
  ON answer.attempt_id = attempt.id AND NULLIF(btrim(answer.written_answer), '') IS NOT NULL
JOIN learning.quiz_questions question
  ON question.id = answer.question_id AND question.question_type = 'descriptive'
LEFT JOIN LATERAL (`+localizedCourseTranslationSQL("course.id", "$4")+`) course_translation ON true
LEFT JOIN LATERAL (`+localizedTranslationSQL("learning.quiz_translations", "chapter_item_id", "quiz.chapter_item_id", "$4", "title")+`) quiz_translation ON true
WHERE attempt.id = $2::uuid AND quiz.chapter_item_id = $3::uuid
GROUP BY attempt.id, quiz.chapter_item_id, course.id,
         course_translation.title, quiz_translation.title, learner.id`,
		reviewerID, attemptID, itemID, normalizeLocale(locale),
	).Scan(
		&detail.AttemptPublicID, &detail.QuizPublicID, &detail.CoursePublicID,
		&detail.CourseSlug, &detail.CourseTitle, &detail.QuizTitle,
		&detail.LearnerPublicID, &detail.LearnerName, &detail.Status, &detail.Grade,
		&detail.PendingAnswers, &detail.SubmittedAt, &detail.ReviewedAt,
		&detail.PassMark, &detail.TotalMark,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return QuizReviewDetail{}, ErrQuizReviewNotFound
	}
	if err != nil {
		return QuizReviewDetail{}, fmt.Errorf("load quiz review: %w", err)
	}
	rows, err := query.Query(ctx, `
SELECT question.id::text, COALESCE(translation.title, ''),
       COALESCE(answer.written_answer, ''), answer.max_grade::float8,
       answer.awarded_grade::float8, COALESCE(answer.review_feedback, ''),
       answer.reviewed_at
FROM learning.quiz_attempt_answers answer
JOIN learning.quiz_questions question
  ON question.id = answer.question_id AND question.question_type = 'descriptive'
LEFT JOIN LATERAL (`+localizedTranslationSQL("learning.quiz_question_translations", "question_id", "question.id", "$2", "title")+`) translation ON true
WHERE answer.attempt_id = $1::uuid AND NULLIF(btrim(answer.written_answer), '') IS NOT NULL
ORDER BY question.display_order, question.id`, attemptID, normalizeLocale(locale))
	if err != nil {
		return QuizReviewDetail{}, fmt.Errorf("load descriptive answers: %w", err)
	}
	defer rows.Close()
	detail.Questions = make([]QuizReviewQuestion, 0)
	for rows.Next() {
		var question QuizReviewQuestion
		if err := rows.Scan(
			&question.QuestionPublicID, &question.Title, &question.WrittenAnswer,
			&question.MaximumGrade, &question.AwardedGrade, &question.Feedback,
			&question.ReviewedAt,
		); err != nil {
			return QuizReviewDetail{}, fmt.Errorf("scan descriptive answer: %w", err)
		}
		question.Title = plainText(question.Title)
		question.WrittenAnswer = plainText(question.WrittenAnswer)
		question.Feedback = plainText(question.Feedback)
		detail.Questions = append(detail.Questions, question)
	}
	if err := rows.Err(); err != nil {
		return QuizReviewDetail{}, err
	}
	return detail, nil
}
