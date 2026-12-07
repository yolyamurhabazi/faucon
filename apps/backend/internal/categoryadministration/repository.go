package categoryadministration

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresRepository struct{ pool *pgxpool.Pool }

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

const categorySelect = `SELECT category.id::text,category.legacy_id,COALESCE(category.parent_id::text,''),COALESCE(parent_translation.title,''),category.slug,category.enabled,category.display_order,COALESCE(category.icon,''),COALESCE(category.secondary_icon,''),COALESCE(category.cover_image,''),COALESCE(category.overlay_image,''),COALESCE(translation.locale,$1),COALESCE(translation.title,''),COALESCE(translation.subtitle,''),COALESCE(translation.seo_title,''),COALESCE(translation.seo_content,''),category.administration_version,
(SELECT count(*)::int FROM learning.categories child WHERE child.parent_id=category.id),
((SELECT count(*) FROM learning.courses value WHERE value.category_id=category.id)+(SELECT count(*) FROM learning.bundles value WHERE value.category_id=category.id)+(SELECT count(*) FROM learning.upcoming_courses value WHERE value.category_id=category.id)+(SELECT count(*) FROM community.events value WHERE value.category_id=category.id)+(SELECT count(*) FROM identity.instructor_application_occupations value WHERE value.category_id=category.id)+(SELECT count(*) FROM learning.course_filters value WHERE value.category_id=category.id)+(SELECT count(*) FROM content.trending_categories value WHERE value.category_id=category.id))::int,
category.created_at,category.updated_at
FROM learning.categories category
LEFT JOIN learning.categories parent ON parent.id=category.parent_id
LEFT JOIN LATERAL (SELECT locale,title,subtitle,seo_title,seo_content FROM learning.category_translations value WHERE value.category_id=category.id ORDER BY (value.locale=$1) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true
LEFT JOIN LATERAL (SELECT title FROM learning.category_translations value WHERE value.category_id=parent.id ORDER BY (value.locale=$1) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) parent_translation ON true`

func (repository *PostgresRepository) List(ctx context.Context, query Query) (Page, error) {
	query = normalizeQuery(query)
	var enabled any
	if query.Enabled != nil {
		enabled = *query.Enabled
	}
	var total int
	if err := repository.pool.QueryRow(ctx, `SELECT count(*)::int FROM learning.categories category LEFT JOIN LATERAL (SELECT title FROM learning.category_translations value WHERE value.category_id=category.id ORDER BY (value.locale=$1) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true WHERE ($2='' OR COALESCE(translation.title,'') ILIKE '%'||$2||'%' OR category.slug ILIKE '%'||$2||'%') AND ($3::boolean IS NULL OR category.enabled=$3)`, query.Locale, query.Search, enabled).Scan(&total); err != nil {
		return Page{}, err
	}
	rows, err := repository.pool.Query(ctx, categorySelect+` WHERE ($2='' OR COALESCE(translation.title,'') ILIKE '%'||$2||'%' OR category.slug ILIKE '%'||$2||'%') AND ($3::boolean IS NULL OR category.enabled=$3) ORDER BY category.parent_id NULLS FIRST,category.display_order,category.created_at DESC LIMIT $4 OFFSET $5`, query.Locale, query.Search, enabled, query.PerPage, (query.Page-1)*query.PerPage)
	if err != nil {
		return Page{}, err
	}
	defer rows.Close()
	items := make([]Category, 0, query.PerPage)
	for rows.Next() {
		item, scanErr := scanCategory(rows)
		if scanErr != nil {
			return Page{}, scanErr
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return Page{}, err
	}
	last := int(math.Ceil(float64(total) / float64(query.PerPage)))
	if last < 1 {
		last = 1
	}
	return Page{Items: items, Page: PageMetadata{CurrentPage: query.Page, LastPage: last, PerPage: query.PerPage, Total: total}}, nil
}

func (repository *PostgresRepository) Find(ctx context.Context, identifier, locale string) (Category, error) {
	item, err := scanCategory(repository.pool.QueryRow(ctx, categorySelect+` WHERE category.id::text=$2 OR category.legacy_id::text=$2`, normalizeLocale(locale), identifier))
	if errors.Is(err, pgx.ErrNoRows) {
		return Category{}, ErrNotFound
	}
	return item, err
}

func (repository *PostgresRepository) ParentOptions(ctx context.Context, locale string) ([]Category, error) {
	rows, err := repository.pool.Query(ctx, categorySelect+` WHERE category.parent_id IS NULL ORDER BY category.display_order,translation.title`, normalizeLocale(locale))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]Category, 0)
	for rows.Next() {
		item, scanErr := scanCategory(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (repository *PostgresRepository) Create(ctx context.Context, command CreateCommand) (MutationReceipt, error) {
	command.Input.Slug = categorySlug(command.Input.Slug, command.Input.Title)
	hash := categoryHash(command.Input)
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, "learning.category.create", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if reused {
		return replayMutation(ctx, tx, stored)
	}
	if err = validateParent(ctx, tx, command.Input.ParentID, "", false); err != nil {
		return MutationReceipt{}, err
	}
	if command.Input.DisplayOrder < 1 {
		if err = tx.QueryRow(ctx, `SELECT COALESCE(max(display_order),0)+1 FROM learning.categories WHERE parent_id IS NOT DISTINCT FROM NULLIF($1,'')::uuid`, command.Input.ParentID).Scan(&command.Input.DisplayOrder); err != nil {
			return MutationReceipt{}, err
		}
	}
	var id string
	err = tx.QueryRow(ctx, `INSERT INTO learning.categories(parent_id,slug,enabled,display_order,icon,secondary_icon,cover_image,overlay_image,created_by) VALUES(NULLIF($1,'')::uuid,$2,$3,$4,NULLIF($5,''),NULLIF($6,''),NULLIF($7,''),NULLIF($8,''),$9::uuid) RETURNING id::text`, command.Input.ParentID, command.Input.Slug, command.Input.Enabled, command.Input.DisplayOrder, command.Input.Icon, command.Input.SecondaryIcon, command.Input.CoverImage, command.Input.OverlayImage, command.ActorID).Scan(&id)
	if categoryUniqueViolation(err) {
		return MutationReceipt{}, ErrDuplicateSlug
	}
	if err != nil {
		return MutationReceipt{}, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO learning.category_translations(category_id,locale,title,subtitle,seo_title,seo_content) VALUES($1::uuid,$2,$3,NULLIF($4,''),NULLIF($5,''),NULLIF($6,''))`, id, command.Input.Locale, command.Input.Title, command.Input.Subtitle, command.Input.SEOTitle, command.Input.SEOContent); err != nil {
		return MutationReceipt{}, err
	}
	if err = recordCategory(ctx, tx, command.ActorID, id, "learning.category.created", "CategoryCreated", command.Input.Enabled, command.Input.ParentID); err != nil {
		return MutationReceipt{}, err
	}
	item, err := scanCategory(tx.QueryRow(ctx, categorySelect+` WHERE category.id=$2::uuid`, command.Input.Locale, id))
	if err != nil {
		return MutationReceipt{}, err
	}
	receipt := MutationReceipt{Category: item}
	if err = complete(ctx, tx, "learning.category.create", command.IdempotencyKey, receipt); err != nil {
		return MutationReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return MutationReceipt{}, err
	}
	return receipt, nil
}

func (repository *PostgresRepository) Update(ctx context.Context, command UpdateCommand) (MutationReceipt, error) {
	command.Input.Slug = categorySlug(command.Input.Slug, command.Input.Title)
	hash := categoryHash(command.CategoryID, command.ExpectedVersion, command.Input)
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, "learning.category.update", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if reused {
		return replayMutation(ctx, tx, stored)
	}
	var id string
	var version int64
	var children int
	if err = tx.QueryRow(ctx, `SELECT id::text,administration_version,(SELECT count(*)::int FROM learning.categories child WHERE child.parent_id=category.id) FROM learning.categories category WHERE category.id::text=$1 OR category.legacy_id::text=$1 FOR UPDATE`, command.CategoryID).Scan(&id, &version, &children); errors.Is(err, pgx.ErrNoRows) {
		return MutationReceipt{}, ErrNotFound
	} else if err != nil {
		return MutationReceipt{}, err
	}
	if version != command.ExpectedVersion {
		return MutationReceipt{}, ErrVersionConflict
	}
	if err = validateParent(ctx, tx, command.Input.ParentID, id, children > 0); err != nil {
		return MutationReceipt{}, err
	}
	_, err = tx.Exec(ctx, `UPDATE learning.categories SET parent_id=NULLIF($2,'')::uuid,slug=$3,enabled=$4,display_order=$5,icon=NULLIF($6,''),secondary_icon=NULLIF($7,''),cover_image=NULLIF($8,''),overlay_image=NULLIF($9,''),administration_version=administration_version+1,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, id, command.Input.ParentID, command.Input.Slug, command.Input.Enabled, command.Input.DisplayOrder, command.Input.Icon, command.Input.SecondaryIcon, command.Input.CoverImage, command.Input.OverlayImage)
	if categoryUniqueViolation(err) {
		return MutationReceipt{}, ErrDuplicateSlug
	}
	if err != nil {
		return MutationReceipt{}, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO learning.category_translations(category_id,locale,title,subtitle,seo_title,seo_content) VALUES($1::uuid,$2,$3,NULLIF($4,''),NULLIF($5,''),NULLIF($6,'')) ON CONFLICT(category_id,locale) DO UPDATE SET title=EXCLUDED.title,subtitle=EXCLUDED.subtitle,seo_title=EXCLUDED.seo_title,seo_content=EXCLUDED.seo_content`, id, command.Input.Locale, command.Input.Title, command.Input.Subtitle, command.Input.SEOTitle, command.Input.SEOContent); err != nil {
		return MutationReceipt{}, err
	}
	if err = recordCategory(ctx, tx, command.ActorID, id, "learning.category.updated", "CategoryUpdated", command.Input.Enabled, command.Input.ParentID); err != nil {
		return MutationReceipt{}, err
	}
	item, err := scanCategory(tx.QueryRow(ctx, categorySelect+` WHERE category.id=$2::uuid`, command.Input.Locale, id))
	if err != nil {
		return MutationReceipt{}, err
	}
	receipt := MutationReceipt{Category: item}
	if err = complete(ctx, tx, "learning.category.update", command.IdempotencyKey, receipt); err != nil {
		return MutationReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return MutationReceipt{}, err
	}
	return receipt, nil
}

func (repository *PostgresRepository) Delete(ctx context.Context, command DeleteCommand) (DeleteReceipt, error) {
	hash := categoryHash(command.CategoryID, command.ExpectedVersion)
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return DeleteReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, "learning.category.delete", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return DeleteReceipt{}, err
	}
	if reused {
		var receipt DeleteReceipt
		if err = json.Unmarshal(stored, &receipt); err != nil {
			return receipt, err
		}
		receipt.Reused = true
		if err = tx.Commit(ctx); err != nil {
			return receipt, err
		}
		return receipt, nil
	}
	var id string
	var version int64
	var enabled bool
	var dependencies int
	if err = tx.QueryRow(ctx, `SELECT category.id::text,category.administration_version,category.enabled,((SELECT count(*) FROM learning.categories child WHERE child.parent_id=category.id)+(SELECT count(*) FROM learning.courses value WHERE value.category_id=category.id)+(SELECT count(*) FROM learning.bundles value WHERE value.category_id=category.id)+(SELECT count(*) FROM learning.upcoming_courses value WHERE value.category_id=category.id)+(SELECT count(*) FROM community.events value WHERE value.category_id=category.id)+(SELECT count(*) FROM identity.instructor_application_occupations value WHERE value.category_id=category.id)+(SELECT count(*) FROM learning.course_filters value WHERE value.category_id=category.id)+(SELECT count(*) FROM content.trending_categories value WHERE value.category_id=category.id))::int FROM learning.categories category WHERE category.id::text=$1 OR category.legacy_id::text=$1 FOR UPDATE`, command.CategoryID).Scan(&id, &version, &enabled, &dependencies); errors.Is(err, pgx.ErrNoRows) {
		return DeleteReceipt{}, ErrNotFound
	} else if err != nil {
		return DeleteReceipt{}, err
	}
	if version != command.ExpectedVersion {
		return DeleteReceipt{}, ErrVersionConflict
	}
	if dependencies > 0 {
		return DeleteReceipt{}, ErrCategoryInUse
	}
	if err = recordCategory(ctx, tx, command.ActorID, id, "learning.category.deleted", "CategoryDeleted", enabled, ""); err != nil {
		return DeleteReceipt{}, err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM learning.categories WHERE id=$1::uuid`, id); categoryForeignKeyViolation(err) {
		return DeleteReceipt{}, ErrCategoryInUse
	} else if err != nil {
		return DeleteReceipt{}, err
	}
	receipt := DeleteReceipt{CategoryID: id}
	if err = complete(ctx, tx, "learning.category.delete", command.IdempotencyKey, receipt); err != nil {
		return DeleteReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return DeleteReceipt{}, err
	}
	return receipt, nil
}

type rowScanner interface{ Scan(...any) error }

func scanCategory(row rowScanner) (Category, error) {
	var item Category
	err := row.Scan(&item.PublicID, &item.LegacyID, &item.ParentID, &item.ParentTitle, &item.Slug, &item.Enabled, &item.DisplayOrder, &item.Icon, &item.SecondaryIcon, &item.CoverImage, &item.OverlayImage, &item.Locale, &item.Title, &item.Subtitle, &item.SEOTitle, &item.SEOContent, &item.Version, &item.ChildCount, &item.UsageCount, &item.CreatedAt, &item.UpdatedAt)
	return item, err
}
func normalizeQuery(query Query) Query {
	query.Search = strings.TrimSpace(query.Search)
	query.Locale = normalizeLocale(query.Locale)
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PerPage < 1 || query.PerPage > 100 {
		query.PerPage = 12
	}
	return query
}
func normalizeLocale(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return "fr"
	}
	return value
}
func validateParent(ctx context.Context, tx pgx.Tx, parentID, currentID string, hasChildren bool) error {
	if parentID == "" {
		return nil
	}
	if parentID == currentID || uuid.Validate(parentID) != nil || hasChildren {
		return ErrInvalidParent
	}
	var valid bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM learning.categories WHERE id=$1::uuid AND parent_id IS NULL)`, parentID).Scan(&valid); err != nil {
		return err
	}
	if !valid {
		return ErrInvalidParent
	}
	return nil
}
func categorySlug(proposed, title string) string {
	value := strings.Trim(strings.ToLower(strings.TrimSpace(proposed)), "-")
	if value != "" {
		return value
	}
	var out strings.Builder
	dash := false
	for _, r := range strings.ToLower(title) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			out.WriteRune(r)
			dash = false
		} else if out.Len() > 0 && !dash {
			out.WriteByte('-')
			dash = true
		}
	}
	value = strings.Trim(out.String(), "-")
	if value == "" {
		value = "category-" + uuid.NewString()[:8]
	}
	return value
}
func categoryHash(values ...any) string {
	encoded, _ := json.Marshal(values)
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}
func categoryUniqueViolation(err error) bool {
	var databaseError *pgconn.PgError
	return errors.As(err, &databaseError) && databaseError.Code == "23505"
}
func categoryForeignKeyViolation(err error) bool {
	var databaseError *pgconn.PgError
	return errors.As(err, &databaseError) && databaseError.Code == "23503"
}
func reserve(ctx context.Context, tx pgx.Tx, scope, key, hash, actorID string) (bool, []byte, error) {
	result, err := tx.Exec(ctx, `INSERT INTO platform.idempotency_keys(scope,idempotency_key,request_hash,owner_public_id,expires_at) VALUES($1,$2,$3,$4::uuid,CURRENT_TIMESTAMP+INTERVAL '24 hours') ON CONFLICT DO NOTHING`, scope, key, hash, actorID)
	if err != nil {
		return false, nil, err
	}
	if result.RowsAffected() == 1 {
		return false, nil, nil
	}
	var storedHash, owner string
	var completed *time.Time
	var response []byte
	if err = tx.QueryRow(ctx, `SELECT request_hash,COALESCE(owner_public_id::text,''),completed_at,response_body FROM platform.idempotency_keys WHERE scope=$1 AND idempotency_key=$2 FOR UPDATE`, scope, key).Scan(&storedHash, &owner, &completed, &response); err != nil {
		return false, nil, err
	}
	if storedHash != hash || owner != actorID || completed == nil {
		return false, nil, ErrIdempotencyConflict
	}
	return true, response, nil
}
func complete(ctx context.Context, tx pgx.Tx, scope, key string, value any) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE platform.idempotency_keys SET response_status=200,response_body=$3::jsonb,completed_at=CURRENT_TIMESTAMP WHERE scope=$1 AND idempotency_key=$2`, scope, key, encoded)
	return err
}
func replayMutation(ctx context.Context, tx pgx.Tx, stored []byte) (MutationReceipt, error) {
	var receipt MutationReceipt
	if err := json.Unmarshal(stored, &receipt); err != nil {
		return receipt, err
	}
	receipt.Reused = true
	if err := tx.Commit(ctx); err != nil {
		return receipt, err
	}
	return receipt, nil
}
func recordCategory(ctx context.Context, tx pgx.Tx, actorID, categoryID, action, event string, enabled bool, parentID string) error {
	changes, _ := json.Marshal(map[string]any{"enabled": enabled, "has_parent": parentID != ""})
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes,context) VALUES($1::uuid,$2,'learning_category',$3,$4::jsonb,'{"contains_private_data":false}'::jsonb)`, actorID, action, categoryID, changes); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata) VALUES('learning_category',$1,$2,jsonb_build_object('category_public_id',$1::text,'enabled',$3::boolean,'has_parent',$4::boolean),'{"contains_private_data":false}'::jsonb)`, categoryID, event, enabled, parentID != "")
	return err
}
