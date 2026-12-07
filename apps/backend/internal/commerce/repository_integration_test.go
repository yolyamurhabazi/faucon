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

func TestPostgresRepositoryManagesAuthoritativeCourseCart(t *testing.T) {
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
	rows, err := pool.Query(ctx, `SELECT id::text FROM identity.accounts WHERE status = 'active' AND deleted_at IS NULL ORDER BY legacy_id NULLS LAST LIMIT 4`)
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
	if len(accounts) < 4 {
		pool.Close()
		t.Skip("four active accounts are required")
	}
	instructorID, learnerID, secondLearnerID := accounts[0], accounts[1], accounts[2]
	now := time.Now().UTC().Truncate(time.Second)
	legacy := -time.Now().UnixNano()
	suffix := fmt.Sprintf("%d", -legacy)
	keys := []string{}
	newKey := func() string { value := uuid.NewString(); keys = append(keys, value); return value }
	courseIDs, itemIDs := []string{}, []string{}
	t.Cleanup(func() {
		for _, key := range keys {
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.idempotency_keys WHERE idempotency_key = $1`, key)
		}
		for _, itemID := range itemIDs {
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.audit_events WHERE resource_type = 'commerce_cart_item' AND resource_public_id = $1`, itemID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.outbox_events WHERE aggregate_type = 'commerce_cart_item' AND aggregate_id = $1`, itemID)
		}
		for _, courseID := range courseIDs {
			_, _ = pool.Exec(context.Background(), `DELETE FROM commerce.cart_items WHERE course_id = $1::uuid`, courseID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.enrollments WHERE course_id = $1::uuid`, courseID)
		}
		for _, courseID := range courseIDs {
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.courses WHERE id = $1::uuid`, courseID)
		}
		pool.Close()
	})

	insertCourse := func(offset int64, slug, title string, price int64, capacity *int) string {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, `
INSERT INTO learning.courses (legacy_id, creator_id, teacher_id, slug, type, status, capacity, duration_minutes, price_minor, currency, thumbnail, created_at, updated_at)
VALUES ($1, $2::uuid, $2::uuid, $3, 'course', 'active', $4, 30, $5, 'USD', 'store/course.png', $6, $6)
RETURNING id::text`, legacy-offset, instructorID, slug, capacity, price, now).Scan(&id); err != nil {
			t.Fatal(err)
		}
		courseIDs = append(courseIDs, id)
		if _, err := pool.Exec(ctx, `INSERT INTO learning.course_translations (legacy_id, course_id, locale, title) VALUES ($1, $2::uuid, 'fr', $3)`, legacy-offset, id, title); err != nil {
			t.Fatal(err)
		}
		return id
	}
	one := 1
	paidID := insertCourse(1, "qa-cart-paid-"+suffix, "Cours payant panier "+suffix, 12500, nil)
	freeID := insertCourse(2, "qa-cart-free-"+suffix, "Cours gratuit panier "+suffix, 0, nil)
	fullID := insertCourse(3, "qa-cart-full-"+suffix, "Cours complet panier "+suffix, 7500, &one)
	if _, err := pool.Exec(ctx, `INSERT INTO learning.enrollments (account_id, course_id, source_kind, status, access_granted_at, status_changed_at) VALUES ($1::uuid, $2::uuid, 'manual', 'active', $3, $3)`, secondLearnerID, fullID, now); err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool)
	if _, err := repository.AddCourse(ctx, learnerID, freeID, newKey(), "fr"); !errors.Is(err, ErrCourseFree) {
		t.Fatalf("free course was accepted: %v", err)
	}
	if _, err := repository.AddCourse(ctx, instructorID, paidID, newKey(), "fr"); !errors.Is(err, ErrCourseOwner) {
		t.Fatalf("owner course was accepted: %v", err)
	}
	if _, err := repository.AddCourse(ctx, learnerID, fullID, newKey(), "fr"); !errors.Is(err, ErrCourseCapacity) {
		t.Fatalf("full course was accepted: %v", err)
	}

	key := newKey()
	created, err := repository.AddCourse(ctx, learnerID, paidID, key, "fr")
	if err != nil {
		t.Fatal(err)
	}
	itemIDs = append(itemIDs, created.ItemPublicID)
	if !created.Created || created.Cart.ItemCount != 1 || len(created.Cart.Items) != 1 || created.Cart.Items[0].UnitPriceMinor != 12500 || created.Cart.Items[0].Course.Title != "Cours payant panier "+suffix {
		t.Fatalf("unexpected created cart %#v", created)
	}
	if len(created.Cart.Totals) != 1 || created.Cart.Totals[0].Currency != "USD" || created.Cart.Totals[0].SubtotalMinor != 12500 {
		t.Fatalf("unexpected totals %#v", created.Cart.Totals)
	}
	replayed, err := repository.AddCourse(ctx, learnerID, paidID, key, "fr")
	if err != nil || replayed.ItemPublicID != created.ItemPublicID || !replayed.Created {
		t.Fatalf("add replay = %#v, %v", replayed, err)
	}
	duplicate, err := repository.AddCourse(ctx, learnerID, paidID, newKey(), "fr")
	if err != nil || duplicate.Created || duplicate.ItemPublicID != created.ItemPublicID || duplicate.Cart.ItemCount != 1 {
		t.Fatalf("legacy update-or-create semantics failed: %#v, %v", duplicate, err)
	}
	if _, err := repository.AddCourse(ctx, learnerID, freeID, key, "fr"); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("idempotency payload mismatch not refused: %v", err)
	}

	removeKey := newKey()
	removed, err := repository.RemoveItem(ctx, learnerID, created.ItemPublicID, removeKey, "fr")
	if err != nil || !removed.Removed || removed.Cart.ItemCount != 0 {
		t.Fatalf("remove = %#v, %v", removed, err)
	}
	replayedRemoval, err := repository.RemoveItem(ctx, learnerID, created.ItemPublicID, removeKey, "fr")
	if err != nil || !replayedRemoval.Removed || replayedRemoval.Cart.ItemCount != 0 {
		t.Fatalf("remove replay = %#v, %v", replayedRemoval, err)
	}

	var items, events, audits int
	_ = pool.QueryRow(ctx, `SELECT count(*)::int FROM commerce.cart_items WHERE account_id = $1::uuid AND course_id = $2::uuid`, learnerID, paidID).Scan(&items)
	_ = pool.QueryRow(ctx, `SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type = 'commerce_cart_item' AND aggregate_id = $1`, created.ItemPublicID).Scan(&events)
	_ = pool.QueryRow(ctx, `SELECT count(*)::int FROM platform.audit_events WHERE resource_type = 'commerce_cart_item' AND resource_public_id = $1`, created.ItemPublicID).Scan(&audits)
	if items != 0 || events != 2 || audits != 2 {
		t.Fatalf("cart state/events mismatch items=%d events=%d audits=%d", items, events, audits)
	}
}
