package commerce

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type couponCourse struct {
	ID         string
	PriceMinor int64
}

type couponEvaluation struct {
	Preview       CouponPreview
	DiscountCode  string
	ItemDiscounts map[string]int64
}

type couponQueryer interface {
	QueryRow(context.Context, string, ...any) pgx.Row
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func (repository *PostgresRepository) ValidateCoupon(ctx context.Context, accountID string, input CheckoutInput, locale string) (CouponPreview, error) {
	_ = normalizeLocale(locale)
	input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
	input.CouponCode = strings.TrimSpace(input.CouponCode)
	if input.CouponCode == "" {
		return CouponPreview{}, ErrCouponInvalid
	}
	rows, err := repository.pool.Query(ctx, `SELECT course.id::text,course.price_minor FROM commerce.cart_items cart JOIN learning.courses course ON course.id=cart.course_id WHERE cart.account_id=$1::uuid AND course.currency=$2 ORDER BY cart.id`, accountID, input.Currency)
	if err != nil {
		return CouponPreview{}, err
	}
	courses := []couponCourse{}
	for rows.Next() {
		var course couponCourse
		if err := rows.Scan(&course.ID, &course.PriceMinor); err != nil {
			rows.Close()
			return CouponPreview{}, err
		}
		courses = append(courses, course)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return CouponPreview{}, err
	}
	rows.Close()
	if len(courses) == 0 {
		return CouponPreview{}, ErrCheckoutEmpty
	}
	evaluation, err := evaluateCoupon(ctx, repository.pool, accountID, input.Currency, input.CouponCode, courses, false)
	if err != nil {
		return CouponPreview{}, err
	}
	return evaluation.Preview, nil
}

func evaluateCoupon(ctx context.Context, queryer couponQueryer, accountID, currency, submittedCode string, courses []couponCourse, lock bool) (couponEvaluation, error) {
	query := `SELECT id::text,title,code,status,discount_type,source,user_scope,currency,percent,amount_minor,max_amount_minor,minimum_order_minor,usage_limit,first_purchase_only,starts_at,expires_at FROM commerce.discount_codes WHERE lower(code)=lower($1)`
	if lock {
		query += ` FOR UPDATE`
	}
	var id, title, code, status, discountType, source, userScope, couponCurrency string
	var percent *int
	var amountMinor, maxAmountMinor *int64
	var minimumOrderMinor int64
	var usageLimit int
	var firstPurchaseOnly bool
	var startsAt, expiresAt time.Time
	err := queryer.QueryRow(ctx, query, submittedCode).Scan(&id, &title, &code, &status, &discountType, &source, &userScope, &couponCurrency, &percent, &amountMinor, &maxAmountMinor, &minimumOrderMinor, &usageLimit, &firstPurchaseOnly, &startsAt, &expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return couponEvaluation{}, ErrCouponInvalid
	}
	if err != nil {
		return couponEvaluation{}, err
	}
	if couponCurrency != currency {
		return couponEvaluation{}, ErrCouponIneligible
	}
	now := time.Now().UTC()
	if status != "active" {
		return couponEvaluation{}, ErrCouponInvalid
	}
	if now.Before(startsAt) || !now.Before(expiresAt) {
		return couponEvaluation{}, ErrCouponExpired
	}
	if userScope == "special_users" {
		var allowed bool
		if err := queryer.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commerce.discount_code_accounts WHERE discount_code_id=$1::uuid AND account_id=$2::uuid)`, id, accountID).Scan(&allowed); err != nil {
			return couponEvaluation{}, err
		}
		if !allowed {
			return couponEvaluation{}, ErrCouponIneligible
		}
	}
	if firstPurchaseOnly {
		var purchased bool
		if err := queryer.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commerce.sales WHERE buyer_account_id=$1::uuid AND status='active')`, accountID).Scan(&purchased); err != nil {
			return couponEvaluation{}, err
		}
		if purchased {
			return couponEvaluation{}, ErrCouponFirstPurchase
		}
	}
	var used int
	if err := queryer.QueryRow(ctx, `SELECT count(*)::int FROM commerce.discount_redemptions redemption JOIN commerce.orders order_value ON order_value.id=redemption.order_id WHERE redemption.discount_code_id=$1::uuid AND (redemption.status='captured' OR (redemption.status='reserved' AND redemption.account_id<>$2::uuid AND order_value.status IN ('pending_payment','processing') AND (order_value.status='processing' OR order_value.expires_at>CURRENT_TIMESTAMP)))`, id, accountID).Scan(&used); err != nil {
		return couponEvaluation{}, err
	}
	if used >= usageLimit {
		return couponEvaluation{}, ErrCouponExhausted
	}
	allowedCourses := map[string]bool{}
	if source == "course" {
		rows, err := queryer.Query(ctx, `SELECT course_id::text FROM commerce.discount_code_courses WHERE discount_code_id=$1::uuid`, id)
		if err != nil {
			return couponEvaluation{}, err
		}
		for rows.Next() {
			var courseID string
			if err := rows.Scan(&courseID); err != nil {
				rows.Close()
				return couponEvaluation{}, err
			}
			allowedCourses[courseID] = true
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return couponEvaluation{}, err
		}
		rows.Close()
	}
	eligible := make([]couponCourse, 0, len(courses))
	var subtotal, eligibleSubtotal int64
	for _, course := range courses {
		subtotal += course.PriceMinor
		if source == "all" || len(allowedCourses) == 0 || allowedCourses[course.ID] {
			eligible = append(eligible, course)
			eligibleSubtotal += course.PriceMinor
		}
	}
	if subtotal < minimumOrderMinor {
		return couponEvaluation{}, ErrCouponMinimum
	}
	if len(eligible) == 0 || eligibleSubtotal <= 0 {
		return couponEvaluation{}, ErrCouponIneligible
	}
	var discount int64
	if discountType == "fixed_amount" && amountMinor != nil {
		discount = *amountMinor
	} else if discountType == "percentage" && percent != nil {
		discount = (eligibleSubtotal/100)*int64(*percent) + (eligibleSubtotal%100)*int64(*percent)/100
	}
	if maxAmountMinor != nil && discount > *maxAmountMinor {
		discount = *maxAmountMinor
	}
	if discount > eligibleSubtotal {
		discount = eligibleSubtotal
	}
	if discount <= 0 {
		return couponEvaluation{}, ErrCouponIneligible
	}
	itemDiscounts := map[string]int64{}
	remaining := discount
	for index, course := range eligible {
		share := remaining
		if index < len(eligible)-1 {
			share = discount * course.PriceMinor / eligibleSubtotal
			if share > course.PriceMinor {
				share = course.PriceMinor
			}
		}
		itemDiscounts[course.ID] = share
		remaining -= share
	}
	return couponEvaluation{
		DiscountCode:  id,
		ItemDiscounts: itemDiscounts,
		Preview:       CouponPreview{PublicID: id, Code: code, Title: title, Currency: currency, SubtotalMinor: subtotal, DiscountMinor: discount, TotalMinor: subtotal - discount, EligibleItemCount: len(eligible), ExpiresAt: expiresAt.UTC().Format(time.RFC3339Nano)},
	}, nil
}
