package messaging

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresRepositoryMessagingWorkflow(t *testing.T) {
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

	var learnerID, teacherID, teacherUsername, outsiderID string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM identity.accounts WHERE legacy_id=2`).Scan(&learnerID); err != nil {
		t.Skip("learner fixture is unavailable")
	}
	if err := pool.QueryRow(ctx, `SELECT id::text,username FROM identity.accounts WHERE legacy_id=3`).Scan(&teacherID, &teacherUsername); err != nil {
		t.Skip("teacher fixture is unavailable")
	}
	if err := pool.QueryRow(ctx, `SELECT id::text FROM identity.accounts WHERE legacy_id NOT IN (2,3) AND status='active' AND deleted_at IS NULL ORDER BY legacy_id LIMIT 1`).Scan(&outsiderID); err != nil {
		t.Skip("outsider fixture is unavailable")
	}

	conversationID := "d1000000-0000-4000-8000-000000000001"
	participantOneID := "d1000000-0000-4000-8000-000000000002"
	participantTwoID := "d1000000-0000-4000-8000-000000000003"
	firstMessageID := "d1000000-0000-4000-8000-000000000004"
	replyMessageID := "d1000000-0000-4000-8000-000000000005"
	connectionID := "d1000000-0000-4000-8000-000000000006"
	blockID := "d1000000-0000-4000-8000-000000000007"
	cleanup := func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.outbox_events WHERE aggregate_type='professional_conversation' AND aggregate_id=$1`, conversationID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.audit_events WHERE (resource_type='professional_message' AND context->>'conversation_public_id'=$1) OR (resource_type='professional_conversation' AND resource_public_id=$1)`, conversationID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.blocks WHERE id=$1::uuid`, blockID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.messages WHERE conversation_id=$1::uuid`, conversationID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.conversation_participants WHERE conversation_id=$1::uuid`, conversationID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.conversations WHERE id=$1::uuid`, conversationID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.connections WHERE id=$1::uuid`, connectionID)
	}
	cleanup()
	defer cleanup()

	if _, err := pool.Exec(ctx, `INSERT INTO professional.connections(id,source_kind,source_legacy_id,requester_id,addressee_id,status) VALUES($1::uuid,'professional_follow',990001,$2::uuid,$3::uuid,'accepted')`, connectionID, learnerID, teacherID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO professional.conversations(id,type,created_by,created_at,updated_at) VALUES($1::uuid,'direct',$2::uuid,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, conversationID, learnerID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO professional.conversation_participants(id,conversation_id,account_id,role,joined_at) VALUES($1::uuid,$3::uuid,$4::uuid,'owner',CURRENT_TIMESTAMP),($2::uuid,$3::uuid,$5::uuid,'member',CURRENT_TIMESTAMP)`, participantOneID, participantTwoID, conversationID, learnerID, teacherID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO professional.messages(id,legacy_id,conversation_id,sender_id,type,body,created_at,updated_at) VALUES($1::uuid,990001,$3::uuid,$4::uuid,'text','Bonjour du professeur',CURRENT_TIMESTAMP-INTERVAL '2 minutes',CURRENT_TIMESTAMP-INTERVAL '2 minutes'),($2::uuid,990002,$3::uuid,$5::uuid,'text','Merci pour votre message',CURRENT_TIMESTAMP-INTERVAL '1 minute',CURRENT_TIMESTAMP-INTERVAL '1 minute')`, firstMessageID, replyMessageID, conversationID, teacherID, learnerID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE professional.messages SET reply_to_id=$1::uuid WHERE id=$2::uuid`, firstMessageID, replyMessageID); err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool)
	workspace, err := repository.Workspace(ctx, learnerID, conversationID, "", 40)
	if err != nil {
		t.Fatal(err)
	}
	if workspace.ActiveConversation == nil || workspace.ActiveConversation.PublicID != conversationID || len(workspace.ActiveConversation.Messages) != 2 || workspace.ActiveConversation.Messages[1].ReplyTo == nil {
		t.Fatalf("unexpected workspace: %#v", workspace)
	}
	if workspace.ActiveConversation.Messages[0].Mine || !workspace.ActiveConversation.Messages[1].Mine {
		t.Fatalf("unexpected message ownership: %#v", workspace.ActiveConversation.Messages)
	}

	recipients, err := repository.Recipients(ctx, learnerID, teacherUsername, 12)
	if err != nil || len(recipients.Recipients) != 1 || recipients.Recipients[0].PublicID != teacherID {
		t.Fatalf("recipients=%#v err=%v", recipients, err)
	}
	existing, err := repository.StartDirect(ctx, learnerID, "legacy:3")
	if err != nil || existing.PublicID != conversationID {
		t.Fatalf("existing conversation=%#v err=%v", existing, err)
	}
	if _, err := repository.Conversation(ctx, outsiderID, conversationID, "", 50); !errors.Is(err, ErrConversationNotFound) {
		t.Fatalf("outsider access error=%v", err)
	}

	key := uuid.NewString()
	legacyReplyID := int64(990001)
	sent, err := repository.Send(ctx, SendCommand{ConversationID: conversationID, SenderID: learnerID, Body: "Message idempotent", ReplyToLegacyID: &legacyReplyID, IdempotencyKey: key})
	if err != nil || sent.Reused || sent.Message.Body != "Message idempotent" || sent.Message.ReplyTo == nil {
		t.Fatalf("sent=%#v err=%v", sent, err)
	}
	replayed, err := repository.Send(ctx, SendCommand{ConversationID: conversationID, SenderID: learnerID, Body: "Ne doit pas remplacer", IdempotencyKey: key})
	if err != nil || !replayed.Reused || replayed.Message.PublicID != sent.Message.PublicID || replayed.Message.Body != "Message idempotent" {
		t.Fatalf("replay=%#v err=%v", replayed, err)
	}

	results, err := repository.SearchMessages(ctx, learnerID, conversationID, "professeur", 30)
	if err != nil || len(results) != 1 || results[0].PublicID != firstMessageID {
		t.Fatalf("search=%#v err=%v", results, err)
	}
	muted, archived := true, true
	updated, err := repository.UpdatePreferences(ctx, learnerID, conversationID, PreferenceCommand{Muted: &muted, Archived: &archived})
	if err != nil || !updated.Muted || !updated.Archived {
		t.Fatalf("preferences=%#v err=%v", updated, err)
	}
	if err := repository.MarkRead(ctx, learnerID, conversationID); err != nil {
		t.Fatal(err)
	}

	if _, err := pool.Exec(ctx, `INSERT INTO professional.blocks(id,blocker_id,blocked_id,reason) VALUES($1::uuid,$2::uuid,$3::uuid,'integration test')`, blockID, teacherID, learnerID); err != nil {
		t.Fatal(err)
	}
	_, err = repository.Send(ctx, SendCommand{ConversationID: conversationID, SenderID: learnerID, Body: "Blocked", IdempotencyKey: uuid.NewString()})
	if !errors.Is(err, ErrBlocked) {
		t.Fatalf("blocked send error=%v", err)
	}

	var messages, events, audits int
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM professional.messages WHERE conversation_id=$1::uuid`, conversationID).Scan(&messages); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='professional_conversation' AND aggregate_id=$1`, conversationID).Scan(&events); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM platform.audit_events WHERE resource_type='professional_message' AND context->>'conversation_public_id'=$1`, conversationID).Scan(&audits); err != nil {
		t.Fatal(err)
	}
	if messages != 3 || events != 1 || audits != 1 {
		t.Fatalf("counts messages=%d events=%d audits=%d", messages, events, audits)
	}
	if updated.UpdatedAt == "" {
		t.Fatal("conversation timestamp is missing")
	}
}
