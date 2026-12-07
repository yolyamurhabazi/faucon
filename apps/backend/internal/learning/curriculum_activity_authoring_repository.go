package learning

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type CurriculumCourseFileInput struct {
	Title              string `json:"title"`
	Description        string `json:"description"`
	ExternalURL        string `json:"external_url"`
	Accessibility      string `json:"accessibility"`
	Downloadable       bool   `json:"downloadable"`
	OnlineViewer       bool   `json:"online_viewer"`
	AccessAfterDays    int    `json:"access_after_days"`
	CheckPreviousParts bool   `json:"check_previous_parts"`
}

type CurriculumUploadedFileMetadataInput struct {
	Title              string `json:"title"`
	Description        string `json:"description"`
	Accessibility      string `json:"accessibility"`
	Downloadable       bool   `json:"downloadable"`
	OnlineViewer       bool   `json:"online_viewer"`
	AccessAfterDays    int    `json:"access_after_days"`
	CheckPreviousParts bool   `json:"check_previous_parts"`
}

type CurriculumUploadedFileInput struct {
	CurriculumUploadedFileMetadataInput
	OriginalName string `json:"original_name"`
	StorageDisk  string `json:"storage_disk"`
	StoragePath  string `json:"storage_path"`
	MIMEType     string `json:"mime_type"`
	SizeBytes    int64  `json:"size_bytes"`
	Checksum     string `json:"checksum"`
	ScanStatus   string `json:"scan_status"`
}

type CurriculumLiveSessionInput struct {
	Title              string     `json:"title"`
	Description        string     `json:"description"`
	Provider           string     `json:"provider"`
	ScheduledAt        *time.Time `json:"scheduled_at"`
	DurationMinutes    *int       `json:"duration_minutes"`
	AccessAfterDays    int        `json:"access_after_days"`
	CheckPreviousParts bool       `json:"check_previous_parts"`
	AttendanceEnabled  bool       `json:"attendance_enabled"`
	ExtraJoinMinutes   int        `json:"extra_join_minutes"`
	JoinBeforeMinutes  int        `json:"join_before_minutes"`
	JoinURL            string     `json:"join_url"`
	RemoveJoinURL      bool       `json:"remove_join_url"`
}

type CurriculumQuizInput struct {
	Title                   string  `json:"title"`
	Description             string  `json:"description"`
	TimeLimitMinutes        *int    `json:"time_limit_minutes"`
	AttemptLimit            *int    `json:"attempt_limit"`
	PassMark                float64 `json:"pass_mark"`
	TotalMark               float64 `json:"total_mark"`
	ExpiryDays              *int    `json:"expiry_days"`
	CertificateEnabled      bool    `json:"certificate_enabled"`
	RandomizeQuestions      bool    `json:"randomize_questions"`
	DisplayQuestionCount    *int    `json:"display_question_count"`
	DisplayLimitedQuestions bool    `json:"display_limited_questions"`
}

type CurriculumAssignmentInput struct {
	Title              string  `json:"title"`
	Description        string  `json:"description"`
	Grade              float64 `json:"grade"`
	PassGrade          float64 `json:"pass_grade"`
	AttemptLimit       *int    `json:"attempt_limit"`
	DeadlineDays       *int    `json:"deadline_days"`
	AccessAfterDays    int     `json:"access_after_days"`
	CheckPreviousParts bool    `json:"check_previous_parts"`
}

type CurriculumAssignmentResourceInput struct {
	Title        string `json:"title"`
	OriginalName string `json:"original_name"`
	StorageDisk  string `json:"storage_disk"`
	StoragePath  string `json:"storage_path"`
	MIMEType     string `json:"mime_type"`
	SizeBytes    int64  `json:"size_bytes"`
	Checksum     string `json:"checksum"`
	ScanStatus   string `json:"scan_status"`
}

type CurriculumAssignmentResourceMetadataInput struct {
	Title string `json:"title"`
}

type CurriculumAssignmentResourceMoveInput struct {
	Direction string `json:"direction"`
}

type CurriculumActivityAuthoringRepository interface {
	CreateCurriculumCourseFile(context.Context, CurriculumCommand, CurriculumCourseFileInput) (CurriculumMutation, error)
	UpdateCurriculumCourseFile(context.Context, CurriculumCommand, CurriculumCourseFileInput) (CurriculumMutation, error)
	CreateCurriculumUploadedFile(context.Context, CurriculumCommand, CurriculumUploadedFileInput) (CurriculumMutation, error)
	UpdateCurriculumUploadedFile(context.Context, CurriculumCommand, CurriculumUploadedFileMetadataInput) (CurriculumMutation, error)
	ArchiveCurriculumCourseFile(context.Context, CurriculumCommand) (CurriculumMutation, error)
	CreateCurriculumLiveSession(context.Context, CurriculumCommand, CurriculumLiveSessionInput) (CurriculumMutation, error)
	UpdateCurriculumLiveSession(context.Context, CurriculumCommand, CurriculumLiveSessionInput) (CurriculumMutation, error)
	ArchiveCurriculumLiveSession(context.Context, CurriculumCommand) (CurriculumMutation, error)
	CreateCurriculumQuiz(context.Context, CurriculumCommand, CurriculumQuizInput) (CurriculumMutation, error)
	UpdateCurriculumQuiz(context.Context, CurriculumCommand, CurriculumQuizInput) (CurriculumMutation, error)
	ArchiveCurriculumQuiz(context.Context, CurriculumCommand) (CurriculumMutation, error)
	CreateCurriculumAssignment(context.Context, CurriculumCommand, CurriculumAssignmentInput) (CurriculumMutation, error)
	UpdateCurriculumAssignment(context.Context, CurriculumCommand, CurriculumAssignmentInput) (CurriculumMutation, error)
	ArchiveCurriculumAssignment(context.Context, CurriculumCommand) (CurriculumMutation, error)
	CreateCurriculumAssignmentResource(context.Context, CurriculumCommand, CurriculumAssignmentResourceInput) (CurriculumMutation, error)
	UpdateCurriculumAssignmentResource(context.Context, CurriculumCommand, CurriculumAssignmentResourceMetadataInput) (CurriculumMutation, error)
	ArchiveCurriculumAssignmentResource(context.Context, CurriculumCommand) (CurriculumMutation, error)
	ReorderCurriculumAssignmentResource(context.Context, CurriculumCommand, CurriculumAssignmentResourceMoveInput) (CurriculumMutation, error)
}

func (repository *PostgresRepository) CreateCurriculumCourseFile(ctx context.Context, command CurriculumCommand, input CurriculumCourseFileInput) (CurriculumMutation, error) {
	return repository.mutateCurriculum(ctx, command, "file.create", input, httpCreated, func(tx pgx.Tx, courseID string) (string, string, string, error) {
		itemID, err := createCurriculumItem(ctx, tx, command, courseID, "file")
		if err != nil {
			return "", "", "", err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO learning.course_files(chapter_item_id,legacy_id,creator_id,accessibility,downloadable,source_kind,external_url,original_name,file_type,online_viewer,access_after_days,check_previous_parts,scan_status,status)
VALUES($1::uuid,NULL,$2::uuid,$3,$4,'external_link',$5,$6,'link',$7,$8,$9,'ready','active')`, itemID, command.ActorID, input.Accessibility, input.Downloadable, input.ExternalURL, input.Title, input.OnlineViewer, input.AccessAfterDays, input.CheckPreviousParts); err != nil {
			return "", "", "", err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO learning.course_file_translations(legacy_id,chapter_item_id,locale,title,description) VALUES(NULL,$1::uuid,$2,$3,NULLIF($4,''))`, itemID, normalizeLocale(command.Locale), input.Title, input.Description); err != nil {
			return "", "", "", err
		}
		return itemID, "learning_course_file", "active", nil
	})
}

func (repository *PostgresRepository) UpdateCurriculumCourseFile(ctx context.Context, command CurriculumCommand, input CurriculumCourseFileInput) (CurriculumMutation, error) {
	return repository.mutateCurriculum(ctx, command, "file.update", input, httpOK, func(tx pgx.Tx, courseID string) (string, string, string, error) {
		result, err := tx.Exec(ctx, `UPDATE learning.course_files resource SET accessibility=$4,downloadable=$5,source_kind='external_link',storage_disk=NULL,storage_path=NULL,external_url=$6,original_name=$7,file_type='link',online_viewer=$8,access_after_days=$9,check_previous_parts=$10,scan_status='ready',updated_at=CURRENT_TIMESTAMP
FROM learning.chapter_items item JOIN learning.chapters chapter ON chapter.id=item.chapter_id
WHERE resource.chapter_item_id=$1::uuid AND item.id=resource.chapter_item_id AND chapter.course_id=$2::uuid AND resource.status='active' AND resource.deleted_at IS NULL AND ($11 OR resource.creator_id=$3::uuid)`, command.ResourceID, courseID, command.ActorID, input.Accessibility, input.Downloadable, input.ExternalURL, input.Title, input.OnlineViewer, input.AccessAfterDays, input.CheckPreviousParts, command.CanManageAll)
		if err != nil || result.RowsAffected() != 1 {
			if err == nil {
				err = ErrCurriculumResourceNotFound
			}
			return "", "", "", err
		}
		if err := upsertCurriculumTranslation(ctx, tx, "learning.course_file_translations", command.ResourceID, command.Locale, input.Title, input.Description); err != nil {
			return "", "", "", err
		}
		return command.ResourceID, "learning_course_file", "active", nil
	})
}

func (repository *PostgresRepository) ArchiveCurriculumCourseFile(ctx context.Context, command CurriculumCommand) (CurriculumMutation, error) {
	return repository.archiveCurriculumActivity(ctx, command, "file.archive", "learning.course_files", "learning_course_file", true)
}

func (repository *PostgresRepository) CreateCurriculumLiveSession(ctx context.Context, command CurriculumCommand, input CurriculumLiveSessionInput) (CurriculumMutation, error) {
	return repository.mutateCurriculum(ctx, command, "session.create", input, httpCreated, func(tx pgx.Tx, courseID string) (string, string, string, error) {
		itemID, err := createCurriculumItem(ctx, tx, command, courseID, "session")
		if err != nil {
			return "", "", "", err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO learning.live_sessions(chapter_item_id,legacy_id,creator_id,status,provider,scheduled_at,duration_minutes,access_after_days,check_previous_parts,attendance_enabled,extra_join_minutes,created_at,updated_at)
VALUES($1::uuid,NULL,$2::uuid,'active',NULLIF($3,''),$4,$5,$6,$7,$8,$9,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, itemID, command.ActorID, input.Provider, input.ScheduledAt, input.DurationMinutes, input.AccessAfterDays, input.CheckPreviousParts, input.AttendanceEnabled, input.ExtraJoinMinutes); err != nil {
			return "", "", "", err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO learning.live_session_access(chapter_item_id,legacy_id,join_url,join_before_minutes) VALUES($1::uuid,NULL,NULLIF($2,''),$3)`, itemID, input.JoinURL, input.JoinBeforeMinutes); err != nil {
			return "", "", "", err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO learning.live_session_translations(legacy_id,chapter_item_id,locale,title,description) VALUES(NULL,$1::uuid,$2,$3,NULLIF($4,''))`, itemID, normalizeLocale(command.Locale), input.Title, input.Description); err != nil {
			return "", "", "", err
		}
		return itemID, "learning_live_session", "active", nil
	})
}

func (repository *PostgresRepository) UpdateCurriculumLiveSession(ctx context.Context, command CurriculumCommand, input CurriculumLiveSessionInput) (CurriculumMutation, error) {
	return repository.mutateCurriculum(ctx, command, "session.update", input, httpOK, func(tx pgx.Tx, courseID string) (string, string, string, error) {
		result, err := tx.Exec(ctx, `UPDATE learning.live_sessions session SET provider=NULLIF($4,''),scheduled_at=$5,duration_minutes=$6,access_after_days=$7,check_previous_parts=$8,attendance_enabled=$9,extra_join_minutes=$10,updated_at=CURRENT_TIMESTAMP
FROM learning.chapter_items item JOIN learning.chapters chapter ON chapter.id=item.chapter_id
WHERE session.chapter_item_id=$1::uuid AND item.id=session.chapter_item_id AND chapter.course_id=$2::uuid AND session.status='active' AND session.deleted_at IS NULL AND ($11 OR session.creator_id=$3::uuid)`, command.ResourceID, courseID, command.ActorID, input.Provider, input.ScheduledAt, input.DurationMinutes, input.AccessAfterDays, input.CheckPreviousParts, input.AttendanceEnabled, input.ExtraJoinMinutes, command.CanManageAll)
		if err != nil || result.RowsAffected() != 1 {
			if err == nil {
				err = ErrCurriculumResourceNotFound
			}
			return "", "", "", err
		}
		if input.RemoveJoinURL {
			_, err = tx.Exec(ctx, `UPDATE learning.live_session_access SET join_url=NULL,join_before_minutes=$2,updated_at=CURRENT_TIMESTAMP WHERE chapter_item_id=$1::uuid`, command.ResourceID, input.JoinBeforeMinutes)
		} else if input.JoinURL != "" {
			_, err = tx.Exec(ctx, `INSERT INTO learning.live_session_access(chapter_item_id,legacy_id,join_url,join_before_minutes) VALUES($1::uuid,NULL,$2,$3) ON CONFLICT(chapter_item_id) DO UPDATE SET join_url=EXCLUDED.join_url,join_before_minutes=EXCLUDED.join_before_minutes,updated_at=CURRENT_TIMESTAMP`, command.ResourceID, input.JoinURL, input.JoinBeforeMinutes)
		} else {
			_, err = tx.Exec(ctx, `INSERT INTO learning.live_session_access(chapter_item_id,legacy_id,join_before_minutes) VALUES($1::uuid,NULL,$2) ON CONFLICT(chapter_item_id) DO UPDATE SET join_before_minutes=EXCLUDED.join_before_minutes,updated_at=CURRENT_TIMESTAMP`, command.ResourceID, input.JoinBeforeMinutes)
		}
		if err != nil {
			return "", "", "", err
		}
		if err := upsertCurriculumTranslation(ctx, tx, "learning.live_session_translations", command.ResourceID, command.Locale, input.Title, input.Description); err != nil {
			return "", "", "", err
		}
		return command.ResourceID, "learning_live_session", "active", nil
	})
}

func (repository *PostgresRepository) ArchiveCurriculumLiveSession(ctx context.Context, command CurriculumCommand) (CurriculumMutation, error) {
	return repository.archiveCurriculumActivity(ctx, command, "session.archive", "learning.live_sessions", "learning_live_session", true)
}

func (repository *PostgresRepository) CreateCurriculumQuiz(ctx context.Context, command CurriculumCommand, input CurriculumQuizInput) (CurriculumMutation, error) {
	return repository.mutateCurriculum(ctx, command, "quiz.create", input, httpCreated, func(tx pgx.Tx, courseID string) (string, string, string, error) {
		itemID, err := createCurriculumItem(ctx, tx, command, courseID, "quiz")
		if err != nil {
			return "", "", "", err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO learning.quizzes(chapter_item_id,legacy_id,creator_id,status,time_limit_minutes,attempt_limit,pass_mark,total_mark,expiry_days,certificate_enabled,randomize_questions,display_question_count,display_limited_questions,created_at,updated_at)
VALUES($1::uuid,NULL,$2::uuid,'active',$3,$4,$5,$6,$7,$8,$9,$10,$11,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, itemID, command.ActorID, input.TimeLimitMinutes, input.AttemptLimit, input.PassMark, input.TotalMark, input.ExpiryDays, input.CertificateEnabled, input.RandomizeQuestions, input.DisplayQuestionCount, input.DisplayLimitedQuestions); err != nil {
			return "", "", "", err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO learning.quiz_translations(legacy_id,chapter_item_id,locale,title,description) VALUES(NULL,$1::uuid,$2,$3,NULLIF($4,''))`, itemID, normalizeLocale(command.Locale), input.Title, input.Description); err != nil {
			return "", "", "", err
		}
		return itemID, "learning_quiz", "active", nil
	})
}

func (repository *PostgresRepository) UpdateCurriculumQuiz(ctx context.Context, command CurriculumCommand, input CurriculumQuizInput) (CurriculumMutation, error) {
	return repository.mutateCurriculum(ctx, command, "quiz.update", input, httpOK, func(tx pgx.Tx, courseID string) (string, string, string, error) {
		result, err := tx.Exec(ctx, `UPDATE learning.quizzes quiz SET time_limit_minutes=$4,attempt_limit=$5,pass_mark=$6,total_mark=$7,expiry_days=$8,certificate_enabled=$9,randomize_questions=$10,display_question_count=$11,display_limited_questions=$12,updated_at=CURRENT_TIMESTAMP
FROM learning.chapter_items item JOIN learning.chapters chapter ON chapter.id=item.chapter_id
WHERE quiz.chapter_item_id=$1::uuid AND item.id=quiz.chapter_item_id AND chapter.course_id=$2::uuid AND quiz.status='active' AND ($13 OR quiz.creator_id=$3::uuid)`, command.ResourceID, courseID, command.ActorID, input.TimeLimitMinutes, input.AttemptLimit, input.PassMark, input.TotalMark, input.ExpiryDays, input.CertificateEnabled, input.RandomizeQuestions, input.DisplayQuestionCount, input.DisplayLimitedQuestions, command.CanManageAll)
		if err != nil || result.RowsAffected() != 1 {
			if err == nil {
				err = ErrCurriculumResourceNotFound
			}
			return "", "", "", err
		}
		if err := upsertCurriculumTranslation(ctx, tx, "learning.quiz_translations", command.ResourceID, command.Locale, input.Title, input.Description); err != nil {
			return "", "", "", err
		}
		return command.ResourceID, "learning_quiz", "active", nil
	})
}

func (repository *PostgresRepository) ArchiveCurriculumQuiz(ctx context.Context, command CurriculumCommand) (CurriculumMutation, error) {
	return repository.archiveCurriculumActivity(ctx, command, "quiz.archive", "learning.quizzes", "learning_quiz", false)
}

func (repository *PostgresRepository) CreateCurriculumAssignment(ctx context.Context, command CurriculumCommand, input CurriculumAssignmentInput) (CurriculumMutation, error) {
	return repository.mutateCurriculum(ctx, command, "assignment.create", input, httpCreated, func(tx pgx.Tx, courseID string) (string, string, string, error) {
		itemID, err := createCurriculumItem(ctx, tx, command, courseID, "assignment")
		if err != nil {
			return "", "", "", err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO learning.assignments(chapter_item_id,legacy_id,creator_id,status,grade,pass_grade,attempt_limit,deadline_days,access_after_days,check_previous_parts,created_at,updated_at)
VALUES($1::uuid,NULL,$2::uuid,'active',$3,$4,$5,$6,$7,$8,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, itemID, command.ActorID, input.Grade, input.PassGrade, input.AttemptLimit, input.DeadlineDays, input.AccessAfterDays, input.CheckPreviousParts); err != nil {
			return "", "", "", err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO learning.assignment_translations(legacy_id,chapter_item_id,locale,title,description) VALUES(NULL,$1::uuid,$2,$3,NULLIF($4,''))`, itemID, normalizeLocale(command.Locale), input.Title, input.Description); err != nil {
			return "", "", "", err
		}
		return itemID, "learning_assignment", "active", nil
	})
}

func (repository *PostgresRepository) UpdateCurriculumAssignment(ctx context.Context, command CurriculumCommand, input CurriculumAssignmentInput) (CurriculumMutation, error) {
	return repository.mutateCurriculum(ctx, command, "assignment.update", input, httpOK, func(tx pgx.Tx, courseID string) (string, string, string, error) {
		result, err := tx.Exec(ctx, `UPDATE learning.assignments assignment SET grade=$4,pass_grade=$5,attempt_limit=$6,deadline_days=$7,access_after_days=$8,check_previous_parts=$9,updated_at=CURRENT_TIMESTAMP
FROM learning.chapter_items item JOIN learning.chapters chapter ON chapter.id=item.chapter_id
WHERE assignment.chapter_item_id=$1::uuid AND item.id=assignment.chapter_item_id AND chapter.course_id=$2::uuid AND assignment.status='active' AND ($10 OR assignment.creator_id=$3::uuid)`, command.ResourceID, courseID, command.ActorID, input.Grade, input.PassGrade, input.AttemptLimit, input.DeadlineDays, input.AccessAfterDays, input.CheckPreviousParts, command.CanManageAll)
		if err != nil || result.RowsAffected() != 1 {
			if err == nil {
				err = ErrCurriculumResourceNotFound
			}
			return "", "", "", err
		}
		if err := upsertCurriculumTranslation(ctx, tx, "learning.assignment_translations", command.ResourceID, command.Locale, input.Title, input.Description); err != nil {
			return "", "", "", err
		}
		return command.ResourceID, "learning_assignment", "active", nil
	})
}

func (repository *PostgresRepository) ArchiveCurriculumAssignment(ctx context.Context, command CurriculumCommand) (CurriculumMutation, error) {
	return repository.archiveCurriculumActivity(ctx, command, "assignment.archive", "learning.assignments", "learning_assignment", false)
}

func createCurriculumItem(ctx context.Context, tx pgx.Tx, command CurriculumCommand, courseID, itemType string) (string, error) {
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM learning.chapters WHERE id=$1::uuid AND course_id=$2::uuid AND status='active' AND ($4 OR author_id=$3::uuid))`, command.ResourceID, courseID, command.ActorID, command.CanManageAll).Scan(&exists); err != nil {
		return "", err
	}
	if !exists {
		return "", ErrCurriculumResourceNotFound
	}
	var order int
	if err := tx.QueryRow(ctx, `SELECT COALESCE(max(display_order),0)+10 FROM learning.chapter_items WHERE chapter_id=$1::uuid`, command.ResourceID).Scan(&order); err != nil {
		return "", err
	}
	itemID := uuid.NewString()
	if _, err := tx.Exec(ctx, `INSERT INTO learning.chapter_items(id,legacy_id,chapter_id,author_id,item_type,item_legacy_id,display_order,created_at) VALUES($1::uuid,NULL,$2::uuid,$3::uuid,$4,NULL,$5,CURRENT_TIMESTAMP)`, itemID, command.ResourceID, command.ActorID, itemType, order); err != nil {
		return "", err
	}
	return itemID, nil
}

func upsertCurriculumTranslation(ctx context.Context, tx pgx.Tx, table, resourceID, locale, title, description string) error {
	allowed := map[string]bool{"learning.course_file_translations": true, "learning.live_session_translations": true, "learning.quiz_translations": true, "learning.assignment_translations": true}
	if !allowed[table] {
		return errors.New("unsupported curriculum translation table")
	}
	_, err := tx.Exec(ctx, `INSERT INTO `+table+`(legacy_id,chapter_item_id,locale,title,description) VALUES(NULL,$1::uuid,$2,$3,NULLIF($4,'')) ON CONFLICT(chapter_item_id,locale) DO UPDATE SET title=EXCLUDED.title,description=EXCLUDED.description`, resourceID, normalizeLocale(locale), title, description)
	return err
}

func (repository *PostgresRepository) archiveCurriculumActivity(ctx context.Context, command CurriculumCommand, operation, table, resourceType string, softDelete bool) (CurriculumMutation, error) {
	return repository.mutateCurriculum(ctx, command, operation, struct{}{}, httpOK, func(tx pgx.Tx, courseID string) (string, string, string, error) {
		allowed := map[string]bool{"learning.course_files": true, "learning.live_sessions": true, "learning.quizzes": true, "learning.assignments": true}
		if !allowed[table] {
			return "", "", "", errors.New("unsupported curriculum activity table")
		}
		deleted := ""
		if softDelete {
			deleted = ",deleted_at=CURRENT_TIMESTAMP"
		}
		result, err := tx.Exec(ctx, `UPDATE `+table+` resource SET status='inactive'`+deleted+`
FROM learning.chapter_items item JOIN learning.chapters chapter ON chapter.id=item.chapter_id
WHERE resource.chapter_item_id=$1::uuid AND item.id=resource.chapter_item_id AND chapter.course_id=$2::uuid AND resource.status='active' AND ($4 OR resource.creator_id=$3::uuid)`, command.ResourceID, courseID, command.ActorID, command.CanManageAll)
		if err != nil || result.RowsAffected() != 1 {
			if err == nil {
				err = ErrCurriculumResourceNotFound
			}
			return "", "", "", err
		}
		return command.ResourceID, resourceType, "inactive", nil
	})
}
