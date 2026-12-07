package forums

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestForumVisibilityAndTransactionalInteractions(t *testing.T) {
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

	authorID, viewerID, forumID, restrictedID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	translationID, topicID, privateTopicID, postID, featuredID, blockID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	suffix := fmt.Sprint(time.Now().UnixNano())
	createdTopicID, createdPostID := "", ""
	defer func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.blocks WHERE id=$1::uuid`, blockID)
		if createdTopicID != "" {
			_, _ = pool.Exec(context.Background(), `DELETE FROM community.forum_topics WHERE id=$1::uuid`, createdTopicID)
		}
		_, _ = pool.Exec(context.Background(), `DELETE FROM community.forum_topics WHERE id=ANY($1::uuid[])`, []string{topicID, privateTopicID})
		_, _ = pool.Exec(context.Background(), `DELETE FROM community.forums WHERE id=ANY($1::uuid[])`, []string{forumID, restrictedID})
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.outbox_events WHERE aggregate_id=ANY($1::text[])`, []string{createdTopicID, createdPostID})
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.audit_events WHERE resource_public_id=ANY($1::text[])`, []string{createdTopicID, createdPostID})
		_, _ = pool.Exec(context.Background(), `DELETE FROM identity.accounts WHERE id=ANY($1::uuid[])`, []string{authorID, viewerID})
	}()
	if _, err := pool.Exec(ctx, `INSERT INTO identity.accounts(id,display_name,username,status,contact_verified) VALUES
($1::uuid,'Forum Author',$3,'active',true),($2::uuid,'Forum Viewer',$4,'active',true)`, authorID, viewerID, "forum-author-"+suffix, "forum-viewer-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO community.forums(id,slug,status,legacy_group_id,display_order) VALUES
($1::uuid,$3,'active',NULL,1),($2::uuid,$4,'active',99,2)`, forumID, restrictedID, "general-"+suffix, "restricted-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO community.forum_translations(id,forum_id,locale,title,description) VALUES($1::uuid,$2::uuid,'fr',$3,'Discussions publiques')`, translationID, forumID, "Général "+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO community.forum_topics(id,creator_id,forum_id,slug,title,description,is_pinned,is_private,posts_count,likes_count,views_count) VALUES
($1::uuid,$3::uuid,$4::uuid,$5,$7,'Description publique',true,false,1,0,7),
($2::uuid,$3::uuid,$4::uuid,$6,$8,'Description privée',false,true,0,0,99)`, topicID, privateTopicID, authorID, forumID, "public-"+suffix, "private-"+suffix, "Sujet "+suffix, "Secret "+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO community.forum_topic_posts(id,topic_id,author_id,body) VALUES($1::uuid,$2::uuid,$3::uuid,'Réponse publique')`, postID, topicID, authorID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO community.forum_featured_topics(id,topic_id,display_order) VALUES($1::uuid,$2::uuid,1)`, featuredID, topicID); err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool)
	home, err := repository.Home(ctx, "fr", "")
	if err != nil || len(home.Forums) != 1 || home.Stats.Forums != 1 || home.Stats.Topics != 1 || home.Stats.Posts != 1 || len(home.Featured) != 1 {
		t.Fatalf("home=%#v err=%v", home, err)
	}
	page, err := repository.ListTopics(ctx, TopicQuery{Search: suffix, Forum: "general-" + suffix, Sort: "popular", Locale: "fr"})
	if err != nil || page.Page.Total != 1 || len(page.Items) != 1 || page.Items[0].PublicID != topicID || page.Items[0].Metrics.Posts != 1 {
		t.Fatalf("page=%#v err=%v", page, err)
	}
	detail, err := repository.FindTopic(ctx, "general-"+suffix, "public-"+suffix, "fr", "", 1, 20)
	if err != nil || detail.Topic.PublicID != topicID || len(detail.Posts) != 1 || detail.Posts[0].PublicID != postID {
		t.Fatalf("detail=%#v err=%v", detail, err)
	}
	if _, err := repository.FindTopic(ctx, "general-"+suffix, "private-"+suffix, "fr", "", 1, 20); !errors.Is(err, ErrTopicNotFound) {
		t.Fatalf("private topic leaked: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO professional.blocks(id,blocker_id,blocked_id,reason) VALUES($1::uuid,$2::uuid,$3::uuid,'forum integration')`, blockID, viewerID, authorID); err != nil {
		t.Fatal(err)
	}
	blocked, err := repository.ListTopics(ctx, TopicQuery{Search: suffix, Locale: "fr", ViewerID: viewerID})
	if err != nil || blocked.Page.Total != 0 {
		t.Fatalf("blocked topics leaked: %#v err=%v", blocked, err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM professional.blocks WHERE id=$1::uuid`, blockID); err != nil {
		t.Fatal(err)
	}

	topicKey := uuid.NewString()
	created, reused, err := repository.CreateTopic(ctx, CreateTopicCommand{ForumID: forumID, CreatorID: viewerID, Title: "Question " + suffix, Description: "Description de la question", IdempotencyKey: topicKey})
	if err != nil || reused || created.PublicID == "" || created.Viewer.Owner != true {
		t.Fatalf("created=%#v reused=%v err=%v", created, reused, err)
	}
	createdTopicID = created.PublicID
	replayed, reused, err := repository.CreateTopic(ctx, CreateTopicCommand{ForumID: forumID, CreatorID: viewerID, Title: "Question " + suffix, Description: "Description de la question", IdempotencyKey: topicKey})
	if err != nil || !reused || replayed.PublicID != createdTopicID {
		t.Fatalf("replayed=%#v reused=%v err=%v", replayed, reused, err)
	}
	if _, _, err := repository.CreateTopic(ctx, CreateTopicCommand{ForumID: forumID, CreatorID: viewerID, Title: "Autre question", Description: "Autre description", IdempotencyKey: topicKey}); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("expected idempotency conflict, got %v", err)
	}

	postKey := uuid.NewString()
	createdPost, count, reused, err := repository.AddPost(ctx, AddPostCommand{ForumID: forumID, TopicID: createdTopicID, AuthorID: authorID, Body: "Réponse native vérifiée", IdempotencyKey: postKey})
	if err != nil || reused || count != 1 || createdPost.PublicID == "" {
		t.Fatalf("createdPost=%#v count=%d reused=%v err=%v", createdPost, count, reused, err)
	}
	createdPostID = createdPost.PublicID
	replayedPost, count, reused, err := repository.AddPost(ctx, AddPostCommand{ForumID: forumID, TopicID: createdTopicID, AuthorID: authorID, Body: "Réponse native vérifiée", IdempotencyKey: postKey})
	if err != nil || !reused || count != 1 || replayedPost.PublicID != createdPostID {
		t.Fatalf("replayedPost=%#v count=%d reused=%v err=%v", replayedPost, count, reused, err)
	}
	liked, err := repository.ToggleTopicLike(ctx, createdTopicID, authorID)
	if err != nil || !liked.Active || liked.Count != 1 {
		t.Fatalf("topic like=%#v err=%v", liked, err)
	}
	unliked, err := repository.ToggleTopicLike(ctx, createdTopicID, authorID)
	if err != nil || unliked.Active || unliked.Count != 0 {
		t.Fatalf("topic unlike=%#v err=%v", unliked, err)
	}
	bookmarked, err := repository.ToggleTopicBookmark(ctx, createdTopicID, authorID)
	if err != nil || !bookmarked.Active {
		t.Fatalf("bookmark=%#v err=%v", bookmarked, err)
	}
	postLiked, err := repository.TogglePostLike(ctx, createdPostID, viewerID)
	if err != nil || !postLiked.Active || postLiked.Count != 1 {
		t.Fatalf("post like=%#v err=%v", postLiked, err)
	}

	var audits, events, leaks int
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM platform.audit_events WHERE resource_public_id=ANY($1::text[])`, []string{createdTopicID, createdPostID}).Scan(&audits); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_id=ANY($1::text[])`, []string{createdTopicID, createdPostID}).Scan(&events); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM platform.audit_events WHERE resource_public_id=ANY($1::text[]) AND (changes::text ILIKE '%Description de la question%' OR context::text ILIKE '%Réponse native%')`, []string{createdTopicID, createdPostID}).Scan(&leaks); err != nil {
		t.Fatal(err)
	}
	if audits != 2 || events != 5 || leaks != 0 {
		t.Fatalf("audits=%d events=%d leaks=%d", audits, events, leaks)
	}
}
