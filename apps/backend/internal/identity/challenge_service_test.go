package identity

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

type challengeRepositoryStub struct {
	account           ChallengeAccount
	findErr           error
	created           *Challenge
	consumedID        string
	consumedHash      []byte
	consumedLinkProof bool
	passwordHash      string
}

func (stub *challengeRepositoryStub) FindChallengeAccount(context.Context, string) (ChallengeAccount, error) {
	return stub.account, stub.findErr
}

func (stub *challengeRepositoryStub) CreateChallenge(_ context.Context, challenge Challenge) error {
	copy := challenge
	stub.created = &copy
	return nil
}

func (stub *challengeRepositoryStub) ConsumeEmailVerification(_ context.Context, challengeID string, proofHash []byte, linkProof bool, _ time.Time) error {
	stub.consumedID = challengeID
	stub.consumedHash = append([]byte(nil), proofHash...)
	stub.consumedLinkProof = linkProof
	return nil
}

func (stub *challengeRepositoryStub) ConsumePasswordReset(_ context.Context, challengeID string, proofHash []byte, linkProof bool, passwordHash string, _ time.Time) error {
	stub.consumedID = challengeID
	stub.consumedHash = append([]byte(nil), proofHash...)
	stub.consumedLinkProof = linkProof
	stub.passwordHash = passwordHash
	return nil
}

func newChallengeServiceForTest(t *testing.T, repository ChallengeRepository) *ChallengeService {
	t.Helper()
	service, err := NewChallengeService(repository, &limiterStub{allowed: true}, "0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	service.now = func() time.Time { return time.Date(2026, 9, 23, 12, 0, 0, 0, time.UTC) }
	return service
}

func TestChallengeIssueEncryptsDeliveryAndStoresOnlyProofHashes(t *testing.T) {
	repository := &challengeRepositoryStub{account: ChallengeAccount{
		ID: "c8acfd41-20e7-46c9-81f5-770d1ab967cd", Email: "user@example.test", Status: "active",
	}}
	service := newChallengeServiceForTest(t, repository)
	receipt, _, err := service.Issue(context.Background(), "USER@example.test", ChallengeEmailVerification, SessionFingerprint{IPAddress: "127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	if repository.created == nil || receipt.ChallengeID != repository.created.ID {
		t.Fatal("challenge was not persisted")
	}
	if len(repository.created.CodeHash) != sha256.Size || len(repository.created.LinkTokenHash) != sha256.Size || len(repository.created.DestinationHash) != sha256.Size {
		t.Fatal("challenge proof hashes were not persisted as SHA-256 HMAC values")
	}
	payload := decryptChallengeDeliveryForTest(t, service.encryptionKey, repository.created.ID, repository.created.EncryptedDelivery)
	if len(payload.Code) != 6 || len(payload.Token) != 43 {
		t.Fatalf("unexpected encrypted delivery payload shape: code=%d token=%d", len(payload.Code), len(payload.Token))
	}
	if string(repository.created.CodeHash) != string(service.privateHash("challenge:email_verification:code:"+payload.Code)) {
		t.Fatal("stored code hash does not match the encrypted proof")
	}
	if string(repository.created.LinkTokenHash) != string(service.privateHash("challenge:email_verification:token:"+payload.Token)) {
		t.Fatal("stored link hash does not match the encrypted proof")
	}
}

func TestChallengeIssueDoesNotRevealUnknownAccount(t *testing.T) {
	repository := &challengeRepositoryStub{findErr: ErrNotFound}
	service := newChallengeServiceForTest(t, repository)
	receipt, _, err := service.Issue(context.Background(), "unknown@example.test", ChallengePasswordReset, SessionFingerprint{})
	if err != nil {
		t.Fatal(err)
	}
	if receipt.ChallengeID == "" || receipt.ExpiresAt.IsZero() || repository.created != nil {
		t.Fatalf("anti-enumeration receipt is incomplete: %#v", receipt)
	}
}

func TestChallengeProofsArePurposeBound(t *testing.T) {
	repository := &challengeRepositoryStub{}
	service := newChallengeServiceForTest(t, repository)
	challengeID := "fbd8cfd6-1f3e-4121-8677-f05478194be7"
	if err := service.VerifyEmail(context.Background(), ChallengeProof{ChallengeID: challengeID, Code: "123456"}); err != nil {
		t.Fatal(err)
	}
	expected := service.privateHash("challenge:email_verification:code:123456")
	if repository.consumedID != challengeID || repository.consumedLinkProof || string(repository.consumedHash) != string(expected) {
		t.Fatal("email verification proof was not purpose-bound")
	}
	if err := service.VerifyEmail(context.Background(), ChallengeProof{ChallengeID: challengeID, Code: "123456", Token: "also-present"}); !errors.Is(err, ErrChallengeInvalid) {
		t.Fatalf("ambiguous proof returned %v", err)
	}
}

func TestPasswordResetEnforcesPolicyAndHashesPassword(t *testing.T) {
	repository := &challengeRepositoryStub{}
	service := newChallengeServiceForTest(t, repository)
	proof := ChallengeProof{ChallengeID: "34a113db-e784-4dd0-87bc-2e7139183ad3", Code: "654321"}
	if err := service.ResetPassword(context.Background(), proof, "short"); !errors.Is(err, ErrPasswordPolicy) {
		t.Fatalf("short password returned %v", err)
	}
	if err := service.ResetPassword(context.Background(), proof, "a-secure-new-password"); err != nil {
		t.Fatal(err)
	}
	if repository.passwordHash == "" || repository.passwordHash == "a-secure-new-password" || !verifyPassword("a-secure-new-password", repository.passwordHash, "bcrypt") {
		t.Fatal("new password was not bcrypt-hashed")
	}
}

type challengeDeliveryForTest struct {
	Code  string `json:"code"`
	Token string `json:"token"`
}

func decryptChallengeDeliveryForTest(t *testing.T, key []byte, challengeID string, encrypted []byte) challengeDeliveryForTest {
	t.Helper()
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	if len(encrypted) <= aead.NonceSize() {
		t.Fatal("encrypted delivery is too short")
	}
	plaintext, err := aead.Open(nil, encrypted[:aead.NonceSize()], encrypted[aead.NonceSize():], []byte(challengeID))
	if err != nil {
		t.Fatal(err)
	}
	var payload challengeDeliveryForTest
	if err := json.Unmarshal(plaintext, &payload); err != nil {
		t.Fatal(err)
	}
	return payload
}
