package productbadgeadministration

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresRepository struct{ pool *pgxpool.Pool }

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (repository *PostgresRepository) List(ctx context.Context, query Query) (Page, error) {
	query = normalizeQuery(query)
	search := "%" + query.Search + "%"
	var enabled any
	if query.Enabled != nil {
		enabled = *query.Enabled
	}
	var total int
	if err := repository.pool.QueryRow(ctx, `SELECT count(*)::int FROM commerce.product_badges badge LEFT JOIN LATERAL (SELECT title FROM commerce.product_badge_translations WHERE badge_id=badge.id ORDER BY (locale=$1) DESC,(locale='fr') DESC,(locale='en') DESC,locale LIMIT 1) translation ON true WHERE ($2='' OR COALESCE(translation.title,'') ILIKE $3) AND ($4::boolean IS NULL OR badge.enabled=$4)`, query.Locale, query.Search, search, enabled).Scan(&total); err != nil {
		return Page{}, err
	}
	rows, err := repository.pool.Query(ctx, badgeSelect+` WHERE ($2='' OR COALESCE(translation.title,'') ILIKE $3) AND ($4::boolean IS NULL OR badge.enabled=$4) ORDER BY badge.created_at DESC,badge.id DESC LIMIT $5 OFFSET $6`, query.Locale, query.Search, search, enabled, query.PerPage, (query.Page-1)*query.PerPage)
	if err != nil {
		return Page{}, err
	}
	defer rows.Close()
	items := make([]Badge, 0, query.PerPage)
	for rows.Next() {
		item, scanErr := scanBadge(rows)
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

func (repository *PostgresRepository) Find(ctx context.Context, badgeID, locale string) (Badge, error) {
	item, err := findBadge(ctx, repository.pool, badgeID, locale)
	if errors.Is(err, pgx.ErrNoRows) {
		return Badge{}, ErrNotFound
	}
	if err != nil {
		return Badge{}, err
	}
	contents, err := repository.listContents(ctx, badgeID, locale)
	if err != nil {
		return Badge{}, err
	}
	item.Contents = contents
	return item, nil
}

func (repository *PostgresRepository) Create(ctx context.Context, command CreateCommand) (MutationReceipt, error) {
	hash := hashRequest(command.Input)
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, "commerce.product_badge.create", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if reused {
		return replayMutation(ctx, tx, stored)
	}
	var badgeID string
	if err := tx.QueryRow(ctx, `INSERT INTO commerce.product_badges(icon,foreground_color,background_color,enabled,starts_at,ends_at,created_by) VALUES(NULLIF($1,''),$2,$3,$4,$5,$6,$7::uuid) RETURNING id::text`, command.Input.Icon, command.Input.Color, command.Input.Background, command.Input.Enabled, command.Input.StartsAt, command.Input.EndsAt, command.ActorID).Scan(&badgeID); err != nil {
		return MutationReceipt{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO commerce.product_badge_translations(badge_id,locale,title) VALUES($1::uuid,$2,$3)`, badgeID, command.Input.Locale, command.Input.Title); err != nil {
		return MutationReceipt{}, err
	}
	if err := recordBadge(ctx, tx, command.ActorID, badgeID, "commerce.product_badge.created", "ProductBadgeCreated", command.Input.Enabled); err != nil {
		return MutationReceipt{}, err
	}
	badge, err := findBadge(ctx, tx, badgeID, command.Input.Locale)
	if err != nil {
		return MutationReceipt{}, err
	}
	receipt := MutationReceipt{Badge: badge}
	if err := complete(ctx, tx, "commerce.product_badge.create", command.IdempotencyKey, receipt); err != nil {
		return MutationReceipt{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return MutationReceipt{}, err
	}
	return receipt, nil
}

func (repository *PostgresRepository) Update(ctx context.Context, command UpdateCommand) (MutationReceipt, error) {
	hash := hashRequest(struct {
		BadgeID string
		Version int64
		Input   BadgeInput
	}{command.BadgeID, command.ExpectedVersion, command.Input})
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, "commerce.product_badge.update", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if reused {
		return replayMutation(ctx, tx, stored)
	}
	var current int64
	if err := tx.QueryRow(ctx, `SELECT administration_version FROM commerce.product_badges WHERE id=$1::uuid FOR UPDATE`, command.BadgeID).Scan(&current); errors.Is(err, pgx.ErrNoRows) {
		return MutationReceipt{}, ErrNotFound
	} else if err != nil {
		return MutationReceipt{}, err
	}
	if current != command.ExpectedVersion {
		return MutationReceipt{}, ErrVersionConflict
	}
	if _, err := tx.Exec(ctx, `UPDATE commerce.product_badges SET icon=NULLIF($2,''),foreground_color=$3,background_color=$4,enabled=$5,starts_at=$6,ends_at=$7,administration_version=administration_version+1,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, command.BadgeID, command.Input.Icon, command.Input.Color, command.Input.Background, command.Input.Enabled, command.Input.StartsAt, command.Input.EndsAt); err != nil {
		return MutationReceipt{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO commerce.product_badge_translations(badge_id,locale,title) VALUES($1::uuid,$2,$3) ON CONFLICT(badge_id,locale) DO UPDATE SET title=EXCLUDED.title`, command.BadgeID, command.Input.Locale, command.Input.Title); err != nil {
		return MutationReceipt{}, err
	}
	if err := recordBadge(ctx, tx, command.ActorID, command.BadgeID, "commerce.product_badge.updated", "ProductBadgeUpdated", command.Input.Enabled); err != nil {
		return MutationReceipt{}, err
	}
	badge, err := findBadge(ctx, tx, command.BadgeID, command.Input.Locale)
	if err != nil {
		return MutationReceipt{}, err
	}
	receipt := MutationReceipt{Badge: badge}
	if err := complete(ctx, tx, "commerce.product_badge.update", command.IdempotencyKey, receipt); err != nil {
		return MutationReceipt{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return MutationReceipt{}, err
	}
	return receipt, nil
}

func (repository *PostgresRepository) Delete(ctx context.Context, command DeleteCommand) (DeleteReceipt, error) {
	hash := hashRequest(struct {
		BadgeID string
		Version int64
	}{command.BadgeID, command.ExpectedVersion})
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return DeleteReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, "commerce.product_badge.delete", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return DeleteReceipt{}, err
	}
	if reused {
		var receipt DeleteReceipt
		if err := json.Unmarshal(stored, &receipt); err != nil {
			return DeleteReceipt{}, err
		}
		receipt.Reused = true
		if err := tx.Commit(ctx); err != nil {
			return DeleteReceipt{}, err
		}
		return receipt, nil
	}
	var version int64
	var enabled bool
	if err := tx.QueryRow(ctx, `SELECT administration_version,enabled FROM commerce.product_badges WHERE id=$1::uuid FOR UPDATE`, command.BadgeID).Scan(&version, &enabled); errors.Is(err, pgx.ErrNoRows) {
		return DeleteReceipt{}, ErrNotFound
	} else if err != nil {
		return DeleteReceipt{}, err
	}
	if version != command.ExpectedVersion {
		return DeleteReceipt{}, ErrVersionConflict
	}
	if err := recordBadge(ctx, tx, command.ActorID, command.BadgeID, "commerce.product_badge.deleted", "ProductBadgeDeleted", enabled); err != nil {
		return DeleteReceipt{}, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM commerce.product_badges WHERE id=$1::uuid`, command.BadgeID); err != nil {
		return DeleteReceipt{}, err
	}
	receipt := DeleteReceipt{BadgeID: command.BadgeID}
	if err := complete(ctx, tx, "commerce.product_badge.delete", command.IdempotencyKey, receipt); err != nil {
		return DeleteReceipt{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return DeleteReceipt{}, err
	}
	return receipt, nil
}

func (repository *PostgresRepository) Options(ctx context.Context, contentType, search, locale string) ([]Option, error) {
	query, ok := optionQueries[contentType]
	if !ok {
		return nil, ErrTargetNotFound
	}
	rows, err := repository.pool.Query(ctx, query, locale, search, "%"+search+"%", nil)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanOptions(rows)
}

func (repository *PostgresRepository) AddContent(ctx context.Context, command ContentCommand) (ContentReceipt, error) {
	hash := hashRequest(struct{ BadgeID, Type, TargetID string }{command.BadgeID, command.Type, command.TargetID})
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return ContentReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, "commerce.product_badge.content.create", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return ContentReceipt{}, err
	}
	if reused {
		var receipt ContentReceipt
		if err := json.Unmarshal(stored, &receipt); err != nil {
			return ContentReceipt{}, err
		}
		receipt.Reused = true
		if err := tx.Commit(ctx); err != nil {
			return ContentReceipt{}, err
		}
		return receipt, nil
	}
	var locked string
	if err := tx.QueryRow(ctx, `SELECT id::text FROM commerce.product_badges WHERE id=$1::uuid FOR KEY SHARE`, command.BadgeID).Scan(&locked); errors.Is(err, pgx.ErrNoRows) {
		return ContentReceipt{}, ErrNotFound
	} else if err != nil {
		return ContentReceipt{}, err
	}
	option, err := findOption(ctx, tx, command.Type, command.TargetID, "fr")
	if errors.Is(err, pgx.ErrNoRows) {
		return ContentReceipt{}, ErrTargetNotFound
	} else if err != nil {
		return ContentReceipt{}, err
	}
	var content Content
	content.Type = command.Type
	content.TargetID = command.TargetID
	content.Title = option.Title
	if err := tx.QueryRow(ctx, `INSERT INTO commerce.product_badge_contents(badge_id,content_type,target_id,created_by) VALUES($1::uuid,$2,$3::uuid,$4::uuid) RETURNING id::text,created_at`, command.BadgeID, command.Type, command.TargetID, command.ActorID).Scan(&content.PublicID, &content.CreatedAt); duplicate(err) {
		return ContentReceipt{}, ErrDuplicateContent
	} else if err != nil {
		return ContentReceipt{}, err
	}
	if err := recordContent(ctx, tx, command.ActorID, command.BadgeID, content.PublicID, command.Type, command.TargetID, "commerce.product_badge.content_added", "ProductBadgeContentAdded"); err != nil {
		return ContentReceipt{}, err
	}
	receipt := ContentReceipt{Content: content}
	if err := complete(ctx, tx, "commerce.product_badge.content.create", command.IdempotencyKey, receipt); err != nil {
		return ContentReceipt{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ContentReceipt{}, err
	}
	return receipt, nil
}

func (repository *PostgresRepository) DeleteContent(ctx context.Context, command DeleteContentCommand) (DeleteContentReceipt, error) {
	hash := hashRequest(struct{ BadgeID, ContentID string }{command.BadgeID, command.ContentID})
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return DeleteContentReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, "commerce.product_badge.content.delete", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return DeleteContentReceipt{}, err
	}
	if reused {
		var receipt DeleteContentReceipt
		if err := json.Unmarshal(stored, &receipt); err != nil {
			return DeleteContentReceipt{}, err
		}
		receipt.Reused = true
		if err := tx.Commit(ctx); err != nil {
			return DeleteContentReceipt{}, err
		}
		return receipt, nil
	}
	var contentType, targetID string
	if err := tx.QueryRow(ctx, `SELECT content_type,target_id::text FROM commerce.product_badge_contents WHERE id=$1::uuid AND badge_id=$2::uuid FOR UPDATE`, command.ContentID, command.BadgeID).Scan(&contentType, &targetID); errors.Is(err, pgx.ErrNoRows) {
		return DeleteContentReceipt{}, ErrContentNotFound
	} else if err != nil {
		return DeleteContentReceipt{}, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM commerce.product_badge_contents WHERE id=$1::uuid`, command.ContentID); err != nil {
		return DeleteContentReceipt{}, err
	}
	if err := recordContent(ctx, tx, command.ActorID, command.BadgeID, command.ContentID, contentType, targetID, "commerce.product_badge.content_removed", "ProductBadgeContentRemoved"); err != nil {
		return DeleteContentReceipt{}, err
	}
	receipt := DeleteContentReceipt{ContentID: command.ContentID, BadgeID: command.BadgeID}
	if err := complete(ctx, tx, "commerce.product_badge.content.delete", command.IdempotencyKey, receipt); err != nil {
		return DeleteContentReceipt{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return DeleteContentReceipt{}, err
	}
	return receipt, nil
}

func (repository *PostgresRepository) listContents(ctx context.Context, badgeID, locale string) ([]Content, error) {
	rows, err := repository.pool.Query(ctx, `
		SELECT item.id::text,
		       item.content_type,
		       item.target_id::text,
		       COALESCE(
		         CASE item.content_type
		           WHEN 'course' THEN (
		             SELECT translation.title
		             FROM learning.course_translations translation
		             WHERE translation.course_id=item.target_id
		             ORDER BY (translation.locale=$2) DESC,(translation.locale='fr') DESC,(translation.locale='en') DESC,translation.locale
		             LIMIT 1
		           )
		           WHEN 'bundle' THEN (
		             SELECT translation.title
		             FROM learning.bundle_translations translation
		             WHERE translation.bundle_id=item.target_id
		             ORDER BY (translation.locale=$2) DESC,(translation.locale='fr') DESC,(translation.locale='en') DESC,translation.locale
		             LIMIT 1
		           )
		           WHEN 'product' THEN (
		             SELECT translation.title
		             FROM commerce.product_translations translation
		             WHERE translation.product_id=item.target_id
		             ORDER BY (translation.locale=$2) DESC,(translation.locale='fr') DESC,(translation.locale='en') DESC,translation.locale
		             LIMIT 1
		           )
		           WHEN 'blog_article' THEN (
		             SELECT translation.title
		             FROM community.blog_post_translations translation
		             WHERE translation.post_id=item.target_id
		             ORDER BY (translation.locale=$2) DESC,(translation.locale='fr') DESC,(translation.locale='en') DESC,translation.locale
		             LIMIT 1
		           )
		           WHEN 'upcoming_course' THEN (
		             SELECT translation.title
		             FROM learning.upcoming_course_translations translation
		             WHERE translation.upcoming_course_id=item.target_id
		             ORDER BY (translation.locale=$2) DESC,(translation.locale='fr') DESC,(translation.locale='en') DESC,translation.locale
		             LIMIT 1
		           )
		           WHEN 'event' THEN (
		             SELECT translation.title
		             FROM community.event_translations translation
		             WHERE translation.event_id=item.target_id
		             ORDER BY (translation.locale=$2) DESC,(translation.locale='fr') DESC,(translation.locale='en') DESC,translation.locale
		             LIMIT 1
		           )
		         END,
		         'Contenu indisponible'
		       ),
		       item.created_at
		FROM commerce.product_badge_contents item
		WHERE item.badge_id=$1::uuid
		ORDER BY item.created_at DESC,item.id`, badgeID, locale)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]Content, 0, 16)
	for rows.Next() {
		var item Content
		if err := rows.Scan(&item.PublicID, &item.Type, &item.TargetID, &item.Title, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

const badgeSelect = `SELECT badge.id::text,COALESCE(translation.title,''),COALESCE(badge.icon,''),badge.foreground_color,badge.background_color,badge.enabled,(badge.enabled AND (badge.starts_at IS NULL OR badge.starts_at<=CURRENT_TIMESTAMP) AND (badge.ends_at IS NULL OR badge.ends_at>CURRENT_TIMESTAMP)),badge.starts_at,badge.ends_at,badge.administration_version,(SELECT count(*)::int FROM commerce.product_badge_contents content WHERE content.badge_id=badge.id),COALESCE(translation.locale,''),badge.created_at,badge.updated_at FROM commerce.product_badges badge LEFT JOIN LATERAL(SELECT locale,title FROM commerce.product_badge_translations candidate WHERE candidate.badge_id=badge.id ORDER BY(candidate.locale=$1)DESC,(candidate.locale='fr')DESC,(candidate.locale='en')DESC,candidate.locale LIMIT 1)translation ON true`

type rowScanner interface{ Scan(...any) error }
type queryRower interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func scanBadge(row rowScanner) (Badge, error) {
	var item Badge
	err := row.Scan(&item.PublicID, &item.Title, &item.Icon, &item.Color, &item.Background, &item.Enabled, &item.Active, &item.StartsAt, &item.EndsAt, &item.Version, &item.ContentCount, &item.TranslationFor, &item.CreatedAt, &item.UpdatedAt)
	return item, err
}
func findBadge(ctx context.Context, source queryRower, id, locale string) (Badge, error) {
	return scanBadge(source.QueryRow(ctx, badgeSelect+` WHERE badge.id=$2::uuid`, locale, id))
}
func normalizeQuery(query Query) Query {
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PerPage < 1 {
		query.PerPage = 12
	}
	if query.PerPage > 100 {
		query.PerPage = 100
	}
	if query.Locale == "" {
		query.Locale = "fr"
	}
	return query
}

const optionSelect = `SELECT target.id::text,COALESCE(translation.title,''),target.status FROM `

var optionQueries = map[string]string{
	"course":          optionSelect + `learning.courses target LEFT JOIN LATERAL(SELECT title FROM learning.course_translations WHERE course_id=target.id ORDER BY(locale=$1)DESC,(locale='fr')DESC,(locale='en')DESC,locale LIMIT 1)translation ON true WHERE target.deleted_at IS NULL AND ($2='' OR COALESCE(translation.title,'') ILIKE $3) AND ($4::uuid IS NULL OR target.id=$4::uuid) ORDER BY translation.title LIMIT 40`,
	"bundle":          optionSelect + `learning.bundles target LEFT JOIN LATERAL(SELECT title FROM learning.bundle_translations WHERE bundle_id=target.id ORDER BY(locale=$1)DESC,(locale='fr')DESC,(locale='en')DESC,locale LIMIT 1)translation ON true WHERE target.deleted_at IS NULL AND ($2='' OR COALESCE(translation.title,'') ILIKE $3) AND ($4::uuid IS NULL OR target.id=$4::uuid) ORDER BY translation.title LIMIT 40`,
	"product":         optionSelect + `commerce.products target LEFT JOIN LATERAL(SELECT title FROM commerce.product_translations WHERE product_id=target.id ORDER BY(locale=$1)DESC,(locale='fr')DESC,(locale='en')DESC,locale LIMIT 1)translation ON true WHERE target.deleted_at IS NULL AND ($2='' OR COALESCE(translation.title,'') ILIKE $3) AND ($4::uuid IS NULL OR target.id=$4::uuid) ORDER BY translation.title LIMIT 40`,
	"blog_article":    optionSelect + `community.blog_posts target LEFT JOIN LATERAL(SELECT title FROM community.blog_post_translations WHERE post_id=target.id ORDER BY(locale=$1)DESC,(locale='fr')DESC,(locale='en')DESC,locale LIMIT 1)translation ON true WHERE target.deleted_at IS NULL AND ($2='' OR COALESCE(translation.title,'') ILIKE $3) AND ($4::uuid IS NULL OR target.id=$4::uuid) ORDER BY translation.title LIMIT 40`,
	"upcoming_course": optionSelect + `learning.upcoming_courses target LEFT JOIN LATERAL(SELECT title FROM learning.upcoming_course_translations WHERE upcoming_course_id=target.id ORDER BY(locale=$1)DESC,(locale='fr')DESC,(locale='en')DESC,locale LIMIT 1)translation ON true WHERE target.deleted_at IS NULL AND ($2='' OR COALESCE(translation.title,'') ILIKE $3) AND ($4::uuid IS NULL OR target.id=$4::uuid) ORDER BY translation.title LIMIT 40`,
	"event":           optionSelect + `community.events target LEFT JOIN LATERAL(SELECT title FROM community.event_translations WHERE event_id=target.id ORDER BY(locale=$1)DESC,(locale='fr')DESC,(locale='en')DESC,locale LIMIT 1)translation ON true WHERE target.deleted_at IS NULL AND ($2='' OR COALESCE(translation.title,'') ILIKE $3) AND ($4::uuid IS NULL OR target.id=$4::uuid) ORDER BY translation.title LIMIT 40`,
}

func scanOptions(rows pgx.Rows) ([]Option, error) {
	items := make([]Option, 0, 40)
	for rows.Next() {
		var item Option
		if err := rows.Scan(&item.PublicID, &item.Title, &item.Status); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
func findOption(ctx context.Context, source queryRower, kind, id, locale string) (Option, error) {
	query, ok := optionQueries[kind]
	if !ok {
		return Option{}, pgx.ErrNoRows
	}
	var item Option
	err := source.QueryRow(ctx, query, locale, "", "%", id).Scan(&item.PublicID, &item.Title, &item.Status)
	return item, err
}

func hashRequest(value any) string {
	encoded, _ := json.Marshal(value)
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}
func reserve(ctx context.Context, tx pgx.Tx, scope, key, hash, actorID string) (bool, []byte, error) {
	result, err := tx.Exec(ctx, `INSERT INTO platform.idempotency_keys(scope,idempotency_key,request_hash,owner_public_id,expires_at)VALUES($1,$2,$3,$4::uuid,CURRENT_TIMESTAMP+INTERVAL '24 hours')ON CONFLICT DO NOTHING`, scope, key, hash, actorID)
	if err != nil {
		return false, nil, err
	}
	if result.RowsAffected() == 1 {
		return false, nil, nil
	}
	var storedHash, owner string
	var completed *time.Time
	var response []byte
	if err := tx.QueryRow(ctx, `SELECT request_hash,COALESCE(owner_public_id::text,''),completed_at,response_body FROM platform.idempotency_keys WHERE scope=$1 AND idempotency_key=$2 FOR UPDATE`, scope, key).Scan(&storedHash, &owner, &completed, &response); err != nil {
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
func recordBadge(ctx context.Context, tx pgx.Tx, actorID, badgeID, action, event string, enabled bool) error {
	changes, _ := json.Marshal(map[string]bool{"enabled": enabled})
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes,context)VALUES($1::uuid,$2,'product_badge',$3,$4::jsonb,'{"contains_private_data":false}'::jsonb)`, actorID, action, badgeID, changes); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata)VALUES('product_badge',$1,$2,jsonb_build_object('product_badge_public_id',$1::text,'enabled',$3::boolean),'{"contains_private_data":false}'::jsonb)`, badgeID, event, enabled)
	return err
}
func recordContent(ctx context.Context, tx pgx.Tx, actorID, badgeID, contentID, kind, targetID, action, event string) error {
	changes, _ := json.Marshal(map[string]string{"product_badge_public_id": badgeID, "content_type": kind, "target_public_id": targetID})
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes,context)VALUES($1::uuid,$2,'product_badge_content',$3,$4::jsonb,'{"contains_private_data":false}'::jsonb)`, actorID, action, contentID, changes); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata)VALUES('product_badge_content',$1,$2,jsonb_build_object('content_public_id',$1::text,'product_badge_public_id',$3::text,'content_type',$4::text,'target_public_id',$5::text),'{"contains_private_data":false}'::jsonb)`, contentID, event, badgeID, kind, targetID)
	return err
}
func duplicate(err error) bool {
	var databaseError *pgconn.PgError
	return errors.As(err, &databaseError) && databaseError.Code == "23505"
}
