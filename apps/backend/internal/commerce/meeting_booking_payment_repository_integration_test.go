package commerce

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	meetingbookings "lms.local/platform/internal/meetingbookings"
)

func TestMeetingBookingCheckoutPaymentRefundAndRejectionAreAtomic(t *testing.T) {
	databaseURL := os.Getenv("LMS_TEST_POSTGRES_URL")
	if databaseURL == "" {
		t.Skip("LMS_TEST_POSTGRES_URL is not configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
	adminID, teacherID, buyerID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	meetingID, slotID := uuid.NewString(), uuid.NewString()
	username := "paid-meeting-" + suffix
	actors := []string{adminID, teacherID, buyerID}
	keys, bookingIDs, orderIDs := []string{}, []string{}, []string{}
	paymentAccountID := ""
	newKey := func() string { value := uuid.NewString(); keys = append(keys, value); return value }

	t.Cleanup(func() {
		background := context.Background()
		for _, orderID := range orderIDs {
			tx, txErr := pool.Begin(background)
			if txErr == nil {
				_, _ = tx.Exec(background, `SET LOCAL lms.allow_ledger_maintenance='true'`)
				_, _ = tx.Exec(background, `DELETE FROM commerce.tax_document_lines WHERE document_id IN (SELECT id FROM commerce.tax_documents WHERE order_id=$1::uuid)`, orderID)
				_, _ = tx.Exec(background, `DELETE FROM commerce.tax_documents WHERE order_id=$1::uuid`, orderID)
				_, _ = tx.Exec(background, `DELETE FROM platform.outbox_events WHERE (aggregate_type IN ('commerce_ledger_transaction','commerce_refund') AND (payload->>'order_public_id'=$1 OR aggregate_id IN (SELECT id::text FROM commerce.refunds WHERE order_id=$1::uuid)))`, orderID)
				_, _ = tx.Exec(background, `DELETE FROM commerce.sales WHERE order_id=$1::uuid`, orderID)
				_, _ = tx.Exec(background, `DELETE FROM commerce.ledger_entries WHERE transaction_id IN (SELECT id FROM commerce.ledger_transactions WHERE (source_type='commerce_order' AND source_id=$1::uuid) OR safe_metadata->>'order_public_id'=$1)`, orderID)
				_, _ = tx.Exec(background, `DELETE FROM commerce.refunds WHERE order_id=$1::uuid`, orderID)
				_, _ = tx.Exec(background, `DELETE FROM commerce.ledger_transactions WHERE (source_type='commerce_order' AND source_id=$1::uuid) OR safe_metadata->>'order_public_id'=$1`, orderID)
				_, _ = tx.Exec(background, `DELETE FROM commerce.ledger_accounts account WHERE NOT EXISTS(SELECT 1 FROM commerce.ledger_entries entry WHERE entry.ledger_account_id=account.id) AND (account.owner_account_id=ANY($1::uuid[]) OR account.purpose='offline_clearing')`, actors)
				_ = tx.Commit(background)
			}
			_, _ = pool.Exec(background, `DELETE FROM commerce.offline_payment_requests WHERE order_id=$1::uuid`, orderID)
			_, _ = pool.Exec(background, `DELETE FROM commerce.payment_attempts WHERE order_id=$1::uuid`, orderID)
			_, _ = pool.Exec(background, `DELETE FROM platform.outbox_events WHERE aggregate_type='commerce_order' AND aggregate_id=$1`, orderID)
			_, _ = pool.Exec(background, `DELETE FROM commerce.order_items WHERE order_id=$1::uuid`, orderID)
			_, _ = pool.Exec(background, `DELETE FROM commerce.orders WHERE id=$1::uuid`, orderID)
		}
		_, _ = pool.Exec(background, `DELETE FROM commerce.cart_items WHERE account_id=$1::uuid`, buyerID)
		_, _ = pool.Exec(background, `DELETE FROM platform.idempotency_keys WHERE idempotency_key=ANY($1::text[]) OR owner_public_id=$2::uuid`, keys, buyerID)
		_, _ = pool.Exec(background, `DELETE FROM platform.outbox_events WHERE aggregate_type='meeting_booking' AND aggregate_id=ANY($1::text[])`, bookingIDs)
		_, _ = pool.Exec(background, `DELETE FROM platform.audit_events WHERE actor_public_id=ANY($1::uuid[])`, actors)
		_, _ = pool.Exec(background, `DELETE FROM learning.meeting_bookings WHERE id=ANY($1::uuid[])`, bookingIDs)
		_, _ = pool.Exec(background, `DELETE FROM learning.instructor_meeting_times WHERE id=$1::uuid`, slotID)
		_, _ = pool.Exec(background, `DELETE FROM learning.instructor_meetings WHERE id=$1::uuid`, meetingID)
		if paymentAccountID != "" {
			_, _ = pool.Exec(background, `DELETE FROM commerce.offline_payment_account_translations WHERE account_id=$1::uuid`, paymentAccountID)
			_, _ = pool.Exec(background, `DELETE FROM commerce.offline_payment_accounts WHERE id=$1::uuid`, paymentAccountID)
		}
		_, _ = pool.Exec(background, `DELETE FROM identity.accounts WHERE id=ANY($1::uuid[])`, actors)
	})

	if _, err = pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,username,status,contact_verified,banned) VALUES
($1::uuid,$2,'Admin rendez-vous QA',$3,'active',true,false),($4::uuid,$5,'Mentor rendez-vous QA',$6,'active',true,false),($7::uuid,$8,'Apprenant rendez-vous QA',$9,'active',true,false)`,
		adminID, "booking-admin-"+suffix+"@example.test", "booking-admin-"+suffix,
		teacherID, "booking-teacher-"+suffix+"@example.test", username,
		buyerID, "booking-buyer-"+suffix+"@example.test", "booking-buyer-"+suffix); err != nil {
		t.Fatal(err)
	}
	date := time.Now().UTC().AddDate(0, 0, 2)
	if _, err = pool.Exec(ctx, `INSERT INTO learning.instructor_meetings(id,creator_id,currency,online_amount_minor,in_person,group_meeting,disabled,created_at) VALUES($1::uuid,$2::uuid,'USD',6000,false,false,false,CURRENT_TIMESTAMP)`, meetingID, teacherID); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO learning.instructor_meeting_times(id,meeting_id,meeting_type,day_label,time_label,starts_at,ends_at,created_at) VALUES($1::uuid,$2::uuid,'online',$3,'09:00-10:00','09:00','10:00',CURRENT_TIMESTAMP)`, slotID, meetingID, strings.ToLower(date.Weekday().String())); err != nil {
		t.Fatal(err)
	}

	commerceRepository := NewPostgresRepository(pool)
	paymentAccount, err := commerceRepository.CreateOfflinePaymentAccount(ctx, adminID, newKey(), OfflinePaymentAccountCreate{Locale: "fr", Title: "Banque rendez-vous QA", Currency: "USD", AccountDetails: map[string]string{"Compte": "QA-BOOKING"}})
	if err != nil {
		t.Fatal(err)
	}
	paymentAccountID = paymentAccount.PublicID
	bookingRepository := meetingbookings.NewPostgresRepository(pool, "http://lms.test", "integration-test-meeting-access-encryption-secret")

	reserve := func(day time.Time) meetingbookings.ReserveResult {
		result, reserveErr := bookingRepository.Reserve(ctx, meetingbookings.ReserveCommand{ActorID: buyerID, Username: username, SlotID: slotID, Date: day.Format("2006-01-02"), MeetingType: "online", ParticipantCount: 1, Description: "Payment lifecycle", IdempotencyKey: newKey()})
		if reserveErr != nil {
			t.Fatal(reserveErr)
		}
		bookingIDs = append(bookingIDs, result.BookingPublicID)
		return result
	}
	pay := func(reservation meetingbookings.ReserveResult, decision string) (string, string) {
		checkout, checkoutErr := commerceRepository.CreateOrder(ctx, buyerID, newKey(), CheckoutInput{Currency: "USD", ItemKind: "meeting_booking"}, "fr")
		if checkoutErr != nil {
			t.Fatal(checkoutErr)
		}
		orderIDs = append(orderIDs, checkout.Order.PublicID)
		if checkout.Order.TotalMinor != reservation.AmountMinor || len(checkout.Order.Items) != 1 || checkout.Order.Items[0].MeetingBookingID != reservation.BookingPublicID {
			t.Fatalf("unexpected meeting checkout %#v", checkout.Order)
		}
		submitted, submitErr := commerceRepository.SubmitOfflinePayment(ctx, buyerID, checkout.Order.PublicID, newKey(), OfflinePaymentSubmit{PaymentAccountID: paymentAccountID, ReferenceNumber: "PAY-BOOKING-" + uuid.NewString(), PaidAt: time.Now().UTC().Format(time.RFC3339Nano)}, "fr")
		if submitErr != nil || submitted.OfflinePayment == nil || submitted.Status != "processing" {
			t.Fatalf("submit=%#v error=%v", submitted, submitErr)
		}
		paymentID := submitted.OfflinePayment.PublicID
		reviewed, reviewErr := commerceRepository.ReviewOfflinePayment(ctx, adminID, paymentID, newKey(), OfflinePaymentReview{Decision: decision, Reason: map[bool]string{true: "Evidence rejected"}[decision == "reject"]})
		if reviewErr != nil || reviewed.Status != map[string]string{"approve": "approved", "reject": "rejected"}[decision] {
			t.Fatalf("review=%#v error=%v", reviewed, reviewErr)
		}
		return checkout.Order.PublicID, paymentID
	}

	first := reserve(date)
	orderID, paymentID := pay(first, "approve")
	var status string
	var saleID *string
	var reservedAt *time.Time
	if err = pool.QueryRow(ctx, `SELECT status,sale_id::text,reserved_at FROM learning.meeting_bookings WHERE id=$1::uuid`, first.BookingPublicID).Scan(&status, &saleID, &reservedAt); err != nil {
		t.Fatal(err)
	}
	if status != "pending" || saleID == nil || reservedAt == nil {
		t.Fatalf("captured booking status=%s sale=%v reserved=%v", status, saleID, reservedAt)
	}
	purchases, err := commerceRepository.ListPurchases(ctx, PurchaseQuery{AccountID: buyerID, Status: "active", Locale: "fr", Page: 1, PerPage: 12})
	if err != nil || purchases.Total != 1 || len(purchases.Items) != 1 || purchases.Items[0].MeetingBookingID != first.BookingPublicID || !strings.Contains(purchases.Items[0].MeetingBookingTitle, "Mentor rendez-vous QA") {
		t.Fatalf("meeting purchase=%#v error=%v", purchases, err)
	}
	refunded, err := commerceRepository.RefundOfflinePayment(ctx, adminID, paymentID, newKey(), OfflineRefundCreate{ReferenceNumber: "REF-BOOKING-" + suffix, Reason: "Rendez-vous annulé QA", RefundedAt: time.Now().UTC().Format(time.RFC3339Nano)})
	if err != nil || refunded.Status != "completed" || refunded.AmountMinor != first.AmountMinor {
		t.Fatalf("refund=%#v error=%v", refunded, err)
	}
	if err = pool.QueryRow(ctx, `SELECT status FROM learning.meeting_bookings WHERE id=$1::uuid`, first.BookingPublicID).Scan(&status); err != nil || status != "canceled" {
		t.Fatalf("refunded booking status=%s error=%v", status, err)
	}
	var refundedSales int
	if err = pool.QueryRow(ctx, `SELECT count(*)::int FROM commerce.sales WHERE order_id=$1::uuid AND meeting_booking_id=$2::uuid AND status='refunded'`, orderID, first.BookingPublicID).Scan(&refundedSales); err != nil || refundedSales != 1 {
		t.Fatalf("refunded sale rows=%d error=%v", refundedSales, err)
	}

	second := reserve(date.AddDate(0, 0, 7))
	_, _ = pay(second, "reject")
	if err = pool.QueryRow(ctx, `SELECT status FROM learning.meeting_bookings WHERE id=$1::uuid`, second.BookingPublicID).Scan(&status); err != nil || status != "canceled" {
		t.Fatalf("rejected booking status=%s error=%v", status, err)
	}
}
