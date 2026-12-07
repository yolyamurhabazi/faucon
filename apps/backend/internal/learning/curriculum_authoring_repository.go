package learning

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	platformdatabase "lms.local/platform/internal/platform/database"
)

var ErrCurriculumResourceNotFound = errors.New("curriculum resource not found")
var ErrCurriculumQuizLocked = errors.New("quiz questions cannot change after attempts exist")

const curriculumMutationScope = "learning.curriculum.mutation"

type CurriculumTextLesson struct {
	PublicID                string                         `json:"public_id"`
	Type                    string                         `json:"type"`
	Title                   string                         `json:"title"`
	Summary                 string                         `json:"summary,omitempty"`
	Content                 string                         `json:"content,omitempty"`
	Status                  string                         `json:"status"`
	DisplayOrder            int                            `json:"display_order"`
	Accessibility           string                         `json:"accessibility,omitempty"`
	StudyTimeMinutes        *int                           `json:"study_time_minutes,omitempty"`
	AccessAfterDays         int                            `json:"access_after_days"`
	CheckPreviousParts      bool                           `json:"check_previous_parts"`
	Image                   string                         `json:"image,omitempty"`
	Downloadable            bool                           `json:"downloadable,omitempty"`
	SourceKind              string                         `json:"source_kind,omitempty"`
	ExternalURL             string                         `json:"external_url,omitempty"`
	OriginalName            string                         `json:"original_name,omitempty"`
	MIMEType                string                         `json:"mime_type,omitempty"`
	SizeBytes               int64                          `json:"size_bytes,omitempty"`
	ScanStatus              string                         `json:"scan_status,omitempty"`
	OnlineViewer            bool                           `json:"online_viewer,omitempty"`
	Provider                string                         `json:"provider,omitempty"`
	ScheduledAt             *time.Time                     `json:"scheduled_at,omitempty"`
	DurationMinutes         *int                           `json:"duration_minutes,omitempty"`
	AttendanceEnabled       bool                           `json:"attendance_enabled,omitempty"`
	ExtraJoinMinutes        int                            `json:"extra_join_minutes,omitempty"`
	JoinBeforeMinutes       int                            `json:"join_before_minutes,omitempty"`
	JoinURL                 string                         `json:"join_url,omitempty"`
	TimeLimitMinutes        *int                           `json:"time_limit_minutes,omitempty"`
	AttemptLimit            *int                           `json:"attempt_limit,omitempty"`
	PassMark                float64                        `json:"pass_mark,omitempty"`
	TotalMark               float64                        `json:"total_mark,omitempty"`
	ExpiryDays              *int                           `json:"expiry_days,omitempty"`
	CertificateEnabled      bool                           `json:"certificate_enabled,omitempty"`
	RandomizeQuestions      bool                           `json:"randomize_questions,omitempty"`
	DisplayQuestionCount    *int                           `json:"display_question_count,omitempty"`
	DisplayLimitedQuestions bool                           `json:"display_limited_questions,omitempty"`
	QuestionCount           int                            `json:"question_count,omitempty"`
	Questions               []CurriculumQuizQuestion       `json:"questions,omitempty"`
	Grade                   float64                        `json:"grade,omitempty"`
	PassGrade               float64                        `json:"pass_grade,omitempty"`
	DeadlineDays            *int                           `json:"deadline_days,omitempty"`
	AssignmentResources     []CurriculumAssignmentResource `json:"assignment_resources,omitempty"`
	Editable                bool                           `json:"editable"`
}

type CurriculumAssignmentResource struct {
	PublicID     string    `json:"public_id"`
	Title        string    `json:"title"`
	OriginalName string    `json:"original_name"`
	MIMEType     string    `json:"mime_type,omitempty"`
	SizeBytes    int64     `json:"size_bytes,omitempty"`
	ScanStatus   string    `json:"scan_status"`
	DisplayOrder int       `json:"display_order"`
	DownloadPath string    `json:"download_path,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

type CurriculumQuizQuestion struct {
	PublicID      string                 `json:"public_id"`
	Type          string                 `json:"type"`
	Title         string                 `json:"title"`
	CorrectText   string                 `json:"correct_text,omitempty"`
	Grade         float64                `json:"grade"`
	NegativeGrade float64                `json:"negative_grade"`
	DisplayOrder  int                    `json:"display_order"`
	Image         string                 `json:"image,omitempty"`
	Video         string                 `json:"video,omitempty"`
	Answers       []CurriculumQuizAnswer `json:"answers"`
}

type CurriculumQuizAnswer struct {
	PublicID string `json:"public_id"`
	Title    string `json:"title"`
	Correct  bool   `json:"correct"`
	Image    string `json:"image,omitempty"`
}

type CurriculumChapter struct {
	PublicID          string                 `json:"public_id"`
	Title             string                 `json:"title"`
	Status            string                 `json:"status"`
	DisplayOrder      int                    `json:"display_order"`
	RequireAllContent bool                   `json:"require_all_contents"`
	Items             []CurriculumTextLesson `json:"items"`
}

type CourseCurriculum struct {
	CoursePublicID string              `json:"course_public_id"`
	CourseTitle    string              `json:"course_title"`
	CourseStatus   string              `json:"course_status"`
	CanEdit        bool                `json:"can_edit"`
	Chapters       []CurriculumChapter `json:"chapters"`
}

type CurriculumMutation struct {
	Curriculum CourseCurriculum `json:"curriculum"`
	Reused     bool             `json:"reused"`
}

type CurriculumChapterInput struct {
	Title             string `json:"title"`
	RequireAllContent bool   `json:"require_all_contents"`
}

type CurriculumTextLessonInput struct {
	Title              string `json:"title"`
	Summary            string `json:"summary"`
	Content            string `json:"content"`
	Accessibility      string `json:"accessibility"`
	StudyTimeMinutes   *int   `json:"study_time_minutes"`
	AccessAfterDays    int    `json:"access_after_days"`
	CheckPreviousParts bool   `json:"check_previous_parts"`
	Image              string `json:"image"`
}

type CurriculumReorderInput struct {
	ResourceType string `json:"resource_type"`
	ResourceID   string `json:"resource_id"`
	Direction    string `json:"direction"`
}

type CurriculumCommand struct {
	ActorID        string
	CourseID       string
	ResourceID     string
	SubresourceID  string
	IdempotencyKey string
	Locale         string
	CanManageAll   bool
}

type CurriculumAuthoringRepository interface {
	GetCourseCurriculum(context.Context, CurriculumCommand) (CourseCurriculum, error)
	CreateCurriculumChapter(context.Context, CurriculumCommand, CurriculumChapterInput) (CurriculumMutation, error)
	UpdateCurriculumChapter(context.Context, CurriculumCommand, CurriculumChapterInput) (CurriculumMutation, error)
	ArchiveCurriculumChapter(context.Context, CurriculumCommand) (CurriculumMutation, error)
	CreateCurriculumTextLesson(context.Context, CurriculumCommand, CurriculumTextLessonInput) (CurriculumMutation, error)
	UpdateCurriculumTextLesson(context.Context, CurriculumCommand, CurriculumTextLessonInput) (CurriculumMutation, error)
	ArchiveCurriculumTextLesson(context.Context, CurriculumCommand) (CurriculumMutation, error)
	ReorderCurriculum(context.Context, CurriculumCommand, CurriculumReorderInput) (CurriculumMutation, error)
}

func (repository *PostgresRepository) GetCourseCurriculum(ctx context.Context, command CurriculumCommand) (CourseCurriculum, error) {
	return repository.loadCourseCurriculum(ctx, repository.pool, command)
}

func (repository *PostgresRepository) CreateCurriculumChapter(ctx context.Context, command CurriculumCommand, input CurriculumChapterInput) (CurriculumMutation, error) {
	return repository.mutateCurriculum(ctx, command, "chapter.create", input, httpCreated, func(tx pgx.Tx, courseID string) (string, string, string, error) {
		chapterID := uuid.NewString()
		var order int
		if err := tx.QueryRow(ctx, `SELECT COALESCE(max(display_order),0)+10 FROM learning.chapters WHERE course_id=$1::uuid AND status='active'`, courseID).Scan(&order); err != nil {
			return "", "", "", err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO learning.chapters(id,legacy_id,course_id,author_id,status,display_order,require_all_contents,created_at,updated_at)
VALUES($1::uuid,NULL,$2::uuid,$3::uuid,'active',$4,$5,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, chapterID, courseID, command.ActorID, order, input.RequireAllContent); err != nil {
			return "", "", "", err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO learning.chapter_translations(legacy_id,chapter_id,locale,title) VALUES(NULL,$1::uuid,$2,$3)`, chapterID, normalizeLocale(command.Locale), input.Title); err != nil {
			return "", "", "", err
		}
		return chapterID, "learning_chapter", "active", nil
	})
}

func (repository *PostgresRepository) UpdateCurriculumChapter(ctx context.Context, command CurriculumCommand, input CurriculumChapterInput) (CurriculumMutation, error) {
	return repository.mutateCurriculum(ctx, command, "chapter.update", input, httpOK, func(tx pgx.Tx, courseID string) (string, string, string, error) {
		result, err := tx.Exec(ctx, `UPDATE learning.chapters SET require_all_contents=$4,updated_at=CURRENT_TIMESTAMP
WHERE id=$1::uuid AND course_id=$2::uuid AND status='active' AND ($5 OR author_id=$3::uuid)`, command.ResourceID, courseID, command.ActorID, input.RequireAllContent, command.CanManageAll)
		if err != nil || result.RowsAffected() != 1 {
			if err == nil {
				err = ErrCurriculumResourceNotFound
			}
			return "", "", "", err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO learning.chapter_translations(legacy_id,chapter_id,locale,title) VALUES(NULL,$1::uuid,$2,$3)
ON CONFLICT(chapter_id,locale) DO UPDATE SET title=EXCLUDED.title`, command.ResourceID, normalizeLocale(command.Locale), input.Title); err != nil {
			return "", "", "", err
		}
		return command.ResourceID, "learning_chapter", "active", nil
	})
}

func (repository *PostgresRepository) ArchiveCurriculumChapter(ctx context.Context, command CurriculumCommand) (CurriculumMutation, error) {
	return repository.mutateCurriculum(ctx, command, "chapter.archive", struct{}{}, httpOK, func(tx pgx.Tx, courseID string) (string, string, string, error) {
		result, err := tx.Exec(ctx, `UPDATE learning.chapters SET status='inactive',updated_at=CURRENT_TIMESTAMP
WHERE id=$1::uuid AND course_id=$2::uuid AND status='active' AND ($4 OR author_id=$3::uuid)`, command.ResourceID, courseID, command.ActorID, command.CanManageAll)
		if err != nil || result.RowsAffected() != 1 {
			if err == nil {
				err = ErrCurriculumResourceNotFound
			}
			return "", "", "", err
		}
		return command.ResourceID, "learning_chapter", "inactive", nil
	})
}

func (repository *PostgresRepository) CreateCurriculumTextLesson(ctx context.Context, command CurriculumCommand, input CurriculumTextLessonInput) (CurriculumMutation, error) {
	return repository.mutateCurriculum(ctx, command, "text_lesson.create", input, httpCreated, func(tx pgx.Tx, courseID string) (string, string, string, error) {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM learning.chapters WHERE id=$1::uuid AND course_id=$2::uuid AND status='active' AND ($4 OR author_id=$3::uuid))`, command.ResourceID, courseID, command.ActorID, command.CanManageAll).Scan(&exists); err != nil {
			return "", "", "", err
		}
		if !exists {
			return "", "", "", ErrCurriculumResourceNotFound
		}
		itemID := uuid.NewString()
		var order int
		if err := tx.QueryRow(ctx, `SELECT COALESCE(max(display_order),0)+10 FROM learning.chapter_items WHERE chapter_id=$1::uuid`, command.ResourceID).Scan(&order); err != nil {
			return "", "", "", err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO learning.chapter_items(id,legacy_id,chapter_id,author_id,item_type,item_legacy_id,display_order,created_at)
VALUES($1::uuid,NULL,$2::uuid,$3::uuid,'text_lesson',NULL,$4,CURRENT_TIMESTAMP)`, itemID, command.ResourceID, command.ActorID, order); err != nil {
			return "", "", "", err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO learning.text_lessons(chapter_item_id,legacy_id,creator_id,status,accessibility,study_time_minutes,access_after_days,check_previous_parts,image,created_at,updated_at)
VALUES($1::uuid,NULL,$2::uuid,'active',$3,$4,$5,$6,NULLIF($7,''),CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, itemID, command.ActorID, input.Accessibility, input.StudyTimeMinutes, input.AccessAfterDays, input.CheckPreviousParts, input.Image); err != nil {
			return "", "", "", err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO learning.text_lesson_translations(legacy_id,chapter_item_id,locale,title,summary,content_html)
VALUES(NULL,$1::uuid,$2,$3,NULLIF($4,''),NULLIF($5,''))`, itemID, normalizeLocale(command.Locale), input.Title, input.Summary, input.Content); err != nil {
			return "", "", "", err
		}
		return itemID, "learning_text_lesson", "active", nil
	})
}

func (repository *PostgresRepository) UpdateCurriculumTextLesson(ctx context.Context, command CurriculumCommand, input CurriculumTextLessonInput) (CurriculumMutation, error) {
	return repository.mutateCurriculum(ctx, command, "text_lesson.update", input, httpOK, func(tx pgx.Tx, courseID string) (string, string, string, error) {
		result, err := tx.Exec(ctx, `UPDATE learning.text_lessons lesson SET accessibility=$4,study_time_minutes=$5,access_after_days=$6,check_previous_parts=$7,image=NULLIF($8,''),updated_at=CURRENT_TIMESTAMP
FROM learning.chapter_items item JOIN learning.chapters chapter ON chapter.id=item.chapter_id
WHERE lesson.chapter_item_id=$1::uuid AND item.id=lesson.chapter_item_id AND chapter.course_id=$2::uuid AND lesson.status='active' AND ($9 OR lesson.creator_id=$3::uuid)`, command.ResourceID, courseID, command.ActorID, input.Accessibility, input.StudyTimeMinutes, input.AccessAfterDays, input.CheckPreviousParts, input.Image, command.CanManageAll)
		if err != nil || result.RowsAffected() != 1 {
			if err == nil {
				err = ErrCurriculumResourceNotFound
			}
			return "", "", "", err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO learning.text_lesson_translations(legacy_id,chapter_item_id,locale,title,summary,content_html)
VALUES(NULL,$1::uuid,$2,$3,NULLIF($4,''),NULLIF($5,'')) ON CONFLICT(chapter_item_id,locale) DO UPDATE SET title=EXCLUDED.title,summary=EXCLUDED.summary,content_html=EXCLUDED.content_html`, command.ResourceID, normalizeLocale(command.Locale), input.Title, input.Summary, input.Content); err != nil {
			return "", "", "", err
		}
		return command.ResourceID, "learning_text_lesson", "active", nil
	})
}

func (repository *PostgresRepository) ArchiveCurriculumTextLesson(ctx context.Context, command CurriculumCommand) (CurriculumMutation, error) {
	return repository.mutateCurriculum(ctx, command, "text_lesson.archive", struct{}{}, httpOK, func(tx pgx.Tx, courseID string) (string, string, string, error) {
		result, err := tx.Exec(ctx, `UPDATE learning.text_lessons lesson SET status='inactive',updated_at=CURRENT_TIMESTAMP
FROM learning.chapter_items item JOIN learning.chapters chapter ON chapter.id=item.chapter_id
WHERE lesson.chapter_item_id=$1::uuid AND item.id=lesson.chapter_item_id AND chapter.course_id=$2::uuid AND lesson.status='active' AND ($4 OR lesson.creator_id=$3::uuid)`, command.ResourceID, courseID, command.ActorID, command.CanManageAll)
		if err != nil || result.RowsAffected() != 1 {
			if err == nil {
				err = ErrCurriculumResourceNotFound
			}
			return "", "", "", err
		}
		return command.ResourceID, "learning_text_lesson", "inactive", nil
	})
}

func (repository *PostgresRepository) ReorderCurriculum(ctx context.Context, command CurriculumCommand, input CurriculumReorderInput) (CurriculumMutation, error) {
	return repository.mutateCurriculum(ctx, command, "curriculum.reorder", input, httpOK, func(tx pgx.Tx, courseID string) (string, string, string, error) {
		ids := make([]string, 0)
		if input.ResourceType == "chapter" {
			rows, err := tx.Query(ctx, `SELECT id::text FROM learning.chapters WHERE course_id=$1::uuid AND status='active' ORDER BY display_order,id FOR UPDATE`, courseID)
			if err != nil {
				return "", "", "", err
			}
			defer rows.Close()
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
		} else {
			var chapterID string
			if err := tx.QueryRow(ctx, `SELECT item.chapter_id::text FROM learning.chapter_items item JOIN learning.chapters chapter ON chapter.id=item.chapter_id WHERE item.id=$1::uuid AND chapter.course_id=$2::uuid AND chapter.status='active'`, input.ResourceID, courseID).Scan(&chapterID); errors.Is(err, pgx.ErrNoRows) {
				return "", "", "", ErrCurriculumResourceNotFound
			} else if err != nil {
				return "", "", "", err
			}
			rows, err := tx.Query(ctx, `SELECT item.id::text
FROM learning.chapter_items item
LEFT JOIN learning.text_lessons lesson ON lesson.chapter_item_id=item.id
LEFT JOIN learning.live_sessions session ON session.chapter_item_id=item.id AND session.deleted_at IS NULL
LEFT JOIN learning.quizzes quiz ON quiz.chapter_item_id=item.id
LEFT JOIN learning.assignments assignment ON assignment.chapter_item_id=item.id
LEFT JOIN learning.course_files course_file ON course_file.chapter_item_id=item.id AND course_file.deleted_at IS NULL
WHERE item.chapter_id=$1::uuid AND CASE item.item_type
  WHEN 'text_lesson' THEN lesson.status='active'
  WHEN 'session' THEN session.status='active'
  WHEN 'quiz' THEN quiz.status='active'
  WHEN 'assignment' THEN assignment.status='active'
  WHEN 'file' THEN course_file.status='active'
  ELSE false END
ORDER BY item.display_order,item.id FOR UPDATE OF item`, chapterID)
			if err != nil {
				return "", "", "", err
			}
			defer rows.Close()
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
		}
		index := -1
		for position, id := range ids {
			if id == input.ResourceID {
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
			table := "learning.chapter_items"
			if input.ResourceType == "chapter" {
				table = "learning.chapters"
			}
			if _, err := tx.Exec(ctx, `UPDATE `+table+` SET display_order=$2 WHERE id=$1::uuid`, id, (position+1)*10); err != nil {
				return "", "", "", err
			}
		}
		return input.ResourceID, "learning_" + input.ResourceType, "active", nil
	})
}

const (
	httpOK      = 200
	httpCreated = 201
)

type curriculumApply func(pgx.Tx, string) (string, string, string, error)

func (repository *PostgresRepository) mutateCurriculum(ctx context.Context, command CurriculumCommand, operation string, input any, statusCode int, apply curriculumApply) (CurriculumMutation, error) {
	return platformdatabase.RetrySerializable(ctx, func() (CurriculumMutation, error) {
		tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
		if err != nil {
			return CurriculumMutation{}, err
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		courseID, courseStatus, err := resolveCurriculumCourse(ctx, tx, command, true)
		if err != nil {
			return CurriculumMutation{}, err
		}
		if courseStatus == "pending" {
			return CurriculumMutation{}, ErrCourseAuthoringLocked
		}
		hash, err := curriculumMutationHash(operation, command, input)
		if err != nil {
			return CurriculumMutation{}, err
		}
		storedID, reused, err := reserveCourseMutation(ctx, tx, curriculumMutationScope, command.IdempotencyKey, hash, command.ActorID)
		if err != nil {
			return CurriculumMutation{}, err
		}
		if reused {
			curriculum, err := repository.loadCourseCurriculum(ctx, tx, CurriculumCommand{ActorID: command.ActorID, CourseID: storedID, Locale: command.Locale, CanManageAll: command.CanManageAll})
			if err != nil {
				return CurriculumMutation{}, err
			}
			if err := tx.Commit(ctx); err != nil {
				return CurriculumMutation{}, err
			}
			return CurriculumMutation{Curriculum: curriculum, Reused: true}, nil
		}
		resourceID, resourceType, resourceStatus, err := apply(tx, courseID)
		if err != nil {
			return CurriculumMutation{}, err
		}
		if _, err := tx.Exec(ctx, `UPDATE learning.courses SET updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, courseID); err != nil {
			return CurriculumMutation{}, err
		}
		if err := recordCurriculumMutation(ctx, tx, command.ActorID, courseID, resourceID, resourceType, operation, resourceStatus); err != nil {
			return CurriculumMutation{}, err
		}
		if err := completeCourseMutation(ctx, tx, curriculumMutationScope, command.IdempotencyKey, courseID, statusCode); err != nil {
			return CurriculumMutation{}, err
		}
		curriculum, err := repository.loadCourseCurriculum(ctx, tx, CurriculumCommand{ActorID: command.ActorID, CourseID: courseID, Locale: command.Locale, CanManageAll: command.CanManageAll})
		if err != nil {
			return CurriculumMutation{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return CurriculumMutation{}, err
		}
		return CurriculumMutation{Curriculum: curriculum}, nil
	})
}

func resolveCurriculumCourse(ctx context.Context, querier courseRowQuerier, command CurriculumCommand, lock bool) (string, string, error) {
	lockSQL := ""
	if lock {
		lockSQL = " FOR UPDATE"
	}
	var courseID, status string
	err := querier.QueryRow(ctx, `SELECT id::text,status FROM learning.courses WHERE deleted_at IS NULL AND (id::text=$1 OR slug=$1) AND ($3 OR creator_id=$2::uuid OR teacher_id=$2::uuid)`+lockSQL, strings.TrimSpace(command.CourseID), command.ActorID, command.CanManageAll).Scan(&courseID, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrCourseAuthoringNotFound
	}
	return courseID, status, err
}

func (repository *PostgresRepository) loadCourseCurriculum(ctx context.Context, querier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}, command CurriculumCommand) (CourseCurriculum, error) {
	courseID, status, err := resolveCurriculumCourse(ctx, querier, command, false)
	if err != nil {
		return CourseCurriculum{}, err
	}
	curriculum := CourseCurriculum{CoursePublicID: courseID, CourseStatus: status, CanEdit: status != "pending", Chapters: []CurriculumChapter{}}
	if err := querier.QueryRow(ctx, `SELECT COALESCE(translation.title,'') FROM learning.courses course LEFT JOIN LATERAL (`+localizedCourseTranslationSQL("course.id", "$2")+`) translation ON true WHERE course.id=$1::uuid`, courseID, normalizeLocale(command.Locale)).Scan(&curriculum.CourseTitle); err != nil {
		return CourseCurriculum{}, err
	}
	rows, err := querier.Query(ctx, `SELECT chapter.id::text,COALESCE(translation.title,''),chapter.status,chapter.display_order,chapter.require_all_contents FROM learning.chapters chapter LEFT JOIN LATERAL (`+localizedChapterTranslationSQL("chapter.id", "$2")+`) translation ON true WHERE chapter.course_id=$1::uuid AND chapter.status='active' ORDER BY chapter.display_order,chapter.id`, courseID, normalizeLocale(command.Locale))
	if err != nil {
		return CourseCurriculum{}, err
	}
	chapterIndex := make(map[string]int)
	for rows.Next() {
		var chapter CurriculumChapter
		if err := rows.Scan(&chapter.PublicID, &chapter.Title, &chapter.Status, &chapter.DisplayOrder, &chapter.RequireAllContent); err != nil {
			rows.Close()
			return CourseCurriculum{}, err
		}
		chapter.Items = []CurriculumTextLesson{}
		chapterIndex[chapter.PublicID] = len(curriculum.Chapters)
		curriculum.Chapters = append(curriculum.Chapters, chapter)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return CourseCurriculum{}, err
	}
	rows.Close()
	itemRows, err := querier.Query(ctx, `SELECT item.chapter_id::text,item.id::text,item.item_type,item.display_order,
COALESCE(text_translation.title,session_translation.title,quiz_translation.title,assignment_translation.title,file_translation.title,''),
COALESCE(text_translation.summary,session_translation.description,quiz_translation.description,assignment_translation.description,file_translation.description,''),
COALESCE(text_translation.content_html,''),COALESCE(lesson.status,session.status,quiz.status,assignment.status,course_file.status,''),
COALESCE(lesson.accessibility,course_file.accessibility,''),lesson.study_time_minutes,
COALESCE(lesson.access_after_days,session.access_after_days,assignment.access_after_days,course_file.access_after_days,0),
COALESCE(lesson.check_previous_parts,session.check_previous_parts,assignment.check_previous_parts,course_file.check_previous_parts,false),COALESCE(lesson.image,''),
COALESCE(course_file.downloadable,false),COALESCE(course_file.source_kind,''),COALESCE(course_file.external_url,''),COALESCE(course_file.original_name,''),COALESCE(course_file.mime_type,''),COALESCE(course_file.size_bytes,0),COALESCE(course_file.scan_status,''),COALESCE(course_file.online_viewer,false),
COALESCE(session.provider,''),session.scheduled_at,session.duration_minutes,COALESCE(session.attendance_enabled,false),COALESCE(session.extra_join_minutes,0),COALESCE(session_access.join_before_minutes,0),COALESCE(session_access.join_url,''),
quiz.time_limit_minutes,COALESCE(quiz.attempt_limit,assignment.attempt_limit),COALESCE(quiz.pass_mark,0)::float8,COALESCE(quiz.total_mark,0)::float8,quiz.expiry_days,
COALESCE(quiz.certificate_enabled,false),COALESCE(quiz.randomize_questions,false),quiz.display_question_count,COALESCE(quiz.display_limited_questions,false),
COALESCE((SELECT count(*)::int FROM learning.quiz_questions question WHERE question.quiz_item_id=quiz.chapter_item_id),0),
COALESCE(assignment.grade,0)::float8,COALESCE(assignment.pass_grade,0)::float8,assignment.deadline_days
FROM learning.chapter_items item JOIN learning.chapters chapter ON chapter.id=item.chapter_id
LEFT JOIN learning.text_lessons lesson ON lesson.chapter_item_id=item.id
LEFT JOIN LATERAL (`+localizedTranslationSQL("learning.text_lesson_translations", "chapter_item_id", "lesson.chapter_item_id", "$2", "title, summary, content_html")+`) text_translation ON lesson.chapter_item_id IS NOT NULL
LEFT JOIN learning.live_sessions session ON session.chapter_item_id=item.id AND session.deleted_at IS NULL
LEFT JOIN learning.live_session_access session_access ON session_access.chapter_item_id=session.chapter_item_id
LEFT JOIN LATERAL (`+localizedTranslationSQL("learning.live_session_translations", "chapter_item_id", "session.chapter_item_id", "$2", "title, description")+`) session_translation ON session.chapter_item_id IS NOT NULL
LEFT JOIN learning.quizzes quiz ON quiz.chapter_item_id=item.id
LEFT JOIN LATERAL (`+localizedTranslationSQL("learning.quiz_translations", "chapter_item_id", "quiz.chapter_item_id", "$2", "title, description")+`) quiz_translation ON quiz.chapter_item_id IS NOT NULL
LEFT JOIN learning.assignments assignment ON assignment.chapter_item_id=item.id
LEFT JOIN LATERAL (`+localizedTranslationSQL("learning.assignment_translations", "chapter_item_id", "assignment.chapter_item_id", "$2", "title, description")+`) assignment_translation ON assignment.chapter_item_id IS NOT NULL
LEFT JOIN learning.course_files course_file ON course_file.chapter_item_id=item.id AND course_file.deleted_at IS NULL
LEFT JOIN LATERAL (`+localizedTranslationSQL("learning.course_file_translations", "chapter_item_id", "course_file.chapter_item_id", "$2", "title, description")+`) file_translation ON course_file.chapter_item_id IS NOT NULL
WHERE chapter.course_id=$1::uuid AND chapter.status='active' AND CASE item.item_type WHEN 'text_lesson' THEN lesson.status='active' WHEN 'session' THEN session.status='active' WHEN 'quiz' THEN quiz.status='active' WHEN 'assignment' THEN assignment.status='active' WHEN 'file' THEN course_file.status='active' ELSE false END
ORDER BY chapter.display_order,chapter.id,item.display_order,item.id`, courseID, normalizeLocale(command.Locale))
	if err != nil {
		return CourseCurriculum{}, err
	}
	defer itemRows.Close()
	for itemRows.Next() {
		var chapterID string
		var item CurriculumTextLesson
		if err := itemRows.Scan(
			&chapterID, &item.PublicID, &item.Type, &item.DisplayOrder, &item.Title, &item.Summary, &item.Content, &item.Status,
			&item.Accessibility, &item.StudyTimeMinutes, &item.AccessAfterDays, &item.CheckPreviousParts, &item.Image,
			&item.Downloadable, &item.SourceKind, &item.ExternalURL, &item.OriginalName, &item.MIMEType, &item.SizeBytes, &item.ScanStatus, &item.OnlineViewer,
			&item.Provider, &item.ScheduledAt, &item.DurationMinutes, &item.AttendanceEnabled, &item.ExtraJoinMinutes, &item.JoinBeforeMinutes, &item.JoinURL,
			&item.TimeLimitMinutes, &item.AttemptLimit, &item.PassMark, &item.TotalMark, &item.ExpiryDays,
			&item.CertificateEnabled, &item.RandomizeQuestions, &item.DisplayQuestionCount, &item.DisplayLimitedQuestions, &item.QuestionCount,
			&item.Grade, &item.PassGrade, &item.DeadlineDays,
		); err != nil {
			return CourseCurriculum{}, err
		}
		item.Editable = item.Type == "text_lesson" || item.Type == "file" || item.Type == "session" || item.Type == "quiz" || item.Type == "assignment"
		if index, ok := chapterIndex[chapterID]; ok {
			if item.Type == "quiz" {
				item.Questions = []CurriculumQuizQuestion{}
			}
			curriculum.Chapters[index].Items = append(curriculum.Chapters[index].Items, item)
		}
	}
	if err := itemRows.Err(); err != nil {
		return CourseCurriculum{}, err
	}
	itemRows.Close()
	if err := repository.loadCurriculumQuizQuestions(ctx, querier, courseID, normalizeLocale(command.Locale), &curriculum); err != nil {
		return CourseCurriculum{}, err
	}
	if err := repository.loadCurriculumAssignmentResources(ctx, querier, courseID, &curriculum); err != nil {
		return CourseCurriculum{}, err
	}
	return curriculum, nil
}

func curriculumMutationHash(operation string, command CurriculumCommand, input any) (string, error) {
	if upload, ok := input.(CurriculumUploadedFileInput); ok {
		input = struct {
			Metadata     CurriculumUploadedFileMetadataInput `json:"metadata"`
			OriginalName string                              `json:"original_name"`
			MIMEType     string                              `json:"mime_type"`
			SizeBytes    int64                               `json:"size_bytes"`
			Checksum     string                              `json:"checksum"`
			ScanStatus   string                              `json:"scan_status"`
		}{upload.CurriculumUploadedFileMetadataInput, upload.OriginalName, upload.MIMEType, upload.SizeBytes, upload.Checksum, upload.ScanStatus}
	}
	if upload, ok := input.(CurriculumAssignmentResourceInput); ok {
		input = struct {
			Title        string `json:"title"`
			OriginalName string `json:"original_name"`
			MIMEType     string `json:"mime_type"`
			SizeBytes    int64  `json:"size_bytes"`
			Checksum     string `json:"checksum"`
			ScanStatus   string `json:"scan_status"`
		}{upload.Title, upload.OriginalName, upload.MIMEType, upload.SizeBytes, upload.Checksum, upload.ScanStatus}
	}
	payload, err := json.Marshal(struct {
		Operation, CourseID, ResourceID, SubresourceID string
		Input                                          any
	}{operation, command.CourseID, command.ResourceID, command.SubresourceID, input})
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(payload)
	return hex.EncodeToString(digest[:]), nil
}

func recordCurriculumMutation(ctx context.Context, tx pgx.Tx, actorID, courseID, resourceID, resourceType, operation, status string) error {
	eventType := map[string]string{
		"chapter.create": "LearningChapterCreated", "chapter.update": "LearningChapterUpdated", "chapter.archive": "LearningChapterArchived",
		"text_lesson.create": "LearningTextLessonCreated", "text_lesson.update": "LearningTextLessonUpdated", "text_lesson.archive": "LearningTextLessonArchived",
		"file.create": "LearningCourseFileCreated", "file.update": "LearningCourseFileUpdated", "file.archive": "LearningCourseFileArchived",
		"file_upload.create": "LearningCourseFileUploaded", "file_upload.update": "LearningCourseFileUpdated",
		"session.create": "LearningLiveSessionCreated", "session.update": "LearningLiveSessionUpdated", "session.archive": "LearningLiveSessionArchived",
		"quiz.create": "LearningQuizCreated", "quiz.update": "LearningQuizUpdated", "quiz.archive": "LearningQuizArchived",
		"quiz_question.create": "LearningQuizQuestionCreated", "quiz_question.update": "LearningQuizQuestionUpdated", "quiz_question.archive": "LearningQuizQuestionArchived", "quiz_question.reorder": "LearningQuizQuestionReordered",
		"assignment.create": "LearningAssignmentCreated", "assignment.update": "LearningAssignmentUpdated", "assignment.archive": "LearningAssignmentArchived",
		"assignment_resource.create": "LearningAssignmentResourceCreated", "assignment_resource.update": "LearningAssignmentResourceUpdated", "assignment_resource.archive": "LearningAssignmentResourceArchived", "assignment_resource.reorder": "LearningAssignmentResourceReordered",
		"curriculum.reorder": "LearningCurriculumReordered",
	}[operation]
	if _, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata) VALUES('learning_course',$1,$2,jsonb_build_object('course_public_id',$1::text,'resource_public_id',$3::text,'resource_type',$4::text,'status',$5::text),'{"contains_private_data":false}'::jsonb)`, courseID, eventType, resourceID, resourceType, status); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes,context) VALUES($1::uuid,$2,$3,$4,jsonb_build_object('status',$5::text),jsonb_build_object('course_public_id',$6::text))`, actorID, "learning.curriculum."+operation, resourceType, resourceID, status, courseID)
	return err
}
