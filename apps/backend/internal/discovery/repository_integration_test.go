package discovery

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestGlobalSearchVisibilityAndBlocks(t *testing.T) {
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

	ownerID, viewerID := uuid.NewString(), uuid.NewString()
	profileID, publicProjectID, privateProjectID, blockID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	suffix := fmt.Sprint(time.Now().UnixNano())
	defer func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.blocks WHERE id=$1::uuid`, blockID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.projects WHERE id=ANY($1::uuid[])`, []string{publicProjectID, privateProjectID})
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.profiles WHERE id=$1::uuid`, profileID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM identity.accounts WHERE id=ANY($1::uuid[])`, []string{ownerID, viewerID})
	}()

	if _, err := pool.Exec(ctx, `INSERT INTO identity.accounts(id,display_name,status,contact_verified) VALUES($1::uuid,'Global Search Owner','active',true),($2::uuid,'Global Search Viewer','active',true)`, ownerID, viewerID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO professional.profiles(id,account_id,slug,is_public) VALUES($1::uuid,$2::uuid,$3,true)`, profileID, ownerID, "global-search-owner-"+suffix); err != nil {
		t.Fatal(err)
	}
	title := "Projet global vérifiable " + suffix
	if _, err := pool.Exec(ctx, `INSERT INTO professional.projects(id,owner_id,slug,title,summary,visibility,status) VALUES($1::uuid,$2::uuid,$3,$4,'Résultat public','public','published'),($5::uuid,$2::uuid,$6,$4,'Secret','private','published')`, publicProjectID, ownerID, "global-public-"+suffix, title, privateProjectID, "global-private-"+suffix); err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool)
	page, err := repository.Search(ctx, Query{Search: suffix, Locale: "fr", Type: "projects", PerType: 5})
	if err != nil || page.Total != 1 || len(page.Groups) != 1 || len(page.Groups[0].Items) != 1 || page.Groups[0].Items[0].PublicID != publicProjectID {
		t.Fatalf("unexpected public search page=%#v err=%v", page, err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO professional.blocks(id,blocker_id,blocked_id,reason) VALUES($1::uuid,$2::uuid,$3::uuid,'global search integration')`, blockID, viewerID, ownerID); err != nil {
		t.Fatal(err)
	}
	blocked, err := repository.Search(ctx, Query{Search: suffix, Locale: "fr", Type: "projects", ViewerID: viewerID, PerType: 5})
	if err != nil || blocked.Total != 0 || len(blocked.Groups) != 0 {
		t.Fatalf("blocked content leaked page=%#v err=%v", blocked, err)
	}
}
