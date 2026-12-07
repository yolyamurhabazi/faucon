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

type checkoutEventTicket struct {
	CartItemID, TicketID, EventID, EventSlug, TicketTitle, EventTitle, CreatorID string
	Quantity                                                                     int
	PriceMinor                                                                   int64
	TicketCapacity, EventCapacity, PurchaseLimit                                 *int
}

func (repository *PostgresRepository) createEventTicketOrder(ctx context.Context, accountID, requestID string, input CheckoutInput, locale string) (CheckoutResult, error) {
	input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
	input.TaxCountry = strings.ToUpper(strings.TrimSpace(input.TaxCountry))
	input.CouponCode = ""
	input.ItemKind = "event_ticket"
	input.ShippingAddress = nil
	locale = normalizeLocale(locale)
	taxCountry, taxSource, err := taxOrderLocation(input)
	if err != nil {
		return CheckoutResult{}, err
	}
	tx, replay, err := repository.beginCheckoutMutation(ctx, requestID, accountID, input)
	if err != nil || replay != nil {
		if replay != nil {
			return *replay, nil
		}
		return CheckoutResult{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	if _, err := tx.Exec(ctx, `WITH expired AS (
  UPDATE commerce.orders SET status='expired',updated_at=CURRENT_TIMESTAMP
  WHERE account_id=$1::uuid AND status='pending_payment' AND expires_at<=CURRENT_TIMESTAMP RETURNING id
)
UPDATE commerce.event_ticket_reservations SET status='expired',released_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP
WHERE status='active' AND order_item_id IN (SELECT item.id FROM commerce.order_items item WHERE item.order_id IN (SELECT id FROM expired))`, accountID); err != nil {
		return CheckoutResult{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE commerce.event_ticket_reservations SET status='expired',released_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP WHERE account_id=$1::uuid AND status='active' AND expires_at<=CURRENT_TIMESTAMP`, accountID); err != nil {
		return CheckoutResult{}, err
	}

	rows, err := tx.Query(ctx, `
SELECT cart.id::text,ticket.id::text,event.id::text,event.slug,
       COALESCE(ticket_translation.title,event_translation.title,event.slug),COALESCE(event_translation.title,event.slug),
       event.creator_id::text,cart.quantity,
       (ticket.price_minor*(100-CASE WHEN ticket.discount_percent IS NOT NULL
          AND (ticket.discount_starts_at IS NULL OR ticket.discount_starts_at<=CURRENT_TIMESTAMP)
          AND (ticket.discount_ends_at IS NULL OR ticket.discount_ends_at>CURRENT_TIMESTAMP)
          THEN ticket.discount_percent ELSE 0 END)/100)::bigint,
       ticket.capacity,event.capacity,event.purchase_limit
FROM commerce.cart_items cart
JOIN community.event_tickets ticket ON ticket.id=cart.event_ticket_id
JOIN community.events event ON event.id=ticket.event_id
JOIN identity.accounts creator ON creator.id=event.creator_id
LEFT JOIN LATERAL(SELECT value.title FROM community.event_ticket_translations value WHERE value.ticket_id=ticket.id
  ORDER BY (value.locale=$3) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale,value.id LIMIT 1) ticket_translation ON true
LEFT JOIN LATERAL(SELECT value.title FROM community.event_translations value WHERE value.event_id=event.id
  ORDER BY (value.locale=$3) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale,value.id LIMIT 1) event_translation ON true
WHERE cart.account_id=$1::uuid AND cart.item_kind='event_ticket' AND ticket.currency=$2
  AND ticket.enabled AND event.status='published' AND NOT event.is_private AND event.deleted_at IS NULL
  AND event.starts_at>CURRENT_TIMESTAMP AND (event.sales_end_at IS NULL OR event.sales_end_at>CURRENT_TIMESTAMP)
  AND creator.status='active' AND creator.deleted_at IS NULL
  AND (NOT creator.banned OR creator.banned_from IS NOT NULL AND creator.banned_from>CURRENT_TIMESTAMP OR creator.banned_until IS NOT NULL AND creator.banned_until<=CURRENT_TIMESTAMP)
  AND NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE
      (block.blocker_id=$1::uuid AND block.blocked_id=event.creator_id)
      OR (block.blocked_id=$1::uuid AND block.blocker_id=event.creator_id))
ORDER BY event.id,ticket.id
FOR UPDATE OF cart,ticket,event`, accountID, input.Currency, locale)
	if err != nil {
		return CheckoutResult{}, err
	}
	items := []checkoutEventTicket{}
	for rows.Next() {
		var item checkoutEventTicket
		if err := rows.Scan(&item.CartItemID, &item.TicketID, &item.EventID, &item.EventSlug, &item.TicketTitle, &item.EventTitle, &item.CreatorID, &item.Quantity, &item.PriceMinor, &item.TicketCapacity, &item.EventCapacity, &item.PurchaseLimit); err != nil {
			rows.Close()
			return CheckoutResult{}, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return CheckoutResult{}, err
	}
	rows.Close()
	if len(items) == 0 {
		var total int
		if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM commerce.cart_items WHERE account_id=$1::uuid`, accountID).Scan(&total); err != nil {
			return CheckoutResult{}, err
		}
		if total == 0 {
			return CheckoutResult{}, ErrCheckoutEmpty
		}
		return CheckoutResult{}, ErrCheckoutCurrency
	}

	for _, item := range items {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('commerce.event.ticket:'||$1::text,0))`, item.EventID); err != nil {
			return CheckoutResult{}, err
		}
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

	if err := ensureCheckoutEventAvailability(ctx, tx, accountID, items); err != nil {
		return CheckoutResult{}, err
	}
	fingerprintParts := make([]string, 0, len(items)+1)
	var subtotal int64
	for _, item := range items {
		if item.CreatorID == accountID {
			return CheckoutResult{}, ErrEventOwner
		}
		if item.Quantity < 1 || item.Quantity > 99 {
			return CheckoutResult{}, ErrEventQuantity
		}
		line := item.PriceMinor * int64(item.Quantity)
		subtotal += line
		fingerprintParts = append(fingerprintParts, fmt.Sprintf("%s:%d:%d:%s", item.TicketID, item.Quantity, item.PriceMinor, input.Currency))
	}
	tax, err := resolveTaxRule(ctx, tx, taxCountry, "event_ticket", 0)
	if err != nil {
		return CheckoutResult{}, err
	}
	taxTotal := taxAmount(subtotal, tax.RateBasisPoints)
	sort.Strings(fingerprintParts)
	fingerprintParts = append(fingerprintParts, "kind:event_ticket")
	fingerprintParts = append(fingerprintParts, fmt.Sprintf("tax:%s:%s:%d", taxCountry, tax.RuleID, tax.RateBasisPoints))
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

	var orderID string
	if err := tx.QueryRow(ctx, `INSERT INTO commerce.orders(account_id,currency,subtotal_minor,discount_minor,tax_minor,total_minor,cart_fingerprint,expires_at,tax_country,tax_evidence_source) VALUES($1::uuid,$2,$3,0,$4,$3::bigint+$4::bigint,$5,CURRENT_TIMESTAMP+INTERVAL '30 minutes',NULLIF($6,'')::char(2),NULLIF($7,'')) RETURNING id::text`, accountID, input.Currency, subtotal, taxTotal, fingerprint, taxCountry, taxSource).Scan(&orderID); err != nil {
		return CheckoutResult{}, err
	}
	for _, item := range items {
		line := item.PriceMinor * int64(item.Quantity)
		lineTax := taxAmount(line, tax.RateBasisPoints)
		var orderItemID string
		if err := tx.QueryRow(ctx, `INSERT INTO commerce.order_items(order_id,item_kind,event_ticket_id,seller_account_id,title_snapshot,quantity,unit_price_minor,subtotal_minor,tax_minor,total_minor,commission_basis_points_snapshot,tax_rule_id,tax_country_snapshot,tax_name_snapshot,tax_rate_basis_points_snapshot,tax_base_minor) VALUES($1::uuid,'event_ticket',$2::uuid,$3::uuid,$4,$5,$6,$7,$8,$7::bigint+$8::bigint,0,NULLIF($9,'')::uuid,NULLIF($10,'')::char(2),NULLIF($11,''),$12,$7) RETURNING id::text`, orderID, item.TicketID, item.CreatorID, item.EventTitle+" — "+item.TicketTitle, item.Quantity, item.PriceMinor, line, lineTax, tax.RuleID, tax.Country, tax.Name, tax.RateBasisPoints).Scan(&orderItemID); err != nil {
			return CheckoutResult{}, err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO commerce.event_ticket_reservations(order_item_id,ticket_id,account_id,quantity,expires_at) VALUES($1::uuid,$2::uuid,$3::uuid,$4,CURRENT_TIMESTAMP+INTERVAL '30 minutes')`, orderItemID, item.TicketID, accountID, item.Quantity); err != nil {
			return CheckoutResult{}, err
		}
	}
	if err := recordOrderMutation(ctx, tx, accountID, orderID, "CommerceEventTicketOrderPrepared", "commerce.event_ticket_order.prepared", map[string]any{"currency": input.Currency, "subtotal_minor": subtotal, "tax_minor": taxTotal, "total_minor": subtotal + taxTotal, "item_count": len(items)}); err != nil {
		return CheckoutResult{}, err
	}
	if subtotal+taxTotal == 0 {
		if err := completeFreeEventTicketOrder(ctx, tx, accountID, orderID, input.Currency); err != nil {
			return CheckoutResult{}, err
		}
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

func ensureCheckoutEventAvailability(ctx context.Context, tx pgx.Tx, accountID string, items []checkoutEventTicket) error {
	eventRequested := map[string]int{}
	eventCaps := map[string]*int{}
	eventLimits := map[string]*int{}
	for _, item := range items {
		eventRequested[item.EventID] += item.Quantity
		eventCaps[item.EventID] = item.EventCapacity
		eventLimits[item.EventID] = item.PurchaseLimit
		var sold, reserved int
		if err := tx.QueryRow(ctx, `SELECT (SELECT count(*)::int FROM community.event_ticket_sales WHERE ticket_id=$1::uuid AND status='active'),(SELECT COALESCE(sum(quantity),0)::int FROM commerce.event_ticket_reservations WHERE ticket_id=$1::uuid AND (status='held' OR status='active' AND expires_at>CURRENT_TIMESTAMP))`, item.TicketID).Scan(&sold, &reserved); err != nil {
			return err
		}
		if item.TicketCapacity != nil && sold+reserved+item.Quantity > *item.TicketCapacity {
			return ErrEventCapacity
		}
	}
	for eventID, requested := range eventRequested {
		var sold, reserved, accountSold int
		if err := tx.QueryRow(ctx, `SELECT
 (SELECT count(*)::int FROM community.event_ticket_sales sale JOIN community.event_tickets ticket ON ticket.id=sale.ticket_id WHERE ticket.event_id=$1::uuid AND sale.status='active'),
 (SELECT COALESCE(sum(reservation.quantity),0)::int FROM commerce.event_ticket_reservations reservation JOIN community.event_tickets ticket ON ticket.id=reservation.ticket_id WHERE ticket.event_id=$1::uuid AND (reservation.status='held' OR reservation.status='active' AND reservation.expires_at>CURRENT_TIMESTAMP)),
 (SELECT count(*)::int FROM community.event_ticket_sales sale JOIN community.event_tickets ticket ON ticket.id=sale.ticket_id WHERE ticket.event_id=$1::uuid AND sale.buyer_id=$2::uuid AND sale.status='active')`, eventID, accountID).Scan(&sold, &reserved, &accountSold); err != nil {
			return err
		}
		if cap := eventCaps[eventID]; cap != nil && sold+reserved+requested > *cap {
			return ErrEventCapacity
		}
		if limit := eventLimits[eventID]; limit != nil && accountSold+requested > *limit {
			return ErrEventPurchaseLimit
		}
	}
	return nil
}

func completeFreeEventTicketOrder(ctx context.Context, tx pgx.Tx, accountID, orderID, currency string) error {
	result, err := tx.Exec(ctx, `UPDATE commerce.orders SET status='paid',paid_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid AND account_id=$2::uuid AND status='pending_payment' AND total_minor=0`, orderID, accountID)
	if err != nil {
		return err
	}
	if result.RowsAffected() != 1 {
		return ErrPaymentState
	}
	if _, err := tx.Exec(ctx, `INSERT INTO commerce.sales(order_id,order_item_id,buyer_account_id,seller_account_id,event_ticket_id,item_kind,payment_method,status,currency,amount_minor,discount_minor,tax_minor,commission_minor,total_minor,seller_net_minor,access_granted,sold_at)
SELECT item.order_id,item.id,$2::uuid,item.seller_account_id,item.event_ticket_id,'event_ticket','complimentary','active',$3,item.subtotal_minor,0,0,0,0,0,true,CURRENT_TIMESTAMP
FROM commerce.order_items item WHERE item.order_id=$1::uuid AND item.item_kind='event_ticket' ON CONFLICT(order_item_id) WHERE order_item_id IS NOT NULL DO NOTHING`, orderID, accountID, currency); err != nil {
		return err
	}
	if err := completeOrderEventTickets(ctx, tx, orderID, accountID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM commerce.cart_items cart USING commerce.order_items item WHERE cart.account_id=$1::uuid AND item.order_id=$2::uuid AND item.item_kind='event_ticket' AND item.event_ticket_id=cart.event_ticket_id`, accountID, orderID); err != nil {
		return err
	}
	return recordOrderMutation(ctx, tx, accountID, orderID, "CommerceEventTicketOrderComplimentaryCompleted", "commerce.event_ticket_order.complimentary_completed", map[string]any{"status": "paid", "provider": "complimentary", "amount_minor": 0, "currency": currency})
}
