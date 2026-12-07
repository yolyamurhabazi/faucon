package commerce

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresRepositoryCreatesImmutableIdempotentOrders(t *testing.T) {
	databaseURL := os.Getenv("LMS_TEST_POSTGRES_URL")
	if databaseURL == "" {
		t.Skip("LMS_TEST_POSTGRES_URL is not configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := pool.Query(ctx, `SELECT id::text FROM identity.accounts WHERE status='active' AND deleted_at IS NULL ORDER BY legacy_id NULLS LAST LIMIT 3`)
	if err != nil {
		t.Fatal(err)
	}
	accounts := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		accounts = append(accounts, id)
	}
	rows.Close()
	if len(accounts) < 3 {
		pool.Close()
		t.Skip("three active accounts are required")
	}
	instructorID, learnerID, unrelatedID := accounts[0], accounts[1], accounts[2]
	now := time.Now().UTC().Truncate(time.Second)
	legacy := -time.Now().UnixNano()
	suffix := fmt.Sprintf("%d", -legacy)
	keys := []string{}
	newKey := func() string { value := uuid.NewString(); keys = append(keys, value); return value }
	courseIDs, orderIDs := []string{}, []string{}
	t.Cleanup(func() {
		for _, key := range keys {
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.idempotency_keys WHERE idempotency_key=$1`, key)
		}
		for _, orderID := range orderIDs {
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.audit_events WHERE resource_type='commerce_order' AND resource_public_id=$1`, orderID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.outbox_events WHERE aggregate_type='commerce_order' AND aggregate_id=$1`, orderID)
		}
		if len(orderIDs) > 0 {
			_, _ = pool.Exec(context.Background(), `DELETE FROM commerce.order_items WHERE order_id = ANY($1::uuid[])`, orderIDs)
			_, _ = pool.Exec(context.Background(), `DELETE FROM commerce.orders WHERE id = ANY($1::uuid[])`, orderIDs)
		}
		for _, courseID := range courseIDs {
			_, _ = pool.Exec(context.Background(), `DELETE FROM commerce.cart_items WHERE course_id=$1::uuid`, courseID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.enrollments WHERE course_id=$1::uuid`, courseID)
		}
		for _, courseID := range courseIDs {
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.courses WHERE id=$1::uuid`, courseID)
		}
		pool.Close()
	})

	insertCourse := func(offset int64, currency string, price int64) string {
		var id string
		slug := fmt.Sprintf("qa-order-%s-%s", stringsLower(currency), suffix)
		if err := pool.QueryRow(ctx, `INSERT INTO learning.courses (legacy_id,creator_id,teacher_id,slug,type,status,duration_minutes,price_minor,currency,created_at,updated_at) VALUES ($1,$2::uuid,$2::uuid,$3,'course','active',45,$4,$5,$6,$6) RETURNING id::text`, legacy-offset, instructorID, slug, price, currency, now).Scan(&id); err != nil {
			t.Fatal(err)
		}
		courseIDs = append(courseIDs, id)
		if _, err := pool.Exec(ctx, `INSERT INTO learning.course_translations (legacy_id,course_id,locale,title) VALUES ($1,$2::uuid,'fr',$3)`, legacy-offset, id, "Commande "+currency+" "+suffix); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO commerce.cart_items (account_id,course_id) VALUES ($1::uuid,$2::uuid)`, learnerID, id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	usdID := insertCourse(1, "USD", 9900)
	_ = insertCourse(2, "EUR", 7300)
	repository := NewPostgresRepository(pool)

	if _, err := repository.CreateOrder(ctx, unrelatedID, newKey(), CheckoutInput{Currency: "USD"}, "fr"); !errors.Is(err, ErrCheckoutEmpty) {
		t.Fatalf("empty cart checkout = %v", err)
	}
	if _, err := repository.CreateOrder(ctx, learnerID, newKey(), CheckoutInput{Currency: "GBP"}, "fr"); !errors.Is(err, ErrCheckoutCurrency) {
		t.Fatalf("missing currency checkout = %v", err)
	}
	key := newKey()
	created, err := repository.CreateOrder(ctx, learnerID, key, CheckoutInput{Currency: "USD"}, "fr")
	if err != nil {
		t.Fatal(err)
	}
	orderIDs = append(orderIDs, created.Order.PublicID)
	if created.Reused || created.Order.Status != "pending_payment" || created.Order.TotalMinor != 9900 || len(created.Order.Items) != 1 || created.Order.Items[0].Title != "Commande USD "+suffix {
		t.Fatalf("unexpected order %#v", created)
	}
	if created.Order.CanPay || len(created.Order.PaymentMethods) != 0 {
		t.Fatalf("unconfigured provider became payable: %#v", created.Order)
	}
	replayed, err := repository.CreateOrder(ctx, learnerID, key, CheckoutInput{Currency: "USD"}, "fr")
	if err != nil || replayed.Order.PublicID != created.Order.PublicID {
		t.Fatalf("exact replay = %#v, %v", replayed, err)
	}
	reused, err := repository.CreateOrder(ctx, learnerID, newKey(), CheckoutInput{Currency: "USD"}, "fr")
	if err != nil || !reused.Reused || reused.Order.PublicID != created.Order.PublicID {
		t.Fatalf("same quote was not reused: %#v, %v", reused, err)
	}
	if _, err := repository.CreateOrder(ctx, learnerID, key, CheckoutInput{Currency: "EUR"}, "fr"); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("changed payload reused key: %v", err)
	}

	if _, err := pool.Exec(ctx, `UPDATE learning.courses SET price_minor=15000 WHERE id=$1::uuid`, usdID); err != nil {
		t.Fatal(err)
	}
	immutable, err := repository.GetOrder(ctx, learnerID, created.Order.PublicID, "fr")
	if err != nil || immutable.TotalMinor != 9900 || immutable.Items[0].UnitPriceMinor != 9900 {
		t.Fatalf("order snapshot changed with catalogue: %#v, %v", immutable, err)
	}
	if _, err := repository.GetOrder(ctx, unrelatedID, created.Order.PublicID, "fr"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("order ownership isolation failed: %v", err)
	}

	eurOrder, err := repository.CreateOrder(ctx, learnerID, newKey(), CheckoutInput{Currency: "EUR"}, "fr")
	if err != nil {
		t.Fatal(err)
	}
	orderIDs = append(orderIDs, eurOrder.Order.PublicID)
	oldOrder, err := repository.GetOrder(ctx, learnerID, created.Order.PublicID, "fr")
	if err != nil || oldOrder.Status != "cancelled" {
		t.Fatalf("prior quote not cancelled: %#v, %v", oldOrder, err)
	}
	var cartItems, enrollments, paymentAttempts, events, audits int
	_ = pool.QueryRow(ctx, `SELECT count(*)::int FROM commerce.cart_items WHERE account_id=$1::uuid`, learnerID).Scan(&cartItems)
	_ = pool.QueryRow(ctx, `SELECT count(*)::int FROM learning.enrollments WHERE account_id=$1::uuid AND course_id = ANY($2::uuid[])`, learnerID, courseIDs).Scan(&enrollments)
	_ = pool.QueryRow(ctx, `SELECT count(*)::int FROM commerce.payment_attempts WHERE order_id = ANY($1::uuid[])`, orderIDs).Scan(&paymentAttempts)
	_ = pool.QueryRow(ctx, `SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='commerce_order' AND aggregate_id = ANY($1::text[])`, orderIDs).Scan(&events)
	_ = pool.QueryRow(ctx, `SELECT count(*)::int FROM platform.audit_events WHERE resource_type='commerce_order' AND resource_public_id = ANY($1::text[])`, orderIDs).Scan(&audits)
	if cartItems != 2 || enrollments != 0 || paymentAttempts != 0 || events != 3 || audits != 3 {
		t.Fatalf("checkout side effects cart=%d enrollments=%d attempts=%d events=%d audits=%d", cartItems, enrollments, paymentAttempts, events, audits)
	}
}

func stringsLower(value string) string {
	if value == "USD" {
		return "usd"
	}
	return "eur"
}
