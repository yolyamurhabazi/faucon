package coursefilters

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresRepository struct{ pool *pgxpool.Pool }

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

const filterSelect = `SELECT filter.id::text,filter.legacy_id,filter.category_id::text,COALESCE(category_translation.title,''),category.slug,COALESCE(translation.locale,$1),COALESCE(translation.title,''),filter.administration_version,
(SELECT count(*)::int FROM learning.course_filter_options value WHERE value.filter_id=filter.id),
(SELECT count(*)::int FROM learning.course_filter_options option WHERE option.filter_id=filter.id AND ((SELECT count(*) FROM learning.course_filter_course_options value WHERE value.option_id=option.id)+(SELECT count(*) FROM learning.course_filter_bundle_options value WHERE value.option_id=option.id)+(SELECT count(*) FROM learning.course_filter_upcoming_options value WHERE value.option_id=option.id)+(SELECT count(*) FROM community.event_filter_options value WHERE value.filter_option_id=option.id))>0),
COALESCE((SELECT jsonb_agg(jsonb_build_object('public_id',rows.id::text,'legacy_id',rows.legacy_id,'display_order',rows.display_order,'title',rows.title,'usage_count',rows.usage_count) ORDER BY rows.display_order,rows.id) FROM (SELECT option.id,option.legacy_id,option.display_order,COALESCE(option_translation.title,'') title,((SELECT count(*) FROM learning.course_filter_course_options value WHERE value.option_id=option.id)+(SELECT count(*) FROM learning.course_filter_bundle_options value WHERE value.option_id=option.id)+(SELECT count(*) FROM learning.course_filter_upcoming_options value WHERE value.option_id=option.id)+(SELECT count(*) FROM community.event_filter_options value WHERE value.filter_option_id=option.id))::int usage_count FROM learning.course_filter_options option LEFT JOIN LATERAL (SELECT title FROM learning.course_filter_option_translations value WHERE value.option_id=option.id ORDER BY (value.locale=$1) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) option_translation ON true WHERE option.filter_id=filter.id) rows),'[]'::jsonb),
filter.created_at,filter.updated_at
FROM learning.course_filters filter
JOIN learning.categories category ON category.id=filter.category_id
LEFT JOIN LATERAL (SELECT locale,title FROM learning.course_filter_translations value WHERE value.filter_id=filter.id ORDER BY (value.locale=$1) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true
LEFT JOIN LATERAL (SELECT title FROM learning.category_translations value WHERE value.category_id=category.id ORDER BY (value.locale=$1) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) category_translation ON true`

func (repository *PostgresRepository) List(ctx context.Context, query Query) (Page, error) {
	query = normalizeQuery(query)
	var total int
	if err := repository.pool.QueryRow(ctx, `SELECT count(*)::int FROM learning.course_filters filter JOIN learning.categories category ON category.id=filter.category_id LEFT JOIN LATERAL (SELECT title FROM learning.course_filter_translations value WHERE value.filter_id=filter.id ORDER BY (value.locale=$1) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true LEFT JOIN LATERAL (SELECT title FROM learning.category_translations value WHERE value.category_id=category.id ORDER BY (value.locale=$1) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) category_translation ON true WHERE ($2='' OR COALESCE(translation.title,'') ILIKE '%'||$2||'%' OR COALESCE(category_translation.title,'') ILIKE '%'||$2||'%') AND ($3='' OR category.id::text=$3 OR category.legacy_id::text=$3)`, query.Locale, query.Search, query.CategoryID).Scan(&total); err != nil {
		return Page{}, err
	}
	rows, err := repository.pool.Query(ctx, filterSelect+` WHERE ($2='' OR COALESCE(translation.title,'') ILIKE '%'||$2||'%' OR COALESCE(category_translation.title,'') ILIKE '%'||$2||'%') AND ($3='' OR category.id::text=$3 OR category.legacy_id::text=$3) ORDER BY filter.updated_at DESC,filter.id DESC LIMIT $4 OFFSET $5`, query.Locale, query.Search, query.CategoryID, query.PerPage, (query.Page-1)*query.PerPage)
	if err != nil {
		return Page{}, err
	}
	defer rows.Close()
	items := make([]Filter, 0, query.PerPage)
	for rows.Next() {
		item, scanErr := scanFilter(rows)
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

func (repository *PostgresRepository) Find(ctx context.Context, identifier, locale string) (Filter, error) {
	item, err := scanFilter(repository.pool.QueryRow(ctx, filterSelect+` WHERE filter.id::text=$2 OR filter.legacy_id::text=$2`, normalizeLocale(locale), identifier))
	if errors.Is(err, pgx.ErrNoRows) {
		return Filter{}, ErrNotFound
	}
	return item, err
}

func (repository *PostgresRepository) CategoryOptions(ctx context.Context, locale string) ([]CategoryOption, error) {
	rows, err := repository.pool.Query(ctx, `SELECT category.id::text,category.legacy_id,COALESCE(translation.title,''),category.slug,category.enabled FROM learning.categories category LEFT JOIN LATERAL (SELECT title FROM learning.category_translations value WHERE value.category_id=category.id ORDER BY (value.locale=$1) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true ORDER BY category.parent_id NULLS FIRST,category.display_order,translation.title`, normalizeLocale(locale))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]CategoryOption, 0)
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
	hash := filterHash(command.Input)
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, "learning.course_filter.create", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if reused {
		return replayMutation(ctx, tx, stored)
	}
	if err = validateCategory(ctx, tx, command.Input.CategoryID); err != nil {
		return MutationReceipt{}, err
	}
	var id string
	err = tx.QueryRow(ctx, `INSERT INTO learning.course_filters(category_id,created_by) VALUES($1::uuid,$2::uuid) RETURNING id::text`, command.Input.CategoryID, command.ActorID).Scan(&id)
	if err != nil {
		return MutationReceipt{}, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO learning.course_filter_translations(filter_id,locale,title) VALUES($1::uuid,$2,$3)`, id, command.Input.Locale, command.Input.Title); err != nil {
		return MutationReceipt{}, err
	}
	if err = syncOptions(ctx, tx, id, command.Input.Locale, command.Input.Options); err != nil {
		return MutationReceipt{}, err
	}
	if err = recordFilter(ctx, tx, command.ActorID, id, "learning.course_filter.created", "CourseFilterCreated", len(command.Input.Options)); err != nil {
		return MutationReceipt{}, err
	}
	item, err := scanFilter(tx.QueryRow(ctx, filterSelect+` WHERE filter.id=$2::uuid`, command.Input.Locale, id))
	if err != nil {
		return MutationReceipt{}, err
	}
	receipt := MutationReceipt{Filter: item}
	if err = complete(ctx, tx, "learning.course_filter.create", command.IdempotencyKey, receipt); err != nil {
		return MutationReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return MutationReceipt{}, err
	}
	return receipt, nil
}

func (repository *PostgresRepository) Update(ctx context.Context, command UpdateCommand) (MutationReceipt, error) {
	hash := filterHash(command.FilterID, command.ExpectedVersion, command.Input)
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, "learning.course_filter.update", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if reused {
		return replayMutation(ctx, tx, stored)
	}
	var id string
	var version int64
	if err = tx.QueryRow(ctx, `SELECT id::text,administration_version FROM learning.course_filters WHERE id::text=$1 OR legacy_id::text=$1 FOR UPDATE`, command.FilterID).Scan(&id, &version); errors.Is(err, pgx.ErrNoRows) {
		return MutationReceipt{}, ErrNotFound
	} else if err != nil {
		return MutationReceipt{}, err
	}
	if version != command.ExpectedVersion {
		return MutationReceipt{}, ErrVersionConflict
	}
	if err = validateCategory(ctx, tx, command.Input.CategoryID); err != nil {
		return MutationReceipt{}, err
	}
	if _, err = tx.Exec(ctx, `SET CONSTRAINTS learning.course_filter_options_order_unique DEFERRED`); err != nil {
		return MutationReceipt{}, err
	}
	if _, err = tx.Exec(ctx, `UPDATE learning.course_filters SET category_id=$2::uuid,administration_version=administration_version+1,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, id, command.Input.CategoryID); err != nil {
		return MutationReceipt{}, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO learning.course_filter_translations(filter_id,locale,title) VALUES($1::uuid,$2,$3) ON CONFLICT(filter_id,locale) DO UPDATE SET title=EXCLUDED.title`, id, command.Input.Locale, command.Input.Title); err != nil {
		return MutationReceipt{}, err
	}
	if err = syncOptions(ctx, tx, id, command.Input.Locale, command.Input.Options); err != nil {
		return MutationReceipt{}, err
	}
	if err = recordFilter(ctx, tx, command.ActorID, id, "learning.course_filter.updated", "CourseFilterUpdated", len(command.Input.Options)); err != nil {
		return MutationReceipt{}, err
	}
	item, err := scanFilter(tx.QueryRow(ctx, filterSelect+` WHERE filter.id=$2::uuid`, command.Input.Locale, id))
	if err != nil {
		return MutationReceipt{}, err
	}
	receipt := MutationReceipt{Filter: item}
	if err = complete(ctx, tx, "learning.course_filter.update", command.IdempotencyKey, receipt); err != nil {
		return MutationReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return MutationReceipt{}, err
	}
	return receipt, nil
}

func (repository *PostgresRepository) Delete(ctx context.Context, command DeleteCommand) (DeleteReceipt, error) {
	hash := filterHash(command.FilterID, command.ExpectedVersion)
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return DeleteReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, "learning.course_filter.delete", command.IdempotencyKey, hash, command.ActorID)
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
	if err = tx.QueryRow(ctx, `SELECT id::text,administration_version FROM learning.course_filters WHERE id::text=$1 OR legacy_id::text=$1 FOR UPDATE`, command.FilterID).Scan(&id, &version); errors.Is(err, pgx.ErrNoRows) {
		return DeleteReceipt{}, ErrNotFound
	} else if err != nil {
		return DeleteReceipt{}, err
	}
	if version != command.ExpectedVersion {
		return DeleteReceipt{}, ErrVersionConflict
	}
	usage, err := filterUsage(ctx, tx, id)
	if err != nil {
		return DeleteReceipt{}, err
	}
	if usage > 0 {
		return DeleteReceipt{}, ErrFilterInUse
	}
	var optionCount int
	if err = tx.QueryRow(ctx, `SELECT count(*)::int FROM learning.course_filter_options WHERE filter_id=$1::uuid`, id).Scan(&optionCount); err != nil {
		return DeleteReceipt{}, err
	}
	if err = recordFilter(ctx, tx, command.ActorID, id, "learning.course_filter.deleted", "CourseFilterDeleted", optionCount); err != nil {
		return DeleteReceipt{}, err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM learning.course_filters WHERE id=$1::uuid`, id); err != nil {
		return DeleteReceipt{}, err
	}
	receipt := DeleteReceipt{FilterID: id}
	if err = complete(ctx, tx, "learning.course_filter.delete", command.IdempotencyKey, receipt); err != nil {
		return DeleteReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return DeleteReceipt{}, err
	}
	return receipt, nil
}

func syncOptions(ctx context.Context, tx pgx.Tx, filterID, locale string, inputs []OptionInput) error {
	rows, err := tx.Query(ctx, `SELECT id::text FROM learning.course_filter_options WHERE filter_id=$1::uuid FOR UPDATE`, filterID)
	if err != nil {
		return err
	}
	existing := map[string]bool{}
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		existing[id] = true
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	kept := map[string]bool{}
	for index, input := range inputs {
		order := index + 1
		title := strings.TrimSpace(input.Title)
		if title == "" {
			return ErrInvalidOption
		}
		if input.PublicID == "" {
			var id string
			if err = tx.QueryRow(ctx, `INSERT INTO learning.course_filter_options(filter_id,display_order) VALUES($1::uuid,$2) RETURNING id::text`, filterID, order).Scan(&id); err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, `INSERT INTO learning.course_filter_option_translations(option_id,locale,title) VALUES($1::uuid,$2,$3)`, id, locale, title); err != nil {
				return err
			}
			kept[id] = true
			continue
		}
		if uuid.Validate(input.PublicID) != nil || !existing[input.PublicID] || kept[input.PublicID] {
			return ErrInvalidOption
		}
		kept[input.PublicID] = true
		if _, err = tx.Exec(ctx, `UPDATE learning.course_filter_options SET display_order=$2,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, input.PublicID, order); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO learning.course_filter_option_translations(option_id,locale,title) VALUES($1::uuid,$2,$3) ON CONFLICT(option_id,locale) DO UPDATE SET title=EXCLUDED.title`, input.PublicID, locale, title); err != nil {
			return err
		}
	}
	for id := range existing {
		if kept[id] {
			continue
		}
		usage, usageErr := optionUsage(ctx, tx, id)
		if usageErr != nil {
			return usageErr
		}
		if usage > 0 {
			return ErrFilterInUse
		}
		if _, err = tx.Exec(ctx, `DELETE FROM learning.course_filter_options WHERE id=$1::uuid`, id); err != nil {
			return err
		}
	}
	return nil
}

func validateCategory(ctx context.Context, tx pgx.Tx, id string) error {
	if uuid.Validate(id) != nil {
		return ErrInvalidCategory
	}
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM learning.categories WHERE id=$1::uuid)`, id).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrInvalidCategory
	}
	return nil
}
func optionUsage(ctx context.Context, tx pgx.Tx, id string) (int, error) {
	var count int
	err := tx.QueryRow(ctx, `SELECT ((SELECT count(*) FROM learning.course_filter_course_options WHERE option_id=$1::uuid)+(SELECT count(*) FROM learning.course_filter_bundle_options WHERE option_id=$1::uuid)+(SELECT count(*) FROM learning.course_filter_upcoming_options WHERE option_id=$1::uuid)+(SELECT count(*) FROM community.event_filter_options WHERE filter_option_id=$1::uuid))::int`, id).Scan(&count)
	return count, err
}
func filterUsage(ctx context.Context, tx pgx.Tx, id string) (int, error) {
	var count int
	err := tx.QueryRow(ctx, `SELECT COALESCE(sum(((SELECT count(*) FROM learning.course_filter_course_options value WHERE value.option_id=option.id)+(SELECT count(*) FROM learning.course_filter_bundle_options value WHERE value.option_id=option.id)+(SELECT count(*) FROM learning.course_filter_upcoming_options value WHERE value.option_id=option.id)+(SELECT count(*) FROM community.event_filter_options value WHERE value.filter_option_id=option.id))::int),0)::int FROM learning.course_filter_options option WHERE option.filter_id=$1::uuid`, id).Scan(&count)
	return count, err
}

type rowScanner interface{ Scan(...any) error }

func scanFilter(row rowScanner) (Filter, error) {
	var item Filter
	var raw []byte
	err := row.Scan(&item.PublicID, &item.LegacyID, &item.CategoryID, &item.CategoryTitle, &item.CategorySlug, &item.Locale, &item.Title, &item.Version, &item.OptionCount, &item.UsageCount, &raw, &item.CreatedAt, &item.UpdatedAt)
	if err == nil {
		err = json.Unmarshal(raw, &item.Options)
	}
	return item, err
}
func normalizeQuery(query Query) Query {
	query.Search = strings.TrimSpace(query.Search)
	query.CategoryID = strings.TrimSpace(query.CategoryID)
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
func filterHash(values ...any) string {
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
func recordFilter(ctx context.Context, tx pgx.Tx, actorID, filterID, action, event string, optionCount int) error {
	changes, _ := json.Marshal(map[string]any{"option_count": optionCount})
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes,context) VALUES($1::uuid,$2,'course_filter',$3,$4::jsonb,'{"contains_private_data":false}'::jsonb)`, actorID, action, filterID, changes); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata) VALUES('course_filter',$1,$2,jsonb_build_object('filter_public_id',$1::text,'option_count',$3::int),'{"contains_private_data":false}'::jsonb)`, filterID, event, optionCount)
	return err
}
