package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestImportMeetingBookingsProtectsAccessAndRemovesStaleRows(t *testing.T) {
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

	legacy := time.Now().UnixNano() & 0x3fffffffffffffff
	teacherLegacy, learnerLegacy := legacy+1, legacy+2
	meetingLegacy, slotLegacy, bookingLegacy := legacy+10, legacy+11, legacy+12
	runID, teacherID, learnerID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	meetingID, slotID := uuid.NewString(), uuid.NewString()
	manifest := fmt.Sprintf("%064x", legacy)
	key := "meeting-booking-import-test-key-that-is-long-enough"
	startsAt := time.Date(2026, 11, 3, 9, 15, 0, 0, time.UTC)
	endsAt := startsAt.Add(90 * time.Minute)

	defer func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM learning.meeting_bookings WHERE legacy_id=$1`, bookingLegacy)
		_, _ = pool.Exec(context.Background(), `DELETE FROM learning.instructor_meeting_times WHERE id=$1::uuid`, slotID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM learning.instructor_meetings WHERE id=$1::uuid`, meetingID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM migration.runs WHERE id=$1::uuid`, runID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM identity.accounts WHERE id IN ($1::uuid,$2::uuid)`, teacherID, learnerID)
	}()

	for _, account := range []struct {
		id, name, username string
		legacy             int64
	}{
		{teacherID, "Booking Import Teacher", fmt.Sprintf("booking-teacher-%d", legacy), teacherLegacy},
		{learnerID, "Booking Import Learner", fmt.Sprintf("booking-learner-%d", legacy), learnerLegacy},
	} {
		if _, err = pool.Exec(ctx, `INSERT INTO identity.accounts(id,legacy_id,display_name,username,status,contact_verified,banned)
			VALUES($1::uuid,$2,$3,$4,'active',true,false)`, account.id, account.legacy, account.name, account.username); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = pool.Exec(ctx, `INSERT INTO learning.instructor_meetings(id,legacy_id,creator_id,currency,online_amount_minor,disabled,created_at)
		VALUES($1::uuid,$2,$3::uuid,'USD',2550,false,CURRENT_TIMESTAMP)`, meetingID, meetingLegacy, teacherID); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO learning.instructor_meeting_times(id,legacy_id,meeting_id,meeting_type,day_label,time_label,starts_at,ends_at,created_at)
		VALUES($1::uuid,$2,$3::uuid,'online','tuesday','09:15-10:45','09:15','10:45',CURRENT_TIMESTAMP)`, slotID, slotLegacy, meetingID); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO migration.runs(id,source,source_database,manifest_sha256,catalog_sha256,generated_at,status,expected_tables,expected_rows,loaded_tables,loaded_rows)
		VALUES($1::uuid,'test','test',$2,$2,CURRENT_TIMESTAMP,'loaded',1,1,1,1)`, runID, manifest); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO migration.source_tables(run_id,table_name,domain,disposition,target_schema,key_strategy,expected_rows,loaded_rows,status)
		VALUES($1::uuid,'reserve_meetings','learning','transform','learning','id',1,1,'loaded')`, runID); err != nil {
		t.Fatal(err)
	}
	payload := fmt.Sprintf(`{"id":%d,"meeting_time_id":%d,"sale_id":null,"day":"2026-11-03","date":%d,"start_at":%d,"end_at":%d,"user_id":%d,"paid_amount":"25.50","meeting_type":"online","student_count":2,"discount":10,"link":"https://meet.example.test/private-room?token=secret-token","password":"private-password","description":"Architecture mentoring","status":"open","created_at":%d,"locked_at":%d,"reserved_at":%d}`,
		bookingLegacy, slotLegacy, startsAt.Unix(), startsAt.Unix(), endsAt.Unix(), learnerLegacy, startsAt.Add(-time.Hour).Unix(), startsAt.Add(-45*time.Minute).Unix(), startsAt.Add(-30*time.Minute).Unix())
	keyHash := fmt.Sprintf("%064x", legacy+100)
	if _, err = pool.Exec(ctx, `INSERT INTO migration.current_rows(run_id,table_name,source_key_sha256,source_key,payload,source_position,changed_at)
		VALUES($1::uuid,'reserve_meetings',$2,jsonb_build_object('id',$3::bigint),$4::jsonb,'fixture:booking',CURRENT_TIMESTAMP)`, runID, keyHash, bookingLegacy, payload); err != nil {
		t.Fatal(err)
	}

	count, err := importMeetingBookings(ctx, pool, runID, time.Now().UTC(), key, true)
	if err != nil || count != 1 {
		t.Fatalf("count=%d err=%v", count, err)
	}
	var bookingID, currency, meetingType, status, bookingDate string
	var amount int64
	var participants int
	var encrypted []byte
	if err = pool.QueryRow(ctx, `SELECT id::text,currency,paid_amount_minor,meeting_type,participant_count,status,booking_date::text,access_details_encrypted
		FROM learning.meeting_bookings WHERE legacy_id=$1`, bookingLegacy).Scan(&bookingID, &currency, &amount, &meetingType, &participants, &status, &bookingDate, &encrypted); err != nil {
		t.Fatal(err)
	}
	if currency != "USD" || amount != 2550 || meetingType != "online" || participants != 2 || status != "open" || bookingDate != "2026-11-03" {
		t.Fatalf("unexpected booking values currency=%s amount=%d type=%s participants=%d status=%s date=%s", currency, amount, meetingType, participants, status, bookingDate)
	}
	if bytes.Contains(encrypted, []byte("secret-token")) || bytes.Contains(encrypted, []byte("private-password")) {
		t.Fatal("booking access details were stored in plaintext")
	}
	protector, err := newBookingAccessCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := protector.open(bookingID, encrypted)
	if err != nil {
		t.Fatal(err)
	}
	var access accessDetails
	if err = json.Unmarshal(plain, &access); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(access.Link, "secret-token") || access.Password != "private-password" {
		t.Fatalf("unexpected decrypted access details: %#v", access)
	}

	firstCiphertext := append([]byte(nil), encrypted...)
	count, err = importMeetingBookings(ctx, pool, runID, time.Now().UTC(), key, true)
	if err != nil || count != 1 {
		t.Fatalf("idempotent count=%d err=%v", count, err)
	}
	if err = pool.QueryRow(ctx, `SELECT access_details_encrypted FROM learning.meeting_bookings WHERE legacy_id=$1`, bookingLegacy).Scan(&encrypted); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(firstCiphertext, encrypted) {
		t.Fatal("idempotent import unexpectedly re-encrypted unchanged access details")
	}

	if _, err = pool.Exec(ctx, `DELETE FROM migration.current_rows WHERE run_id=$1::uuid AND table_name='reserve_meetings'`, runID); err != nil {
		t.Fatal(err)
	}
	count, err = importMeetingBookings(ctx, pool, runID, time.Now().UTC(), key, true)
	if err != nil || count != 0 {
		t.Fatalf("stale cleanup count=%d err=%v", count, err)
	}
}

func TestBookingAccessCipherRejectsShortKeyAndTampering(t *testing.T) {
	if _, err := newBookingAccessCipher("short"); err == nil {
		t.Fatal("short encryption key was accepted")
	}
	protector, err := newBookingAccessCipher("meeting-booking-unit-test-key-that-is-long-enough")
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := protector.seal("booking-a", []byte(`{"password":"secret"}`))
	if err != nil {
		t.Fatal(err)
	}
	sealed[len(sealed)-1] ^= 1
	if _, err = protector.open("booking-a", sealed); err == nil {
		t.Fatal("tampered ciphertext was accepted")
	}
}
