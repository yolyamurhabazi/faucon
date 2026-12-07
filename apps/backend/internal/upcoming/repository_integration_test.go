package upcoming

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestUpcomingVisibilityFiltersAndBlocks(t *testing.T) {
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

	teacherID, viewerID := uuid.NewString(), uuid.NewString()
	publicID, draftID := uuid.NewString(), uuid.NewString()
	publicTranslationID, draftTranslationID := uuid.NewString(), uuid.NewString()
	followerID, blockID := uuid.NewString(), uuid.NewString()
	suffix := fmt.Sprint(time.Now().UnixNano())
	defer func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.blocks WHERE id=$1::uuid`, blockID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM learning.upcoming_courses WHERE id=ANY($1::uuid[])`, []string{publicID, draftID})
		_, _ = pool.Exec(context.Background(), `DELETE FROM identity.accounts WHERE id=ANY($1::uuid[])`, []string{teacherID, viewerID})
	}()
	if _, err := pool.Exec(ctx, `INSERT INTO identity.accounts(id,display_name,username,status,contact_verified) VALUES($1::uuid,'Upcoming Teacher',$3,'active',true),($2::uuid,'Upcoming Viewer',$4,'active',true)`, teacherID, viewerID, "upcoming-teacher-"+suffix, "upcoming-viewer-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.upcoming_courses(id,creator_id,teacher_id,slug,type,status,price_minor,currency,publish_at,planned_progress_percent,certificate_enabled) VALUES
($1::uuid,$3::uuid,$3::uuid,$4,'webinar','active',2500,'USD',CURRENT_TIMESTAMP+INTERVAL '7 days',42.50,true),
($2::uuid,$3::uuid,$3::uuid,$5,'course','is_draft',0,'USD',CURRENT_TIMESTAMP+INTERVAL '14 days',NULL,false)`, publicID, draftID, teacherID, "upcoming-public-"+suffix, "upcoming-draft-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.upcoming_course_translations(id,upcoming_course_id,locale,title,summary) VALUES($1::uuid,$3::uuid,'fr',$5,'Visible'),($2::uuid,$4::uuid,'fr',$5,'Secret')`, publicTranslationID, draftTranslationID, publicID, draftID, "Cours à venir "+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.upcoming_course_followers(id,upcoming_course_id,account_id) VALUES($1::uuid,$2::uuid,$3::uuid)`, followerID, publicID, viewerID); err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool)
	page, err := repository.List(ctx, Query{Search: suffix, Type: "webinar", Sort: "popular", Locale: "fr"})
	if err != nil || page.Page.Total != 1 || len(page.Items) != 1 || page.Items[0].PublicID != publicID || page.Items[0].FollowersCount != 1 {
		t.Fatalf("page=%#v err=%v", page, err)
	}
	detail, err := repository.Find(ctx, "upcoming-public-"+suffix, "fr", "")
	if err != nil || detail.PublicID != publicID || detail.PriceMinor != 2500 || detail.PlannedProgress == nil || *detail.PlannedProgress != 42.5 || !detail.Features.Certificate {
		t.Fatalf("detail=%#v err=%v", detail, err)
	}
	if _, err := repository.Find(ctx, "upcoming-draft-"+suffix, "fr", ""); err != ErrNotFound {
		t.Fatalf("draft err=%v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO professional.blocks(id,blocker_id,blocked_id,reason) VALUES($1::uuid,$2::uuid,$3::uuid,'upcoming integration')`, blockID, viewerID, teacherID); err != nil {
		t.Fatal(err)
	}
	blocked, err := repository.List(ctx, Query{Search: suffix, Locale: "fr", ViewerID: viewerID})
	if err != nil || blocked.Page.Total != 0 || len(blocked.Items) != 0 {
		t.Fatalf("blocked item leaked page=%#v err=%v", blocked, err)
	}
}
