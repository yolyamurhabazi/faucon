package commerce

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
)

func (repository *PostgresRepository) AddMeetingPackage(ctx context.Context, accountID, identifier, requestID, locale string) (CartMutationResult, error) {
	return retryCartMutation(ctx, func() (CartMutationResult, error) {
		return repository.addMeetingPackage(ctx, accountID, identifier, requestID, locale)
	})
}

func (repository *PostgresRepository) addMeetingPackage(ctx context.Context, accountID, identifier, requestID, locale string) (CartMutationResult, error) {
	locale = normalizeLocale(locale)
	payload := map[string]string{"meeting_package_identifier": strings.TrimSpace(identifier), "locale": locale}
	tx, replay, err := repository.beginMutation(ctx, "commerce.cart.meeting_package.add", requestID, accountID, payload)
	if err != nil || replay != nil {
		if replay != nil {
			return *replay, nil
		}
		return CartMutationResult{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	var packageID, creatorID string
	var priceMinor int64
	err = tx.QueryRow(ctx, `
SELECT package.id::text,package.creator_id::text,
       (COALESCE(package.price_minor,0)*(100-COALESCE(package.discount_percent,0))/100)::bigint
FROM learning.meeting_packages package
JOIN identity.accounts creator ON creator.id=package.creator_id
WHERE package.id::text=$1 AND package.enabled
  AND creator.status='active' AND creator.deleted_at IS NULL
  AND (NOT creator.banned OR creator.banned_from IS NOT NULL AND creator.banned_from>CURRENT_TIMESTAMP OR creator.banned_until IS NOT NULL AND creator.banned_until<=CURRENT_TIMESTAMP)
FOR UPDATE OF package`, strings.TrimSpace(identifier)).Scan(&packageID, &creatorID, &priceMinor)
	if errors.Is(err, pgx.ErrNoRows) {
		return CartMutationResult{}, ErrNotFound
	}
	if err != nil {
		return CartMutationResult{}, err
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('commerce.cart.meeting-package:'||$1::text||':'||$2::text,0))`, accountID, packageID); err != nil {
		return CartMutationResult{}, err
	}
	if accountID == creatorID {
		return CartMutationResult{}, ErrMeetingPackageOwner
	}
	if priceMinor <= 0 {
		return CartMutationResult{}, ErrMeetingPackageFree
	}
	var blocked, alreadyOwned bool
	if err := tx.QueryRow(ctx, `SELECT
  EXISTS(SELECT 1 FROM professional.blocks block WHERE
      (block.blocker_id=$1::uuid AND block.blocked_id=$2::uuid)
      OR (block.blocked_id=$1::uuid AND block.blocker_id=$2::uuid)),
  EXISTS(SELECT 1 FROM learning.meeting_package_sales sale
      WHERE sale.learner_id=$1::uuid AND sale.meeting_package_id=$3::uuid AND sale.expires_at>CURRENT_TIMESTAMP)`,
		accountID, creatorID, packageID).Scan(&blocked, &alreadyOwned); err != nil {
		return CartMutationResult{}, err
	}
	if blocked {
		return CartMutationResult{}, ErrMeetingPackageUnavailable
	}
	if alreadyOwned {
		return CartMutationResult{}, ErrMeetingPackageAlreadyOwned
	}

	var itemID string
	err = tx.QueryRow(ctx, `SELECT id::text FROM commerce.cart_items WHERE account_id=$1::uuid AND meeting_package_id=$2::uuid`, accountID, packageID).Scan(&itemID)
	created := false
	if errors.Is(err, pgx.ErrNoRows) {
		var itemCount int
		if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM commerce.cart_items WHERE account_id=$1::uuid`, accountID).Scan(&itemCount); err != nil {
			return CartMutationResult{}, err
		}
		if itemCount >= 50 {
			return CartMutationResult{}, ErrCartLimit
		}
		if err := tx.QueryRow(ctx, `INSERT INTO commerce.cart_items(account_id,item_kind,meeting_package_id,quantity) VALUES($1::uuid,'meeting_package',$2::uuid,1) RETURNING id::text`, accountID, packageID).Scan(&itemID); err != nil {
			return CartMutationResult{}, err
		}
		created = true
		if err := recordCartMutation(ctx, tx, accountID, itemID, "meeting_package", packageID, "CommerceCartMeetingPackageAdded", "commerce.cart.meeting_package_added", map[string]any{"item_kind": "meeting_package"}); err != nil {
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
	status := 200
	if created {
		status = 201
	}
	if err := completeMutation(ctx, tx, "commerce.cart.meeting_package.add", requestID, status, result); err != nil {
		return CartMutationResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return CartMutationResult{}, err
	}
	return result, nil
}
