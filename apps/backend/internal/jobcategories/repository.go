package jobcategories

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

// jobCountExpression ne compte que les offres vivantes directement rattachées.
const jobCountExpression = `(SELECT count(*)::int FROM professional.jobs job
 WHERE job.category_id=category.id AND job.deleted_at IS NULL)`

// subTreeJobCount ajoute les offres des sous-catégories : c'est ce que la
// source affichait en tête de ligne, par `withCount(['jobs','subCategories'])`.
const subTreeJobCount = `(SELECT count(*)::int FROM professional.jobs job
 WHERE job.deleted_at IS NULL AND (job.category_id=category.id
   OR job.category_id IN (SELECT child.id FROM professional.job_categories child WHERE child.parent_id=category.id)))`

func categorySelectSQL(locale string) string {
	return `SELECT category.id::text,category.legacy_id,category.display_order,
COALESCE(category.icon_path,''),category.active,
COALESCE(translation.title,''),COALESCE(translation.subtitle,''),
COALESCE(translation.bottom_seo_title,''),COALESCE(translation.bottom_seo_description,''),
` + jobCountExpression + `,
(SELECT count(*)::int FROM professional.job_categories child WHERE child.parent_id=category.id),
` + subTreeJobCount + `,
category.administration_version,category.created_at,category.updated_at
FROM professional.job_categories category
LEFT JOIN LATERAL (SELECT title,subtitle,bottom_seo_title,bottom_seo_description
 FROM professional.job_category_translations value WHERE value.category_id=category.id
 ORDER BY (value.locale=` + locale + `::text) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true`
}

// L'écran de la source ne liste que les catégories racine : les
// sous-catégories s'éditent dans la fiche de leur parent.
const rootFilter = ` WHERE category.parent_id IS NULL
AND ($1::text='' OR EXISTS(SELECT 1 FROM professional.job_category_translations value
 WHERE value.category_id=category.id AND value.title ILIKE '%'||$1::text||'%'))`

func (repository *PostgresRepository) List(ctx context.Context, query Query) (Page, error) {
	query = normalizeQuery(query)
	var total int
	if err := repository.pool.QueryRow(ctx, `SELECT count(*)::int FROM professional.job_categories category`+rootFilter,
		query.Search).Scan(&total); err != nil {
		return Page{}, err
	}
	rows, err := repository.pool.Query(ctx, categorySelectSQL("$2")+rootFilter+
		` ORDER BY category.display_order,category.id LIMIT $3 OFFSET $4`,
		query.Search, query.Locale, query.PerPage, (query.Page-1)*query.PerPage)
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
	if err = rows.Err(); err != nil {
		return Page{}, err
	}
	summary, err := repository.summary(ctx)
	if err != nil {
		return Page{}, err
	}
	last := int(math.Ceil(float64(total) / float64(query.PerPage)))
	if last < 1 {
		last = 1
	}
	return Page{Items: items, Page: PageMetadata{CurrentPage: query.Page, LastPage: last, PerPage: query.PerPage, Total: total}, Summary: summary}, nil
}

func (repository *PostgresRepository) summary(ctx context.Context) (Summary, error) {
	var summary Summary
	err := repository.pool.QueryRow(ctx, `SELECT
count(*) FILTER (WHERE parent_id IS NULL)::int,
count(*) FILTER (WHERE parent_id IS NOT NULL)::int,
count(*) FILTER (WHERE active)::int,
count(*) FILTER (WHERE NOT active)::int,
count(*) FILTER (WHERE NOT EXISTS(SELECT 1 FROM professional.jobs job WHERE job.category_id=category.id AND job.deleted_at IS NULL))::int
FROM professional.job_categories category`).
		Scan(&summary.Roots, &summary.SubCategories, &summary.Active, &summary.Inactive, &summary.Unused)
	return summary, err
}

func (repository *PostgresRepository) Find(ctx context.Context, identifier, locale string) (Category, error) {
	locale = normalizeLocale(locale)
	item, err := scanCategory(repository.pool.QueryRow(ctx,
		categorySelectSQL("$1")+` WHERE category.id::text=$2 OR category.legacy_id::text=$2`, locale, identifier))
	if errors.Is(err, pgx.ErrNoRows) {
		return Category{}, ErrNotFound
	}
	if err != nil {
		return Category{}, err
	}
	if err = repository.loadDetail(ctx, &item, locale); err != nil {
		return Category{}, err
	}
	return item, nil
}

// loadDetail charge les contenus par langue et les sous-catégories, puisque la
// fiche édite la branche entière.
func (repository *PostgresRepository) loadDetail(ctx context.Context, item *Category, locale string) error {
	var raw []byte
	err := repository.pool.QueryRow(ctx, `SELECT jsonb_build_object(
'translations',COALESCE((SELECT jsonb_agg(jsonb_build_object('locale',value.locale,'title',value.title,'subtitle',COALESCE(value.subtitle,''),'bottom_seo_title',COALESCE(value.bottom_seo_title,''),'bottom_seo_description',COALESCE(value.bottom_seo_description,'')) ORDER BY value.locale) FROM professional.job_category_translations value WHERE value.category_id=$1::uuid),'[]'::jsonb),
'sub_categories',COALESCE((SELECT jsonb_agg(jsonb_build_object(
  'public_id',child.id::text,'legacy_id',child.legacy_id,'display_order',child.display_order,
  'icon_path',COALESCE(child.icon_path,''),'active',child.active,
  'title',COALESCE(child_translation.title,''),'subtitle',COALESCE(child_translation.subtitle,''),
  'job_count',(SELECT count(*)::int FROM professional.jobs job WHERE job.category_id=child.id AND job.deleted_at IS NULL),
  'translations',COALESCE((SELECT jsonb_agg(jsonb_build_object('locale',value.locale,'title',value.title,'subtitle',COALESCE(value.subtitle,''),'bottom_seo_title',COALESCE(value.bottom_seo_title,''),'bottom_seo_description',COALESCE(value.bottom_seo_description,'')) ORDER BY value.locale) FROM professional.job_category_translations value WHERE value.category_id=child.id),'[]'::jsonb))
  ORDER BY child.display_order,child.id)
FROM professional.job_categories child
LEFT JOIN LATERAL (SELECT title,subtitle FROM professional.job_category_translations value WHERE value.category_id=child.id ORDER BY (value.locale=$2::text) DESC,(value.locale='fr') DESC,value.locale LIMIT 1) child_translation ON true
WHERE child.parent_id=$1::uuid),'[]'::jsonb))`, item.PublicID, locale).Scan(&raw)
	if err != nil {
		return err
	}
	var detail struct {
		Translations  []Translation `json:"translations"`
		SubCategories []SubCategory `json:"sub_categories"`
	}
	if err = json.Unmarshal(raw, &detail); err != nil {
		return err
	}
	item.Translations, item.SubCategories = detail.Translations, detail.SubCategories
	return nil
}

// Options remplace la recherche de la source, qui n'avait aucun contrôle de
// permission et ne rendait que les titres.
func (repository *PostgresRepository) Options(ctx context.Context, locale string) ([]Option, error) {
	rows, err := repository.pool.Query(ctx, `SELECT category.id::text,category.parent_id::text,
COALESCE(translation.title,''),category.active,`+jobCountExpression+`
FROM professional.job_categories category
LEFT JOIN LATERAL (SELECT title FROM professional.job_category_translations value WHERE value.category_id=category.id ORDER BY (value.locale=$1::text) DESC,(value.locale='fr') DESC,value.locale LIMIT 1) translation ON true
ORDER BY category.parent_id NULLS FIRST,category.display_order,category.id`, normalizeLocale(locale))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	options := make([]Option, 0, 16)
	for rows.Next() {
		var option Option
		if err = rows.Scan(&option.PublicID, &option.ParentID, &option.Title, &option.Active, &option.JobCount); err != nil {
			return nil, err
		}
		options = append(options, option)
	}
	return options, rows.Err()
}

func (repository *PostgresRepository) Create(ctx context.Context, command CreateCommand) (MutationReceipt, error) {
	if err := validate(command.Input); err != nil {
		return MutationReceipt{}, err
	}
	hash := categoryHash(command.Input)
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, "professional.job_category.create", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if reused {
		return replayMutation(ctx, tx, stored)
	}
	if err = deferOrdering(ctx, tx); err != nil {
		return MutationReceipt{}, err
	}
	// La position est prise sous verrou, et non par un `count(*) + 1` que deux
	// créations simultanées liraient identique.
	var order int
	if err = tx.QueryRow(ctx, `SELECT COALESCE(max(display_order),0)+1 FROM professional.job_categories WHERE parent_id IS NULL`).Scan(&order); err != nil {
		return MutationReceipt{}, err
	}
	var id string
	if err = tx.QueryRow(ctx, `INSERT INTO professional.job_categories(icon_path,display_order,active,created_by)
VALUES(NULLIF(btrim($1),''),$2,$3,$4::uuid) RETURNING id::text`,
		command.Input.IconPath, order, command.Input.Active, command.ActorID).Scan(&id); err != nil {
		return MutationReceipt{}, translate(err)
	}
	if err = writeTranslation(ctx, tx, id, command.Input.Locale, command.Input.Title, command.Input.Subtitle,
		command.Input.BottomSEOTitle, command.Input.BottomSEODescription); err != nil {
		return MutationReceipt{}, translate(err)
	}
	if err = syncSubCategories(ctx, tx, id, command.Input.Locale, command.Input.SubCategories); err != nil {
		return MutationReceipt{}, err
	}
	if err = record(ctx, tx, command.ActorID, id, "professional.job_category.created", "JobCategoryCreated",
		map[string]any{"sub_category_count": len(command.Input.SubCategories), "active": command.Input.Active}); err != nil {
		return MutationReceipt{}, err
	}
	return finish(ctx, tx, "professional.job_category.create", command.IdempotencyKey, id, command.Input.Locale, repository)
}

func (repository *PostgresRepository) Update(ctx context.Context, command UpdateCommand) (MutationReceipt, error) {
	if err := validate(command.Input); err != nil {
		return MutationReceipt{}, err
	}
	hash := categoryHash(command.CategoryID, command.ExpectedVersion, command.Input)
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, "professional.job_category.update", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if reused {
		return replayMutation(ctx, tx, stored)
	}
	if err = deferOrdering(ctx, tx); err != nil {
		return MutationReceipt{}, err
	}
	id, current, parent, err := lockCategory(ctx, tx, command.CategoryID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if current != command.ExpectedVersion {
		return MutationReceipt{}, ErrVersionConflict
	}
	// Une sous-catégorie ne porte pas de sous-catégories : la base le refuse,
	// autant le dire ici plutôt que laisser passer une liste ignorée.
	if parent != nil && len(command.Input.SubCategories) > 0 {
		return MutationReceipt{}, ErrInvalidParent
	}
	if _, err = tx.Exec(ctx, `UPDATE professional.job_categories SET icon_path=NULLIF(btrim($2),''),active=$3,
administration_version=administration_version+1,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`,
		id, command.Input.IconPath, command.Input.Active); err != nil {
		return MutationReceipt{}, translate(err)
	}
	if err = writeTranslation(ctx, tx, id, command.Input.Locale, command.Input.Title, command.Input.Subtitle,
		command.Input.BottomSEOTitle, command.Input.BottomSEODescription); err != nil {
		return MutationReceipt{}, translate(err)
	}
	if parent == nil {
		if err = syncSubCategories(ctx, tx, id, command.Input.Locale, command.Input.SubCategories); err != nil {
			return MutationReceipt{}, err
		}
	}
	if err = record(ctx, tx, command.ActorID, id, "professional.job_category.updated", "JobCategoryUpdated",
		map[string]any{"sub_category_count": len(command.Input.SubCategories), "active": command.Input.Active}); err != nil {
		return MutationReceipt{}, err
	}
	return finish(ctx, tx, "professional.job_category.update", command.IdempotencyKey, id, command.Input.Locale, repository)
}

// Delete refuse de supprimer une catégorie qui sert encore. La source
// supprimait sans rien regarder : ses sous-catégories partaient avec elle, et
// les offres qui s'y rattachaient se retrouvaient sans catégorie.
func (repository *PostgresRepository) Delete(ctx context.Context, command DeleteCommand) (DeleteReceipt, error) {
	hash := categoryHash(command.CategoryID, command.ExpectedVersion)
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return DeleteReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, "professional.job_category.delete", command.IdempotencyKey, hash, command.ActorID)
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
	id, current, _, err := lockCategory(ctx, tx, command.CategoryID)
	if err != nil {
		return DeleteReceipt{}, err
	}
	if current != command.ExpectedVersion {
		return DeleteReceipt{}, ErrVersionConflict
	}
	var children, jobs, subTreeJobs int
	if err = tx.QueryRow(ctx, `SELECT
(SELECT count(*)::int FROM professional.job_categories WHERE parent_id=$1::uuid),
(SELECT count(*)::int FROM professional.jobs WHERE category_id=$1::uuid AND deleted_at IS NULL),
(SELECT count(*)::int FROM professional.jobs job WHERE job.deleted_at IS NULL
  AND job.category_id IN (SELECT id FROM professional.job_categories WHERE parent_id=$1::uuid))`, id).
		Scan(&children, &jobs, &subTreeJobs); err != nil {
		return DeleteReceipt{}, err
	}
	if children > 0 || jobs > 0 || subTreeJobs > 0 {
		return DeleteReceipt{}, ErrCategoryInUse
	}
	if _, err = tx.Exec(ctx, `DELETE FROM professional.job_categories WHERE id=$1::uuid`, id); err != nil {
		return DeleteReceipt{}, translate(err)
	}
	if err = record(ctx, tx, command.ActorID, id, "professional.job_category.deleted", "JobCategoryDeleted", map[string]any{}); err != nil {
		return DeleteReceipt{}, err
	}
	receipt := DeleteReceipt{CategoryID: id}
	if err = complete(ctx, tx, "professional.job_category.delete", command.IdempotencyKey, receipt); err != nil {
		return DeleteReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return DeleteReceipt{}, err
	}
	return receipt, nil
}

// syncSubCategories pose l'état complet de la branche. Une sous-catégorie
// absente de l'envoi est retirée — mais seulement si rien ne s'y rattache,
// là où la source la supprimait sans regarder.
func syncSubCategories(ctx context.Context, tx pgx.Tx, parentID, locale string, inputs []SubCategoryInput) error {
	rows, err := tx.Query(ctx, `SELECT id::text FROM professional.job_categories WHERE parent_id=$1::uuid FOR UPDATE`, parentID)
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
	rows.Close()
	if err = rows.Err(); err != nil {
		return err
	}
	kept := map[string]bool{}
	for index, input := range inputs {
		order := index + 1
		title := strings.TrimSpace(input.Title)
		if title == "" {
			return ErrInvalidInput
		}
		if input.PublicID == "" {
			var id string
			if err = tx.QueryRow(ctx, `INSERT INTO professional.job_categories(parent_id,icon_path,display_order,active)
VALUES($1::uuid,NULLIF(btrim($2),''),$3,$4) RETURNING id::text`,
				parentID, input.IconPath, order, input.Active).Scan(&id); err != nil {
				return translate(err)
			}
			if err = writeTranslation(ctx, tx, id, locale, title, input.Subtitle, input.BottomSEOTitle, input.BottomSEODescription); err != nil {
				return translate(err)
			}
			kept[id] = true
			continue
		}
		if uuid.Validate(input.PublicID) != nil || !existing[input.PublicID] || kept[input.PublicID] {
			return ErrInvalidParent
		}
		kept[input.PublicID] = true
		if _, err = tx.Exec(ctx, `UPDATE professional.job_categories SET display_order=$2,icon_path=NULLIF(btrim($3),''),
active=$4,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, input.PublicID, order, input.IconPath, input.Active); err != nil {
			return translate(err)
		}
		if err = writeTranslation(ctx, tx, input.PublicID, locale, title, input.Subtitle, input.BottomSEOTitle, input.BottomSEODescription); err != nil {
			return translate(err)
		}
	}
	for id := range existing {
		if kept[id] {
			continue
		}
		var jobs int
		if err = tx.QueryRow(ctx, `SELECT count(*)::int FROM professional.jobs WHERE category_id=$1::uuid AND deleted_at IS NULL`, id).Scan(&jobs); err != nil {
			return err
		}
		if jobs > 0 {
			return ErrCategoryInUse
		}
		if _, err = tx.Exec(ctx, `DELETE FROM professional.job_categories WHERE id=$1::uuid`, id); err != nil {
			return translate(err)
		}
	}
	return nil
}

// deferOrdering diffère l'unicité des positions, pour qu'une réorganisation
// reste atomique : l'ordre intermédiaire n'a pas à être valide.
func deferOrdering(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `SET CONSTRAINTS professional.professional_job_category_order_unique DEFERRED`)
	return err
}

func lockCategory(ctx context.Context, tx pgx.Tx, identifier string) (string, int64, *string, error) {
	var id string
	var version int64
	var parent *string
	err := tx.QueryRow(ctx, `SELECT id::text,administration_version,parent_id::text FROM professional.job_categories
WHERE id::text=$1 OR legacy_id::text=$1 FOR UPDATE`, identifier).Scan(&id, &version, &parent)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", 0, nil, ErrNotFound
	}
	return id, version, parent, err
}

func writeTranslation(ctx context.Context, tx pgx.Tx, id, locale, title, subtitle, seoTitle, seoDescription string) error {
	_, err := tx.Exec(ctx, `INSERT INTO professional.job_category_translations(category_id,locale,title,subtitle,bottom_seo_title,bottom_seo_description)
VALUES($1::uuid,$2,$3,NULLIF(btrim($4),''),NULLIF(btrim($5),''),NULLIF(btrim($6),''))
ON CONFLICT(category_id,locale) DO UPDATE SET title=EXCLUDED.title,subtitle=EXCLUDED.subtitle,
bottom_seo_title=EXCLUDED.bottom_seo_title,bottom_seo_description=EXCLUDED.bottom_seo_description`,
		id, normalizeLocale(locale), strings.TrimSpace(title), subtitle, seoTitle, seoDescription)
	return err
}

func finish(ctx context.Context, tx pgx.Tx, scope, key, id, locale string, repository *PostgresRepository) (MutationReceipt, error) {
	item, err := scanCategory(tx.QueryRow(ctx, categorySelectSQL("$1")+` WHERE category.id=$2::uuid`, normalizeLocale(locale), id))
	if err != nil {
		return MutationReceipt{}, err
	}
	receipt := MutationReceipt{Category: item}
	if err = complete(ctx, tx, scope, key, receipt); err != nil {
		return MutationReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return MutationReceipt{}, err
	}
	// Le détail est relu hors transaction : la fiche rendue est celle que
	// l'écran affichera.
	if err = repository.loadDetail(ctx, &receipt.Category, normalizeLocale(locale)); err != nil {
		return MutationReceipt{}, err
	}
	return receipt, nil
}

// validate tient ce que la source validait — titre, sous-titre et icône
// obligatoires — et le tient aussi pour les sous-catégories, où la source
// lisait `$subCategory['subtitle']` sans garde et plantait s'il manquait.
func validate(input Input) error {
	title := strings.TrimSpace(input.Title)
	if len(title) < 3 || len(title) > 255 {
		return ErrInvalidInput
	}
	if len(strings.TrimSpace(input.Subtitle)) < 3 {
		return ErrInvalidInput
	}
	if strings.TrimSpace(input.IconPath) == "" {
		return ErrInvalidInput
	}
	if len(input.SubCategories) > 100 {
		return ErrInvalidInput
	}
	for _, child := range input.SubCategories {
		childTitle := strings.TrimSpace(child.Title)
		if len(childTitle) < 3 || len(childTitle) > 255 {
			return ErrInvalidInput
		}
		if len(strings.TrimSpace(child.Subtitle)) < 3 {
			return ErrInvalidInput
		}
		if strings.TrimSpace(child.IconPath) == "" {
			return ErrInvalidInput
		}
	}
	return nil
}

func translate(err error) error {
	var pgErr interface{ SQLState() string }
	if errors.As(err, &pgErr) {
		switch pgErr.SQLState() {
		case "23505":
			return ErrInvalidParent
		case "23514":
			return ErrInvalidInput
		case "23503":
			return ErrInvalidParent
		}
	}
	return err
}

type rowScanner interface{ Scan(...any) error }

func scanCategory(row rowScanner) (Category, error) {
	var item Category
	if err := row.Scan(&item.PublicID, &item.LegacyID, &item.DisplayOrder, &item.IconPath, &item.Active,
		&item.Title, &item.Subtitle, &item.BottomSEOTitle, &item.BottomSEODescription,
		&item.JobCount, &item.SubCategoryCount, &item.JobCountWithSubCategories,
		&item.Version, &item.CreatedAt, &item.UpdatedAt); err != nil {
		return Category{}, err
	}
	return item, nil
}

func normalizeQuery(query Query) Query {
	query.Search = strings.TrimSpace(query.Search)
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

func categoryHash(values ...any) string {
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

// record journalise sans donnée personnelle : ni titre, ni sous-titre, ni
// contenu SEO ne traversent l'audit ou l'outbox.
func record(ctx context.Context, tx pgx.Tx, actorID, categoryID, action, event string, changes map[string]any) error {
	encoded, _ := json.Marshal(changes)
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes,context) VALUES($1::uuid,$2,'job_category',$3,$4::jsonb,'{"contains_private_data":false}'::jsonb)`, actorID, action, categoryID, encoded); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata) VALUES('job_category',$1,$2,jsonb_build_object('category_public_id',$1::text)||$3::jsonb,'{"contains_private_data":false}'::jsonb)`, categoryID, event, encoded)
	return err
}
