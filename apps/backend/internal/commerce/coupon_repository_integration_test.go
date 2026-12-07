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

func TestPostgresRepositoryReservesAndReleasesDiscountCodesAtomically(t *testing.T) {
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
	instructorID, firstLearnerID, secondLearnerID := accounts[0], accounts[1], accounts[2]
	now := time.Now().UTC().Truncate(time.Second)
	suffix := uuid.NewString()[:8]
	code := "QA20_" + suffix
	fullCode := "QA100_" + suffix
	adminCode := "ADMIN_" + suffix
	adminCodeID := ""
	keys, orders, courses := []string{}, []string{}, []string{}
	newKey := func() string { key := uuid.NewString(); keys = append(keys, key); return key }
	t.Cleanup(func() {
		for _, orderID := range orders {
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.audit_events WHERE resource_type='commerce_order' AND resource_public_id=$1`, orderID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.outbox_events WHERE aggregate_type='commerce_order' AND aggregate_id=$1`, orderID)
		}
		for _, key := range keys {
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.idempotency_keys WHERE idempotency_key=$1`, key)
		}
		if adminCodeID != "" {
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.audit_events WHERE resource_type='commerce_discount_code' AND resource_public_id=$1`, adminCodeID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.outbox_events WHERE aggregate_type='commerce_discount_code' AND aggregate_id=$1`, adminCodeID)
		}
		_, _ = pool.Exec(context.Background(), `DELETE FROM commerce.sales WHERE order_id=ANY($1::uuid[])`, orders)
		_, _ = pool.Exec(context.Background(), `DELETE FROM learning.enrollments WHERE course_id=ANY($1::uuid[]) AND account_id IN ($2::uuid,$3::uuid)`, courses, firstLearnerID, secondLearnerID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM commerce.discount_redemptions WHERE discount_code_id IN (SELECT id FROM commerce.discount_codes WHERE code IN ($1,$2))`, code, fullCode)
		if len(orders) > 0 {
			_, _ = pool.Exec(context.Background(), `DELETE FROM commerce.order_items WHERE order_id=ANY($1::uuid[])`, orders)
			_, _ = pool.Exec(context.Background(), `DELETE FROM commerce.orders WHERE id=ANY($1::uuid[])`, orders)
		}
		_, _ = pool.Exec(context.Background(), `DELETE FROM commerce.discount_codes WHERE code IN ($1,$2,$3)`, code, fullCode, adminCode)
		for _, courseID := range courses {
			_, _ = pool.Exec(context.Background(), `DELETE FROM commerce.cart_items WHERE course_id=$1::uuid`, courseID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.course_translations WHERE course_id=$1::uuid`, courseID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.courses WHERE id=$1::uuid`, courseID)
		}
		pool.Close()
	})

	for index, price := range []int64{10000, 5000} {
		var courseID string
		slug := fmt.Sprintf("qa-coupon-%s-%d", suffix, index)
		legacy := -time.Now().UnixNano() - int64(index)
		if err := pool.QueryRow(ctx, `INSERT INTO learning.courses(legacy_id,creator_id,teacher_id,slug,type,status,duration_minutes,price_minor,currency,created_at,updated_at) VALUES($1,$2::uuid,$2::uuid,$3,'course','active',45,$4,'USD',$5,$5) RETURNING id::text`, legacy, instructorID, slug, price, now).Scan(&courseID); err != nil {
			t.Fatal(err)
		}
		courses = append(courses, courseID)
		if _, err := pool.Exec(ctx, `INSERT INTO learning.course_translations(legacy_id,course_id,locale,title) VALUES($1,$2::uuid,'fr',$3)`, legacy, courseID, "Coupon QA "+suffix); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO commerce.cart_items(account_id,course_id) VALUES($1::uuid,$2::uuid),($3::uuid,$2::uuid)`, firstLearnerID, courseID, secondLearnerID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `INSERT INTO commerce.discount_codes(creator_account_id,title,code,discount_type,source,percent,usage_limit,starts_at,expires_at) VALUES($1::uuid,'Coupon QA',$2,'percentage','all',20,1,$3::timestamptz-$4::interval,$3::timestamptz+$4::interval)`, instructorID, code, now, "1 hour"); err != nil {
		t.Fatal(err)
	}
	repository := NewPostgresRepository(pool)
	preview, err := repository.ValidateCoupon(ctx, firstLearnerID, CheckoutInput{Currency: "USD", CouponCode: code}, "fr")
	if err != nil || preview.SubtotalMinor != 15000 || preview.DiscountMinor != 3000 || preview.TotalMinor != 12000 || preview.EligibleItemCount != 2 {
		t.Fatalf("coupon preview = %#v, %v", preview, err)
	}
	created, err := repository.CreateOrder(ctx, firstLearnerID, newKey(), CheckoutInput{Currency: "USD", CouponCode: code}, "fr")
	if err != nil {
		t.Fatal(err)
	}
	orders = append(orders, created.Order.PublicID)
	if created.Order.CouponCode != code || created.Order.SubtotalMinor != 15000 || created.Order.DiscountMinor != 3000 || created.Order.TotalMinor != 12000 || created.Order.Items[0].DiscountMinor+created.Order.Items[1].DiscountMinor != 3000 {
		t.Fatalf("discounted order = %#v", created.Order)
	}
	var reserved int
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM commerce.discount_redemptions WHERE order_id=$1::uuid AND status='reserved' AND discount_minor=3000`, created.Order.PublicID).Scan(&reserved); err != nil || reserved != 1 {
		t.Fatalf("reservation count=%d err=%v", reserved, err)
	}
	if _, err := repository.CreateOrder(ctx, secondLearnerID, newKey(), CheckoutInput{Currency: "USD", CouponCode: code}, "fr"); !errors.Is(err, ErrCouponExhausted) {
		t.Fatalf("usage limit was not enforced: %v", err)
	}
	replacement, err := repository.CreateOrder(ctx, firstLearnerID, newKey(), CheckoutInput{Currency: "USD"}, "fr")
	if err != nil {
		t.Fatal(err)
	}
	orders = append(orders, replacement.Order.PublicID)
	var released int
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM commerce.discount_redemptions WHERE order_id=$1::uuid AND status='released'`, created.Order.PublicID).Scan(&released); err != nil || released != 1 {
		t.Fatalf("release count=%d err=%v", released, err)
	}
	second, err := repository.CreateOrder(ctx, secondLearnerID, newKey(), CheckoutInput{Currency: "USD", CouponCode: code}, "fr")
	if err != nil {
		t.Fatal(err)
	}
	orders = append(orders, second.Order.PublicID)
	if second.Order.TotalMinor != 12000 || second.Order.DiscountMinor != 3000 {
		t.Fatalf("released capacity was not reusable: %#v", second.Order)
	}

	if _, err := pool.Exec(ctx, `INSERT INTO commerce.discount_codes(creator_account_id,title,code,discount_type,source,percent,usage_limit,starts_at,expires_at) VALUES($1::uuid,'Coupon QA intégral',$2,'percentage','all',100,1,$3::timestamptz-$4::interval,$3::timestamptz+$4::interval)`, instructorID, fullCode, now, "1 hour"); err != nil {
		t.Fatal(err)
	}
	complimentary, err := repository.CreateOrder(ctx, firstLearnerID, newKey(), CheckoutInput{Currency: "USD", CouponCode: fullCode}, "fr")
	if err != nil {
		t.Fatal(err)
	}
	orders = append(orders, complimentary.Order.PublicID)
	if complimentary.Order.Status != "paid" || complimentary.Order.TotalMinor != 0 || complimentary.Order.DiscountMinor != 15000 || complimentary.Order.CanPay {
		t.Fatalf("complimentary order = %#v", complimentary.Order)
	}
	var sales, enrollments, cartItems, captured int
	if err := pool.QueryRow(ctx, `SELECT
 (SELECT count(*)::int FROM commerce.sales WHERE order_id=$1::uuid AND payment_method='coupon' AND total_minor=0),
 (SELECT count(*)::int FROM learning.enrollments WHERE account_id=$2::uuid AND course_id=ANY($3::uuid[]) AND source_kind='purchase' AND status='active'),
 (SELECT count(*)::int FROM commerce.cart_items WHERE account_id=$2::uuid AND course_id=ANY($3::uuid[])),
 (SELECT count(*)::int FROM commerce.discount_redemptions WHERE order_id=$1::uuid AND status='captured')`, complimentary.Order.PublicID, firstLearnerID, courses).Scan(&sales, &enrollments, &cartItems, &captured); err != nil {
		t.Fatal(err)
	}
	if sales != 2 || enrollments != 2 || cartItems != 0 || captured != 1 {
		t.Fatalf("complimentary completion sales=%d enrollments=%d cart=%d captured=%d", sales, enrollments, cartItems, captured)
	}

	adminInput := DiscountCodeAdminInput{
		Title: "Coupon administré", Code: adminCode, Status: "active", DiscountType: "percentage", Source: "course", UserScope: "all_users", Currency: "USD",
		Percent: intPointer(15), MinimumOrderMinor: 1000, UsageLimit: 3, Private: true, CourseIDs: []string{courses[0]}, AccountIDs: []string{},
		StartsAt: now.Add(-time.Minute).Format(time.RFC3339Nano), ExpiresAt: now.Add(24 * time.Hour).Format(time.RFC3339Nano),
	}
	createdAdmin, err := repository.CreateDiscountCode(ctx, instructorID, newKey(), adminInput)
	if err != nil || createdAdmin.Code != adminCode || len(createdAdmin.CourseIDs) != 1 || !createdAdmin.Private {
		t.Fatalf("admin discount create=%#v err=%v", createdAdmin, err)
	}
	adminCodeID = createdAdmin.PublicID
	if _, err := repository.CreateDiscountCode(ctx, instructorID, newKey(), adminInput); !errors.Is(err, ErrCouponCodeConflict) {
		t.Fatalf("duplicate admin code = %v", err)
	}
	adminInput.Status, adminInput.UserScope, adminInput.CourseIDs, adminInput.AccountIDs = "inactive", "special_users", []string{courses[1]}, []string{firstLearnerID}
	updatedAdmin, err := repository.UpdateDiscountCode(ctx, instructorID, adminCodeID, newKey(), adminInput)
	if err != nil || updatedAdmin.Status != "inactive" || len(updatedAdmin.CourseIDs) != 1 || updatedAdmin.CourseIDs[0] != courses[1] || len(updatedAdmin.AccountIDs) != 1 || updatedAdmin.AccountIDs[0] != firstLearnerID {
		t.Fatalf("admin discount update=%#v err=%v", updatedAdmin, err)
	}
	page, err := repository.ListDiscountCodes(ctx, DiscountCodeAdminQuery{Search: adminCode, Status: "inactive", Page: 1, PerPage: 20})
	if err != nil || page.Total != 1 || len(page.Items) != 1 || page.Items[0].PublicID != adminCodeID {
		t.Fatalf("admin discount list=%#v err=%v", page, err)
	}
	var leaked int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM platform.audit_events WHERE resource_type='commerce_discount_code' AND resource_public_id=$1 AND changes::text LIKE '%'||$2||'%')+(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='commerce_discount_code' AND aggregate_id=$1 AND (payload::text LIKE '%'||$2||'%' OR metadata::text LIKE '%'||$2||'%'))`, adminCodeID, adminCode).Scan(&leaked); err != nil || leaked != 0 {
		t.Fatalf("private code leaked to audit/outbox count=%d err=%v", leaked, err)
	}
}

func intPointer(value int) *int { return &value }
