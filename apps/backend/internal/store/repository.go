package store

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresRepository struct{ pool *pgxpool.Pool }

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (repository *PostgresRepository) List(ctx context.Context, query CatalogQuery) (CatalogPage, error) {
	query = normalizeQuery(query)
	where, arguments := buildWhere(query, []any{query.Locale})
	offset := (query.Page - 1) * query.PerPage
	arguments = append(arguments, query.PerPage, offset)
	rows, err := repository.pool.Query(ctx, productSelectSQL()+` WHERE `+where+` ORDER BY `+catalogOrder(query)+` LIMIT $`+strconv.Itoa(len(arguments)-1)+` OFFSET $`+strconv.Itoa(len(arguments)), arguments...)
	if err != nil {
		return CatalogPage{}, fmt.Errorf("query store catalogue: %w", err)
	}
	defer rows.Close()
	items := make([]Product, 0, query.PerPage)
	total := 0
	for rows.Next() {
		item, rowTotal, scanErr := scanProduct(rows)
		if scanErr != nil {
			return CatalogPage{}, scanErr
		}
		total = rowTotal
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return CatalogPage{}, fmt.Errorf("iterate store catalogue: %w", err)
	}
	lastPage := 1
	if total > 0 {
		lastPage = int(math.Ceil(float64(total) / float64(query.PerPage)))
	}
	return CatalogPage{Items: items, Page: PageMetadata{CurrentPage: query.Page, LastPage: lastPage, PerPage: query.PerPage, Total: total}}, nil
}

func (repository *PostgresRepository) FindPublic(ctx context.Context, identifier, locale string) (Product, error) {
	locale = normalizeLocale(locale)
	row := repository.pool.QueryRow(ctx, productSelectSQL()+` WHERE `+publicWhere()+` AND (product.id::text=$2 OR product.slug=$2) LIMIT 1`, locale, strings.TrimSpace(identifier))
	product, _, err := scanProduct(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Product{}, ErrNotFound
	}
	if err != nil {
		return Product{}, err
	}
	media, err := repository.media(ctx, product.PublicID)
	if err != nil {
		return Product{}, err
	}
	product.Media = media
	return product, nil
}

func (repository *PostgresRepository) Categories(ctx context.Context, locale string) ([]Category, error) {
	rows, err := repository.pool.Query(ctx, `
SELECT category.id::text,category.slug,COALESCE(translation.title,''),COALESCE(translation.subtitle,''),COALESCE(category.icon,''),count(product.id)::int
FROM commerce.product_categories category
LEFT JOIN LATERAL (`+localizedCategorySQL("category.id", "$1")+`) translation ON true
LEFT JOIN commerce.products product ON product.category_id=category.id AND `+publicWhere()+`
WHERE category.enabled
GROUP BY category.id,translation.title,translation.subtitle
ORDER BY category.display_order,lower(COALESCE(translation.title,'')),category.id`, normalizeLocale(locale))
	if err != nil {
		return nil, fmt.Errorf("query store categories: %w", err)
	}
	defer rows.Close()
	items := make([]Category, 0)
	for rows.Next() {
		var item Category
		if err := rows.Scan(&item.PublicID, &item.Slug, &item.Title, &item.Subtitle, &item.Icon, &item.ProductCount); err != nil {
			return nil, fmt.Errorf("scan store category: %w", err)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (repository *PostgresRepository) media(ctx context.Context, productID string) ([]Media, error) {
	rows, err := repository.pool.Query(ctx, `SELECT id::text,media_type,path,display_order FROM commerce.product_media WHERE product_id=$1::uuid ORDER BY display_order,id`, productID)
	if err != nil {
		return nil, fmt.Errorf("query product media: %w", err)
	}
	defer rows.Close()
	items := make([]Media, 0)
	for rows.Next() {
		var item Media
		if err := rows.Scan(&item.PublicID, &item.Type, &item.Path, &item.DisplayOrder); err != nil {
			return nil, fmt.Errorf("scan product media: %w", err)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func productSelectSQL() string {
	return `
SELECT product.id::text,product.slug,product.product_type,
       COALESCE(translation.title,''),COALESCE(translation.summary,''),COALESCE(translation.description,''),COALESCE(translation.seo_description,''),
       COALESCE(thumbnail.path,''),product.currency::text,product.price_minor,product.reward_points,
       product.unlimited_inventory,
       CASE WHEN product.unlimited_inventory THEN NULL ELSE GREATEST(product.inventory-product.sold_quantity-COALESCE((SELECT sum(reservation.quantity) FROM commerce.inventory_reservations reservation WHERE reservation.product_id=product.id AND (reservation.status='held' OR (reservation.status='active' AND reservation.expires_at>CURRENT_TIMESTAMP))),0),0) END,
       product.unlimited_inventory OR GREATEST(COALESCE(product.inventory,0)-product.sold_quantity-COALESCE((SELECT sum(reservation.quantity) FROM commerce.inventory_reservations reservation WHERE reservation.product_id=product.id AND (reservation.status='held' OR (reservation.status='active' AND reservation.expires_at>CURRENT_TIMESTAMP))),0),0)>0,
       product.delivery_fee_minor,product.delivery_estimated_days,product.rating::double precision,product.review_count,product.sold_quantity,COALESCE(files.file_count,0),
       seller.id::text,seller.display_name,COALESCE(seller.username::text,''),
       COALESCE(category.id::text,''),COALESCE(category.slug,''),COALESCE(category_translation.title,''),COALESCE(category_translation.subtitle,''),COALESCE(category.icon,''),
       product.created_at,product.updated_at,'/products/'||product.slug,count(*) OVER()
FROM commerce.products product
JOIN identity.accounts seller ON seller.id=product.creator_account_id
LEFT JOIN commerce.product_categories category ON category.id=product.category_id AND category.enabled
LEFT JOIN LATERAL (` + localizedProductSQL("product.id", "$1") + `) translation ON true
LEFT JOIN LATERAL (` + localizedCategorySQL("category.id", "$1") + `) category_translation ON category.id IS NOT NULL
LEFT JOIN LATERAL (
  SELECT media.path FROM commerce.product_media media
  WHERE media.product_id=product.id AND media.media_type='thumbnail'
  ORDER BY media.display_order,media.id LIMIT 1
) thumbnail ON true
LEFT JOIN LATERAL (
  SELECT count(*)::int AS file_count FROM commerce.product_files file
  WHERE file.product_id=product.id AND file.deleted_at IS NULL AND file.status='active' AND file.scan_status='ready'
) files ON true`

}

type rowScanner interface{ Scan(...any) error }

func scanProduct(row rowScanner) (Product, int, error) {
	var item Product
	var categoryID, categorySlug, categoryTitle, categorySubtitle, categoryIcon string
	var total int
	if err := row.Scan(
		&item.PublicID, &item.Slug, &item.Type, &item.Title, &item.Summary, &item.Description, &item.SEODescription,
		&item.Thumbnail, &item.Currency, &item.PriceMinor, &item.RewardPoints, &item.UnlimitedInventory, &item.AvailableQuantity, &item.InStock,
		&item.DeliveryFeeMinor, &item.DeliveryEstimatedDays, &item.Rating, &item.ReviewCount, &item.SalesCount, &item.FileCount,
		&item.Seller.PublicID, &item.Seller.DisplayName, &item.Seller.Username,
		&categoryID, &categorySlug, &categoryTitle, &categorySubtitle, &categoryIcon,
		&item.CreatedAt, &item.UpdatedAt, &item.CanonicalPath, &total,
	); err != nil {
		return Product{}, 0, err
	}
	if categoryID != "" {
		item.Category = &Category{PublicID: categoryID, Slug: categorySlug, Title: categoryTitle, Subtitle: categorySubtitle, Icon: categoryIcon}
	}
	return item, total, nil
}

func publicWhere() string {
	return `product.deleted_at IS NULL AND product.status='active' AND product.published_at IS NOT NULL AND product.ordering_enabled`
}

func buildWhere(query CatalogQuery, arguments []any) (string, []any) {
	conditions := []string{publicWhere()}
	if query.Search != "" {
		arguments = append(arguments, "%"+escapeLike(query.Search)+"%")
		placeholder := "$" + strconv.Itoa(len(arguments))
		conditions = append(conditions, `(translation.title ILIKE `+placeholder+` ESCAPE E'\\' OR translation.summary ILIKE `+placeholder+` ESCAPE E'\\' OR translation.description ILIKE `+placeholder+` ESCAPE E'\\' OR seller.display_name ILIKE `+placeholder+` ESCAPE E'\\' OR category_translation.title ILIKE `+placeholder+` ESCAPE E'\\')`)
	}
	if query.Category != "" {
		arguments = append(arguments, query.Category)
		placeholder := "$" + strconv.Itoa(len(arguments))
		conditions = append(conditions, `(category.slug=`+placeholder+` OR category.id::text=`+placeholder+`)`)
	}
	if query.ProductType != "" {
		arguments = append(arguments, query.ProductType)
		conditions = append(conditions, "product.product_type=$"+strconv.Itoa(len(arguments)))
	}
	if query.Pricing == "free" {
		conditions = append(conditions, "product.price_minor=0")
	} else if query.Pricing == "paid" {
		conditions = append(conditions, "product.price_minor>0")
	}
	if query.Availability == "in_stock" {
		conditions = append(conditions, "(product.unlimited_inventory OR GREATEST(COALESCE(product.inventory,0)-product.sold_quantity-COALESCE((SELECT sum(reservation.quantity) FROM commerce.inventory_reservations reservation WHERE reservation.product_id=product.id AND (reservation.status='held' OR (reservation.status='active' AND reservation.expires_at>CURRENT_TIMESTAMP))),0),0)>0)")
	}
	return strings.Join(conditions, " AND "), arguments
}

func catalogOrder(query CatalogQuery) string {
	switch query.Sort {
	case "title":
		return "lower(COALESCE(translation.title,'')) ASC,product.id ASC"
	case "price_low":
		return "product.price_minor ASC,product.created_at DESC,product.id DESC"
	case "price_high":
		return "product.price_minor DESC,product.created_at DESC,product.id DESC"
	case "oldest":
		return "product.created_at ASC,product.id ASC"
	}
	return "product.created_at DESC,product.id DESC"
}

func localizedProductSQL(productExpression, localePlaceholder string) string {
	return localizedSQL("commerce.product_translations", "product_id", productExpression, localePlaceholder, "title,summary,description,seo_description")
}
func localizedCategorySQL(categoryExpression, localePlaceholder string) string {
	return localizedSQL("commerce.product_category_translations", "category_id", categoryExpression, localePlaceholder, "title,subtitle")
}
func localizedSQL(table, foreignKey, idExpression, localePlaceholder, columns string) string {
	return `SELECT ` + columns + ` FROM ` + table + ` value WHERE value.` + foreignKey + `=` + idExpression + ` ORDER BY CASE WHEN value.locale=` + localePlaceholder + ` THEN 0 WHEN value.locale=split_part(` + localePlaceholder + `,'-',1) THEN 1 WHEN value.locale='fr' THEN 2 WHEN value.locale='en' THEN 3 ELSE 4 END,value.locale LIMIT 1`
}

func normalizeQuery(query CatalogQuery) CatalogQuery {
	query.Locale = normalizeLocale(query.Locale)
	query.Search = strings.TrimSpace(query.Search)
	query.Category = strings.TrimSpace(query.Category)
	query.ProductType = strings.TrimSpace(query.ProductType)
	query.Pricing = strings.TrimSpace(query.Pricing)
	query.Availability = strings.TrimSpace(query.Availability)
	query.Sort = strings.TrimSpace(query.Sort)
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PerPage < 1 {
		query.PerPage = defaultPageSize
	}
	if query.PerPage > maximumPageSize {
		query.PerPage = maximumPageSize
	}
	return query
}
func normalizeLocale(value string) string {
	value = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(value), "_", "-"))
	if value == "" {
		return "fr"
	}
	if len(value) > 12 {
		return value[:12]
	}
	return value
}
func escapeLike(value string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(value)
}
