package contact

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"lms.local/platform/internal/platform/mailer"
)

type replyDeliveryRepositoryStub struct {
	delivery  ReplyDelivery
	claimErr  error
	delivered bool
	failed    bool
	next      time.Time
}

func (stub *replyDeliveryRepositoryStub) ClaimReply(context.Context, string, time.Time) (ReplyDelivery, error) {
	return stub.delivery, stub.claimErr
}
func (stub *replyDeliveryRepositoryStub) MarkReplyDelivered(context.Context, string, string, time.Time) error {
	stub.delivered = true
	return nil
}
func (stub *replyDeliveryRepositoryStub) MarkReplyFailed(_ context.Context, _, _, _ string, next time.Time) error {
	stub.failed, stub.next = true, next
	return nil
}

type contactSenderStub struct {
	message mailer.Message
	err     error
}

func (stub *contactSenderStub) Send(_ context.Context, message mailer.Message) error {
	stub.message = message
	return stub.err
}

func TestContactReplyWorkerDeliversEscapedTemplate(t *testing.T) {
	now := time.Date(2026, time.October, 22, 12, 0, 0, 0, time.UTC)
	repository := &replyDeliveryRepositoryStub{delivery: ReplyDelivery{MessageID: "10000000-0000-4000-8000-000000000001", Email: "person@example.test", Name: "Aubin <Admin>", Subject: "Assistance", Reply: "Bonjour <script>alert(1)</script>", Attempts: 1}}
	sender := &contactSenderStub{}
	worker, err := NewReplyDeliveryWorker(repository, sender, "worker-1", "LMS Test")
	if err != nil {
		t.Fatal(err)
	}
	worker.now = func() time.Time { return now }
	processed, err := worker.RunOnce(context.Background())
	if err != nil || !processed || !repository.delivered || sender.message.To != "person@example.test" || strings.Contains(sender.message.HTMLBody, "<script>") || !strings.Contains(sender.message.HTMLBody, "&lt;script&gt;") {
		t.Fatalf("processed=%v delivered=%v message=%#v err=%v", processed, repository.delivered, sender.message, err)
	}
}

func TestContactReplyWorkerBacksOffAndHandlesEmptyQueue(t *testing.T) {
	now := time.Date(2026, time.October, 22, 12, 0, 0, 0, time.UTC)
	repository := &replyDeliveryRepositoryStub{delivery: ReplyDelivery{MessageID: "10000000-0000-4000-8000-000000000001", Email: "person@example.test", Name: "Aubin", Subject: "Assistance", Reply: "Réponse", Attempts: 2}}
	sender := &contactSenderStub{err: errors.New("smtp secret")}
	worker, _ := NewReplyDeliveryWorker(repository, sender, "worker-1", "LMS")
	worker.now = func() time.Time { return now }
	processed, err := worker.RunOnce(context.Background())
	if !processed || err == nil || !repository.failed || !repository.next.Equal(now.Add(4*time.Minute)) || strings.Contains(err.Error(), "smtp secret") {
		t.Fatalf("processed=%v failed=%v next=%s err=%v", processed, repository.failed, repository.next, err)
	}
	repository.claimErr = ErrNotFound
	processed, err = worker.RunOnce(context.Background())
	if processed || err != nil {
		t.Fatalf("empty queue processed=%v err=%v", processed, err)
	}
}
