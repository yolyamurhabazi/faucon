package learning

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type CurriculumQuizAnswerInput struct {
	Title   string `json:"title"`
	Correct bool   `json:"correct"`
	Image   string `json:"image"`
}

type CurriculumQuizQuestionInput struct {
	Type          string                      `json:"type"`
	Title         string                      `json:"title"`
	CorrectText   string                      `json:"correct_text"`
	Grade         float64                     `json:"grade"`
	NegativeGrade float64                     `json:"negative_grade"`
	Image         string                      `json:"image"`
	Video         string                      `json:"video"`
	Answers       []CurriculumQuizAnswerInput `json:"answers"`
}

type CurriculumQuizQuestionReorderInput struct {
	QuestionID string `json:"question_id"`
	Direction  string `json:"direction"`
}

type CurriculumQuizQuestionAuthoringRepository interface {
	CreateCurriculumQuizQuestion(context.Context, CurriculumCommand, CurriculumQuizQuestionInput) (CurriculumMutation, error)
	UpdateCurriculumQuizQuestion(context.Context, CurriculumCommand, CurriculumQuizQuestionInput) (CurriculumMutation, error)
	ArchiveCurriculumQuizQuestion(context.Context, CurriculumCommand) (CurriculumMutation, error)
	ReorderCurriculumQuizQuestion(context.Context, CurriculumCommand, CurriculumQuizQuestionReorderInput) (CurriculumMutation, error)
}

func (repository *PostgresRepository) CreateCurriculumQuizQuestion(ctx context.Context, command CurriculumCommand, input CurriculumQuizQuestionInput) (CurriculumMutation, error) {
	return repository.mutateCurriculum(ctx, command, "quiz_question.create", input, httpCreated, func(tx pgx.Tx, courseID string) (string, string, string, error) {
		if err := ensureCurriculumQuizEditable(ctx, tx, command, courseID); err != nil {
			return "", "", "", err
		}
		questionID := uuid.NewString()
		var order int
		if err := tx.QueryRow(ctx, `SELECT COALESCE(max(display_order),0)+10 FROM learning.quiz_questions WHERE quiz_item_id=$1::uuid`, command.ResourceID).Scan(&order); err != nil {
			return "", "", "", err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO learning.quiz_questions(id,legacy_id,quiz_item_id,creator_id,question_type,grade,negative_grade,display_order,image,video,created_at,updated_at) VALUES($1::uuid,NULL,$2::uuid,$3::uuid,$4,$5,$6,$7,NULLIF($8,''),NULLIF($9,''),CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, questionID, command.ResourceID, command.ActorID, input.Type, input.Grade, input.NegativeGrade, order, input.Image, input.Video); err != nil {
			return "", "", "", err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO learning.quiz_question_translations(legacy_id,question_id,locale,title,correct_text) VALUES(NULL,$1::uuid,$2,$3,NULLIF($4,''))`, questionID, normalizeLocale(command.Locale), input.Title, input.CorrectText); err != nil {
			return "", "", "", err
		}
		if err := insertCurriculumQuizAnswers(ctx, tx, command.ActorID, questionID, command.Locale, input.Answers); err != nil {
			return "", "", "", err
		}
		if err := recalculateCurriculumQuizTotal(ctx, tx, command.ResourceID); err != nil {
			return "", "", "", err
		}
		return questionID, "learning_quiz_question", "active", nil
	})
}

func (repository *PostgresRepository) UpdateCurriculumQuizQuestion(ctx context.Context, command CurriculumCommand, input CurriculumQuizQuestionInput) (CurriculumMutation, error) {
	return repository.mutateCurriculum(ctx, command, "quiz_question.update", input, httpOK, func(tx pgx.Tx, courseID string) (string, string, string, error) {
		if err := ensureCurriculumQuizEditable(ctx, tx, command, courseID); err != nil {
			return "", "", "", err
		}
		result, err := tx.Exec(ctx, `UPDATE learning.quiz_questions SET question_type=$4,grade=$5,negative_grade=$6,image=NULLIF($7,''),video=NULLIF($8,''),updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid AND quiz_item_id=$2::uuid AND ($9 OR creator_id=$3::uuid)`, command.SubresourceID, command.ResourceID, command.ActorID, input.Type, input.Grade, input.NegativeGrade, input.Image, input.Video, command.CanManageAll)
		if err != nil || result.RowsAffected() != 1 {
			if err == nil {
				err = ErrCurriculumResourceNotFound
			}
			return "", "", "", err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO learning.quiz_question_translations(legacy_id,question_id,locale,title,correct_text) VALUES(NULL,$1::uuid,$2,$3,NULLIF($4,'')) ON CONFLICT(question_id,locale) DO UPDATE SET title=EXCLUDED.title,correct_text=EXCLUDED.correct_text`, command.SubresourceID, normalizeLocale(command.Locale), input.Title, input.CorrectText); err != nil {
			return "", "", "", err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM learning.quiz_answers WHERE question_id=$1::uuid`, command.SubresourceID); err != nil {
			return "", "", "", err
		}
		if err := insertCurriculumQuizAnswers(ctx, tx, command.ActorID, command.SubresourceID, command.Locale, input.Answers); err != nil {
			return "", "", "", err
		}
		if err := recalculateCurriculumQuizTotal(ctx, tx, command.ResourceID); err != nil {
			return "", "", "", err
		}
		return command.SubresourceID, "learning_quiz_question", "active", nil
	})
}

func (repository *PostgresRepository) ArchiveCurriculumQuizQuestion(ctx context.Context, command CurriculumCommand) (CurriculumMutation, error) {
	return repository.mutateCurriculum(ctx, command, "quiz_question.archive", struct{}{}, httpOK, func(tx pgx.Tx, courseID string) (string, string, string, error) {
		if err := ensureCurriculumQuizEditable(ctx, tx, command, courseID); err != nil {
			return "", "", "", err
		}
		result, err := tx.Exec(ctx, `DELETE FROM learning.quiz_questions WHERE id=$1::uuid AND quiz_item_id=$2::uuid AND ($4 OR creator_id=$3::uuid)`, command.SubresourceID, command.ResourceID, command.ActorID, command.CanManageAll)
		if err != nil || result.RowsAffected() != 1 {
			if err == nil {
				err = ErrCurriculumResourceNotFound
			}
			return "", "", "", err
		}
		if err := recalculateCurriculumQuizTotal(ctx, tx, command.ResourceID); err != nil {
			return "", "", "", err
		}
		return command.SubresourceID, "learning_quiz_question", "archived", nil
	})
}

func (repository *PostgresRepository) ReorderCurriculumQuizQuestion(ctx context.Context, command CurriculumCommand, input CurriculumQuizQuestionReorderInput) (CurriculumMutation, error) {
	return repository.mutateCurriculum(ctx, command, "quiz_question.reorder", input, httpOK, func(tx pgx.Tx, courseID string) (string, string, string, error) {
		if err := ensureCurriculumQuizEditable(ctx, tx, command, courseID); err != nil {
			return "", "", "", err
		}
		rows, err := tx.Query(ctx, `SELECT id::text FROM learning.quiz_questions WHERE quiz_item_id=$1::uuid ORDER BY display_order,id FOR UPDATE`, command.ResourceID)
		if err != nil {
			return "", "", "", err
		}
		defer rows.Close()
		ids := make([]string, 0)
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				return "", "", "", err
			}
			ids = append(ids, id)
		}
		if err := rows.Err(); err != nil {
			return "", "", "", err
		}
		index := -1
		for position, id := range ids {
			if id == input.QuestionID {
				index = position
				break
			}
		}
		if index < 0 {
			return "", "", "", ErrCurriculumResourceNotFound
		}
		target := index - 1
		if input.Direction == "down" {
			target = index + 1
		}
		if target >= 0 && target < len(ids) {
			ids[index], ids[target] = ids[target], ids[index]
		}
		for position, id := range ids {
			if _, err := tx.Exec(ctx, `UPDATE learning.quiz_questions SET display_order=$2 WHERE id=$1::uuid`, id, (position+1)*10); err != nil {
				return "", "", "", err
			}
		}
		return input.QuestionID, "learning_quiz_question", "active", nil
	})
}

func ensureCurriculumQuizEditable(ctx context.Context, tx pgx.Tx, command CurriculumCommand, courseID string) error {
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM learning.quizzes quiz JOIN learning.chapter_items item ON item.id=quiz.chapter_item_id JOIN learning.chapters chapter ON chapter.id=item.chapter_id WHERE quiz.chapter_item_id=$1::uuid AND chapter.course_id=$2::uuid AND quiz.status='active' AND ($4 OR quiz.creator_id=$3::uuid))`, command.ResourceID, courseID, command.ActorID, command.CanManageAll).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrCurriculumResourceNotFound
	}
	var attempted bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM learning.quiz_attempts WHERE quiz_item_id=$1::uuid)`, command.ResourceID).Scan(&attempted); err != nil {
		return err
	}
	if attempted {
		return ErrCurriculumQuizLocked
	}
	return nil
}

func insertCurriculumQuizAnswers(ctx context.Context, tx pgx.Tx, actorID, questionID, locale string, answers []CurriculumQuizAnswerInput) error {
	for index, answer := range answers {
		answerID := uuid.NewString()
		if _, err := tx.Exec(ctx, `INSERT INTO learning.quiz_answers(id,legacy_id,question_id,creator_id,is_correct,image,display_order,created_at,updated_at) VALUES($1::uuid,NULL,$2::uuid,$3::uuid,$4,NULLIF($5,''),$6,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, answerID, questionID, actorID, answer.Correct, answer.Image, (index+1)*10); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO learning.quiz_answer_translations(legacy_id,answer_id,locale,title) VALUES(NULL,$1::uuid,$2,$3)`, answerID, normalizeLocale(locale), answer.Title); err != nil {
			return err
		}
	}
	return nil
}

func recalculateCurriculumQuizTotal(ctx context.Context, tx pgx.Tx, quizID string) error {
	_, err := tx.Exec(ctx, `UPDATE learning.quizzes SET total_mark=totals.value,pass_mark=LEAST(pass_mark,totals.value),updated_at=CURRENT_TIMESTAMP FROM (SELECT COALESCE(sum(grade),0) AS value FROM learning.quiz_questions WHERE quiz_item_id=$1::uuid) totals WHERE chapter_item_id=$1::uuid`, quizID)
	return err
}

func (repository *PostgresRepository) loadCurriculumQuizQuestions(ctx context.Context, querier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, courseID, locale string, curriculum *CourseCurriculum) error {
	type location struct{ chapter, item, question int }
	quizLocations := make(map[string]location)
	for chapterIndex := range curriculum.Chapters {
		for itemIndex := range curriculum.Chapters[chapterIndex].Items {
			item := &curriculum.Chapters[chapterIndex].Items[itemIndex]
			if item.Type == "quiz" {
				quizLocations[item.PublicID] = location{chapter: chapterIndex, item: itemIndex, question: -1}
			}
		}
	}
	if len(quizLocations) == 0 {
		return nil
	}
	rows, err := querier.Query(ctx, `SELECT question.quiz_item_id::text,question.id::text,question.question_type,COALESCE(translation.title,''),COALESCE(translation.correct_text,''),question.grade::float8,question.negative_grade::float8,question.display_order,COALESCE(question.image,''),COALESCE(question.video,'') FROM learning.quiz_questions question JOIN learning.chapter_items item ON item.id=question.quiz_item_id JOIN learning.chapters chapter ON chapter.id=item.chapter_id LEFT JOIN LATERAL (`+localizedTranslationSQL("learning.quiz_question_translations", "question_id", "question.id", "$2", "title, correct_text")+`) translation ON true WHERE chapter.course_id=$1::uuid ORDER BY question.display_order,question.id`, courseID, locale)
	if err != nil {
		return err
	}
	questionLocations := make(map[string]location)
	for rows.Next() {
		var quizID string
		var question CurriculumQuizQuestion
		if err := rows.Scan(&quizID, &question.PublicID, &question.Type, &question.Title, &question.CorrectText, &question.Grade, &question.NegativeGrade, &question.DisplayOrder, &question.Image, &question.Video); err != nil {
			rows.Close()
			return err
		}
		question.Answers = []CurriculumQuizAnswer{}
		quizLocation, ok := quizLocations[quizID]
		if !ok {
			continue
		}
		item := &curriculum.Chapters[quizLocation.chapter].Items[quizLocation.item]
		item.Questions = append(item.Questions, question)
		questionLocations[question.PublicID] = location{chapter: quizLocation.chapter, item: quizLocation.item, question: len(item.Questions) - 1}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	answerRows, err := querier.Query(ctx, `SELECT answer.question_id::text,answer.id::text,COALESCE(translation.title,''),answer.is_correct,COALESCE(answer.image,'') FROM learning.quiz_answers answer JOIN learning.quiz_questions question ON question.id=answer.question_id JOIN learning.chapter_items item ON item.id=question.quiz_item_id JOIN learning.chapters chapter ON chapter.id=item.chapter_id LEFT JOIN LATERAL (`+localizedTranslationSQL("learning.quiz_answer_translations", "answer_id", "answer.id", "$2", "title")+`) translation ON true WHERE chapter.course_id=$1::uuid ORDER BY answer.question_id,answer.display_order,answer.id`, courseID, locale)
	if err != nil {
		return err
	}
	defer answerRows.Close()
	for answerRows.Next() {
		var questionID string
		var answer CurriculumQuizAnswer
		if err := answerRows.Scan(&questionID, &answer.PublicID, &answer.Title, &answer.Correct, &answer.Image); err != nil {
			return err
		}
		location, ok := questionLocations[questionID]
		if !ok {
			continue
		}
		question := &curriculum.Chapters[location.chapter].Items[location.item].Questions[location.question]
		question.Answers = append(question.Answers, answer)
	}
	return answerRows.Err()
}
