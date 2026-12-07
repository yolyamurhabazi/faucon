package storespecifications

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

const specificationSelect = `SELECT specification.id::text,specification.legacy_id,specification.input_type,COALESCE(translation.locale,$1),COALESCE(translation.title,''),specification.administration_version,
(SELECT count(*)::int FROM commerce.product_specification_categories value WHERE value.specification_id=specification.id),
(SELECT count(*)::int FROM commerce.product_specification_multi_values value WHERE value.specification_id=specification.id),
(SELECT count(*)::int FROM commerce.product_selected_specifications value WHERE value.specification_id=specification.id),
COALESCE((SELECT jsonb_agg(jsonb_build_object('public_id',rows.id::text,'legacy_id',rows.legacy_id,'title',rows.title,'slug',rows.slug) ORDER BY rows.title,rows.id) FROM (SELECT category.id,category.legacy_id,COALESCE(category_translation.title,'') title,category.slug FROM commerce.product_specification_categories link JOIN commerce.product_categories category ON category.id=link.category_id LEFT JOIN LATERAL (SELECT title FROM commerce.product_category_translations value WHERE value.category_id=category.id ORDER BY (value.locale=$1) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) category_translation ON true WHERE link.specification_id=specification.id) rows),'[]'::jsonb),
COALESCE((SELECT jsonb_agg(jsonb_build_object('public_id',rows.id::text,'legacy_id',rows.legacy_id,'display_order',rows.display_order,'title',rows.title,'usage_count',rows.usage_count) ORDER BY rows.display_order,rows.id) FROM (SELECT value.id,value.legacy_id,value.display_order,COALESCE(value_translation.title,'') title,(SELECT count(*) FROM commerce.product_selected_specification_multi_values selected WHERE selected.multi_value_id=value.id)::int usage_count FROM commerce.product_specification_multi_values value LEFT JOIN LATERAL (SELECT title FROM commerce.product_specification_multi_value_translations translation WHERE translation.multi_value_id=value.id ORDER BY (translation.locale=$1) DESC,(translation.locale='fr') DESC,(translation.locale='en') DESC,translation.locale LIMIT 1) value_translation ON true WHERE value.specification_id=specification.id) rows),'[]'::jsonb),
specification.created_at,specification.updated_at
FROM commerce.product_specifications specification
LEFT JOIN LATERAL (SELECT locale,title FROM commerce.product_specification_translations value WHERE value.specification_id=specification.id ORDER BY (value.locale=$1) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true`

const specificationFilter = ` WHERE ($2='' OR COALESCE(translation.title,'') ILIKE '%'||$2||'%')
AND ($3='' OR EXISTS(SELECT 1 FROM commerce.product_specification_categories link JOIN commerce.product_categories category ON category.id=link.category_id WHERE link.specification_id=specification.id AND (category.id::text=$3 OR category.legacy_id::text=$3)))
AND ($4='' OR specification.input_type=$4)`

func (repository *PostgresRepository) List(ctx context.Context, query Query) (Page, error) {
	query = normalizeQuery(query)
	var total int
	countSQL := `SELECT count(*)::int FROM commerce.product_specifications specification
LEFT JOIN LATERAL (SELECT title FROM commerce.product_specification_translations value WHERE value.specification_id=specification.id ORDER BY (value.locale=$1) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true` + specificationFilter
	if err := repository.pool.QueryRow(ctx, countSQL, query.Locale, query.Search, query.CategoryID, query.InputType).Scan(&total); err != nil {
		return Page{}, err
	}
	rows, err := repository.pool.Query(ctx, specificationSelect+specificationFilter+` ORDER BY specification.updated_at DESC,specification.id DESC LIMIT $5 OFFSET $6`, query.Locale, query.Search, query.CategoryID, query.InputType, query.PerPage, (query.Page-1)*query.PerPage)
	if err != nil {
		return Page{}, err
	}
	defer rows.Close()
	items := make([]Specification, 0, query.PerPage)
	for rows.Next() {
		item, scanErr := scanSpecification(rows)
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

func (repository *PostgresRepository) Find(ctx context.Context, identifier, locale string) (Specification, error) {
	item, err := scanSpecification(repository.pool.QueryRow(ctx, specificationSelect+` WHERE specification.id::text=$2 OR specification.legacy_id::text=$2`, normalizeLocale(locale), identifier))
	if errors.Is(err, pgx.ErrNoRows) {
		return Specification{}, ErrNotFound
	}
	return item, err
}

func (repository *PostgresRepository) CategoryOptions(ctx context.Context, locale string) ([]CategoryOption, error) {
	rows, err := repository.pool.Query(ctx, `SELECT category.id::text,category.legacy_id,COALESCE(category.parent_id::text,''),COALESCE(translation.title,''),category.slug,category.enabled
FROM commerce.product_categories category
LEFT JOIN LATERAL (SELECT title FROM commerce.product_category_translations value WHERE value.category_id=category.id ORDER BY (value.locale=$1) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true
ORDER BY category.parent_id NULLS FIRST,category.display_order,lower(COALESCE(translation.title,category.slug)),category.id`, normalizeLocale(locale))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]CategoryOption, 0, 32)
	for rows.Next() {
		var item CategoryOption
		if err = rows.Scan(&item.PublicID, &item.LegacyID, &item.ParentID, &item.Title, &item.Slug, &item.Enabled); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (repository *PostgresRepository) Create(ctx context.Context, command CreateCommand) (MutationReceipt, error) {
	command.Input = normalizeInput(command.Input)
	if err := validateInput(command.Input); err != nil {
		return MutationReceipt{}, err
	}
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, "commerce.product_specification.create", command.IdempotencyKey, hashOf(command.Input), command.ActorID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if reused {
		return replayMutation(ctx, tx, stored)
	}
	var id string
	if err = tx.QueryRow(ctx, `INSERT INTO commerce.product_specifications(input_type,created_by) VALUES($1,$2::uuid) RETURNING id::text`, command.Input.InputType, command.ActorID).Scan(&id); err != nil {
		return MutationReceipt{}, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO commerce.product_specification_translations(specification_id,locale,title) VALUES($1::uuid,$2,$3)`, id, command.Input.Locale, command.Input.Title); err != nil {
		return MutationReceipt{}, err
	}
	if err = syncCategories(ctx, tx, id, command.Input.CategoryIDs); err != nil {
		return MutationReceipt{}, err
	}
	if err = syncMultiValues(ctx, tx, id, command.Input); err != nil {
		return MutationReceipt{}, err
	}
	if err = record(ctx, tx, command.ActorID, id, "commerce.product_specification.created", "StoreSpecificationCreated", command.Input); err != nil {
		return MutationReceipt{}, err
	}
	item, err := scanSpecification(tx.QueryRow(ctx, specificationSelect+` WHERE specification.id=$2::uuid`, command.Input.Locale, id))
	if err != nil {
		return MutationReceipt{}, err
	}
	receipt := MutationReceipt{Specification: item}
	if err = complete(ctx, tx, "commerce.product_specification.create", command.IdempotencyKey, receipt); err != nil {
		return MutationReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return MutationReceipt{}, err
	}
	return receipt, nil
}

func (repository *PostgresRepository) Update(ctx context.Context, command UpdateCommand) (MutationReceipt, error) {
	command.Input = normalizeInput(command.Input)
	if err := validateInput(command.Input); err != nil {
		return MutationReceipt{}, err
	}
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, "commerce.product_specification.update", command.IdempotencyKey, hashOf(command.SpecificationID, command.ExpectedVersion, command.Input), command.ActorID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if reused {
		return replayMutation(ctx, tx, stored)
	}
	var id string
	var version int64
	if err = tx.QueryRow(ctx, `SELECT id::text,administration_version FROM commerce.product_specifications WHERE id::text=$1 OR legacy_id::text=$1 FOR UPDATE`, command.SpecificationID).Scan(&id, &version); errors.Is(err, pgx.ErrNoRows) {
		return MutationReceipt{}, ErrNotFound
	} else if err != nil {
		return MutationReceipt{}, err
	}
	if version != command.ExpectedVersion {
		return MutationReceipt{}, ErrVersionConflict
	}
	// Un produit qui a déjà renseigné cette spécification impose son type.
	var usage int
	if err = tx.QueryRow(ctx, `SELECT count(*)::int FROM commerce.product_selected_specifications WHERE specification_id=$1::uuid AND input_type<>$2`, id, command.Input.InputType).Scan(&usage); err != nil {
		return MutationReceipt{}, err
	}
	if usage > 0 {
		return MutationReceipt{}, ErrInputTypeMismatch
	}
	if _, err = tx.Exec(ctx, `SET CONSTRAINTS commerce.product_specification_multi_values_order_unique DEFERRED`); err != nil {
		return MutationReceipt{}, err
	}
	if _, err = tx.Exec(ctx, `UPDATE commerce.product_specifications SET input_type=$2,administration_version=administration_version+1,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, id, command.Input.InputType); err != nil {
		return MutationReceipt{}, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO commerce.product_specification_translations(specification_id,locale,title) VALUES($1::uuid,$2,$3) ON CONFLICT(specification_id,locale) DO UPDATE SET title=EXCLUDED.title`, id, command.Input.Locale, command.Input.Title); err != nil {
		return MutationReceipt{}, err
	}
	if err = syncCategories(ctx, tx, id, command.Input.CategoryIDs); err != nil {
		return MutationReceipt{}, err
	}
	if err = syncMultiValues(ctx, tx, id, command.Input); err != nil {
		return MutationReceipt{}, err
	}
	if err = record(ctx, tx, command.ActorID, id, "commerce.product_specification.updated", "StoreSpecificationUpdated", command.Input); err != nil {
		return MutationReceipt{}, err
	}
	item, err := scanSpecification(tx.QueryRow(ctx, specificationSelect+` WHERE specification.id=$2::uuid`, command.Input.Locale, id))
	if err != nil {
		return MutationReceipt{}, err
	}
	receipt := MutationReceipt{Specification: item}
	if err = complete(ctx, tx, "commerce.product_specification.update", command.IdempotencyKey, receipt); err != nil {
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
	reused, stored, err := reserve(ctx, tx, "commerce.product_specification.delete", command.IdempotencyKey, hashOf(command.SpecificationID, command.ExpectedVersion), command.ActorID)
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
	var usage int
	if err = tx.QueryRow(ctx, `SELECT id::text,administration_version,(SELECT count(*)::int FROM commerce.product_selected_specifications value WHERE value.specification_id=specification.id) FROM commerce.product_specifications specification WHERE specification.id::text=$1 OR specification.legacy_id::text=$1 FOR UPDATE`, command.SpecificationID).Scan(&id, &version, &usage); errors.Is(err, pgx.ErrNoRows) {
		return DeleteReceipt{}, ErrNotFound
	} else if err != nil {
		return DeleteReceipt{}, err
	}
	if version != command.ExpectedVersion {
		return DeleteReceipt{}, ErrVersionConflict
	}
	if usage > 0 {
		return DeleteReceipt{}, ErrSpecificationInUse
	}
	if err = record(ctx, tx, command.ActorID, id, "commerce.product_specification.deleted", "StoreSpecificationDeleted", Input{}); err != nil {
		return DeleteReceipt{}, err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM commerce.product_specifications WHERE id=$1::uuid`, id); err != nil {
		return DeleteReceipt{}, err
	}
	receipt := DeleteReceipt{SpecificationID: id}
	if err = complete(ctx, tx, "commerce.product_specification.delete", command.IdempotencyKey, receipt); err != nil {
		return DeleteReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return DeleteReceipt{}, err
	}
	return receipt, nil
}

// syncCategories remplace l'ensemble des catégories rattachées. Laravel faisait
// de même, mais sans vérifier que les catégories existaient.
func syncCategories(ctx context.Context, tx pgx.Tx, specificationID string, categoryIDs []string) error {
	resolved := make([]string, 0, len(categoryIDs))
	for _, candidate := range categoryIDs {
		if uuid.Validate(candidate) != nil {
			return ErrInvalidCategory
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commerce.product_categories WHERE id=$1::uuid)`, candidate).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrInvalidCategory
		}
		resolved = append(resolved, candidate)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM commerce.product_specification_categories WHERE specification_id=$1::uuid AND category_id<>ALL($2::uuid[])`, specificationID, resolved); err != nil {
		return err
	}
	for _, categoryID := range resolved {
		if _, err := tx.Exec(ctx, `INSERT INTO commerce.product_specification_categories(specification_id,category_id) VALUES($1::uuid,$2::uuid) ON CONFLICT DO NOTHING`, specificationID, categoryID); err != nil {
			return err
		}
	}
	return nil
}

// syncMultiValues aligne les valeurs déclarées sur l'entrée. Une valeur encore
// choisie par un produit ne peut pas être retirée, et un type textarea n'en
// garde aucune.
func syncMultiValues(ctx context.Context, tx pgx.Tx, specificationID string, input Input) error {
	rows, err := tx.Query(ctx, `SELECT id::text FROM commerce.product_specification_multi_values WHERE specification_id=$1::uuid FOR UPDATE`, specificationID)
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
	if input.InputType == InputMultiValue {
		for index, value := range input.MultiValues {
			order := index + 1
			title := strings.TrimSpace(value.Title)
			if title == "" {
				return ErrInvalidMultiValue
			}
			if value.PublicID == "" {
				var id string
				if err = tx.QueryRow(ctx, `INSERT INTO commerce.product_specification_multi_values(specification_id,display_order) VALUES($1::uuid,$2) RETURNING id::text`, specificationID, order).Scan(&id); err != nil {
					return err
				}
				if _, err = tx.Exec(ctx, `INSERT INTO commerce.product_specification_multi_value_translations(multi_value_id,locale,title) VALUES($1::uuid,$2,$3)`, id, input.Locale, title); err != nil {
					return err
				}
				kept[id] = true
				continue
			}
			if uuid.Validate(value.PublicID) != nil || !existing[value.PublicID] || kept[value.PublicID] {
				return ErrInvalidMultiValue
			}
			kept[value.PublicID] = true
			if _, err = tx.Exec(ctx, `UPDATE commerce.product_specification_multi_values SET display_order=$2,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, value.PublicID, order); err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, `INSERT INTO commerce.product_specification_multi_value_translations(multi_value_id,locale,title) VALUES($1::uuid,$2,$3) ON CONFLICT(multi_value_id,locale) DO UPDATE SET title=EXCLUDED.title`, value.PublicID, input.Locale, title); err != nil {
				return err
			}
		}
	}
	for id := range existing {
		if kept[id] {
			continue
		}
		var used int
		if err = tx.QueryRow(ctx, `SELECT count(*)::int FROM commerce.product_selected_specification_multi_values WHERE multi_value_id=$1::uuid`, id).Scan(&used); err != nil {
			return err
		}
		if used > 0 {
			return ErrSpecificationInUse
		}
		if _, err = tx.Exec(ctx, `DELETE FROM commerce.product_specification_multi_values WHERE id=$1::uuid`, id); err != nil {
			return err
		}
	}
	return nil
}

func validateInput(input Input) error {
	if input.InputType != InputTextarea && input.InputType != InputMultiValue {
		return ErrInputTypeMismatch
	}
	if len(input.CategoryIDs) == 0 {
		return ErrInvalidCategory
	}
	if input.InputType == InputMultiValue && len(input.MultiValues) == 0 {
		return ErrInvalidMultiValue
	}
	if input.InputType == InputTextarea && len(input.MultiValues) > 0 {
		return ErrInputTypeMismatch
	}
	return nil
}

type rowScanner interface{ Scan(...any) error }

func scanSpecification(row rowScanner) (Specification, error) {
	var item Specification
	var categories, values []byte
	err := row.Scan(&item.PublicID, &item.LegacyID, &item.InputType, &item.Locale, &item.Title, &item.Version, &item.CategoryCount, &item.MultiValueCount, &item.UsageCount, &categories, &values, &item.CreatedAt, &item.UpdatedAt)
	if err == nil {
		if err = json.Unmarshal(categories, &item.Categories); err == nil {
			err = json.Unmarshal(values, &item.MultiValues)
		}
	}
	return item, err
}

func normalizeQuery(query Query) Query {
	query.Search = strings.TrimSpace(query.Search)
	query.CategoryID = strings.TrimSpace(query.CategoryID)
	query.InputType = strings.TrimSpace(query.InputType)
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
	input.InputType = strings.ToLower(strings.TrimSpace(input.InputType))
	input.Locale = normalizeLocale(input.Locale)
	input.Title = strings.TrimSpace(input.Title)
	unique := make([]string, 0, len(input.CategoryIDs))
	seen := map[string]bool{}
	for _, candidate := range input.CategoryIDs {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" || seen[candidate] {
			continue
		}
		seen[candidate] = true
		unique = append(unique, candidate)
	}
	input.CategoryIDs = unique
	return input
}

func hashOf(values ...any) string {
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

// record journalise sans titre, sans nom de catégorie et sans valeur.
func record(ctx context.Context, tx pgx.Tx, actorID, specificationID, action, event string, input Input) error {
	changes, _ := json.Marshal(map[string]any{
		"input_type":        input.InputType,
		"category_count":    len(input.CategoryIDs),
		"multi_value_count": len(input.MultiValues),
	})
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes,context) VALUES($1::uuid,$2,'store_specification',$3,$4::jsonb,'{"contains_private_data":false}'::jsonb)`, actorID, action, specificationID, changes); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata) VALUES('store_specification',$1,$2,jsonb_build_object('specification_public_id',$1::text,'category_count',$3::int,'multi_value_count',$4::int),'{"contains_private_data":false}'::jsonb)`, specificationID, event, len(input.CategoryIDs), len(input.MultiValues))
	return err
}
