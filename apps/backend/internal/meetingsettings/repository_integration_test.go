package meetingsettings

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

func TestMeetingSettingsLifecycleIsScopedIdempotentAndProtectsBookedSlots(t *testing.T) {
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
	defer pool.Close()

	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
	teacherID, otherTeacherID, learnerID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	legacyBase := time.Now().UnixNano()
	for index, account := range []struct{ id, name, username string }{
		{teacherID, "Settings Teacher", "settings-teacher-" + suffix},
		{otherTeacherID, "Other Teacher", "other-teacher-" + suffix},
		{learnerID, "Settings Learner", "settings-learner-" + suffix},
	} {
		if _, err = pool.Exec(ctx, `INSERT INTO identity.accounts(id,legacy_id,display_name,username,status,contact_verified,banned)
VALUES($1::uuid,$2,$3,$4,'active',true,false)`, account.id, legacyBase+int64(index), account.name, account.username); err != nil {
			t.Fatal(err)
		}
	}
	defer func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM learning.meeting_bookings WHERE learner_id=$1::uuid`, learnerID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ($1::uuid,$2::uuid)`, teacherID, otherTeacherID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.audit_events WHERE actor_public_id IN ($1::uuid,$2::uuid)`, teacherID, otherTeacherID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.outbox_events WHERE payload->>'actor_public_id' IN ($1,$2)`, teacherID, otherTeacherID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM learning.instructor_meetings WHERE creator_id IN ($1::uuid,$2::uuid)`, teacherID, otherTeacherID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM identity.accounts WHERE id IN ($1::uuid,$2::uuid,$3::uuid)`, teacherID, otherTeacherID, learnerID)
	}()

	repository := NewPostgresRepository(pool)
	empty, err := repository.Get(ctx, teacherID)
	if err != nil || empty.Settings.Configured || empty.Settings.Currency != "USD" || len(empty.Slots) != 0 {
		t.Fatalf("unexpected empty workspace %#v error=%v", empty, err)
	}

	updateKey := uuid.NewString()
	update := UpdateSettingsCommand{
		ActorID: teacherID, IdempotencyKey: updateKey, Enabled: true, Currency: "USD", OnlineAmountMinor: 2550,
		DiscountPercent: integerPointer(10), InPerson: true, InPersonAmountMinor: int64Pointer(4000), GroupMeeting: true,
		OnlineGroupMinStudents: integerPointer(2), OnlineGroupMaxStudents: integerPointer(8), OnlineGroupAmountMinor: int64Pointer(1500),
		InPersonGroupMinStudents: integerPointer(3), InPersonGroupMaxStudents: integerPointer(6), InPersonGroupAmountMinor: int64Pointer(2200),
	}
	created, err := repository.Update(ctx, update)
	if err != nil {
		t.Fatal(err)
	}
	if !created.Workspace.Settings.Configured || !created.Workspace.Settings.Enabled || created.Workspace.Settings.OnlineAmountMinor != 2550 {
		t.Fatalf("unexpected configured workspace %#v", created.Workspace)
	}
	replayed, err := repository.Update(ctx, update)
	if err != nil || !replayed.Reused || replayed.Workspace.Settings.PublicID != created.Workspace.Settings.PublicID {
		t.Fatalf("idempotent settings replay failed result=%#v error=%v", replayed, err)
	}
	changed := update
	changed.OnlineAmountMinor = 2600
	if _, err = repository.Update(ctx, changed); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("expected settings idempotency conflict, got %v", err)
	}

	slotCommand := CreateSlotCommand{ActorID: teacherID, IdempotencyKey: uuid.NewString(), Day: "monday", MeetingType: "online", StartTime: "09:00", EndTime: "10:30", Description: "Session de preuve"}
	slotCreated, err := repository.CreateSlot(ctx, slotCommand)
	if err != nil {
		t.Fatal(err)
	}
	if slotCreated.Workspace.Summary.SlotCount != 1 || slotCreated.Workspace.Summary.WeeklyMinutes != 90 || slotCreated.Workspace.Summary.OnlineSlots != 1 {
		t.Fatalf("unexpected slot summary %#v", slotCreated.Workspace.Summary)
	}
	slotID := slotCreated.Workspace.Slots[0].PublicID
	slotReplay, err := repository.CreateSlot(ctx, slotCommand)
	if err != nil || !slotReplay.Reused || len(slotReplay.Workspace.Slots) != 1 {
		t.Fatalf("slot replay failed result=%#v error=%v", slotReplay, err)
	}
	overlap := slotCommand
	overlap.IdempotencyKey, overlap.StartTime, overlap.EndTime = uuid.NewString(), "10:00", "11:00"
	if _, err = repository.CreateSlot(ctx, overlap); !errors.Is(err, ErrSlotConflict) {
		t.Fatalf("expected overlap conflict, got %v", err)
	}
	if _, err = repository.DeleteSlot(ctx, DeleteSlotCommand{ActorID: otherTeacherID, IdempotencyKey: uuid.NewString(), SlotID: slotID}); !errors.Is(err, ErrSlotNotFound) {
		t.Fatalf("cross-account deletion did not fail safely: %v", err)
	}

	starts := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	if _, err = pool.Exec(ctx, `INSERT INTO learning.meeting_bookings(id,meeting_time_id,learner_id,booking_date,starts_at,ends_at,currency,paid_amount_minor,meeting_type,participant_count,status,created_at)
VALUES($1::uuid,$2::uuid,$3::uuid,$4::date,$5,$6,'USD',2550,'online',1,'open',CURRENT_TIMESTAMP)`, uuid.NewString(), slotID, learnerID, starts.Format("2006-01-02"), starts, starts.Add(90*time.Minute)); err != nil {
		t.Fatal(err)
	}
	deleteCommand := DeleteSlotCommand{ActorID: teacherID, IdempotencyKey: uuid.NewString(), SlotID: slotID}
	if _, err = repository.DeleteSlot(ctx, deleteCommand); !errors.Is(err, ErrSlotBooked) {
		t.Fatalf("booked slot deletion was not protected: %v", err)
	}
	if _, err = pool.Exec(ctx, `DELETE FROM learning.meeting_bookings WHERE meeting_time_id=$1::uuid`, slotID); err != nil {
		t.Fatal(err)
	}
	deleted, err := repository.DeleteSlot(ctx, deleteCommand)
	if err != nil || len(deleted.Workspace.Slots) != 0 {
		t.Fatalf("slot deletion failed result=%#v error=%v", deleted, err)
	}
	deleteReplay, err := repository.DeleteSlot(ctx, deleteCommand)
	if err != nil || !deleteReplay.Reused {
		t.Fatalf("delete replay failed result=%#v error=%v", deleteReplay, err)
	}
}

func integerPointer(value int) *int   { return &value }
func int64Pointer(value int64) *int64 { return &value }
