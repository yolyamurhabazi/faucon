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

type checkoutBundle struct {
	CartItemID, BundleID, Slug, Title, CreatorID, TeacherID, Status string
	PriceMinor                                                      int64
	Private, OnlyStudents                                           bool
	CourseCount, PublicCourseCount                                  int
}

func (repository *PostgresRepository) createBundleOrder(ctx context.Context, accountID, requestID string, input CheckoutInput, locale string) (CheckoutResult, error) {
	input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
	input.TaxCountry = strings.ToUpper(strings.TrimSpace(input.TaxCountry))
	input.CouponCode = ""
	input.ItemKind = "bundle"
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
	if _, err := tx.Exec(ctx, `UPDATE commerce.event_ticket_reservations SET status='expired',released_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP WHERE account_id=$1::uuid AND status='active' AND expires_at<=CURRENT_TIMESTAMP`, accountID); err != nil {
		return CheckoutResult{}, err
	}

	rows, err := tx.Query(ctx, `
SELECT cart.id::text,bundle.id::text,bundle.slug,COALESCE(translation.title,bundle.slug),
       bundle.creator_id::text,bundle.teacher_id::text,bundle.status,bundle.price_minor,
       bundle.is_private,bundle.only_for_students,
       (SELECT count(*)::int FROM learning.bundle_courses value WHERE value.bundle_id=bundle.id),
       (SELECT count(*)::int FROM learning.bundle_courses value JOIN learning.courses course ON course.id=value.course_id
        WHERE value.bundle_id=bundle.id AND course.status='active' AND course.deleted_at IS NULL
          AND NOT course.is_private AND NOT course.only_for_students)
FROM commerce.cart_items cart
JOIN learning.bundles bundle ON bundle.id=cart.bundle_id
JOIN identity.accounts teacher ON teacher.id=bundle.teacher_id AND teacher.status='active' AND teacher.deleted_at IS NULL
LEFT JOIN LATERAL (
    SELECT value.title FROM learning.bundle_translations value WHERE value.bundle_id=bundle.id
    ORDER BY (value.locale=$3) DESC,(value.locale='en') DESC,value.locale,value.id LIMIT 1
) translation ON true
WHERE cart.account_id=$1::uuid AND cart.item_kind='bundle' AND bundle.currency=$2
ORDER BY cart.id FOR UPDATE OF cart,bundle`, accountID, input.Currency, locale)
	if err != nil {
		return CheckoutResult{}, err
	}
	bundles := []checkoutBundle{}
	for rows.Next() {
		var item checkoutBundle
		if err := rows.Scan(&item.CartItemID, &item.BundleID, &item.Slug, &item.Title, &item.CreatorID, &item.TeacherID,
			&item.Status, &item.PriceMinor, &item.Private, &item.OnlyStudents, &item.CourseCount, &item.PublicCourseCount); err != nil {
			rows.Close()
			return CheckoutResult{}, err
		}
		bundles = append(bundles, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return CheckoutResult{}, err
	}
	rows.Close()
	if len(bundles) == 0 {
		var total int
		if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM commerce.cart_items WHERE account_id=$1::uuid`, accountID).Scan(&total); err != nil {
			return CheckoutResult{}, err
		}
		if total == 0 {
			return CheckoutResult{}, ErrCheckoutEmpty
		}
		return CheckoutResult{}, ErrCheckoutCurrency
	}

	fingerprintParts := make([]string, 0, len(bundles)+1)
	var subtotal int64
	for _, bundle := range bundles {
		if bundle.Status != "active" || bundle.Private || bundle.OnlyStudents || bundle.PriceMinor <= 0 {
			return CheckoutResult{}, ErrBundleUnavailable
		}
		if accountID == bundle.CreatorID || accountID == bundle.TeacherID {
			return CheckoutResult{}, ErrBundleOwner
		}
		if bundle.CourseCount == 0 || bundle.PublicCourseCount != bundle.CourseCount {
			return CheckoutResult{}, ErrBundleEmpty
		}
		var blocked, alreadyOwned bool
		if err := tx.QueryRow(ctx, `SELECT
  EXISTS(SELECT 1 FROM professional.blocks block WHERE (block.blocker_id=$1::uuid AND block.blocked_id=$2::uuid) OR (block.blocked_id=$1::uuid AND block.blocker_id=$2::uuid)),
  EXISTS(SELECT 1 FROM commerce.sales sale WHERE sale.buyer_account_id=$1::uuid AND sale.bundle_id=$3::uuid AND sale.item_kind='bundle' AND sale.status='active')`, accountID, bundle.TeacherID, bundle.BundleID).Scan(&blocked, &alreadyOwned); err != nil {
			return CheckoutResult{}, err
		}
		if blocked {
			return CheckoutResult{}, ErrBundleUnavailable
		}
		if alreadyOwned {
			return CheckoutResult{}, ErrBundleAlreadyOwned
		}
		var unavailable int
		if err := tx.QueryRow(ctx, `
SELECT count(*)::int FROM learning.bundle_courses link
JOIN learning.courses course ON course.id=link.course_id
WHERE link.bundle_id=$1::uuid AND (
    (course.type='webinar' AND (course.starts_at IS NULL OR course.starts_at<=CURRENT_TIMESTAMP))
    OR (course.capacity IS NOT NULL AND course.capacity<=(SELECT count(DISTINCT enrollment.account_id) FROM learning.enrollments enrollment WHERE enrollment.course_id=course.id AND enrollment.status IN ('active','completed') AND enrollment.revoked_at IS NULL AND (enrollment.access_expires_at IS NULL OR enrollment.access_expires_at>CURRENT_TIMESTAMP)))
    OR EXISTS(SELECT 1 FROM learning.course_prerequisites relation WHERE relation.course_id=course.id AND relation.required
        AND NOT EXISTS(SELECT 1 FROM learning.enrollments enrollment WHERE enrollment.account_id=$2::uuid AND enrollment.course_id=relation.prerequisite_course_id AND enrollment.status IN ('active','completed') AND enrollment.revoked_at IS NULL AND (enrollment.access_expires_at IS NULL OR enrollment.access_expires_at>CURRENT_TIMESTAMP))
        AND NOT EXISTS(SELECT 1 FROM learning.bundle_courses included WHERE included.bundle_id=$1::uuid AND included.course_id=relation.prerequisite_course_id))
)`, bundle.BundleID, accountID).Scan(&unavailable); err != nil {
			return CheckoutResult{}, err
		}
		if unavailable > 0 {
			return CheckoutResult{}, ErrBundleUnavailable
		}
		subtotal += bundle.PriceMinor
		fingerprintParts = append(fingerprintParts, bundle.BundleID+":"+fmt.Sprint(bundle.PriceMinor)+":"+input.Currency)
	}
	tax, err := resolveTaxRule(ctx, tx, taxCountry, "bundle", 0)
	if err != nil {
		return CheckoutResult{}, err
	}
	taxTotal := taxAmount(subtotal, tax.RateBasisPoints)
	fingerprintParts = append(fingerprintParts, "kind:bundle")
	fingerprintParts = append(fingerprintParts, fmt.Sprintf("tax:%s:%s:%d", taxCountry, tax.RuleID, tax.RateBasisPoints))
	sort.Strings(fingerprintParts)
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

	if err := cancelSupersededOrders(ctx, tx, accountID); err != nil {
		return CheckoutResult{}, err
	}
	var orderID string
	if err := tx.QueryRow(ctx, `INSERT INTO commerce.orders(account_id,currency,subtotal_minor,tax_minor,total_minor,cart_fingerprint,expires_at,tax_country,tax_evidence_source) VALUES($1::uuid,$2,$3,$4,$3::bigint+$4::bigint,$5,CURRENT_TIMESTAMP+INTERVAL '30 minutes',NULLIF($6,'')::char(2),NULLIF($7,'')) RETURNING id::text`, accountID, input.Currency, subtotal, taxTotal, fingerprint, taxCountry, taxSource).Scan(&orderID); err != nil {
		return CheckoutResult{}, err
	}
	for _, bundle := range bundles {
		itemTax := taxAmount(bundle.PriceMinor, tax.RateBasisPoints)
		if _, err := tx.Exec(ctx, `INSERT INTO commerce.order_items(order_id,item_kind,bundle_id,seller_account_id,title_snapshot,quantity,unit_price_minor,subtotal_minor,tax_minor,total_minor,tax_rule_id,tax_country_snapshot,tax_name_snapshot,tax_rate_basis_points_snapshot,tax_base_minor) VALUES($1::uuid,'bundle',$2::uuid,$3::uuid,$4,1,$5,$5,$6,$5::bigint+$6::bigint,NULLIF($7,'')::uuid,NULLIF($8,'')::char(2),NULLIF($9,''),$10,$5)`, orderID, bundle.BundleID, bundle.CreatorID, bundle.Title, bundle.PriceMinor, itemTax, tax.RuleID, tax.Country, tax.Name, tax.RateBasisPoints); err != nil {
			return CheckoutResult{}, err
		}
	}
	if err := recordOrderMutation(ctx, tx, accountID, orderID, "CommerceBundleOrderPrepared", "commerce.order.bundle_prepared", map[string]any{"currency": input.Currency, "subtotal_minor": subtotal, "tax_minor": taxTotal, "total_minor": subtotal + taxTotal, "item_count": len(bundles)}); err != nil {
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
