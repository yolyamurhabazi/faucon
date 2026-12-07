package people

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPeopleVisibilityRoleAndBlocks(t *testing.T) {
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

	teacherID, bannedID, viewerID, blockID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	suffix := fmt.Sprint(time.Now().UnixNano())
	defer func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.blocks WHERE id=$1::uuid`, blockID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM identity.accounts WHERE id=ANY($1::uuid[])`, []string{teacherID, bannedID, viewerID})
	}()
	if _, err := pool.Exec(ctx, `INSERT INTO identity.accounts(id,display_name,username,status,contact_verified,banned) VALUES
($1::uuid,$4,$5,'active',true,false),($2::uuid,$6,$7,'active',true,true),($3::uuid,'People Viewer',$8,'active',true,false)`,
		teacherID, bannedID, viewerID, "Visible Teacher "+suffix, "teacher-"+suffix, "Banned Teacher "+suffix, "banned-"+suffix, "viewer-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO identity.account_roles(account_id,role_id,is_primary)
SELECT value,role.id,true FROM unnest($1::uuid[]) value CROSS JOIN identity.roles role WHERE role.code='teacher'`, []string{teacherID, bannedID}); err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool, "http://lms.test")
	page, err := repository.List(ctx, Query{Role: "teacher", Search: suffix, PerPage: 12})
	if err != nil || page.Page.Total != 1 || len(page.Items) != 1 || page.Items[0].PublicID != teacherID || page.Items[0].URL != "http://lms.test/users/teacher-"+suffix+"/profile" {
		t.Fatalf("unexpected public people page=%#v err=%v", page, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE identity.accounts SET banned_from=CURRENT_TIMESTAMP+INTERVAL '1 hour' WHERE id=$1::uuid`, bannedID); err != nil {
		t.Fatal(err)
	}
	scheduled, err := repository.List(ctx, Query{Role: "teacher", Search: suffix, PerPage: 12})
	if err != nil || scheduled.Page.Total != 2 || len(scheduled.Items) != 2 {
		t.Fatalf("future suspension became effective too early page=%#v err=%v", scheduled, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE identity.accounts SET banned_from=NULL WHERE id=$1::uuid`, bannedID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO professional.blocks(id,blocker_id,blocked_id,reason) VALUES($1::uuid,$2::uuid,$3::uuid,'people integration')`, blockID, viewerID, teacherID); err != nil {
		t.Fatal(err)
	}
	blocked, err := repository.List(ctx, Query{Role: "teacher", Search: suffix, ViewerID: viewerID, PerPage: 12})
	if err != nil || blocked.Page.Total != 0 || len(blocked.Items) != 0 {
		t.Fatalf("blocked person leaked page=%#v err=%v", blocked, err)
	}
	if _, err := repository.Find(ctx, "teacher-"+suffix, "fr", viewerID); err != ErrNotFound {
		t.Fatalf("blocked detail err=%v", err)
	}
}

func TestPeopleCategoryAndRegionFilters(t *testing.T) {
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

	accountID, categoryID, courseID, regionID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	meetingID, meetingTimeID := uuid.NewString(), uuid.NewString()
	legacy := time.Now().UnixNano() & 0x3fffffffffffffff
	suffix := fmt.Sprint(legacy)
	defer func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM learning.instructor_meetings WHERE id=$1::uuid`, meetingID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM learning.courses WHERE id=$1::uuid`, courseID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM learning.categories WHERE id=$1::uuid`, categoryID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.regions WHERE id=$1::uuid`, regionID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM identity.accounts WHERE id=$1::uuid`, accountID)
	}()
	if _, err := pool.Exec(ctx, `INSERT INTO identity.accounts(id,display_name,username,status,contact_verified,banned)
		VALUES($1::uuid,$2,$3,'active',true,false)`, accountID, "Filtered Teacher "+suffix, "filtered-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO identity.account_roles(account_id,role_id,is_primary)
		SELECT $1::uuid,id,true FROM identity.roles WHERE code='teacher'`, accountID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO platform.regions(id,legacy_id,region_type,title) VALUES($1::uuid,$2,'country',$3)`, regionID, legacy, "Test Country "+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO identity.account_profiles(account_id,country_legacy_id) VALUES($1::uuid,$2)`, accountID, legacy); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.categories(id,legacy_id,slug,enabled) VALUES($1::uuid,$2,$3,true)`, categoryID, legacy+1, "category-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.courses(id,legacy_id,creator_id,teacher_id,category_id,slug,status,is_private,only_for_students,created_at,updated_at)
		VALUES($1::uuid,$2,$3::uuid,$3::uuid,$4::uuid,$5,'active',false,false,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, courseID, legacy+2, accountID, categoryID, "course-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.instructor_meetings(id,legacy_id,creator_id,currency,online_amount_minor,in_person,group_meeting,disabled,created_at)
		VALUES($1::uuid,$2,$3::uuid,'USD',2500,false,true,false,CURRENT_TIMESTAMP)`, meetingID, legacy+3, accountID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.instructor_meeting_times(id,legacy_id,meeting_id,meeting_type,day_label,time_label,starts_at,ends_at,created_at)
		VALUES($1::uuid,$2,$3::uuid,'online','monday','09:00-10:00','09:00'::time,'10:00'::time,CURRENT_TIMESTAMP)`, meetingTimeID, legacy+4, meetingID); err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool, "http://lms.test")
	page, err := repository.List(ctx, Query{Role: "teacher", Search: suffix, Category: "category-" + suffix, Country: regionID, PerPage: 12})
	if err != nil || page.Page.Total != 1 || len(page.Items) != 1 || page.Items[0].PublicID != accountID {
		t.Fatalf("filtered page=%#v err=%v", page, err)
	}
	empty, err := repository.List(ctx, Query{Role: "teacher", Search: suffix, Category: "category-" + suffix, Country: fmt.Sprint(legacy + 99), PerPage: 12})
	if err != nil || empty.Page.Total != 0 || len(empty.Items) != 0 {
		t.Fatalf("mismatched region leaked page=%#v err=%v", empty, err)
	}
	available, err := repository.List(ctx, Query{Role: "teacher", Search: suffix, MeetingType: "online", Population: "group", Day: "monday", MinTime: "08:00", MaxTime: "11:00", PerPage: 12})
	if err != nil || available.Page.Total != 1 || len(available.Items) != 1 || available.Items[0].PublicID != accountID {
		t.Fatalf("availability page=%#v err=%v", available, err)
	}
	unavailable, err := repository.List(ctx, Query{Role: "teacher", Search: suffix, MeetingType: "in_person", Day: "tuesday", PerPage: 12})
	if err != nil || unavailable.Page.Total != 0 || len(unavailable.Items) != 0 {
		t.Fatalf("availability mismatch leaked page=%#v err=%v", unavailable, err)
	}
}
