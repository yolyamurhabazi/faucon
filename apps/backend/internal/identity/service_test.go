package identity

import (
	"context"
	"errors"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

type repositoryStub struct {
	account          CredentialAccount
	findErr          error
	createdTokenHash []byte
	createdCSRFHash  []byte
	principal        Principal
	sessionCSRFHash  []byte
	sessionID        string
	failures         int
	revoked          bool
	managedRevoked   string
	activeSessions   []ActiveSession
}

func (stub *repositoryStub) FindCredential(context.Context, string) (CredentialAccount, error) {
	return stub.account, stub.findErr
}
func (stub *repositoryStub) FindCredentialByID(context.Context, string) (CredentialAccount, error) {
	return stub.account, stub.findErr
}
func (stub *repositoryStub) CreateSession(_ context.Context, _ string, tokenHash, csrfHash []byte, _ int, _, _ []byte, _ time.Time) (string, error) {
	stub.createdTokenHash = append([]byte(nil), tokenHash...)
	stub.createdCSRFHash = append([]byte(nil), csrfHash...)
	return "session-id", nil
}
func (stub *repositoryStub) FindSession(_ context.Context, tokenHash []byte) (Principal, []byte, string, error) {
	if len(stub.createdTokenHash) > 0 && string(tokenHash) != string(stub.createdTokenHash) {
		return Principal{}, nil, "", ErrSessionInvalid
	}
	csrf := stub.sessionCSRFHash
	if len(csrf) == 0 {
		csrf = stub.createdCSRFHash
	}
	return stub.principal, csrf, stub.sessionID, nil
}
func (stub *repositoryStub) TouchSession(context.Context, string, time.Time) error { return nil }
func (stub *repositoryStub) RevokeSession(context.Context, string, string, []byte, []byte) error {
	stub.revoked = true
	return nil
}
func (stub *repositoryStub) RevokeAllSessions(context.Context, string, string, []byte, []byte) error {
	stub.revoked = true
	return nil
}
func (stub *repositoryStub) RecordLoginFailure(context.Context, *string, string, []byte, []byte) error {
	stub.failures++
	return nil
}
func (stub *repositoryStub) ListActiveSessions(context.Context, string, string) ([]ActiveSession, error) {
	return stub.activeSessions, nil
}
func (stub *repositoryStub) RevokeManagedSession(_ context.Context, _ string, sessionID string, _, _ []byte) error {
	stub.managedRevoked = sessionID
	return nil
}

type limiterStub struct {
	allowed bool
	retry   time.Duration
	resets  int
}

func (stub *limiterStub) Allow(context.Context, string, int64, time.Duration) (bool, time.Duration, error) {
	return stub.allowed, stub.retry, nil
}
func (stub *limiterStub) Reset(context.Context, string) error { stub.resets++; return nil }

func newServiceForTest(t *testing.T, repository Repository, limiter LoginRateLimiter) *Service {
	t.Helper()
	service, err := NewService(repository, limiter, "0123456789abcdef0123456789abcdef", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	service.now = func() time.Time { return time.Date(2026, 9, 23, 12, 0, 0, 0, time.UTC) }
	return service
}

func TestLoginCreatesOpaqueSessionAndReturnsPrincipal(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("correct-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	repository := &repositoryStub{
		account:   CredentialAccount{ID: "account-id", Status: "active", PasswordHash: string(hash), PasswordAlgorithm: "bcrypt", AuthVersion: 3, AccessContent: true},
		principal: Principal{ID: "account-id", DisplayName: "Test User", Roles: []string{"user"}, Permissions: []string{"panel"}},
		sessionID: "session-id",
	}
	limiter := &limiterStub{allowed: true}
	service := newServiceForTest(t, repository, limiter)
	result, _, err := service.Login(context.Background(), LoginCommand{Identifier: "USER@EXAMPLE.COM", Password: "correct-password"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Principal.ID != "account-id" || len(result.Session.Token) != 43 || len(result.CSRFToken) != 43 {
		t.Fatalf("unexpected login result: %#v", result)
	}
	if len(repository.createdTokenHash) != 32 || len(repository.createdCSRFHash) != 32 || limiter.resets != 1 {
		t.Fatal("session hashes or limiter reset were not persisted")
	}
	if string(repository.createdTokenHash) == result.Session.Token {
		t.Fatal("raw session token was passed to persistence")
	}
}

func TestLoginUsesGenericFailureForUnknownAndWrongPassword(t *testing.T) {
	for name, repository := range map[string]*repositoryStub{
		"unknown": {findErr: ErrNotFound},
		"wrong":   {account: CredentialAccount{ID: "account-id", Status: "active", PasswordHash: "$2a$04$4QnZJ6wFYBcPJQpIKfOZouFs2v0r1FwPsmPJ6M9a5qh3LtSPJ6xg2", PasswordAlgorithm: "bcrypt", AccessContent: true}},
	} {
		t.Run(name, func(t *testing.T) {
			service := newServiceForTest(t, repository, &limiterStub{allowed: true})
			_, _, err := service.Login(context.Background(), LoginCommand{Identifier: "hidden@example.com", Password: "wrong"})
			if !errors.Is(err, ErrInvalidCredentials) || repository.failures != 1 {
				t.Fatalf("unexpected failure: %v failures=%d", err, repository.failures)
			}
		})
	}
}

func TestLoginRateLimitStopsCredentialLookup(t *testing.T) {
	repository := &repositoryStub{}
	service := newServiceForTest(t, repository, &limiterStub{allowed: false, retry: time.Minute})
	_, retry, err := service.Login(context.Background(), LoginCommand{Identifier: "user@example.com", Password: "password"})
	if !errors.Is(err, ErrRateLimited) || retry != time.Minute || repository.failures != 1 {
		t.Fatalf("unexpected rate limit result: %v %v", err, retry)
	}
}

func TestLogoutRequiresSessionBoundCSRF(t *testing.T) {
	rawToken, tokenHash, _ := randomSecret()
	rawCSRF, csrfHash, _ := randomSecret()
	repository := &repositoryStub{
		createdTokenHash: tokenHash, sessionCSRFHash: csrfHash, sessionID: "session-id",
		principal: Principal{ID: "account-id"},
	}
	service := newServiceForTest(t, repository, &limiterStub{allowed: true})
	if err := service.Logout(context.Background(), rawToken, "invalid", SessionFingerprint{}, false); !errors.Is(err, ErrCSRFInvalid) {
		t.Fatalf("invalid CSRF returned %v", err)
	}
	if err := service.Logout(context.Background(), rawToken, rawCSRF, SessionFingerprint{}, false); err != nil || !repository.revoked {
		t.Fatalf("valid logout failed: %v", err)
	}
}

func TestSessionSecurityListsAndRevokesOnlyAfterBoundCSRF(t *testing.T) {
	rawToken, tokenHash, _ := randomSecret()
	rawCSRF, csrfHash, _ := randomSecret()
	repository := &repositoryStub{
		createdTokenHash: tokenHash, sessionCSRFHash: csrfHash, sessionID: "10000000-0000-4000-8000-000000000001",
		principal:      Principal{ID: "20000000-0000-4000-8000-000000000001"},
		activeSessions: []ActiveSession{{PublicID: "10000000-0000-4000-8000-000000000001", Current: true}},
	}
	service := newServiceForTest(t, repository, &limiterStub{allowed: true})
	items, err := service.ListSessions(context.Background(), rawToken)
	if err != nil || len(items) != 1 || !items[0].Current {
		t.Fatalf("list sessions failed: items=%+v err=%v", items, err)
	}
	if _, err := service.RevokeManagedSession(context.Background(), rawToken, "invalid", "30000000-0000-4000-8000-000000000001", SessionFingerprint{}); !errors.Is(err, ErrCSRFInvalid) || repository.managedRevoked != "" {
		t.Fatalf("invalid CSRF revoked session: err=%v target=%s", err, repository.managedRevoked)
	}
	current, err := service.RevokeManagedSession(context.Background(), rawToken, rawCSRF, "10000000-0000-4000-8000-000000000001", SessionFingerprint{})
	if err != nil || !current || repository.managedRevoked == "" {
		t.Fatalf("managed session revoke failed: current=%v target=%s err=%v", current, repository.managedRevoked, err)
	}
}
