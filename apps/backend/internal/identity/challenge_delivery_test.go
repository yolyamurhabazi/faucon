package identity

import (
	"context"
	"crypto/sha256"
	"errors"
	"strings"
	"testing"
	"time"

	"lms.local/platform/internal/platform/mailer"
)

type challengeDeliveryRepositoryStub struct {
	event      ChallengeDeliveryEvent
	delivery   ChallengeDelivery
	claimErr   error
	loadErr    error
	completed  bool
	failed     bool
	retryAfter time.Duration
}

func (stub *challengeDeliveryRepositoryStub) Claim(context.Context, string, time.Time, time.Duration) (ChallengeDeliveryEvent, error) {
	return stub.event, stub.claimErr
}
func (stub *challengeDeliveryRepositoryStub) Load(context.Context, string, time.Time) (ChallengeDelivery, error) {
	return stub.delivery, stub.loadErr
}
func (stub *challengeDeliveryRepositoryStub) Complete(context.Context, string, string, time.Time) error {
	stub.completed = true
	return nil
}
func (stub *challengeDeliveryRepositoryStub) Fail(_ context.Context, _, _ string, _ int, _ time.Time, retryAfter time.Duration) error {
	stub.failed = true
	stub.retryAfter = retryAfter
	return nil
}

type mailSenderStub struct {
	message mailer.Message
	err     error
}

func (stub *mailSenderStub) Send(_ context.Context, message mailer.Message) error {
	stub.message = message
	return stub.err
}

func TestChallengeDeliveryWorkerSendsBrandedCodeAndSecureLink(t *testing.T) {
	pepper := "0123456789abcdef0123456789abcdef"
	now := time.Date(2026, 9, 23, 12, 0, 0, 0, time.UTC)
	challengeID := "2997198b-10f6-4e23-a5f6-9bba613dc148"
	worker, repository, sender := challengeDeliveryWorkerForTest(t, pepper, now, challengeID)
	processed, err := worker.RunOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !processed || !repository.completed || repository.failed {
		t.Fatalf("processed=%v completed=%v failed=%v", processed, repository.completed, repository.failed)
	}
	if sender.message.To != "user@example.test" || !strings.Contains(sender.message.Subject, "Vérifiez") {
		t.Fatalf("unexpected message metadata: %#v", sender.message)
	}
	if !strings.Contains(sender.message.TextBody, "123456") || !strings.Contains(sender.message.TextBody, "challenge_id="+challengeID) || !strings.Contains(sender.message.HTMLBody, "FAUCON TECH") {
		t.Fatal("message does not contain the code, secure link and existing brand")
	}
}

func TestChallengeDeliveryWorkerRetriesTransportFailureWithoutLeakingSecret(t *testing.T) {
	pepper := "0123456789abcdef0123456789abcdef"
	now := time.Date(2026, 9, 23, 12, 0, 0, 0, time.UTC)
	worker, repository, sender := challengeDeliveryWorkerForTest(t, pepper, now, "e662f15b-2c70-42a4-83bb-43e38bcc22b3")
	sender.err = errors.New("provider rejected secret 123456")
	processed, err := worker.RunOnce(context.Background())
	if !processed || err == nil || !repository.failed || repository.completed || repository.retryAfter != time.Minute {
		t.Fatalf("processed=%v err=%v failed=%v completed=%v retry=%v", processed, err, repository.failed, repository.completed, repository.retryAfter)
	}
	if strings.Contains(err.Error(), "123456") {
		t.Fatal("transport error leaked provider details or the confirmation code")
	}
}

func TestChallengeDeliveryWorkerTreatsExpiredChallengeAsCompleted(t *testing.T) {
	repository := &challengeDeliveryRepositoryStub{
		event: ChallengeDeliveryEvent{ID: "event-id", ChallengeID: "challenge-id", Attempts: 1}, loadErr: ErrNotFound,
	}
	worker, err := NewChallengeDeliveryWorker(repository, &mailSenderStub{}, "worker", "https://lms.example.test", "FAUCON TECH", "0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	processed, err := worker.RunOnce(context.Background())
	if err != nil || !processed || !repository.completed {
		t.Fatalf("processed=%v completed=%v err=%v", processed, repository.completed, err)
	}
}

func challengeDeliveryWorkerForTest(t *testing.T, pepper string, now time.Time, challengeID string) (*ChallengeDeliveryWorker, *challengeDeliveryRepositoryStub, *mailSenderStub) {
	t.Helper()
	key := sha256KeyForChallenge(pepper)
	encrypted, err := encryptChallengeDelivery(key, challengeID, "123456", strings.Repeat("a", 43))
	if err != nil {
		t.Fatal(err)
	}
	service := &ChallengeService{pepper: []byte(pepper)}
	repository := &challengeDeliveryRepositoryStub{
		event: ChallengeDeliveryEvent{ID: "67b18844-04ae-43fd-a348-2767dd2bcd74", ChallengeID: challengeID, Attempts: 1},
		delivery: ChallengeDelivery{
			ChallengeID: challengeID, Destination: "user@example.test", Locale: "fr",
			Purpose: ChallengeEmailVerification, Encrypted: encrypted,
			DestinationHash: service.privateHash("destination:user@example.test"), ExpiresAt: now.Add(15 * time.Minute),
		},
	}
	sender := &mailSenderStub{}
	worker, err := NewChallengeDeliveryWorker(repository, sender, "worker-test", "https://lms.example.test", "FAUCON TECH", pepper)
	if err != nil {
		t.Fatal(err)
	}
	worker.now = func() time.Time { return now }
	return worker, repository, sender
}

func sha256KeyForChallenge(pepper string) []byte {
	key := sha256.Sum256([]byte("identity-challenge-encryption:" + pepper))
	return key[:]
}
