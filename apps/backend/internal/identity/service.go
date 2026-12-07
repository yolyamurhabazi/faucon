package identity

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

type Service struct {
	repository Repository
	limiter    LoginRateLimiter
	pepper     []byte
	sessionTTL time.Duration
	dummyHash  string
	now        func() time.Time
	mfa        MFALoginGate
}

type MFALoginGate interface {
	BeginLogin(context.Context, CredentialAccount, SessionFingerprint) (*MFAChallengeReceipt, error)
}

func (service *Service) EnableMFA(gate MFALoginGate) *Service {
	service.mfa = gate
	return service
}

type sessionSecurityRepository interface {
	ListActiveSessions(context.Context, string, string) ([]ActiveSession, error)
	RevokeManagedSession(context.Context, string, string, []byte, []byte) error
}

func NewService(repository Repository, limiter LoginRateLimiter, pepper string, sessionTTL time.Duration) (*Service, error) {
	if repository == nil || limiter == nil {
		return nil, errors.New("identity repository and rate limiter are required")
	}
	if len(pepper) < 32 {
		return nil, errors.New("authentication pepper must contain at least 32 bytes")
	}
	if sessionTTL < 15*time.Minute || sessionTTL > 30*24*time.Hour {
		return nil, errors.New("authentication session TTL is outside the safe range")
	}
	dummy, err := bcrypt.GenerateFromPassword([]byte("constant-time-dummy-password"), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	return &Service{
		repository: repository, limiter: limiter, pepper: []byte(pepper), sessionTTL: sessionTTL,
		dummyHash: string(dummy), now: func() time.Time { return time.Now().UTC() },
	}, nil
}

func (service *Service) Login(ctx context.Context, command LoginCommand) (LoginResult, time.Duration, error) {
	identifier := normalizeIdentifier(command.Identifier)
	if identifier == "" || len(identifier) > 320 || command.Password == "" || len(command.Password) > 4096 {
		return LoginResult{}, 0, ErrInvalidCredentials
	}
	identifierHash := service.privateHash("identifier:" + identifier)
	ipHash := service.optionalPrivateHash("ip:" + strings.TrimSpace(command.Fingerprint.IPAddress))
	rateKey := "login:" + base64.RawURLEncoding.EncodeToString(service.privateHash("rate:"+identifier+":"+command.Fingerprint.IPAddress))
	allowed, retryAfter, err := service.limiter.Allow(ctx, rateKey, 6, 15*time.Minute)
	if err != nil {
		return LoginResult{}, 0, fmt.Errorf("check authentication rate: %w", err)
	}
	if !allowed {
		_ = service.repository.RecordLoginFailure(ctx, nil, "rate_limited", identifierHash, ipHash)
		return LoginResult{}, retryAfter, ErrRateLimited
	}

	account, findErr := service.repository.FindCredential(ctx, identifier)
	passwordHash, algorithm := account.PasswordHash, account.PasswordAlgorithm
	if errors.Is(findErr, ErrNotFound) {
		passwordHash, algorithm = service.dummyHash, "bcrypt"
	} else if findErr != nil {
		return LoginResult{}, 0, findErr
	}
	passwordValid := verifyPassword(command.Password, passwordHash, algorithm)
	if findErr != nil || !passwordValid || !service.accountCanLogin(account) {
		var accountID *string
		if findErr == nil {
			accountID = &account.ID
		}
		_ = service.repository.RecordLoginFailure(ctx, accountID, "invalid_credentials_or_account", identifierHash, ipHash)
		return LoginResult{}, 0, ErrInvalidCredentials
	}

	if service.mfa != nil {
		receipt, err := service.mfa.BeginLogin(ctx, account, command.Fingerprint)
		if err != nil {
			return LoginResult{}, 0, err
		}
		if receipt != nil {
			return LoginResult{MFARequired: true, MFAChallengeID: receipt.ChallengeID, MFAExpiresAt: receipt.ExpiresAt}, 0, nil
		}
	}
	result, err := service.startSession(ctx, account, command.Fingerprint)
	if err != nil {
		return LoginResult{}, 0, err
	}
	_ = service.limiter.Reset(ctx, rateKey)
	return result, 0, nil
}

func (service *Service) StartSession(ctx context.Context, accountID string, fingerprint SessionFingerprint) (LoginResult, error) {
	account, err := service.repository.FindCredentialByID(ctx, accountID)
	if err != nil || !service.accountCanLogin(account) {
		return LoginResult{}, ErrInvalidCredentials
	}
	return service.startSession(ctx, account, fingerprint)
}

func (service *Service) startSession(ctx context.Context, account CredentialAccount, fingerprint SessionFingerprint) (LoginResult, error) {
	token, tokenHash, err := randomSecret()
	if err != nil {
		return LoginResult{}, err
	}
	csrfToken, csrfHash, err := randomSecret()
	if err != nil {
		return LoginResult{}, err
	}
	expiresAt := service.now().Add(service.sessionTTL)
	userAgentHash := service.optionalPrivateHash("ua:" + fingerprint.UserAgent)
	ipHash := service.optionalPrivateHash("ip:" + strings.TrimSpace(fingerprint.IPAddress))
	if _, err := service.repository.CreateSession(ctx, account.ID, tokenHash, csrfHash, account.AuthVersion,
		userAgentHash, ipHash, expiresAt); err != nil {
		return LoginResult{}, fmt.Errorf("create identity session: %w", err)
	}
	principal, _, _, err := service.repository.FindSession(ctx, tokenHash)
	if err != nil {
		return LoginResult{}, fmt.Errorf("load authenticated principal: %w", err)
	}
	return LoginResult{
		Session:   Session{Token: token, CSRFToken: csrfToken, ExpiresAt: expiresAt},
		Principal: principal, CSRFToken: csrfToken,
	}, nil
}

func (service *Service) Authenticate(ctx context.Context, rawToken string) (Principal, string, error) {
	tokenHash, err := decodeAndHashSecret(rawToken)
	if err != nil {
		return Principal{}, "", ErrSessionInvalid
	}
	principal, _, sessionID, err := service.repository.FindSession(ctx, tokenHash)
	if err != nil {
		return Principal{}, "", err
	}
	_ = service.repository.TouchSession(ctx, sessionID, service.now())
	return principal, sessionID, nil
}

func (service *Service) AuthenticateMutation(ctx context.Context, rawToken, rawCSRF string) (Principal, error) {
	tokenHash, err := decodeAndHashSecret(rawToken)
	if err != nil {
		return Principal{}, ErrSessionInvalid
	}
	principal, expectedCSRFHash, sessionID, err := service.repository.FindSession(ctx, tokenHash)
	if err != nil {
		return Principal{}, err
	}
	actualCSRFHash, err := decodeAndHashSecret(rawCSRF)
	if err != nil || !hmac.Equal(expectedCSRFHash, actualCSRFHash) {
		return Principal{}, ErrCSRFInvalid
	}
	_ = service.repository.TouchSession(ctx, sessionID, service.now())
	return principal, nil
}

func (service *Service) Logout(ctx context.Context, rawToken, rawCSRF string, fingerprint SessionFingerprint, all bool) error {
	tokenHash, err := decodeAndHashSecret(rawToken)
	if err != nil {
		return ErrSessionInvalid
	}
	principal, expectedCSRFHash, sessionID, err := service.repository.FindSession(ctx, tokenHash)
	if err != nil {
		return err
	}
	actualCSRFHash, err := decodeAndHashSecret(rawCSRF)
	if err != nil || !hmac.Equal(expectedCSRFHash, actualCSRFHash) {
		return ErrCSRFInvalid
	}
	ipHash := service.optionalPrivateHash("ip:" + strings.TrimSpace(fingerprint.IPAddress))
	identifierHash := service.privateHash("account:" + principal.ID)
	if all {
		return service.repository.RevokeAllSessions(ctx, principal.ID, sessionID, identifierHash, ipHash)
	}
	return service.repository.RevokeSession(ctx, sessionID, principal.ID, identifierHash, ipHash)
}

func (service *Service) ListSessions(ctx context.Context, rawToken string) ([]ActiveSession, error) {
	principal, currentSessionID, err := service.Authenticate(ctx, rawToken)
	if err != nil {
		return nil, err
	}
	repository, ok := service.repository.(sessionSecurityRepository)
	if !ok {
		return nil, errors.New("session security repository is unavailable")
	}
	return repository.ListActiveSessions(ctx, principal.ID, currentSessionID)
}

func (service *Service) RevokeManagedSession(ctx context.Context, rawToken, rawCSRF, targetSessionID string, fingerprint SessionFingerprint) (bool, error) {
	principal, currentSessionID, err := service.Authenticate(ctx, rawToken)
	if err != nil {
		return false, err
	}
	if _, err := service.AuthenticateMutation(ctx, rawToken, rawCSRF); err != nil {
		return false, err
	}
	repository, ok := service.repository.(sessionSecurityRepository)
	if !ok {
		return false, errors.New("session security repository is unavailable")
	}
	identifierHash := service.privateHash("account:" + principal.ID)
	ipHash := service.optionalPrivateHash("ip:" + strings.TrimSpace(fingerprint.IPAddress))
	if err := repository.RevokeManagedSession(ctx, principal.ID, targetSessionID, identifierHash, ipHash); err != nil {
		return false, err
	}
	return targetSessionID == currentSessionID, nil
}

func (service *Service) accountCanLogin(account CredentialAccount) bool {
	now := service.now()
	if account.DeletedAt != nil || account.Status != "active" || !account.AccessContent || account.PasswordHash == "" {
		return false
	}
	if account.LockedUntil != nil && account.LockedUntil.After(now) {
		return false
	}
	if !account.Banned {
		return true
	}
	if account.BannedFrom != nil && account.BannedFrom.After(now) {
		return true
	}
	return account.BannedUntil != nil && !account.BannedUntil.After(now)
}

func normalizeIdentifier(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func randomSecret() (string, []byte, error) {
	value := make([]byte, 32)
	if _, err := rand.Read(value); err != nil {
		return "", nil, err
	}
	encoded := base64.RawURLEncoding.EncodeToString(value)
	hash := sha256.Sum256([]byte(encoded))
	return encoded, hash[:], nil
}

func decodeAndHashSecret(value string) ([]byte, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil || len(decoded) != 32 {
		return nil, errors.New("invalid secret encoding")
	}
	hash := sha256.Sum256([]byte(value))
	return hash[:], nil
}

func (service *Service) privateHash(value string) []byte {
	mac := hmac.New(sha256.New, service.pepper)
	_, _ = mac.Write([]byte(value))
	return mac.Sum(nil)
}

func (service *Service) optionalPrivateHash(value string) []byte {
	prefix, _, found := strings.Cut(value, ":")
	if !found || strings.TrimSpace(strings.TrimPrefix(value, prefix+":")) == "" {
		return nil
	}
	return service.privateHash(value)
}
