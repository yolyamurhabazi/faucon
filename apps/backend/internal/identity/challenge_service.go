package identity

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type ChallengeService struct {
	repository    ChallengeRepository
	limiter       LoginRateLimiter
	pepper        []byte
	encryptionKey []byte
	now           func() time.Time
}

func NewChallengeService(repository ChallengeRepository, limiter LoginRateLimiter, pepper string) (*ChallengeService, error) {
	if repository == nil || limiter == nil || len(pepper) < 32 {
		return nil, errors.New("challenge dependencies and a 32-byte authentication pepper are required")
	}
	key := sha256.Sum256([]byte("identity-challenge-encryption:" + pepper))
	return &ChallengeService{
		repository: repository, limiter: limiter, pepper: []byte(pepper), encryptionKey: key[:],
		now: func() time.Time { return time.Now().UTC() },
	}, nil
}

func (service *ChallengeService) Issue(ctx context.Context, identifier string, purpose ChallengePurpose, fingerprint SessionFingerprint) (ChallengeReceipt, time.Duration, error) {
	identifier = normalizeIdentifier(identifier)
	if identifier == "" || (purpose != ChallengeEmailVerification && purpose != ChallengePasswordReset) {
		return ChallengeReceipt{}, 0, ErrChallengeInvalid
	}
	now := service.now()
	fakeID := uuid.NewString()
	receipt := ChallengeReceipt{ChallengeID: fakeID, ExpiresIn: 15 * time.Minute, ExpiresAt: now.Add(15 * time.Minute)}
	rateKey := "challenge:" + string(purpose) + ":" + base64.RawURLEncoding.EncodeToString(service.privateHash(identifier+":"+fingerprint.IPAddress))
	allowed, retry, err := service.limiter.Allow(ctx, rateKey, 3, time.Hour)
	if err != nil {
		return ChallengeReceipt{}, 0, err
	}
	if !allowed {
		return ChallengeReceipt{}, retry, ErrRateLimited
	}
	account, err := service.repository.FindChallengeAccount(ctx, identifier)
	if errors.Is(err, ErrNotFound) || (err == nil && (account.Status != "active" || (purpose == ChallengeEmailVerification && account.Verified))) {
		_, _, _ = newChallengeSecrets()
		return receipt, 0, nil
	}
	if err != nil {
		return ChallengeReceipt{}, 0, err
	}
	code, linkToken, err := newChallengeSecrets()
	if err != nil {
		return ChallengeReceipt{}, 0, err
	}
	challengeID := uuid.NewString()
	receipt.ChallengeID = challengeID
	delivery, err := encryptChallengeDelivery(service.encryptionKey, challengeID, code, linkToken)
	if err != nil {
		return ChallengeReceipt{}, 0, err
	}
	challenge := Challenge{
		ID: challengeID, AccountID: account.ID, Purpose: purpose,
		DestinationHash:   service.privateHash("destination:" + strings.ToLower(account.Email)),
		CodeHash:          service.privateHash("challenge:" + string(purpose) + ":code:" + code),
		LinkTokenHash:     service.privateHash("challenge:" + string(purpose) + ":token:" + linkToken),
		EncryptedDelivery: delivery, ResendAvailableAt: now.Add(time.Minute), ExpiresAt: receipt.ExpiresAt,
	}
	if err := service.repository.CreateChallenge(ctx, challenge); err != nil {
		return ChallengeReceipt{}, 0, err
	}
	return receipt, 0, nil
}

func (service *ChallengeService) VerifyEmail(ctx context.Context, proof ChallengeProof) error {
	hash, linkProof, err := service.proofHash(ChallengeEmailVerification, proof)
	if err != nil {
		return err
	}
	return service.repository.ConsumeEmailVerification(ctx, proof.ChallengeID, hash, linkProof, service.now())
}

func (service *ChallengeService) ResetPassword(ctx context.Context, proof ChallengeProof, newPassword string) error {
	if len([]byte(newPassword)) < 8 || len([]byte(newPassword)) > 72 {
		return ErrPasswordPolicy
	}
	hash, linkProof, err := service.proofHash(ChallengePasswordReset, proof)
	if err != nil {
		return err
	}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return service.repository.ConsumePasswordReset(ctx, proof.ChallengeID, hash, linkProof, string(passwordHash), service.now())
}

func (service *ChallengeService) proofHash(purpose ChallengePurpose, proof ChallengeProof) ([]byte, bool, error) {
	if _, err := uuid.Parse(proof.ChallengeID); err != nil {
		return nil, false, ErrChallengeInvalid
	}
	code, token := strings.TrimSpace(proof.Code), strings.TrimSpace(proof.Token)
	if (code == "") == (token == "") {
		return nil, false, ErrChallengeInvalid
	}
	if code != "" {
		if len(code) != 6 || strings.Trim(code, "0123456789") != "" {
			return nil, false, ErrChallengeInvalid
		}
		return service.privateHash("challenge:" + string(purpose) + ":code:" + code), false, nil
	}
	decoded, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(decoded) != 32 {
		return nil, false, ErrChallengeInvalid
	}
	return service.privateHash("challenge:" + string(purpose) + ":token:" + token), true, nil
}

func (service *ChallengeService) privateHash(value string) []byte {
	serviceAdapter := &Service{pepper: service.pepper}
	return serviceAdapter.privateHash(value)
}

func newChallengeSecrets() (string, string, error) {
	maximum := big.NewInt(1_000_000)
	number, err := rand.Int(rand.Reader, maximum)
	if err != nil {
		return "", "", err
	}
	token := make([]byte, 32)
	if _, err := rand.Read(token); err != nil {
		return "", "", err
	}
	return fmt.Sprintf("%06d", number.Int64()), base64.RawURLEncoding.EncodeToString(token), nil
}

func encryptChallengeDelivery(key []byte, challengeID, code, token string) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	payload, _ := json.Marshal(map[string]string{"code": code, "token": token})
	return append(nonce, aead.Seal(nil, nonce, payload, []byte(challengeID))...), nil
}

func decryptChallengeDelivery(key []byte, challengeID string, encrypted []byte) (string, string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", "", err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return "", "", err
	}
	if len(encrypted) <= aead.NonceSize() {
		return "", "", errors.New("encrypted challenge delivery is invalid")
	}
	plaintext, err := aead.Open(nil, encrypted[:aead.NonceSize()], encrypted[aead.NonceSize():], []byte(challengeID))
	if err != nil {
		return "", "", errors.New("encrypted challenge delivery cannot be authenticated")
	}
	var payload struct {
		Code  string `json:"code"`
		Token string `json:"token"`
	}
	if err := json.Unmarshal(plaintext, &payload); err != nil || payload.Code == "" || payload.Token == "" {
		return "", "", errors.New("encrypted challenge delivery payload is invalid")
	}
	return payload.Code, payload.Token, nil
}
