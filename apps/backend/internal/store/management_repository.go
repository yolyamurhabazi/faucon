package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var repeatedHyphens = regexp.MustCompile(`-+`)

func (repository *PostgresRepository) ListOwned(ctx context.Context, query ManagementQuery) (ManagementPage, error) {
	return repository.listManaged(ctx, query, false)
}

func (repository *PostgresRepository) ListForModeration(ctx context.Context, query ManagementQuery) (ManagementPage, error) {
	return repository.listManaged(ctx, query, true)
}

func (repository *PostgresRepository) listManaged(ctx context.Context, query ManagementQuery, moderation bool) (ManagementPage, error) {
	query = normalizeManagementQuery(query)
	arguments := []any{query.Locale}
	conditions := []string{"product.deleted_at IS NULL"}
	if moderation {
		conditions = append(conditions, "product.status='pending'")
	} else {
		arguments = append(arguments, query.OwnerID)
		conditions = append(conditions, "product.creator_account_id=$2::uuid")
	}
	if query.Status != "" {
		arguments = append(arguments, query.Status)
		conditions = append(conditions, "product.status=$"+strconv.Itoa(len(arguments)))
	}
	if query.Search != "" {
		arguments = append(arguments, "%"+escapeLike(query.Search)+"%")
		placeholder := "$" + strconv.Itoa(len(arguments))
		conditions = append(conditions, "(translation.title ILIKE "+placeholder+" ESCAPE E'\\\\' OR product.slug ILIKE "+placeholder+" ESCAPE E'\\\\')")
	}
	offset := (query.Page - 1) * query.PerPage
	arguments = append(arguments, query.PerPage, offset)
	rows, err := repository.pool.Query(ctx, managedProductSelectSQL()+" WHERE "+strings.Join(conditions, " AND ")+" ORDER BY product.updated_at DESC,product.id DESC LIMIT $"+strconv.Itoa(len(arguments)-1)+" OFFSET $"+strconv.Itoa(len(arguments)), arguments...)
	if err != nil {
		return ManagementPage{}, fmt.Errorf("query managed products: %w", err)
	}
	defer rows.Close()
	items, total := make([]Product, 0, query.PerPage), 0
	for rows.Next() {
		item, rowTotal, scanErr := scanManagedProduct(rows)
		if scanErr != nil {
			return ManagementPage{}, scanErr
		}
		total = rowTotal
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return ManagementPage{}, err
	}
	pages := 1
	if total > 0 {
		pages = int(math.Ceil(float64(total) / float64(query.PerPage)))
	}
	return ManagementPage{Items: items, Page: PageMetadata{CurrentPage: query.Page, LastPage: pages, PerPage: query.PerPage, Total: total}}, nil
}

func (repository *PostgresRepository) CreateOwned(ctx context.Context, ownerID, requestID string, input ProductInput) (MutationResult, error) {
	input = normalizeProductInput(input)
	return repository.mutateProduct(ctx, "store.product.create", requestID, ownerID, input, func(tx pgx.Tx) (string, error) {
		if err := ensureCategory(ctx, tx, input.CategoryID); err != nil {
			return "", err
		}
		var productID string
		err := tx.QueryRow(ctx, `
INSERT INTO commerce.products(
 id,creator_account_id,category_id,slug,product_type,status,ordering_enabled,currency,price_minor,
 unlimited_inventory,inventory,inventory_warning,delivery_fee_minor,delivery_estimated_days,tax_basis_points,
 created_at,updated_at
) VALUES(
 gen_random_uuid(),$1::uuid,NULLIF($2,'')::uuid,$3,$4,'draft',$5,$6,$7,$8,$9,$10,$11,$12,$13,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP
) RETURNING id::text`, ownerID, input.CategoryID, input.Slug, input.Type, input.OrderingEnabled, input.Currency, input.PriceMinor,
			input.UnlimitedInventory, input.Inventory, input.InventoryWarning, input.DeliveryFeeMinor, input.DeliveryEstimatedDays, input.TaxBasisPoints).Scan(&productID)
		if err != nil {
			return "", fmt.Errorf("insert owned product: %w", mapProductWriteError(err))
		}
		if err := upsertProductTranslation(ctx, tx, productID, input); err != nil {
			return "", fmt.Errorf("write product translation: %w", err)
		}
		if err := replaceThumbnail(ctx, tx, productID, ownerID, input.Thumbnail); err != nil {
			return "", fmt.Errorf("write product thumbnail: %w", err)
		}
		if err := recordProductMutation(ctx, tx, ownerID, productID, "StoreProductCreated", "store.product.created", map[string]any{"status": "draft", "product_type": input.Type}); err != nil {
			return "", fmt.Errorf("record product creation: %w", err)
		}
		return productID, nil
	})
}

func (repository *PostgresRepository) UpdateOwned(ctx context.Context, ownerID, identifier, requestID string, input ProductInput) (MutationResult, error) {
	input = normalizeProductInput(input)
	payload := struct {
		Identifier string       `json:"identifier"`
		Input      ProductInput `json:"input"`
	}{strings.TrimSpace(identifier), input}
	return repository.mutateProduct(ctx, "store.product.update", requestID, ownerID, payload, func(tx pgx.Tx) (string, error) {
		var productID string
		if err := tx.QueryRow(ctx, `SELECT id::text FROM commerce.products WHERE creator_account_id=$1::uuid AND deleted_at IS NULL AND (id::text=$2 OR slug=$2) FOR UPDATE`, ownerID, strings.TrimSpace(identifier)).Scan(&productID); errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotFound
		} else if err != nil {
			return "", err
		}
		if err := ensureCategory(ctx, tx, input.CategoryID); err != nil {
			return "", err
		}
		_, err := tx.Exec(ctx, `
UPDATE commerce.products SET category_id=NULLIF($3,'')::uuid,slug=$4,product_type=$5,status='draft',ordering_enabled=$6,
 currency=$7,price_minor=$8,unlimited_inventory=$9,inventory=$10,inventory_warning=$11,delivery_fee_minor=$12,
 delivery_estimated_days=$13,tax_basis_points=$14,submitted_at=NULL,published_at=NULL,moderated_by=NULL,moderation_note=NULL,
 updated_at=CURRENT_TIMESTAMP
WHERE id=$1::uuid AND creator_account_id=$2::uuid`, productID, ownerID, input.CategoryID, input.Slug, input.Type,
			input.OrderingEnabled, input.Currency, input.PriceMinor, input.UnlimitedInventory, input.Inventory,
			input.InventoryWarning, input.DeliveryFeeMinor, input.DeliveryEstimatedDays, input.TaxBasisPoints)
		if err != nil {
			return "", mapProductWriteError(err)
		}
		if err := upsertProductTranslation(ctx, tx, productID, input); err != nil {
			return "", err
		}
		if err := replaceThumbnail(ctx, tx, productID, ownerID, input.Thumbnail); err != nil {
			return "", err
		}
		return productID, recordProductMutation(ctx, tx, ownerID, productID, "StoreProductUpdated", "store.product.updated", map[string]any{"status": "draft", "product_type": input.Type})
	})
}

func (repository *PostgresRepository) SubmitOwned(ctx context.Context, ownerID, identifier, requestID string) (MutationResult, error) {
	payload := map[string]string{"identifier": strings.TrimSpace(identifier)}
	return repository.mutateProduct(ctx, "store.product.submit", requestID, ownerID, payload, func(tx pgx.Tx) (string, error) {
		var productID string
		var status, productType string
		err := tx.QueryRow(ctx, `SELECT id::text,status,product_type FROM commerce.products WHERE creator_account_id=$1::uuid AND deleted_at IS NULL AND (id::text=$2 OR slug=$2) FOR UPDATE`, ownerID, strings.TrimSpace(identifier)).Scan(&productID, &status, &productType)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotFound
		}
		if err != nil {
			return "", err
		}
		if status != "draft" && status != "inactive" {
			return "", ErrInvalidState
		}
		if productType == "virtual" {
			var readyFiles int
			if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM commerce.product_files WHERE product_id=$1::uuid AND deleted_at IS NULL AND status='active' AND scan_status='ready'`, productID).Scan(&readyFiles); err != nil {
				return "", err
			}
			if readyFiles == 0 {
				return "", ErrInvalidState
			}
		}
		result, err := tx.Exec(ctx, `UPDATE commerce.products SET status='pending',submitted_at=CURRENT_TIMESTAMP,published_at=NULL,moderated_by=NULL,moderation_note=NULL,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, productID)
		if err != nil || result.RowsAffected() != 1 {
			if err != nil {
				return "", err
			}
			return "", ErrInvalidState
		}
		return productID, recordProductMutation(ctx, tx, ownerID, productID, "StoreProductSubmitted", "store.product.submitted", map[string]any{"status": "pending"})
	})
}

func (repository *PostgresRepository) Moderate(ctx context.Context, actorID, identifier, requestID string, input ModerationInput) (MutationResult, error) {
	input.Decision, input.Note = strings.TrimSpace(input.Decision), strings.TrimSpace(input.Note)
	payload := struct {
		Identifier string          `json:"identifier"`
		Input      ModerationInput `json:"input"`
	}{strings.TrimSpace(identifier), input}
	return repository.mutateProduct(ctx, "store.product.moderate", requestID, actorID, payload, func(tx pgx.Tx) (string, error) {
		var productID, status string
		err := tx.QueryRow(ctx, `SELECT id::text,status FROM commerce.products WHERE deleted_at IS NULL AND (id::text=$1 OR slug=$1) FOR UPDATE`, strings.TrimSpace(identifier)).Scan(&productID, &status)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotFound
		}
		if err != nil {
			return "", err
		}
		if status != "pending" {
			return "", ErrInvalidState
		}
		newStatus, event := "active", "StoreProductPublished"
		if input.Decision == "reject" {
			newStatus, event = "inactive", "StoreProductRejected"
		}
		_, err = tx.Exec(ctx, `UPDATE commerce.products SET status=$2,published_at=CASE WHEN $2='active' THEN CURRENT_TIMESTAMP ELSE NULL END,moderated_by=$3::uuid,moderation_note=NULLIF($4,''),updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, productID, newStatus, actorID, input.Note)
		if err != nil {
			return "", err
		}
		return productID, recordProductMutation(ctx, tx, actorID, productID, event, "store.product.moderated", map[string]any{"status": newStatus, "decision": input.Decision})
	})
}

func (repository *PostgresRepository) mutateProduct(ctx context.Context, scope, requestID, actorID string, payload any, mutation func(pgx.Tx) (string, error)) (MutationResult, error) {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return MutationResult{}, err
	}
	digest := sha256.Sum256(encoded)
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationResult{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1::text||':'||$2::text,0))`, scope, requestID); err != nil {
		return MutationResult{}, fmt.Errorf("lock product mutation: %w", err)
	}
	var storedHash, owner string
	var body []byte
	var completed *time.Time
	err = tx.QueryRow(ctx, `SELECT request_hash,COALESCE(owner_public_id::text,''),response_body,completed_at FROM platform.idempotency_keys WHERE scope=$1 AND idempotency_key=$2`, scope, requestID).Scan(&storedHash, &owner, &body, &completed)
	if err == nil {
		if storedHash != hex.EncodeToString(digest[:]) || owner != actorID || completed == nil || len(body) == 0 {
			return MutationResult{}, ErrIdempotencyConflict
		}
		var replay MutationResult
		if err := json.Unmarshal(body, &replay); err != nil {
			return MutationResult{}, err
		}
		replay.Reused = true
		if err := tx.Commit(ctx); err != nil {
			return MutationResult{}, err
		}
		return replay, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return MutationResult{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform.idempotency_keys(scope,idempotency_key,request_hash,owner_public_id,expires_at) VALUES($1,$2,$3,$4::uuid,CURRENT_TIMESTAMP+INTERVAL '24 hours')`, scope, requestID, hex.EncodeToString(digest[:]), actorID); err != nil {
		return MutationResult{}, fmt.Errorf("reserve product idempotency key: %w", err)
	}
	productID, err := mutation(tx)
	if err != nil {
		return MutationResult{}, err
	}
	product, err := loadManagedProduct(ctx, tx, productID, "fr")
	if err != nil {
		return MutationResult{}, err
	}
	result := MutationResult{Product: product}
	response, err := json.Marshal(result)
	if err != nil {
		return MutationResult{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE platform.idempotency_keys SET response_status=200,response_body=$3::jsonb,completed_at=CURRENT_TIMESTAMP WHERE scope=$1 AND idempotency_key=$2`, scope, requestID, response); err != nil {
		return MutationResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return MutationResult{}, err
	}
	return result, nil
}

func loadManagedProduct(ctx context.Context, queryer interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, productID, locale string) (Product, error) {
	item, _, err := scanManagedProduct(queryer.QueryRow(ctx, managedProductSelectSQL()+` WHERE product.id=$2::uuid`, normalizeLocale(locale), productID))
	return item, err
}

func managedProductSelectSQL() string {
	return `
SELECT product.id::text,product.slug,product.product_type,product.status,product.ordering_enabled,
       COALESCE(translation.title,''),COALESCE(translation.summary,''),COALESCE(translation.description,''),COALESCE(translation.seo_description,''),
       COALESCE(thumbnail.path,''),product.currency::text,product.price_minor,product.unlimited_inventory,product.inventory,product.inventory_warning,
       CASE WHEN product.unlimited_inventory THEN NULL ELSE GREATEST(product.inventory-product.sold_quantity-COALESCE((SELECT sum(reservation.quantity) FROM commerce.inventory_reservations reservation WHERE reservation.product_id=product.id AND (reservation.status='held' OR (reservation.status='active' AND reservation.expires_at>CURRENT_TIMESTAMP))),0),0) END,
       product.unlimited_inventory OR GREATEST(COALESCE(product.inventory,0)-product.sold_quantity-COALESCE((SELECT sum(reservation.quantity) FROM commerce.inventory_reservations reservation WHERE reservation.product_id=product.id AND (reservation.status='held' OR (reservation.status='active' AND reservation.expires_at>CURRENT_TIMESTAMP))),0),0)>0,
       product.delivery_fee_minor,product.delivery_estimated_days,product.rating::double precision,product.review_count,product.sold_quantity,COALESCE(files.file_count,0),
       seller.id::text,seller.display_name,COALESCE(seller.username::text,''),
       COALESCE(category.id::text,''),COALESCE(category.slug,''),COALESCE(category_translation.title,''),COALESCE(category_translation.subtitle,''),COALESCE(category.icon,''),
       COALESCE(product.submitted_at::text,''),COALESCE(product.published_at::text,''),COALESCE(product.moderation_note,''),
       product.created_at,product.updated_at,'/products/'||product.slug,count(*) OVER()
FROM commerce.products product
JOIN identity.accounts seller ON seller.id=product.creator_account_id
LEFT JOIN commerce.product_categories category ON category.id=product.category_id
LEFT JOIN LATERAL (` + localizedProductSQL("product.id", "$1") + `) translation ON true
LEFT JOIN LATERAL (` + localizedCategorySQL("category.id", "$1") + `) category_translation ON category.id IS NOT NULL
LEFT JOIN LATERAL (SELECT media.path FROM commerce.product_media media WHERE media.product_id=product.id AND media.media_type='thumbnail' ORDER BY media.display_order,media.id LIMIT 1) thumbnail ON true
LEFT JOIN LATERAL (SELECT count(*)::int AS file_count FROM commerce.product_files file WHERE file.product_id=product.id AND file.deleted_at IS NULL AND file.status='active' AND file.scan_status='ready') files ON true`
}

func scanManagedProduct(row rowScanner) (Product, int, error) {
	var item Product
	var categoryID, categorySlug, categoryTitle, categorySubtitle, categoryIcon string
	var total int
	if err := row.Scan(&item.PublicID, &item.Slug, &item.Type, &item.Status, &item.OrderingEnabled,
		&item.Title, &item.Summary, &item.Description, &item.SEODescription, &item.Thumbnail,
		&item.Currency, &item.PriceMinor, &item.UnlimitedInventory, &item.Inventory, &item.InventoryWarning,
		&item.AvailableQuantity, &item.InStock, &item.DeliveryFeeMinor, &item.DeliveryEstimatedDays,
		&item.Rating, &item.ReviewCount, &item.SalesCount, &item.FileCount, &item.Seller.PublicID, &item.Seller.DisplayName, &item.Seller.Username,
		&categoryID, &categorySlug, &categoryTitle, &categorySubtitle, &categoryIcon,
		&item.SubmittedAt, &item.PublishedAt, &item.ModerationNote,
		&item.CreatedAt, &item.UpdatedAt, &item.CanonicalPath, &total); err != nil {
		return Product{}, 0, err
	}
	if categoryID != "" {
		item.Category = &Category{PublicID: categoryID, Slug: categorySlug, Title: categoryTitle, Subtitle: categorySubtitle, Icon: categoryIcon}
	}
	return item, total, nil
}

func normalizeManagementQuery(query ManagementQuery) ManagementQuery {
	query.Locale, query.Status, query.Search = normalizeLocale(query.Locale), strings.TrimSpace(query.Status), strings.TrimSpace(query.Search)
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PerPage < 1 || query.PerPage > 48 {
		query.PerPage = 12
	}
	return query
}

func normalizeProductInput(input ProductInput) ProductInput {
	input.Locale = normalizeLocale(input.Locale)
	input.Title, input.Slug = strings.TrimSpace(input.Title), slugify(input.Slug)
	if input.Slug == "" {
		input.Slug = slugify(input.Title)
	}
	input.Summary, input.Description, input.SEODescription = strings.TrimSpace(input.Summary), strings.TrimSpace(input.Description), strings.TrimSpace(input.SEODescription)
	input.CategoryID, input.Type, input.Currency, input.Thumbnail = strings.TrimSpace(input.CategoryID), strings.TrimSpace(input.Type), strings.ToUpper(strings.TrimSpace(input.Currency)), strings.TrimSpace(input.Thumbnail)
	return input
}

func slugify(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var builder strings.Builder
	lastSeparator := false
	for _, character := range value {
		if unicode.IsLetter(character) || unicode.IsDigit(character) {
			builder.WriteRune(character)
			lastSeparator = false
		} else if !lastSeparator && builder.Len() > 0 {
			builder.WriteByte('-')
			lastSeparator = true
		}
	}
	return strings.Trim(repeatedHyphens.ReplaceAllString(builder.String(), "-"), "-")
}

func ensureCategory(ctx context.Context, tx pgx.Tx, categoryID string) error {
	if categoryID == "" {
		return nil
	}
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commerce.product_categories WHERE id=$1::uuid AND enabled)`, categoryID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrNotFound
	}
	return nil
}

func upsertProductTranslation(ctx context.Context, tx pgx.Tx, productID string, input ProductInput) error {
	_, err := tx.Exec(ctx, `INSERT INTO commerce.product_translations(product_id,locale,title,summary,description,seo_description) VALUES($1::uuid,$2,$3,NULLIF($4,''),NULLIF($5,''),NULLIF($6,'')) ON CONFLICT(product_id,locale) DO UPDATE SET title=EXCLUDED.title,summary=EXCLUDED.summary,description=EXCLUDED.description,seo_description=EXCLUDED.seo_description`, productID, input.Locale, input.Title, input.Summary, input.Description, input.SEODescription)
	return err
}

func replaceThumbnail(ctx context.Context, tx pgx.Tx, productID, ownerID, path string) error {
	if _, err := tx.Exec(ctx, `DELETE FROM commerce.product_media WHERE product_id=$1::uuid AND media_type='thumbnail'`, productID); err != nil {
		return err
	}
	if path == "" {
		return nil
	}
	_, err := tx.Exec(ctx, `INSERT INTO commerce.product_media(id,product_id,media_type,path,display_order) VALUES(gen_random_uuid(),$1::uuid,'thumbnail',$2,0)`, productID, path)
	_ = ownerID
	return err
}

func recordProductMutation(ctx context.Context, tx pgx.Tx, actorID, productID, eventType, action string, changes map[string]any) error {
	encoded, err := json.Marshal(changes)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata) VALUES('store_product',$1::text,$2::text,jsonb_build_object('product_public_id',$1::text),'{"contains_private_data":false}'::jsonb)`, productID, eventType); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes) VALUES($1::uuid,$2::text,'store_product',$3::text,$4::jsonb)`, actorID, action, productID, encoded)
	return err
}

func mapProductWriteError(err error) error {
	var postgresError *pgconn.PgError
	if errors.As(err, &postgresError) && postgresError.Code == "23505" && strings.Contains(postgresError.ConstraintName, "slug") {
		return ErrSlugConflict
	}
	return err
}
