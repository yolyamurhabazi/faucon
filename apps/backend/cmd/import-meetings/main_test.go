package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestImportMeetingsTransformsMoneyTimeAndStaleRows(t *testing.T) {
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

	runID, accountID := uuid.NewString(), uuid.NewString()
	legacy := time.Now().UnixNano() & 0x3fffffffffffffff
	meetingLegacy, timeLegacy := legacy+10, legacy+11
	manifest := fmt.Sprintf("%064x", legacy)
	username := fmt.Sprintf("meeting-import-%d", legacy)
	defer func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM learning.instructor_meetings WHERE legacy_id=$1`, meetingLegacy)
		_, _ = pool.Exec(context.Background(), `DELETE FROM migration.runs WHERE id=$1::uuid`, runID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM identity.accounts WHERE id=$1::uuid`, accountID)
	}()
	if _, err = pool.Exec(ctx, `INSERT INTO identity.accounts(id,legacy_id,display_name,username,status,contact_verified,banned)
		VALUES($1::uuid,$2,'Meeting Import Teacher',$3,'active',true,false)`, accountID, legacy, username); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO migration.runs(id,source,source_database,manifest_sha256,catalog_sha256,generated_at,status,expected_tables,expected_rows,loaded_tables,loaded_rows)
		VALUES($1::uuid,'test','test',$2,$2,CURRENT_TIMESTAMP,'loaded',2,2,2,2)`, runID, manifest); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"meetings", "meeting_times"} {
		if _, err = pool.Exec(ctx, `INSERT INTO migration.source_tables(run_id,table_name,domain,disposition,target_schema,key_strategy,expected_rows,loaded_rows,status)
			VALUES($1::uuid,$2,'learning','transform','learning','id',1,1,'loaded')`, runID, table); err != nil {
			t.Fatal(err)
		}
	}
	meetingPayload := fmt.Sprintf(`{"id":%d,"creator_id":%d,"amount":"25.50","discount":10,"in_person":1,"in_person_amount":"35.75","group_meeting":1,"online_group_min_student":2,"online_group_max_student":6,"online_group_amount":"18.25","in_person_group_min_student":2,"in_person_group_max_student":4,"in_person_group_amount":"28.00","enable_meeting_packages":1,"disabled":0,"created_at":1700000000}`, meetingLegacy, legacy)
	timePayload := fmt.Sprintf(`{"id":%d,"meeting_id":%d,"meeting_type":"online","day_label":"monday","time":"09:15-10:45","description":"Availability fixture","created_at":1700000001}`, timeLegacy, meetingLegacy)
	for index, row := range []struct{ table, payload string }{{"meetings", meetingPayload}, {"meeting_times", timePayload}} {
		keyHash := fmt.Sprintf("%064x", legacy+int64(index)+100)
		if _, err = pool.Exec(ctx, `INSERT INTO migration.current_rows(run_id,table_name,source_key_sha256,source_key,payload,source_position,changed_at)
			VALUES($1::uuid,$2,$3,jsonb_build_object('id',$4::bigint),$5::jsonb,$6,CURRENT_TIMESTAMP)`, runID, row.table, keyHash, legacy+int64(index)+10, row.payload, fmt.Sprintf("fixture:%d", index)); err != nil {
			t.Fatal(err)
		}
	}

	counts, err := importMeetings(ctx, pool, runID, time.Now().UTC(), true)
	if err != nil || counts.meetings != 1 || counts.times != 1 {
		t.Fatalf("counts=%#v err=%v", counts, err)
	}
	var amount, inPersonAmount int64
	var start, end, label string
	if err = pool.QueryRow(ctx, `SELECT meeting.online_amount_minor,meeting.in_person_amount_minor,to_char(slot.starts_at,'HH24:MI'),to_char(slot.ends_at,'HH24:MI'),slot.time_label
		FROM learning.instructor_meetings meeting JOIN learning.instructor_meeting_times slot ON slot.meeting_id=meeting.id WHERE meeting.legacy_id=$1`, meetingLegacy).Scan(&amount, &inPersonAmount, &start, &end, &label); err != nil {
		t.Fatal(err)
	}
	if amount != 2550 || inPersonAmount != 3575 || start != "09:15" || end != "10:45" || strings.TrimSpace(label) != "09:15-10:45" {
		t.Fatalf("amount=%d in_person=%d start=%s end=%s label=%q", amount, inPersonAmount, start, end, label)
	}
	if _, err = pool.Exec(ctx, `DELETE FROM migration.current_rows WHERE run_id=$1::uuid AND table_name IN ('meeting_times','meetings')`, runID); err != nil {
		t.Fatal(err)
	}
	counts, err = importMeetings(ctx, pool, runID, time.Now().UTC(), true)
	if err != nil || counts.meetings != 0 || counts.times != 0 {
		t.Fatalf("stale cleanup counts=%#v err=%v", counts, err)
	}
}
