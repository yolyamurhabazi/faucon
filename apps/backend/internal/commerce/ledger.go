package commerce

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type orderLedgerItem struct {
	ID, SellerID, Kind, CourseID, ProductID, BundleID, EventTicketID, MeetingPackageID, MeetingBookingID, ProductType string
	Quantity, CommissionBasisPoints                                                                                   int
	AmountMinor, DiscountMinor, TaxMinor, ShippingMinor, TotalMinor                                                   int64
}

type ledgerPosting struct {
	TransactionID string
	SaleCount     int
	DebitMinor    int64
	CreditMinor   int64
}

// postCapturedOrder records the sale projection and its balanced financial
// transaction inside the caller's transaction. It must run before access is
// granted so financial truth and learning access commit atomically.
func postCapturedOrder(ctx context.Context, tx pgx.Tx, orderID, paymentAttemptID, actorID, idempotencyKey string) (ledgerPosting, error) {
	var buyerID, currency, orderStatus, attemptStatus, provider string
	var orderTotal int64
	if err := tx.QueryRow(ctx, `
SELECT value.account_id::text,value.currency,value.total_minor,value.status,attempt.status,attempt.provider
FROM commerce.orders value
JOIN commerce.payment_attempts attempt ON attempt.id=$2::uuid AND attempt.order_id=value.id
WHERE value.id=$1::uuid
FOR UPDATE OF value,attempt`, orderID, paymentAttemptID).Scan(&buyerID, &currency, &orderTotal, &orderStatus, &attemptStatus, &provider); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ledgerPosting{}, ErrPaymentState
		}
		return ledgerPosting{}, err
	}
	if orderStatus != "paid" || attemptStatus != "captured" || orderTotal <= 0 {
		return ledgerPosting{}, ErrPaymentState
	}

	rows, err := tx.Query(ctx, `
	SELECT id::text,seller_account_id::text,item_kind,COALESCE(course_id::text,''),COALESCE(product_id::text,''),COALESCE(bundle_id::text,''),COALESCE(event_ticket_id::text,''),COALESCE(meeting_package_id::text,''),COALESCE(meeting_booking_id::text,''),COALESCE(product_type_snapshot,''),
       quantity,commission_basis_points_snapshot,subtotal_minor,discount_minor,tax_minor,shipping_minor,total_minor
FROM commerce.order_items WHERE order_id=$1::uuid ORDER BY id FOR UPDATE`, orderID)
	if err != nil {
		return ledgerPosting{}, err
	}
	items := []orderLedgerItem{}
	var itemTotal int64
	for rows.Next() {
		var item orderLedgerItem
		if err := rows.Scan(&item.ID, &item.SellerID, &item.Kind, &item.CourseID, &item.ProductID, &item.BundleID, &item.EventTicketID, &item.MeetingPackageID, &item.MeetingBookingID, &item.ProductType,
			&item.Quantity, &item.CommissionBasisPoints, &item.AmountMinor, &item.DiscountMinor, &item.TaxMinor, &item.ShippingMinor, &item.TotalMinor); err != nil {
			rows.Close()
			return ledgerPosting{}, err
		}
		if item.TaxMinor+item.ShippingMinor > item.TotalMinor || item.Quantity < 1 ||
			(item.Kind == "course" && item.CourseID == "") ||
			(item.Kind == "product" && item.ProductID == "") ||
			(item.Kind == "bundle" && item.BundleID == "") ||
			(item.Kind == "event_ticket" && item.EventTicketID == "") ||
			(item.Kind == "meeting_package" && item.MeetingPackageID == "") ||
			(item.Kind == "meeting_booking" && item.MeetingBookingID == "") ||
			(item.Kind != "course" && item.Kind != "product" && item.Kind != "bundle" && item.Kind != "event_ticket" && item.Kind != "meeting_package" && item.Kind != "meeting_booking") {
			rows.Close()
			return ledgerPosting{}, ErrPaymentState
		}
		itemTotal += item.TotalMinor
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return ledgerPosting{}, err
	}
	rows.Close()
	if len(items) == 0 || itemTotal != orderTotal {
		return ledgerPosting{}, ErrPaymentState
	}

	metadata, err := json.Marshal(map[string]any{"provider": provider, "order_public_id": orderID})
	if err != nil {
		return ledgerPosting{}, err
	}
	transactionID := uuid.NewString()
	result, err := tx.Exec(ctx, `
INSERT INTO commerce.ledger_transactions(id,source_type,source_id,event_type,currency,status,created_by,idempotency_key,safe_metadata)
VALUES($1::uuid,'commerce_order',$2::uuid,'payment_captured',$3,'draft',$4::uuid,$5::uuid,$6::jsonb)
ON CONFLICT(source_type,source_id,event_type) DO NOTHING`, transactionID, orderID, currency, actorID, idempotencyKey, metadata)
	if err != nil {
		return ledgerPosting{}, err
	}
	if result.RowsAffected() == 0 {
		var existingStatus string
		if err := tx.QueryRow(ctx, `SELECT id::text,status FROM commerce.ledger_transactions WHERE source_type='commerce_order' AND source_id=$1::uuid AND event_type='payment_captured'`, orderID).Scan(&transactionID, &existingStatus); err != nil {
			return ledgerPosting{}, err
		}
		if existingStatus != "posted" {
			return ledgerPosting{}, ErrPaymentState
		}
		var saleCount int
		if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM commerce.sales WHERE ledger_transaction_id=$1::uuid`, transactionID).Scan(&saleCount); err != nil {
			return ledgerPosting{}, err
		}
		return ledgerPosting{TransactionID: transactionID, SaleCount: saleCount, DebitMinor: orderTotal, CreditMinor: orderTotal}, nil
	}

	clearingPurpose := "provider_clearing"
	if provider == "offline" {
		clearingPurpose = "offline_clearing"
	}
	cashAccountID, err := ensureLedgerAccount(ctx, tx, "asset:"+provider+":clearing:"+currency, nil, "asset", clearingPurpose, currency)
	if err != nil {
		return ledgerPosting{}, err
	}
	sequence := 1
	if err := insertLedgerEntry(ctx, tx, transactionID, cashAccountID, sequence, "debit", orderTotal, "Payment captured"); err != nil {
		return ledgerPosting{}, err
	}
	sequence++
	var credited, commissionTotal int64
	for _, item := range items {
		commissionMinor := ((item.AmountMinor-item.DiscountMinor)*int64(item.CommissionBasisPoints) + 5000) / 10000
		netMinor := item.TotalMinor - item.TaxMinor - commissionMinor
		if netMinor < 0 {
			return ledgerPosting{}, ErrPaymentState
		}
		if netMinor > 0 {
			payableID, err := ensureLedgerAccount(ctx, tx, "liability:seller-payable:"+item.SellerID+":"+currency, &item.SellerID, "liability", "seller_payable", currency)
			if err != nil {
				return ledgerPosting{}, err
			}
			if err := insertLedgerEntry(ctx, tx, transactionID, payableID, sequence, "credit", netMinor, "Seller payable"); err != nil {
				return ledgerPosting{}, err
			}
			sequence++
			credited += netMinor
		}
		accessGranted := item.Kind == "course" || item.Kind == "bundle" || item.Kind == "event_ticket" || item.Kind == "meeting_package" || item.Kind == "meeting_booking" || item.ProductType == "virtual"
		if _, err := tx.Exec(ctx, `
	INSERT INTO commerce.sales(order_id,order_item_id,payment_attempt_id,ledger_transaction_id,buyer_account_id,seller_account_id,course_id,product_id,bundle_id,event_ticket_id,meeting_package_id,meeting_booking_id,product_type_snapshot,item_kind,payment_method,status,currency,amount_minor,discount_minor,tax_minor,shipping_minor,commission_minor,total_minor,seller_net_minor,access_granted,sold_at)
	VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5::uuid,$6::uuid,NULLIF($7,'')::uuid,NULLIF($8,'')::uuid,NULLIF($9,'')::uuid,NULLIF($10,'')::uuid,NULLIF($11,'')::uuid,NULLIF($12,'')::uuid,NULLIF($13,''),$14,$15,'active',$16,$17,$18,$19,$20,$21,$22,$23,$24,CURRENT_TIMESTAMP)`,
			orderID, item.ID, paymentAttemptID, transactionID, buyerID, item.SellerID, item.CourseID, item.ProductID, item.BundleID, item.EventTicketID, item.MeetingPackageID, item.MeetingBookingID, item.ProductType, item.Kind, provider, currency,
			item.AmountMinor, item.DiscountMinor, item.TaxMinor, item.ShippingMinor, commissionMinor, item.TotalMinor, netMinor, accessGranted); err != nil {
			return ledgerPosting{}, err
		}
		commissionTotal += commissionMinor
		if item.Kind == "product" {
			if err := completeProductSale(ctx, tx, buyerID, item); err != nil {
				return ledgerPosting{}, err
			}
		}
		if item.Kind == "event_ticket" {
			if err := completeEventTicketSale(ctx, tx, buyerID, item); err != nil {
				return ledgerPosting{}, err
			}
		}
	}
	if commissionTotal > 0 {
		commissionAccountID, err := ensureLedgerAccount(ctx, tx, "revenue:platform:"+currency, nil, "revenue", "platform_revenue", currency)
		if err != nil {
			return ledgerPosting{}, err
		}
		if err := insertLedgerEntry(ctx, tx, transactionID, commissionAccountID, sequence, "credit", commissionTotal, "Marketplace commission"); err != nil {
			return ledgerPosting{}, err
		}
		sequence++
		credited += commissionTotal
	}
	var taxTotal int64
	for _, item := range items {
		taxTotal += item.TaxMinor
	}
	if taxTotal > 0 {
		taxAccountID, err := ensureLedgerAccount(ctx, tx, "liability:tax-payable:"+currency, nil, "liability", "tax_payable", currency)
		if err != nil {
			return ledgerPosting{}, err
		}
		if err := insertLedgerEntry(ctx, tx, transactionID, taxAccountID, sequence, "credit", taxTotal, "Tax payable"); err != nil {
			return ledgerPosting{}, err
		}
		credited += taxTotal
	}
	if credited != orderTotal {
		return ledgerPosting{}, ErrPaymentState
	}
	if _, err := tx.Exec(ctx, `UPDATE commerce.ledger_transactions SET status='posted',posted_at=CURRENT_TIMESTAMP WHERE id=$1::uuid AND status='draft'`, transactionID); err != nil {
		return ledgerPosting{}, fmt.Errorf("post financial transaction: %w", err)
	}
	if _, err := issueTaxReceipt(ctx, tx, orderID); err != nil {
		return ledgerPosting{}, fmt.Errorf("issue transaction receipt: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata) VALUES('commerce_ledger_transaction',$1,'CommerceFinancialTransactionPosted',jsonb_build_object('transaction_public_id',$1::text,'order_public_id',$2::text,'currency',$3::text,'amount_minor',$4::bigint),'{"contains_private_data":false}'::jsonb)`, transactionID, orderID, currency, orderTotal); err != nil {
		return ledgerPosting{}, err
	}
	return ledgerPosting{TransactionID: transactionID, SaleCount: len(items), DebitMinor: orderTotal, CreditMinor: credited}, nil
}

func completeOrderEventTickets(ctx context.Context, tx pgx.Tx, orderID, buyerID string) error {
	rows, err := tx.Query(ctx, `SELECT item.id::text,item.seller_account_id::text,item.item_kind,'','','',item.event_ticket_id::text,'','',item.quantity,item.commission_basis_points_snapshot,item.subtotal_minor,item.discount_minor,item.tax_minor,item.shipping_minor,item.total_minor
FROM commerce.order_items item WHERE item.order_id=$1::uuid AND item.item_kind='event_ticket' ORDER BY item.id FOR UPDATE`, orderID)
	if err != nil {
		return err
	}
	items := []orderLedgerItem{}
	for rows.Next() {
		var item orderLedgerItem
		if err := rows.Scan(&item.ID, &item.SellerID, &item.Kind, &item.CourseID, &item.ProductID, &item.BundleID, &item.EventTicketID, &item.MeetingPackageID, &item.ProductType, &item.Quantity, &item.CommissionBasisPoints, &item.AmountMinor, &item.DiscountMinor, &item.TaxMinor, &item.ShippingMinor, &item.TotalMinor); err != nil {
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
		if err := completeEventTicketSale(ctx, tx, buyerID, item); err != nil {
			return err
		}
	}
	return nil
}

func completeEventTicketSale(ctx context.Context, tx pgx.Tx, buyerID string, item orderLedgerItem) error {
	var eventID string
	if err := tx.QueryRow(ctx, `SELECT event_id::text FROM community.event_tickets WHERE id=$1::uuid FOR UPDATE`, item.EventTicketID).Scan(&eventID); err != nil {
		return err
	}
	result, err := tx.Exec(ctx, `UPDATE commerce.event_ticket_reservations SET status='consumed',consumed_at=CURRENT_TIMESTAMP,expires_at=NULL,updated_at=CURRENT_TIMESTAMP WHERE order_item_id=$1::uuid AND ticket_id=$2::uuid AND account_id=$3::uuid AND quantity=$4 AND status IN ('active','held')`, item.ID, item.EventTicketID, buyerID, item.Quantity)
	if err != nil {
		return err
	}
	if result.RowsAffected() != 1 {
		return ErrPaymentState
	}
	var saleID, currency string
	if err := tx.QueryRow(ctx, `SELECT id::text,currency FROM commerce.sales WHERE order_item_id=$1::uuid AND item_kind='event_ticket' AND status='active'`, item.ID).Scan(&saleID, &currency); err != nil {
		return err
	}
	command, err := tx.Exec(ctx, `INSERT INTO community.event_ticket_sales(buyer_id,ticket_id,sale_id,order_item_id,ticket_sequence,code,paid_amount_minor,currency,paid_at,status)
SELECT $2::uuid,$3::uuid,$4::uuid,$1::uuid,sequence,'EV-'||upper(substr(replace(gen_random_uuid()::text,'-',''),1,16)),CASE WHEN $5::int>0 THEN $6::bigint/$5::int ELSE 0 END,$7,CURRENT_TIMESTAMP,'active'
FROM generate_series(1,$5::int) sequence ON CONFLICT(order_item_id,ticket_sequence) WHERE order_item_id IS NOT NULL AND ticket_sequence IS NOT NULL DO NOTHING`, item.ID, buyerID, item.EventTicketID, saleID, item.Quantity, item.TotalMinor, currency)
	if err != nil {
		return err
	}
	if command.RowsAffected() != int64(item.Quantity) {
		return ErrPaymentState
	}
	if _, err := tx.Exec(ctx, `UPDATE community.events SET sales_count=sales_count+$2,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, eventID, item.Quantity); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata) VALUES('commerce_order_item',$1,'CommerceEventTicketsIssued',jsonb_build_object('order_item_public_id',$1::text,'event_ticket_public_id',$2::text,'event_public_id',$3::text,'quantity',$4::int),'{"contains_private_data":false}'::jsonb)`, item.ID, item.EventTicketID, eventID, item.Quantity)
	return err
}

func grantOrderLearningAccess(ctx context.Context, tx pgx.Tx, orderID, buyerID string) error {
	_, err := tx.Exec(ctx, `WITH direct_inserted AS (
  INSERT INTO learning.enrollments(account_id,course_id,source_kind,status,access_granted_at,access_expires_at,status_changed_at)
  SELECT $2::uuid,item.course_id,'purchase','active',CURRENT_TIMESTAMP,
         CASE WHEN course.access_days IS NOT NULL AND course.access_days>0 THEN CURRENT_TIMESTAMP+(course.access_days||' days')::interval ELSE NULL END,
         CURRENT_TIMESTAMP
  FROM commerce.order_items item
  JOIN learning.courses course ON course.id=item.course_id
  WHERE item.order_id=$1::uuid AND item.item_kind='course'
  ON CONFLICT DO NOTHING RETURNING course_id
), bundle_inserted AS (
  INSERT INTO learning.enrollments(account_id,course_id,source_kind,status,access_granted_at,access_expires_at,status_changed_at,source_bundle_id,source_order_item_id)
  SELECT $2::uuid,link.course_id,'bundle','active',CURRENT_TIMESTAMP,
         CASE
           WHEN bundle.access_days IS NOT NULL THEN CURRENT_TIMESTAMP+(bundle.access_days||' days')::interval
           WHEN course.access_days IS NOT NULL AND course.access_days>0 THEN CURRENT_TIMESTAMP+(course.access_days||' days')::interval
           ELSE NULL
         END,
         CURRENT_TIMESTAMP,item.bundle_id,item.id
  FROM commerce.order_items item
  JOIN learning.bundles bundle ON bundle.id=item.bundle_id
  JOIN learning.bundle_courses link ON link.bundle_id=bundle.id
  JOIN learning.courses course ON course.id=link.course_id
  WHERE item.order_id=$1::uuid AND item.item_kind='bundle'
  ON CONFLICT DO NOTHING RETURNING course_id
), inserted AS (
  SELECT course_id FROM direct_inserted
  UNION ALL
  SELECT course_id FROM bundle_inserted
), totals AS (
  SELECT course_id,count(*)::bigint AS amount FROM inserted GROUP BY course_id
)
UPDATE learning.courses course SET sales_count=course.sales_count+totals.amount,updated_at=CURRENT_TIMESTAMP FROM totals WHERE course.id=totals.course_id`, orderID, buyerID)
	if err != nil {
		return err
	}
	if err := grantOrderMeetingPackageAccess(ctx, tx, orderID, buyerID); err != nil {
		return err
	}
	return grantOrderMeetingBookingAccess(ctx, tx, orderID, buyerID)
}

func grantOrderMeetingBookingAccess(ctx context.Context, tx pgx.Tx, orderID, buyerID string) error {
	result, err := tx.Exec(ctx, `UPDATE learning.meeting_bookings booking SET sale_id=sale.id,reserved_at=sale.sold_at,
checkout_expires_at=NULL,locked_at=NULL,updated_at=CURRENT_TIMESTAMP
FROM commerce.order_items item JOIN commerce.sales sale ON sale.order_item_id=item.id AND sale.item_kind='meeting_booking' AND sale.status='active'
WHERE item.order_id=$1::uuid AND item.item_kind='meeting_booking' AND item.meeting_booking_id=booking.id
  AND booking.learner_id=$2::uuid AND booking.status='pending' AND booking.reserved_at IS NULL`, orderID, buyerID)
	if err != nil {
		return err
	}
	var expected int64
	if err = tx.QueryRow(ctx, `SELECT count(*)::bigint FROM commerce.order_items WHERE order_id=$1::uuid AND item_kind='meeting_booking'`, orderID).Scan(&expected); err != nil {
		return err
	}
	if result.RowsAffected() != expected {
		return ErrPaymentState
	}
	if expected > 0 {
		if _, err = tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata)
SELECT 'meeting_booking',booking.id::text,'MeetingBookingPaid',jsonb_build_object('booking_public_id',booking.id::text,'sale_public_id',booking.sale_id::text),' {"contains_private_data":false}'::jsonb
FROM learning.meeting_bookings booking JOIN commerce.order_items item ON item.meeting_booking_id=booking.id WHERE item.order_id=$1::uuid AND item.item_kind='meeting_booking'`, orderID); err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx, `DELETE FROM commerce.cart_items cart USING commerce.order_items item WHERE cart.account_id=$1::uuid AND item.order_id=$2::uuid AND item.item_kind='meeting_booking' AND item.meeting_booking_id=cart.meeting_booking_id`, buyerID, orderID)
	return err
}

func grantOrderMeetingPackageAccess(ctx context.Context, tx pgx.Tx, orderID, buyerID string) error {
	rows, err := tx.Query(ctx, `WITH inserted AS (
  INSERT INTO learning.meeting_package_sales(meeting_package_id,learner_id,sale_id,session_duration_minutes,currency,paid_amount_minor,paid_at,expires_at)
  SELECT item.meeting_package_id,$2::uuid,sale.id,package.session_duration_minutes,sale.currency,sale.total_minor,sale.sold_at,
         sale.sold_at+CASE package.duration_unit
           WHEN 'day' THEN package.duration_quantity*INTERVAL '1 day'
           WHEN 'week' THEN package.duration_quantity*INTERVAL '1 week'
           WHEN 'month' THEN package.duration_quantity*INTERVAL '1 month'
           ELSE package.duration_quantity*INTERVAL '1 year' END
  FROM commerce.order_items item
  JOIN learning.meeting_packages package ON package.id=item.meeting_package_id
  JOIN commerce.sales sale ON sale.order_item_id=item.id AND sale.item_kind='meeting_package' AND sale.status='active'
  WHERE item.order_id=$1::uuid AND item.item_kind='meeting_package'
  ON CONFLICT(sale_id) WHERE sale_id IS NOT NULL DO NOTHING
  RETURNING id,meeting_package_id,sale_id
), created_sessions AS (
  INSERT INTO learning.meeting_package_sessions(meeting_package_sale_id,creator_id,sequence_number,duration_minutes,status)
  SELECT inserted.id,package.creator_id,sequence,package.session_duration_minutes,'draft'
  FROM inserted
  JOIN learning.meeting_packages package ON package.id=inserted.meeting_package_id
  CROSS JOIN LATERAL generate_series(1,package.session_count) sequence
  RETURNING meeting_package_sale_id
), events AS (
  INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata)
  SELECT 'learning_meeting_package_sale',inserted.id::text,'MeetingPackageAccessGranted',
         jsonb_build_object('meeting_package_sale_public_id',inserted.id::text,'meeting_package_public_id',inserted.meeting_package_id::text,'commerce_sale_public_id',inserted.sale_id::text),
         '{"contains_private_data":false}'::jsonb
  FROM inserted
  RETURNING aggregate_id
)
SELECT inserted.id::text,(SELECT count(*)::int FROM created_sessions session WHERE session.meeting_package_sale_id=inserted.id)
FROM inserted`, orderID, buyerID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var saleID string
		var sessionCount int
		if err := rows.Scan(&saleID, &sessionCount); err != nil {
			return err
		}
		if sessionCount < 1 {
			return ErrPaymentState
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `DELETE FROM commerce.cart_items cart USING commerce.order_items item
WHERE cart.account_id=$1::uuid AND item.order_id=$2::uuid AND item.item_kind='meeting_package' AND item.meeting_package_id=cart.meeting_package_id`, buyerID, orderID)
	return err
}

func completeProductSale(ctx context.Context, tx pgx.Tx, buyerID string, item orderLedgerItem) error {
	var productType string
	var unlimited bool
	var inventory *int
	var sold int
	if err := tx.QueryRow(ctx, `SELECT product_type,unlimited_inventory,inventory,sold_quantity FROM commerce.products WHERE id=$1::uuid FOR UPDATE`, item.ProductID).Scan(&productType, &unlimited, &inventory, &sold); err != nil {
		return err
	}
	if productType != item.ProductType || item.Quantity < 1 || (!unlimited && (inventory == nil || sold+item.Quantity > *inventory)) {
		return ErrPaymentState
	}
	if !unlimited {
		result, err := tx.Exec(ctx, `UPDATE commerce.inventory_reservations SET status='consumed',consumed_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP WHERE order_item_id=$1::uuid AND product_id=$2::uuid AND account_id=$3::uuid AND quantity=$4 AND status='held'`, item.ID, item.ProductID, buyerID, item.Quantity)
		if err != nil {
			return err
		}
		if result.RowsAffected() != 1 {
			return ErrPaymentState
		}
	}
	result, err := tx.Exec(ctx, `UPDATE commerce.products SET sold_quantity=sold_quantity+$2,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid AND (unlimited_inventory OR sold_quantity+$2<=inventory)`, item.ProductID, item.Quantity)
	if err != nil {
		return err
	}
	if result.RowsAffected() != 1 {
		return ErrProductInventory
	}
	fulfillmentID := uuid.NewString()
	status := "pending"
	var availableAt any
	if item.ProductType == "virtual" {
		status, availableAt = "available", time.Now().UTC()
		if _, err := tx.Exec(ctx, `INSERT INTO commerce.product_entitlements(product_id,account_id,order_item_id,source_kind,source_reference,status,granted_at) VALUES($1::uuid,$2::uuid,$3::uuid,'purchase',$3::uuid::text,'active',CURRENT_TIMESTAMP)`, item.ProductID, buyerID, item.ID); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO commerce.order_fulfillments(id,order_item_id,product_id,buyer_account_id,seller_account_id,fulfillment_kind,status,quantity,available_at) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5::uuid,$6,$7,$8,$9::timestamptz)`, fulfillmentID, item.ID, item.ProductID, buyerID, item.SellerID, item.ProductType, status, item.Quantity, availableAt); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata) VALUES('commerce_order_fulfillment',$1,'CommerceProductFulfillmentCreated',jsonb_build_object('fulfillment_public_id',$1::text,'product_public_id',$2::text,'order_item_public_id',$3::text,'fulfillment_kind',$4::text,'status',$5::text),'{"contains_private_data":false}'::jsonb)`, fulfillmentID, item.ProductID, item.ID, item.ProductType, status)
	return err
}

func ensureLedgerAccount(ctx context.Context, tx pgx.Tx, key string, ownerID *string, accountType, purpose, currency string) (string, error) {
	key, currency = strings.TrimSpace(key), strings.ToUpper(strings.TrimSpace(currency))
	var owner any
	if ownerID != nil {
		owner = *ownerID
	}
	if _, err := tx.Exec(ctx, `INSERT INTO commerce.ledger_accounts(account_key,owner_account_id,account_type,purpose,currency) VALUES($1,$2::uuid,$3,$4,$5) ON CONFLICT(account_key) DO NOTHING`, key, owner, accountType, purpose, currency); err != nil {
		return "", err
	}
	var id, storedType, storedPurpose, storedCurrency string
	var storedOwner *string
	if err := tx.QueryRow(ctx, `SELECT id::text,owner_account_id::text,account_type,purpose,currency FROM commerce.ledger_accounts WHERE account_key=$1`, key).Scan(&id, &storedOwner, &storedType, &storedPurpose, &storedCurrency); err != nil {
		return "", err
	}
	if storedType != accountType || storedPurpose != purpose || storedCurrency != currency || !sameOptionalString(storedOwner, ownerID) {
		return "", ErrPaymentState
	}
	return id, nil
}

func insertLedgerEntry(ctx context.Context, tx pgx.Tx, transactionID, accountID string, sequence int, side string, amount int64, memo string) error {
	if amount <= 0 {
		return ErrPaymentState
	}
	_, err := tx.Exec(ctx, `INSERT INTO commerce.ledger_entries(transaction_id,ledger_account_id,sequence,side,amount_minor,memo) VALUES($1::uuid,$2::uuid,$3,$4,$5,$6)`, transactionID, accountID, sequence, side, amount, memo)
	return err
}

func reversePostedTransaction(ctx context.Context, tx pgx.Tx, originalID, sourceType, sourceID, eventType, actorID, idempotencyKey string, metadata map[string]any) (ledgerPosting, error) {
	var currency, originalStatus string
	if err := tx.QueryRow(ctx, `SELECT currency,status FROM commerce.ledger_transactions WHERE id=$1::uuid FOR UPDATE`, originalID).Scan(&currency, &originalStatus); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ledgerPosting{}, ErrPaymentState
		}
		return ledgerPosting{}, err
	}
	if originalStatus != "posted" {
		return ledgerPosting{}, ErrPaymentState
	}
	encoded, err := json.Marshal(metadata)
	if err != nil {
		return ledgerPosting{}, err
	}
	reversalID := uuid.NewString()
	result, err := tx.Exec(ctx, `
INSERT INTO commerce.ledger_transactions(id,source_type,source_id,event_type,currency,status,reversal_of,created_by,idempotency_key,safe_metadata)
VALUES($1::uuid,$2,$3::uuid,$4,$5,'draft',$6::uuid,$7::uuid,$8::uuid,$9::jsonb)
ON CONFLICT(source_type,source_id,event_type) DO NOTHING`, reversalID, sourceType, sourceID, eventType, currency, originalID, actorID, idempotencyKey, encoded)
	if err != nil {
		return ledgerPosting{}, err
	}
	if result.RowsAffected() == 0 {
		var status string
		if err := tx.QueryRow(ctx, `SELECT id::text,status FROM commerce.ledger_transactions WHERE source_type=$1 AND source_id=$2::uuid AND event_type=$3`, sourceType, sourceID, eventType).Scan(&reversalID, &status); err != nil {
			return ledgerPosting{}, err
		}
		if status != "posted" {
			return ledgerPosting{}, ErrPaymentState
		}
		var debits, credits int64
		if err := tx.QueryRow(ctx, `SELECT COALESCE(sum(amount_minor) FILTER(WHERE side='debit'),0)::bigint,COALESCE(sum(amount_minor) FILTER(WHERE side='credit'),0)::bigint FROM commerce.ledger_entries WHERE transaction_id=$1::uuid`, reversalID).Scan(&debits, &credits); err != nil {
			return ledgerPosting{}, err
		}
		return ledgerPosting{TransactionID: reversalID, DebitMinor: debits, CreditMinor: credits}, nil
	}
	rows, err := tx.Query(ctx, `SELECT ledger_account_id::text,sequence,side,amount_minor,COALESCE(memo,'') FROM commerce.ledger_entries WHERE transaction_id=$1::uuid ORDER BY sequence`, originalID)
	if err != nil {
		return ledgerPosting{}, err
	}
	type originalEntry struct {
		accountID string
		sequence  int
		side      string
		amount    int64
		memo      string
	}
	entries := []originalEntry{}
	for rows.Next() {
		var entry originalEntry
		if err := rows.Scan(&entry.accountID, &entry.sequence, &entry.side, &entry.amount, &entry.memo); err != nil {
			rows.Close()
			return ledgerPosting{}, err
		}
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return ledgerPosting{}, err
	}
	rows.Close()
	if len(entries) < 2 {
		return ledgerPosting{}, ErrPaymentState
	}
	var debits, credits int64
	for _, entry := range entries {
		reversedSide := "debit"
		if entry.side == "debit" {
			reversedSide = "credit"
		}
		if err := insertLedgerEntry(ctx, tx, reversalID, entry.accountID, entry.sequence, reversedSide, entry.amount, "Reversal: "+entry.memo); err != nil {
			return ledgerPosting{}, err
		}
		if reversedSide == "debit" {
			debits += entry.amount
		} else {
			credits += entry.amount
		}
	}
	if debits != credits || debits <= 0 {
		return ledgerPosting{}, ErrPaymentState
	}
	if _, err := tx.Exec(ctx, `UPDATE commerce.ledger_transactions SET status='posted',posted_at=CURRENT_TIMESTAMP WHERE id=$1::uuid AND status='draft'`, reversalID); err != nil {
		return ledgerPosting{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata) VALUES('commerce_ledger_transaction',$1,'CommerceFinancialTransactionReversed',jsonb_build_object('transaction_public_id',$1::text,'reversal_of',$2::text,'source_public_id',$3::text,'currency',$4::text,'amount_minor',$5::bigint),'{"contains_private_data":false}'::jsonb)`, reversalID, originalID, sourceID, currency, debits); err != nil {
		return ledgerPosting{}, err
	}
	return ledgerPosting{TransactionID: reversalID, DebitMinor: debits, CreditMinor: credits}, nil
}

func sameOptionalString(left, right *string) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}
