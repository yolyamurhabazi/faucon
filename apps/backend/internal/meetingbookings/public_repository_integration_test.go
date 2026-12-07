package meetingbookings

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPublicMeetingAvailabilityAndPaidReservationAreAtomic(t *testing.T) {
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
	defer pool.Close()

	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
	teacherID, learnerID, competitorID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	meetingID, slotID := uuid.NewString(), uuid.NewString()
	username := "public-meeting-" + suffix
	date := time.Now().UTC().AddDate(0, 0, 2)
	day := strings.ToLower(date.Weekday().String())
	requestID, competitorRequestID := uuid.NewString(), uuid.NewString()
	createdBookingID := ""
	defer func() {
		background := context.Background()
		_, _ = pool.Exec(background, `DELETE FROM commerce.cart_items WHERE account_id IN ($1::uuid,$2::uuid)`, learnerID, competitorID)
		_, _ = pool.Exec(background, `DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ($1::uuid,$2::uuid)`, learnerID, competitorID)
		if createdBookingID != "" {
			_, _ = pool.Exec(background, `DELETE FROM platform.outbox_events WHERE aggregate_type='meeting_booking' AND aggregate_id=$1`, createdBookingID)
			_, _ = pool.Exec(background, `DELETE FROM learning.meeting_bookings WHERE id=$1::uuid`, createdBookingID)
		}
		_, _ = pool.Exec(background, `DELETE FROM platform.audit_events WHERE actor_public_id IN ($1::uuid,$2::uuid)`, learnerID, competitorID)
		_, _ = pool.Exec(background, `DELETE FROM learning.instructor_meeting_times WHERE id=$1::uuid`, slotID)
		_, _ = pool.Exec(background, `DELETE FROM learning.instructor_meetings WHERE id=$1::uuid`, meetingID)
		_, _ = pool.Exec(background, `DELETE FROM identity.accounts WHERE id IN ($1::uuid,$2::uuid,$3::uuid)`, teacherID, learnerID, competitorID)
	}()

	for index, account := range []struct{ id, name, username string }{
		{teacherID, "Public Meeting Teacher", username},
		{learnerID, "Public Meeting Learner", "public-learner-" + suffix},
		{competitorID, "Public Meeting Competitor", "public-competitor-" + suffix},
	} {
		if _, err = pool.Exec(ctx, `INSERT INTO identity.accounts(id,legacy_id,display_name,username,status,contact_verified,banned)
			VALUES($1::uuid,$2,$3,$4,'active',true,false)`, account.id, time.Now().UnixNano()+int64(index), account.name, account.username); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = pool.Exec(ctx, `INSERT INTO learning.instructor_meetings(id,creator_id,currency,online_amount_minor,discount_percent,in_person,group_meeting,disabled,created_at)
		VALUES($1::uuid,$2::uuid,'USD',6000,10,false,false,false,CURRENT_TIMESTAMP)`, meetingID, teacherID); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO learning.instructor_meeting_times(id,meeting_id,meeting_type,day_label,time_label,starts_at,ends_at,created_at)
		VALUES($1::uuid,$2::uuid,'online',$3,'09:00-10:00','09:00','10:00',CURRENT_TIMESTAMP)`, slotID, meetingID, day); err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool, "http://lms.test", "integration-test-meeting-access-encryption-secret")
	availability, err := repository.Availability(ctx, PublicAvailabilityQuery{Username: username, ViewerID: learnerID, Date: date.Format("2006-01-02")})
	if err != nil {
		t.Fatal(err)
	}
	if availability.Instructor.PublicID != teacherID || availability.IsOwner || len(availability.Slots) != 1 || availability.Slots[0].PublicID != slotID || availability.Slots[0].OnlinePriceMinor == nil || *availability.Slots[0].OnlinePriceMinor != 5400 {
		t.Fatalf("unexpected availability %#v", availability)
	}
	command := ReserveCommand{ActorID: learnerID, Username: username, SlotID: slotID, Date: date.Format("2006-01-02"), MeetingType: "online", ParticipantCount: 1, Description: "Career planning", IdempotencyKey: requestID}
	reserved, err := repository.Reserve(ctx, command)
	if err != nil {
		t.Fatal(err)
	}
	createdBookingID = reserved.BookingPublicID
	if reserved.Free || reserved.AmountMinor != 5400 || reserved.Currency != "USD" || reserved.CartItemPublicID == "" || reserved.RedirectTo != "/cart" {
		t.Fatalf("unexpected reservation %#v", reserved)
	}
	replay, err := repository.Reserve(ctx, command)
	if err != nil || !replay.Reused || replay.BookingPublicID != reserved.BookingPublicID || replay.CartItemPublicID != reserved.CartItemPublicID {
		t.Fatalf("replay=%#v error=%v", replay, err)
	}
	conflict := command
	conflict.ActorID, conflict.IdempotencyKey = competitorID, competitorRequestID
	if _, err = repository.Reserve(ctx, conflict); !errors.Is(err, ErrSlotUnavailable) {
		t.Fatalf("concurrent slot reservation should conflict, got %v", err)
	}

	var bookingStatus string
	var reservedAt *time.Time
	var cartRows, auditRows, outboxRows int
	if err = pool.QueryRow(ctx, `SELECT booking.status,booking.reserved_at,
		(SELECT count(*)::int FROM commerce.cart_items WHERE account_id=$2::uuid AND meeting_booking_id=booking.id),
		(SELECT count(*)::int FROM platform.audit_events WHERE actor_public_id=$2::uuid AND resource_public_id=booking.id::text AND action='learning.meeting_booking.created'),
		(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='meeting_booking' AND aggregate_id=booking.id::text AND event_type='MeetingBookingCreated')
		FROM learning.meeting_bookings booking WHERE booking.id=$1::uuid`, reserved.BookingPublicID, learnerID).Scan(&bookingStatus, &reservedAt, &cartRows, &auditRows, &outboxRows); err != nil {
		t.Fatal(err)
	}
	if bookingStatus != "pending" || reservedAt != nil || cartRows != 1 || auditRows != 1 || outboxRows != 1 {
		t.Fatalf("persistence status=%s reserved=%v cart=%d audit=%d outbox=%d", bookingStatus, reservedAt, cartRows, auditRows, outboxRows)
	}
}
