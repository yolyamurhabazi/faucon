package commerce

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func (repository *PostgresRepository) ListProductFulfillments(ctx context.Context, query ProductFulfillmentQuery) (ProductFulfillmentPage, error) {
	query.Locale, query.Status = normalizeLocale(query.Locale), strings.TrimSpace(query.Status)
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PerPage < 1 || query.PerPage > 100 {
		query.PerPage = 20
	}
	filter := ` WHERE fulfillment.seller_account_id=$1::uuid AND fulfillment.fulfillment_kind='physical' AND ($2='' OR fulfillment.status=$2)`
	var total int
	if err := repository.pool.QueryRow(ctx, `SELECT count(*)::int FROM commerce.order_fulfillments fulfillment`+filter, query.SellerID, query.Status).Scan(&total); err != nil {
		return ProductFulfillmentPage{}, fmt.Errorf("count product fulfillments: %w", err)
	}
	rows, err := repository.pool.Query(ctx, fulfillmentSelectSQL()+filter+` ORDER BY fulfillment.created_at DESC,fulfillment.id DESC LIMIT $4 OFFSET $5`, query.SellerID, query.Status, query.Locale, query.PerPage, (query.Page-1)*query.PerPage)
	if err != nil {
		return ProductFulfillmentPage{}, fmt.Errorf("list product fulfillments: %w", err)
	}
	defer rows.Close()
	items := []ProductFulfillment{}
	for rows.Next() {
		item, err := repository.scanProductFulfillment(rows)
		if err != nil {
			return ProductFulfillmentPage{}, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return ProductFulfillmentPage{}, err
	}
	pages := (total + query.PerPage - 1) / query.PerPage
	if pages < 1 {
		pages = 1
	}
	return ProductFulfillmentPage{Items: items, Page: query.Page, Pages: pages, Total: total}, nil
}

func (repository *PostgresRepository) UpdateProductFulfillment(ctx context.Context, sellerID, identifier, requestID, status, locale string) (ProductFulfillment, error) {
	status, locale = strings.TrimSpace(status), normalizeLocale(locale)
	return offlineMutation(ctx, repository.pool, "commerce.product.fulfillment.update", sellerID, requestID, map[string]string{"fulfillment_public_id": identifier, "status": status}, func(tx pgx.Tx) (ProductFulfillment, error) {
		var current string
		err := tx.QueryRow(ctx, `SELECT status FROM commerce.order_fulfillments WHERE id=$1::uuid AND seller_account_id=$2::uuid AND fulfillment_kind='physical' FOR UPDATE`, identifier, sellerID).Scan(&current)
		if errors.Is(err, pgx.ErrNoRows) {
			return ProductFulfillment{}, ErrNotFound
		}
		if err != nil {
			return ProductFulfillment{}, err
		}
		valid := (current == "pending" && (status == "processing" || status == "shipped")) || (current == "processing" && status == "shipped") || (current == "shipped" && status == "delivered")
		if !valid {
			return ProductFulfillment{}, ErrPaymentState
		}
		result, err := tx.Exec(ctx, `UPDATE commerce.order_fulfillments SET status=$3,shipped_at=CASE WHEN $3='shipped' THEN CURRENT_TIMESTAMP ELSE shipped_at END,delivered_at=CASE WHEN $3='delivered' THEN CURRENT_TIMESTAMP ELSE delivered_at END,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid AND seller_account_id=$2::uuid AND status=$4`, identifier, sellerID, status, current)
		if err != nil {
			return ProductFulfillment{}, err
		}
		if result.RowsAffected() != 1 {
			return ProductFulfillment{}, ErrPaymentState
		}
		if err := recordOfflineMutation(ctx, tx, sellerID, "commerce_order_fulfillment", identifier, "commerce.product.fulfillment."+status, "CommerceProductFulfillmentUpdated", map[string]any{"status": status, "previous_status": current}); err != nil {
			return ProductFulfillment{}, err
		}
		return repository.loadProductFulfillment(ctx, tx, sellerID, identifier, locale)
	})
}

func (repository *PostgresRepository) loadProductFulfillment(ctx context.Context, queryer interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, sellerID, identifier, locale string) (ProductFulfillment, error) {
	item, err := repository.scanProductFulfillment(queryer.QueryRow(ctx, fulfillmentSelectSQL()+` WHERE fulfillment.id=$1::uuid AND fulfillment.seller_account_id=$2::uuid AND fulfillment.fulfillment_kind='physical'`, identifier, sellerID, normalizeLocale(locale)))
	if errors.Is(err, pgx.ErrNoRows) {
		return ProductFulfillment{}, ErrNotFound
	}
	return item, err
}

func fulfillmentSelectSQL() string {
	return `SELECT fulfillment.id::text,order_value.id::text,order_value.reference,product.id::text,product.slug,
       COALESCE(translation.title,product.slug),buyer.display_name,fulfillment.status,fulfillment.quantity,
       address.encrypted_payload,fulfillment.created_at,fulfillment.updated_at,fulfillment.shipped_at,fulfillment.delivered_at
FROM commerce.order_fulfillments fulfillment
JOIN commerce.order_items item ON item.id=fulfillment.order_item_id
JOIN commerce.orders order_value ON order_value.id=item.order_id
JOIN commerce.products product ON product.id=fulfillment.product_id
JOIN identity.accounts buyer ON buyer.id=fulfillment.buyer_account_id
JOIN commerce.order_shipping_addresses address ON address.order_id=order_value.id AND address.account_id=fulfillment.buyer_account_id
LEFT JOIN LATERAL (
  SELECT value.title FROM commerce.product_translations value WHERE value.product_id=product.id
  ORDER BY (value.locale=$3) DESC,(value.locale='en') DESC,value.locale,value.id LIMIT 1
) translation ON true`
}

type fulfillmentScanner interface{ Scan(...any) error }

func (repository *PostgresRepository) scanProductFulfillment(row fulfillmentScanner) (ProductFulfillment, error) {
	var item ProductFulfillment
	var encrypted []byte
	var createdAt, updatedAt time.Time
	var shippedAt, deliveredAt *time.Time
	if err := row.Scan(&item.PublicID, &item.OrderID, &item.OrderReference, &item.ProductID, &item.ProductSlug, &item.ProductTitle, &item.BuyerName, &item.Status, &item.Quantity, &encrypted, &createdAt, &updatedAt, &shippedAt, &deliveredAt); err != nil {
		return ProductFulfillment{}, err
	}
	var address ShippingAddressInput
	if err := repository.shippingCipher.decryptJSON(item.OrderID, encrypted, &address); err != nil {
		return ProductFulfillment{}, err
	}
	item.ShippingAddress = &address
	item.CreatedAt, item.UpdatedAt = createdAt.UTC().Format(time.RFC3339Nano), updatedAt.UTC().Format(time.RFC3339Nano)
	if shippedAt != nil {
		item.ShippedAt = shippedAt.UTC().Format(time.RFC3339Nano)
	}
	if deliveredAt != nil {
		item.DeliveredAt = deliveredAt.UTC().Format(time.RFC3339Nano)
	}
	return item, nil
}
