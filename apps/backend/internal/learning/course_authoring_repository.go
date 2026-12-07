package learning

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	platformdatabase "lms.local/platform/internal/platform/database"
)

var (
	ErrCourseAuthoringNotFound    = errors.New("course draft not found")
	ErrCourseAuthoringLocked      = errors.New("course draft is locked")
	ErrCourseCategoryNotFound     = errors.New("course category not found")
	ErrCourseAuthoringIdempotency = errors.New("course mutation idempotency conflict")
)

const (
	courseCreateScope = "learning.course.create"
	courseUpdateScope = "learning.course.update"
	courseSubmitScope = "learning.course.submit"
)

type CourseAuthoringCategory struct {
	PublicID string `json:"public_id"`
	Title    string `json:"title"`
}

type CourseAuthoringOptions struct {
	Categories []CourseAuthoringCategory `json:"categories"`
	Currencies []string                  `json:"currencies"`
	Types      []string                  `json:"types"`
}

type CourseAuthoringDraft struct {
	PublicID        string                   `json:"public_id"`
	Slug            string                   `json:"slug"`
	Type            string                   `json:"type"`
	Status          string                   `json:"status"`
	Title           string                   `json:"title"`
	Summary         string                   `json:"summary,omitempty"`
	Description     string                   `json:"description,omitempty"`
	SEODescription  string                   `json:"seo_description,omitempty"`
	Category        *CourseAuthoringCategory `json:"category,omitempty"`
	DurationMinutes int                      `json:"duration_minutes"`
	Capacity        *int                     `json:"capacity,omitempty"`
	AccessDays      *int                     `json:"access_days,omitempty"`
	Timezone        string                   `json:"timezone"`
	StartsAt        *time.Time               `json:"starts_at,omitempty"`
	PriceMinor      int64                    `json:"price_minor"`
	Currency        string                   `json:"currency"`
	Thumbnail       string                   `json:"thumbnail,omitempty"`
	CoverImage      string                   `json:"cover_image,omitempty"`
	Private         bool                     `json:"private"`
	OnlyForStudents bool                     `json:"only_for_students"`
	Certificate     bool                     `json:"certificate"`
	Support         bool                     `json:"support"`
	Forum           bool                     `json:"forum"`
	Downloadable    bool                     `json:"downloadable"`
	Waitlist        bool                     `json:"waitlist"`
	CanEdit         bool                     `json:"can_edit"`
	CanSubmit       bool                     `json:"can_submit"`
	EditorPath      string                   `json:"editor_path"`
	PublicPath      string                   `json:"public_path"`
	CreatedAt       time.Time                `json:"created_at"`
	UpdatedAt       time.Time                `json:"updated_at"`
}

type CourseAuthoringInput struct {
	Type            string     `json:"type"`
	Title           string     `json:"title"`
	Summary         string     `json:"summary"`
	Description     string     `json:"description"`
	SEODescription  string     `json:"seo_description"`
	CategoryID      string     `json:"category_id"`
	DurationMinutes int        `json:"duration_minutes"`
	Capacity        *int       `json:"capacity"`
	AccessDays      *int       `json:"access_days"`
	Timezone        string     `json:"timezone"`
	StartsAt        *time.Time `json:"starts_at"`
	PriceMinor      int64      `json:"price_minor"`
	Currency        string     `json:"currency"`
	Thumbnail       string     `json:"thumbnail"`
	CoverImage      string     `json:"cover_image"`
	Private         bool       `json:"private"`
	OnlyForStudents bool       `json:"only_for_students"`
	Certificate     bool       `json:"certificate"`
	Support         bool       `json:"support"`
	Forum           bool       `json:"forum"`
	Downloadable    bool       `json:"downloadable"`
	Waitlist        bool       `json:"waitlist"`
}

type CourseAuthoringCommand struct {
	ActorID        string
	Identifier     string
	IdempotencyKey string
	Locale         string
	CanManageAll   bool
	Input          CourseAuthoringInput
}

type CourseAuthoringMutation struct {
	Course CourseAuthoringDraft `json:"course"`
	Reused bool                 `json:"reused"`
}

type CourseAuthoringRepository interface {
	CourseAuthoringOptions(context.Context, string) (CourseAuthoringOptions, error)
	CreateCourseDraft(context.Context, CourseAuthoringCommand) (CourseAuthoringMutation, error)
	GetCourseDraft(context.Context, string, string, string, bool) (CourseAuthoringDraft, error)
	UpdateCourseDraft(context.Context, CourseAuthoringCommand) (CourseAuthoringMutation, error)
	SubmitCourseDraft(context.Context, CourseAuthoringCommand) (CourseAuthoringMutation, error)
}

func (repository *PostgresRepository) CourseAuthoringOptions(ctx context.Context, locale string) (CourseAuthoringOptions, error) {
	locale = normalizeLocale(locale)
	rows, err := repository.pool.Query(ctx, `
SELECT category.id::text,COALESCE(translation.title,category.slug)
FROM learning.categories category
LEFT JOIN LATERAL (
 SELECT value.title FROM learning.category_translations value
 WHERE value.category_id=category.id
 ORDER BY CASE WHEN value.locale=$1 THEN 0 WHEN value.locale='fr' THEN 1 WHEN value.locale='en' THEN 2 ELSE 3 END,value.id
 LIMIT 1
) translation ON true
WHERE category.enabled
ORDER BY category.display_order,lower(COALESCE(translation.title,category.slug)),category.id`, locale)
	if err != nil {
		return CourseAuthoringOptions{}, fmt.Errorf("query course authoring categories: %w", err)
	}
	defer rows.Close()
	categories := make([]CourseAuthoringCategory, 0)
	for rows.Next() {
		var category CourseAuthoringCategory
		if err := rows.Scan(&category.PublicID, &category.Title); err != nil {
			return CourseAuthoringOptions{}, err
		}
		categories = append(categories, category)
	}
	if err := rows.Err(); err != nil {
		return CourseAuthoringOptions{}, err
	}
	return CourseAuthoringOptions{Categories: categories, Currencies: []string{"USD", "EUR", "CDF"}, Types: []string{"course", "webinar", "text_lesson"}}, nil
}

func (repository *PostgresRepository) CreateCourseDraft(ctx context.Context, command CourseAuthoringCommand) (CourseAuthoringMutation, error) {
	return platformdatabase.RetrySerializable(ctx, func() (CourseAuthoringMutation, error) {
		return repository.createCourseDraft(ctx, command)
	})
}

func (repository *PostgresRepository) createCourseDraft(ctx context.Context, command CourseAuthoringCommand) (CourseAuthoringMutation, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return CourseAuthoringMutation{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	hash, err := courseMutationHash("create", "", command.Input)
	if err != nil {
		return CourseAuthoringMutation{}, err
	}
	storedID, reused, err := reserveCourseMutation(ctx, tx, courseCreateScope, command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return CourseAuthoringMutation{}, fmt.Errorf("reserve course creation: %w", err)
	}
	if reused {
		course, err := repository.loadAuthoredCourse(ctx, tx, command.ActorID, storedID, command.Locale, command.CanManageAll, false)
		if err != nil {
			return CourseAuthoringMutation{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return CourseAuthoringMutation{}, err
		}
		return CourseAuthoringMutation{Course: course, Reused: true}, nil
	}
	if err := validateCourseCategory(ctx, tx, command.Input.CategoryID); err != nil {
		return CourseAuthoringMutation{}, err
	}
	courseID := uuid.NewString()
	slug := authoredCourseSlug(command.Input.Title, courseID)
	if _, err := tx.Exec(ctx, `
INSERT INTO learning.courses(
 id,legacy_id,creator_id,teacher_id,category_id,slug,type,status,is_private,only_for_students,
 support_enabled,forum_enabled,certificate_enabled,downloadable,waitlist_enabled,capacity,duration_minutes,
 access_days,timezone,starts_at,price_minor,currency,thumbnail,cover_image,created_at,updated_at
) VALUES(
 $1::uuid,NULL,$2::uuid,$2::uuid,NULLIF($3,'')::uuid,$4,$5,'is_draft',$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,NULLIF($20,''),NULLIF($21,''),CURRENT_TIMESTAMP,CURRENT_TIMESTAMP
)`, courseID, command.ActorID, command.Input.CategoryID, slug, command.Input.Type, command.Input.Private, command.Input.OnlyForStudents,
		command.Input.Support, command.Input.Forum, command.Input.Certificate, command.Input.Downloadable, command.Input.Waitlist,
		command.Input.Capacity, command.Input.DurationMinutes, command.Input.AccessDays, command.Input.Timezone, command.Input.StartsAt,
		command.Input.PriceMinor, command.Input.Currency, command.Input.Thumbnail, command.Input.CoverImage); err != nil {
		return CourseAuthoringMutation{}, fmt.Errorf("create course draft: %w", err)
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO learning.course_translations(legacy_id,course_id,locale,title,summary,description,seo_description)
VALUES(NULL,$1::uuid,$2,$3,NULLIF($4,''),NULLIF($5,''),NULLIF($6,''))`, courseID, normalizeLocale(command.Locale), command.Input.Title, command.Input.Summary, command.Input.Description, command.Input.SEODescription); err != nil {
		return CourseAuthoringMutation{}, fmt.Errorf("create course translation: %w", err)
	}
	if err := recordCourseMutation(ctx, tx, command.ActorID, courseID, "LearningCourseDraftCreated", "learning.course.created", "is_draft", command.Input.Type); err != nil {
		return CourseAuthoringMutation{}, fmt.Errorf("record course creation: %w", err)
	}
	if err := completeCourseMutation(ctx, tx, courseCreateScope, command.IdempotencyKey, courseID, 201); err != nil {
		return CourseAuthoringMutation{}, fmt.Errorf("complete course creation: %w", err)
	}
	course, err := repository.loadAuthoredCourse(ctx, tx, command.ActorID, courseID, command.Locale, command.CanManageAll, false)
	if err != nil {
		return CourseAuthoringMutation{}, fmt.Errorf("load created course: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return CourseAuthoringMutation{}, err
	}
	return CourseAuthoringMutation{Course: course}, nil
}

func (repository *PostgresRepository) GetCourseDraft(ctx context.Context, actorID, identifier, locale string, canManageAll bool) (CourseAuthoringDraft, error) {
	return repository.loadAuthoredCourse(ctx, repository.pool, actorID, identifier, locale, canManageAll, false)
}

func (repository *PostgresRepository) UpdateCourseDraft(ctx context.Context, command CourseAuthoringCommand) (CourseAuthoringMutation, error) {
	return platformdatabase.RetrySerializable(ctx, func() (CourseAuthoringMutation, error) {
		return repository.updateCourseDraft(ctx, command)
	})
}

func (repository *PostgresRepository) updateCourseDraft(ctx context.Context, command CourseAuthoringCommand) (CourseAuthoringMutation, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return CourseAuthoringMutation{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	hash, err := courseMutationHash("update", command.Identifier, command.Input)
	if err != nil {
		return CourseAuthoringMutation{}, err
	}
	storedID, reused, err := reserveCourseMutation(ctx, tx, courseUpdateScope, command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return CourseAuthoringMutation{}, err
	}
	if reused {
		course, err := repository.loadAuthoredCourse(ctx, tx, command.ActorID, storedID, command.Locale, command.CanManageAll, false)
		if err != nil {
			return CourseAuthoringMutation{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return CourseAuthoringMutation{}, err
		}
		return CourseAuthoringMutation{Course: course, Reused: true}, nil
	}
	if err := validateCourseCategory(ctx, tx, command.Input.CategoryID); err != nil {
		return CourseAuthoringMutation{}, err
	}
	var courseID, currentStatus string
	if err := tx.QueryRow(ctx, `
SELECT id::text,status FROM learning.courses
WHERE deleted_at IS NULL AND (id::text=$1 OR slug=$1) AND ($3 OR creator_id=$2::uuid OR teacher_id=$2::uuid)
FOR UPDATE`, command.Identifier, command.ActorID, command.CanManageAll).Scan(&courseID, &currentStatus); errors.Is(err, pgx.ErrNoRows) {
		return CourseAuthoringMutation{}, ErrCourseAuthoringNotFound
	} else if err != nil {
		return CourseAuthoringMutation{}, err
	}
	if currentStatus == "pending" {
		return CourseAuthoringMutation{}, ErrCourseAuthoringLocked
	}
	nextStatus := currentStatus
	if currentStatus == "inactive" {
		nextStatus = "is_draft"
	}
	if _, err := tx.Exec(ctx, `
UPDATE learning.courses SET
 category_id=NULLIF($2,'')::uuid,type=$3,status=$4,is_private=$5,only_for_students=$6,
 support_enabled=$7,forum_enabled=$8,certificate_enabled=$9,downloadable=$10,waitlist_enabled=$11,
 capacity=$12,duration_minutes=$13,access_days=$14,timezone=$15,starts_at=$16,price_minor=$17,
 currency=$18,thumbnail=NULLIF($19,''),cover_image=NULLIF($20,''),updated_at=CURRENT_TIMESTAMP
WHERE id=$1::uuid`, courseID, command.Input.CategoryID, command.Input.Type, nextStatus, command.Input.Private,
		command.Input.OnlyForStudents, command.Input.Support, command.Input.Forum, command.Input.Certificate,
		command.Input.Downloadable, command.Input.Waitlist, command.Input.Capacity, command.Input.DurationMinutes,
		command.Input.AccessDays, command.Input.Timezone, command.Input.StartsAt, command.Input.PriceMinor,
		command.Input.Currency, command.Input.Thumbnail, command.Input.CoverImage); err != nil {
		return CourseAuthoringMutation{}, fmt.Errorf("update course draft: %w", err)
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO learning.course_translations(legacy_id,course_id,locale,title,summary,description,seo_description)
VALUES(NULL,$1::uuid,$2,$3,NULLIF($4,''),NULLIF($5,''),NULLIF($6,''))
ON CONFLICT(course_id,locale) DO UPDATE SET title=EXCLUDED.title,summary=EXCLUDED.summary,
 description=EXCLUDED.description,seo_description=EXCLUDED.seo_description`, courseID, normalizeLocale(command.Locale),
		command.Input.Title, command.Input.Summary, command.Input.Description, command.Input.SEODescription); err != nil {
		return CourseAuthoringMutation{}, fmt.Errorf("update course translation: %w", err)
	}
	if err := recordCourseMutation(ctx, tx, command.ActorID, courseID, "LearningCourseDraftUpdated", "learning.course.updated", nextStatus, command.Input.Type); err != nil {
		return CourseAuthoringMutation{}, err
	}
	if err := completeCourseMutation(ctx, tx, courseUpdateScope, command.IdempotencyKey, courseID, 200); err != nil {
		return CourseAuthoringMutation{}, err
	}
	course, err := repository.loadAuthoredCourse(ctx, tx, command.ActorID, courseID, command.Locale, command.CanManageAll, false)
	if err != nil {
		return CourseAuthoringMutation{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return CourseAuthoringMutation{}, err
	}
	return CourseAuthoringMutation{Course: course}, nil
}

func (repository *PostgresRepository) SubmitCourseDraft(ctx context.Context, command CourseAuthoringCommand) (CourseAuthoringMutation, error) {
	return platformdatabase.RetrySerializable(ctx, func() (CourseAuthoringMutation, error) {
		tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
		if err != nil {
			return CourseAuthoringMutation{}, err
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		hash, _ := courseMutationHash("submit", command.Identifier, CourseAuthoringInput{})
		storedID, reused, err := reserveCourseMutation(ctx, tx, courseSubmitScope, command.IdempotencyKey, hash, command.ActorID)
		if err != nil {
			return CourseAuthoringMutation{}, err
		}
		if reused {
			course, err := repository.loadAuthoredCourse(ctx, tx, command.ActorID, storedID, command.Locale, command.CanManageAll, false)
			if err != nil {
				return CourseAuthoringMutation{}, err
			}
			if err := tx.Commit(ctx); err != nil {
				return CourseAuthoringMutation{}, err
			}
			return CourseAuthoringMutation{Course: course, Reused: true}, nil
		}
		var courseID, courseType string
		if err := tx.QueryRow(ctx, `
SELECT course.id::text,course.type FROM learning.courses course
WHERE course.deleted_at IS NULL AND (course.id::text=$1 OR course.slug=$1)
  AND ($3 OR course.creator_id=$2::uuid OR course.teacher_id=$2::uuid)
  AND course.status IN ('is_draft','inactive')
  AND EXISTS(SELECT 1 FROM learning.course_translations translation WHERE translation.course_id=course.id AND length(trim(translation.title))>=3)
FOR UPDATE`, command.Identifier, command.ActorID, command.CanManageAll).Scan(&courseID, &courseType); errors.Is(err, pgx.ErrNoRows) {
			return CourseAuthoringMutation{}, ErrCourseAuthoringLocked
		} else if err != nil {
			return CourseAuthoringMutation{}, err
		}
		if _, err := tx.Exec(ctx, `UPDATE learning.courses SET status='pending',updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, courseID); err != nil {
			return CourseAuthoringMutation{}, err
		}
		if err := recordCourseMutation(ctx, tx, command.ActorID, courseID, "LearningCourseSubmitted", "learning.course.submitted", "pending", courseType); err != nil {
			return CourseAuthoringMutation{}, err
		}
		if err := completeCourseMutation(ctx, tx, courseSubmitScope, command.IdempotencyKey, courseID, 200); err != nil {
			return CourseAuthoringMutation{}, err
		}
		course, err := repository.loadAuthoredCourse(ctx, tx, command.ActorID, courseID, command.Locale, command.CanManageAll, false)
		if err != nil {
			return CourseAuthoringMutation{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return CourseAuthoringMutation{}, err
		}
		return CourseAuthoringMutation{Course: course}, nil
	})
}

type courseRowQuerier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func (repository *PostgresRepository) loadAuthoredCourse(ctx context.Context, querier courseRowQuerier, actorID, identifier, locale string, canManageAll, lock bool) (CourseAuthoringDraft, error) {
	lockSQL := ""
	if lock {
		lockSQL = " FOR UPDATE"
	}
	var course CourseAuthoringDraft
	var categoryID, categoryTitle *string
	err := querier.QueryRow(ctx, `
SELECT course.id::text,course.slug,course.type,course.status,
 COALESCE(translation.title,''),COALESCE(translation.summary,''),COALESCE(translation.description,''),COALESCE(translation.seo_description,''),
 category.id::text,category_translation.title,COALESCE(course.duration_minutes,0),course.capacity,course.access_days,
 course.timezone,course.starts_at,course.price_minor,course.currency,COALESCE(course.thumbnail,''),COALESCE(course.cover_image,''),
 course.is_private,course.only_for_students,course.certificate_enabled,course.support_enabled,course.forum_enabled,course.downloadable,course.waitlist_enabled,
 course.created_at,course.updated_at
FROM learning.courses course
LEFT JOIN LATERAL (`+localizedCourseTranslationSQL("course.id", "$4")+`) translation ON true
LEFT JOIN learning.categories category ON category.id=course.category_id
LEFT JOIN LATERAL (
 SELECT value.title FROM learning.category_translations value WHERE value.category_id=category.id
 ORDER BY CASE WHEN value.locale=$4 THEN 0 WHEN value.locale='fr' THEN 1 WHEN value.locale='en' THEN 2 ELSE 3 END,value.id LIMIT 1
) category_translation ON true
WHERE course.deleted_at IS NULL AND (course.id::text=$1 OR course.slug=$1)
  AND ($3 OR course.creator_id=$2::uuid OR course.teacher_id=$2::uuid)`+lockSQL,
		strings.TrimSpace(identifier), actorID, canManageAll, normalizeLocale(locale)).Scan(
		&course.PublicID, &course.Slug, &course.Type, &course.Status, &course.Title, &course.Summary, &course.Description, &course.SEODescription,
		&categoryID, &categoryTitle, &course.DurationMinutes, &course.Capacity, &course.AccessDays, &course.Timezone, &course.StartsAt,
		&course.PriceMinor, &course.Currency, &course.Thumbnail, &course.CoverImage, &course.Private, &course.OnlyForStudents,
		&course.Certificate, &course.Support, &course.Forum, &course.Downloadable, &course.Waitlist, &course.CreatedAt, &course.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return CourseAuthoringDraft{}, ErrCourseAuthoringNotFound
	}
	if err != nil {
		return CourseAuthoringDraft{}, fmt.Errorf("load authored course: %w", err)
	}
	if categoryID != nil {
		course.Category = &CourseAuthoringCategory{PublicID: *categoryID}
		if categoryTitle != nil {
			course.Category.Title = *categoryTitle
		}
	}
	course.CanEdit = course.Status != "pending"
	course.CanSubmit = course.Status == "is_draft" || course.Status == "inactive"
	course.EditorPath = "/panel/courses/" + course.PublicID + "/edit"
	course.PublicPath = "/course/" + course.Slug
	return course, nil
}

func validateCourseCategory(ctx context.Context, tx pgx.Tx, categoryID string) error {
	if categoryID == "" {
		return nil
	}
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM learning.categories WHERE id=$1::uuid AND enabled)`, categoryID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrCourseCategoryNotFound
	}
	return nil
}

func reserveCourseMutation(ctx context.Context, tx pgx.Tx, scope, key, hash, actorID string) (string, bool, error) {
	result, err := tx.Exec(ctx, `
INSERT INTO platform.idempotency_keys(scope,idempotency_key,request_hash,owner_public_id,expires_at)
VALUES($1,$2,$3,$4::uuid,CURRENT_TIMESTAMP+INTERVAL '24 hours') ON CONFLICT DO NOTHING`, scope, key, hash, actorID)
	if err != nil {
		return "", false, err
	}
	if result.RowsAffected() == 1 {
		return "", false, nil
	}
	var storedHash, storedOwner string
	var body []byte
	var completedAt *time.Time
	if err := tx.QueryRow(ctx, `SELECT request_hash,COALESCE(owner_public_id::text,''),response_body,completed_at
FROM platform.idempotency_keys WHERE scope=$1 AND idempotency_key=$2 FOR UPDATE`, scope, key).Scan(&storedHash, &storedOwner, &body, &completedAt); err != nil {
		return "", false, err
	}
	var response struct {
		CourseID string `json:"course_public_id"`
	}
	if storedHash != hash || storedOwner != actorID || completedAt == nil || json.Unmarshal(body, &response) != nil || response.CourseID == "" {
		return "", false, ErrCourseAuthoringIdempotency
	}
	return response.CourseID, true, nil
}

func completeCourseMutation(ctx context.Context, tx pgx.Tx, scope, key, courseID string, status int) error {
	body, _ := json.Marshal(map[string]string{"course_public_id": courseID})
	_, err := tx.Exec(ctx, `UPDATE platform.idempotency_keys SET response_status=$3,response_body=$4::jsonb,completed_at=CURRENT_TIMESTAMP
WHERE scope=$1 AND idempotency_key=$2`, scope, key, status, body)
	return err
}

func recordCourseMutation(ctx context.Context, tx pgx.Tx, actorID, courseID, eventType, action, status, courseType string) error {
	if _, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata)
VALUES('learning_course',$1::text,$2::text,jsonb_build_object('course_public_id',$1::text,'status',$3::text),'{"contains_private_data":false}'::jsonb)`, courseID, eventType, status); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes)
VALUES($1::uuid,$2::text,'learning_course',$3::text,jsonb_build_object('status',$4::text,'type',$5::text))`, actorID, action, courseID, status, courseType)
	return err
}

func courseMutationHash(operation, identifier string, input CourseAuthoringInput) (string, error) {
	payload, err := json.Marshal(struct {
		Operation  string               `json:"operation"`
		Identifier string               `json:"identifier"`
		Input      CourseAuthoringInput `json:"input"`
	}{operation, identifier, input})
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(payload)
	return hex.EncodeToString(digest[:]), nil
}

var nonCourseSlug = regexp.MustCompile(`[^a-z0-9]+`)

func authoredCourseSlug(title, courseID string) string {
	base := strings.Trim(nonCourseSlug.ReplaceAllString(strings.ToLower(title), "-"), "-")
	if base == "" {
		base = "course"
	}
	if len(base) > 145 {
		base = strings.Trim(base[:145], "-")
	}
	return base + "-" + courseID[:8]
}
