package commerce

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	platformdatabase "lms.local/platform/internal/platform/database"
)

type checkoutCourse struct {
	CartItemID, CourseID, Slug, Title, CreatorID, TeacherID, CourseType string
	PriceMinor                                                          int64
	Capacity                                                            *int
	StartsAt                                                            *time.Time
	Status                                                              string
	Private, OnlyStudents                                               bool
}

func (repository *PostgresRepository) CreateOrder(ctx context.Context, accountID, requestID string, input CheckoutInput, locale string) (CheckoutResult, error) {
	return platformdatabase.RetrySerializable(ctx, func() (CheckoutResult, error) {
		if strings.EqualFold(strings.TrimSpace(input.ItemKind), "product") {
			return repository.createProductOrder(ctx, accountID, requestID, input, locale)
		}
		if strings.EqualFold(strings.TrimSpace(input.ItemKind), "bundle") {
			return repository.createBundleOrder(ctx, accountID, requestID, input, locale)
		}
		if strings.EqualFold(strings.TrimSpace(input.ItemKind), "event_ticket") {
			return repository.createEventTicketOrder(ctx, accountID, requestID, input, locale)
		}
		if strings.EqualFold(strings.TrimSpace(input.ItemKind), "meeting_package") {
			return repository.createMeetingPackageOrder(ctx, accountID, requestID, input, locale)
		}
		if strings.EqualFold(strings.TrimSpace(input.ItemKind), "meeting_booking") {
			return repository.createMeetingBookingOrder(ctx, accountID, requestID, input, locale)
		}
		return repository.createOrder(ctx, accountID, requestID, input, locale)
	})
}

func (repository *PostgresRepository) createOrder(ctx context.Context, accountID, requestID string, input CheckoutInput, locale string) (CheckoutResult, error) {
	input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
	input.CouponCode = strings.TrimSpace(input.CouponCode)
	input.TaxCountry = strings.ToUpper(strings.TrimSpace(input.TaxCountry))
	input.ItemKind = "course"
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
SELECT cart.id::text, course.id::text, course.slug,
       COALESCE(translation.title, course.slug), course.creator_id::text,
       course.teacher_id::text, course.type, course.price_minor,
       course.capacity, course.starts_at, course.status, course.is_private,
       course.only_for_students
FROM commerce.cart_items cart
JOIN learning.courses course ON course.id = cart.course_id
LEFT JOIN LATERAL (
    SELECT value.title FROM learning.course_translations value
    WHERE value.course_id = course.id
    ORDER BY (value.locale = $3) DESC, (value.locale = 'en') DESC, value.locale, value.id
    LIMIT 1
) translation ON true
WHERE cart.account_id = $1::uuid AND course.currency = $2
ORDER BY cart.id
FOR UPDATE OF cart, course`, accountID, input.Currency, locale)
	if err != nil {
		return CheckoutResult{}, err
	}
	courses := []checkoutCourse{}
	for rows.Next() {
		var item checkoutCourse
		if err := rows.Scan(&item.CartItemID, &item.CourseID, &item.Slug, &item.Title, &item.CreatorID, &item.TeacherID,
			&item.CourseType, &item.PriceMinor, &item.Capacity, &item.StartsAt, &item.Status, &item.Private, &item.OnlyStudents); err != nil {
			rows.Close()
			return CheckoutResult{}, err
		}
		courses = append(courses, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return CheckoutResult{}, err
	}
	rows.Close()
	if len(courses) == 0 {
		var total int
		if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM commerce.cart_items WHERE account_id = $1::uuid`, accountID).Scan(&total); err != nil {
			return CheckoutResult{}, err
		}
		if total == 0 {
			return CheckoutResult{}, ErrCheckoutEmpty
		}
		return CheckoutResult{}, ErrCheckoutCurrency
	}

	fingerprintParts := make([]string, 0, len(courses))
	var subtotal int64
	for _, course := range courses {
		if course.Status != "active" || course.Private || course.OnlyStudents || course.PriceMinor <= 0 {
			return CheckoutResult{}, ErrCourseUnavailable
		}
		if accountID == course.CreatorID || accountID == course.TeacherID {
			return CheckoutResult{}, ErrCourseOwner
		}
		if course.CourseType == "webinar" && (course.StartsAt == nil || !course.StartsAt.After(time.Now())) {
			return CheckoutResult{}, ErrCourseUnavailable
		}
		var alreadyOwned bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM learning.enrollments WHERE account_id=$1::uuid AND course_id=$2::uuid AND status IN ('active','completed') AND revoked_at IS NULL AND (access_expires_at IS NULL OR access_expires_at > CURRENT_TIMESTAMP))`, accountID, course.CourseID).Scan(&alreadyOwned); err != nil {
			return CheckoutResult{}, err
		}
		if alreadyOwned {
			return CheckoutResult{}, ErrCourseAlreadyOwned
		}
		if course.Capacity != nil {
			var enrolled int
			if err := tx.QueryRow(ctx, `SELECT count(DISTINCT account_id)::int FROM learning.enrollments WHERE course_id=$1::uuid AND status IN ('active','completed') AND revoked_at IS NULL AND (access_expires_at IS NULL OR access_expires_at > CURRENT_TIMESTAMP)`, course.CourseID).Scan(&enrolled); err != nil {
				return CheckoutResult{}, err
			}
			if enrolled >= *course.Capacity {
				return CheckoutResult{}, ErrCourseCapacity
			}
		}
		var missing int
		if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM learning.course_prerequisites relation WHERE relation.course_id=$1::uuid AND relation.required AND NOT EXISTS (SELECT 1 FROM learning.enrollments enrollment WHERE enrollment.account_id=$2::uuid AND enrollment.course_id=relation.prerequisite_course_id AND enrollment.status IN ('active','completed') AND enrollment.revoked_at IS NULL AND (enrollment.access_expires_at IS NULL OR enrollment.access_expires_at > CURRENT_TIMESTAMP))`, course.CourseID, accountID).Scan(&missing); err != nil {
			return CheckoutResult{}, err
		}
		if missing > 0 {
			return CheckoutResult{}, ErrCoursePrerequisite
		}
		subtotal += course.PriceMinor
		fingerprintParts = append(fingerprintParts, course.CourseID+":"+fmt.Sprint(course.PriceMinor)+":"+input.Currency)
	}
	var coupon couponEvaluation
	if input.CouponCode != "" {
		couponCourses := make([]couponCourse, 0, len(courses))
		for _, course := range courses {
			couponCourses = append(couponCourses, couponCourse{ID: course.CourseID, PriceMinor: course.PriceMinor})
		}
		coupon, err = evaluateCoupon(ctx, tx, accountID, input.Currency, input.CouponCode, couponCourses, true)
		if err != nil {
			return CheckoutResult{}, err
		}
		fingerprintParts = append(fingerprintParts, "coupon:"+coupon.DiscountCode+":"+fmt.Sprint(coupon.Preview.DiscountMinor))
	} else {
		fingerprintParts = append(fingerprintParts, "coupon:none")
	}
	tax, err := resolveTaxRule(ctx, tx, taxCountry, "course", 0)
	if err != nil {
		return CheckoutResult{}, err
	}
	var taxTotal int64
	for _, course := range courses {
		taxTotal += taxAmount(course.PriceMinor-coupon.ItemDiscounts[course.CourseID], tax.RateBasisPoints)
	}
	fingerprintParts = append(fingerprintParts, "kind:course")
	fingerprintParts = append(fingerprintParts, fmt.Sprintf("tax:%s:%s:%d", taxCountry, tax.RuleID, tax.RateBasisPoints))
	sort.Strings(fingerprintParts)
	digest := sha256.Sum256([]byte(strings.Join(fingerprintParts, "|")))
	fingerprint := hex.EncodeToString(digest[:])

	var existingID string
	err = tx.QueryRow(ctx, `SELECT id::text FROM commerce.orders WHERE account_id=$1::uuid AND status='pending_payment' AND cart_fingerprint=$2 AND expires_at > CURRENT_TIMESTAMP FOR UPDATE`, accountID, fingerprint).Scan(&existingID)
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
	cancelledRows, err := tx.Query(ctx, `UPDATE commerce.orders SET status='cancelled', cancelled_at=CURRENT_TIMESTAMP, updated_at=CURRENT_TIMESTAMP WHERE account_id=$1::uuid AND status='pending_payment' RETURNING id::text`, accountID)
	if err != nil {
		return CheckoutResult{}, err
	}
	cancelledIDs := []string{}
	for cancelledRows.Next() {
		var cancelledID string
		if err := cancelledRows.Scan(&cancelledID); err != nil {
			cancelledRows.Close()
			return CheckoutResult{}, err
		}
		cancelledIDs = append(cancelledIDs, cancelledID)
	}
	if err := cancelledRows.Err(); err != nil {
		cancelledRows.Close()
		return CheckoutResult{}, err
	}
	cancelledRows.Close()
	for _, cancelledID := range cancelledIDs {
		if _, err := tx.Exec(ctx, `UPDATE commerce.discount_redemptions SET status='released',released_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP WHERE order_id=$1::uuid AND status='reserved'`, cancelledID); err != nil {
			return CheckoutResult{}, err
		}
		if _, err := tx.Exec(ctx, `UPDATE commerce.inventory_reservations SET status='released',released_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP WHERE order_item_id IN (SELECT id FROM commerce.order_items WHERE order_id=$1::uuid) AND status='active'`, cancelledID); err != nil {
			return CheckoutResult{}, err
		}
		if _, err := tx.Exec(ctx, `UPDATE commerce.event_ticket_reservations SET status='released',released_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP WHERE order_item_id IN (SELECT id FROM commerce.order_items WHERE order_id=$1::uuid) AND status='active'`, cancelledID); err != nil {
			return CheckoutResult{}, err
		}
		if err := recordOrderMutation(ctx, tx, accountID, cancelledID, "CommerceOrderSuperseded", "commerce.order.superseded", map[string]any{"status": "cancelled"}); err != nil {
			return CheckoutResult{}, err
		}
	}
	var orderID string
	discountMinor, totalMinor := coupon.Preview.DiscountMinor, subtotal-coupon.Preview.DiscountMinor+taxTotal
	var couponID, couponSnapshot any
	if coupon.DiscountCode != "" {
		couponID, couponSnapshot = coupon.DiscountCode, coupon.Preview.Code
	}
	err = tx.QueryRow(ctx, `INSERT INTO commerce.orders (account_id,currency,subtotal_minor,discount_minor,tax_minor,total_minor,cart_fingerprint,expires_at,discount_code_id,discount_code_snapshot,tax_country,tax_evidence_source) VALUES ($1::uuid,$2,$3,$4,$5,$6,$7,CURRENT_TIMESTAMP+INTERVAL '30 minutes',$8::uuid,$9,NULLIF($10,'')::char(2),NULLIF($11,'')) RETURNING id::text`, accountID, input.Currency, subtotal, discountMinor, taxTotal, totalMinor, fingerprint, couponID, couponSnapshot, taxCountry, taxSource).Scan(&orderID)
	if err != nil {
		return CheckoutResult{}, err
	}
	for _, course := range courses {
		itemDiscount := coupon.ItemDiscounts[course.CourseID]
		itemBase := course.PriceMinor - itemDiscount
		itemTax := taxAmount(itemBase, tax.RateBasisPoints)
		var itemCoupon any
		if itemDiscount > 0 {
			itemCoupon = coupon.DiscountCode
		}
		if _, err := tx.Exec(ctx, `INSERT INTO commerce.order_items (order_id,course_id,seller_account_id,title_snapshot,unit_price_minor,subtotal_minor,discount_minor,tax_minor,total_minor,discount_code_id,tax_rule_id,tax_country_snapshot,tax_name_snapshot,tax_rate_basis_points_snapshot,tax_base_minor) VALUES ($1::uuid,$2::uuid,$3::uuid,$4,$5,$5,$6,$7,$5::bigint-$6::bigint+$7::bigint,$8::uuid,NULLIF($9,'')::uuid,NULLIF($10,'')::char(2),NULLIF($11,''),$12,$13)`, orderID, course.CourseID, course.CreatorID, course.Title, course.PriceMinor, itemDiscount, itemTax, itemCoupon, tax.RuleID, tax.Country, tax.Name, tax.RateBasisPoints, itemBase); err != nil {
			return CheckoutResult{}, err
		}
	}
	if coupon.DiscountCode != "" {
		if _, err := tx.Exec(ctx, `INSERT INTO commerce.discount_redemptions(discount_code_id,order_id,account_id,discount_minor) VALUES($1::uuid,$2::uuid,$3::uuid,$4)`, coupon.DiscountCode, orderID, accountID, discountMinor); err != nil {
			return CheckoutResult{}, err
		}
	}
	if err := recordOrderMutation(ctx, tx, accountID, orderID, "CommerceOrderPrepared", "commerce.order.prepared", map[string]any{"currency": input.Currency, "subtotal_minor": subtotal, "discount_minor": discountMinor, "total_minor": totalMinor, "item_count": len(courses)}); err != nil {
		return CheckoutResult{}, err
	}
	if totalMinor == 0 {
		if coupon.DiscountCode == "" || discountMinor != subtotal {
			return CheckoutResult{}, ErrPaymentState
		}
		if err := completeComplimentaryOrder(ctx, tx, accountID, orderID, input.Currency); err != nil {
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

// completeComplimentaryOrder grants access without creating a fake payment or
// ledger movement. The immutable sale projection still records the catalogue
// value and the full coupon discount for reporting and later reconciliation.
func completeComplimentaryOrder(ctx context.Context, tx pgx.Tx, accountID, orderID, currency string) error {
	result, err := tx.Exec(ctx, `UPDATE commerce.orders SET status='paid',paid_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid AND account_id=$2::uuid AND status='pending_payment' AND total_minor=0`, orderID, accountID)
	if err != nil {
		return err
	}
	if result.RowsAffected() != 1 {
		return ErrPaymentState
	}
	result, err = tx.Exec(ctx, `UPDATE commerce.discount_redemptions SET status='captured',captured_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP WHERE order_id=$1::uuid AND account_id=$2::uuid AND status='reserved'`, orderID, accountID)
	if err != nil {
		return err
	}
	if result.RowsAffected() != 1 {
		return ErrPaymentState
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO commerce.sales(order_id,order_item_id,buyer_account_id,seller_account_id,course_id,item_kind,payment_method,status,currency,amount_minor,discount_minor,tax_minor,commission_minor,total_minor,seller_net_minor,access_granted,sold_at)
SELECT item.order_id,item.id,$2::uuid,item.seller_account_id,item.course_id,'course','coupon','active',$3,
       item.subtotal_minor,item.discount_minor,item.tax_minor,0,item.total_minor,0,true,CURRENT_TIMESTAMP
FROM commerce.order_items item
WHERE item.order_id=$1::uuid AND item.total_minor=0
ON CONFLICT(order_item_id) WHERE order_item_id IS NOT NULL DO NOTHING`, orderID, accountID, currency); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `WITH inserted AS (
  INSERT INTO learning.enrollments(account_id,course_id,source_kind,status,access_granted_at,access_expires_at,status_changed_at)
  SELECT $2::uuid,item.course_id,'purchase','active',CURRENT_TIMESTAMP,CASE WHEN course.access_days IS NOT NULL AND course.access_days>0 THEN CURRENT_TIMESTAMP+(course.access_days||' days')::interval ELSE NULL END,CURRENT_TIMESTAMP
  FROM commerce.order_items item JOIN learning.courses course ON course.id=item.course_id WHERE item.order_id=$1::uuid
  ON CONFLICT DO NOTHING RETURNING course_id
), totals AS (SELECT course_id,count(*)::bigint AS amount FROM inserted GROUP BY course_id)
UPDATE learning.courses course SET sales_count=course.sales_count+totals.amount,updated_at=CURRENT_TIMESTAMP FROM totals WHERE course.id=totals.course_id`, orderID, accountID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM commerce.cart_items cart USING commerce.order_items item WHERE cart.account_id=$1::uuid AND item.order_id=$2::uuid AND item.course_id=cart.course_id`, accountID, orderID); err != nil {
		return err
	}
	return recordOrderMutation(ctx, tx, accountID, orderID, "CommerceOrderComplimentaryCompleted", "commerce.order.complimentary_completed", map[string]any{"status": "paid", "provider": "coupon", "amount_minor": 0, "currency": currency})
}

func (repository *PostgresRepository) GetOrder(ctx context.Context, accountID, identifier, locale string) (Order, error) {
	return loadOrder(ctx, repository.pool, accountID, identifier, locale)
}

func (repository *PostgresRepository) beginCheckoutMutation(ctx context.Context, requestID, accountID string, input CheckoutInput) (pgx.Tx, *CheckoutResult, error) {
	encoded, err := json.Marshal(input)
	if err != nil {
		return nil, nil, err
	}
	digest := sha256.Sum256(encoded)
	requestHash := hex.EncodeToString(digest[:])
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return nil, nil, err
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('commerce.checkout.order:' || $1::text, 0))`, requestID); err != nil {
		_ = tx.Rollback(context.Background())
		return nil, nil, err
	}
	var storedHash, storedOwner string
	var responseBody []byte
	var completedAt *time.Time
	err = tx.QueryRow(ctx, `SELECT request_hash, COALESCE(owner_public_id::text,''), response_body, completed_at FROM platform.idempotency_keys WHERE scope='commerce.checkout.order' AND idempotency_key=$1`, requestID).Scan(&storedHash, &storedOwner, &responseBody, &completedAt)
	if err == nil {
		if storedHash != requestHash || storedOwner != accountID || completedAt == nil || len(responseBody) == 0 {
			_ = tx.Rollback(context.Background())
			return nil, nil, ErrIdempotencyConflict
		}
		var replay CheckoutResult
		if err := json.Unmarshal(responseBody, &replay); err != nil {
			_ = tx.Rollback(context.Background())
			return nil, nil, err
		}
		if err := tx.Commit(ctx); err != nil {
			return nil, nil, err
		}
		return nil, &replay, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		_ = tx.Rollback(context.Background())
		return nil, nil, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform.idempotency_keys (scope,idempotency_key,request_hash,owner_public_id,expires_at) VALUES ('commerce.checkout.order',$1,$2,$3::uuid,CURRENT_TIMESTAMP + INTERVAL '24 hours')`, requestID, requestHash, accountID); err != nil {
		_ = tx.Rollback(context.Background())
		return nil, nil, err
	}
	return tx, nil, nil
}

func completeCheckoutMutation(ctx context.Context, tx pgx.Tx, requestID string, status int, result CheckoutResult) error {
	encoded, err := json.Marshal(result)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE platform.idempotency_keys SET response_status=$2,response_body=$3::jsonb,completed_at=CURRENT_TIMESTAMP WHERE scope='commerce.checkout.order' AND idempotency_key=$1`, requestID, status, encoded)
	return err
}

func loadOrder(ctx context.Context, queryer interface {
	QueryRow(context.Context, string, ...any) pgx.Row
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, accountID, identifier, locale string) (Order, error) {
	var order Order
	err := queryer.QueryRow(ctx, `
SELECT id::text, reference,
       CASE WHEN status='pending_payment' AND expires_at <= CURRENT_TIMESTAMP THEN 'expired' ELSE status END,
       currency, subtotal_minor, discount_minor, tax_minor, shipping_minor, total_minor,
       COALESCE(tax_country,''),COALESCE(tax_evidence_source,''),
       COALESCE(discount_code_snapshot,''),expires_at, created_at
FROM commerce.orders
WHERE account_id=$1::uuid AND (id::text=$2 OR reference=$2)`, accountID, identifier).Scan(
		&order.PublicID, &order.Reference, &order.Status, &order.Currency,
		&order.SubtotalMinor, &order.DiscountMinor, &order.TaxMinor, &order.ShippingMinor, &order.TotalMinor,
		&order.TaxCountry, &order.TaxEvidenceSource,
		&order.CouponCode, &order.ExpiresAt, &order.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Order{}, ErrNotFound
	}
	if err != nil {
		return Order{}, err
	}
	rows, err := queryer.Query(ctx, `
	SELECT item.id::text,item.item_kind,COALESCE(item.course_id::text,''),COALESCE(course.slug,''),
	       COALESCE(item.product_id::text,''),COALESCE(product.slug,''),COALESCE(item.product_type_snapshot,''),
	       COALESCE(item.bundle_id::text,''),COALESCE(bundle.slug,''),
	       COALESCE(item.event_ticket_id::text,''),COALESCE(event.id::text,''),COALESCE(event.slug,''),
	       COALESCE(item.meeting_package_id::text,''),
	       COALESCE(item.meeting_booking_id::text,''),
       item.title_snapshot,item.quantity,item.unit_price_minor,
       item.subtotal_minor,item.discount_minor,item.tax_minor,COALESCE(item.tax_country_snapshot,''),
       COALESCE(item.tax_name_snapshot,''),item.tax_rate_basis_points_snapshot,item.tax_base_minor,
       item.shipping_minor,item.total_minor
FROM commerce.order_items item
LEFT JOIN learning.courses course ON course.id=item.course_id
LEFT JOIN commerce.products product ON product.id=item.product_id
	LEFT JOIN learning.bundles bundle ON bundle.id=item.bundle_id
	LEFT JOIN community.event_tickets event_ticket ON event_ticket.id=item.event_ticket_id
	LEFT JOIN community.events event ON event.id=event_ticket.event_id
	LEFT JOIN learning.meeting_packages meeting_package ON meeting_package.id=item.meeting_package_id
WHERE item.order_id=$1::uuid
ORDER BY item.created_at, item.id`, order.PublicID)
	if err != nil {
		return Order{}, err
	}
	defer rows.Close()
	order.Items = []OrderItem{}
	hasPhysicalProduct := false
	for rows.Next() {
		var item OrderItem
		if err := rows.Scan(&item.PublicID, &item.Kind, &item.CoursePublicID, &item.CourseSlug,
			&item.ProductPublicID, &item.ProductSlug, &item.ProductType,
			&item.BundlePublicID, &item.BundleSlug,
			&item.EventTicketID, &item.EventID, &item.EventSlug,
			&item.MeetingPackageID,
			&item.MeetingBookingID,
			&item.Title, &item.Quantity, &item.UnitPriceMinor, &item.SubtotalMinor,
			&item.DiscountMinor, &item.TaxMinor, &item.TaxCountry, &item.TaxName, &item.TaxRateBasisPoints, &item.TaxBaseMinor,
			&item.ShippingMinor, &item.TotalMinor); err != nil {
			return Order{}, err
		}
		hasPhysicalProduct = hasPhysicalProduct || (item.Kind == "product" && item.ProductType == "physical")
		order.Items = append(order.Items, item)
	}
	if err := rows.Err(); err != nil {
		return Order{}, err
	}
	if err := queryer.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commerce.order_shipping_addresses WHERE order_id=$1::uuid AND account_id=$2::uuid)`, order.PublicID, accountID).Scan(&order.ShippingAddressConfigured); err != nil {
		return Order{}, err
	}
	order.PaymentMethods = []PaymentMethod{}
	if order.Status == "pending_payment" && (!hasPhysicalProduct || order.ShippingAddressConfigured) {
		accountRows, err := queryer.Query(ctx, offlineAccountSelect+` WHERE account.status='active' AND (account.currency IS NULL OR account.currency=$2) ORDER BY account.created_at,account.id`, normalizeLocale(locale), order.Currency)
		if err != nil {
			return Order{}, err
		}
		for accountRows.Next() {
			account, err := scanOfflinePaymentAccount(accountRows)
			if err != nil {
				accountRows.Close()
				return Order{}, err
			}
			order.PaymentMethods = append(order.PaymentMethods, PaymentMethod{Provider: "offline", AccountID: account.PublicID, Label: account.Title, Instructions: account.Instructions, Logo: account.Logo, Currency: account.Currency, AccountDetails: account.AccountDetails})
		}
		if err := accountRows.Err(); err != nil {
			accountRows.Close()
			return Order{}, err
		}
		accountRows.Close()
	}
	var offlineID string
	if err := queryer.QueryRow(ctx, `SELECT id::text FROM commerce.offline_payment_requests WHERE order_id=$1::uuid AND payer_account_id=$2::uuid ORDER BY created_at DESC,id DESC LIMIT 1`, order.PublicID, accountID).Scan(&offlineID); err == nil {
		request, err := loadOfflinePaymentRequest(ctx, queryer, offlineID, locale)
		if err != nil {
			return Order{}, err
		}
		order.OfflinePayment = &request
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return Order{}, err
	}
	order.CanPay = order.Status == "pending_payment" && len(order.PaymentMethods) > 0
	order.CheckoutPath = "/checkout/" + order.PublicID
	return order, nil
}

func cancelSupersededOrders(ctx context.Context, tx pgx.Tx, accountID string) error {
	rows, err := tx.Query(ctx, `UPDATE commerce.orders SET status='cancelled',cancelled_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP WHERE account_id=$1::uuid AND status='pending_payment' RETURNING id::text`, accountID)
	if err != nil {
		return err
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, id := range ids {
		if _, err := tx.Exec(ctx, `UPDATE commerce.discount_redemptions SET status='released',released_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP WHERE order_id=$1::uuid AND status='reserved'`, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE commerce.inventory_reservations SET status='released',released_at=CURRENT_TIMESTAMP,expires_at=NULL,updated_at=CURRENT_TIMESTAMP WHERE order_item_id IN (SELECT id FROM commerce.order_items WHERE order_id=$1::uuid) AND status IN ('active','held')`, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE commerce.event_ticket_reservations SET status='released',released_at=CURRENT_TIMESTAMP,expires_at=NULL,updated_at=CURRENT_TIMESTAMP WHERE order_item_id IN (SELECT id FROM commerce.order_items WHERE order_id=$1::uuid) AND status IN ('active','held')`, id); err != nil {
			return err
		}
		if err := recordOrderMutation(ctx, tx, accountID, id, "CommerceOrderSuperseded", "commerce.order.superseded", map[string]any{"status": "cancelled"}); err != nil {
			return err
		}
	}
	return nil
}

func recordOrderMutation(ctx context.Context, tx pgx.Tx, actorID, orderID, eventType, action string, changes map[string]any) error {
	encoded, err := json.Marshal(changes)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events (aggregate_type,aggregate_id,event_type,payload,metadata) VALUES ('commerce_order',$1::text,$2::text,jsonb_build_object('order_public_id',$1::text),'{"contains_private_data":false}'::jsonb)`, orderID, eventType); err != nil {
		return fmt.Errorf("record order event: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events (actor_public_id,action,resource_type,resource_public_id,changes) VALUES ($1::uuid,$2,'commerce_order',$3,$4::jsonb)`, actorID, action, orderID, encoded); err != nil {
		return fmt.Errorf("audit order mutation: %w", err)
	}
	return nil
}
