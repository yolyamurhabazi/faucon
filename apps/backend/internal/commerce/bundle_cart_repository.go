package commerce

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
)

func (repository *PostgresRepository) AddBundle(ctx context.Context, accountID, identifier, requestID, locale string) (CartMutationResult, error) {
	return retryCartMutation(ctx, func() (CartMutationResult, error) {
		return repository.addBundle(ctx, accountID, identifier, requestID, locale)
	})
}

func (repository *PostgresRepository) addBundle(ctx context.Context, accountID, identifier, requestID, locale string) (CartMutationResult, error) {
	locale = normalizeLocale(locale)
	payload := map[string]string{"bundle_identifier": strings.TrimSpace(identifier), "locale": locale}
	tx, replay, err := repository.beginMutation(ctx, "commerce.cart.bundle.add", requestID, accountID, payload)
	if err != nil || replay != nil {
		if replay != nil {
			return *replay, nil
		}
		return CartMutationResult{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	var bundleID, creatorID, teacherID, status string
	var priceMinor int64
	var private, onlyStudents bool
	var courseCount, publicCourseCount int
	err = tx.QueryRow(ctx, `
SELECT bundle.id::text,bundle.creator_id::text,bundle.teacher_id::text,bundle.status,
       bundle.price_minor,bundle.is_private,bundle.only_for_students,
       (SELECT count(*)::int FROM learning.bundle_courses value WHERE value.bundle_id=bundle.id),
       (SELECT count(*)::int FROM learning.bundle_courses value JOIN learning.courses course ON course.id=value.course_id
        WHERE value.bundle_id=bundle.id AND course.status='active' AND course.deleted_at IS NULL
          AND NOT course.is_private AND NOT course.only_for_students)
FROM learning.bundles bundle
JOIN identity.accounts teacher ON teacher.id=bundle.teacher_id AND teacher.status='active' AND teacher.deleted_at IS NULL
WHERE bundle.deleted_at IS NULL AND (bundle.id::text=$1 OR bundle.slug=$1)
  AND NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE
      (block.blocker_id=$2::uuid AND block.blocked_id=bundle.teacher_id)
      OR (block.blocked_id=$2::uuid AND block.blocker_id=bundle.teacher_id))
FOR UPDATE OF bundle`, strings.TrimSpace(identifier), accountID).Scan(
		&bundleID, &creatorID, &teacherID, &status, &priceMinor, &private, &onlyStudents, &courseCount, &publicCourseCount,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return CartMutationResult{}, ErrNotFound
	}
	if err != nil {
		return CartMutationResult{}, err
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('commerce.cart.bundle:'||$1::text||':'||$2::text,0))`, accountID, bundleID); err != nil {
		return CartMutationResult{}, err
	}
	if status != "active" || private || onlyStudents {
		return CartMutationResult{}, ErrBundleUnavailable
	}
	if accountID == creatorID || accountID == teacherID {
		return CartMutationResult{}, ErrBundleOwner
	}
	if priceMinor <= 0 {
		return CartMutationResult{}, ErrBundleFree
	}
	if courseCount == 0 || publicCourseCount != courseCount {
		return CartMutationResult{}, ErrBundleEmpty
	}
	var alreadyOwned bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commerce.sales WHERE buyer_account_id=$1::uuid AND bundle_id=$2::uuid AND item_kind='bundle' AND status='active')`, accountID, bundleID).Scan(&alreadyOwned); err != nil {
		return CartMutationResult{}, err
	}
	if alreadyOwned {
		return CartMutationResult{}, ErrBundleAlreadyOwned
	}

	var itemID string
	err = tx.QueryRow(ctx, `SELECT id::text FROM commerce.cart_items WHERE account_id=$1::uuid AND bundle_id=$2::uuid`, accountID, bundleID).Scan(&itemID)
	created := false
	if errors.Is(err, pgx.ErrNoRows) {
		var itemCount int
		if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM commerce.cart_items WHERE account_id=$1::uuid`, accountID).Scan(&itemCount); err != nil {
			return CartMutationResult{}, err
		}
		if itemCount >= 50 {
			return CartMutationResult{}, ErrCartLimit
		}
		if err := tx.QueryRow(ctx, `INSERT INTO commerce.cart_items(account_id,item_kind,bundle_id,quantity) VALUES($1::uuid,'bundle',$2::uuid,1) RETURNING id::text`, accountID, bundleID).Scan(&itemID); err != nil {
			return CartMutationResult{}, err
		}
		created = true
		if err := recordCartMutation(ctx, tx, accountID, itemID, "bundle", bundleID, "CommerceCartBundleAdded", "commerce.cart.bundle_added", map[string]any{"item_kind": "bundle"}); err != nil {
			return CartMutationResult{}, err
		}
	} else if err != nil {
		return CartMutationResult{}, err
	}

	cart, err := loadCart(ctx, tx, accountID, locale)
	if err != nil {
		return CartMutationResult{}, err
	}
	result := CartMutationResult{Cart: cart, ItemPublicID: itemID, Created: created}
	statusCode := 200
	if created {
		statusCode = 201
	}
	if err := completeMutation(ctx, tx, "commerce.cart.bundle.add", requestID, statusCode, result); err != nil {
		return CartMutationResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return CartMutationResult{}, err
	}
	return result, nil
}
