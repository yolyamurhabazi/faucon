package social

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresRepositorySocialWorkflow(t *testing.T) {
	databaseURL := os.Getenv("LMS_TEST_POSTGRES_URL")
	if databaseURL == "" {
		t.Skip("LMS_TEST_POSTGRES_URL is not configured")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	var authorID, actorID string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM identity.accounts WHERE legacy_id=2`).Scan(&authorID); err != nil {
		t.Skip("author fixture unavailable")
	}
	if err := pool.QueryRow(ctx, `SELECT id::text FROM identity.accounts WHERE legacy_id=38`).Scan(&actorID); err != nil {
		t.Skip("actor fixture unavailable")
	}

	postKey, commentKey, shareKey := uuid.NewString(), uuid.NewString(), uuid.NewString()
	blockID := "d2000000-0000-4000-8000-000000000001"
	var postID, commentID string
	cleanup := func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.blocks WHERE id=$1::uuid`, blockID)
		if postID != "" {
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.outbox_events WHERE aggregate_type='professional_social' AND (aggregate_id=$1 OR payload->>'subject_public_id'=$1)`, postID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.audit_events WHERE resource_public_id=$1 OR changes->>'post_public_id'=$1`, postID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM professional.social_events WHERE subject_id=$1::uuid OR payload->>'post_public_id'=$1::text`, postID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM professional.posts WHERE id=$1::uuid`, postID)
		}
	}
	cleanup()
	defer cleanup()

	repository := NewPostgresRepository(pool, "http://localhost:3000", os.TempDir())
	created, reused, err := repository.CreatePost(ctx, CreatePostCommand{AuthorID: authorID, Body: "Publication sociale de test", Language: "fr", Visibility: "public", CommentsEnabled: true, IdempotencyKey: postKey})
	if err != nil || reused || created.PublicID == "" {
		t.Fatalf("created=%#v reused=%v err=%v", created, reused, err)
	}
	postID = created.PublicID
	replayed, reused, err := repository.CreatePost(ctx, CreatePostCommand{AuthorID: authorID, Body: "Publication sociale de test", Language: "fr", Visibility: "public", CommentsEnabled: true, IdempotencyKey: postKey})
	if err != nil || !reused || replayed.PublicID != postID {
		t.Fatalf("replayed=%#v reused=%v err=%v", replayed, reused, err)
	}
	_, _, err = repository.CreatePost(ctx, CreatePostCommand{AuthorID: authorID, Body: "Contenu divergent", Language: "fr", Visibility: "public", CommentsEnabled: true, IdempotencyKey: postKey})
	if !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("idempotency conflict=%v", err)
	}

	reaction, err := repository.TogglePostReaction(ctx, postID, actorID, "celebrate")
	if err != nil || !reaction.Active || reaction.Count != 1 {
		t.Fatalf("reaction=%#v err=%v", reaction, err)
	}
	reaction, err = repository.TogglePostReaction(ctx, postID, actorID, "celebrate")
	if err != nil || reaction.Active || reaction.Count != 0 {
		t.Fatalf("reaction toggle=%#v err=%v", reaction, err)
	}

	bookmark, err := repository.ToggleBookmark(ctx, postID, actorID)
	if err != nil || !bookmark.Active {
		t.Fatalf("bookmark=%#v err=%v", bookmark, err)
	}
	comment, count, reused, err := repository.AddComment(ctx, AddCommentCommand{PostID: postID, AccountID: actorID, Body: "Commentaire idempotent", IdempotencyKey: commentKey})
	if err != nil || reused || count != 1 || comment.PublicID == "" {
		t.Fatalf("comment=%#v count=%d reused=%v err=%v", comment, count, reused, err)
	}
	commentID = comment.PublicID
	comment, count, reused, err = repository.AddComment(ctx, AddCommentCommand{PostID: postID, AccountID: actorID, Body: "Commentaire idempotent", IdempotencyKey: commentKey})
	if err != nil || !reused || count != 1 || comment.PublicID != commentID {
		t.Fatalf("comment replay=%#v count=%d reused=%v err=%v", comment, count, reused, err)
	}
	commentReaction, err := repository.ToggleCommentReaction(ctx, commentID, authorID, "support")
	if err != nil || !commentReaction.Active || commentReaction.Count != 1 {
		t.Fatalf("comment reaction=%#v err=%v", commentReaction, err)
	}

	share, reused, err := repository.RecordShare(ctx, ShareCommand{PostID: postID, AccountID: actorID, Type: "copy", Destination: "copy", IdempotencyKey: shareKey})
	if err != nil || reused || share.Count != 1 {
		t.Fatalf("share=%#v reused=%v err=%v", share, reused, err)
	}
	share, reused, err = repository.RecordShare(ctx, ShareCommand{PostID: postID, AccountID: actorID, Type: "copy", Destination: "copy", IdempotencyKey: shareKey})
	if err != nil || !reused || share.Count != 1 {
		t.Fatalf("share replay=%#v reused=%v err=%v", share, reused, err)
	}

	feed, err := repository.Feed(ctx, FeedQuery{Tab: "latest", ViewerID: actorID, Limit: 30})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, post := range feed.Posts {
		if post.PublicID == postID && post.Counts.Comments == 1 && post.Counts.Shares == 1 {
			found = true
		}
	}
	if !found {
		t.Fatalf("created post absent from feed: %#v", feed.Posts)
	}

	if _, err := pool.Exec(ctx, `INSERT INTO professional.blocks(id,blocker_id,blocked_id,reason) VALUES($1::uuid,$2::uuid,$3::uuid,'social integration test')`, blockID, authorID, actorID); err != nil {
		t.Fatal(err)
	}
	_, err = repository.ToggleBookmark(ctx, postID, actorID)
	if !errors.Is(err, ErrPostNotFound) && !errors.Is(err, ErrBlocked) {
		t.Fatalf("blocked interaction err=%v", err)
	}

	var outbox, audits, events int
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='professional_social' AND (aggregate_id=$1 OR payload->>'subject_public_id'=$1)`, postID).Scan(&outbox); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM platform.audit_events WHERE resource_public_id=$1 OR changes->>'post_public_id'=$1`, postID).Scan(&audits); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM professional.social_events WHERE subject_id=$1::uuid OR payload->>'post_public_id'=$1::text`, postID).Scan(&events); err != nil {
		t.Fatal(err)
	}
	if outbox < 4 || audits < 5 || events < 4 {
		t.Fatalf("events outbox=%d audits=%d social=%d", outbox, audits, events)
	}
}
