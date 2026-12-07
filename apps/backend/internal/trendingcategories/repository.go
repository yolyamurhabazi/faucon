package trendingcategories

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresRepository struct{ pool *pgxpool.Pool }

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

const trendSelect = `SELECT trend.id::text,trend.legacy_id,trend.category_id::text,COALESCE(translation.title,''),category.slug,trend.icon,trend.color,trend.administration_version,trend.created_at,trend.updated_at
FROM content.trending_categories trend
JOIN learning.categories category ON category.id=trend.category_id
LEFT JOIN LATERAL (SELECT title FROM learning.category_translations value WHERE value.category_id=category.id ORDER BY (value.locale=$1) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true`

func (repository *PostgresRepository) List(ctx context.Context, query Query) (Page, error) {
	query = normalizeQuery(query)
	var total int
	if err := repository.pool.QueryRow(ctx, `SELECT count(*)::int FROM content.trending_categories trend JOIN learning.categories category ON category.id=trend.category_id LEFT JOIN LATERAL (SELECT title FROM learning.category_translations value WHERE value.category_id=category.id ORDER BY (value.locale=$1) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true WHERE ($2='' OR COALESCE(translation.title,'') ILIKE '%'||$2||'%' OR category.slug ILIKE '%'||$2||'%')`, query.Locale, query.Search).Scan(&total); err != nil {
		return Page{}, err
	}
	rows, err := repository.pool.Query(ctx, trendSelect+` WHERE ($2='' OR COALESCE(translation.title,'') ILIKE '%'||$2||'%' OR category.slug ILIKE '%'||$2||'%') ORDER BY trend.created_at DESC,trend.id DESC LIMIT $3 OFFSET $4`, query.Locale, query.Search, query.PerPage, (query.Page-1)*query.PerPage)
	if err != nil {
		return Page{}, err
	}
	defer rows.Close()
	items := make([]TrendingCategory, 0, query.PerPage)
	for rows.Next() {
		item, scanErr := scanTrend(rows)
		if scanErr != nil {
			return Page{}, scanErr
		}
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		return Page{}, err
	}
	last := int(math.Ceil(float64(total) / float64(query.PerPage)))
	if last < 1 {
		last = 1
	}
	return Page{Items: items, Page: PageMetadata{CurrentPage: query.Page, LastPage: last, PerPage: query.PerPage, Total: total}}, nil
}

func (repository *PostgresRepository) Find(ctx context.Context, identifier, locale string) (TrendingCategory, error) {
	item, err := scanTrend(repository.pool.QueryRow(ctx, trendSelect+` WHERE trend.id::text=$2 OR trend.legacy_id::text=$2`, normalizeLocale(locale), identifier))
	if errors.Is(err, pgx.ErrNoRows) {
		return TrendingCategory{}, ErrNotFound
	}
	return item, err
}

func (repository *PostgresRepository) CategoryOptions(ctx context.Context, locale string) ([]CategoryOption, error) {
	rows, err := repository.pool.Query(ctx, `SELECT category.id::text,category.legacy_id,COALESCE(translation.title,''),category.slug,category.enabled FROM learning.categories category LEFT JOIN LATERAL (SELECT title FROM learning.category_translations value WHERE value.category_id=category.id ORDER BY (value.locale=$1) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true ORDER BY category.display_order,lower(COALESCE(translation.title,category.slug)),category.id`, normalizeLocale(locale))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]CategoryOption, 0, 32)
	for rows.Next() {
		var item CategoryOption
		if err = rows.Scan(&item.PublicID, &item.LegacyID, &item.Title, &item.Slug, &item.Enabled); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (repository *PostgresRepository) Create(ctx context.Context, command CreateCommand) (MutationReceipt, error) {
	command.Input = normalizeInput(command.Input)
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, "content.trending_category.create", command.IdempotencyKey, trendHash(command.Input), command.ActorID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if reused {
		return replayMutation(ctx, tx, stored)
	}
	categoryID, err := resolveCategory(ctx, tx, command.Input.CategoryID)
	if err != nil {
		return MutationReceipt{}, err
	}
	var id string
	if err = tx.QueryRow(ctx, `INSERT INTO content.trending_categories(category_id,icon,color,created_by) VALUES($1::uuid,$2,$3,$4::uuid) RETURNING id::text`, categoryID, command.Input.Icon, command.Input.Color, command.ActorID).Scan(&id); err != nil {
		return MutationReceipt{}, err
	}
	if err = recordTrend(ctx, tx, command.ActorID, id, categoryID, "content.trending_category.created", "TrendingCategoryCreated"); err != nil {
		return MutationReceipt{}, err
	}
	item, err := scanTrend(tx.QueryRow(ctx, trendSelect+` WHERE trend.id=$2::uuid`, normalizeLocale(command.Locale), id))
	if err != nil {
		return MutationReceipt{}, err
	}
	receipt := MutationReceipt{Trend: item}
	if err = complete(ctx, tx, "content.trending_category.create", command.IdempotencyKey, receipt); err != nil {
		return MutationReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return MutationReceipt{}, err
	}
	return receipt, nil
}

func (repository *PostgresRepository) Update(ctx context.Context, command UpdateCommand) (MutationReceipt, error) {
	command.Input = normalizeInput(command.Input)
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, "content.trending_category.update", command.IdempotencyKey, trendHash(command.TrendID, command.ExpectedVersion, command.Input), command.ActorID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if reused {
		return replayMutation(ctx, tx, stored)
	}
	var id string
	var version int64
	if err = tx.QueryRow(ctx, `SELECT id::text,administration_version FROM content.trending_categories WHERE id::text=$1 OR legacy_id::text=$1 FOR UPDATE`, command.TrendID).Scan(&id, &version); errors.Is(err, pgx.ErrNoRows) {
		return MutationReceipt{}, ErrNotFound
	} else if err != nil {
		return MutationReceipt{}, err
	}
	if version != command.ExpectedVersion {
		return MutationReceipt{}, ErrVersionConflict
	}
	categoryID, err := resolveCategory(ctx, tx, command.Input.CategoryID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if _, err = tx.Exec(ctx, `UPDATE content.trending_categories SET category_id=$2::uuid,icon=$3,color=$4,administration_version=administration_version+1,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, id, categoryID, command.Input.Icon, command.Input.Color); err != nil {
		return MutationReceipt{}, err
	}
	if err = recordTrend(ctx, tx, command.ActorID, id, categoryID, "content.trending_category.updated", "TrendingCategoryUpdated"); err != nil {
		return MutationReceipt{}, err
	}
	item, err := scanTrend(tx.QueryRow(ctx, trendSelect+` WHERE trend.id=$2::uuid`, normalizeLocale(command.Locale), id))
	if err != nil {
		return MutationReceipt{}, err
	}
	receipt := MutationReceipt{Trend: item}
	if err = complete(ctx, tx, "content.trending_category.update", command.IdempotencyKey, receipt); err != nil {
		return MutationReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return MutationReceipt{}, err
	}
	return receipt, nil
}

func (repository *PostgresRepository) Delete(ctx context.Context, command DeleteCommand) (DeleteReceipt, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return DeleteReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, "content.trending_category.delete", command.IdempotencyKey, trendHash(command.TrendID, command.ExpectedVersion), command.ActorID)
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
	var id, categoryID string
	var version int64
	if err = tx.QueryRow(ctx, `SELECT id::text,category_id::text,administration_version FROM content.trending_categories WHERE id::text=$1 OR legacy_id::text=$1 FOR UPDATE`, command.TrendID).Scan(&id, &categoryID, &version); errors.Is(err, pgx.ErrNoRows) {
		return DeleteReceipt{}, ErrNotFound
	} else if err != nil {
		return DeleteReceipt{}, err
	}
	if version != command.ExpectedVersion {
		return DeleteReceipt{}, ErrVersionConflict
	}
	if err = recordTrend(ctx, tx, command.ActorID, id, categoryID, "content.trending_category.deleted", "TrendingCategoryDeleted"); err != nil {
		return DeleteReceipt{}, err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM content.trending_categories WHERE id=$1::uuid`, id); err != nil {
		return DeleteReceipt{}, err
	}
	receipt := DeleteReceipt{TrendID: id}
	if err = complete(ctx, tx, "content.trending_category.delete", command.IdempotencyKey, receipt); err != nil {
		return DeleteReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return DeleteReceipt{}, err
	}
	return receipt, nil
}

type rowScanner interface{ Scan(...any) error }

func scanTrend(row rowScanner) (TrendingCategory, error) {
	var item TrendingCategory
	err := row.Scan(&item.PublicID, &item.LegacyID, &item.CategoryID, &item.CategoryName, &item.CategorySlug, &item.Icon, &item.Color, &item.Version, &item.CreatedAt, &item.UpdatedAt)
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
func normalizeInput(input Input) Input {
	input.CategoryID = strings.TrimSpace(input.CategoryID)
	input.Icon = strings.TrimSpace(input.Icon)
	input.Color = strings.ToUpper(strings.TrimSpace(input.Color))
	return input
}
func resolveCategory(ctx context.Context, tx pgx.Tx, identifier string) (string, error) {
	var id string
	if err := tx.QueryRow(ctx, `SELECT id::text FROM learning.categories WHERE id::text=$1 OR legacy_id::text=$1`, identifier).Scan(&id); errors.Is(err, pgx.ErrNoRows) {
		return "", ErrInvalidCategory
	} else if err != nil {
		return "", err
	}
	return id, nil
}
func trendHash(values ...any) string {
	encoded, _ := json.Marshal(values)
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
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
func recordTrend(ctx context.Context, tx pgx.Tx, actorID, trendID, categoryID, action, event string) error {
	changes, _ := json.Marshal(map[string]string{"category_public_id": categoryID})
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes,context) VALUES($1::uuid,$2,'trending_category',$3,$4::jsonb,'{"contains_private_data":false}'::jsonb)`, actorID, action, trendID, changes); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata) VALUES('trending_category',$1,$2,jsonb_build_object('trend_public_id',$1::text,'category_public_id',$3::text),'{"contains_private_data":false}'::jsonb)`, trendID, event, categoryID)
	return err
}
