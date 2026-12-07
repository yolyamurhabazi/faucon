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

type checkoutMeetingPackage struct {
	CartItemID, PackageID, Title, CreatorID, Currency, DurationUnit string
	DurationQuantity, SessionCount, SessionDurationMinutes          int
	PriceMinor                                                      int64
}

func (repository *PostgresRepository) createMeetingPackageOrder(ctx context.Context, accountID, requestID string, input CheckoutInput, locale string) (CheckoutResult, error) {
	input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
	input.TaxCountry = strings.ToUpper(strings.TrimSpace(input.TaxCountry))
	input.CouponCode = ""
	input.ItemKind = "meeting_package"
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

	if err := cancelSupersededOrders(ctx, tx, accountID); err != nil {
		return CheckoutResult{}, err
	}
	rows, err := tx.Query(ctx, `
SELECT cart.id::text,package.id::text,COALESCE(translation.title,package.id::text),
       package.creator_id::text,package.currency,package.duration_unit,package.duration_quantity,
       package.session_count,package.session_duration_minutes,
       (COALESCE(package.price_minor,0)*(100-COALESCE(package.discount_percent,0))/100)::bigint
FROM commerce.cart_items cart
JOIN learning.meeting_packages package ON package.id=cart.meeting_package_id
JOIN identity.accounts creator ON creator.id=package.creator_id AND creator.status='active' AND creator.deleted_at IS NULL
LEFT JOIN LATERAL (
    SELECT value.title FROM learning.meeting_package_translations value WHERE value.meeting_package_id=package.id
    ORDER BY (value.locale=$3) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale,value.id LIMIT 1
) translation ON true
WHERE cart.account_id=$1::uuid AND cart.item_kind='meeting_package' AND package.currency=$2 AND package.enabled
ORDER BY cart.id FOR UPDATE OF cart,package`, accountID, input.Currency, locale)
	if err != nil {
		return CheckoutResult{}, err
	}
	packages := []checkoutMeetingPackage{}
	for rows.Next() {
		var item checkoutMeetingPackage
		if err := rows.Scan(&item.CartItemID, &item.PackageID, &item.Title, &item.CreatorID, &item.Currency,
			&item.DurationUnit, &item.DurationQuantity, &item.SessionCount, &item.SessionDurationMinutes, &item.PriceMinor); err != nil {
			rows.Close()
			return CheckoutResult{}, err
		}
		packages = append(packages, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return CheckoutResult{}, err
	}
	rows.Close()
	if len(packages) == 0 {
		var total int
		if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM commerce.cart_items WHERE account_id=$1::uuid`, accountID).Scan(&total); err != nil {
			return CheckoutResult{}, err
		}
		if total == 0 {
			return CheckoutResult{}, ErrCheckoutEmpty
		}
		return CheckoutResult{}, ErrCheckoutCurrency
	}

	fingerprintParts := make([]string, 0, len(packages)+2)
	var subtotal int64
	for _, item := range packages {
		if item.PriceMinor <= 0 || item.SessionCount < 1 || item.SessionDurationMinutes < 1 || item.DurationQuantity < 1 {
			return CheckoutResult{}, ErrMeetingPackageUnavailable
		}
		if accountID == item.CreatorID {
			return CheckoutResult{}, ErrMeetingPackageOwner
		}
		var blocked, alreadyOwned bool
		if err := tx.QueryRow(ctx, `SELECT
  EXISTS(SELECT 1 FROM professional.blocks block WHERE
      (block.blocker_id=$1::uuid AND block.blocked_id=$2::uuid)
      OR (block.blocked_id=$1::uuid AND block.blocker_id=$2::uuid)),
  EXISTS(SELECT 1 FROM learning.meeting_package_sales sale
      WHERE sale.learner_id=$1::uuid AND sale.meeting_package_id=$3::uuid AND sale.expires_at>CURRENT_TIMESTAMP)`,
			accountID, item.CreatorID, item.PackageID).Scan(&blocked, &alreadyOwned); err != nil {
			return CheckoutResult{}, err
		}
		if blocked {
			return CheckoutResult{}, ErrMeetingPackageUnavailable
		}
		if alreadyOwned {
			return CheckoutResult{}, ErrMeetingPackageAlreadyOwned
		}
		subtotal += item.PriceMinor
		fingerprintParts = append(fingerprintParts, item.PackageID+":"+fmt.Sprint(item.PriceMinor)+":"+input.Currency)
	}
	tax, err := resolveTaxRule(ctx, tx, taxCountry, "meeting_package", 0)
	if err != nil {
		return CheckoutResult{}, err
	}
	var taxTotal int64
	for _, item := range packages {
		taxTotal += taxAmount(item.PriceMinor, tax.RateBasisPoints)
	}
	fingerprintParts = append(fingerprintParts, "kind:meeting_package", fmt.Sprintf("tax:%s:%s:%d", taxCountry, tax.RuleID, tax.RateBasisPoints))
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

	var orderID string
	if err := tx.QueryRow(ctx, `INSERT INTO commerce.orders(account_id,currency,subtotal_minor,tax_minor,total_minor,cart_fingerprint,expires_at,tax_country,tax_evidence_source)
VALUES($1::uuid,$2,$3,$4,$3::bigint+$4::bigint,$5,CURRENT_TIMESTAMP+INTERVAL '30 minutes',NULLIF($6,'')::char(2),NULLIF($7,'')) RETURNING id::text`,
		accountID, input.Currency, subtotal, taxTotal, fingerprint, taxCountry, taxSource).Scan(&orderID); err != nil {
		return CheckoutResult{}, err
	}
	for _, item := range packages {
		itemTax := taxAmount(item.PriceMinor, tax.RateBasisPoints)
		if _, err := tx.Exec(ctx, `INSERT INTO commerce.order_items(order_id,item_kind,meeting_package_id,seller_account_id,title_snapshot,quantity,unit_price_minor,subtotal_minor,tax_minor,total_minor,tax_rule_id,tax_country_snapshot,tax_name_snapshot,tax_rate_basis_points_snapshot,tax_base_minor)
VALUES($1::uuid,'meeting_package',$2::uuid,$3::uuid,$4,1,$5,$5,$6,$5::bigint+$6::bigint,NULLIF($7,'')::uuid,NULLIF($8,'')::char(2),NULLIF($9,''),$10,$5)`,
			orderID, item.PackageID, item.CreatorID, item.Title, item.PriceMinor, itemTax, tax.RuleID, tax.Country, tax.Name, tax.RateBasisPoints); err != nil {
			return CheckoutResult{}, err
		}
	}
	if err := recordOrderMutation(ctx, tx, accountID, orderID, "CommerceMeetingPackageOrderPrepared", "commerce.order.meeting_package_prepared", map[string]any{"currency": input.Currency, "subtotal_minor": subtotal, "tax_minor": taxTotal, "total_minor": subtotal + taxTotal, "item_count": len(packages)}); err != nil {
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
