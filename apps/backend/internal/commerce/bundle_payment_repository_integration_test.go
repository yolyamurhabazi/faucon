package commerce

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestBundleCheckoutPaymentAndRefundManageExactCourseAccess(t *testing.T) {
	databaseURL := os.Getenv("LMS_TEST_POSTGRES_URL")
	if databaseURL == "" {
		t.Skip("LMS_TEST_POSTGRES_URL is not configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	suffix := fmt.Sprint(time.Now().UnixNano())
	adminID, teacherID, buyerID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	bundleID, courseOneID, courseTwoID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	actors := []string{adminID, teacherID, buyerID}
	var orderID, paymentID, paymentAccountID string
	keys := []string{}
	newRequestKey := func() string {
		value := uuid.NewString()
		keys = append(keys, value)
		return value
	}
	legacyBase := -time.Now().UnixNano()

	t.Cleanup(func() {
		background := context.Background()
		if orderID != "" {
			tx, txErr := pool.Begin(background)
			if txErr == nil {
				_, _ = tx.Exec(background, `SET LOCAL lms.allow_ledger_maintenance='true'`)
				_, _ = tx.Exec(background, `DELETE FROM learning.enrollments WHERE source_order_item_id IN (SELECT id FROM commerce.order_items WHERE order_id=$1::uuid)`, orderID)
				_, _ = tx.Exec(background, `DELETE FROM platform.outbox_events WHERE (aggregate_type='commerce_ledger_transaction' AND aggregate_id IN (SELECT id::text FROM commerce.ledger_transactions WHERE (source_type='commerce_order' AND source_id=$1::uuid) OR safe_metadata->>'order_public_id'=$1::text)) OR (aggregate_type='commerce_refund' AND aggregate_id IN (SELECT id::text FROM commerce.refunds WHERE order_id=$1::uuid))`, orderID)
				_, _ = tx.Exec(background, `DELETE FROM commerce.sales WHERE order_id=$1::uuid`, orderID)
				_, _ = tx.Exec(background, `DELETE FROM commerce.ledger_entries WHERE transaction_id IN (SELECT id FROM commerce.ledger_transactions WHERE (source_type='commerce_order' AND source_id=$1::uuid) OR safe_metadata->>'order_public_id'=$1::text)`, orderID)
				_, _ = tx.Exec(background, `DELETE FROM commerce.refunds WHERE order_id=$1::uuid`, orderID)
				_, _ = tx.Exec(background, `DELETE FROM commerce.ledger_transactions WHERE (source_type='commerce_order' AND source_id=$1::uuid) OR safe_metadata->>'order_public_id'=$1::text`, orderID)
				_, _ = tx.Exec(background, `DELETE FROM commerce.ledger_accounts account WHERE NOT EXISTS(SELECT 1 FROM commerce.ledger_entries entry WHERE entry.ledger_account_id=account.id) AND (account.owner_account_id=ANY($1::uuid[]) OR account.purpose='offline_clearing')`, actors)
				_ = tx.Commit(background)
			}
			_, _ = pool.Exec(background, `DELETE FROM commerce.offline_payment_requests WHERE order_id=$1::uuid`, orderID)
			_, _ = pool.Exec(background, `DELETE FROM commerce.payment_attempts WHERE order_id=$1::uuid`, orderID)
			_, _ = pool.Exec(background, `DELETE FROM platform.outbox_events WHERE aggregate_type='commerce_order' AND aggregate_id=$1`, orderID)
			_, _ = pool.Exec(background, `DELETE FROM commerce.order_items WHERE order_id=$1::uuid`, orderID)
			_, _ = pool.Exec(background, `DELETE FROM commerce.orders WHERE id=$1::uuid`, orderID)
		}
		_, _ = pool.Exec(background, `DELETE FROM platform.audit_events WHERE actor_public_id=ANY($1::uuid[])`, actors)
		_, _ = pool.Exec(background, `DELETE FROM platform.outbox_events WHERE aggregate_type IN ('offline_payment_request','offline_payment_account','commerce_cart_item') AND (aggregate_id=$1 OR aggregate_id=$2 OR payload->>'bundle_public_id'=$3)`, paymentID, paymentAccountID, bundleID)
		_, _ = pool.Exec(background, `DELETE FROM platform.idempotency_keys WHERE idempotency_key=ANY($1::text[])`, keys)
		_, _ = pool.Exec(background, `DELETE FROM commerce.cart_items WHERE bundle_id=$1::uuid`, bundleID)
		_, _ = pool.Exec(background, `DELETE FROM learning.enrollments WHERE source_bundle_id=$1::uuid`, bundleID)
		_, _ = pool.Exec(background, `DELETE FROM learning.bundle_courses WHERE bundle_id=$1::uuid`, bundleID)
		_, _ = pool.Exec(background, `DELETE FROM learning.bundle_translations WHERE bundle_id=$1::uuid`, bundleID)
		_, _ = pool.Exec(background, `DELETE FROM learning.bundles WHERE id=$1::uuid`, bundleID)
		_, _ = pool.Exec(background, `DELETE FROM learning.course_translations WHERE course_id=ANY($1::uuid[])`, []string{courseOneID, courseTwoID})
		_, _ = pool.Exec(background, `DELETE FROM learning.courses WHERE id=ANY($1::uuid[])`, []string{courseOneID, courseTwoID})
		if paymentAccountID != "" {
			_, _ = pool.Exec(background, `DELETE FROM commerce.offline_payment_account_translations WHERE account_id=$1::uuid`, paymentAccountID)
			_, _ = pool.Exec(background, `DELETE FROM commerce.offline_payment_accounts WHERE id=$1::uuid`, paymentAccountID)
		}
		_, _ = pool.Exec(background, `DELETE FROM identity.accounts WHERE id=ANY($1::uuid[])`, actors)
	})

	if _, err := pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES
($1::uuid,$2,'Admin bundle QA','active',true),
($3::uuid,$4,'Formateur bundle QA','active',true),
($5::uuid,$6,'Acheteur bundle QA','active',true)`,
		adminID, "bundle-admin-"+suffix+"@example.test",
		teacherID, "bundle-teacher-"+suffix+"@example.test",
		buyerID, "bundle-buyer-"+suffix+"@example.test"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.courses(id,legacy_id,creator_id,teacher_id,slug,type,status,duration_minutes,price_minor,currency,access_days,created_at,updated_at) VALUES
($1::uuid,$2,$5::uuid,$5::uuid,$6,'course','active',30,7000,'USD',90,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP),
($3::uuid,$4,$5::uuid,$5::uuid,$7,'course','active',45,9000,'USD',120,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`,
		courseOneID, legacyBase-1, courseTwoID, legacyBase-2, teacherID, "bundle-course-one-"+suffix, "bundle-course-two-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.course_translations(legacy_id,course_id,locale,title) VALUES
($1,$2::uuid,'fr','Cours bundle un'),($3,$4::uuid,'fr','Cours bundle deux')`, legacyBase-11, courseOneID, legacyBase-12, courseTwoID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.bundles(id,legacy_id,creator_id,teacher_id,slug,status,price_minor,currency,access_days) VALUES($1::uuid,$2,$3::uuid,$3::uuid,$4,'active',12500,'USD',60)`, bundleID, legacyBase-20, teacherID, "bundle-paid-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.bundle_translations(legacy_id,bundle_id,locale,title,summary) VALUES($1,$2::uuid,'fr','Pack carrière QA','Deux cours validés ensemble')`, legacyBase-21, bundleID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.bundle_courses(legacy_id,bundle_id,course_id,creator_id,display_order) VALUES
($1,$2::uuid,$3::uuid,$5::uuid,1),($4,$2::uuid,$6::uuid,$5::uuid,2)`, legacyBase-31, bundleID, courseOneID, legacyBase-32, teacherID, courseTwoID); err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool)
	account, err := repository.CreateOfflinePaymentAccount(ctx, adminID, newRequestKey(), OfflinePaymentAccountCreate{
		Locale: "fr", Title: "Banque bundle QA", Currency: "USD", AccountDetails: map[string]string{"Compte": "QA-BUNDLE"},
	})
	if err != nil {
		t.Fatal(err)
	}
	paymentAccountID = account.PublicID

	addKey := newRequestKey()
	added, err := repository.AddBundle(ctx, buyerID, bundleID, addKey, "fr")
	if err != nil || !added.Created || added.Cart.ItemCount != 1 || len(added.Cart.Items) != 1 || added.Cart.Items[0].Bundle == nil || added.Cart.Items[0].Bundle.CourseCount != 2 {
		t.Fatalf("bundle cart=%#v err=%v", added, err)
	}
	replayed, err := repository.AddBundle(ctx, buyerID, bundleID, addKey, "fr")
	if err != nil || !replayed.Created || replayed.ItemPublicID != added.ItemPublicID {
		t.Fatalf("bundle add replay=%#v err=%v", replayed, err)
	}

	checkout, err := repository.CreateOrder(ctx, buyerID, newRequestKey(), CheckoutInput{Currency: "USD", ItemKind: "bundle"}, "fr")
	if err != nil {
		t.Fatal(err)
	}
	orderID = checkout.Order.PublicID
	if checkout.Order.TotalMinor != 12500 || len(checkout.Order.Items) != 1 || checkout.Order.Items[0].Kind != "bundle" || checkout.Order.Items[0].BundlePublicID != bundleID || checkout.Order.Items[0].BundleSlug == "" || !checkout.Order.CanPay {
		t.Fatalf("bundle checkout=%#v", checkout.Order)
	}

	submitted, err := repository.SubmitOfflinePayment(ctx, buyerID, orderID, newRequestKey(), OfflinePaymentSubmit{
		PaymentAccountID: paymentAccountID,
		ReferenceNumber:  "PAY-BUNDLE-" + suffix,
		PaidAt:           time.Now().UTC().Format(time.RFC3339Nano),
	}, "fr")
	if err != nil || submitted.OfflinePayment == nil || submitted.Status != "processing" {
		t.Fatalf("bundle payment submission=%#v err=%v", submitted, err)
	}
	paymentID = submitted.OfflinePayment.PublicID
	var cartRows int
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM commerce.cart_items WHERE account_id=$1::uuid AND bundle_id=$2::uuid`, buyerID, bundleID).Scan(&cartRows); err != nil || cartRows != 0 {
		t.Fatalf("bundle cart was not cleared rows=%d err=%v", cartRows, err)
	}

	approved, err := repository.ReviewOfflinePayment(ctx, adminID, paymentID, newRequestKey(), OfflinePaymentReview{Decision: "approve"})
	if err != nil || approved.Status != "approved" {
		t.Fatalf("bundle approval=%#v err=%v", approved, err)
	}
	var saleRows, enrollmentRows, linkedRows int
	var courseOneSales, courseTwoSales int64
	if err := pool.QueryRow(ctx, `SELECT
 (SELECT count(*)::int FROM commerce.sales WHERE order_id=$1::uuid AND bundle_id=$2::uuid AND item_kind='bundle' AND status='active'),
 (SELECT count(*)::int FROM learning.enrollments WHERE account_id=$3::uuid AND source_bundle_id=$2::uuid AND source_kind='bundle' AND status='active'),
 (SELECT count(*)::int FROM learning.enrollments enrollment JOIN commerce.order_items item ON item.id=enrollment.source_order_item_id WHERE item.order_id=$1::uuid AND enrollment.source_bundle_id=$2::uuid),
 (SELECT sales_count FROM learning.courses WHERE id=$4::uuid),
 (SELECT sales_count FROM learning.courses WHERE id=$5::uuid)`, orderID, bundleID, buyerID, courseOneID, courseTwoID).Scan(&saleRows, &enrollmentRows, &linkedRows, &courseOneSales, &courseTwoSales); err != nil {
		t.Fatal(err)
	}
	if saleRows != 1 || enrollmentRows != 2 || linkedRows != 2 || courseOneSales != 1 || courseTwoSales != 1 {
		t.Fatalf("bundle access sale=%d enrollments=%d linked=%d course sales=%d/%d", saleRows, enrollmentRows, linkedRows, courseOneSales, courseTwoSales)
	}
	var wrongExpiry int
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM learning.enrollments WHERE source_bundle_id=$1::uuid AND (access_expires_at<CURRENT_TIMESTAMP+INTERVAL '59 days' OR access_expires_at>CURRENT_TIMESTAMP+INTERVAL '61 days')`, bundleID).Scan(&wrongExpiry); err != nil || wrongExpiry != 0 {
		t.Fatalf("bundle access duration mismatch count=%d err=%v", wrongExpiry, err)
	}
	purchases, err := repository.ListPurchases(ctx, PurchaseQuery{AccountID: buyerID, Status: "active", Locale: "fr", Page: 1, PerPage: 12})
	if err != nil || purchases.Total != 1 || len(purchases.Items) != 1 || purchases.Items[0].ItemKind != "bundle" || purchases.Items[0].BundleID != bundleID || purchases.Items[0].BundleTitle != "Pack carrière QA" {
		t.Fatalf("bundle purchases=%#v err=%v", purchases, err)
	}

	refundedAt := time.Now().UTC().Format(time.RFC3339Nano)
	refund, err := repository.RefundOfflinePayment(ctx, adminID, paymentID, newRequestKey(), OfflineRefundCreate{
		ReferenceNumber: "REF-BUNDLE-" + suffix,
		Reason:          "Remboursement du pack QA",
		RefundedAt:      refundedAt,
	})
	if err != nil || refund.Status != "completed" || refund.AmountMinor != 12500 {
		t.Fatalf("bundle refund=%#v err=%v", refund, err)
	}
	var refundedSales, revokedEnrollments int
	if err := pool.QueryRow(ctx, `SELECT
 (SELECT count(*)::int FROM commerce.sales WHERE order_id=$1::uuid AND bundle_id=$2::uuid AND status='refunded'),
 (SELECT count(*)::int FROM learning.enrollments WHERE account_id=$3::uuid AND source_bundle_id=$2::uuid AND status='revoked'),
 (SELECT sales_count FROM learning.courses WHERE id=$4::uuid),
 (SELECT sales_count FROM learning.courses WHERE id=$5::uuid)`, orderID, bundleID, buyerID, courseOneID, courseTwoID).Scan(&refundedSales, &revokedEnrollments, &courseOneSales, &courseTwoSales); err != nil {
		t.Fatal(err)
	}
	if refundedSales != 1 || revokedEnrollments != 2 || courseOneSales != 0 || courseTwoSales != 0 {
		t.Fatalf("bundle refund projection sales=%d revoked=%d course sales=%d/%d", refundedSales, revokedEnrollments, courseOneSales, courseTwoSales)
	}
}
