package storehighlights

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
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresRepository struct{ pool *pgxpool.Pool }

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

const highlightSelect = `SELECT highlight.id::text,highlight.legacy_id,highlight.placement,highlight.category_id::text,COALESCE(translation.title,''),category.slug,highlight.image,highlight.display_order,highlight.administration_version,highlight.created_at,highlight.updated_at
FROM commerce.product_category_highlights highlight
JOIN commerce.product_categories category ON category.id=highlight.category_id
LEFT JOIN LATERAL (SELECT title FROM commerce.product_category_translations value WHERE value.category_id=category.id ORDER BY (value.locale=$1) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true`

const highlightCountQuery = `SELECT count(*)::int
FROM commerce.product_category_highlights highlight
JOIN commerce.product_categories category ON category.id=highlight.category_id
LEFT JOIN LATERAL (SELECT title FROM commerce.product_category_translations value WHERE value.category_id=category.id ORDER BY (value.locale=$1) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true
WHERE highlight.placement=$2 AND ($3='' OR COALESCE(translation.title,'') ILIKE '%'||$3||'%' OR category.slug ILIKE '%'||$3||'%')`

func (repository *PostgresRepository) List(ctx context.Context, query Query) (Page, error) {
	query = normalizeQuery(query)
	var total int
	if err := repository.pool.QueryRow(ctx, highlightCountQuery, query.Locale, string(query.Placement), query.Search).Scan(&total); err != nil {
		return Page{}, err
	}
	rows, err := repository.pool.Query(ctx, highlightSelect+` WHERE highlight.placement=$2 AND ($3='' OR COALESCE(translation.title,'') ILIKE '%'||$3||'%' OR category.slug ILIKE '%'||$3||'%') ORDER BY highlight.display_order,highlight.created_at DESC,highlight.id DESC LIMIT $4 OFFSET $5`, query.Locale, string(query.Placement), query.Search, query.PerPage, (query.Page-1)*query.PerPage)
	if err != nil {
		return Page{}, err
	}
	defer rows.Close()
	items := make([]Highlight, 0, query.PerPage)
	for rows.Next() {
		item, scanErr := scanHighlight(rows)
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

func (repository *PostgresRepository) Find(ctx context.Context, placement Placement, identifier, locale string) (Highlight, error) {
	item, err := scanHighlight(repository.pool.QueryRow(ctx, highlightSelect+` WHERE highlight.placement=$2 AND (highlight.id::text=$3 OR highlight.legacy_id::text=$3)`, normalizeLocale(locale), string(placement), identifier))
	if errors.Is(err, pgx.ErrNoRows) {
		return Highlight{}, ErrNotFound
	}
	return item, err
}

// CategoryOptions liste les catégories boutique et marque celles déjà mises en
// avant pour cet emplacement, afin que l'écran n'en propose pas un doublon.
func (repository *PostgresRepository) CategoryOptions(ctx context.Context, placement Placement, locale string) ([]CategoryOption, error) {
	rows, err := repository.pool.Query(ctx, `SELECT category.id::text,category.legacy_id,COALESCE(translation.title,''),category.slug,category.enabled,COALESCE(category.parent_id::text,''),
EXISTS(SELECT 1 FROM commerce.product_category_highlights highlight WHERE highlight.category_id=category.id AND highlight.placement=$2)
FROM commerce.product_categories category
LEFT JOIN LATERAL (SELECT title FROM commerce.product_category_translations value WHERE value.category_id=category.id ORDER BY (value.locale=$1) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true
ORDER BY category.parent_id NULLS FIRST,category.display_order,lower(COALESCE(translation.title,category.slug)),category.id`, normalizeLocale(locale), string(placement))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]CategoryOption, 0, 32)
	for rows.Next() {
		var item CategoryOption
		if err = rows.Scan(&item.PublicID, &item.LegacyID, &item.Title, &item.Slug, &item.Enabled, &item.ParentID, &item.Highlighted); err != nil {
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
	reused, stored, err := reserve(ctx, tx, "commerce.product_category_highlight.create", command.IdempotencyKey, hashOf(command.Placement, command.Input), command.ActorID)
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
	if command.Input.DisplayOrder < 1 {
		if err = tx.QueryRow(ctx, `SELECT COALESCE(max(display_order),0)+1 FROM commerce.product_category_highlights WHERE placement=$1`, string(command.Placement)).Scan(&command.Input.DisplayOrder); err != nil {
			return MutationReceipt{}, err
		}
	}
	var id string
	err = tx.QueryRow(ctx, `INSERT INTO commerce.product_category_highlights(placement,category_id,image,display_order,created_by) VALUES($1,$2::uuid,$3,$4,$5::uuid) RETURNING id::text`, string(command.Placement), categoryID, command.Input.Image, command.Input.DisplayOrder, command.ActorID).Scan(&id)
	if uniqueViolation(err) {
		return MutationReceipt{}, ErrDuplicateCategory
	}
	if err != nil {
		return MutationReceipt{}, err
	}
	if err = record(ctx, tx, command.ActorID, id, categoryID, command.Placement, "commerce.product_category_highlight.created", "StoreCategoryHighlightCreated"); err != nil {
		return MutationReceipt{}, err
	}
	item, err := scanHighlight(tx.QueryRow(ctx, highlightSelect+` WHERE highlight.id=$2::uuid`, normalizeLocale(command.Locale), id))
	if err != nil {
		return MutationReceipt{}, err
	}
	receipt := MutationReceipt{Highlight: item}
	if err = complete(ctx, tx, "commerce.product_category_highlight.create", command.IdempotencyKey, receipt); err != nil {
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
	reused, stored, err := reserve(ctx, tx, "commerce.product_category_highlight.update", command.IdempotencyKey, hashOf(command.Placement, command.HighlightID, command.ExpectedVersion, command.Input), command.ActorID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if reused {
		return replayMutation(ctx, tx, stored)
	}
	var id string
	var version int64
	if err = tx.QueryRow(ctx, `SELECT id::text,administration_version FROM commerce.product_category_highlights WHERE placement=$1 AND (id::text=$2 OR legacy_id::text=$2) FOR UPDATE`, string(command.Placement), command.HighlightID).Scan(&id, &version); errors.Is(err, pgx.ErrNoRows) {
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
	_, err = tx.Exec(ctx, `UPDATE commerce.product_category_highlights SET category_id=$2::uuid,image=$3,display_order=$4,administration_version=administration_version+1,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, id, categoryID, command.Input.Image, command.Input.DisplayOrder)
	if uniqueViolation(err) {
		return MutationReceipt{}, ErrDuplicateCategory
	}
	if err != nil {
		return MutationReceipt{}, err
	}
	if err = record(ctx, tx, command.ActorID, id, categoryID, command.Placement, "commerce.product_category_highlight.updated", "StoreCategoryHighlightUpdated"); err != nil {
		return MutationReceipt{}, err
	}
	item, err := scanHighlight(tx.QueryRow(ctx, highlightSelect+` WHERE highlight.id=$2::uuid`, normalizeLocale(command.Locale), id))
	if err != nil {
		return MutationReceipt{}, err
	}
	receipt := MutationReceipt{Highlight: item}
	if err = complete(ctx, tx, "commerce.product_category_highlight.update", command.IdempotencyKey, receipt); err != nil {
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
	reused, stored, err := reserve(ctx, tx, "commerce.product_category_highlight.delete", command.IdempotencyKey, hashOf(command.Placement, command.HighlightID, command.ExpectedVersion), command.ActorID)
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
	if err = tx.QueryRow(ctx, `SELECT id::text,category_id::text,administration_version FROM commerce.product_category_highlights WHERE placement=$1 AND (id::text=$2 OR legacy_id::text=$2) FOR UPDATE`, string(command.Placement), command.HighlightID).Scan(&id, &categoryID, &version); errors.Is(err, pgx.ErrNoRows) {
		return DeleteReceipt{}, ErrNotFound
	} else if err != nil {
		return DeleteReceipt{}, err
	}
	if version != command.ExpectedVersion {
		return DeleteReceipt{}, ErrVersionConflict
	}
	if err = record(ctx, tx, command.ActorID, id, categoryID, command.Placement, "commerce.product_category_highlight.deleted", "StoreCategoryHighlightDeleted"); err != nil {
		return DeleteReceipt{}, err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM commerce.product_category_highlights WHERE id=$1::uuid`, id); err != nil {
		return DeleteReceipt{}, err
	}
	receipt := DeleteReceipt{HighlightID: id}
	if err = complete(ctx, tx, "commerce.product_category_highlight.delete", command.IdempotencyKey, receipt); err != nil {
		return DeleteReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return DeleteReceipt{}, err
	}
	return receipt, nil
}

type rowScanner interface{ Scan(...any) error }

func scanHighlight(row rowScanner) (Highlight, error) {
	var item Highlight
	var placement string
	err := row.Scan(&item.PublicID, &item.LegacyID, &placement, &item.CategoryID, &item.CategoryTitle, &item.CategorySlug, &item.Image, &item.DisplayOrder, &item.Version, &item.CreatedAt, &item.UpdatedAt)
	item.Placement = Placement(placement)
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
	input.Image = strings.TrimSpace(input.Image)
	return input
}

func resolveCategory(ctx context.Context, tx pgx.Tx, identifier string) (string, error) {
	var id string
	if err := tx.QueryRow(ctx, `SELECT id::text FROM commerce.product_categories WHERE id::text=$1 OR legacy_id::text=$1`, identifier).Scan(&id); errors.Is(err, pgx.ErrNoRows) {
		return "", ErrInvalidCategory
	} else if err != nil {
		return "", err
	}
	return id, nil
}

func hashOf(values ...any) string {
	encoded, _ := json.Marshal(values)
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

func uniqueViolation(err error) bool {
	var databaseError *pgconn.PgError
	return errors.As(err, &databaseError) && databaseError.Code == "23505"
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

// record journalise l'action sans titre, slug ni chemin d'image.
func record(ctx context.Context, tx pgx.Tx, actorID, highlightID, categoryID string, placement Placement, action, event string) error {
	changes, _ := json.Marshal(map[string]string{"placement": string(placement), "category_public_id": categoryID})
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes,context) VALUES($1::uuid,$2,'store_category_highlight',$3,$4::jsonb,'{"contains_private_data":false}'::jsonb)`, actorID, action, highlightID, changes); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata) VALUES('store_category_highlight',$1,$2,jsonb_build_object('highlight_public_id',$1::text,'placement',$3::text,'category_public_id',$4::text),'{"contains_private_data":false}'::jsonb)`, highlightID, event, string(placement), categoryID)
	return err
}
