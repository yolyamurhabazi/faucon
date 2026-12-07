package commerce

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
)

func (repository *PostgresRepository) AddProduct(ctx context.Context, accountID, identifier string, quantity int, requestID, locale string) (CartMutationResult, error) {
	return retryCartMutation(ctx, func() (CartMutationResult, error) {
		return repository.addProduct(ctx, accountID, identifier, quantity, requestID, locale)
	})
}

func (repository *PostgresRepository) addProduct(ctx context.Context, accountID, identifier string, quantity int, requestID, locale string) (CartMutationResult, error) {
	if quantity < 1 || quantity > 99 {
		return CartMutationResult{}, ErrProductQuantity
	}
	locale = normalizeLocale(locale)
	payload := map[string]any{"product_identifier": strings.TrimSpace(identifier), "quantity": quantity, "locale": locale}
	tx, replay, err := repository.beginMutation(ctx, "commerce.cart.product.add", requestID, accountID, payload)
	if err != nil || replay != nil {
		if replay != nil {
			return *replay, nil
		}
		return CartMutationResult{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	var productID, creatorID, productType string
	var unlimited bool
	var inventory *int
	var sold int
	var priceMinor int64
	err = tx.QueryRow(ctx, `
SELECT id::text,creator_account_id::text,product_type,unlimited_inventory,inventory,sold_quantity,price_minor
FROM commerce.products
WHERE deleted_at IS NULL AND status='active' AND ordering_enabled
  AND (id::text=$1 OR slug=$1)
FOR UPDATE`, strings.TrimSpace(identifier)).Scan(&productID, &creatorID, &productType, &unlimited, &inventory, &sold, &priceMinor)
	if errors.Is(err, pgx.ErrNoRows) {
		return CartMutationResult{}, ErrNotFound
	}
	if err != nil {
		return CartMutationResult{}, err
	}
	if creatorID == accountID {
		return CartMutationResult{}, ErrProductOwner
	}
	if priceMinor <= 0 {
		return CartMutationResult{}, ErrProductFree
	}
	if productType == "virtual" {
		if err := ensureVirtualProductNotOwned(ctx, tx, accountID, productID); err != nil {
			return CartMutationResult{}, err
		}
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('commerce.cart.product:'||$1::text||':'||$2::text,0))`, accountID, productID); err != nil {
		return CartMutationResult{}, err
	}
	if err := ensureProductInventory(ctx, tx, productID, accountID, unlimited, inventory, sold, quantity); err != nil {
		return CartMutationResult{}, err
	}

	var itemID string
	var previous int
	err = tx.QueryRow(ctx, `SELECT id::text,quantity FROM commerce.cart_items WHERE account_id=$1::uuid AND product_id=$2::uuid FOR UPDATE`, accountID, productID).Scan(&itemID, &previous)
	created, updated := false, false
	if errors.Is(err, pgx.ErrNoRows) {
		var itemCount int
		if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM commerce.cart_items WHERE account_id=$1::uuid`, accountID).Scan(&itemCount); err != nil {
			return CartMutationResult{}, err
		}
		if itemCount >= 50 {
			return CartMutationResult{}, ErrCartLimit
		}
		if err := tx.QueryRow(ctx, `INSERT INTO commerce.cart_items(account_id,item_kind,product_id,quantity) VALUES($1::uuid,'product',$2::uuid,$3) RETURNING id::text`, accountID, productID, quantity).Scan(&itemID); err != nil {
			return CartMutationResult{}, err
		}
		created = true
	} else if err != nil {
		return CartMutationResult{}, err
	} else if previous != quantity {
		if _, err := tx.Exec(ctx, `UPDATE commerce.cart_items SET quantity=$3,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid AND account_id=$2::uuid`, itemID, accountID, quantity); err != nil {
			return CartMutationResult{}, err
		}
		updated = true
	}
	if created || updated {
		if err := recordCartMutation(ctx, tx, accountID, itemID, "product", productID, "CommerceCartProductChanged", "commerce.cart.product_changed", map[string]any{"item_kind": "product", "quantity": quantity, "previous_quantity": previous, "created": created}); err != nil {
			return CartMutationResult{}, err
		}
	}
	cart, err := loadCart(ctx, tx, accountID, locale)
	if err != nil {
		return CartMutationResult{}, err
	}
	result := CartMutationResult{Cart: cart, ItemPublicID: itemID, Created: created, Updated: updated}
	status := 200
	if created {
		status = 201
	}
	if err := completeMutation(ctx, tx, "commerce.cart.product.add", requestID, status, result); err != nil {
		return CartMutationResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return CartMutationResult{}, err
	}
	return result, nil
}

func (repository *PostgresRepository) UpdateItemQuantity(ctx context.Context, accountID, itemID string, quantity int, requestID, locale string) (CartMutationResult, error) {
	var itemKind string
	err := repository.pool.QueryRow(ctx, `SELECT item_kind FROM commerce.cart_items WHERE id=$1::uuid AND account_id=$2::uuid`, itemID, accountID).Scan(&itemKind)
	if errors.Is(err, pgx.ErrNoRows) {
		return CartMutationResult{}, ErrNotFound
	}
	if err != nil {
		return CartMutationResult{}, err
	}
	if itemKind == "event_ticket" {
		return retryCartMutation(ctx, func() (CartMutationResult, error) {
			return repository.updateEventTicketQuantity(ctx, accountID, itemID, quantity, requestID, locale)
		})
	}
	if itemKind != "product" {
		return CartMutationResult{}, ErrNotFound
	}
	return retryCartMutation(ctx, func() (CartMutationResult, error) {
		return repository.updateItemQuantity(ctx, accountID, itemID, quantity, requestID, locale)
	})
}

func (repository *PostgresRepository) updateItemQuantity(ctx context.Context, accountID, itemID string, quantity int, requestID, locale string) (CartMutationResult, error) {
	if quantity < 1 || quantity > 99 {
		return CartMutationResult{}, ErrProductQuantity
	}
	locale = normalizeLocale(locale)
	payload := map[string]any{"item_public_id": strings.TrimSpace(itemID), "quantity": quantity, "locale": locale}
	tx, replay, err := repository.beginMutation(ctx, "commerce.cart.product.quantity", requestID, accountID, payload)
	if err != nil || replay != nil {
		if replay != nil {
			return *replay, nil
		}
		return CartMutationResult{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	var productID, productType string
	var previous, sold int
	var unlimited bool
	var inventory *int
	err = tx.QueryRow(ctx, `
SELECT product.id::text,product.product_type,item.quantity,product.unlimited_inventory,product.inventory,product.sold_quantity
FROM commerce.cart_items item
JOIN commerce.products product ON product.id=item.product_id
WHERE item.id=$1::uuid AND item.account_id=$2::uuid AND item.item_kind='product'
  AND product.deleted_at IS NULL AND product.status='active' AND product.ordering_enabled
FOR UPDATE OF item,product`, itemID, accountID).Scan(&productID, &productType, &previous, &unlimited, &inventory, &sold)
	if errors.Is(err, pgx.ErrNoRows) {
		return CartMutationResult{}, ErrNotFound
	}
	if err != nil {
		return CartMutationResult{}, err
	}
	if productType == "virtual" {
		if err := ensureVirtualProductNotOwned(ctx, tx, accountID, productID); err != nil {
			return CartMutationResult{}, err
		}
	}
	if err := ensureProductInventory(ctx, tx, productID, accountID, unlimited, inventory, sold, quantity); err != nil {
		return CartMutationResult{}, err
	}
	updated := previous != quantity
	if updated {
		if _, err := tx.Exec(ctx, `UPDATE commerce.cart_items SET quantity=$3,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid AND account_id=$2::uuid`, itemID, accountID, quantity); err != nil {
			return CartMutationResult{}, err
		}
		if err := recordCartMutation(ctx, tx, accountID, itemID, "product", productID, "CommerceCartProductQuantityChanged", "commerce.cart.product_quantity_changed", map[string]any{"item_kind": "product", "quantity": quantity, "previous_quantity": previous}); err != nil {
			return CartMutationResult{}, err
		}
	}
	cart, err := loadCart(ctx, tx, accountID, locale)
	if err != nil {
		return CartMutationResult{}, err
	}
	result := CartMutationResult{Cart: cart, ItemPublicID: itemID, Updated: updated}
	if err := completeMutation(ctx, tx, "commerce.cart.product.quantity", requestID, 200, result); err != nil {
		return CartMutationResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return CartMutationResult{}, err
	}
	return result, nil
}

func ensureProductInventory(ctx context.Context, tx pgx.Tx, productID, accountID string, unlimited bool, inventory *int, sold, requested int) error {
	if unlimited {
		return nil
	}
	if inventory == nil {
		return ErrProductInventory
	}
	var reserved int
	if err := tx.QueryRow(ctx, `SELECT COALESCE(sum(quantity),0)::int FROM commerce.inventory_reservations WHERE product_id=$1::uuid AND account_id<>$2::uuid AND (status='held' OR (status='active' AND expires_at>CURRENT_TIMESTAMP))`, productID, accountID).Scan(&reserved); err != nil {
		return err
	}
	if *inventory-sold-reserved < requested {
		return ErrProductInventory
	}
	return nil
}

func ensureVirtualProductNotOwned(ctx context.Context, tx pgx.Tx, accountID, productID string) error {
	var owned bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commerce.product_entitlements WHERE account_id=$1::uuid AND product_id=$2::uuid AND status='active' AND (expires_at IS NULL OR expires_at>CURRENT_TIMESTAMP))`, accountID, productID).Scan(&owned); err != nil {
		return err
	}
	if owned {
		return ErrProductAlreadyOwned
	}
	return nil
}
