package storeproducts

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

// Les agrégats de vente sont des sous-requêtes corrélées, et non des
// jointures : un produit sans vente compte zéro et reste visible. Laravel
// joignait `product_orders` en jointure interne pour trier, de sorte que
// choisir un tri masquait tout produit jamais vendu.
const salesCountExpression = `(SELECT count(*)::int FROM commerce.sales sale
 WHERE sale.product_id=product.id AND sale.item_kind='product' AND sale.status<>'refunded')`

const netIncomeExpression = `COALESCE((SELECT sum(sale.seller_net_minor) FROM commerce.sales sale
 WHERE sale.product_id=product.id AND sale.item_kind='product' AND sale.status<>'refunded'),0)::bigint`

const soldQuantityExpression = `COALESCE((SELECT sum(item.quantity) FROM commerce.order_items item
 JOIN commerce.sales sale ON sale.order_item_id=item.id
 WHERE item.product_id=product.id AND sale.status<>'refunded'),0)::int`

const liveDiscountExpression = `EXISTS(SELECT 1 FROM commerce.product_discounts discount
 WHERE discount.product_id=product.id AND discount.status='active'
 AND discount.starts_at<=CURRENT_TIMESTAMP AND discount.ends_at>CURRENT_TIMESTAMP)`

func productSelectSQL(locale string) string {
	return `SELECT product.id::text,product.legacy_id,product.slug,product.product_type,product.status,
product.creator_account_id::text,COALESCE(creator.display_name,''),
EXISTS(SELECT 1 FROM identity.account_roles link JOIN identity.roles role ON role.id=link.role_id WHERE link.account_id=product.creator_account_id AND role.is_administrator),
product.category_id::text,COALESCE(category_translation.title,''),COALESCE(translation.title,''),
product.currency,product.price_minor,product.reward_points,product.tax_basis_points,
product.commission_type,product.commission_basis_points,product.commission_fixed_minor,
product.delivery_fee_minor,product.delivery_estimated_days,
product.ordering_enabled,product.unlimited_inventory,product.inventory,product.inventory_warning,
` + soldQuantityExpression + `,` + salesCountExpression + `,` + netIncomeExpression + `,
product.rating::text,product.review_count,` + liveDiscountExpression + `,
COALESCE(product.message_for_reviewer,''),COALESCE(product.moderation_note,''),product.moderated_by::text,
product.submitted_at,product.published_at,product.inventory_updated_at,
product.administration_version,product.created_at,product.updated_at
FROM commerce.products product
LEFT JOIN identity.accounts creator ON creator.id=product.creator_account_id
LEFT JOIN commerce.product_categories category ON category.id=product.category_id
LEFT JOIN LATERAL (SELECT title FROM commerce.product_category_translations value WHERE value.category_id=category.id ORDER BY (value.locale=` + locale + `::text) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) category_translation ON true
LEFT JOIN LATERAL (SELECT title FROM commerce.product_translations value WHERE value.product_id=product.id ORDER BY (value.locale=` + locale + `::text) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true`
}

// productFilter : $1 recherche, $2 categorie, $3 statut, $4 createur,
// $5 produits maison, $6 remise en cours. La langue n'y figure pas : le
// comptage et la synthese ne la lisent pas, et un parametre declare mais
// jamais utilise fait echouer la preparation de la requete.
const productFilter = ` WHERE product.deleted_at IS NULL
AND ($1::text='' OR product.slug ILIKE '%'||$1::text||'%' OR EXISTS(SELECT 1 FROM commerce.product_translations value WHERE value.product_id=product.id AND value.title ILIKE '%'||$1::text||'%'))
AND ($2::text='' OR product.category_id::text=$2::text OR category.legacy_id::text=$2::text)
AND ($3::text='' OR product.status=$3::text)
AND ($4::text='' OR product.creator_account_id::text=$4::text)
AND (NOT $5::boolean OR EXISTS(SELECT 1 FROM identity.account_roles link JOIN identity.roles role ON role.id=link.role_id WHERE link.account_id=product.creator_account_id AND role.is_administrator))
AND (NOT $6::boolean OR ` + liveDiscountExpression + `)`

func (repository *PostgresRepository) List(ctx context.Context, query Query) (Page, error) {
	query = normalizeQuery(query)
	filters := []any{query.Search, query.CategoryID, query.Status, query.Creator, query.InHouseOnly, query.Discounted}
	countSQL := `SELECT count(*)::int FROM commerce.products product
LEFT JOIN commerce.product_categories category ON category.id=product.category_id` + productFilter
	var total int
	if err := repository.pool.QueryRow(ctx, countSQL, filters...).Scan(&total); err != nil {
		return Page{}, err
	}
	rows, err := repository.pool.Query(ctx, productSelectSQL("$7")+productFilter+productOrder(query.Sort)+` LIMIT $8 OFFSET $9`,
		append(append([]any{}, filters...), normalizeLocale(query.Locale), query.PerPage, (query.Page-1)*query.PerPage)...)
	if err != nil {
		return Page{}, err
	}
	defer rows.Close()
	items := make([]Product, 0, query.PerPage)
	for rows.Next() {
		item, scanErr := scanProduct(rows)
		if scanErr != nil {
			return Page{}, scanErr
		}
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		return Page{}, err
	}
	summary, err := repository.summary(ctx, query)
	if err != nil {
		return Page{}, err
	}
	last := int(math.Ceil(float64(total) / float64(query.PerPage)))
	if last < 1 {
		last = 1
	}
	return Page{Items: items, Page: PageMetadata{CurrentPage: query.Page, LastPage: last, PerPage: query.PerPage, Total: total}, Summary: summary}, nil
}

// productOrder ordonne sans jamais filtrer. La valeur est validée en amont,
// donc jamais concaténée depuis l'entrée brute.
func productOrder(sort string) string {
	switch sort {
	case "created_at_asc":
		return ` ORDER BY product.created_at ASC,product.id DESC`
	case "updated_at_asc":
		return ` ORDER BY product.updated_at ASC,product.id DESC`
	case "updated_at_desc":
		return ` ORDER BY product.updated_at DESC,product.id DESC`
	case "price_asc":
		return ` ORDER BY product.price_minor ASC NULLS LAST,product.id DESC`
	case "price_desc":
		return ` ORDER BY product.price_minor DESC NULLS LAST,product.id DESC`
	case "sales_asc":
		return ` ORDER BY ` + salesCountExpression + ` ASC,product.id DESC`
	case "sales_desc":
		return ` ORDER BY ` + salesCountExpression + ` DESC,product.id DESC`
	case "income_asc":
		return ` ORDER BY ` + netIncomeExpression + ` ASC,product.id DESC`
	case "income_desc":
		return ` ORDER BY ` + netIncomeExpression + ` DESC,product.id DESC`
	case "inventory_asc":
		return ` ORDER BY (product.inventory-` + soldQuantityExpression + `) ASC NULLS LAST,product.id DESC`
	case "inventory_desc":
		return ` ORDER BY (product.inventory-` + soldQuantityExpression + `) DESC NULLS LAST,product.id DESC`
	default:
		return ` ORDER BY product.created_at DESC,product.id DESC`
	}
}

func (repository *PostgresRepository) summary(ctx context.Context, query Query) (Summary, error) {
	var summary Summary
	err := repository.pool.QueryRow(ctx, `SELECT count(*)::int,
count(*) FILTER (WHERE product.status='active')::int,
count(*) FILTER (WHERE product.status='pending')::int,
count(*) FILTER (WHERE product.status='draft')::int,
count(*) FILTER (WHERE product.status='inactive')::int,
count(*) FILTER (WHERE product.product_type='physical')::int,
count(*) FILTER (WHERE product.product_type='virtual')::int,
COALESCE(sum(`+salesCountExpression+`) FILTER (WHERE product.product_type='physical'),0)::int,
COALESCE(sum(`+salesCountExpression+`) FILTER (WHERE product.product_type='virtual'),0)::int,
COALESCE(sum(`+netIncomeExpression+`),0)::bigint
FROM commerce.products product
LEFT JOIN commerce.product_categories category ON category.id=product.category_id`+productFilter,
		query.Search, query.CategoryID, query.Status, query.Creator, query.InHouseOnly, query.Discounted).
		Scan(&summary.Total, &summary.Active, &summary.Pending, &summary.Draft, &summary.Inactive,
			&summary.PhysicalProducts, &summary.VirtualProducts, &summary.PhysicalSales, &summary.VirtualSales, &summary.NetIncomeMinor)
	return summary, err
}

// Export rend la liste complète du périmètre filtré, plafonnée : la source
// construisait un tableau Excel en mémoire sans aucune borne.
func (repository *PostgresRepository) Export(ctx context.Context, query Query) ([]Product, error) {
	query = normalizeQuery(query)
	filters := []any{query.Search, query.CategoryID, query.Status, query.Creator, query.InHouseOnly, query.Discounted}
	var total int
	if err := repository.pool.QueryRow(ctx, `SELECT count(*)::int FROM commerce.products product
LEFT JOIN commerce.product_categories category ON category.id=product.category_id`+productFilter, filters...).Scan(&total); err != nil {
		return nil, err
	}
	if total > 100000 {
		return nil, ErrExportTooLarge
	}
	rows, err := repository.pool.Query(ctx, productSelectSQL("$7")+productFilter+productOrder(query.Sort),
		append(append([]any{}, filters...), normalizeLocale(query.Locale))...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]Product, 0, total)
	for rows.Next() {
		item, scanErr := scanProduct(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (repository *PostgresRepository) Find(ctx context.Context, identifier, locale string) (Product, error) {
	locale = normalizeLocale(locale)
	item, err := scanProduct(repository.pool.QueryRow(ctx,
		productSelectSQL("$1")+` WHERE product.deleted_at IS NULL AND (product.id::text=$2 OR product.legacy_id::text=$2)`, locale, identifier))
	if errors.Is(err, pgx.ErrNoRows) {
		return Product{}, ErrNotFound
	}
	if err != nil {
		return Product{}, err
	}
	if err = repository.loadDetail(ctx, &item, locale); err != nil {
		return Product{}, err
	}
	return item, nil
}

// loadDetail charge tout ce que le formulaire d'édition montrait : contenus
// par langue, médias, fichiers, FAQ, options de filtre et spécifications.
func (repository *PostgresRepository) loadDetail(ctx context.Context, item *Product, locale string) error {
	var raw []byte
	err := repository.pool.QueryRow(ctx, `SELECT jsonb_build_object(
'translations',COALESCE((SELECT jsonb_agg(jsonb_build_object('locale',value.locale,'title',value.title,'summary',COALESCE(value.summary,''),'description',COALESCE(value.description,''),'seo_description',COALESCE(value.seo_description,'')) ORDER BY value.locale) FROM commerce.product_translations value WHERE value.product_id=$1::uuid),'[]'::jsonb),
'media',COALESCE((SELECT jsonb_agg(jsonb_build_object('public_id',value.id::text,'kind',value.media_type,'path',value.path) ORDER BY value.media_type,value.display_order,value.id) FROM commerce.product_media value WHERE value.product_id=$1::uuid),'[]'::jsonb),
'files',COALESCE((SELECT jsonb_agg(jsonb_build_object('public_id',value.id::text,'legacy_id',value.legacy_id,'display_order',value.display_order,'title',COALESCE(file_translation.title,'')) ORDER BY value.display_order,value.id) FROM commerce.product_files value LEFT JOIN LATERAL (SELECT title FROM commerce.product_file_translations translation WHERE translation.product_file_id=value.id ORDER BY (translation.locale=$2) DESC,translation.locale LIMIT 1) file_translation ON true WHERE value.product_id=$1::uuid AND value.deleted_at IS NULL),'[]'::jsonb),
'faqs',COALESCE((SELECT jsonb_agg(jsonb_build_object('public_id',value.id::text,'legacy_id',value.legacy_id,'display_order',value.display_order,'title',COALESCE(faq_translation.title,''),'answer',COALESCE(faq_translation.answer,''),'version',value.administration_version) ORDER BY value.display_order,value.id) FROM commerce.product_faqs value LEFT JOIN LATERAL (SELECT title,answer FROM commerce.product_faq_translations translation WHERE translation.faq_id=value.id ORDER BY (translation.locale=$2) DESC,translation.locale LIMIT 1) faq_translation ON true WHERE value.product_id=$1::uuid),'[]'::jsonb),
'filter_option_ids',COALESCE((SELECT jsonb_agg(value.option_id::text ORDER BY value.option_id) FROM commerce.product_selected_filter_options value WHERE value.product_id=$1::uuid),'[]'::jsonb),
'selected_specifications',COALESCE((SELECT jsonb_agg(jsonb_build_object('public_id',value.id::text,'specification_id',value.specification_id::text,'label',COALESCE(specification_translation.title,''),'input_type',value.input_type,'display_order',value.display_order,'value',COALESCE(selected_translation.value,''),'multi_values',COALESCE((SELECT jsonb_agg(link.multi_value_id::text) FROM commerce.product_selected_specification_multi_values link WHERE link.selected_specification_id=value.id),'[]'::jsonb)) ORDER BY value.display_order,value.id) FROM commerce.product_selected_specifications value LEFT JOIN LATERAL (SELECT title FROM commerce.product_specification_translations translation WHERE translation.specification_id=value.specification_id ORDER BY (translation.locale=$2) DESC,translation.locale LIMIT 1) specification_translation ON true LEFT JOIN LATERAL (SELECT translation.value FROM commerce.product_selected_specification_translations translation WHERE translation.selected_specification_id=value.id ORDER BY (translation.locale=$2) DESC,translation.locale LIMIT 1) selected_translation ON true WHERE value.product_id=$1::uuid),'[]'::jsonb))`,
		item.PublicID, locale).Scan(&raw)
	if err != nil {
		return err
	}
	var detail struct {
		Translations           []Translation           `json:"translations"`
		Media                  []Media                 `json:"media"`
		Files                  []FileEntry             `json:"files"`
		Faqs                   []Faq                   `json:"faqs"`
		FilterOptionIDs        []string                `json:"filter_option_ids"`
		SelectedSpecifications []SelectedSpecification `json:"selected_specifications"`
	}
	if err = json.Unmarshal(raw, &detail); err != nil {
		return err
	}
	item.Translations, item.Media, item.Files = detail.Translations, detail.Media, detail.Files
	item.Faqs, item.FilterOptionIDs, item.SelectedSpecifications = detail.Faqs, detail.FilterOptionIDs, detail.SelectedSpecifications
	return nil
}

func (repository *PostgresRepository) FormOptions(ctx context.Context, locale string) (FormOptions, error) {
	locale = normalizeLocale(locale)
	options := FormOptions{Categories: make([]CategoryOption, 0, 16), Creators: make([]CreatorOption, 0, 32)}
	categoryRows, err := repository.pool.Query(ctx, `SELECT category.id::text,category.parent_id::text,COALESCE(translation.title,''),category.slug,category.enabled
FROM commerce.product_categories category
LEFT JOIN LATERAL (SELECT title FROM commerce.product_category_translations value WHERE value.category_id=category.id ORDER BY (value.locale=$1::text) DESC,(value.locale='fr') DESC,value.locale LIMIT 1) translation ON true
ORDER BY category.parent_id NULLS FIRST,category.display_order,translation.title`, locale)
	if err != nil {
		return options, err
	}
	for categoryRows.Next() {
		var option CategoryOption
		if err = categoryRows.Scan(&option.PublicID, &option.ParentID, &option.Title, &option.Slug, &option.Enabled); err != nil {
			categoryRows.Close()
			return options, err
		}
		options.Categories = append(options.Categories, option)
	}
	categoryRows.Close()
	if err = categoryRows.Err(); err != nil {
		return options, err
	}
	// Les créateurs possibles sont les comptes qui possèdent déjà un produit
	// et les comptes du personnel : la source offrait une recherche libre sur
	// tous les comptes, y compris ceux qui ne vendront jamais.
	creatorRows, err := repository.pool.Query(ctx, `SELECT account.id::text,account.display_name,
EXISTS(SELECT 1 FROM identity.account_roles link JOIN identity.roles role ON role.id=link.role_id WHERE link.account_id=account.id AND role.is_administrator)
FROM identity.accounts account
WHERE account.deleted_at IS NULL AND account.status='active'
AND (EXISTS(SELECT 1 FROM commerce.products product WHERE product.creator_account_id=account.id)
 OR EXISTS(SELECT 1 FROM identity.account_roles link JOIN identity.roles role ON role.id=link.role_id WHERE link.account_id=account.id AND role.is_administrator))
ORDER BY lower(account.display_name),account.id LIMIT 500`)
	if err != nil {
		return options, err
	}
	defer creatorRows.Close()
	for creatorRows.Next() {
		var option CreatorOption
		if err = creatorRows.Scan(&option.PublicID, &option.Name, &option.IsStaff); err != nil {
			return options, err
		}
		options.Creators = append(options.Creators, option)
	}
	if err = creatorRows.Err(); err != nil {
		return options, err
	}
	if err = repository.pool.QueryRow(ctx, `SELECT COALESCE((SELECT currency FROM commerce.products WHERE deleted_at IS NULL ORDER BY created_at DESC LIMIT 1),'EUR')`).Scan(&options.Currency); err != nil {
		return options, err
	}
	return options, nil
}

func (repository *PostgresRepository) CategoryFilters(ctx context.Context, category, locale string) ([]FilterOption, error) {
	locale = normalizeLocale(locale)
	var raw []byte
	err := repository.pool.QueryRow(ctx, `SELECT COALESCE((SELECT jsonb_agg(jsonb_build_object(
'public_id',filter.id::text,'title',COALESCE(filter_translation.title,''),
'options',COALESCE((SELECT jsonb_agg(jsonb_build_object('public_id',option.id::text,'title',COALESCE(option_translation.title,'')) ORDER BY option.display_order,option.id) FROM commerce.product_filter_options option LEFT JOIN LATERAL (SELECT title FROM commerce.product_filter_option_translations value WHERE value.option_id=option.id ORDER BY (value.locale=$2) DESC,value.locale LIMIT 1) option_translation ON true WHERE option.filter_id=filter.id),'[]'::jsonb))
ORDER BY filter.id)
FROM commerce.product_filters filter
LEFT JOIN LATERAL (SELECT title FROM commerce.product_filter_translations value WHERE value.filter_id=filter.id ORDER BY (value.locale=$2) DESC,value.locale LIMIT 1) filter_translation ON true
JOIN commerce.product_categories category ON category.id=filter.category_id
WHERE category.id::text=$1 OR category.legacy_id::text=$1),'[]'::jsonb)`, category, locale).Scan(&raw)
	if err != nil {
		return nil, err
	}
	filters := make([]FilterOption, 0)
	return filters, json.Unmarshal(raw, &filters)
}

func (repository *PostgresRepository) CategorySpecifications(ctx context.Context, category, locale string) ([]SpecificationOption, error) {
	locale = normalizeLocale(locale)
	var raw []byte
	err := repository.pool.QueryRow(ctx, `SELECT COALESCE((SELECT jsonb_agg(jsonb_build_object(
'public_id',specification.id::text,'label',COALESCE(specification_translation.title,''),'input_type',specification.input_type,
'multi_values',COALESCE((SELECT jsonb_agg(jsonb_build_object('public_id',value.id::text,'label',COALESCE(value_translation.title,'')) ORDER BY value.display_order,value.id) FROM commerce.product_specification_multi_values value LEFT JOIN LATERAL (SELECT title FROM commerce.product_specification_multi_value_translations translation WHERE translation.multi_value_id=value.id ORDER BY (translation.locale=$2) DESC,translation.locale LIMIT 1) value_translation ON true WHERE value.specification_id=specification.id),'[]'::jsonb))
ORDER BY specification.id)
FROM commerce.product_specifications specification
LEFT JOIN LATERAL (SELECT title FROM commerce.product_specification_translations value WHERE value.specification_id=specification.id ORDER BY (value.locale=$2) DESC,value.locale LIMIT 1) specification_translation ON true
JOIN commerce.product_specification_categories link ON link.specification_id=specification.id
JOIN commerce.product_categories category ON category.id=link.category_id
WHERE category.id::text=$1 OR category.legacy_id::text=$1),'[]'::jsonb)`, category, locale).Scan(&raw)
	if err != nil {
		return nil, err
	}
	specifications := make([]SpecificationOption, 0)
	return specifications, json.Unmarshal(raw, &specifications)
}

func (repository *PostgresRepository) Create(ctx context.Context, command CreateCommand) (MutationReceipt, error) {
	input := command.Input
	if err := validateCommission(input.Commission); err != nil {
		return MutationReceipt{}, err
	}
	hash := productHash(input)
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, "commerce.store_product.create", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if reused {
		return replayMutation(ctx, tx, stored)
	}
	if err = validateCreator(ctx, tx, input.CreatorID); err != nil {
		return MutationReceipt{}, err
	}
	if err = ensureSlugFree(ctx, tx, input.Slug, ""); err != nil {
		return MutationReceipt{}, err
	}
	var id string
	// Le produit naît en attente, sans catégorie ni prix : c'est exactement ce
	// que la source créait, le reste arrivant par la fiche d'édition. Son
	// stock part à zéro, car la base exige qu'un produit non illimité dise
	// combien il en reste — la source le laissait nul, donc indéterminé.
	err = tx.QueryRow(ctx, `INSERT INTO commerce.products(creator_account_id,slug,product_type,status,currency,unlimited_inventory,inventory,ordering_enabled,
reward_points,tax_basis_points,commission_type,commission_basis_points,commission_fixed_minor,submitted_at,created_at,updated_at)
VALUES($1::uuid,$2,$3,'pending',(SELECT COALESCE((SELECT currency FROM commerce.products WHERE deleted_at IS NULL ORDER BY created_at DESC LIMIT 1),'EUR')),
false,0,$4,$5,$6,$7,$8,$9,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP) RETURNING id::text`,
		input.CreatorID, input.Slug, input.ProductType, input.OrderingEnabled,
		input.RewardPoints, input.TaxBasisPoints, input.Commission.Kind, input.Commission.BasisPoints, input.Commission.FixedMinor).Scan(&id)
	if err != nil {
		return MutationReceipt{}, translate(err)
	}
	if err = writeTranslation(ctx, tx, id, input.Locale, input.Title, input.Summary, input.Description, input.SEODescription); err != nil {
		return MutationReceipt{}, translate(err)
	}
	if err = record(ctx, tx, command.ActorID, id, "commerce.store_product.created", "StoreProductCreated", map[string]any{"product_type": input.ProductType, "status": "pending"}); err != nil {
		return MutationReceipt{}, err
	}
	item, err := repository.reread(ctx, tx, id, input.Locale)
	if err != nil {
		return MutationReceipt{}, err
	}
	receipt := MutationReceipt{Product: item}
	if err = complete(ctx, tx, "commerce.store_product.create", command.IdempotencyKey, receipt); err != nil {
		return MutationReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return MutationReceipt{}, err
	}
	return receipt, nil
}

func (repository *PostgresRepository) Update(ctx context.Context, command UpdateCommand) (MutationReceipt, error) {
	input := command.Input
	if err := validateCommission(input.Commission); err != nil {
		return MutationReceipt{}, err
	}
	// Les exigences de la source sont tenues : catégorie, inventaire, vignette
	// et au moins une image.
	if !input.UnlimitedInventory && input.Inventory == nil {
		return MutationReceipt{}, ErrInvalidInput
	}
	if strings.TrimSpace(input.Thumbnail) == "" || len(input.Images) == 0 {
		return MutationReceipt{}, ErrInvalidInput
	}
	hash := productHash(command.ProductID, command.ExpectedVersion, input)
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, "commerce.store_product.update", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if reused {
		return replayMutation(ctx, tx, stored)
	}
	id, current, err := lockProduct(ctx, tx, command.ProductID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if current != command.ExpectedVersion {
		return MutationReceipt{}, ErrVersionConflict
	}
	if err = validateCreator(ctx, tx, input.CreatorID); err != nil {
		return MutationReceipt{}, err
	}
	if err = validateCategory(ctx, tx, input.CategoryID); err != nil {
		return MutationReceipt{}, err
	}
	if err = ensureSlugFree(ctx, tx, input.Slug, id); err != nil {
		return MutationReceipt{}, err
	}
	// L'inventaire n'est daté que s'il change réellement : la source écrivait
	// l'horodatage à chaque enregistrement.
	if _, err = tx.Exec(ctx, `UPDATE commerce.products SET creator_account_id=$2::uuid,category_id=$3::uuid,product_type=$4,slug=$5,status=$6,
price_minor=COALESCE($7,0),reward_points=$8,tax_basis_points=$9,commission_type=$10,commission_basis_points=$11,commission_fixed_minor=$12,
delivery_fee_minor=$13,delivery_estimated_days=$14,ordering_enabled=$15,unlimited_inventory=$16,inventory=$17,inventory_warning=$18,
message_for_reviewer=NULLIF(btrim($19),''),
inventory_updated_at=CASE WHEN $16::boolean THEN inventory_updated_at WHEN inventory IS DISTINCT FROM $17::int THEN CURRENT_TIMESTAMP ELSE inventory_updated_at END,
published_at=CASE WHEN $6='active' THEN COALESCE(published_at,CURRENT_TIMESTAMP) ELSE published_at END,
administration_version=administration_version+1,updated_at=CURRENT_TIMESTAMP
WHERE id=$1::uuid`,
		id, input.CreatorID, input.CategoryID, input.ProductType, input.Slug, input.Status,
		input.PriceMinor, input.RewardPoints, input.TaxBasisPoints, input.Commission.Kind, input.Commission.BasisPoints, input.Commission.FixedMinor,
		input.DeliveryFeeMinor, input.DeliveryDays, input.OrderingEnabled, input.UnlimitedInventory, input.Inventory, input.InventoryWarning,
		input.MessageForReviewer); err != nil {
		return MutationReceipt{}, translate(err)
	}
	if err = writeTranslation(ctx, tx, id, input.Locale, input.Title, input.Summary, input.Description, input.SEODescription); err != nil {
		return MutationReceipt{}, translate(err)
	}
	if err = syncMedia(ctx, tx, id, input); err != nil {
		return MutationReceipt{}, translate(err)
	}
	if err = syncFilterOptions(ctx, tx, id, input.CategoryID, input.FilterOptionIDs); err != nil {
		return MutationReceipt{}, err
	}
	if err = syncSpecifications(ctx, tx, id, input.CategoryID, input.Locale, input.Specifications); err != nil {
		return MutationReceipt{}, err
	}
	if err = record(ctx, tx, command.ActorID, id, "commerce.store_product.updated", "StoreProductUpdated", map[string]any{"status": input.Status, "product_type": input.ProductType}); err != nil {
		return MutationReceipt{}, err
	}
	item, err := repository.reread(ctx, tx, id, input.Locale)
	if err != nil {
		return MutationReceipt{}, err
	}
	receipt := MutationReceipt{Product: item}
	if err = complete(ctx, tx, "commerce.store_product.update", command.IdempotencyKey, receipt); err != nil {
		return MutationReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return MutationReceipt{}, err
	}
	return receipt, nil
}

// Moderate remplace les trois mutations GET de la source par une écriture
// unique et versionnée, qui trace son auteur et sa note.
func (repository *PostgresRepository) Moderate(ctx context.Context, command ModerateCommand) (MutationReceipt, error) {
	if command.Status != "active" && command.Status != "inactive" && command.Status != "pending" {
		return MutationReceipt{}, ErrInvalidInput
	}
	hash := productHash(command.ProductID, command.ExpectedVersion, command.Status, command.Note)
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, "commerce.store_product.moderate", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if reused {
		return replayMutation(ctx, tx, stored)
	}
	id, current, err := lockProduct(ctx, tx, command.ProductID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if current != command.ExpectedVersion {
		return MutationReceipt{}, ErrVersionConflict
	}
	// Publier exige une fiche complète : la base refuse un produit actif sans
	// date de publication, et un produit actif sans catégorie ni prix n'est
	// pas vendable. Laravel approuvait n'importe quelle fiche, même vide.
	if command.Status == "active" {
		var sellable bool
		if err = tx.QueryRow(ctx, `SELECT category_id IS NOT NULL AND price_minor IS NOT NULL
AND EXISTS(SELECT 1 FROM commerce.product_translations value WHERE value.product_id=$1::uuid)
AND EXISTS(SELECT 1 FROM commerce.product_media value WHERE value.product_id=$1::uuid AND value.media_type='thumbnail')
FROM commerce.products WHERE id=$1::uuid`, id).Scan(&sellable); err != nil {
			return MutationReceipt{}, err
		}
		if !sellable {
			return MutationReceipt{}, ErrInvalidInput
		}
	}
	if _, err = tx.Exec(ctx, `UPDATE commerce.products SET status=$2,
moderated_by=$3::uuid,moderation_note=NULLIF(btrim($4),''),
published_at=CASE WHEN $2='active' THEN COALESCE(published_at,CURRENT_TIMESTAMP) ELSE published_at END,
administration_version=administration_version+1,updated_at=CURRENT_TIMESTAMP
WHERE id=$1::uuid`, id, command.Status, command.ActorID, command.Note); err != nil {
		return MutationReceipt{}, translate(err)
	}
	if err = record(ctx, tx, command.ActorID, id, "commerce.store_product.moderated", "StoreProductModerated", map[string]any{"status": command.Status}); err != nil {
		return MutationReceipt{}, err
	}
	item, err := repository.reread(ctx, tx, id, "")
	if err != nil {
		return MutationReceipt{}, err
	}
	receipt := MutationReceipt{Product: item}
	if err = complete(ctx, tx, "commerce.store_product.moderate", command.IdempotencyKey, receipt); err != nil {
		return MutationReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return MutationReceipt{}, err
	}
	return receipt, nil
}

// Delete archive le produit au lieu de le détruire dès qu'il a été vendu : une
// ligne de commande le référence, et le registre financier ne se réécrit pas.
// Laravel appelait `delete()` sans regarder les ventes.
func (repository *PostgresRepository) Delete(ctx context.Context, command DeleteCommand) (DeleteReceipt, error) {
	hash := productHash(command.ProductID, command.ExpectedVersion)
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return DeleteReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, "commerce.store_product.delete", command.IdempotencyKey, hash, command.ActorID)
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
	id, current, err := lockProduct(ctx, tx, command.ProductID)
	if err != nil {
		return DeleteReceipt{}, err
	}
	if current != command.ExpectedVersion {
		return DeleteReceipt{}, ErrVersionConflict
	}
	var sold bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commerce.order_items WHERE product_id=$1::uuid)
 OR EXISTS(SELECT 1 FROM commerce.sales WHERE product_id=$1::uuid)`, id).Scan(&sold); err != nil {
		return DeleteReceipt{}, err
	}
	if sold {
		// Un produit vendu est retiré de la vitrine, jamais effacé.
		if _, err = tx.Exec(ctx, `UPDATE commerce.products SET status='inactive',deleted_at=CURRENT_TIMESTAMP,
administration_version=administration_version+1,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, id); err != nil {
			return DeleteReceipt{}, translate(err)
		}
	} else if _, err = tx.Exec(ctx, `DELETE FROM commerce.products WHERE id=$1::uuid`, id); err != nil {
		return DeleteReceipt{}, translate(err)
	}
	if err = record(ctx, tx, command.ActorID, id, "commerce.store_product.deleted", "StoreProductDeleted", map[string]any{"archived": sold}); err != nil {
		return DeleteReceipt{}, err
	}
	receipt := DeleteReceipt{ProductID: id}
	if err = complete(ctx, tx, "commerce.store_product.delete", command.IdempotencyKey, receipt); err != nil {
		return DeleteReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return DeleteReceipt{}, err
	}
	return receipt, nil
}

func (repository *PostgresRepository) SaveFaq(ctx context.Context, command FaqCommand) (FaqReceipt, error) {
	input := command.Input
	if strings.TrimSpace(input.Title) == "" || strings.TrimSpace(input.Answer) == "" {
		return FaqReceipt{}, ErrInvalidInput
	}
	scope := "commerce.store_product.faq.create"
	if command.FaqID != "" {
		scope = "commerce.store_product.faq.update"
	}
	hash := productHash(command.ProductID, command.FaqID, command.ExpectedVersion, input)
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return FaqReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, scope, command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return FaqReceipt{}, err
	}
	if reused {
		var receipt FaqReceipt
		if err = json.Unmarshal(stored, &receipt); err != nil {
			return FaqReceipt{}, err
		}
		receipt.Reused = true
		return receipt, tx.Commit(ctx)
	}
	productID, _, err := lockProduct(ctx, tx, command.ProductID)
	if err != nil {
		return FaqReceipt{}, err
	}
	locale := normalizeLocale(input.Locale)
	var faqID string
	if command.FaqID == "" {
		order := input.Order
		if order < 1 {
			if err = tx.QueryRow(ctx, `SELECT COALESCE(max(display_order),0)+1 FROM commerce.product_faqs WHERE product_id=$1::uuid`, productID).Scan(&order); err != nil {
				return FaqReceipt{}, err
			}
		}
		if err = tx.QueryRow(ctx, `INSERT INTO commerce.product_faqs(product_id,creator_account_id,display_order,created_by)
VALUES($1::uuid,(SELECT creator_account_id FROM commerce.products WHERE id=$1::uuid),$2,$3::uuid) RETURNING id::text`,
			productID, order, command.ActorID).Scan(&faqID); err != nil {
			return FaqReceipt{}, translate(err)
		}
	} else {
		var current int64
		if err = tx.QueryRow(ctx, `SELECT id::text,administration_version FROM commerce.product_faqs
WHERE (id::text=$2 OR legacy_id::text=$2) AND product_id=$1::uuid FOR UPDATE`, productID, command.FaqID).Scan(&faqID, &current); errors.Is(err, pgx.ErrNoRows) {
			return FaqReceipt{}, ErrFaqNotFound
		} else if err != nil {
			return FaqReceipt{}, err
		}
		if current != command.ExpectedVersion {
			return FaqReceipt{}, ErrVersionConflict
		}
		order := input.Order
		if order < 1 {
			order = 1
		}
		if _, err = tx.Exec(ctx, `UPDATE commerce.product_faqs SET display_order=$2,administration_version=administration_version+1,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, faqID, order); err != nil {
			return FaqReceipt{}, translate(err)
		}
	}
	if _, err = tx.Exec(ctx, `INSERT INTO commerce.product_faq_translations(faq_id,locale,title,answer) VALUES($1::uuid,$2,$3,$4)
ON CONFLICT(faq_id,locale) DO UPDATE SET title=EXCLUDED.title,answer=EXCLUDED.answer,updated_at=CURRENT_TIMESTAMP`,
		faqID, locale, strings.TrimSpace(input.Title), strings.TrimSpace(input.Answer)); err != nil {
		return FaqReceipt{}, translate(err)
	}
	if err = record(ctx, tx, command.ActorID, productID, "commerce.store_product.faq.saved", "StoreProductFaqSaved", map[string]any{"faq_public_id": faqID}); err != nil {
		return FaqReceipt{}, err
	}
	faq, err := readFaq(ctx, tx, faqID, locale)
	if err != nil {
		return FaqReceipt{}, err
	}
	receipt := FaqReceipt{Faq: faq}
	if err = complete(ctx, tx, scope, command.IdempotencyKey, receipt); err != nil {
		return FaqReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return FaqReceipt{}, err
	}
	return receipt, nil
}

func (repository *PostgresRepository) DeleteFaq(ctx context.Context, command FaqCommand) (ChildDeleteReceipt, error) {
	return repository.deleteChild(ctx, "commerce.store_product.faq.delete", command.ActorID, command.ProductID, command.FaqID, command.IdempotencyKey,
		func(ctx context.Context, tx pgx.Tx, productID, childID string) (string, error) {
			var id string
			err := tx.QueryRow(ctx, `DELETE FROM commerce.product_faqs WHERE (id::text=$2 OR legacy_id::text=$2) AND product_id=$1::uuid RETURNING id::text`, productID, childID).Scan(&id)
			if errors.Is(err, pgx.ErrNoRows) {
				return "", ErrFaqNotFound
			}
			return id, err
		})
}

// DeleteFile archive le fichier au lieu de l'effacer : un acheteur qui l'a
// téléchargé garde une trace, et `product_download_events` la référence.
func (repository *PostgresRepository) DeleteFile(ctx context.Context, command FileCommand) (ChildDeleteReceipt, error) {
	return repository.deleteChild(ctx, "commerce.store_product.file.delete", command.ActorID, command.ProductID, command.FileID, command.IdempotencyKey,
		func(ctx context.Context, tx pgx.Tx, productID, childID string) (string, error) {
			var id string
			err := tx.QueryRow(ctx, `UPDATE commerce.product_files SET deleted_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP
WHERE (id::text=$2 OR legacy_id::text=$2) AND product_id=$1::uuid AND deleted_at IS NULL RETURNING id::text`, productID, childID).Scan(&id)
			if errors.Is(err, pgx.ErrNoRows) {
				return "", ErrFileNotFound
			}
			return id, err
		})
}

func (repository *PostgresRepository) deleteChild(ctx context.Context, scope, actorID, productID, childID, key string,
	remove func(context.Context, pgx.Tx, string, string) (string, error)) (ChildDeleteReceipt, error) {
	hash := productHash(scope, productID, childID)
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return ChildDeleteReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, scope, key, hash, actorID)
	if err != nil {
		return ChildDeleteReceipt{}, err
	}
	if reused {
		var receipt ChildDeleteReceipt
		if err = json.Unmarshal(stored, &receipt); err != nil {
			return ChildDeleteReceipt{}, err
		}
		receipt.Reused = true
		return receipt, tx.Commit(ctx)
	}
	resolved, _, err := lockProduct(ctx, tx, productID)
	if err != nil {
		return ChildDeleteReceipt{}, err
	}
	removed, err := remove(ctx, tx, resolved, childID)
	if err != nil {
		return ChildDeleteReceipt{}, translate(err)
	}
	if err = record(ctx, tx, actorID, resolved, scope, "StoreProductChildRemoved", map[string]any{"child_public_id": removed}); err != nil {
		return ChildDeleteReceipt{}, err
	}
	receipt := ChildDeleteReceipt{ProductID: resolved, ChildID: removed}
	if err = complete(ctx, tx, scope, key, receipt); err != nil {
		return ChildDeleteReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return ChildDeleteReceipt{}, err
	}
	return receipt, nil
}

func (repository *PostgresRepository) reread(ctx context.Context, tx pgx.Tx, id, locale string) (Product, error) {
	item, err := scanProduct(tx.QueryRow(ctx, productSelectSQL("$1")+` WHERE product.id=$2::uuid`, normalizeLocale(locale), id))
	return item, err
}

func lockProduct(ctx context.Context, tx pgx.Tx, identifier string) (string, int64, error) {
	var id string
	var version int64
	err := tx.QueryRow(ctx, `SELECT id::text,administration_version FROM commerce.products
WHERE deleted_at IS NULL AND (id::text=$1 OR legacy_id::text=$1) FOR UPDATE`, identifier).Scan(&id, &version)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", 0, ErrNotFound
	}
	return id, version, err
}

func writeTranslation(ctx context.Context, tx pgx.Tx, id, locale, title, summary, description, seo string) error {
	_, err := tx.Exec(ctx, `INSERT INTO commerce.product_translations(product_id,locale,title,summary,description,seo_description)
VALUES($1::uuid,$2,$3,NULLIF(btrim($4),''),NULLIF(btrim($5),''),NULLIF(btrim($6),''))
ON CONFLICT(product_id,locale) DO UPDATE SET title=EXCLUDED.title,summary=EXCLUDED.summary,description=EXCLUDED.description,seo_description=EXCLUDED.seo_description`,
		id, normalizeLocale(locale), strings.TrimSpace(title), summary, description, seo)
	return err
}

// syncMedia remplace les images et met à jour la vignette et la vidéo. La
// source supprimait puis réinsérait les images sans transaction explicite ;
// ici tout se joue dans la transaction de la fiche.
func syncMedia(ctx context.Context, tx pgx.Tx, id string, input UpdateInput) error {
	// Remplacement explicite : une instruction qui échoue dans une
	// transaction l'avorte, donc aucun ON CONFLICT spéculatif ici.
	if _, err := tx.Exec(ctx, `DELETE FROM commerce.product_media WHERE product_id=$1::uuid AND media_type='thumbnail'`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO commerce.product_media(product_id,media_type,path,display_order) VALUES($1::uuid,'thumbnail',$2,1)`, id, strings.TrimSpace(input.Thumbnail)); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM commerce.product_media WHERE product_id=$1::uuid AND media_type='image'`, id); err != nil {
		return err
	}
	for index, image := range input.Images {
		image = strings.TrimSpace(image)
		if image == "" {
			continue
		}
		if _, err := tx.Exec(ctx, `INSERT INTO commerce.product_media(product_id,media_type,path,display_order) VALUES($1::uuid,'image',$2,$3)`, id, image, index+1); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM commerce.product_media WHERE product_id=$1::uuid AND media_type='video'`, id); err != nil {
		return err
	}
	if video := strings.TrimSpace(input.VideoDemo); video != "" {
		if _, err := tx.Exec(ctx, `INSERT INTO commerce.product_media(product_id,media_type,path,display_order) VALUES($1::uuid,'video',$2,1)`, id, video); err != nil {
			return err
		}
	}
	return nil
}

// syncFilterOptions refuse une option qui n'appartient pas à un filtre de la
// catégorie du produit. Laravel enregistrait n'importe quel identifiant.
func syncFilterOptions(ctx context.Context, tx pgx.Tx, id, categoryID string, options []string) error {
	if _, err := tx.Exec(ctx, `DELETE FROM commerce.product_selected_filter_options WHERE product_id=$1::uuid`, id); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, option := range options {
		option = strings.TrimSpace(option)
		if option == "" || seen[option] {
			continue
		}
		if uuid.Validate(option) != nil {
			return ErrInvalidFilterOption
		}
		seen[option] = true
		var belongs bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commerce.product_filter_options value
JOIN commerce.product_filters filter ON filter.id=value.filter_id
WHERE value.id=$1::uuid AND filter.category_id=$2::uuid)`, option, categoryID).Scan(&belongs); err != nil {
			return err
		}
		if !belongs {
			return ErrInvalidFilterOption
		}
		if _, err := tx.Exec(ctx, `INSERT INTO commerce.product_selected_filter_options(product_id,option_id) VALUES($1::uuid,$2::uuid)`, id, option); err != nil {
			return err
		}
	}
	return nil
}

// syncSpecifications refuse une spécification étrangère à la catégorie, et
// respecte le type d'entrée : une valeur libre pour `text`, des valeurs
// choisies pour `multi_value`.
func syncSpecifications(ctx context.Context, tx pgx.Tx, id, categoryID, locale string, inputs []SpecificationInput) error {
	if _, err := tx.Exec(ctx, `DELETE FROM commerce.product_selected_specifications WHERE product_id=$1::uuid`, id); err != nil {
		return err
	}
	locale = normalizeLocale(locale)
	for index, input := range inputs {
		specification := strings.TrimSpace(input.SpecificationID)
		if uuid.Validate(specification) != nil {
			return ErrInvalidSpecification
		}
		var inputType string
		err := tx.QueryRow(ctx, `SELECT specification.input_type FROM commerce.product_specifications specification
JOIN commerce.product_specification_categories link ON link.specification_id=specification.id
WHERE specification.id=$1::uuid AND link.category_id=$2::uuid`, specification, categoryID).Scan(&inputType)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInvalidSpecification
		}
		if err != nil {
			return err
		}
		var selectedID string
		if err = tx.QueryRow(ctx, `INSERT INTO commerce.product_selected_specifications(product_id,specification_id,input_type,display_order)
VALUES($1::uuid,$2::uuid,$3,$4) RETURNING id::text`, id, specification, inputType, index+1).Scan(&selectedID); err != nil {
			return err
		}
		if inputType == "multi_value" {
			if len(input.MultiValueIDs) == 0 {
				return ErrInvalidSpecification
			}
			for _, value := range input.MultiValueIDs {
				value = strings.TrimSpace(value)
				if uuid.Validate(value) != nil {
					return ErrInvalidSpecification
				}
				var belongs bool
				if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commerce.product_specification_multi_values WHERE id=$1::uuid AND specification_id=$2::uuid)`, value, specification).Scan(&belongs); err != nil {
					return err
				}
				if !belongs {
					return ErrInvalidSpecification
				}
				if _, err = tx.Exec(ctx, `INSERT INTO commerce.product_selected_specification_multi_values(selected_specification_id,multi_value_id) VALUES($1::uuid,$2::uuid)`, selectedID, value); err != nil {
					return err
				}
			}
			continue
		}
		if strings.TrimSpace(input.Value) == "" {
			return ErrInvalidSpecification
		}
		if _, err = tx.Exec(ctx, `INSERT INTO commerce.product_selected_specification_translations(selected_specification_id,locale,value) VALUES($1::uuid,$2,$3)`, selectedID, locale, strings.TrimSpace(input.Value)); err != nil {
			return err
		}
	}
	return nil
}

func readFaq(ctx context.Context, tx pgx.Tx, id, locale string) (Faq, error) {
	var faq Faq
	err := tx.QueryRow(ctx, `SELECT faq.id::text,faq.legacy_id,faq.display_order,COALESCE(translation.title,''),COALESCE(translation.answer,''),faq.administration_version
FROM commerce.product_faqs faq
LEFT JOIN LATERAL (SELECT title,answer FROM commerce.product_faq_translations value WHERE value.faq_id=faq.id ORDER BY (value.locale=$2) DESC,value.locale LIMIT 1) translation ON true
WHERE faq.id=$1::uuid`, id, locale).Scan(&faq.PublicID, &faq.LegacyID, &faq.Order, &faq.Title, &faq.Answer, &faq.Version)
	return faq, err
}

func validateCommission(commission Commission) error {
	switch commission.Kind {
	case "percent":
		if commission.FixedMinor != nil {
			return ErrInvalidInput
		}
		if commission.BasisPoints != nil && (*commission.BasisPoints < 0 || *commission.BasisPoints > 10000) {
			return ErrInvalidInput
		}
	case "fixed_amount":
		if commission.BasisPoints != nil {
			return ErrInvalidInput
		}
		if commission.FixedMinor != nil && *commission.FixedMinor < 0 {
			return ErrInvalidInput
		}
	default:
		return ErrInvalidInput
	}
	return nil
}

func validateCreator(ctx context.Context, tx pgx.Tx, id string) error {
	if uuid.Validate(id) != nil {
		return ErrInvalidCreator
	}
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM identity.accounts WHERE id=$1::uuid AND deleted_at IS NULL)`, id).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrInvalidCreator
	}
	return nil
}

func validateCategory(ctx context.Context, tx pgx.Tx, id string) error {
	if uuid.Validate(id) != nil {
		return ErrInvalidCategory
	}
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commerce.product_categories WHERE id=$1::uuid)`, id).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrInvalidCategory
	}
	return nil
}

func ensureSlugFree(ctx context.Context, tx pgx.Tx, slug, selfID string) error {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return ErrInvalidInput
	}
	var taken bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commerce.products WHERE slug=$1 AND ($2='' OR id::text<>$2))`, slug, selfID).Scan(&taken); err != nil {
		return err
	}
	if taken {
		return ErrSlugTaken
	}
	return nil
}

func translate(err error) error {
	var pgErr interface{ SQLState() string }
	if errors.As(err, &pgErr) {
		switch pgErr.SQLState() {
		case "23505":
			return ErrSlugTaken
		case "23514":
			return ErrInvalidInput
		case "23503":
			return ErrInvalidCategory
		}
	}
	return err
}

type rowScanner interface{ Scan(...any) error }

func scanProduct(row rowScanner) (Product, error) {
	var item Product
	var categoryID, moderatedBy *string
	var basisPoints *int
	var fixedMinor *int64
	if err := row.Scan(&item.PublicID, &item.LegacyID, &item.Slug, &item.ProductType, &item.Status,
		&item.CreatorID, &item.CreatorName, &item.CreatorIsStaff,
		&categoryID, &item.CategoryTitle, &item.Title,
		&item.Currency, &item.PriceMinor, &item.RewardPoints, &item.TaxBasisPoints,
		&item.Commission.Kind, &basisPoints, &fixedMinor,
		&item.DeliveryFeeMinor, &item.DeliveryDays,
		&item.OrderingEnabled, &item.UnlimitedInventory, &item.Inventory, &item.InventoryWarning,
		&item.SoldQuantity, &item.SalesCount, &item.NetIncomeMinor,
		&item.Rating, &item.ReviewCount, &item.HasLiveDiscount,
		&item.MessageForReviewer, &item.ModerationNote, &moderatedBy,
		&item.SubmittedAt, &item.PublishedAt, &item.InventoryUpdatedAt,
		&item.Version, &item.CreatedAt, &item.UpdatedAt); err != nil {
		return Product{}, err
	}
	item.CategoryID, item.ModeratedBy = categoryID, moderatedBy
	item.Commission.BasisPoints, item.Commission.FixedMinor = basisPoints, fixedMinor
	if !item.UnlimitedInventory && item.Inventory != nil {
		remaining := *item.Inventory - item.SoldQuantity
		if remaining < 0 {
			remaining = 0
		}
		item.RemainingInventory = &remaining
	}
	return item, nil
}

func normalizeQuery(query Query) Query {
	query.Search = strings.TrimSpace(query.Search)
	query.CategoryID = strings.TrimSpace(query.CategoryID)
	query.Status = strings.TrimSpace(query.Status)
	query.Sort = strings.TrimSpace(query.Sort)
	query.Creator = strings.TrimSpace(query.Creator)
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

func productHash(values ...any) string {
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

// record journalise sans donnée personnelle : ni titre, ni slug, ni nom de
// créateur ne traversent l'audit ou l'outbox.
func record(ctx context.Context, tx pgx.Tx, actorID, productID, action, event string, changes map[string]any) error {
	encoded, _ := json.Marshal(changes)
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes,context) VALUES($1::uuid,$2,'store_product',$3,$4::jsonb,'{"contains_private_data":false}'::jsonb)`, actorID, action, productID, encoded); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata) VALUES('store_product',$1,$2,jsonb_build_object('product_public_id',$1::text)||$3::jsonb,'{"contains_private_data":false}'::jsonb)`, productID, event, encoded)
	return err
}
