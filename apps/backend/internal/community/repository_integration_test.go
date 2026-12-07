package community

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestBlogVisibilityFiltersRelationsAndBlocks(t *testing.T) {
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

	authorID, viewerID, categoryID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	publicID, relatedID, draftID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	publicTranslationID, relatedTranslationID, draftTranslationID, categoryTranslationID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	relationID, blockID := uuid.NewString(), uuid.NewString()
	suffix := fmt.Sprint(time.Now().UnixNano())
	defer func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.blocks WHERE id=$1::uuid`, blockID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM community.blog_posts WHERE id=ANY($1::uuid[])`, []string{publicID, relatedID, draftID})
		_, _ = pool.Exec(context.Background(), `DELETE FROM community.blog_categories WHERE id=$1::uuid`, categoryID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM identity.accounts WHERE id=ANY($1::uuid[])`, []string{authorID, viewerID})
	}()
	if _, err := pool.Exec(ctx, `INSERT INTO identity.accounts(id,display_name,username,status,contact_verified) VALUES($1::uuid,'Blog Author',$3,'active',true),($2::uuid,'Blog Viewer',$4,'active',true)`, authorID, viewerID, "blog-author-"+suffix, "blog-viewer-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO community.blog_categories(id,slug) VALUES($1::uuid,$2)`, categoryID, "innovation-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO community.blog_category_translations(id,category_id,locale,title,subtitle) VALUES($1::uuid,$2::uuid,'fr',$3,'Sous-titre')`, categoryTranslationID, categoryID, "Innovation "+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO community.blog_posts(id,category_id,author_id,slug,status,view_count,study_time_minutes,created_at,updated_at) VALUES
($1::uuid,$4::uuid,$5::uuid,$6,'published',42,7,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP),
($2::uuid,$4::uuid,$5::uuid,$7,'published',12,3,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP),
($3::uuid,$4::uuid,$5::uuid,$8,'pending',999,2,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, publicID, relatedID, draftID, categoryID, authorID, "impact-"+suffix, "related-"+suffix, "draft-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO community.blog_post_translations(id,post_id,locale,title,description,content) VALUES
($1::uuid,$4::uuid,'fr',$7,'Impact public','Contenu public'),
($2::uuid,$5::uuid,'fr',$8,'Article lié','Contenu lié'),
($3::uuid,$6::uuid,'fr',$9,'Secret','Texte privé')`, publicTranslationID, relatedTranslationID, draftTranslationID, publicID, relatedID, draftID, "Impact "+suffix, "Relation "+suffix, "Brouillon "+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO community.blog_related_posts(id,post_id,related_post_id,display_order) VALUES($1::uuid,$2::uuid,$3::uuid,1)`, relationID, publicID, relatedID); err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool)
	page, err := repository.List(ctx, Query{Search: suffix, Category: "innovation-" + suffix, Sort: "popular", Locale: "fr"})
	if err != nil || page.Page.Total != 2 || len(page.Items) != 2 || page.Items[0].PublicID != publicID || page.Items[0].Metrics.Views != 42 {
		t.Fatalf("page=%#v err=%v", page, err)
	}
	detail, err := repository.Find(ctx, "impact-"+suffix, "fr", "")
	if err != nil || len(detail.Related) != 1 || detail.Related[0].PublicID != relatedID || detail.Category == nil || detail.Category.PublicID != categoryID {
		t.Fatalf("detail=%#v err=%v", detail, err)
	}
	categories, err := repository.Categories(ctx, "fr", "")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, category := range categories {
		if category.PublicID == categoryID {
			found = category.Posts == 2
		}
	}
	if !found {
		t.Fatalf("category counter not found in %#v", categories)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO professional.blocks(id,blocker_id,blocked_id,reason) VALUES($1::uuid,$2::uuid,$3::uuid,'blog integration')`, blockID, viewerID, authorID); err != nil {
		t.Fatal(err)
	}
	blocked, err := repository.List(ctx, Query{Search: suffix, Locale: "fr", ViewerID: viewerID})
	if err != nil || blocked.Page.Total != 0 || len(blocked.Items) != 0 {
		t.Fatalf("blocked articles leaked page=%#v err=%v", blocked, err)
	}
	if _, err := repository.Find(ctx, "impact-"+suffix, "fr", viewerID); err != ErrNotFound {
		t.Fatalf("blocked detail err=%v", err)
	}
}
