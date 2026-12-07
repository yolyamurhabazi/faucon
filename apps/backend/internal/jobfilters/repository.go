package jobfilters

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

// optionCount et selectionCount sont les deux chiffres que l'écran montre : le
// nombre d'options, et le nombre d'offres vivantes qui en cochent une.
const optionCount = `(SELECT count(*)::int FROM professional.job_category_filter_options option
 WHERE option.filter_id=filter.id)`

const selectionCount = `(SELECT count(*)::int FROM professional.job_selected_filter_options selected
 JOIN professional.job_category_filter_options option ON option.id=selected.option_id
 JOIN professional.jobs job ON job.id=selected.job_id AND job.deleted_at IS NULL
 WHERE option.filter_id=filter.id)`

func filterSelectSQL(locale string) string {
	return `SELECT filter.id::text,filter.legacy_id,filter.category_id::text,
COALESCE(category_translation.title,''),COALESCE(category.parent_id::text,''),
COALESCE(translation.title,''),
` + optionCount + `,
` + selectionCount + `,
filter.administration_version,filter.created_at,filter.updated_at
FROM professional.job_category_filters filter
JOIN professional.job_categories category ON category.id=filter.category_id
LEFT JOIN LATERAL (SELECT title FROM professional.job_category_filter_translations value
 WHERE value.filter_id=filter.id
 ORDER BY (value.locale=` + locale + `::text) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale
 LIMIT 1) translation ON true
LEFT JOIN LATERAL (SELECT title FROM professional.job_category_translations value
 WHERE value.category_id=category.id
 ORDER BY (value.locale=` + locale + `::text) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale
 LIMIT 1) category_translation ON true`
}

// listFilter : $1 la recherche, $2 la catégorie. La source triait par
// `id desc` ; la cible trie par catégorie puis titre, ce qui est l'ordre que
// l'écran affiche.
const listFilter = ` WHERE ($1::text='' OR EXISTS(SELECT 1 FROM professional.job_category_filter_translations value
  WHERE value.filter_id=filter.id AND value.title ILIKE '%'||$1::text||'%'))
AND ($2::text='' OR filter.category_id::text=$2::text
  OR category.legacy_id::text=$2::text)`

func (repository *PostgresRepository) List(ctx context.Context, query Query) (Page, error) {
	query = normalizeQuery(query)
	var total int
	if err := repository.pool.QueryRow(ctx, `SELECT count(*)::int
FROM professional.job_category_filters filter
JOIN professional.job_categories category ON category.id=filter.category_id`+listFilter,
		query.Search, query.CategoryID).Scan(&total); err != nil {
		return Page{}, err
	}
	rows, err := repository.pool.Query(ctx, filterSelectSQL("$3")+listFilter+
		` ORDER BY COALESCE(category_translation.title,'') COLLATE "C",COALESCE(translation.title,'') COLLATE "C",filter.id
LIMIT $4 OFFSET $5`,
		query.Search, query.CategoryID, query.Locale, query.PerPage, (query.Page-1)*query.PerPage)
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
	summary, err := repository.summary(ctx)
	if err != nil {
		return Page{}, err
	}
	lastPage := int(math.Ceil(float64(total) / float64(query.PerPage)))
	if lastPage < 1 {
		lastPage = 1
	}
	return Page{Items: items, Summary: summary,
		Page: PageMetadata{CurrentPage: query.Page, LastPage: lastPage, PerPage: query.PerPage, Total: total}}, nil
}

func (repository *PostgresRepository) summary(ctx context.Context) (Summary, error) {
	var summary Summary
	err := repository.pool.QueryRow(ctx, `SELECT
(SELECT count(*)::int FROM professional.job_category_filters),
(SELECT count(*)::int FROM professional.job_category_filter_options),
(SELECT count(DISTINCT category_id)::int FROM professional.job_category_filters),
(SELECT count(*)::int FROM professional.job_category_filters filter
  WHERE NOT EXISTS(SELECT 1 FROM professional.job_category_filter_options option WHERE option.filter_id=filter.id)),
(SELECT count(DISTINCT option.filter_id)::int FROM professional.job_selected_filter_options selected
  JOIN professional.job_category_filter_options option ON option.id=selected.option_id
  JOIN professional.jobs job ON job.id=selected.job_id AND job.deleted_at IS NULL)`).
		Scan(&summary.Filters, &summary.Options, &summary.Categories, &summary.WithoutOption, &summary.SelectedByAJob)
	return summary, err
}

func (repository *PostgresRepository) Find(ctx context.Context, identifier, locale string) (Filter, error) {
	item, err := scanFilter(repository.pool.QueryRow(ctx,
		filterSelectSQL("$1")+` WHERE filter.id::text=$2 OR filter.legacy_id::text=$2`,
		normalizeLocale(locale), identifier))
	if errors.Is(err, pgx.ErrNoRows) {
		return Filter{}, ErrNotFound
	}
	if err != nil {
		return Filter{}, err
	}
	if err = repository.loadDetail(ctx, &item, normalizeLocale(locale)); err != nil {
		return Filter{}, err
	}
	return item, nil
}

func (repository *PostgresRepository) loadDetail(ctx context.Context, item *Filter, locale string) error {
	translations, err := repository.pool.Query(ctx, `SELECT locale,title
FROM professional.job_category_filter_translations WHERE filter_id=$1::uuid ORDER BY locale`, item.PublicID)
	if err != nil {
		return err
	}
	item.Translations = nil
	for translations.Next() {
		var translation Translation
		if err = translations.Scan(&translation.Locale, &translation.Title); err != nil {
			translations.Close()
			return err
		}
		item.Translations = append(item.Translations, translation)
	}
	translations.Close()
	if err = translations.Err(); err != nil {
		return err
	}

	rows, err := repository.pool.Query(ctx, `SELECT option.id::text,option.legacy_id,option.display_order,
COALESCE(translation.title,''),
(SELECT count(*)::int FROM professional.job_selected_filter_options selected
  JOIN professional.jobs job ON job.id=selected.job_id AND job.deleted_at IS NULL
  WHERE selected.option_id=option.id),
COALESCE((SELECT jsonb_agg(jsonb_build_object('locale',value.locale,'title',value.title) ORDER BY value.locale)
  FROM professional.job_category_filter_option_translations value WHERE value.option_id=option.id),'[]'::jsonb)
FROM professional.job_category_filter_options option
LEFT JOIN LATERAL (SELECT title FROM professional.job_category_filter_option_translations value
 WHERE value.option_id=option.id
 ORDER BY (value.locale=$2::text) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale
 LIMIT 1) translation ON true
WHERE option.filter_id=$1::uuid
ORDER BY option.display_order,option.id`, item.PublicID, locale)
	if err != nil {
		return err
	}
	defer rows.Close()
	item.Options = nil
	for rows.Next() {
		var option Option
		var encoded []byte
		if err = rows.Scan(&option.PublicID, &option.LegacyID, &option.DisplayOrder, &option.Title,
			&option.SelectionCount, &encoded); err != nil {
			return err
		}
		if err = json.Unmarshal(encoded, &option.Translations); err != nil {
			return err
		}
		item.Options = append(item.Options, option)
	}
	return rows.Err()
}

// Categories remplace la lecture sans contrôle de la source : elle rend
// l'arbre des catégories avec le nombre de filtres de chacune.
func (repository *PostgresRepository) Categories(ctx context.Context, locale string) ([]CategoryOption, error) {
	rows, err := repository.pool.Query(ctx, `SELECT category.id::text,category.parent_id::text,
COALESCE(translation.title,''),
(SELECT count(*)::int FROM professional.job_category_filters filter WHERE filter.category_id=category.id)
FROM professional.job_categories category
LEFT JOIN LATERAL (SELECT title FROM professional.job_category_translations value
 WHERE value.category_id=category.id
 ORDER BY (value.locale=$1::text) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale
 LIMIT 1) translation ON true
WHERE category.active
ORDER BY category.parent_id NULLS FIRST,category.display_order,category.id`, normalizeLocale(locale))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]CategoryOption, 0, 32)
	for rows.Next() {
		var option CategoryOption
		if err = rows.Scan(&option.PublicID, &option.ParentID, &option.Title, &option.FilterCount); err != nil {
			return nil, err
		}
		items = append(items, option)
	}
	return items, rows.Err()
}

// ByCategory rend les filtres d'une catégorie et leurs options : c'est ce que
// `admin/jobs/filters/get-by-category-id/{id}` servait, sans permission.
func (repository *PostgresRepository) ByCategory(ctx context.Context, identifier, locale string) ([]Filter, error) {
	locale = normalizeLocale(locale)
	page, err := repository.List(ctx, Query{CategoryID: identifier, Locale: locale, Page: 1, PerPage: 100})
	if err != nil {
		return nil, err
	}
	for index := range page.Items {
		if err = repository.loadDetail(ctx, &page.Items[index], locale); err != nil {
			return nil, err
		}
	}
	return page.Items, nil
}

func (repository *PostgresRepository) Create(ctx context.Context, command CreateCommand) (MutationReceipt, error) {
	if err := validate(command.Input); err != nil {
		return MutationReceipt{}, err
	}
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, "professional.job_category_filter.create", command.IdempotencyKey,
		filterHash(command.Input), command.ActorID)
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
	if err = tx.QueryRow(ctx, `INSERT INTO professional.job_category_filters(category_id,created_by)
VALUES($1::uuid,$2::uuid) RETURNING id::text`, categoryID, command.ActorID).Scan(&id); err != nil {
		return MutationReceipt{}, translate(err)
	}
	if err = writeTranslation(ctx, tx, id, command.Input.Locale, command.Input.Title); err != nil {
		return MutationReceipt{}, translate(err)
	}
	if err = syncOptions(ctx, tx, id, command.Input); err != nil {
		return MutationReceipt{}, err
	}
	if err = record(ctx, tx, command.ActorID, id, "professional.job_category_filter.created", "JobCategoryFilterCreated",
		map[string]any{"options": len(command.Input.Options)}); err != nil {
		return MutationReceipt{}, err
	}
	return finish(ctx, tx, repository, "professional.job_category_filter.create", command.IdempotencyKey, id, command.Input.Locale)
}

func (repository *PostgresRepository) Update(ctx context.Context, command UpdateCommand) (MutationReceipt, error) {
	if err := validate(command.Input); err != nil {
		return MutationReceipt{}, err
	}
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, "professional.job_category_filter.update", command.IdempotencyKey,
		filterHash(command.FilterID, command.ExpectedVersion, command.Input), command.ActorID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if reused {
		return replayMutation(ctx, tx, stored)
	}
	id, current, currentCategory, err := lockFilter(ctx, tx, command.FilterID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if current != command.ExpectedVersion {
		return MutationReceipt{}, ErrVersionConflict
	}
	categoryID, err := resolveCategory(ctx, tx, command.Input.CategoryID)
	if err != nil {
		return MutationReceipt{}, err
	}
	// Déplacer un filtre dont une option est cochée casserait l'invariante de
	// la base : l'offre cocherait l'option d'un filtre d'une autre catégorie.
	if categoryID != currentCategory {
		selected, countErr := selectionsOf(ctx, tx, id)
		if countErr != nil {
			return MutationReceipt{}, countErr
		}
		if selected > 0 {
			return MutationReceipt{}, ErrOptionInUse
		}
	}
	if _, err = tx.Exec(ctx, `UPDATE professional.job_category_filters
SET category_id=$2::uuid,administration_version=administration_version+1,updated_at=CURRENT_TIMESTAMP
WHERE id=$1::uuid`, id, categoryID); err != nil {
		return MutationReceipt{}, translate(err)
	}
	if err = writeTranslation(ctx, tx, id, command.Input.Locale, command.Input.Title); err != nil {
		return MutationReceipt{}, translate(err)
	}
	if err = syncOptions(ctx, tx, id, command.Input); err != nil {
		return MutationReceipt{}, err
	}
	if err = record(ctx, tx, command.ActorID, id, "professional.job_category_filter.updated", "JobCategoryFilterUpdated",
		map[string]any{"options": len(command.Input.Options), "moved": categoryID != currentCategory}); err != nil {
		return MutationReceipt{}, err
	}
	return finish(ctx, tx, repository, "professional.job_category_filter.update", command.IdempotencyKey, id, command.Input.Locale)
}

// Delete refuse un filtre dont une option est cochée par une offre vivante.
// La source supprimait, et la cascade effaçait les choix des offres.
func (repository *PostgresRepository) Delete(ctx context.Context, command DeleteCommand) (DeleteReceipt, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return DeleteReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, "professional.job_category_filter.delete", command.IdempotencyKey,
		filterHash(command.FilterID, command.ExpectedVersion), command.ActorID)
	if err != nil {
		return DeleteReceipt{}, err
	}
	if reused {
		var receipt DeleteReceipt
		if err = json.Unmarshal(stored, &receipt); err != nil {
			return DeleteReceipt{}, err
		}
		receipt.Reused = true
		return receipt, tx.Commit(ctx)
	}
	id, current, _, err := lockFilter(ctx, tx, command.FilterID)
	if err != nil {
		return DeleteReceipt{}, err
	}
	if current != command.ExpectedVersion {
		return DeleteReceipt{}, ErrVersionConflict
	}
	selected, err := selectionsOf(ctx, tx, id)
	if err != nil {
		return DeleteReceipt{}, err
	}
	if selected > 0 {
		return DeleteReceipt{}, ErrOptionInUse
	}
	if _, err = tx.Exec(ctx, `DELETE FROM professional.job_category_filters WHERE id=$1::uuid`, id); err != nil {
		return DeleteReceipt{}, translate(err)
	}
	if err = record(ctx, tx, command.ActorID, id, "professional.job_category_filter.deleted", "JobCategoryFilterDeleted",
		map[string]any{}); err != nil {
		return DeleteReceipt{}, err
	}
	receipt := DeleteReceipt{FilterID: id}
	if err = complete(ctx, tx, "professional.job_category_filter.delete", command.IdempotencyKey, receipt); err != nil {
		return DeleteReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return DeleteReceipt{}, err
	}
	return receipt, nil
}

// syncOptions pose la liste entière. Une option absente de l'envoi est
// retirée, sauf si une offre vivante la coche : la source l'effaçait, et la
// cascade emportait le choix de l'offre.
func syncOptions(ctx context.Context, tx pgx.Tx, filterID string, input Input) error {
	if err := deferOrdering(ctx, tx); err != nil {
		return err
	}
	existing := map[string]bool{}
	rows, err := tx.Query(ctx, `SELECT id::text FROM professional.job_category_filter_options
WHERE filter_id=$1::uuid FOR UPDATE`, filterID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		existing[id] = true
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return err
	}

	kept := map[string]bool{}
	for position, option := range input.Options {
		title := strings.TrimSpace(option.Title)
		if option.PublicID == "" {
			var id string
			if err = tx.QueryRow(ctx, `INSERT INTO professional.job_category_filter_options(filter_id,display_order)
VALUES($1::uuid,$2) RETURNING id::text`, filterID, position+1).Scan(&id); err != nil {
				return translate(err)
			}
			if err = writeOptionTranslation(ctx, tx, id, input.Locale, title); err != nil {
				return translate(err)
			}
			kept[id] = true
			continue
		}
		if !existing[option.PublicID] {
			return ErrInvalidOption
		}
		if _, err = tx.Exec(ctx, `UPDATE professional.job_category_filter_options
SET display_order=$2,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid AND filter_id=$3::uuid`,
			option.PublicID, position+1, filterID); err != nil {
			return translate(err)
		}
		if err = writeOptionTranslation(ctx, tx, option.PublicID, input.Locale, title); err != nil {
			return translate(err)
		}
		kept[option.PublicID] = true
	}

	for id := range existing {
		if kept[id] {
			continue
		}
		var selected int
		if err = tx.QueryRow(ctx, `SELECT count(*)::int FROM professional.job_selected_filter_options selected
JOIN professional.jobs job ON job.id=selected.job_id AND job.deleted_at IS NULL
WHERE selected.option_id=$1::uuid`, id).Scan(&selected); err != nil {
			return err
		}
		if selected > 0 {
			return ErrOptionInUse
		}
		if _, err = tx.Exec(ctx, `DELETE FROM professional.job_category_filter_options WHERE id=$1::uuid`, id); err != nil {
			return translate(err)
		}
	}
	return nil
}

func selectionsOf(ctx context.Context, tx pgx.Tx, filterID string) (int, error) {
	var selected int
	err := tx.QueryRow(ctx, `SELECT count(*)::int FROM professional.job_selected_filter_options selected
JOIN professional.job_category_filter_options option ON option.id=selected.option_id
JOIN professional.jobs job ON job.id=selected.job_id AND job.deleted_at IS NULL
WHERE option.filter_id=$1::uuid`, filterID).Scan(&selected)
	return selected, err
}

func resolveCategory(ctx context.Context, tx pgx.Tx, identifier string) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `SELECT id::text FROM professional.job_categories
WHERE id::text=$1 OR legacy_id::text=$1`, identifier).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrInvalidCategory
	}
	return id, err
}

// deferOrdering diffère l'unicité des positions, pour que la renumérotation
// d'une liste reste atomique.
func deferOrdering(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `SET CONSTRAINTS professional.professional_job_filter_option_order_unique DEFERRED`)
	return err
}

func lockFilter(ctx context.Context, tx pgx.Tx, identifier string) (string, int64, string, error) {
	var id, category string
	var version int64
	err := tx.QueryRow(ctx, `SELECT id::text,administration_version,category_id::text
FROM professional.job_category_filters WHERE id::text=$1 OR legacy_id::text=$1 FOR UPDATE`, identifier).
		Scan(&id, &version, &category)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", 0, "", ErrNotFound
	}
	return id, version, category, err
}

func writeTranslation(ctx context.Context, tx pgx.Tx, id, locale, title string) error {
	_, err := tx.Exec(ctx, `INSERT INTO professional.job_category_filter_translations(filter_id,locale,title)
VALUES($1::uuid,$2,btrim($3)) ON CONFLICT(filter_id,locale) DO UPDATE SET title=EXCLUDED.title`,
		id, normalizeLocale(locale), title)
	return err
}

func writeOptionTranslation(ctx context.Context, tx pgx.Tx, id, locale, title string) error {
	_, err := tx.Exec(ctx, `INSERT INTO professional.job_category_filter_option_translations(option_id,locale,title)
VALUES($1::uuid,$2,btrim($3)) ON CONFLICT(option_id,locale) DO UPDATE SET title=EXCLUDED.title`,
		id, normalizeLocale(locale), title)
	return err
}

func finish(ctx context.Context, tx pgx.Tx, repository *PostgresRepository, scope, key, id, locale string) (MutationReceipt, error) {
	item, err := scanFilter(tx.QueryRow(ctx, filterSelectSQL("$1")+` WHERE filter.id=$2::uuid`,
		normalizeLocale(locale), id))
	if err != nil {
		return MutationReceipt{}, err
	}
	receipt := MutationReceipt{Filter: item}
	if err = complete(ctx, tx, scope, key, receipt); err != nil {
		return MutationReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return MutationReceipt{}, err
	}
	if err = repository.loadDetail(ctx, &receipt.Filter, normalizeLocale(locale)); err != nil {
		return MutationReceipt{}, err
	}
	return receipt, nil
}

// record journalise sans donnée personnelle : ni le titre du filtre, ni celui
// d'une option ne traversent l'audit ou l'outbox.
func record(ctx context.Context, tx pgx.Tx, actorID, filterID, action, event string, changes map[string]any) error {
	encoded, _ := json.Marshal(changes)
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes,context)
VALUES($1::uuid,$2,'job_category_filter',$3,$4::jsonb,'{"contains_private_data":false}'::jsonb)`,
		actorID, action, filterID, encoded); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata)
VALUES('job_category_filter',$1,$2,jsonb_build_object('filter_public_id',$1::text)||$3::jsonb,'{"contains_private_data":false}'::jsonb)`,
		filterID, event, encoded)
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

// validate tient ce que la source validait pour le filtre — titre de 3 à 255
// caractères, catégorie existante — et le tient aussi pour chaque option, où
// la source ne validait rien et sautait en silence une option sans titre.
func validate(input Input) error {
	title := strings.TrimSpace(input.Title)
	if len([]rune(title)) < 3 || len([]rune(title)) > 255 {
		return ErrInvalidInput
	}
	if strings.TrimSpace(input.CategoryID) == "" {
		return ErrInvalidCategory
	}
	if len(input.Options) > 100 {
		return ErrInvalidInput
	}
	seen := map[string]bool{}
	for _, option := range input.Options {
		optionTitle := strings.TrimSpace(option.Title)
		if len([]rune(optionTitle)) < 3 || len([]rune(optionTitle)) > 255 {
			return ErrInvalidOption
		}
		if option.PublicID != "" {
			if seen[option.PublicID] {
				return ErrInvalidOption
			}
			seen[option.PublicID] = true
		}
	}
	return nil
}

func translate(err error) error {
	var pgErr interface{ SQLState() string }
	if errors.As(err, &pgErr) {
		switch pgErr.SQLState() {
		case "23503":
			return ErrInvalidCategory
		case "23505", "23514":
			return ErrInvalidInput
		}
	}
	return err
}

type rowScanner interface{ Scan(...any) error }

func scanFilter(row rowScanner) (Filter, error) {
	var item Filter
	if err := row.Scan(&item.PublicID, &item.LegacyID, &item.CategoryID, &item.CategoryTitle, &item.CategoryParent,
		&item.Title, &item.OptionCount, &item.SelectionCount,
		&item.Version, &item.CreatedAt, &item.UpdatedAt); err != nil {
		return Filter{}, err
	}
	return item, nil
}

func normalizeQuery(query Query) Query {
	query.Search = strings.TrimSpace(query.Search)
	query.CategoryID = strings.TrimSpace(query.CategoryID)
	query.Locale = normalizeLocale(query.Locale)
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PerPage < 1 || query.PerPage > 100 {
		query.PerPage = 10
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
	result, err := tx.Exec(ctx, `INSERT INTO platform.idempotency_keys(scope,idempotency_key,request_hash,owner_public_id,expires_at)
VALUES($1,$2,$3,$4::uuid,CURRENT_TIMESTAMP+INTERVAL '24 hours') ON CONFLICT DO NOTHING`, scope, key, hash, actorID)
	if err != nil {
		return false, nil, err
	}
	if result.RowsAffected() == 1 {
		return false, nil, nil
	}
	var storedHash, owner string
	var completed *time.Time
	var response []byte
	if err = tx.QueryRow(ctx, `SELECT request_hash,COALESCE(owner_public_id::text,''),completed_at,response_body
FROM platform.idempotency_keys WHERE scope=$1 AND idempotency_key=$2 FOR UPDATE`, scope, key).
		Scan(&storedHash, &owner, &completed, &response); err != nil {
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
	_, err = tx.Exec(ctx, `UPDATE platform.idempotency_keys SET response_status=200,response_body=$3::jsonb,
completed_at=CURRENT_TIMESTAMP WHERE scope=$1 AND idempotency_key=$2`, scope, key, encoded)
	return err
}
