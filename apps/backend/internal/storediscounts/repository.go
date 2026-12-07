package storediscounts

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

// usageExpression compte ce que la remise a réellement consommé : les lignes
// de commande qui la portent et dont la vente n'a pas été remboursée. C'est
// la règle de Laravel, qui excluait les ventes remboursées du décompte.
const usageExpression = `(SELECT count(*)::int FROM commerce.order_items item
 JOIN commerce.sales sale ON sale.order_item_id=item.id
 WHERE item.product_discount_id=discount.id AND sale.status<>'refunded')`

// liveExpression dit si la remise s'applique maintenant : active, dans sa
// fenêtre, plafond non épuisé.
const liveExpression = `(discount.status='active'
 AND discount.starts_at<=CURRENT_TIMESTAMP AND discount.ends_at>CURRENT_TIMESTAMP
 AND (discount.usage_cap IS NULL OR ` + usageExpression + `<discount.usage_cap))`

const discountSelect = `SELECT discount.id::text,discount.legacy_id,discount.product_id::text,product.slug,
COALESCE(product_translation.title,''),COALESCE(seller.display_name,''),product.currency,product.price_minor,
COALESCE(discount.name,''),discount.percent,discount.usage_cap,` + usageExpression + `,
discount.status,discount.starts_at,discount.ends_at,` + liveExpression + `,
discount.administration_version,discount.created_at,discount.updated_at
FROM commerce.product_discounts discount
JOIN commerce.products product ON product.id=discount.product_id
LEFT JOIN identity.accounts seller ON seller.id=product.creator_account_id
LEFT JOIN LATERAL (SELECT title FROM commerce.product_translations value WHERE value.product_id=product.id ORDER BY (value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) product_translation ON true`

// discountFilter applique les six filtres de l'écran Laravel. Les bornes de
// date gardent la sémantique de la source : `from` est inclusive sur le début,
// `to` exclusive sur la fin.
const discountFilter = ` WHERE ($1='' OR COALESCE(discount.name,'') ILIKE '%'||$1||'%' OR product.slug ILIKE '%'||$1||'%')
AND ($2='' OR discount.status=$2)
AND ($3='' OR product.id::text=$3 OR product.legacy_id::text=$3)
AND ($4::timestamptz IS NULL OR discount.starts_at>=$4::timestamptz)
AND ($5::timestamptz IS NULL OR discount.ends_at<$5::timestamptz)`

func (repository *PostgresRepository) List(ctx context.Context, query Query) (Page, error) {
	query = normalizeQuery(query)
	countSQL := `SELECT count(*)::int FROM commerce.product_discounts discount JOIN commerce.products product ON product.id=discount.product_id` + discountFilter
	var total int
	if err := repository.pool.QueryRow(ctx, countSQL, query.Search, query.Status, query.Product, query.From, query.To).Scan(&total); err != nil {
		return Page{}, err
	}
	rows, err := repository.pool.Query(ctx, discountSelect+discountFilter+orderBy(query.Sort)+` LIMIT $6 OFFSET $7`,
		query.Search, query.Status, query.Product, query.From, query.To, query.PerPage, (query.Page-1)*query.PerPage)
	if err != nil {
		return Page{}, err
	}
	defer rows.Close()
	items := make([]Discount, 0, query.PerPage)
	for rows.Next() {
		item, scanErr := scanDiscount(rows)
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

// orderBy reprend les six tris de la source. La valeur est validée en amont,
// donc jamais concaténée depuis l'entrée brute.
func orderBy(sort string) string {
	switch sort {
	case "percent_asc":
		return ` ORDER BY discount.percent ASC,discount.id DESC`
	case "percent_desc":
		return ` ORDER BY discount.percent DESC,discount.id DESC`
	case "created_at_asc":
		return ` ORDER BY discount.created_at ASC,discount.id DESC`
	case "expire_at_asc":
		return ` ORDER BY discount.ends_at ASC,discount.id DESC`
	case "expire_at_desc":
		return ` ORDER BY discount.ends_at DESC,discount.id DESC`
	default:
		return ` ORDER BY discount.created_at DESC,discount.id DESC`
	}
}

func (repository *PostgresRepository) summary(ctx context.Context) (Summary, error) {
	var summary Summary
	err := repository.pool.QueryRow(ctx, `SELECT count(*)::int,
count(*) FILTER (WHERE discount.status='active' AND discount.starts_at<=CURRENT_TIMESTAMP AND discount.ends_at>CURRENT_TIMESTAMP)::int,
count(*) FILTER (WHERE discount.status='active' AND discount.starts_at>CURRENT_TIMESTAMP)::int,
count(*) FILTER (WHERE discount.ends_at<=CURRENT_TIMESTAMP)::int,
count(*) FILTER (WHERE discount.status='inactive')::int,
count(DISTINCT discount.product_id) FILTER (WHERE discount.status='active' AND discount.starts_at<=CURRENT_TIMESTAMP AND discount.ends_at>CURRENT_TIMESTAMP)::int
FROM commerce.product_discounts discount`).
		Scan(&summary.Total, &summary.Live, &summary.Scheduled, &summary.Expired, &summary.Inactive, &summary.DiscountedProduct)
	return summary, err
}

func (repository *PostgresRepository) Find(ctx context.Context, identifier string) (Discount, error) {
	item, err := scanDiscount(repository.pool.QueryRow(ctx, discountSelect+` WHERE discount.id::text=$1 OR discount.legacy_id::text=$1`, identifier))
	if errors.Is(err, pgx.ErrNoRows) {
		return Discount{}, ErrNotFound
	}
	return item, err
}

// ProductOptions n'offre que des produits réels, et dit lesquels portent déjà
// une remise active : Laravel laissait l'administrateur choisir un produit
// déjà remisé pour ne le lui refuser qu'après l'envoi du formulaire.
func (repository *PostgresRepository) ProductOptions(ctx context.Context, search string) ([]ProductOption, error) {
	search = strings.TrimSpace(search)
	rows, err := repository.pool.Query(ctx, `SELECT product.id::text,product.legacy_id,product.slug,COALESCE(translation.title,''),product.currency,product.price_minor,product.status,
EXISTS(SELECT 1 FROM commerce.product_discounts discount WHERE discount.product_id=product.id AND discount.status='active' AND discount.ends_at>CURRENT_TIMESTAMP)
FROM commerce.products product
LEFT JOIN LATERAL (SELECT title FROM commerce.product_translations value WHERE value.product_id=product.id ORDER BY (value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true
WHERE product.deleted_at IS NULL AND ($1='' OR product.slug ILIKE '%'||$1||'%' OR COALESCE(translation.title,'') ILIKE '%'||$1||'%')
ORDER BY COALESCE(translation.title,product.slug),product.id LIMIT 100`, search)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]ProductOption, 0, 24)
	for rows.Next() {
		var item ProductOption
		if err = rows.Scan(&item.PublicID, &item.LegacyID, &item.Slug, &item.Title, &item.Currency, &item.PriceMinor, &item.Status, &item.ActiveDiscount); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (repository *PostgresRepository) Create(ctx context.Context, command CreateCommand) (MutationReceipt, error) {
	if err := validateInput(command.Input); err != nil {
		return MutationReceipt{}, err
	}
	hash := discountHash(command.Input)
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, "commerce.product_discount.create", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if reused {
		return replayMutation(ctx, tx, stored)
	}
	if err = validateProduct(ctx, tx, command.Input.ProductID); err != nil {
		return MutationReceipt{}, err
	}
	var id string
	err = tx.QueryRow(ctx, `INSERT INTO commerce.product_discounts(product_id,creator_account_id,name,percent,usage_cap,status,starts_at,ends_at,created_by)
VALUES($1::uuid,$2::uuid,$3,$4,$5,$6,$7,$8,$2::uuid) RETURNING id::text`,
		command.Input.ProductID, command.ActorID, nullableName(command.Input.Name), command.Input.Percent, command.Input.UsageCap,
		command.Input.Status, command.Input.StartsAt, command.Input.EndsAt).Scan(&id)
	if err != nil {
		return MutationReceipt{}, translate(err)
	}
	if err = record(ctx, tx, command.ActorID, id, command.Input.ProductID, "commerce.product_discount.created", "StoreDiscountCreated", command.Input.Percent); err != nil {
		return MutationReceipt{}, err
	}
	item, err := scanDiscount(tx.QueryRow(ctx, discountSelect+` WHERE discount.id=$1::uuid`, id))
	if err != nil {
		return MutationReceipt{}, err
	}
	receipt := MutationReceipt{Discount: item}
	if err = complete(ctx, tx, "commerce.product_discount.create", command.IdempotencyKey, receipt); err != nil {
		return MutationReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return MutationReceipt{}, err
	}
	return receipt, nil
}

func (repository *PostgresRepository) Update(ctx context.Context, command UpdateCommand) (MutationReceipt, error) {
	if err := validateInput(command.Input); err != nil {
		return MutationReceipt{}, err
	}
	hash := discountHash(command.DiscountID, command.ExpectedVersion, command.Input)
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, "commerce.product_discount.update", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if reused {
		return replayMutation(ctx, tx, stored)
	}
	if err = validateProduct(ctx, tx, command.Input.ProductID); err != nil {
		return MutationReceipt{}, err
	}
	var current int64
	err = tx.QueryRow(ctx, `SELECT administration_version FROM commerce.product_discounts WHERE id::text=$1 OR legacy_id::text=$1 FOR UPDATE`, command.DiscountID).Scan(&current)
	if errors.Is(err, pgx.ErrNoRows) {
		return MutationReceipt{}, ErrNotFound
	}
	if err != nil {
		return MutationReceipt{}, err
	}
	if current != command.ExpectedVersion {
		return MutationReceipt{}, ErrVersionConflict
	}
	var id string
	err = tx.QueryRow(ctx, `UPDATE commerce.product_discounts SET product_id=$2::uuid,name=$3,percent=$4,usage_cap=$5,status=$6,starts_at=$7,ends_at=$8,
administration_version=administration_version+1,updated_at=CURRENT_TIMESTAMP
WHERE id::text=$1 OR legacy_id::text=$1 RETURNING id::text`,
		command.DiscountID, command.Input.ProductID, nullableName(command.Input.Name), command.Input.Percent, command.Input.UsageCap,
		command.Input.Status, command.Input.StartsAt, command.Input.EndsAt).Scan(&id)
	if err != nil {
		return MutationReceipt{}, translate(err)
	}
	if err = record(ctx, tx, command.ActorID, id, command.Input.ProductID, "commerce.product_discount.updated", "StoreDiscountUpdated", command.Input.Percent); err != nil {
		return MutationReceipt{}, err
	}
	item, err := scanDiscount(tx.QueryRow(ctx, discountSelect+` WHERE discount.id=$1::uuid`, id))
	if err != nil {
		return MutationReceipt{}, err
	}
	receipt := MutationReceipt{Discount: item}
	if err = complete(ctx, tx, "commerce.product_discount.update", command.IdempotencyKey, receipt); err != nil {
		return MutationReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return MutationReceipt{}, err
	}
	return receipt, nil
}

func (repository *PostgresRepository) Delete(ctx context.Context, command DeleteCommand) (DeleteReceipt, error) {
	hash := discountHash(command.DiscountID, command.ExpectedVersion)
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return DeleteReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, "commerce.product_discount.delete", command.IdempotencyKey, hash, command.ActorID)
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
	var id, productID string
	var current int64
	err = tx.QueryRow(ctx, `SELECT id::text,product_id::text,administration_version FROM commerce.product_discounts WHERE id::text=$1 OR legacy_id::text=$1 FOR UPDATE`, command.DiscountID).
		Scan(&id, &productID, &current)
	if errors.Is(err, pgx.ErrNoRows) {
		return DeleteReceipt{}, ErrNotFound
	}
	if err != nil {
		return DeleteReceipt{}, err
	}
	if current != command.ExpectedVersion {
		return DeleteReceipt{}, ErrVersionConflict
	}
	// Une remise déjà consommée par une vente ne disparaît pas : la ligne de
	// commande la référence, et le registre financier ne se réécrit pas.
	// Laravel la supprimait, laissant la vente sans sa remise.
	var consumed int
	if err = tx.QueryRow(ctx, `SELECT count(*)::int FROM commerce.order_items WHERE product_discount_id=$1::uuid`, id).Scan(&consumed); err != nil {
		return DeleteReceipt{}, err
	}
	if consumed > 0 {
		return DeleteReceipt{}, ErrDiscountConsumed
	}
	if _, err = tx.Exec(ctx, `DELETE FROM commerce.product_discounts WHERE id=$1::uuid`, id); err != nil {
		return DeleteReceipt{}, translate(err)
	}
	if err = record(ctx, tx, command.ActorID, id, productID, "commerce.product_discount.deleted", "StoreDiscountDeleted", 0); err != nil {
		return DeleteReceipt{}, err
	}
	receipt := DeleteReceipt{DiscountID: id, ProductID: productID}
	if err = complete(ctx, tx, "commerce.product_discount.delete", command.IdempotencyKey, receipt); err != nil {
		return DeleteReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return DeleteReceipt{}, err
	}
	return receipt, nil
}

// translate reconnaît la contrainte d'exclusion de la base et la rend comme
// une erreur métier : c'est la base qui tient l'invariant, pas une lecture
// préalable qu'une écriture concurrente pourrait démentir.
func translate(err error) error {
	var pgErr interface{ SQLState() string }
	if errors.As(err, &pgErr) {
		switch pgErr.SQLState() {
		case "23P01":
			return ErrActiveOverlap
		case "23514":
			return ErrInvalidWindow
		case "23503":
			return ErrInvalidProduct
		}
	}
	return err
}

func validateInput(input Input) error {
	if uuid.Validate(input.ProductID) != nil {
		return ErrInvalidProduct
	}
	if input.Percent < 1 || input.Percent > 100 {
		return ErrInvalidWindow
	}
	if input.UsageCap != nil && *input.UsageCap < 1 {
		return ErrInvalidWindow
	}
	if input.Status != "active" && input.Status != "inactive" {
		return ErrInvalidWindow
	}
	if !input.EndsAt.After(input.StartsAt) {
		return ErrInvalidWindow
	}
	return nil
}

func validateProduct(ctx context.Context, tx pgx.Tx, id string) error {
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commerce.products WHERE id=$1::uuid AND deleted_at IS NULL)`, id).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrInvalidProduct
	}
	return nil
}

func nullableName(value string) *string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return &value
}

type rowScanner interface{ Scan(...any) error }

func scanDiscount(row rowScanner) (Discount, error) {
	var item Discount
	if err := row.Scan(&item.PublicID, &item.LegacyID, &item.ProductID, &item.ProductSlug, &item.ProductTitle, &item.SellerName,
		&item.Currency, &item.PriceMinor, &item.Name, &item.Percent, &item.UsageCap, &item.UsageCount,
		&item.Status, &item.StartsAt, &item.EndsAt, &item.Live, &item.Version, &item.CreatedAt, &item.UpdatedAt); err != nil {
		return Discount{}, err
	}
	// Troncature entière, comme un prix : jamais d'arrondi flottant.
	item.DiscountedPriceMinor = item.PriceMinor - (item.PriceMinor * int64(item.Percent) / 100)
	if item.UsageCap != nil {
		remaining := *item.UsageCap - item.UsageCount
		if remaining < 0 {
			remaining = 0
		}
		item.RemainingUses = &remaining
	}
	return item, nil
}

func normalizeQuery(query Query) Query {
	query.Search = strings.TrimSpace(query.Search)
	query.Status = strings.TrimSpace(query.Status)
	query.Product = strings.TrimSpace(query.Product)
	query.Sort = strings.TrimSpace(query.Sort)
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PerPage < 1 || query.PerPage > 100 {
		query.PerPage = 10
	}
	return query
}

func discountHash(values ...any) string {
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

// record journalise sans donnée personnelle : ni nom de remise, ni nom de
// vendeur, ni titre de produit ne traversent l'audit ou l'outbox.
func record(ctx context.Context, tx pgx.Tx, actorID, discountID, productID, action, event string, percent int) error {
	changes, _ := json.Marshal(map[string]any{"percent": percent, "product_public_id": productID})
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes,context) VALUES($1::uuid,$2,'store_discount',$3,$4::jsonb,'{"contains_private_data":false}'::jsonb)`, actorID, action, discountID, changes); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata) VALUES('store_discount',$1,$2,jsonb_build_object('discount_public_id',$1::text,'product_public_id',$3::text,'percent',$4::int),'{"contains_private_data":false}'::jsonb)`, discountID, event, productID, percent)
	return err
}
