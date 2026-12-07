package bundles

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestBundleVisibilityCoursesAndBlocks(t *testing.T) {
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

	teacherID, viewerID, courseID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	publicID, privateID, publicTranslationID, privateTranslationID, courseTranslationID, bundleCourseID, blockID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	suffix := fmt.Sprint(time.Now().UnixNano())
	defer func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.blocks WHERE id=$1::uuid`, blockID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM learning.bundles WHERE id=ANY($1::uuid[])`, []string{publicID, privateID})
		_, _ = pool.Exec(context.Background(), `DELETE FROM learning.course_translations WHERE id=$1::uuid`, courseTranslationID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM learning.courses WHERE id=$1::uuid`, courseID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM identity.accounts WHERE id=ANY($1::uuid[])`, []string{teacherID, viewerID})
	}()
	if _, err := pool.Exec(ctx, `INSERT INTO identity.accounts(id,display_name,username,status,contact_verified) VALUES($1::uuid,'Bundle Teacher',$3,'active',true),($2::uuid,'Bundle Viewer',$4,'active',true)`, teacherID, viewerID, "bundle-teacher-"+suffix, "bundle-viewer-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.courses(id,creator_id,teacher_id,slug,type,status,duration_minutes,price_minor,currency,created_at,updated_at) VALUES($1::uuid,$2::uuid,$2::uuid,$3,'course','active',90,5000,'USD',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, courseID, teacherID, "bundle-course-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.course_translations(id,course_id,locale,title,summary) VALUES($1::uuid,$2::uuid,'fr',$3,'Cours public du bundle')`, courseTranslationID, courseID, "Cours bundle "+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.bundles(id,creator_id,teacher_id,slug,status,is_private,price_minor,currency,certificate_enabled) VALUES
($1::uuid,$3::uuid,$3::uuid,$4,'active',false,7500,'USD',true),($2::uuid,$3::uuid,$3::uuid,$5,'active',true,7500,'USD',true)`, publicID, privateID, teacherID, "bundle-public-"+suffix, "bundle-private-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.bundle_translations(id,bundle_id,locale,title,summary) VALUES($1::uuid,$3::uuid,'fr',$5,'Visible'),($2::uuid,$4::uuid,'fr',$5,'Secret')`, publicTranslationID, privateTranslationID, publicID, privateID, "Bundle vérifiable "+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.bundle_courses(id,bundle_id,course_id,creator_id,display_order) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,1)`, bundleCourseID, publicID, courseID, teacherID); err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool)
	page, err := repository.List(ctx, Query{Search: suffix, Certificate: true, Pricing: "paid", Locale: "fr"})
	if err != nil || page.Page.Total != 1 || len(page.Items) != 1 || page.Items[0].PublicID != publicID || page.Items[0].Metrics.Courses != 1 {
		t.Fatalf("page=%#v err=%v", page, err)
	}
	detail, err := repository.Find(ctx, "bundle-public-"+suffix, "fr", "")
	if err != nil || len(detail.Courses) != 1 || detail.Courses[0].PublicID != courseID || detail.CoursesPriceMinor != 5000 {
		t.Fatalf("detail=%#v err=%v", detail, err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO professional.blocks(id,blocker_id,blocked_id,reason) VALUES($1::uuid,$2::uuid,$3::uuid,'bundle integration')`, blockID, viewerID, teacherID); err != nil {
		t.Fatal(err)
	}
	blocked, err := repository.List(ctx, Query{Search: suffix, Locale: "fr", ViewerID: viewerID})
	if err != nil || blocked.Page.Total != 0 || len(blocked.Items) != 0 {
		t.Fatalf("blocked bundle leaked page=%#v err=%v", blocked, err)
	}
}
