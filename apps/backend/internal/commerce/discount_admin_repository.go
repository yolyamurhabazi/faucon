package commerce

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (repository *PostgresRepository) ListDiscountCodes(ctx context.Context, query DiscountCodeAdminQuery) (DiscountCodeAdminPage, error) {
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PerPage < 1 || query.PerPage > 100 {
		query.PerPage = 20
	}
	conditions, arguments := []string{"true"}, []any{}
	if query.Status != "" {
		arguments = append(arguments, query.Status)
		conditions = append(conditions, fmt.Sprintf("discount.status=$%d", len(arguments)))
	}
	if query.Search != "" {
		arguments = append(arguments, "%"+query.Search+"%")
		conditions = append(conditions, fmt.Sprintf("(discount.title ILIKE $%d OR discount.code ILIKE $%d)", len(arguments), len(arguments)))
	}
	where := strings.Join(conditions, " AND ")
	var total int
	if err := repository.pool.QueryRow(ctx, `SELECT count(*)::int FROM commerce.discount_codes discount WHERE `+where, arguments...).Scan(&total); err != nil {
		return DiscountCodeAdminPage{}, err
	}
	arguments = append(arguments, query.PerPage, (query.Page-1)*query.PerPage)
	rows, err := repository.pool.Query(ctx, discountCodeAdminSelect+` WHERE `+where+fmt.Sprintf(` ORDER BY discount.created_at DESC,discount.id DESC LIMIT $%d OFFSET $%d`, len(arguments)-1, len(arguments)), arguments...)
	if err != nil {
		return DiscountCodeAdminPage{}, err
	}
	defer rows.Close()
	items := []DiscountCodeAdmin{}
	for rows.Next() {
		item, err := scanDiscountCodeAdmin(rows)
		if err != nil {
			return DiscountCodeAdminPage{}, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return DiscountCodeAdminPage{}, err
	}
	pages := (total + query.PerPage - 1) / query.PerPage
	if pages < 1 {
		pages = 1
	}
	return DiscountCodeAdminPage{Items: items, Page: query.Page, Pages: pages, Total: total}, nil
}

func (repository *PostgresRepository) CreateDiscountCode(ctx context.Context, actorID, requestID string, input DiscountCodeAdminInput) (DiscountCodeAdmin, error) {
	item, err := offlineMutation(ctx, repository.pool, "commerce.discount.create", actorID, requestID, input, func(tx pgx.Tx) (DiscountCodeAdmin, error) {
		id := uuid.NewString()
		startsAt, _ := time.Parse(time.RFC3339Nano, input.StartsAt)
		expiresAt, _ := time.Parse(time.RFC3339Nano, input.ExpiresAt)
		if _, err := tx.Exec(ctx, `INSERT INTO commerce.discount_codes(id,creator_account_id,title,code,status,discount_type,source,user_scope,currency,percent,amount_minor,max_amount_minor,minimum_order_minor,usage_limit,first_purchase_only,private,starts_at,expires_at) VALUES($1::uuid,$2::uuid,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17::timestamptz,$18::timestamptz)`, id, actorID, input.Title, input.Code, input.Status, input.DiscountType, input.Source, input.UserScope, input.Currency, input.Percent, input.AmountMinor, input.MaxAmountMinor, input.MinimumOrderMinor, input.UsageLimit, input.FirstPurchaseOnly, input.Private, startsAt, expiresAt); err != nil {
			return DiscountCodeAdmin{}, err
		}
		if err := replaceDiscountRelations(ctx, tx, id, input); err != nil {
			return DiscountCodeAdmin{}, err
		}
		if err := recordOfflineMutation(ctx, tx, actorID, "commerce_discount_code", id, "commerce.discount.created", "CommerceDiscountCodeCreated", safeDiscountAudit(input)); err != nil {
			return DiscountCodeAdmin{}, err
		}
		return loadDiscountCodeAdmin(ctx, tx, id)
	})
	if isConstraint(err, "commerce_discount_codes_code_unique_idx") {
		return DiscountCodeAdmin{}, ErrCouponCodeConflict
	}
	return item, err
}

func (repository *PostgresRepository) UpdateDiscountCode(ctx context.Context, actorID, identifier, requestID string, input DiscountCodeAdminInput) (DiscountCodeAdmin, error) {
	item, err := offlineMutation(ctx, repository.pool, "commerce.discount.update", actorID, requestID, struct {
		ID    string                 `json:"id"`
		Input DiscountCodeAdminInput `json:"input"`
	}{identifier, input}, func(tx pgx.Tx) (DiscountCodeAdmin, error) {
		var id string
		var committed int
		err := tx.QueryRow(ctx, `SELECT discount.id::text,(SELECT count(*)::int FROM commerce.discount_redemptions redemption JOIN commerce.orders order_value ON order_value.id=redemption.order_id WHERE redemption.discount_code_id=discount.id AND (redemption.status='captured' OR (redemption.status='reserved' AND order_value.status IN ('pending_payment','processing') AND (order_value.status='processing' OR order_value.expires_at>CURRENT_TIMESTAMP)))) FROM commerce.discount_codes discount WHERE discount.id=$1::uuid FOR UPDATE`, identifier).Scan(&id, &committed)
		if errors.Is(err, pgx.ErrNoRows) {
			return DiscountCodeAdmin{}, ErrNotFound
		}
		if err != nil {
			return DiscountCodeAdmin{}, err
		}
		if input.UsageLimit < committed {
			return DiscountCodeAdmin{}, ErrCouponUsageLimit
		}
		startsAt, _ := time.Parse(time.RFC3339Nano, input.StartsAt)
		expiresAt, _ := time.Parse(time.RFC3339Nano, input.ExpiresAt)
		if _, err := tx.Exec(ctx, `UPDATE commerce.discount_codes SET title=$2,code=$3,status=$4,discount_type=$5,source=$6,user_scope=$7,currency=$8,percent=$9,amount_minor=$10,max_amount_minor=$11,minimum_order_minor=$12,usage_limit=$13,first_purchase_only=$14,private=$15,starts_at=$16::timestamptz,expires_at=$17::timestamptz,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, id, input.Title, input.Code, input.Status, input.DiscountType, input.Source, input.UserScope, input.Currency, input.Percent, input.AmountMinor, input.MaxAmountMinor, input.MinimumOrderMinor, input.UsageLimit, input.FirstPurchaseOnly, input.Private, startsAt, expiresAt); err != nil {
			return DiscountCodeAdmin{}, err
		}
		if err := replaceDiscountRelations(ctx, tx, id, input); err != nil {
			return DiscountCodeAdmin{}, err
		}
		if err := recordOfflineMutation(ctx, tx, actorID, "commerce_discount_code", id, "commerce.discount.updated", "CommerceDiscountCodeUpdated", safeDiscountAudit(input)); err != nil {
			return DiscountCodeAdmin{}, err
		}
		return loadDiscountCodeAdmin(ctx, tx, id)
	})
	if isConstraint(err, "commerce_discount_codes_code_unique_idx") {
		return DiscountCodeAdmin{}, ErrCouponCodeConflict
	}
	return item, err
}

func replaceDiscountRelations(ctx context.Context, tx pgx.Tx, id string, input DiscountCodeAdminInput) error {
	if _, err := tx.Exec(ctx, `DELETE FROM commerce.discount_code_courses WHERE discount_code_id=$1::uuid`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM commerce.discount_code_accounts WHERE discount_code_id=$1::uuid`, id); err != nil {
		return err
	}
	if len(input.CourseIDs) > 0 {
		result, err := tx.Exec(ctx, `INSERT INTO commerce.discount_code_courses(discount_code_id,course_id) SELECT $1::uuid,value::uuid FROM unnest($2::text[]) value JOIN learning.courses course ON course.id=value::uuid`, id, input.CourseIDs)
		if err != nil {
			return err
		}
		if result.RowsAffected() != int64(len(input.CourseIDs)) {
			return ErrCouponIneligible
		}
	}
	if len(input.AccountIDs) > 0 {
		result, err := tx.Exec(ctx, `INSERT INTO commerce.discount_code_accounts(discount_code_id,account_id) SELECT $1::uuid,value::uuid FROM unnest($2::text[]) value JOIN identity.accounts account ON account.id=value::uuid AND account.deleted_at IS NULL`, id, input.AccountIDs)
		if err != nil {
			return err
		}
		if result.RowsAffected() != int64(len(input.AccountIDs)) {
			return ErrCouponIneligible
		}
	}
	return nil
}

func safeDiscountAudit(input DiscountCodeAdminInput) map[string]any {
	return map[string]any{"status": input.Status, "discount_type": input.DiscountType, "source": input.Source, "user_scope": input.UserScope, "currency": input.Currency, "percent": input.Percent, "amount_minor": input.AmountMinor, "max_amount_minor": input.MaxAmountMinor, "minimum_order_minor": input.MinimumOrderMinor, "usage_limit": input.UsageLimit, "first_purchase_only": input.FirstPurchaseOnly, "private": input.Private, "course_count": len(input.CourseIDs), "account_count": len(input.AccountIDs)}
}

const discountCodeAdminSelect = `
SELECT discount.id::text,discount.title,discount.code,discount.status,discount.discount_type,discount.source,
       discount.user_scope,discount.currency,discount.percent,discount.amount_minor,discount.max_amount_minor,
       discount.minimum_order_minor,discount.usage_limit,
       (SELECT count(*)::int FROM commerce.discount_redemptions value WHERE value.discount_code_id=discount.id AND value.status='captured'),
       (SELECT count(*)::int FROM commerce.discount_redemptions value JOIN commerce.orders order_value ON order_value.id=value.order_id WHERE value.discount_code_id=discount.id AND value.status='reserved' AND order_value.status IN ('pending_payment','processing') AND (order_value.status='processing' OR order_value.expires_at>CURRENT_TIMESTAMP)),
       discount.first_purchase_only,discount.private,
       ARRAY(SELECT value.course_id::text FROM commerce.discount_code_courses value WHERE value.discount_code_id=discount.id ORDER BY value.course_id),
       ARRAY(SELECT value.account_id::text FROM commerce.discount_code_accounts value WHERE value.discount_code_id=discount.id ORDER BY value.account_id),
       discount.starts_at,discount.expires_at,discount.created_at
FROM commerce.discount_codes discount`

func loadDiscountCodeAdmin(ctx context.Context, queryer interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, id string) (DiscountCodeAdmin, error) {
	item, err := scanDiscountCodeAdmin(queryer.QueryRow(ctx, discountCodeAdminSelect+` WHERE discount.id=$1::uuid`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return DiscountCodeAdmin{}, ErrNotFound
	}
	return item, err
}

type discountCodeAdminScanner interface{ Scan(...any) error }

func scanDiscountCodeAdmin(row discountCodeAdminScanner) (DiscountCodeAdmin, error) {
	var item DiscountCodeAdmin
	var startsAt, expiresAt, createdAt time.Time
	if err := row.Scan(&item.PublicID, &item.Title, &item.Code, &item.Status, &item.DiscountType, &item.Source,
		&item.UserScope, &item.Currency, &item.Percent, &item.AmountMinor, &item.MaxAmountMinor,
		&item.MinimumOrderMinor, &item.UsageLimit, &item.UsedCount, &item.ReservedCount,
		&item.FirstPurchaseOnly, &item.Private, &item.CourseIDs, &item.AccountIDs,
		&startsAt, &expiresAt, &createdAt); err != nil {
		return DiscountCodeAdmin{}, err
	}
	item.StartsAt, item.ExpiresAt, item.CreatedAt = startsAt.UTC().Format(time.RFC3339Nano), expiresAt.UTC().Format(time.RFC3339Nano), createdAt.UTC().Format(time.RFC3339Nano)
	return item, nil
}
