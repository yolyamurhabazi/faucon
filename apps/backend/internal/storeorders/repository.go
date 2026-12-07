package storeorders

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

	"lms.local/platform/internal/commerce"
)

// RefundService est l'autorité financière, tenue par le paquet `commerce`.
// Ce paquet ne sait pas poster une écriture au grand livre, et c'est voulu.
type RefundService interface {
	RefundProductSale(ctx context.Context, actorID, saleID, requestID string, input commerce.ProductSaleRefundInput) (commerce.ProductSaleRefund, error)
}

type PostgresRepository struct {
	pool    *pgxpool.Pool
	refunds RefundService
}

func NewPostgresRepository(pool *pgxpool.Pool, refunds RefundService) *PostgresRepository {
	return &PostgresRepository{pool: pool, refunds: refunds}
}

const lineSelect = `SELECT sale.id::text,sale.order_id::text,order_value.reference,
COALESCE(sale.order_item_id::text,''),COALESCE(fulfillment.id::text,''),
sale.product_id::text,product.slug,COALESCE(translation.title,''),COALESCE(sale.product_type_snapshot,product.product_type),
sale.seller_account_id::text,COALESCE(seller.display_name,''),
EXISTS(SELECT 1 FROM identity.account_roles link JOIN identity.roles role ON role.id=link.role_id WHERE link.account_id=sale.seller_account_id AND role.is_administrator),
sale.buyer_account_id::text,COALESCE(buyer.display_name,''),
sale.currency,COALESCE(item.quantity,1),sale.amount_minor,sale.discount_minor,sale.tax_minor,sale.shipping_minor,sale.commission_minor,sale.total_minor,sale.seller_net_minor,
sale.status,COALESCE(fulfillment.fulfillment_kind,''),COALESCE(fulfillment.status,''),COALESCE(fulfillment.tracking_code,''),COALESCE(fulfillment.restocked,false),
COALESCE(item.buyer_message,''),sale.payment_method,sale.sold_at,sale.refunded_at,fulfillment.tracking_code_set_at,
COALESCE((SELECT sum(amount_minor) FROM commerce.refunds WHERE order_id=sale.order_id AND status='completed'),0)::bigint,
order_value.total_minor
FROM commerce.sales sale
JOIN commerce.orders order_value ON order_value.id=sale.order_id
JOIN commerce.products product ON product.id=sale.product_id
LEFT JOIN commerce.order_items item ON item.id=sale.order_item_id
LEFT JOIN commerce.order_fulfillments fulfillment ON fulfillment.order_item_id=sale.order_item_id
LEFT JOIN identity.accounts seller ON seller.id=sale.seller_account_id
LEFT JOIN identity.accounts buyer ON buyer.id=sale.buyer_account_id
LEFT JOIN LATERAL (SELECT title FROM commerce.product_translations value WHERE value.product_id=product.id ORDER BY (value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true`

// lineFilter : $1 recherche, $2 statut de vente, $3 etat de livraison,
// $4 vendeur, $5 commandes maison, $6 depuis, $7 jusqu'au. Seules les ventes
// de produits sont des commandes boutique.
const lineFilter = ` WHERE sale.item_kind='product'
AND ($1::text='' OR order_value.reference ILIKE '%'||$1::text||'%' OR product.slug ILIKE '%'||$1::text||'%'
     OR COALESCE(buyer.display_name,'') ILIKE '%'||$1::text||'%' OR COALESCE(seller.display_name,'') ILIKE '%'||$1::text||'%'
     OR COALESCE(fulfillment.tracking_code,'') ILIKE '%'||$1::text||'%')
AND ($2::text='' OR sale.status=$2::text)
AND ($3::text='' OR COALESCE(fulfillment.status,'')=$3::text)
AND ($4::text='' OR sale.seller_account_id::text=$4::text)
AND (NOT $5::boolean OR EXISTS(SELECT 1 FROM identity.account_roles link JOIN identity.roles role ON role.id=link.role_id WHERE link.account_id=sale.seller_account_id AND role.is_administrator))
AND ($6::timestamptz IS NULL OR sale.sold_at>=$6::timestamptz)
AND ($7::timestamptz IS NULL OR sale.sold_at<$7::timestamptz)`

func (repository *PostgresRepository) List(ctx context.Context, query Query) (Page, error) {
	query = normalizeQuery(query)
	filters := repository.arguments(query)
	var total int
	if err := repository.pool.QueryRow(ctx, `SELECT count(*)::int `+lineFrom()+lineFilter, filters...).Scan(&total); err != nil {
		return Page{}, err
	}
	rows, err := repository.pool.Query(ctx, lineSelect+lineFilter+lineOrder(query.Sort)+` LIMIT $8 OFFSET $9`,
		append(append([]any{}, filters...), query.PerPage, (query.Page-1)*query.PerPage)...)
	if err != nil {
		return Page{}, err
	}
	defer rows.Close()
	items := make([]Line, 0, query.PerPage)
	for rows.Next() {
		item, scanErr := scanLine(rows)
		if scanErr != nil {
			return Page{}, scanErr
		}
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		return Page{}, err
	}
	summary, err := repository.summary(ctx, filters)
	if err != nil {
		return Page{}, err
	}
	last := int(math.Ceil(float64(total) / float64(query.PerPage)))
	if last < 1 {
		last = 1
	}
	return Page{Items: items, Page: PageMetadata{CurrentPage: query.Page, LastPage: last, PerPage: query.PerPage, Total: total}, Summary: summary}, nil
}

// lineFrom répète la clause FROM du select pour le comptage et la synthèse :
// les deux doivent filtrer exactement comme la liste.
func lineFrom() string {
	return `FROM commerce.sales sale
JOIN commerce.orders order_value ON order_value.id=sale.order_id
JOIN commerce.products product ON product.id=sale.product_id
LEFT JOIN commerce.order_items item ON item.id=sale.order_item_id
LEFT JOIN commerce.order_fulfillments fulfillment ON fulfillment.order_item_id=sale.order_item_id
LEFT JOIN identity.accounts seller ON seller.id=sale.seller_account_id
LEFT JOIN identity.accounts buyer ON buyer.id=sale.buyer_account_id`
}

func (repository *PostgresRepository) arguments(query Query) []any {
	return []any{query.Search, query.Status, query.Delivery, query.Seller, query.InHouseOnly, query.From, query.To}
}

func lineOrder(sort string) string {
	switch sort {
	case "sold_at_asc":
		return ` ORDER BY sale.sold_at ASC,sale.id DESC`
	case "amount_asc":
		return ` ORDER BY sale.total_minor ASC,sale.id DESC`
	case "amount_desc":
		return ` ORDER BY sale.total_minor DESC,sale.id DESC`
	default:
		return ` ORDER BY sale.sold_at DESC,sale.id DESC`
	}
}

func (repository *PostgresRepository) summary(ctx context.Context, filters []any) (Summary, error) {
	var summary Summary
	err := repository.pool.QueryRow(ctx, `SELECT count(*)::int,
count(*) FILTER (WHERE sale.status='active')::int,
count(*) FILTER (WHERE sale.status='refunded')::int,
count(*) FILTER (WHERE COALESCE(fulfillment.status,'') IN ('pending','processing'))::int,
count(*) FILTER (WHERE COALESCE(fulfillment.status,'')='shipped')::int,
count(*) FILTER (WHERE COALESCE(fulfillment.status,'')='delivered')::int,
COALESCE(sum(sale.total_minor),0)::bigint,
COALESCE(sum(sale.total_minor) FILTER (WHERE sale.status='refunded'),0)::bigint,
COALESCE(sum(sale.seller_net_minor) FILTER (WHERE sale.status<>'refunded'),0)::bigint,
COALESCE(sum(sale.commission_minor) FILTER (WHERE sale.status<>'refunded'),0)::bigint
`+lineFrom()+lineFilter, filters...).
		Scan(&summary.Lines, &summary.Active, &summary.Refunded, &summary.PendingDelivery, &summary.Shipped, &summary.Delivered,
			&summary.GrossMinor, &summary.RefundedMinor, &summary.SellerNetMinor, &summary.CommissionMinor)
	return summary, err
}

// Export est borné, là où la source construisait un tableau sans limite.
func (repository *PostgresRepository) Export(ctx context.Context, query Query) ([]Line, error) {
	query = normalizeQuery(query)
	filters := repository.arguments(query)
	var total int
	if err := repository.pool.QueryRow(ctx, `SELECT count(*)::int `+lineFrom()+lineFilter, filters...).Scan(&total); err != nil {
		return nil, err
	}
	if total > 100000 {
		return nil, ErrInvalidInput
	}
	rows, err := repository.pool.Query(ctx, lineSelect+lineFilter+lineOrder(query.Sort), filters...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]Line, 0, total)
	for rows.Next() {
		item, scanErr := scanLine(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (repository *PostgresRepository) Find(ctx context.Context, saleID string) (Line, error) {
	item, err := scanLine(repository.pool.QueryRow(ctx, lineSelect+` WHERE sale.item_kind='product' AND sale.id::text=$1`, saleID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Line{}, ErrNotFound
	}
	return item, err
}

// Invoice rend les données de la facture. La source rendait une vue HTML ;
// ici l'écran compose, et les deux adresses de courriel sont les seules
// données personnelles exposées, à l'administrateur seul.
func (repository *PostgresRepository) Invoice(ctx context.Context, saleID string) (Invoice, error) {
	line, err := repository.Find(ctx, saleID)
	if err != nil {
		return Invoice{}, err
	}
	invoice := Invoice{Line: line, IssuedAt: time.Now().UTC()}
	if err = repository.pool.QueryRow(ctx, `SELECT
COALESCE((SELECT email FROM identity.accounts WHERE id=$1::uuid),''),
COALESCE((SELECT email FROM identity.accounts WHERE id=$2::uuid),'')`, line.BuyerID, line.SellerID).
		Scan(&invoice.BuyerEmail, &invoice.SellerEmail); err != nil {
		return Invoice{}, err
	}
	return invoice, nil
}

// SetTrackingCode trace qui expédie et quand, ce que la source ne faisait
// pas, et refuse un code sur une livraison qui n'est pas physique.
func (repository *PostgresRepository) SetTrackingCode(ctx context.Context, command TrackingCommand) (TrackingReceipt, error) {
	code := strings.TrimSpace(command.TrackingCode)
	if code == "" || len(code) > 255 {
		return TrackingReceipt{}, ErrInvalidInput
	}
	hash := orderHash(command.SaleID, code)
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return TrackingReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, "commerce.store_order.tracking", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return TrackingReceipt{}, err
	}
	if reused {
		var receipt TrackingReceipt
		if err = json.Unmarshal(stored, &receipt); err != nil {
			return TrackingReceipt{}, err
		}
		receipt.Reused = true
		return receipt, tx.Commit(ctx)
	}
	var fulfillmentID, kind, status string
	err = tx.QueryRow(ctx, `SELECT fulfillment.id::text,fulfillment.fulfillment_kind,fulfillment.status
FROM commerce.order_fulfillments fulfillment
JOIN commerce.sales sale ON sale.order_item_id=fulfillment.order_item_id
WHERE sale.id::text=$1 AND sale.item_kind='product'
FOR UPDATE OF fulfillment`, command.SaleID).Scan(&fulfillmentID, &kind, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return TrackingReceipt{}, ErrNotFound
	}
	if err != nil {
		return TrackingReceipt{}, err
	}
	if kind != "physical" {
		return TrackingReceipt{}, ErrNotShippable
	}
	// Une livraison remboursée ou annulée ne s'expédie plus.
	if status == "refunded" || status == "cancelled" {
		return TrackingReceipt{}, ErrRefundState
	}
	// Saisir le code expédie la livraison, comme dans la source, et la base
	// exige alors une date d'expédition.
	if _, err = tx.Exec(ctx, `UPDATE commerce.order_fulfillments
SET tracking_code=$2,tracking_code_set_at=CURRENT_TIMESTAMP,tracking_code_set_by=$3::uuid,
status=CASE WHEN status IN ('pending','processing') THEN 'shipped' ELSE status END,
shipped_at=CASE WHEN status IN ('pending','processing') THEN CURRENT_TIMESTAMP ELSE shipped_at END,
updated_at=CURRENT_TIMESTAMP
WHERE id=$1::uuid`, fulfillmentID, code, command.ActorID); err != nil {
		return TrackingReceipt{}, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes,context)
VALUES($1::uuid,'commerce.store_order.tracking_code_set','store_order',$2,jsonb_build_object('fulfillment_public_id',$3::text),'{"contains_private_data":false}'::jsonb)`,
		command.ActorID, command.SaleID, fulfillmentID); err != nil {
		return TrackingReceipt{}, err
	}
	// Le code de suivi n'entre pas dans l'outbox : c'est une donnée qui
	// identifie un colis, donc une donnée personnelle.
	if _, err = tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata)
VALUES('store_order',$1,'StoreOrderShipped',jsonb_build_object('sale_public_id',$1::text,'fulfillment_public_id',$2::text),'{"contains_private_data":false}'::jsonb)`,
		command.SaleID, fulfillmentID); err != nil {
		return TrackingReceipt{}, err
	}
	line, err := scanLine(tx.QueryRow(ctx, lineSelect+` WHERE sale.item_kind='product' AND sale.id::text=$1`, command.SaleID))
	if err != nil {
		return TrackingReceipt{}, err
	}
	receipt := TrackingReceipt{Line: line}
	if err = complete(ctx, tx, "commerce.store_order.tracking", command.IdempotencyKey, receipt); err != nil {
		return TrackingReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return TrackingReceipt{}, err
	}
	return receipt, nil
}

// Refund délègue au paquet `commerce` et ne fait que traduire ses erreurs.
func (repository *PostgresRepository) Refund(ctx context.Context, command RefundCommand) (RefundReceipt, error) {
	result, err := repository.refunds.RefundProductSale(ctx, command.ActorID, command.SaleID, command.IdempotencyKey,
		commerce.ProductSaleRefundInput{Reason: strings.TrimSpace(command.Reason), Restock: command.Restock})
	switch {
	case errors.Is(err, commerce.ErrNotFound):
		return RefundReceipt{}, ErrNotFound
	case errors.Is(err, commerce.ErrSaleAlreadyRefunded):
		return RefundReceipt{}, ErrAlreadyRefunded
	case errors.Is(err, commerce.ErrRefundExceedsOrder):
		return RefundReceipt{}, ErrRefundExceedsOrder
	case errors.Is(err, commerce.ErrPaymentState):
		return RefundReceipt{}, ErrRefundState
	case errors.Is(err, commerce.ErrIdempotencyConflict):
		return RefundReceipt{}, ErrIdempotencyConflict
	case err != nil:
		return RefundReceipt{}, err
	}
	return RefundReceipt{
		RefundID: result.RefundID, SaleID: result.SaleID, OrderID: result.OrderID,
		ReversalTransactionID: result.ReversalTransactionID, Currency: result.Currency,
		AmountMinor: result.AmountMinor, SellerNetMinor: result.SellerNetMinor,
		CommissionMinor: result.CommissionMinor, TaxMinor: result.TaxMinor,
		Restocked: result.Restocked, RefundedAt: result.RefundedAt,
	}, nil
}

type rowScanner interface{ Scan(...any) error }

func scanLine(row rowScanner) (Line, error) {
	var item Line
	if err := row.Scan(&item.SaleID, &item.OrderID, &item.OrderReference, &item.OrderItemID, &item.FulfillmentID,
		&item.ProductID, &item.ProductSlug, &item.ProductTitle, &item.ProductType,
		&item.SellerID, &item.SellerName, &item.SellerIsStaff, &item.BuyerID, &item.BuyerName,
		&item.Currency, &item.Quantity, &item.AmountMinor, &item.DiscountMinor, &item.TaxMinor, &item.ShippingMinor,
		&item.CommissionMinor, &item.TotalMinor, &item.SellerNetMinor,
		&item.SaleStatus, &item.FulfillmentKind, &item.FulfillmentStatus, &item.TrackingCode, &item.Restocked,
		&item.BuyerMessage, &item.PaymentMethod, &item.SoldAt, &item.RefundedAt, &item.TrackingSetAt,
		&item.OrderRefundedMinor, &item.OrderTotalMinor); err != nil {
		return Line{}, err
	}
	return item, nil
}

func normalizeQuery(query Query) Query {
	query.Search = strings.TrimSpace(query.Search)
	query.Status = strings.TrimSpace(query.Status)
	query.Delivery = strings.TrimSpace(query.Delivery)
	query.Seller = strings.TrimSpace(query.Seller)
	query.Sort = strings.TrimSpace(query.Sort)
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PerPage < 1 || query.PerPage > 100 {
		query.PerPage = 10
	}
	return query
}

func orderHash(values ...any) string {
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
