package meetingbookings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestMeetingBookingRepositoryScopesLearnerAndInstructorViews(t *testing.T) {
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
	teacherID, learnerID, outsiderID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	meetingID, slotID := uuid.NewString(), uuid.NewString()
	bookingA, bookingB := uuid.NewString(), uuid.NewString()
	defer func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ($1::uuid,$2::uuid,$3::uuid)`, teacherID, learnerID, outsiderID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.audit_events WHERE actor_public_id IN ($1::uuid,$2::uuid,$3::uuid)`, teacherID, learnerID, outsiderID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.outbox_events WHERE aggregate_id IN ($1,$2)`, bookingA, bookingB)
		_, _ = pool.Exec(context.Background(), `DELETE FROM learning.meeting_bookings WHERE id IN ($1::uuid,$2::uuid)`, bookingA, bookingB)
		_, _ = pool.Exec(context.Background(), `DELETE FROM learning.instructor_meeting_times WHERE id=$1::uuid`, slotID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM learning.instructor_meetings WHERE id=$1::uuid`, meetingID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM identity.accounts WHERE id IN ($1::uuid,$2::uuid,$3::uuid)`, teacherID, learnerID, outsiderID)
	}()

	for index, account := range []struct{ id, name, username string }{
		{teacherID, "Teacher Scoped", "teacher-scoped-" + suffix},
		{learnerID, "Learner Scoped", "learner-scoped-" + suffix},
		{outsiderID, "Outsider Scoped", "outsider-scoped-" + suffix},
	} {
		if _, err = pool.Exec(ctx, `INSERT INTO identity.accounts(id,legacy_id,display_name,username,status,contact_verified,banned)
			VALUES($1::uuid,$2,$3,$4,'active',true,false)`, account.id, time.Now().UnixNano()+int64(index), account.name, account.username); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = pool.Exec(ctx, `INSERT INTO learning.instructor_meetings(id,creator_id,currency,online_amount_minor,disabled,created_at)
		VALUES($1::uuid,$2::uuid,'USD',2500,false,CURRENT_TIMESTAMP)`, meetingID, teacherID); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO learning.instructor_meeting_times(id,meeting_id,meeting_type,day_label,time_label,starts_at,ends_at,created_at)
		VALUES($1::uuid,$2::uuid,'online','tuesday','09:15-10:45','09:15','10:45',CURRENT_TIMESTAMP)`, slotID, meetingID); err != nil {
		t.Fatal(err)
	}
	starts := time.Date(2026, 11, 3, 9, 15, 0, 0, time.UTC)
	for _, booking := range []struct {
		id, learner, status string
		day                 time.Time
	}{
		{bookingA, learnerID, "open", starts},
		{bookingB, outsiderID, "finished", starts.AddDate(0, 0, 7)},
	} {
		if _, err = pool.Exec(ctx, `INSERT INTO learning.meeting_bookings(id,meeting_time_id,learner_id,booking_date,starts_at,ends_at,currency,paid_amount_minor,meeting_type,participant_count,status,reserved_at,created_at)
			VALUES($1::uuid,$2::uuid,$3::uuid,$4::date,$5,$6,'USD',2550,'online',1,$7,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, booking.id, slotID, booking.learner, booking.day.Format("2006-01-02"), booking.day, booking.day.Add(90*time.Minute), booking.status); err != nil {
			t.Fatal(err)
		}
	}

	repository := NewPostgresRepository(pool, "http://lms.test", "integration-test-meeting-access-encryption-secret")
	reservations, err := repository.List(ctx, Query{AccountID: learnerID, View: ReservationsView})
	if err != nil {
		t.Fatal(err)
	}
	if reservations.Summary.Total != 1 || len(reservations.Items) != 1 || reservations.Items[0].Counterpart.PublicID != teacherID || reservations.Items[0].PaidAmountLabel != "USD 25.50" {
		t.Fatalf("unexpected learner workspace %#v", reservations)
	}
	requests, err := repository.List(ctx, Query{AccountID: teacherID, View: RequestsView})
	if err != nil {
		t.Fatal(err)
	}
	if requests.Summary.Total != 2 || len(requests.Items) != 2 {
		t.Fatalf("unexpected instructor workspace %#v", requests)
	}
	outsider, err := repository.List(ctx, Query{AccountID: outsiderID, View: RequestsView})
	if err != nil {
		t.Fatal(err)
	}
	if outsider.Summary.Total != 0 || len(outsider.Items) != 0 {
		t.Fatalf("cross-account instructor data leaked %#v", outsider)
	}
	encoded, err := json.Marshal(requests)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "access_details") || strings.Contains(string(encoded), "password") || strings.Contains(string(encoded), "private-room") {
		t.Fatalf("private access material leaked in workspace JSON: %s", fmt.Sprintf("%.240s", encoded))
	}

	accessKey := uuid.NewString()
	configure := ConfigureAccessCommand{ActorID: teacherID, BookingID: bookingA, IdempotencyKey: accessKey, Link: "https://meet.example.test/private-room", Password: "room-secret"}
	configured, err := repository.ConfigureAccess(ctx, configure)
	if err != nil || configured.Status != "open" || !configured.AccessConfigured || configured.Reused {
		t.Fatalf("configure access result=%#v error=%v", configured, err)
	}
	replayed, err := repository.ConfigureAccess(ctx, configure)
	if err != nil || !replayed.Reused {
		t.Fatalf("access replay result=%#v error=%v", replayed, err)
	}
	changed := configure
	changed.Password = "another-secret"
	if _, err = repository.ConfigureAccess(ctx, changed); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("expected access idempotency conflict, got %v", err)
	}
	for _, participant := range []struct{ actor, view string }{{teacherID, RequestsView}, {learnerID, ReservationsView}} {
		access, accessErr := repository.Access(ctx, participant.actor, bookingA, participant.view)
		if accessErr != nil || access.Link != configure.Link || access.Password != configure.Password {
			t.Fatalf("participant access=%#v error=%v", access, accessErr)
		}
	}
	if _, err = repository.Access(ctx, outsiderID, bookingA, ReservationsView); !errors.Is(err, ErrBookingNotFound) {
		t.Fatalf("outsider access was not hidden: %v", err)
	}

	finishKey := uuid.NewString()
	finish := FinishCommand{ActorID: learnerID, BookingID: bookingA, View: ReservationsView, IdempotencyKey: finishKey}
	finished, err := repository.Finish(ctx, finish)
	if err != nil || finished.Status != "finished" || finished.Reused {
		t.Fatalf("finish result=%#v error=%v", finished, err)
	}
	finishReplay, err := repository.Finish(ctx, finish)
	if err != nil || !finishReplay.Reused {
		t.Fatalf("finish replay result=%#v error=%v", finishReplay, err)
	}
	if _, err = repository.Access(ctx, learnerID, bookingA, ReservationsView); !errors.Is(err, ErrAccessUnavailable) {
		t.Fatalf("finished meeting still exposed access: %v", err)
	}
	finish.IdempotencyKey = uuid.NewString()
	if _, err = repository.Finish(ctx, finish); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("invalid second finish was accepted: %v", err)
	}
}
