package identity

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type MFASessionStarter interface {
	Authenticate(context.Context, string) (Principal, string, error)
	AuthenticateMutation(context.Context, string, string) (Principal, error)
	StartSession(context.Context, string, SessionFingerprint) (LoginResult, error)
}

type MFAService struct {
	repository MFARepository
	identity   MFASessionStarter
	limiter    LoginRateLimiter
	pepper     []byte
	aead       cipher.AEAD
	brand      string
	now        func() time.Time
}

func NewMFAService(repository MFARepository, identity MFASessionStarter, limiter LoginRateLimiter, encryptionKey, pepper, brand string) (*MFAService, error) {
	if repository == nil || identity == nil || limiter == nil {
		return nil, errors.New("MFA repository, identity service and limiter are required")
	}
	if len(encryptionKey) < 32 || len(pepper) < 32 {
		return nil, errors.New("MFA encryption key and authentication pepper must contain at least 32 bytes")
	}
	key := sha256.Sum256([]byte(encryptionKey))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &MFAService{repository: repository, identity: identity, limiter: limiter, pepper: []byte(pepper), aead: aead, brand: strings.TrimSpace(brand), now: func() time.Time { return time.Now().UTC() }}, nil
}

func (service *MFAService) BeginLogin(ctx context.Context, account CredentialAccount, fingerprint SessionFingerprint) (*MFAChallengeReceipt, error) {
	if _, err := service.repository.FindMethod(ctx, account.ID, "active"); errors.Is(err, ErrNotFound) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	expiresAt := service.now().Add(5 * time.Minute)
	receipt, err := service.repository.CreateLoginChallenge(ctx, account.ID, account.AuthVersion, service.optionalHash("ua:"+fingerprint.UserAgent), service.optionalHash("ip:"+strings.TrimSpace(fingerprint.IPAddress)), expiresAt)
	if err != nil {
		return nil, err
	}
	return &receipt, nil
}

func (service *MFAService) Status(ctx context.Context, rawToken string) (MFAStatus, error) {
	principal, _, err := service.identity.Authenticate(ctx, rawToken)
	if err != nil {
		return MFAStatus{}, err
	}
	return service.repository.Status(ctx, principal.ID)
}

func (service *MFAService) BeginEnrollment(ctx context.Context, rawToken, rawCSRF string) (MFAEnrollment, error) {
	principal, _, err := service.authenticateMutation(ctx, rawToken, rawCSRF)
	if err != nil {
		return MFAEnrollment{}, err
	}
	if !principal.Verified {
		return MFAEnrollment{}, ErrMFAUnavailable
	}
	secretBytes := make([]byte, 20)
	if _, err := rand.Read(secretBytes); err != nil {
		return MFAEnrollment{}, err
	}
	secret := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(secretBytes)
	ciphertext, nonce, err := service.encrypt(principal.ID, secretBytes)
	if err != nil {
		return MFAEnrollment{}, err
	}
	if _, err := service.repository.UpsertPendingMethod(ctx, principal.ID, ciphertext, nonce); err != nil {
		return MFAEnrollment{}, err
	}
	issuer := service.brand
	if issuer == "" {
		issuer = "LMS"
	}
	label := issuer + ":" + principal.DisplayName
	query := url.Values{"secret": {secret}, "issuer": {issuer}, "algorithm": {"SHA1"}, "digits": {"6"}, "period": {"30"}}
	return MFAEnrollment{Secret: secret, OTPAuthURI: "otpauth://totp/" + url.PathEscape(label) + "?" + query.Encode()}, nil
}

func (service *MFAService) ConfirmEnrollment(ctx context.Context, rawToken, rawCSRF, code string) ([]string, error) {
	principal, currentSessionID, err := service.authenticateMutation(ctx, rawToken, rawCSRF)
	if err != nil {
		return nil, err
	}
	method, err := service.repository.FindMethod(ctx, principal.ID, "pending")
	if err != nil {
		return nil, ErrMFAInvalid
	}
	secret, err := service.decrypt(principal.ID, method.SecretCiphertext, method.SecretNonce)
	if err != nil {
		return nil, err
	}
	step, ok := verifyTOTP(secret, code, service.now())
	if !ok {
		return nil, ErrMFAInvalid
	}
	codes, hashes, err := service.recoveryCodes(method.ID, 10)
	if err != nil {
		return nil, err
	}
	if err := service.repository.ActivateMethod(ctx, principal.ID, method.ID, currentSessionID, step, hashes); err != nil {
		return nil, err
	}
	return codes, nil
}

func (service *MFAService) VerifyLogin(ctx context.Context, challengeID string, proof MFAProof, fingerprint SessionFingerprint) (LoginResult, time.Duration, error) {
	rateKey := "mfa:" + base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(service.hash("rate:"+challengeID+":"+fingerprint.IPAddress))
	allowed, retry, err := service.limiter.Allow(ctx, rateKey, 6, 15*time.Minute)
	if err != nil {
		return LoginResult{}, 0, err
	}
	if !allowed {
		return LoginResult{}, retry, ErrRateLimited
	}
	challenge, err := service.repository.FindLoginChallenge(ctx, challengeID)
	if err != nil {
		return LoginResult{}, 0, ErrMFAInvalid
	}
	if !equalOptionalHash(challenge.UserAgentHash, service.optionalHash("ua:"+fingerprint.UserAgent)) || !equalOptionalHash(challenge.IPHash, service.optionalHash("ip:"+strings.TrimSpace(fingerprint.IPAddress))) {
		_ = service.repository.RecordChallengeFailure(ctx, challengeID)
		return LoginResult{}, 0, ErrMFAInvalid
	}
	if strings.TrimSpace(proof.Code) != "" {
		secret, decryptErr := service.decrypt(challenge.AccountID, challenge.SecretCiphertext, challenge.SecretNonce)
		if decryptErr != nil {
			return LoginResult{}, 0, decryptErr
		}
		step, valid := verifyTOTP(secret, proof.Code, service.now())
		if !valid || service.repository.ConsumeTOTPChallenge(ctx, challenge.ID, challenge.MethodID, step) != nil {
			_ = service.repository.RecordChallengeFailure(ctx, challengeID)
			return LoginResult{}, 0, ErrMFAInvalid
		}
	} else if normalized := normalizeRecoveryCode(proof.RecoveryCode); normalized != "" {
		if err := service.repository.ConsumeRecoveryChallenge(ctx, challenge.ID, challenge.MethodID, service.recoveryHash(challenge.MethodID, normalized)); err != nil {
			_ = service.repository.RecordChallengeFailure(ctx, challengeID)
			return LoginResult{}, 0, ErrMFAInvalid
		}
	} else {
		_ = service.repository.RecordChallengeFailure(ctx, challengeID)
		return LoginResult{}, 0, ErrMFAInvalid
	}
	result, err := service.identity.StartSession(ctx, challenge.AccountID, fingerprint)
	if err != nil {
		return LoginResult{}, 0, err
	}
	_ = service.limiter.Reset(ctx, rateKey)
	return result, 0, nil
}

func (service *MFAService) Disable(ctx context.Context, rawToken, rawCSRF string, proof MFAProof) error {
	principal, currentSessionID, err := service.authenticateMutation(ctx, rawToken, rawCSRF)
	if err != nil {
		return err
	}
	method, err := service.repository.FindMethod(ctx, principal.ID, "active")
	if err != nil {
		return ErrMFAInvalid
	}
	if strings.TrimSpace(proof.Code) != "" {
		secret, err := service.decrypt(principal.ID, method.SecretCiphertext, method.SecretNonce)
		if err != nil {
			return err
		}
		step, valid := verifyTOTP(secret, proof.Code, service.now())
		if !valid {
			return ErrMFAInvalid
		}
		return service.repository.DisableMethod(ctx, principal.ID, method.ID, currentSessionID, &step, nil)
	}
	normalized := normalizeRecoveryCode(proof.RecoveryCode)
	if normalized == "" {
		return ErrMFAInvalid
	}
	return service.repository.DisableMethod(ctx, principal.ID, method.ID, currentSessionID, nil, service.recoveryHash(method.ID, normalized))
}

func (service *MFAService) authenticateMutation(ctx context.Context, rawToken, rawCSRF string) (Principal, string, error) {
	principal, sessionID, err := service.identity.Authenticate(ctx, rawToken)
	if err != nil {
		return Principal{}, "", err
	}
	if _, err := service.identity.AuthenticateMutation(ctx, rawToken, rawCSRF); err != nil {
		return Principal{}, "", err
	}
	return principal, sessionID, nil
}

func (service *MFAService) encrypt(accountID string, secret []byte) ([]byte, []byte, error) {
	nonce := make([]byte, service.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, nil, err
	}
	return service.aead.Seal(nil, nonce, secret, []byte(accountID)), nonce, nil
}

func (service *MFAService) decrypt(accountID string, ciphertext, nonce []byte) ([]byte, error) {
	plain, err := service.aead.Open(nil, nonce, ciphertext, []byte(accountID))
	if err != nil {
		return nil, fmt.Errorf("decrypt MFA secret: %w", err)
	}
	return plain, nil
}

func (service *MFAService) recoveryCodes(methodID string, count int) ([]string, [][]byte, error) {
	codes, hashes := make([]string, 0, count), make([][]byte, 0, count)
	seen := map[string]struct{}{}
	for len(codes) < count {
		raw := make([]byte, 5)
		if _, err := rand.Read(raw); err != nil {
			return nil, nil, err
		}
		encoded := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw)
		if _, exists := seen[encoded]; exists {
			continue
		}
		seen[encoded] = struct{}{}
		codes = append(codes, encoded[:4]+"-"+encoded[4:])
		hashes = append(hashes, service.recoveryHash(methodID, encoded))
	}
	return codes, hashes, nil
}

func (service *MFAService) recoveryHash(methodID, normalized string) []byte {
	mac := hmac.New(sha256.New, service.pepper)
	_, _ = mac.Write([]byte("mfa-recovery:" + methodID + ":" + normalized))
	return mac.Sum(nil)
}

func (service *MFAService) hash(value string) []byte {
	mac := hmac.New(sha256.New, service.pepper)
	_, _ = mac.Write([]byte(value))
	return mac.Sum(nil)
}

func (service *MFAService) optionalHash(value string) []byte {
	_, payload, found := strings.Cut(value, ":")
	if !found || strings.TrimSpace(payload) == "" {
		return nil
	}
	return service.hash(value)
}

func equalOptionalHash(expected, actual []byte) bool {
	if len(expected) == 0 || len(actual) == 0 {
		return len(expected) == len(actual)
	}
	return hmac.Equal(expected, actual)
}

func verifyTOTP(secret []byte, rawCode string, now time.Time) (int64, bool) {
	code := strings.TrimSpace(rawCode)
	if len(code) != 6 {
		return 0, false
	}
	if _, err := strconv.Atoi(code); err != nil {
		return 0, false
	}
	current := now.Unix() / 30
	for _, offset := range []int64{0, -1, 1} {
		step := current + offset
		if step >= 0 && hmac.Equal([]byte(totpCode(secret, step)), []byte(code)) {
			return step, true
		}
	}
	return 0, false
}

func totpCode(secret []byte, step int64) string {
	message := make([]byte, 8)
	binary.BigEndian.PutUint64(message, uint64(step))
	mac := hmac.New(sha1.New, secret)
	_, _ = mac.Write(message)
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	value := (uint32(sum[offset])&0x7f)<<24 | uint32(sum[offset+1])<<16 | uint32(sum[offset+2])<<8 | uint32(sum[offset+3])
	return fmt.Sprintf("%06d", value%1_000_000)
}

func normalizeRecoveryCode(value string) string {
	value = strings.ToUpper(strings.TrimSpace(value))
	value = strings.NewReplacer("-", "", " ", "").Replace(value)
	if len(value) != 8 {
		return ""
	}
	for _, character := range value {
		if !strings.ContainsRune("ABCDEFGHIJKLMNOPQRSTUVWXYZ234567", character) {
			return ""
		}
	}
	return value
}
