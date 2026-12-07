package commerce

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type eventTicketAvailability struct {
	TicketID, EventID, CreatorID                 string
	TicketCapacity, EventCapacity, PurchaseLimit *int
	StartsAt                                     *time.Time
	SalesEndAt                                   *time.Time
}

func (repository *PostgresRepository) AddEventTicket(ctx context.Context, accountID, identifier string, quantity int, requestID, locale string) (CartMutationResult, error) {
	return retryCartMutation(ctx, func() (CartMutationResult, error) {
		return repository.addEventTicket(ctx, accountID, identifier, quantity, requestID, locale)
	})
}

func (repository *PostgresRepository) addEventTicket(ctx context.Context, accountID, identifier string, quantity int, requestID, locale string) (CartMutationResult, error) {
	if quantity < 1 || quantity > 99 {
		return CartMutationResult{}, ErrEventQuantity
	}
	locale = normalizeLocale(locale)
	payload := map[string]any{"event_ticket_identifier": strings.TrimSpace(identifier), "quantity": quantity, "locale": locale}
	tx, replay, err := repository.beginMutation(ctx, "commerce.cart.event_ticket.add", requestID, accountID, payload)
	if err != nil || replay != nil {
		if replay != nil {
			return *replay, nil
		}
		return CartMutationResult{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	availability, err := lockEventTicket(ctx, tx, identifier, accountID)
	if err != nil {
		return CartMutationResult{}, err
	}
	if err := ensureEventTicketAvailability(ctx, tx, availability, accountID, quantity); err != nil {
		return CartMutationResult{}, err
	}

	var itemID string
	var previous int
	err = tx.QueryRow(ctx, `SELECT id::text,quantity FROM commerce.cart_items WHERE account_id=$1::uuid AND event_ticket_id=$2::uuid FOR UPDATE`, accountID, availability.TicketID).Scan(&itemID, &previous)
	created, updated := false, false
	if errors.Is(err, pgx.ErrNoRows) {
		var itemCount int
		if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM commerce.cart_items WHERE account_id=$1::uuid`, accountID).Scan(&itemCount); err != nil {
			return CartMutationResult{}, err
		}
		if itemCount >= 50 {
			return CartMutationResult{}, ErrCartLimit
		}
		if err := tx.QueryRow(ctx, `INSERT INTO commerce.cart_items(account_id,item_kind,event_ticket_id,quantity) VALUES($1::uuid,'event_ticket',$2::uuid,$3) RETURNING id::text`, accountID, availability.TicketID, quantity).Scan(&itemID); err != nil {
			return CartMutationResult{}, err
		}
		created = true
	} else if err != nil {
		return CartMutationResult{}, err
	} else if previous != quantity {
		if _, err := tx.Exec(ctx, `UPDATE commerce.cart_items SET quantity=$3,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid AND account_id=$2::uuid`, itemID, accountID, quantity); err != nil {
			return CartMutationResult{}, err
		}
		updated = true
	}
	if created || updated {
		if err := recordCartMutation(ctx, tx, accountID, itemID, "event_ticket", availability.TicketID, "CommerceCartEventTicketChanged", "commerce.cart.event_ticket_changed", map[string]any{"item_kind": "event_ticket", "event_public_id": availability.EventID, "quantity": quantity, "previous_quantity": previous, "created": created}); err != nil {
			return CartMutationResult{}, err
		}
	}
	cart, err := loadCart(ctx, tx, accountID, locale)
	if err != nil {
		return CartMutationResult{}, err
	}
	result := CartMutationResult{Cart: cart, ItemPublicID: itemID, Created: created, Updated: updated}
	status := 200
	if created {
		status = 201
	}
	if err := completeMutation(ctx, tx, "commerce.cart.event_ticket.add", requestID, status, result); err != nil {
		return CartMutationResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return CartMutationResult{}, err
	}
	return result, nil
}

func (repository *PostgresRepository) updateEventTicketQuantity(ctx context.Context, accountID, itemID string, quantity int, requestID, locale string) (CartMutationResult, error) {
	if quantity < 1 || quantity > 99 {
		return CartMutationResult{}, ErrEventQuantity
	}
	locale = normalizeLocale(locale)
	payload := map[string]any{"item_public_id": strings.TrimSpace(itemID), "quantity": quantity, "locale": locale}
	tx, replay, err := repository.beginMutation(ctx, "commerce.cart.event_ticket.quantity", requestID, accountID, payload)
	if err != nil || replay != nil {
		if replay != nil {
			return *replay, nil
		}
		return CartMutationResult{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	var identifier string
	if err := tx.QueryRow(ctx, `SELECT event_ticket_id::text FROM commerce.cart_items WHERE id=$1::uuid AND account_id=$2::uuid AND item_kind='event_ticket' FOR UPDATE`, itemID, accountID).Scan(&identifier); errors.Is(err, pgx.ErrNoRows) {
		return CartMutationResult{}, ErrNotFound
	} else if err != nil {
		return CartMutationResult{}, err
	}
	availability, err := lockEventTicket(ctx, tx, identifier, accountID)
	if err != nil {
		return CartMutationResult{}, err
	}
	if err := ensureEventTicketAvailability(ctx, tx, availability, accountID, quantity); err != nil {
		return CartMutationResult{}, err
	}
	var previous int
	if err := tx.QueryRow(ctx, `SELECT quantity FROM commerce.cart_items WHERE id=$1::uuid AND account_id=$2::uuid FOR UPDATE`, itemID, accountID).Scan(&previous); err != nil {
		return CartMutationResult{}, err
	}
	updated := previous != quantity
	if updated {
		if _, err := tx.Exec(ctx, `UPDATE commerce.cart_items SET quantity=$3,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid AND account_id=$2::uuid`, itemID, accountID, quantity); err != nil {
			return CartMutationResult{}, err
		}
		if err := recordCartMutation(ctx, tx, accountID, itemID, "event_ticket", availability.TicketID, "CommerceCartEventTicketQuantityChanged", "commerce.cart.event_ticket_quantity_changed", map[string]any{"item_kind": "event_ticket", "event_public_id": availability.EventID, "quantity": quantity, "previous_quantity": previous}); err != nil {
			return CartMutationResult{}, err
		}
	}
	cart, err := loadCart(ctx, tx, accountID, locale)
	if err != nil {
		return CartMutationResult{}, err
	}
	result := CartMutationResult{Cart: cart, ItemPublicID: itemID, Updated: updated}
	if err := completeMutation(ctx, tx, "commerce.cart.event_ticket.quantity", requestID, 200, result); err != nil {
		return CartMutationResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return CartMutationResult{}, err
	}
	return result, nil
}

func lockEventTicket(ctx context.Context, tx pgx.Tx, identifier, accountID string) (eventTicketAvailability, error) {
	var item eventTicketAvailability
	err := tx.QueryRow(ctx, `
SELECT ticket.id::text,event.id::text,event.creator_id::text,ticket.capacity,event.capacity,event.purchase_limit,event.starts_at,event.sales_end_at
FROM community.event_tickets ticket
JOIN community.events event ON event.id=ticket.event_id
JOIN identity.accounts creator ON creator.id=event.creator_id
WHERE (ticket.id::text=$1) AND ticket.enabled AND event.status='published' AND NOT event.is_private AND event.deleted_at IS NULL
  AND creator.status='active' AND creator.deleted_at IS NULL
  AND (NOT creator.banned OR creator.banned_from IS NOT NULL AND creator.banned_from>CURRENT_TIMESTAMP OR creator.banned_until IS NOT NULL AND creator.banned_until<=CURRENT_TIMESTAMP)
  AND NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE
      (block.blocker_id=$2::uuid AND block.blocked_id=event.creator_id)
      OR (block.blocked_id=$2::uuid AND block.blocker_id=event.creator_id))
FOR UPDATE OF ticket,event`, strings.TrimSpace(identifier), accountID).Scan(&item.TicketID, &item.EventID, &item.CreatorID, &item.TicketCapacity, &item.EventCapacity, &item.PurchaseLimit, &item.StartsAt, &item.SalesEndAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return item, ErrNotFound
	}
	if err != nil {
		return item, err
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('commerce.event.ticket:'||$1::text,0))`, item.EventID); err != nil {
		return item, err
	}
	return item, nil
}

func ensureEventTicketAvailability(ctx context.Context, tx pgx.Tx, item eventTicketAvailability, accountID string, requested int) error {
	if item.CreatorID == accountID {
		return ErrEventOwner
	}
	now := time.Now()
	if item.StartsAt == nil || !item.StartsAt.After(now) || item.SalesEndAt != nil && !item.SalesEndAt.After(now) {
		return ErrEventUnavailable
	}
	var ticketSold, eventSold, ticketReserved, eventReserved, accountSold, accountReserved int
	err := tx.QueryRow(ctx, `
SELECT
 (SELECT count(*)::int FROM community.event_ticket_sales sale WHERE sale.ticket_id=$1::uuid AND sale.status='active'),
 (SELECT count(*)::int FROM community.event_ticket_sales sale JOIN community.event_tickets ticket ON ticket.id=sale.ticket_id WHERE ticket.event_id=$2::uuid AND sale.status='active'),
 (SELECT COALESCE(sum(reservation.quantity),0)::int FROM commerce.event_ticket_reservations reservation WHERE reservation.ticket_id=$1::uuid AND reservation.account_id<>$3::uuid AND (reservation.status='held' OR reservation.status='active' AND reservation.expires_at>CURRENT_TIMESTAMP)),
 (SELECT COALESCE(sum(reservation.quantity),0)::int FROM commerce.event_ticket_reservations reservation JOIN community.event_tickets ticket ON ticket.id=reservation.ticket_id WHERE ticket.event_id=$2::uuid AND reservation.account_id<>$3::uuid AND (reservation.status='held' OR reservation.status='active' AND reservation.expires_at>CURRENT_TIMESTAMP)),
 (SELECT count(*)::int FROM community.event_ticket_sales sale JOIN community.event_tickets ticket ON ticket.id=sale.ticket_id WHERE ticket.event_id=$2::uuid AND sale.buyer_id=$3::uuid AND sale.status='active'),
 (SELECT COALESCE(sum(reservation.quantity),0)::int FROM commerce.event_ticket_reservations reservation JOIN community.event_tickets ticket ON ticket.id=reservation.ticket_id WHERE ticket.event_id=$2::uuid AND reservation.account_id=$3::uuid AND (reservation.status='held' OR reservation.status='active' AND reservation.expires_at>CURRENT_TIMESTAMP))`, item.TicketID, item.EventID, accountID).Scan(&ticketSold, &eventSold, &ticketReserved, &eventReserved, &accountSold, &accountReserved)
	if err != nil {
		return err
	}
	if item.TicketCapacity != nil && ticketSold+ticketReserved+requested > *item.TicketCapacity {
		return ErrEventCapacity
	}
	if item.EventCapacity != nil && eventSold+eventReserved+requested > *item.EventCapacity {
		return ErrEventCapacity
	}
	if item.PurchaseLimit != nil && accountSold+accountReserved+requested > *item.PurchaseLimit {
		return ErrEventPurchaseLimit
	}
	return nil
}
