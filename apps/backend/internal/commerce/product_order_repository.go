package commerce

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
)

type checkoutProduct struct {
	CartItemID, ProductID, Slug, Title, CreatorID, ProductType    string
	Status                                                        string
	Quantity, SoldQuantity, TaxBasisPoints, CommissionBasisPoints int
	PriceMinor, DeliveryFeeMinor                                  int64
	UnlimitedInventory, OrderingEnabled, NotDeleted               bool
	Inventory                                                     *int
	Tax                                                           taxResolution
}

func (repository *PostgresRepository) createProductOrder(ctx context.Context, accountID, requestID string, input CheckoutInput, locale string) (CheckoutResult, error) {
	input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
	input.CouponCode = strings.TrimSpace(input.CouponCode)
	input.ItemKind = "product"
	if input.ShippingAddress != nil {
		normalizeShippingAddress(input.ShippingAddress)
	}
	taxCountry, taxSource, err := taxOrderLocation(input)
	if err != nil {
		return CheckoutResult{}, err
	}
	locale = normalizeLocale(locale)
	if input.CouponCode != "" {
		return CheckoutResult{}, ErrCouponIneligible
	}
	tx, replay, err := repository.beginCheckoutMutation(ctx, requestID, accountID, input)
	if err != nil || replay != nil {
		if replay != nil {
			return *replay, nil
		}
		return CheckoutResult{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	if _, err := tx.Exec(ctx, `
WITH expired AS (
  UPDATE commerce.orders SET status='expired',updated_at=CURRENT_TIMESTAMP
  WHERE account_id=$1::uuid AND status='pending_payment' AND expires_at<=CURRENT_TIMESTAMP RETURNING id
)
UPDATE commerce.discount_redemptions SET status='released',released_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP
WHERE status='reserved' AND order_id IN (SELECT id FROM expired)`, accountID); err != nil {
		return CheckoutResult{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE commerce.inventory_reservations SET status='expired',released_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP WHERE account_id=$1::uuid AND status='active' AND expires_at<=CURRENT_TIMESTAMP`, accountID); err != nil {
		return CheckoutResult{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE commerce.event_ticket_reservations SET status='expired',released_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP WHERE account_id=$1::uuid AND status='active' AND expires_at<=CURRENT_TIMESTAMP`, accountID); err != nil {
		return CheckoutResult{}, err
	}

	rows, err := tx.Query(ctx, `
SELECT cart.id::text,product.id::text,product.slug,COALESCE(translation.title,product.slug),
       product.creator_account_id::text,product.product_type,cart.quantity,product.price_minor,
       product.unlimited_inventory,product.inventory,product.sold_quantity,
       CASE WHEN product.product_type='physical' THEN COALESCE(product.delivery_fee_minor,0) ELSE 0 END,
       COALESCE(product.tax_basis_points,0),COALESCE(product.commission_basis_points,0),product.status,product.ordering_enabled,product.deleted_at IS NULL
FROM commerce.cart_items cart
JOIN commerce.products product ON product.id=cart.product_id
LEFT JOIN LATERAL (
    SELECT value.title FROM commerce.product_translations value
    WHERE value.product_id=product.id
    ORDER BY (value.locale=$3) DESC,(value.locale='en') DESC,value.locale,value.id LIMIT 1
) translation ON true
WHERE cart.account_id=$1::uuid AND cart.item_kind='product' AND product.currency=$2
ORDER BY cart.id
FOR UPDATE OF cart,product`, accountID, input.Currency, locale)
	if err != nil {
		return CheckoutResult{}, err
	}
	products := []checkoutProduct{}
	for rows.Next() {
		var item checkoutProduct
		if err := rows.Scan(&item.CartItemID, &item.ProductID, &item.Slug, &item.Title,
			&item.CreatorID, &item.ProductType, &item.Quantity, &item.PriceMinor,
			&item.UnlimitedInventory, &item.Inventory, &item.SoldQuantity,
			&item.DeliveryFeeMinor, &item.TaxBasisPoints, &item.CommissionBasisPoints, &item.Status, &item.OrderingEnabled, &item.NotDeleted); err != nil {
			rows.Close()
			return CheckoutResult{}, err
		}
		products = append(products, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return CheckoutResult{}, err
	}
	rows.Close()
	if len(products) == 0 {
		var total int
		if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM commerce.cart_items WHERE account_id=$1::uuid`, accountID).Scan(&total); err != nil {
			return CheckoutResult{}, err
		}
		if total == 0 {
			return CheckoutResult{}, ErrCheckoutEmpty
		}
		return CheckoutResult{}, ErrCheckoutCurrency
	}

	fingerprintParts := make([]string, 0, len(products)+2)
	var subtotal, taxTotal, shippingTotal int64
	hasPhysical := false
	for index := range products {
		product := &products[index]
		if product.CreatorID == accountID {
			return CheckoutResult{}, ErrProductOwner
		}
		if !product.NotDeleted || product.Status != "active" || !product.OrderingEnabled || product.PriceMinor <= 0 || product.Quantity < 1 || product.Quantity > 99 {
			return CheckoutResult{}, ErrProductUnavailable
		}
		if product.ProductType == "virtual" {
			if err := ensureVirtualProductNotOwned(ctx, tx, accountID, product.ProductID); err != nil {
				return CheckoutResult{}, err
			}
		} else {
			hasPhysical = true
		}
		lineSubtotal := product.PriceMinor * int64(product.Quantity)
		product.Tax, err = resolveTaxRule(ctx, tx, taxCountry, taxClassForItem("product", product.ProductType), product.TaxBasisPoints)
		if err != nil {
			return CheckoutResult{}, err
		}
		lineTax := taxAmount(lineSubtotal, product.Tax.RateBasisPoints)
		subtotal += lineSubtotal
		taxTotal += lineTax
		shippingTotal += product.DeliveryFeeMinor
		fingerprintParts = append(fingerprintParts, fmt.Sprintf("%s:%d:%d:%d:%d:%s:%d:%s", product.ProductID, product.Quantity, product.PriceMinor, product.DeliveryFeeMinor, product.CommissionBasisPoints, product.Tax.RuleID, product.Tax.RateBasisPoints, input.Currency))
	}
	var encryptedAddress []byte
	var addressDigest string
	if hasPhysical {
		if input.ShippingAddress == nil || !validShippingAddress(*input.ShippingAddress) {
			return CheckoutResult{}, ErrShippingAddress
		}
		if repository.shippingCipher == nil {
			return CheckoutResult{}, ErrShippingProtection
		}
		encoded, digest, err := repository.shippingCipher.encryptJSON("checkout-fingerprint", input.ShippingAddress)
		if err != nil {
			return CheckoutResult{}, err
		}
		encryptedAddress, addressDigest = encoded, digest
		fingerprintParts = append(fingerprintParts, "shipping:"+addressDigest)
	} else if input.ShippingAddress != nil {
		return CheckoutResult{}, ErrShippingAddress
	}
	sort.Strings(fingerprintParts)
	fingerprintParts = append(fingerprintParts, "kind:product")
	fingerprintParts = append(fingerprintParts, "tax-country:"+taxCountry)
	digest := sha256.Sum256([]byte(strings.Join(fingerprintParts, "|")))
	fingerprint := hex.EncodeToString(digest[:])

	var existingID string
	err = tx.QueryRow(ctx, `SELECT id::text FROM commerce.orders WHERE account_id=$1::uuid AND status='pending_payment' AND cart_fingerprint=$2 AND expires_at>CURRENT_TIMESTAMP FOR UPDATE`, accountID, fingerprint).Scan(&existingID)
	if err == nil {
		order, loadErr := loadOrder(ctx, tx, accountID, existingID, locale)
		if loadErr != nil {
			return CheckoutResult{}, loadErr
		}
		result := CheckoutResult{Order: order, Reused: true}
		if err := completeCheckoutMutation(ctx, tx, requestID, 200, result); err != nil {
			return CheckoutResult{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return CheckoutResult{}, err
		}
		return result, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return CheckoutResult{}, err
	}

	cancelledRows, err := tx.Query(ctx, `UPDATE commerce.orders SET status='cancelled',cancelled_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP WHERE account_id=$1::uuid AND status='pending_payment' RETURNING id::text`, accountID)
	if err != nil {
		return CheckoutResult{}, err
	}
	cancelledIDs := []string{}
	for cancelledRows.Next() {
		var id string
		if err := cancelledRows.Scan(&id); err != nil {
			cancelledRows.Close()
			return CheckoutResult{}, err
		}
		cancelledIDs = append(cancelledIDs, id)
	}
	if err := cancelledRows.Err(); err != nil {
		cancelledRows.Close()
		return CheckoutResult{}, err
	}
	cancelledRows.Close()
	for _, id := range cancelledIDs {
		if _, err := tx.Exec(ctx, `UPDATE commerce.discount_redemptions SET status='released',released_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP WHERE order_id=$1::uuid AND status='reserved'`, id); err != nil {
			return CheckoutResult{}, err
		}
		if _, err := tx.Exec(ctx, `UPDATE commerce.inventory_reservations SET status='released',released_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP WHERE order_item_id IN (SELECT id FROM commerce.order_items WHERE order_id=$1::uuid) AND status='active'`, id); err != nil {
			return CheckoutResult{}, err
		}
		if _, err := tx.Exec(ctx, `UPDATE commerce.event_ticket_reservations SET status='released',released_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP WHERE order_item_id IN (SELECT id FROM commerce.order_items WHERE order_id=$1::uuid) AND status='active'`, id); err != nil {
			return CheckoutResult{}, err
		}
		if err := recordOrderMutation(ctx, tx, accountID, id, "CommerceOrderSuperseded", "commerce.order.superseded", map[string]any{"status": "cancelled"}); err != nil {
			return CheckoutResult{}, err
		}
	}

	for _, product := range products {
		if err := ensureProductInventory(ctx, tx, product.ProductID, accountID, product.UnlimitedInventory, product.Inventory, product.SoldQuantity, product.Quantity); err != nil {
			return CheckoutResult{}, err
		}
	}

	total := subtotal + taxTotal + shippingTotal
	var orderID string
	err = tx.QueryRow(ctx, `INSERT INTO commerce.orders(account_id,currency,subtotal_minor,discount_minor,tax_minor,shipping_minor,total_minor,cart_fingerprint,expires_at,tax_country,tax_evidence_source) VALUES($1::uuid,$2,$3,0,$4,$5,$6,$7,CURRENT_TIMESTAMP+INTERVAL '30 minutes',NULLIF($8,'')::char(2),NULLIF($9,'')) RETURNING id::text`, accountID, input.Currency, subtotal, taxTotal, shippingTotal, total, fingerprint, taxCountry, taxSource).Scan(&orderID)
	if err != nil {
		return CheckoutResult{}, err
	}
	if hasPhysical {
		encryptedAddress, addressDigest, err = repository.shippingCipher.encryptJSON(orderID, input.ShippingAddress)
		if err != nil {
			return CheckoutResult{}, err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO commerce.order_shipping_addresses(order_id,account_id,encrypted_payload,payload_sha256,key_version) VALUES($1::uuid,$2::uuid,$3,$4,1)`, orderID, accountID, encryptedAddress, addressDigest); err != nil {
			return CheckoutResult{}, err
		}
	}
	for _, product := range products {
		lineSubtotal := product.PriceMinor * int64(product.Quantity)
		lineTax := taxAmount(lineSubtotal, product.Tax.RateBasisPoints)
		lineShipping := product.DeliveryFeeMinor
		lineTotal := lineSubtotal + lineTax + lineShipping
		var orderItemID string
		if err := tx.QueryRow(ctx, `INSERT INTO commerce.order_items(order_id,item_kind,product_id,product_type_snapshot,seller_account_id,title_snapshot,quantity,unit_price_minor,subtotal_minor,discount_minor,tax_minor,shipping_minor,total_minor,commission_basis_points_snapshot,tax_rule_id,tax_country_snapshot,tax_name_snapshot,tax_rate_basis_points_snapshot,tax_base_minor) VALUES($1::uuid,'product',$2::uuid,$3,$4::uuid,$5,$6,$7,$8,0,$9,$10,$11,$12,NULLIF($13,'')::uuid,NULLIF($14,'')::char(2),NULLIF($15,''),$16,$8) RETURNING id::text`, orderID, product.ProductID, product.ProductType, product.CreatorID, product.Title, product.Quantity, product.PriceMinor, lineSubtotal, lineTax, lineShipping, lineTotal, product.CommissionBasisPoints, product.Tax.RuleID, product.Tax.Country, product.Tax.Name, product.Tax.RateBasisPoints).Scan(&orderItemID); err != nil {
			return CheckoutResult{}, err
		}
		if !product.UnlimitedInventory {
			if _, err := tx.Exec(ctx, `INSERT INTO commerce.inventory_reservations(order_item_id,product_id,account_id,quantity,expires_at) VALUES($1::uuid,$2::uuid,$3::uuid,$4,CURRENT_TIMESTAMP+INTERVAL '30 minutes')`, orderItemID, product.ProductID, accountID, product.Quantity); err != nil {
				return CheckoutResult{}, err
			}
		}
	}
	if err := recordOrderMutation(ctx, tx, accountID, orderID, "CommerceProductOrderPrepared", "commerce.product_order.prepared", map[string]any{"currency": input.Currency, "subtotal_minor": subtotal, "tax_minor": taxTotal, "shipping_minor": shippingTotal, "total_minor": total, "item_count": len(products)}); err != nil {
		return CheckoutResult{}, err
	}
	order, err := loadOrder(ctx, tx, accountID, orderID, locale)
	if err != nil {
		return CheckoutResult{}, err
	}
	result := CheckoutResult{Order: order}
	if err := completeCheckoutMutation(ctx, tx, requestID, 201, result); err != nil {
		return CheckoutResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return CheckoutResult{}, err
	}
	return result, nil
}
