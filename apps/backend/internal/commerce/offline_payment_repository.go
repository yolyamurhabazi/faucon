package commerce

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	platformdatabase "lms.local/platform/internal/platform/database"
)

func (repository *PostgresRepository) ListOfflinePaymentAccounts(ctx context.Context, locale string) ([]OfflinePaymentAccount, error) {
	rows, err := repository.pool.Query(ctx, offlineAccountSelect+` ORDER BY account.created_at DESC,account.id DESC`, normalizeLocale(locale))
	if err != nil {
		return nil, fmt.Errorf("list offline payment accounts: %w", err)
	}
	defer rows.Close()
	items := []OfflinePaymentAccount{}
	for rows.Next() {
		item, err := scanOfflinePaymentAccount(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (repository *PostgresRepository) CreateOfflinePaymentAccount(ctx context.Context, actorID, requestID string, input OfflinePaymentAccountCreate) (OfflinePaymentAccount, error) {
	return offlineMutation(ctx, repository.pool, "commerce.offline.account.create", actorID, requestID, input, func(tx pgx.Tx) (OfflinePaymentAccount, error) {
		accountID := uuid.NewString()
		details, err := json.Marshal(input.AccountDetails)
		if err != nil {
			return OfflinePaymentAccount{}, err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO commerce.offline_payment_accounts(id,logo_path,currency,account_details,status,created_by) VALUES($1::uuid,NULLIF($2,''),NULLIF($3,''),$4::jsonb,'active',$5::uuid)`, accountID, input.Logo, input.Currency, details, actorID); err != nil {
			return OfflinePaymentAccount{}, err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO commerce.offline_payment_account_translations(account_id,locale,title,instructions) VALUES($1::uuid,$2,$3,NULLIF($4,''))`, accountID, normalizeLocale(input.Locale), input.Title, input.Instructions); err != nil {
			return OfflinePaymentAccount{}, err
		}
		if err := recordOfflineMutation(ctx, tx, actorID, "offline_payment_account", accountID, "commerce.offline.account.created", "CommerceOfflinePaymentAccountCreated", map[string]any{"currency": input.Currency, "status": "active"}); err != nil {
			return OfflinePaymentAccount{}, err
		}
		return loadOfflinePaymentAccount(ctx, tx, accountID, input.Locale)
	})
}

func (repository *PostgresRepository) SubmitOfflinePayment(ctx context.Context, actorID, identifier, requestID string, input OfflinePaymentSubmit, locale string) (Order, error) {
	result, err := offlineMutation(ctx, repository.pool, "commerce.offline.payment.submit", actorID, requestID, input, func(tx pgx.Tx) (Order, error) {
		var orderID, currency, status string
		var totalMinor int64
		var expiresAt time.Time
		err := tx.QueryRow(ctx, `SELECT id::text,currency,status,total_minor,expires_at FROM commerce.orders WHERE account_id=$1::uuid AND (id::text=$2 OR reference=$2) FOR UPDATE`, actorID, identifier).Scan(&orderID, &currency, &status, &totalMinor, &expiresAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return Order{}, ErrNotFound
		}
		if err != nil {
			return Order{}, err
		}
		if status != "pending_payment" || !expiresAt.After(time.Now()) {
			return Order{}, ErrPaymentState
		}
		var containsProduct bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commerce.order_items WHERE order_id=$1::uuid AND item_kind='product')`, orderID).Scan(&containsProduct); err != nil {
			return Order{}, err
		}
		if containsProduct {
			if err := holdProductInventoryForPayment(ctx, tx, orderID, actorID); err != nil {
				return Order{}, err
			}
		}
		var containsEventTickets bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commerce.order_items WHERE order_id=$1::uuid AND item_kind='event_ticket')`, orderID).Scan(&containsEventTickets); err != nil {
			return Order{}, err
		}
		if containsEventTickets {
			if err := holdEventTicketReservationsForPayment(ctx, tx, orderID, actorID); err != nil {
				return Order{}, err
			}
		}
		var paymentAccountExists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commerce.offline_payment_accounts WHERE id=$1::uuid AND status='active' AND (currency IS NULL OR currency=$2))`, input.PaymentAccountID, currency).Scan(&paymentAccountExists); err != nil {
			return Order{}, err
		}
		if !paymentAccountExists {
			return Order{}, ErrPaymentUnavailable
		}
		var duplicate bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commerce.offline_payment_requests WHERE offline_account_id=$1::uuid AND lower(reference_number)=lower($2))`, input.PaymentAccountID, input.ReferenceNumber).Scan(&duplicate); err != nil {
			return Order{}, err
		}
		if duplicate {
			return Order{}, ErrPaymentReference
		}
		attemptID, paymentID := uuid.NewString(), uuid.NewString()
		if _, err := tx.Exec(ctx, `INSERT INTO commerce.payment_attempts(id,order_id,provider,status,amount_minor,currency,idempotency_key,safe_metadata) VALUES($1::uuid,$2::uuid,'offline','created',$3,$4,$5::uuid,jsonb_build_object('offline_account_id',$6::text))`, attemptID, orderID, totalMinor, currency, requestID, input.PaymentAccountID); err != nil {
			return Order{}, err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO commerce.offline_payment_requests(id,order_id,payment_attempt_id,offline_account_id,payer_account_id,reference_number,paid_at,attachment_path,status) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5::uuid,$6,$7::timestamptz,NULLIF($8,''),'submitted')`, paymentID, orderID, attemptID, input.PaymentAccountID, actorID, input.ReferenceNumber, input.PaidAt, input.AttachmentPath); err != nil {
			return Order{}, err
		}
		if _, err := tx.Exec(ctx, `UPDATE commerce.orders SET status='processing',updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, orderID); err != nil {
			return Order{}, err
		}
		if _, err := tx.Exec(ctx, `UPDATE learning.meeting_bookings booking SET checkout_expires_at=CURRENT_TIMESTAMP+INTERVAL '72 hours',updated_at=CURRENT_TIMESTAMP FROM commerce.order_items item WHERE item.order_id=$1::uuid AND item.item_kind='meeting_booking' AND item.meeting_booking_id=booking.id AND booking.learner_id=$2::uuid AND booking.reserved_at IS NULL`, orderID, actorID); err != nil {
			return Order{}, err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM commerce.cart_items cart USING commerce.order_items item WHERE cart.account_id=$1::uuid AND item.order_id=$2::uuid AND ((item.item_kind='course' AND item.course_id=cart.course_id) OR (item.item_kind='product' AND item.product_id=cart.product_id) OR (item.item_kind='bundle' AND item.bundle_id=cart.bundle_id) OR (item.item_kind='event_ticket' AND item.event_ticket_id=cart.event_ticket_id) OR (item.item_kind='meeting_package' AND item.meeting_package_id=cart.meeting_package_id) OR (item.item_kind='meeting_booking' AND item.meeting_booking_id=cart.meeting_booking_id))`, actorID, orderID); err != nil {
			return Order{}, err
		}
		if err := recordOfflineMutation(ctx, tx, actorID, "offline_payment_request", paymentID, "commerce.offline.payment.submitted", "CommerceOfflinePaymentSubmitted", map[string]any{"order_public_id": orderID, "status": "submitted", "amount_minor": totalMinor, "currency": currency}); err != nil {
			return Order{}, err
		}
		if err := recordOrderMutation(ctx, tx, actorID, orderID, "CommerceOrderPaymentProcessing", "commerce.order.payment_processing", map[string]any{"status": "processing", "provider": "offline"}); err != nil {
			return Order{}, err
		}
		return loadOrder(ctx, tx, actorID, orderID, locale)
	})
	if isConstraint(err, "commerce_offline_requests_account_reference_idx") {
		return Order{}, ErrPaymentReference
	}
	return result, err
}

func (repository *PostgresRepository) ListOfflinePayments(ctx context.Context, query OfflinePaymentQuery) (OfflinePaymentPage, error) {
	query.Locale = normalizeLocale(query.Locale)
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PerPage < 1 || query.PerPage > 100 {
		query.PerPage = 20
	}
	filter := ` WHERE ($1='' OR request.status=$1) AND ($2='' OR order_value.reference ILIKE '%'||$2||'%' OR payer.display_name ILIKE '%'||$2||'%' OR request.reference_number ILIKE '%'||$2||'%')`
	var total int
	if err := repository.pool.QueryRow(ctx, `SELECT count(*) FROM commerce.offline_payment_requests request JOIN commerce.orders order_value ON order_value.id=request.order_id JOIN identity.accounts payer ON payer.id=request.payer_account_id`+filter, query.Status, query.Search).Scan(&total); err != nil {
		return OfflinePaymentPage{}, err
	}
	localizedFilter := ` WHERE ($2='' OR request.status=$2) AND ($3='' OR order_value.reference ILIKE '%'||$3||'%' OR payer.display_name ILIKE '%'||$3||'%' OR request.reference_number ILIKE '%'||$3||'%')`
	rows, err := repository.pool.Query(ctx, offlinePaymentSelect+localizedFilter+` ORDER BY request.created_at DESC,request.id DESC LIMIT $4 OFFSET $5`, query.Locale, query.Status, query.Search, query.PerPage, (query.Page-1)*query.PerPage)
	if err != nil {
		return OfflinePaymentPage{}, err
	}
	defer rows.Close()
	items := []OfflinePaymentRequest{}
	for rows.Next() {
		item, err := scanOfflinePaymentRequest(rows)
		if err != nil {
			return OfflinePaymentPage{}, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return OfflinePaymentPage{}, err
	}
	pages := (total + query.PerPage - 1) / query.PerPage
	if pages < 1 {
		pages = 1
	}
	return OfflinePaymentPage{Items: items, Page: query.Page, Pages: pages, Total: total}, nil
}

func (repository *PostgresRepository) ReviewOfflinePayment(ctx context.Context, actorID, paymentID, requestID string, input OfflinePaymentReview) (OfflinePaymentRequest, error) {
	return offlineMutation(ctx, repository.pool, "commerce.offline.payment.review", actorID, requestID, map[string]string{"payment_public_id": paymentID, "decision": input.Decision, "reason": input.Reason}, func(tx pgx.Tx) (OfflinePaymentRequest, error) {
		var orderID, attemptID, payerID, currentStatus string
		err := tx.QueryRow(ctx, `SELECT order_id::text,payment_attempt_id::text,payer_account_id::text,status FROM commerce.offline_payment_requests WHERE id=$1::uuid FOR UPDATE`, paymentID).Scan(&orderID, &attemptID, &payerID, &currentStatus)
		if errors.Is(err, pgx.ErrNoRows) {
			return OfflinePaymentRequest{}, ErrNotFound
		}
		if err != nil {
			return OfflinePaymentRequest{}, err
		}
		if currentStatus != "submitted" {
			return OfflinePaymentRequest{}, ErrPaymentState
		}
		status := "approved"
		if input.Decision == "reject" {
			status = "rejected"
		}
		requestResult, err := tx.Exec(ctx, `UPDATE commerce.offline_payment_requests SET status=$2::varchar,rejection_reason=CASE WHEN $2::text='rejected' THEN NULLIF($3::text,'') ELSE NULL END,reviewed_by=$4::uuid,reviewed_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid AND status='submitted'`, paymentID, status, input.Reason, actorID)
		if err != nil {
			return OfflinePaymentRequest{}, err
		}
		if requestResult.RowsAffected() != 1 {
			return OfflinePaymentRequest{}, ErrPaymentState
		}
		if status == "approved" {
			attemptResult, err := tx.Exec(ctx, `UPDATE commerce.payment_attempts SET status='captured',authorized_at=CURRENT_TIMESTAMP,captured_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid AND status='created'`, attemptID)
			if err != nil {
				return OfflinePaymentRequest{}, err
			}
			if attemptResult.RowsAffected() != 1 {
				return OfflinePaymentRequest{}, ErrPaymentState
			}
			result, err := tx.Exec(ctx, `UPDATE commerce.orders SET status='paid',paid_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid AND status='processing'`, orderID)
			if err != nil {
				return OfflinePaymentRequest{}, err
			}
			if result.RowsAffected() != 1 {
				return OfflinePaymentRequest{}, ErrPaymentState
			}
			if _, err := tx.Exec(ctx, `UPDATE commerce.discount_redemptions SET status='captured',captured_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP WHERE order_id=$1::uuid AND status='reserved'`, orderID); err != nil {
				return OfflinePaymentRequest{}, err
			}
			posting, err := postCapturedOrder(ctx, tx, orderID, attemptID, actorID, requestID)
			if err != nil {
				return OfflinePaymentRequest{}, err
			}
			if posting.SaleCount < 1 || posting.DebitMinor != posting.CreditMinor {
				return OfflinePaymentRequest{}, ErrPaymentState
			}
			if err := grantOrderLearningAccess(ctx, tx, orderID, payerID); err != nil {
				return OfflinePaymentRequest{}, err
			}
		} else {
			attemptResult, err := tx.Exec(ctx, `UPDATE commerce.payment_attempts SET status='failed',failed_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid AND status='created'`, attemptID)
			if err != nil {
				return OfflinePaymentRequest{}, err
			}
			if attemptResult.RowsAffected() != 1 {
				return OfflinePaymentRequest{}, ErrPaymentState
			}
			orderResult, err := tx.Exec(ctx, `UPDATE commerce.orders SET status='failed',updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid AND status='processing'`, orderID)
			if err != nil {
				return OfflinePaymentRequest{}, err
			}
			if orderResult.RowsAffected() != 1 {
				return OfflinePaymentRequest{}, ErrPaymentState
			}
			if _, err := tx.Exec(ctx, `UPDATE commerce.discount_redemptions SET status='released',released_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP WHERE order_id=$1::uuid AND status='reserved'`, orderID); err != nil {
				return OfflinePaymentRequest{}, err
			}
			if _, err := tx.Exec(ctx, `UPDATE commerce.inventory_reservations SET status='released',released_at=CURRENT_TIMESTAMP,expires_at=NULL,updated_at=CURRENT_TIMESTAMP WHERE order_item_id IN (SELECT id FROM commerce.order_items WHERE order_id=$1::uuid) AND status IN ('active','held')`, orderID); err != nil {
				return OfflinePaymentRequest{}, err
			}
			if _, err := tx.Exec(ctx, `UPDATE commerce.event_ticket_reservations SET status='released',released_at=CURRENT_TIMESTAMP,expires_at=NULL,updated_at=CURRENT_TIMESTAMP WHERE order_item_id IN (SELECT id FROM commerce.order_items WHERE order_id=$1::uuid) AND status IN ('active','held')`, orderID); err != nil {
				return OfflinePaymentRequest{}, err
			}
			if _, err := tx.Exec(ctx, `UPDATE learning.meeting_bookings booking SET status='canceled',checkout_expires_at=NULL,locked_at=NULL,updated_at=CURRENT_TIMESTAMP
FROM commerce.order_items item WHERE item.order_id=$1::uuid AND item.item_kind='meeting_booking' AND item.meeting_booking_id=booking.id
  AND booking.reserved_at IS NULL AND booking.status='pending'`, orderID); err != nil {
				return OfflinePaymentRequest{}, err
			}
		}
		if err := recordOfflineMutation(ctx, tx, actorID, "offline_payment_request", paymentID, "commerce.offline.payment."+status, "CommerceOfflinePaymentReviewed", map[string]any{"order_public_id": orderID, "status": status}); err != nil {
			return OfflinePaymentRequest{}, err
		}
		orderStatus := "paid"
		if status == "rejected" {
			orderStatus = "failed"
		}
		if err := recordOrderMutation(ctx, tx, actorID, orderID, "CommerceOrderPaymentReviewed", "commerce.order.payment_reviewed", map[string]any{"status": orderStatus, "provider": "offline"}); err != nil {
			return OfflinePaymentRequest{}, err
		}
		return loadOfflinePaymentRequest(ctx, tx, paymentID, "fr")
	})
}

func (repository *PostgresRepository) RefundOfflinePayment(ctx context.Context, actorID, paymentID, requestID string, input OfflineRefundCreate) (Refund, error) {
	result, err := offlineMutation(ctx, repository.pool, "commerce.offline.payment.refund", actorID, requestID, input, func(tx pgx.Tx) (Refund, error) {
		var orderID, attemptID, payerID, paymentStatus, orderStatus, attemptStatus, currency, originalTransactionID string
		var amountMinor int64
		err := tx.QueryRow(ctx, `
SELECT request.order_id::text,request.payment_attempt_id::text,request.payer_account_id::text,request.status,
       order_value.status,attempt.status,order_value.total_minor,order_value.currency,transaction_value.id::text
FROM commerce.offline_payment_requests request
JOIN commerce.orders order_value ON order_value.id=request.order_id
JOIN commerce.payment_attempts attempt ON attempt.id=request.payment_attempt_id
JOIN commerce.ledger_transactions transaction_value ON transaction_value.source_type='commerce_order' AND transaction_value.source_id=order_value.id AND transaction_value.event_type='payment_captured'
WHERE request.id=$1::uuid
FOR UPDATE OF request,order_value,attempt,transaction_value`, paymentID).Scan(&orderID, &attemptID, &payerID, &paymentStatus, &orderStatus, &attemptStatus, &amountMinor, &currency, &originalTransactionID)
		if errors.Is(err, pgx.ErrNoRows) {
			return Refund{}, ErrNotFound
		}
		if err != nil {
			return Refund{}, err
		}
		if paymentStatus != "approved" || orderStatus != "paid" || attemptStatus != "captured" || amountMinor <= 0 {
			return Refund{}, ErrPaymentState
		}
		var duplicate bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commerce.refunds WHERE method='offline' AND lower(external_reference)=lower($1))`, input.ReferenceNumber).Scan(&duplicate); err != nil {
			return Refund{}, err
		}
		if duplicate {
			return Refund{}, ErrRefundReference
		}
		refundID := uuid.NewString()
		posting, err := reversePostedTransaction(ctx, tx, originalTransactionID, "commerce_refund", refundID, "refund_completed", actorID, requestID, map[string]any{"order_public_id": orderID, "method": "offline"})
		if err != nil {
			return Refund{}, err
		}
		if posting.DebitMinor != amountMinor || posting.CreditMinor != amountMinor {
			return Refund{}, ErrPaymentState
		}
		if _, err := tx.Exec(ctx, `INSERT INTO commerce.refunds(id,order_id,payment_attempt_id,original_transaction_id,reversal_transaction_id,created_by,method,external_reference,reason,amount_minor,currency,status,refunded_at) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5::uuid,$6::uuid,'offline',$7,$8,$9,$10,'completed',$11::timestamptz)`, refundID, orderID, attemptID, originalTransactionID, posting.TransactionID, actorID, input.ReferenceNumber, input.Reason, amountMinor, currency, input.RefundedAt); err != nil {
			return Refund{}, err
		}
		if _, err := issueTaxReceipt(ctx, tx, orderID); err != nil {
			return Refund{}, err
		}
		refundedAt, err := time.Parse(time.RFC3339, input.RefundedAt)
		if err != nil {
			return Refund{}, err
		}
		if _, err := issueTaxCreditNote(ctx, tx, orderID, refundID, refundedAt); err != nil {
			return Refund{}, err
		}
		requestResult, err := tx.Exec(ctx, `UPDATE commerce.offline_payment_requests SET status='refunded',updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid AND status='approved'`, paymentID)
		if err != nil || requestResult.RowsAffected() != 1 {
			if err != nil {
				return Refund{}, err
			}
			return Refund{}, ErrPaymentState
		}
		attemptResult, err := tx.Exec(ctx, `UPDATE commerce.payment_attempts SET status='refunded',updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid AND status='captured'`, attemptID)
		if err != nil || attemptResult.RowsAffected() != 1 {
			if err != nil {
				return Refund{}, err
			}
			return Refund{}, ErrPaymentState
		}
		orderResult, err := tx.Exec(ctx, `UPDATE commerce.orders SET status='refunded',refunded_at=$2::timestamptz,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid AND status='paid'`, orderID, input.RefundedAt)
		if err != nil || orderResult.RowsAffected() != 1 {
			if err != nil {
				return Refund{}, err
			}
			return Refund{}, ErrPaymentState
		}
		if _, err := tx.Exec(ctx, `UPDATE commerce.sales SET status='refunded',refunded_at=$2::timestamptz WHERE order_id=$1::uuid AND status='active'`, orderID, input.RefundedAt); err != nil {
			return Refund{}, err
		}
		if err := refundProductFulfillments(ctx, tx, orderID, payerID, actorID, input.RefundedAt, input.RestockProducts); err != nil {
			return Refund{}, err
		}
		if err := refundEventTickets(ctx, tx, orderID, payerID, input.RefundedAt); err != nil {
			return Refund{}, err
		}
		if _, err := tx.Exec(ctx, `WITH revoked AS (
  UPDATE learning.meeting_package_sales package_sale
  SET expires_at=$3::timestamptz,updated_at=CURRENT_TIMESTAMP
  FROM commerce.sales sale
  WHERE sale.order_id=$1::uuid AND sale.item_kind='meeting_package' AND sale.meeting_package_id=package_sale.meeting_package_id
    AND package_sale.sale_id=sale.id AND package_sale.learner_id=$2::uuid AND package_sale.expires_at>$3::timestamptz
  RETURNING package_sale.id
)
UPDATE learning.meeting_package_sessions session SET status='canceled',updated_at=CURRENT_TIMESTAMP
WHERE session.meeting_package_sale_id IN (SELECT id FROM revoked) AND session.status<>'finished'`, orderID, payerID, input.RefundedAt); err != nil {
			return Refund{}, err
		}
		if _, err := tx.Exec(ctx, `WITH canceled AS (
  UPDATE learning.meeting_bookings booking SET status='canceled',checkout_expires_at=NULL,locked_at=NULL,updated_at=CURRENT_TIMESTAMP
  FROM commerce.order_items item WHERE item.order_id=$1::uuid AND item.item_kind='meeting_booking'
    AND item.meeting_booking_id=booking.id AND booking.learner_id=$2::uuid AND booking.status IN ('pending','open')
  RETURNING booking.id
)
INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata)
SELECT 'meeting_booking',id::text,'MeetingBookingRefunded',jsonb_build_object('booking_public_id',id::text,'order_public_id',$1::text),'{"contains_private_data":false}'::jsonb FROM canceled`, orderID, payerID); err != nil {
			return Refund{}, err
		}
		if _, err := tx.Exec(ctx, `UPDATE commerce.discount_redemptions SET status='refunded',refunded_at=$2::timestamptz,updated_at=CURRENT_TIMESTAMP WHERE order_id=$1::uuid AND status='captured'`, orderID, input.RefundedAt); err != nil {
			return Refund{}, err
		}
		if _, err := tx.Exec(ctx, `WITH revoked AS (
  UPDATE learning.enrollments enrollment SET status='revoked',revoked_at=$3::timestamptz,revoked_by=$4::uuid,revocation_reason='Order refunded',status_changed_at=$3::timestamptz,updated_at=CURRENT_TIMESTAMP
  FROM commerce.order_items item WHERE item.order_id=$1::uuid AND enrollment.account_id=$2::uuid AND enrollment.course_id=item.course_id AND enrollment.source_kind='purchase' AND enrollment.status IN ('active','completed')
  RETURNING enrollment.course_id
), totals AS (SELECT course_id,count(*)::bigint AS amount FROM revoked GROUP BY course_id)
UPDATE learning.courses course SET sales_count=GREATEST(0,course.sales_count-totals.amount),updated_at=CURRENT_TIMESTAMP FROM totals WHERE course.id=totals.course_id`, orderID, payerID, input.RefundedAt, actorID); err != nil {
			return Refund{}, err
		}
		if _, err := tx.Exec(ctx, `WITH revoked AS (
  UPDATE learning.enrollments enrollment SET status='revoked',revoked_at=$3::timestamptz,revoked_by=$4::uuid,revocation_reason='Bundle order refunded',status_changed_at=$3::timestamptz,updated_at=CURRENT_TIMESTAMP
  FROM commerce.order_items item
  WHERE item.order_id=$1::uuid AND item.item_kind='bundle' AND enrollment.account_id=$2::uuid
    AND enrollment.source_kind='bundle' AND enrollment.source_order_item_id=item.id
    AND enrollment.status IN ('active','completed')
  RETURNING enrollment.course_id
), totals AS (SELECT course_id,count(*)::bigint AS amount FROM revoked GROUP BY course_id)
UPDATE learning.courses course SET sales_count=GREATEST(0,course.sales_count-totals.amount),updated_at=CURRENT_TIMESTAMP FROM totals WHERE course.id=totals.course_id`, orderID, payerID, input.RefundedAt, actorID); err != nil {
			return Refund{}, err
		}
		if err := recordOfflineMutation(ctx, tx, actorID, "commerce_refund", refundID, "commerce.offline.payment.refunded", "CommerceOfflinePaymentRefunded", map[string]any{"order_public_id": orderID, "payment_public_id": paymentID, "status": "completed", "amount_minor": amountMinor, "currency": currency}); err != nil {
			return Refund{}, err
		}
		if err := recordOrderMutation(ctx, tx, actorID, orderID, "CommerceOrderRefunded", "commerce.order.refunded", map[string]any{"status": "refunded", "provider": "offline", "amount_minor": amountMinor, "currency": currency}); err != nil {
			return Refund{}, err
		}
		return loadRefund(ctx, tx, refundID)
	})
	if isConstraint(err, "commerce_refunds_method_reference_idx") {
		return Refund{}, ErrRefundReference
	}
	return result, err
}

func holdProductInventoryForPayment(ctx context.Context, tx pgx.Tx, orderID, buyerID string) error {
	var physicalCount, addressCount int
	if err := tx.QueryRow(ctx, `SELECT count(*) FILTER(WHERE item.product_type_snapshot='physical')::int,(SELECT count(*)::int FROM commerce.order_shipping_addresses address WHERE address.order_id=$1::uuid AND address.account_id=$2::uuid) FROM commerce.order_items item WHERE item.order_id=$1::uuid AND item.item_kind='product'`, orderID, buyerID).Scan(&physicalCount, &addressCount); err != nil {
		return err
	}
	if physicalCount > 0 && addressCount != 1 {
		return ErrShippingAddress
	}
	rows, err := tx.Query(ctx, `SELECT item.id::text,item.product_id::text,item.product_type_snapshot,item.quantity,product.unlimited_inventory FROM commerce.order_items item JOIN commerce.products product ON product.id=item.product_id WHERE item.order_id=$1::uuid AND item.item_kind='product' ORDER BY product.id,item.id FOR UPDATE OF item,product`, orderID)
	if err != nil {
		return err
	}
	type paymentProduct struct {
		itemID, productID, productType string
		quantity                       int
		unlimited                      bool
	}
	items := []paymentProduct{}
	for rows.Next() {
		var item paymentProduct
		if err := rows.Scan(&item.itemID, &item.productID, &item.productType, &item.quantity, &item.unlimited); err != nil {
			rows.Close()
			return err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if len(items) == 0 {
		return nil
	}
	for _, item := range items {
		if item.productType == "virtual" {
			if err := ensureVirtualProductNotOwned(ctx, tx, buyerID, item.productID); err != nil {
				return err
			}
		}
		if item.unlimited {
			continue
		}
		result, err := tx.Exec(ctx, `UPDATE commerce.inventory_reservations SET status='held',expires_at=NULL,updated_at=CURRENT_TIMESTAMP WHERE order_item_id=$1::uuid AND product_id=$2::uuid AND account_id=$3::uuid AND quantity=$4 AND status='active' AND expires_at>CURRENT_TIMESTAMP`, item.itemID, item.productID, buyerID, item.quantity)
		if err != nil {
			return err
		}
		if result.RowsAffected() != 1 {
			return ErrProductInventory
		}
	}
	return nil
}

func holdEventTicketReservationsForPayment(ctx context.Context, tx pgx.Tx, orderID, buyerID string) error {
	rows, err := tx.Query(ctx, `SELECT reservation.id::text,reservation.ticket_id::text,reservation.quantity
FROM commerce.event_ticket_reservations reservation
JOIN commerce.order_items item ON item.id=reservation.order_item_id
WHERE item.order_id=$1::uuid AND reservation.account_id=$2::uuid
ORDER BY reservation.ticket_id,reservation.id FOR UPDATE OF reservation`, orderID, buyerID)
	if err != nil {
		return err
	}
	type reservation struct {
		id, ticketID string
		quantity     int
	}
	items := []reservation{}
	for rows.Next() {
		var item reservation
		if err := rows.Scan(&item.id, &item.ticketID, &item.quantity); err != nil {
			rows.Close()
			return err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, item := range items {
		result, err := tx.Exec(ctx, `UPDATE commerce.event_ticket_reservations SET status='held',held_at=CURRENT_TIMESTAMP,expires_at=NULL,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid AND ticket_id=$2::uuid AND account_id=$3::uuid AND quantity=$4 AND status='active' AND expires_at>CURRENT_TIMESTAMP`, item.id, item.ticketID, buyerID, item.quantity)
		if err != nil {
			return err
		}
		if result.RowsAffected() != 1 {
			return ErrEventCapacity
		}
	}
	return nil
}

func refundEventTickets(ctx context.Context, tx pgx.Tx, orderID, buyerID, refundedAt string) error {
	locked, err := tx.Query(ctx, `SELECT ticket_sale.id FROM community.event_ticket_sales ticket_sale JOIN commerce.order_items item ON item.id=ticket_sale.order_item_id WHERE item.order_id=$1::uuid AND ticket_sale.buyer_id=$2::uuid AND ticket_sale.status='active' ORDER BY ticket_sale.id FOR UPDATE OF ticket_sale`, orderID, buyerID)
	if err != nil {
		return err
	}
	for locked.Next() {
	}
	if err := locked.Err(); err != nil {
		locked.Close()
		return err
	}
	locked.Close()
	rows, err := tx.Query(ctx, `SELECT ticket.event_id::text,count(*)::int
FROM community.event_ticket_sales ticket_sale
JOIN community.event_tickets ticket ON ticket.id=ticket_sale.ticket_id
JOIN commerce.order_items item ON item.id=ticket_sale.order_item_id
WHERE item.order_id=$1::uuid AND ticket_sale.buyer_id=$2::uuid AND ticket_sale.status='active'
GROUP BY ticket.event_id ORDER BY ticket.event_id`, orderID, buyerID)
	if err != nil {
		return err
	}
	type count struct {
		eventID  string
		quantity int
	}
	counts := []count{}
	for rows.Next() {
		var item count
		if err := rows.Scan(&item.eventID, &item.quantity); err != nil {
			rows.Close()
			return err
		}
		counts = append(counts, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if _, err := tx.Exec(ctx, `UPDATE community.event_ticket_sales ticket_sale SET status='refunded',refunded_at=$3::timestamptz
FROM commerce.order_items item WHERE item.id=ticket_sale.order_item_id AND item.order_id=$1::uuid AND ticket_sale.buyer_id=$2::uuid AND ticket_sale.status='active'`, orderID, buyerID, refundedAt); err != nil {
		return err
	}
	for _, item := range counts {
		result, err := tx.Exec(ctx, `UPDATE community.events SET sales_count=GREATEST(0,sales_count-$2),updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, item.eventID, item.quantity)
		if err != nil {
			return err
		}
		if result.RowsAffected() != 1 {
			return ErrPaymentState
		}
	}
	return nil
}

func refundProductFulfillments(ctx context.Context, tx pgx.Tx, orderID, buyerID, actorID, refundedAt string, restockPhysical bool) error {
	rows, err := tx.Query(ctx, `SELECT fulfillment.id::text,fulfillment.product_id::text,fulfillment.fulfillment_kind,fulfillment.quantity,fulfillment.order_item_id::text FROM commerce.order_fulfillments fulfillment JOIN commerce.order_items item ON item.id=fulfillment.order_item_id WHERE item.order_id=$1::uuid AND fulfillment.buyer_account_id=$2::uuid AND fulfillment.status NOT IN ('refunded','cancelled') ORDER BY fulfillment.product_id,fulfillment.id FOR UPDATE OF fulfillment`, orderID, buyerID)
	if err != nil {
		return err
	}
	type refundProduct struct {
		fulfillmentID, productID, kind, orderItemID string
		quantity                                    int
	}
	items := []refundProduct{}
	for rows.Next() {
		var item refundProduct
		if err := rows.Scan(&item.fulfillmentID, &item.productID, &item.kind, &item.quantity, &item.orderItemID); err != nil {
			rows.Close()
			return err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, item := range items {
		restock := item.kind == "virtual" || restockPhysical
		if restock {
			result, err := tx.Exec(ctx, `UPDATE commerce.products SET sold_quantity=sold_quantity-$2,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid AND sold_quantity>=$2`, item.productID, item.quantity)
			if err != nil {
				return err
			}
			if result.RowsAffected() != 1 {
				return ErrPaymentState
			}
		}
		if item.kind == "virtual" {
			result, err := tx.Exec(ctx, `UPDATE commerce.product_entitlements SET status='revoked',revoked_at=$2::timestamptz,revoked_by=$3::uuid,updated_at=CURRENT_TIMESTAMP WHERE order_item_id=$1::uuid AND account_id=$4::uuid AND status='active'`, item.orderItemID, refundedAt, actorID, buyerID)
			if err != nil {
				return err
			}
			if result.RowsAffected() != 1 {
				return ErrPaymentState
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE commerce.order_fulfillments SET status='refunded',restocked=$2,refunded_at=$3::timestamptz,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, item.fulfillmentID, restock, refundedAt); err != nil {
			return err
		}
	}
	return nil
}

func loadRefund(ctx context.Context, queryer interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, id string) (Refund, error) {
	var item Refund
	var refundedAt time.Time
	err := queryer.QueryRow(ctx, `
SELECT refund.id::text,refund.order_id::text,order_value.reference,request.id::text,refund.external_reference,refund.reason,
       refund.amount_minor,refund.currency,refund.status,refund.refunded_at,refund.reversal_transaction_id::text,refund.original_transaction_id::text
FROM commerce.refunds refund
JOIN commerce.orders order_value ON order_value.id=refund.order_id
JOIN commerce.offline_payment_requests request ON request.payment_attempt_id=refund.payment_attempt_id
WHERE refund.id=$1::uuid`, id).Scan(&item.PublicID, &item.OrderID, &item.OrderReference, &item.PaymentID, &item.ReferenceNumber, &item.Reason, &item.AmountMinor, &item.Currency, &item.Status, &refundedAt, &item.TransactionID, &item.OriginalLedgerID)
	if err != nil {
		return Refund{}, err
	}
	item.RefundedAt = refundedAt.UTC().Format(time.RFC3339Nano)
	return item, nil
}

const offlineAccountSelect = `
SELECT account.id::text,COALESCE(translation.title,'Offline payment'),COALESCE(translation.instructions,''),COALESCE(account.logo_path,''),COALESCE(account.currency,''),account.account_details,account.status
FROM commerce.offline_payment_accounts account
LEFT JOIN LATERAL (SELECT value.title,value.instructions FROM commerce.offline_payment_account_translations value WHERE value.account_id=account.id ORDER BY (value.locale=$1) DESC,(value.locale='en') DESC,value.locale,value.id LIMIT 1) translation ON true`

func loadOfflinePaymentAccount(ctx context.Context, queryer interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, id, locale string) (OfflinePaymentAccount, error) {
	return scanOfflinePaymentAccount(queryer.QueryRow(ctx, offlineAccountSelect+` WHERE account.id=$2::uuid`, normalizeLocale(locale), id))
}

type offlineAccountScanner interface{ Scan(...any) error }

func scanOfflinePaymentAccount(row offlineAccountScanner) (OfflinePaymentAccount, error) {
	var item OfflinePaymentAccount
	var details []byte
	if err := row.Scan(&item.PublicID, &item.Title, &item.Instructions, &item.Logo, &item.Currency, &details, &item.Status); err != nil {
		return OfflinePaymentAccount{}, err
	}
	item.AccountDetails = map[string]string{}
	if err := json.Unmarshal(details, &item.AccountDetails); err != nil {
		return OfflinePaymentAccount{}, err
	}
	return item, nil
}

const offlinePaymentSelect = `
SELECT request.id::text,request.order_id::text,order_value.reference,payer.id::text,payer.display_name,request.offline_account_id::text,
       COALESCE(translation.title,'Offline payment'),request.reference_number,request.paid_at,request.status,attempt.amount_minor,attempt.currency,
       (request.attachment_path IS NOT NULL),COALESCE(request.rejection_reason,''),request.created_at,request.reviewed_at,
       EXISTS(SELECT 1 FROM commerce.order_items item WHERE item.order_id=request.order_id AND item.item_kind='product'),
       EXISTS(SELECT 1 FROM commerce.order_items item WHERE item.order_id=request.order_id AND item.product_type_snapshot='physical')
FROM commerce.offline_payment_requests request
JOIN commerce.orders order_value ON order_value.id=request.order_id
JOIN commerce.payment_attempts attempt ON attempt.id=request.payment_attempt_id
JOIN identity.accounts payer ON payer.id=request.payer_account_id
JOIN commerce.offline_payment_accounts payment_account ON payment_account.id=request.offline_account_id
LEFT JOIN LATERAL (SELECT value.title FROM commerce.offline_payment_account_translations value WHERE value.account_id=payment_account.id ORDER BY (value.locale=$1) DESC,(value.locale='en') DESC,value.locale,value.id LIMIT 1) translation ON true`

func loadOfflinePaymentRequest(ctx context.Context, queryer interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, id, locale string) (OfflinePaymentRequest, error) {
	return scanOfflinePaymentRequest(queryer.QueryRow(ctx, offlinePaymentSelect+` WHERE request.id=$2::uuid`, normalizeLocale(locale), id))
}

type offlinePaymentScanner interface{ Scan(...any) error }

func scanOfflinePaymentRequest(row offlinePaymentScanner) (OfflinePaymentRequest, error) {
	var item OfflinePaymentRequest
	var paidAt, submittedAt time.Time
	var reviewedAt *time.Time
	if err := row.Scan(&item.PublicID, &item.OrderID, &item.OrderReference, &item.PayerID, &item.PayerName, &item.PaymentAccountID, &item.PaymentAccount,
		&item.ReferenceNumber, &paidAt, &item.Status, &item.AmountMinor, &item.Currency, &item.AttachmentReady, &item.RejectionReason, &submittedAt, &reviewedAt, &item.ContainsProducts, &item.ContainsPhysicalProducts); err != nil {
		return OfflinePaymentRequest{}, err
	}
	item.PaidAt, item.SubmittedAt = paidAt.UTC().Format(time.RFC3339Nano), submittedAt.UTC().Format(time.RFC3339Nano)
	if reviewedAt != nil {
		item.ReviewedAt = reviewedAt.UTC().Format(time.RFC3339Nano)
	}
	return item, nil
}

func offlineMutation[T any](ctx context.Context, pool *pgxpool.Pool, scope, actorID, requestID string, payload any, operation func(pgx.Tx) (T, error)) (T, error) {
	return platformdatabase.RetrySerializable(ctx, func() (T, error) {
		var zero T
		tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
		if err != nil {
			return zero, err
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		encoded, err := json.Marshal(payload)
		if err != nil {
			return zero, err
		}
		digest := sha256.Sum256(encoded)
		hash := hex.EncodeToString(digest[:])
		reserved, err := tx.Exec(ctx, `INSERT INTO platform.idempotency_keys(scope,idempotency_key,request_hash,owner_public_id,expires_at) VALUES($1,$2,$3,$4::uuid,CURRENT_TIMESTAMP+INTERVAL '24 hours') ON CONFLICT DO NOTHING`, scope, requestID, hash, actorID)
		if err != nil {
			return zero, err
		}
		if reserved.RowsAffected() == 0 {
			var storedHash, owner string
			var response []byte
			var completed *time.Time
			if err := tx.QueryRow(ctx, `SELECT request_hash,COALESCE(owner_public_id::text,''),response_body,completed_at FROM platform.idempotency_keys WHERE scope=$1 AND idempotency_key=$2 FOR UPDATE`, scope, requestID).Scan(&storedHash, &owner, &response, &completed); err != nil {
				return zero, err
			}
			if storedHash != hash || owner != actorID || completed == nil || len(response) == 0 {
				return zero, ErrIdempotencyConflict
			}
			var replay T
			if err := json.Unmarshal(response, &replay); err != nil {
				return zero, ErrIdempotencyConflict
			}
			if err := tx.Commit(ctx); err != nil {
				return zero, err
			}
			return replay, nil
		}
		result, err := operation(tx)
		if err != nil {
			return zero, err
		}
		response, err := json.Marshal(result)
		if err != nil {
			return zero, err
		}
		if _, err := tx.Exec(ctx, `UPDATE platform.idempotency_keys SET response_status=200,response_body=$3::jsonb,completed_at=CURRENT_TIMESTAMP WHERE scope=$1 AND idempotency_key=$2`, scope, requestID, response); err != nil {
			return zero, err
		}
		if err := tx.Commit(ctx); err != nil {
			return zero, err
		}
		return result, nil
	})
}

func recordOfflineMutation(ctx context.Context, tx pgx.Tx, actorID, resourceType, resourceID, action, eventType string, changes map[string]any) error {
	encoded, _ := json.Marshal(changes)
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes) VALUES($1::uuid,$2,$3,$4,$5::jsonb)`, actorID, action, resourceType, resourceID, encoded); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata) VALUES($1,$2,$3,jsonb_build_object('resource_public_id',$2::text,'actor_public_id',$4::text),'{"contains_private_data":false}'::jsonb)`, resourceType, resourceID, eventType, actorID)
	return err
}

func isConstraint(err error, constraint string) bool {
	var databaseError *pgconn.PgError
	return errors.As(err, &databaseError) && databaseError.Code == "23505" && databaseError.ConstraintName == constraint
}

func normalizePaymentDetails(details map[string]string) map[string]string {
	result := map[string]string{}
	for key, value := range details {
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if key != "" && value != "" {
			result[key] = value
		}
	}
	return result
}
