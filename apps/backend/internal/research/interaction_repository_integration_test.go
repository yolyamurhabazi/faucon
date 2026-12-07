package research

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

func TestResearchInteractionsAreViewerScopedIdempotentAndAudited(t *testing.T) {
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

	ownerID, actorID, commenterID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	recordID, blockID := uuid.NewString(), uuid.NewString()
	suffix := fmt.Sprint(time.Now().UnixNano())
	cleanup := func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.blocks WHERE id=$1::uuid`, blockID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.audit_events WHERE resource_type='research_record' AND resource_public_id=$1`, recordID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.outbox_events WHERE aggregate_type='research_record' AND aggregate_id=$1`, recordID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.idempotency_keys WHERE owner_public_id=ANY($1::uuid[])`, []string{actorID, commenterID})
		_, _ = pool.Exec(context.Background(), `DELETE FROM research.records WHERE id=$1::uuid`, recordID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM identity.accounts WHERE id=ANY($1::uuid[])`, []string{ownerID, actorID, commenterID})
	}
	cleanup()
	t.Cleanup(cleanup)

	if _, err := pool.Exec(ctx, `INSERT INTO identity.accounts(id,username,display_name,status,contact_verified) VALUES
($1::uuid,$4,'QA Research Owner','active',true),
($2::uuid,$5,'QA Research Actor','active',true),
($3::uuid,$6,'QA Research Commenter','active',true)`, ownerID, actorID, commenterID, "qa-research-owner-"+suffix, "qa-research-actor-"+suffix, "qa-research-commenter-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO research.records(id,owner_id,slug,type,language,status,publication_claim,access_level,rights_confirmed,published_at,created_at,updated_at)
VALUES($1::uuid,$2::uuid,$3,'journal_article','fr','published','community_deposit','public',true,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, recordID, ownerID, "qa-research-interactions-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO research.record_translations(record_id,locale,title,abstract)
VALUES($1::uuid,'fr',$2,'Résumé public')`, recordID, "QA interactions "+suffix); err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool, "https://lms.example")
	initial, err := repository.FindPublicForViewer(ctx, recordID, "fr", actorID)
	if err != nil || !initial.Viewer.Authenticated || initial.Viewer.Owner || initial.Viewer.Reaction != "" || initial.Viewer.Bookmarked {
		t.Fatalf("initial viewer state=%#v err=%v", initial.Viewer, err)
	}

	reactionKey := uuid.NewString()
	reaction, err := repository.ToggleRecordReaction(ctx, InteractionCommand{ActorID: actorID, TargetID: recordID, Type: "like", IdempotencyKey: reactionKey})
	if err != nil || !reaction.Active || reaction.Count != 1 || reaction.Reused {
		t.Fatalf("reaction=%#v err=%v", reaction, err)
	}
	replay, err := repository.ToggleRecordReaction(ctx, InteractionCommand{ActorID: actorID, TargetID: recordID, Type: "like", IdempotencyKey: reactionKey})
	if err != nil || !replay.Active || replay.Count != 1 || !replay.Reused {
		t.Fatalf("reaction replay=%#v err=%v", replay, err)
	}
	if _, err := repository.ToggleRecordReaction(ctx, InteractionCommand{ActorID: actorID, TargetID: recordID, Type: "support", IdempotencyKey: reactionKey}); !errors.Is(err, ErrInteractionIdempotency) {
		t.Fatalf("divergent reaction replay err=%v", err)
	}
	changed, err := repository.ToggleRecordReaction(ctx, InteractionCommand{ActorID: actorID, TargetID: recordID, Type: "support", IdempotencyKey: uuid.NewString()})
	if err != nil || !changed.Active || changed.Type != "support" || changed.Count != 1 {
		t.Fatalf("changed reaction=%#v err=%v", changed, err)
	}
	removed, err := repository.ToggleRecordReaction(ctx, InteractionCommand{ActorID: actorID, TargetID: recordID, Type: "support", IdempotencyKey: uuid.NewString()})
	if err != nil || removed.Active || removed.Count != 0 {
		t.Fatalf("removed reaction=%#v err=%v", removed, err)
	}

	bookmarkKey := uuid.NewString()
	bookmark, err := repository.ToggleBookmark(ctx, InteractionCommand{ActorID: actorID, TargetID: recordID, IdempotencyKey: bookmarkKey})
	if err != nil || !bookmark.Active || bookmark.Count != 1 {
		t.Fatalf("bookmark=%#v err=%v", bookmark, err)
	}
	bookmarkReplay, err := repository.ToggleBookmark(ctx, InteractionCommand{ActorID: actorID, TargetID: recordID, IdempotencyKey: bookmarkKey})
	if err != nil || !bookmarkReplay.Active || !bookmarkReplay.Reused || bookmarkReplay.Count != 1 {
		t.Fatalf("bookmark replay=%#v err=%v", bookmarkReplay, err)
	}

	rootKey := uuid.NewString()
	root, err := repository.CreateComment(ctx, CommentCommand{ActorID: actorID, RecordID: recordID, Body: "Commentaire racine confidentiel", IdempotencyKey: rootKey})
	if err != nil || root.Reused || root.Count != 1 || root.Comment.Body == "" || !root.Comment.Owner {
		t.Fatalf("root comment=%#v err=%v", root, err)
	}
	rootReplay, err := repository.CreateComment(ctx, CommentCommand{ActorID: actorID, RecordID: recordID, Body: "Commentaire racine confidentiel", IdempotencyKey: rootKey})
	if err != nil || !rootReplay.Reused || rootReplay.Comment.PublicID != root.Comment.PublicID || rootReplay.Count != 1 {
		t.Fatalf("root replay=%#v err=%v", rootReplay, err)
	}
	reply, err := repository.CreateComment(ctx, CommentCommand{ActorID: ownerID, RecordID: recordID, ParentID: root.Comment.PublicID, Body: "Réponse auteur", IdempotencyKey: uuid.NewString()})
	if err != nil || reply.Count != 2 {
		t.Fatalf("reply=%#v err=%v", reply, err)
	}
	if _, err := repository.CreateComment(ctx, CommentCommand{ActorID: actorID, RecordID: recordID, ParentID: reply.Comment.PublicID, Body: "Niveau trois interdit", IdempotencyKey: uuid.NewString()}); !errors.Is(err, ErrInteractionParent) {
		t.Fatalf("nested reply err=%v", err)
	}
	commentReaction, err := repository.ToggleCommentReaction(ctx, InteractionCommand{ActorID: ownerID, TargetID: root.Comment.PublicID, Type: "insightful", IdempotencyKey: uuid.NewString()})
	if err != nil || !commentReaction.Active || commentReaction.Count != 1 {
		t.Fatalf("comment reaction=%#v err=%v", commentReaction, err)
	}
	third, err := repository.CreateComment(ctx, CommentCommand{ActorID: commenterID, RecordID: recordID, Body: "Commentaire qui sera masqué par blocage", IdempotencyKey: uuid.NewString()})
	if err != nil || third.Count != 3 {
		t.Fatalf("third comment=%#v err=%v", third, err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO professional.blocks(id,blocker_id,blocked_id,reason) VALUES($1::uuid,$2::uuid,$3::uuid,'research interaction test')`, blockID, actorID, commenterID); err != nil {
		t.Fatal(err)
	}

	detail, err := repository.FindPublicForViewer(ctx, recordID, "fr", actorID)
	if err != nil || !detail.Viewer.Bookmarked || detail.Viewer.Reaction != "" || detail.Metrics.Comments != 3 || detail.Metrics.Bookmarks != 1 || len(detail.Comments) != 1 || len(detail.Comments[0].Replies) != 1 || detail.Comments[0].ViewerReaction != "" || detail.Comments[0].Reactions != 1 {
		t.Fatalf("viewer detail=%#v err=%v", detail, err)
	}
	if _, err := repository.CreateComment(ctx, CommentCommand{ActorID: commenterID, RecordID: recordID, Body: "Toujours autorisé avec le propriétaire", IdempotencyKey: uuid.NewString()}); err != nil {
		t.Fatalf("unrelated commenter should still interact: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE professional.blocks SET blocked_id=$2::uuid WHERE id=$1::uuid`, blockID, ownerID); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.ToggleBookmark(ctx, InteractionCommand{ActorID: actorID, TargetID: recordID, IdempotencyKey: uuid.NewString()}); !errors.Is(err, ErrInteractionBlocked) {
		t.Fatalf("blocked record interaction err=%v", err)
	}
	if _, err := repository.FindPublicForViewer(ctx, recordID, "fr", actorID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("blocked detail should be hidden, got %v", err)
	}

	var audits, outbox, leaks, notifications, notificationLeaks int
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM platform.audit_events WHERE resource_type='research_record' AND resource_public_id=$1`, recordID).Scan(&audits); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='research_record' AND aggregate_id=$1`, recordID).Scan(&outbox); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM (
SELECT changes::text value FROM platform.audit_events WHERE resource_public_id=$1
UNION ALL SELECT payload::text FROM platform.outbox_events WHERE aggregate_id=$1
) entry WHERE value ILIKE '%confidentiel%' OR value ILIKE '%masqué%'`, recordID).Scan(&leaks); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*)::int,count(*) FILTER (WHERE title_i18n::text ILIKE '%confidentiel%' OR body_i18n::text ILIKE '%confidentiel%' OR data::text ILIKE '%confidentiel%' OR title_i18n::text ILIKE '%masqué%' OR body_i18n::text ILIKE '%masqué%' OR data::text ILIKE '%masqué%')::int
FROM platform.notifications WHERE resource_type='research_record' AND resource_public_id=$1`, recordID).Scan(&notifications, &notificationLeaks); err != nil {
		t.Fatal(err)
	}
	if audits != 9 || outbox != 9 || leaks != 0 || notifications != 4 || notificationLeaks != 0 {
		t.Fatalf("audits=%d outbox=%d leaks=%d notifications=%d notification_leaks=%d", audits, outbox, leaks, notifications, notificationLeaks)
	}
}
