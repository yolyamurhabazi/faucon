package storesettings

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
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

const settingsSelect = `SELECT storefront_enabled,virtual_commission_basis_points,physical_commission_basis_points,
tax_basis_points,allow_virtual_products,allow_physical_products,COALESCE(shipping_tracking_url,''),
show_address_in_cart,address_is_optional,reviews_enabled,
administration_version,COALESCE(updated_by::text,''),updated_at
FROM commerce.store_settings WHERE id=1`

const featuredSelect = `SELECT featured.product_id::text,featured.display_order,product.slug,
COALESCE(translation.title,''),product.status,product.currency,product.price_minor
FROM commerce.store_featured_products featured
JOIN commerce.products product ON product.id=featured.product_id
LEFT JOIN LATERAL (SELECT title FROM commerce.product_translations value WHERE value.product_id=product.id ORDER BY (value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true
ORDER BY featured.display_order,featured.product_id`

func (repository *PostgresRepository) Read(ctx context.Context) (Workspace, error) {
	settings, err := scanSettings(repository.pool.QueryRow(ctx, settingsSelect))
	if err != nil {
		return Workspace{}, err
	}
	featured, err := repository.readFeatured(ctx)
	if err != nil {
		return Workspace{}, err
	}
	return Workspace{Settings: settings, Featured: featured}, nil
}

func (repository *PostgresRepository) readFeatured(ctx context.Context) ([]FeaturedProduct, error) {
	rows, err := repository.pool.Query(ctx, featuredSelect)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]FeaturedProduct, 0, 8)
	for rows.Next() {
		var item FeaturedProduct
		if err = rows.Scan(&item.PublicID, &item.DisplayOrder, &item.Slug, &item.Title, &item.Status, &item.Currency, &item.PriceMinor); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// Featured n'offre au choix que des produits publiés et non supprimés : la
// source listait tous les produits, brouillons et rejetés compris, de sorte
// qu'une vitrine pouvait mettre en avant un produit invisible.
func (repository *PostgresRepository) Featured(ctx context.Context, search string) (FeaturedWorkspace, error) {
	featured, err := repository.readFeatured(ctx)
	if err != nil {
		return FeaturedWorkspace{}, err
	}
	search = strings.TrimSpace(search)
	rows, err := repository.pool.Query(ctx, `SELECT product.id::text,product.slug,COALESCE(translation.title,''),
product.status,product.currency,product.price_minor,
EXISTS(SELECT 1 FROM commerce.store_featured_products value WHERE value.product_id=product.id)
FROM commerce.products product
LEFT JOIN LATERAL (SELECT title FROM commerce.product_translations value WHERE value.product_id=product.id ORDER BY (value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true
WHERE product.deleted_at IS NULL AND product.status='active'
AND ($1::text='' OR product.slug ILIKE '%'||$1::text||'%' OR COALESCE(translation.title,'') ILIKE '%'||$1::text||'%')
ORDER BY COALESCE(translation.title,product.slug),product.id LIMIT 200`, search)
	if err != nil {
		return FeaturedWorkspace{}, err
	}
	defer rows.Close()
	options := make([]ProductOption, 0, 24)
	for rows.Next() {
		var option ProductOption
		if err = rows.Scan(&option.PublicID, &option.Slug, &option.Title, &option.Status, &option.Currency, &option.PriceMinor, &option.Featured); err != nil {
			return FeaturedWorkspace{}, err
		}
		options = append(options, option)
	}
	if err = rows.Err(); err != nil {
		return FeaturedWorkspace{}, err
	}
	return FeaturedWorkspace{Featured: featured, Options: options}, nil
}

func (repository *PostgresRepository) Update(ctx context.Context, command UpdateCommand) (SettingsReceipt, error) {
	if err := validate(command.Input); err != nil {
		return SettingsReceipt{}, err
	}
	hash := settingsHash(command.ExpectedVersion, command.Input)
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return SettingsReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, "commerce.store_settings.update", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return SettingsReceipt{}, err
	}
	if reused {
		var receipt SettingsReceipt
		if err = json.Unmarshal(stored, &receipt); err != nil {
			return SettingsReceipt{}, err
		}
		receipt.Reused = true
		return receipt, tx.Commit(ctx)
	}
	var current int64
	if err = tx.QueryRow(ctx, `SELECT administration_version FROM commerce.store_settings WHERE id=1 FOR UPDATE`).Scan(&current); err != nil {
		return SettingsReceipt{}, err
	}
	if current != command.ExpectedVersion {
		return SettingsReceipt{}, ErrVersionConflict
	}
	if _, err = tx.Exec(ctx, `UPDATE commerce.store_settings SET
storefront_enabled=$1,virtual_commission_basis_points=$2,physical_commission_basis_points=$3,
tax_basis_points=$4,allow_virtual_products=$5,allow_physical_products=$6,
shipping_tracking_url=NULLIF(btrim($7),''),show_address_in_cart=$8,address_is_optional=$9,reviews_enabled=$10,
administration_version=administration_version+1,updated_by=$11::uuid,updated_at=CURRENT_TIMESTAMP
WHERE id=1`,
		command.Input.StorefrontEnabled, command.Input.VirtualCommissionBasisPoints, command.Input.PhysicalCommissionBasisPoints,
		command.Input.TaxBasisPoints, command.Input.AllowVirtualProducts, command.Input.AllowPhysicalProducts,
		command.Input.ShippingTrackingURL, command.Input.ShowAddressInCart, command.Input.AddressIsOptional,
		command.Input.ReviewsEnabled, command.ActorID); err != nil {
		return SettingsReceipt{}, translate(err)
	}
	if err = record(ctx, tx, command.ActorID, "commerce.store_settings.updated", "StoreSettingsUpdated", map[string]any{
		"storefront_enabled": command.Input.StorefrontEnabled,
		"tax_basis_points":   command.Input.TaxBasisPoints,
	}); err != nil {
		return SettingsReceipt{}, err
	}
	settings, err := scanSettings(tx.QueryRow(ctx, settingsSelect))
	if err != nil {
		return SettingsReceipt{}, err
	}
	receipt := SettingsReceipt{Settings: settings}
	if err = complete(ctx, tx, "commerce.store_settings.update", command.IdempotencyKey, receipt); err != nil {
		return SettingsReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return SettingsReceipt{}, err
	}
	return receipt, nil
}

// SetFeatured remplace la sélection entière. La réorganisation est atomique :
// la contrainte d'unicité des positions est différable, donc l'ordre
// intermédiaire n'a pas à être valide.
func (repository *PostgresRepository) SetFeatured(ctx context.Context, command FeatureCommand) (FeaturedReceipt, error) {
	seen := map[string]bool{}
	for _, id := range command.ProductIDs {
		if uuid.Validate(strings.TrimSpace(id)) != nil || seen[id] {
			return FeaturedReceipt{}, ErrInvalidProduct
		}
		seen[id] = true
	}
	if len(command.ProductIDs) > 50 {
		return FeaturedReceipt{}, ErrInvalidProduct
	}
	hash := settingsHash("featured", command.ProductIDs)
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return FeaturedReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, "commerce.store_settings.featured", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return FeaturedReceipt{}, err
	}
	if reused {
		var receipt FeaturedReceipt
		if err = json.Unmarshal(stored, &receipt); err != nil {
			return FeaturedReceipt{}, err
		}
		receipt.Reused = true
		return receipt, tx.Commit(ctx)
	}
	if _, err = tx.Exec(ctx, `SET CONSTRAINTS commerce.store_featured_product_order_unique DEFERRED`); err != nil {
		return FeaturedReceipt{}, err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM commerce.store_featured_products`); err != nil {
		return FeaturedReceipt{}, err
	}
	for index, id := range command.ProductIDs {
		// Seul un produit publié peut être mis en avant.
		var publishable bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commerce.products WHERE id=$1::uuid AND deleted_at IS NULL AND status='active')`, id).Scan(&publishable); err != nil {
			return FeaturedReceipt{}, err
		}
		if !publishable {
			return FeaturedReceipt{}, ErrInvalidProduct
		}
		if _, err = tx.Exec(ctx, `INSERT INTO commerce.store_featured_products(product_id,display_order,created_by) VALUES($1::uuid,$2,$3::uuid)`, id, index+1, command.ActorID); err != nil {
			return FeaturedReceipt{}, translate(err)
		}
	}
	if err = record(ctx, tx, command.ActorID, "commerce.store_settings.featured_products_set", "StoreFeaturedProductsSet", map[string]any{
		"count": len(command.ProductIDs),
	}); err != nil {
		return FeaturedReceipt{}, err
	}
	rows, err := tx.Query(ctx, featuredSelect)
	if err != nil {
		return FeaturedReceipt{}, err
	}
	featured := make([]FeaturedProduct, 0, len(command.ProductIDs))
	for rows.Next() {
		var item FeaturedProduct
		if err = rows.Scan(&item.PublicID, &item.DisplayOrder, &item.Slug, &item.Title, &item.Status, &item.Currency, &item.PriceMinor); err != nil {
			rows.Close()
			return FeaturedReceipt{}, err
		}
		featured = append(featured, item)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return FeaturedReceipt{}, err
	}
	receipt := FeaturedReceipt{Featured: featured}
	if err = complete(ctx, tx, "commerce.store_settings.featured", command.IdempotencyKey, receipt); err != nil {
		return FeaturedReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return FeaturedReceipt{}, err
	}
	return receipt, nil
}

// validate borne ce que la source ne bornait pas : un taux hors de 0 à 100 %,
// une URL qui n'en est pas une, une boutique qui n'autorise aucun produit.
func validate(input Input) error {
	for _, rate := range []int{input.VirtualCommissionBasisPoints, input.PhysicalCommissionBasisPoints, input.TaxBasisPoints} {
		if rate < 0 || rate > 10000 {
			return ErrInvalidInput
		}
	}
	if !input.AllowVirtualProducts && !input.AllowPhysicalProducts {
		return ErrInvalidInput
	}
	if !input.ShowAddressInCart && input.AddressIsOptional {
		return ErrInvalidInput
	}
	if tracking := strings.TrimSpace(input.ShippingTrackingURL); tracking != "" {
		parsed, err := url.Parse(tracking)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return ErrInvalidInput
		}
		if len(tracking) > 2048 {
			return ErrInvalidInput
		}
	}
	return nil
}

func translate(err error) error {
	var pgErr interface{ SQLState() string }
	if errors.As(err, &pgErr) {
		switch pgErr.SQLState() {
		case "23514":
			return ErrInvalidInput
		case "23503":
			return ErrInvalidProduct
		case "23505":
			return ErrInvalidProduct
		}
	}
	return err
}

type rowScanner interface{ Scan(...any) error }

func scanSettings(row rowScanner) (Settings, error) {
	var settings Settings
	err := row.Scan(&settings.StorefrontEnabled, &settings.VirtualCommissionBasisPoints, &settings.PhysicalCommissionBasisPoints,
		&settings.TaxBasisPoints, &settings.AllowVirtualProducts, &settings.AllowPhysicalProducts,
		&settings.ShippingTrackingURL, &settings.ShowAddressInCart, &settings.AddressIsOptional, &settings.ReviewsEnabled,
		&settings.Version, &settings.UpdatedBy, &settings.UpdatedAt)
	return settings, err
}

func settingsHash(values ...any) string {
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

// record journalise sans donnée personnelle : aucun réglage n'identifie
// quiconque, et l'URL de suivi reste hors du journal.
func record(ctx context.Context, tx pgx.Tx, actorID, action, event string, changes map[string]any) error {
	encoded, _ := json.Marshal(changes)
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes,context) VALUES($1::uuid,$2,'store_settings','singleton',$3::jsonb,'{"contains_private_data":false}'::jsonb)`, actorID, action, encoded); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata) VALUES('store_settings','singleton',$1,$2::jsonb,'{"contains_private_data":false}'::jsonb)`, event, encoded)
	return err
}
