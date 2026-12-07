package contact

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresContactSubmissionIsIdempotentAndEventSafe(t *testing.T) {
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
	repository := NewPostgresRepository(pool)
	requestID := uuid.NewString()
	input := Submission{Name: "QA Contact", Email: "qa-contact@example.test", Phone: "+243 800 000 000", Subject: "Preuve contact", Message: "Message de preuve idempotente pour le module contact."}
	var messageID string
	defer func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.outbox_events WHERE aggregate_type='contact_message' AND aggregate_id=$1`, messageID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.contact_messages WHERE request_id=$1::uuid`, requestID)
	}()

	created, err := repository.Submit(ctx, "", requestID, submissionHash(input), input)
	if err != nil || created.PublicID == "" || created.Reused {
		t.Fatalf("created=%#v err=%v", created, err)
	}
	messageID = created.PublicID
	replayed, err := repository.Submit(ctx, "", requestID, submissionHash(input), input)
	if err != nil || !replayed.Reused || replayed.PublicID != created.PublicID {
		t.Fatalf("replayed=%#v err=%v", replayed, err)
	}
	changed := input
	changed.Subject = "Autre sujet"
	_, err = repository.Submit(ctx, "", requestID, submissionHash(changed), changed)
	if !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("conflicting replay err=%v", err)
	}
	var eventCount, privateCopies int
	if err = pool.QueryRow(ctx, `SELECT count(*)::int,count(*) FILTER (WHERE payload::text ILIKE '%qa-contact%' OR payload::text ILIKE '%Message de preuve%')::int FROM platform.outbox_events WHERE aggregate_type='contact_message' AND aggregate_id=$1`, messageID).Scan(&eventCount, &privateCopies); err != nil || eventCount != 1 || privateCopies != 0 {
		t.Fatalf("events=%d private=%d err=%v", eventCount, privateCopies, err)
	}
}

func TestPostgresContactAdministrationIsAuditedIdempotentAndDeliverable(t *testing.T) {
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
	repository := NewPostgresRepository(pool)
	requestID, replyRequestID, deleteRequestID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	actorID := uuid.NewString()
	input := Submission{Name: "QA Admin Contact", Email: "qa-contact-admin@example.test", Phone: "+243 800 000 001", Subject: "Preuve administration", Message: "Message de preuve pour la file administrative de contact."}
	created, err := repository.Submit(ctx, "", requestID, submissionHash(input), input)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.audit_events WHERE resource_type='contact_message' AND resource_public_id=$1`, created.PublicID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.outbox_events WHERE aggregate_type='contact_message' AND aggregate_id=$1`, created.PublicID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.contact_messages WHERE id=$1::uuid`, created.PublicID)
	}()

	page, err := repository.ListAdmin(ctx, AdminQuery{Search: "QA Admin", Status: "pending", Page: 1, PerPage: 20})
	if err != nil || page.Page.Total != 1 || len(page.Items) != 1 || page.Items[0].PublicID != created.PublicID {
		t.Fatalf("page=%#v err=%v", page, err)
	}
	command := ReplyCommand{ActorID: actorID, MessageID: created.PublicID, RequestID: replyRequestID, RequestHash: replyHash("Réponse administrative vérifiée."), Reply: "Réponse administrative vérifiée.", CorrelationID: "qa-contact-admin", IPAddress: "127.0.0.1", UserAgent: "integration-test"}
	replied, err := repository.Reply(ctx, command)
	if err != nil || replied.Reused || replied.Message.ReplyDelivery != "pending" {
		t.Fatalf("reply=%#v err=%v", replied, err)
	}
	replayed, err := repository.Reply(ctx, command)
	if err != nil || !replayed.Reused {
		t.Fatalf("replayed=%#v err=%v", replayed, err)
	}
	delivery, err := repository.ClaimReply(ctx, "qa-worker", time.Now().UTC())
	if err != nil || delivery.MessageID != created.PublicID || delivery.Email != input.Email {
		t.Fatalf("delivery=%#v err=%v", delivery, err)
	}
	if err = repository.MarkReplyDelivered(ctx, created.PublicID, "qa-worker", time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	found, err := repository.FindAdmin(ctx, created.PublicID)
	if err != nil || found.ReplyDelivery != "sent" || found.ReplyDeliveredAt == nil {
		t.Fatalf("found=%#v err=%v", found, err)
	}
	deleteCommand := DeleteCommand{ActorID: actorID, MessageID: created.PublicID, RequestID: deleteRequestID, CorrelationID: "qa-contact-delete", IPAddress: "127.0.0.1", UserAgent: "integration-test"}
	reused, err := repository.Delete(ctx, deleteCommand)
	if err != nil || reused {
		t.Fatalf("delete reused=%v err=%v", reused, err)
	}
	reused, err = repository.Delete(ctx, deleteCommand)
	if err != nil || !reused {
		t.Fatalf("delete replay reused=%v err=%v", reused, err)
	}
	if _, err = repository.FindAdmin(ctx, created.PublicID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted message remains visible: %v", err)
	}
	var audits, events, privateCopies int
	if err = pool.QueryRow(ctx, `SELECT
(SELECT count(*)::int FROM platform.audit_events WHERE resource_type='contact_message' AND resource_public_id=$1),
(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='contact_message' AND aggregate_id=$1),
(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='contact_message' AND aggregate_id=$1 AND (payload::text ILIKE '%qa-contact-admin%' OR metadata::text ILIKE '%Réponse administrative%'))`, created.PublicID).Scan(&audits, &events, &privateCopies); err != nil || audits != 2 || events != 3 || privateCopies != 0 {
		t.Fatalf("audits=%d events=%d private=%d err=%v", audits, events, privateCopies, err)
	}
}
