package commerce

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type checkoutMeetingBooking struct {
	CartItemID, BookingID, Title, InstructorID, Currency string
	AmountMinor                                          int64
	StartsAt                                             time.Time
}

func (repository *PostgresRepository) createMeetingBookingOrder(ctx context.Context, accountID, requestID string, input CheckoutInput, locale string) (CheckoutResult, error) {
	input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
	input.TaxCountry = strings.ToUpper(strings.TrimSpace(input.TaxCountry))
	input.CouponCode = ""
	input.ItemKind = "meeting_booking"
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
	if err = cancelSupersededOrders(ctx, tx, accountID); err != nil {
		return CheckoutResult{}, err
	}
	if _, err = tx.Exec(ctx, `UPDATE learning.meeting_bookings SET status='canceled',checkout_expires_at=NULL,updated_at=CURRENT_TIMESTAMP WHERE learner_id=$1::uuid AND status='pending' AND reserved_at IS NULL AND checkout_expires_at<=CURRENT_TIMESTAMP`, accountID); err != nil {
		return CheckoutResult{}, err
	}
	rows, err := tx.Query(ctx, `SELECT cart.id::text,booking.id::text,'Rendez-vous avec '||instructor.display_name,
meeting.creator_id::text,booking.currency,booking.paid_amount_minor,booking.starts_at
FROM commerce.cart_items cart JOIN learning.meeting_bookings booking ON booking.id=cart.meeting_booking_id
JOIN learning.instructor_meeting_times slot ON slot.id=booking.meeting_time_id
JOIN learning.instructor_meetings meeting ON meeting.id=slot.meeting_id
JOIN identity.accounts instructor ON instructor.id=meeting.creator_id
WHERE cart.account_id=$1::uuid AND cart.item_kind='meeting_booking' AND booking.currency=$2
ORDER BY cart.id FOR UPDATE OF cart,booking,meeting`, accountID, input.Currency)
	if err != nil {
		return CheckoutResult{}, err
	}
	items := []checkoutMeetingBooking{}
	for rows.Next() {
		var item checkoutMeetingBooking
		if err = rows.Scan(&item.CartItemID, &item.BookingID, &item.Title, &item.InstructorID, &item.Currency, &item.AmountMinor, &item.StartsAt); err != nil {
			rows.Close()
			return CheckoutResult{}, err
		}
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return CheckoutResult{}, err
	}
	rows.Close()
	if len(items) == 0 {
		var total int
		if err = tx.QueryRow(ctx, `SELECT count(*)::int FROM commerce.cart_items WHERE account_id=$1::uuid`, accountID).Scan(&total); err != nil {
			return CheckoutResult{}, err
		}
		if total == 0 {
			return CheckoutResult{}, ErrCheckoutEmpty
		}
		return CheckoutResult{}, ErrCheckoutCurrency
	}
	tax, err := resolveTaxRule(ctx, tx, taxCountry, "meeting_booking", 0)
	if err != nil {
		return CheckoutResult{}, err
	}
	parts := make([]string, 0, len(items)+2)
	var subtotal, taxTotal int64
	for _, item := range items {
		var valid, blocked bool
		if err = tx.QueryRow(ctx, `SELECT booking.status='pending' AND booking.learner_id=$1::uuid AND booking.reserved_at IS NULL AND booking.checkout_expires_at>CURRENT_TIMESTAMP AND booking.starts_at>CURRENT_TIMESTAMP AND NOT meeting.disabled,
EXISTS(SELECT 1 FROM professional.blocks block WHERE (block.blocker_id=$1::uuid AND block.blocked_id=$3::uuid) OR (block.blocked_id=$1::uuid AND block.blocker_id=$3::uuid))
FROM learning.meeting_bookings booking JOIN learning.instructor_meeting_times slot ON slot.id=booking.meeting_time_id JOIN learning.instructor_meetings meeting ON meeting.id=slot.meeting_id WHERE booking.id=$2::uuid`, accountID, item.BookingID, item.InstructorID).Scan(&valid, &blocked); err != nil {
			return CheckoutResult{}, err
		}
		if !valid || blocked || item.AmountMinor <= 0 {
			return CheckoutResult{}, ErrMeetingBookingUnavailable
		}
		subtotal += item.AmountMinor
		taxTotal += taxAmount(item.AmountMinor, tax.RateBasisPoints)
		parts = append(parts, item.BookingID+":"+fmt.Sprint(item.AmountMinor)+":"+input.Currency)
	}
	parts = append(parts, "kind:meeting_booking", fmt.Sprintf("tax:%s:%s:%d", taxCountry, tax.RuleID, tax.RateBasisPoints))
	sort.Strings(parts)
	digest := sha256.Sum256([]byte(strings.Join(parts, "|")))
	fingerprint := hex.EncodeToString(digest[:])
	var existing string
	err = tx.QueryRow(ctx, `SELECT id::text FROM commerce.orders WHERE account_id=$1::uuid AND status='pending_payment' AND cart_fingerprint=$2 AND expires_at>CURRENT_TIMESTAMP FOR UPDATE`, accountID, fingerprint).Scan(&existing)
	if err == nil {
		order, loadErr := loadOrder(ctx, tx, accountID, existing, locale)
		if loadErr != nil {
			return CheckoutResult{}, loadErr
		}
		result := CheckoutResult{Order: order, Reused: true}
		if err = completeCheckoutMutation(ctx, tx, requestID, 200, result); err != nil {
			return CheckoutResult{}, err
		}
		if err = tx.Commit(ctx); err != nil {
			return CheckoutResult{}, err
		}
		return result, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return CheckoutResult{}, err
	}
	var orderID string
	if err = tx.QueryRow(ctx, `INSERT INTO commerce.orders(account_id,currency,subtotal_minor,tax_minor,total_minor,cart_fingerprint,expires_at,tax_country,tax_evidence_source) VALUES($1::uuid,$2,$3,$4,$3::bigint+$4::bigint,$5,CURRENT_TIMESTAMP+INTERVAL '30 minutes',NULLIF($6,'')::char(2),NULLIF($7,'')) RETURNING id::text`, accountID, input.Currency, subtotal, taxTotal, fingerprint, taxCountry, taxSource).Scan(&orderID); err != nil {
		return CheckoutResult{}, err
	}
	for _, item := range items {
		itemTax := taxAmount(item.AmountMinor, tax.RateBasisPoints)
		if _, err = tx.Exec(ctx, `INSERT INTO commerce.order_items(order_id,item_kind,meeting_booking_id,seller_account_id,title_snapshot,quantity,unit_price_minor,subtotal_minor,tax_minor,total_minor,tax_rule_id,tax_country_snapshot,tax_name_snapshot,tax_rate_basis_points_snapshot,tax_base_minor) VALUES($1::uuid,'meeting_booking',$2::uuid,$3::uuid,$4,1,$5,$5,$6,$5::bigint+$6::bigint,NULLIF($7,'')::uuid,NULLIF($8,'')::char(2),NULLIF($9,''),$10,$5)`, orderID, item.BookingID, item.InstructorID, item.Title, item.AmountMinor, itemTax, tax.RuleID, tax.Country, tax.Name, tax.RateBasisPoints); err != nil {
			return CheckoutResult{}, err
		}
		if _, err = tx.Exec(ctx, `UPDATE learning.meeting_bookings SET checkout_expires_at=CURRENT_TIMESTAMP+INTERVAL '30 minutes',updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, item.BookingID); err != nil {
			return CheckoutResult{}, err
		}
	}
	if err = recordOrderMutation(ctx, tx, accountID, orderID, "CommerceMeetingBookingOrderPrepared", "commerce.order.meeting_booking_prepared", map[string]any{"currency": input.Currency, "subtotal_minor": subtotal, "tax_minor": taxTotal, "total_minor": subtotal + taxTotal, "item_count": len(items)}); err != nil {
		return CheckoutResult{}, err
	}
	order, err := loadOrder(ctx, tx, accountID, orderID, locale)
	if err != nil {
		return CheckoutResult{}, err
	}
	result := CheckoutResult{Order: order}
	if err = completeCheckoutMutation(ctx, tx, requestID, 201, result); err != nil {
		return CheckoutResult{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return CheckoutResult{}, err
	}
	return result, nil
}
