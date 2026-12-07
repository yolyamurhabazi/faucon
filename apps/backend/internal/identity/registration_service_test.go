package identity

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type registrationRepositoryStub struct {
	account RegistrationAccount
	err     error
	command RegistrationCommand
	hash    string
	count   int
}

func (stub *registrationRepositoryStub) CreateRegistrationAccount(_ context.Context, command RegistrationCommand, passwordHash, _ string, _ []byte) (RegistrationAccount, error) {
	stub.command = command
	stub.hash = passwordHash
	stub.count++
	return stub.account, stub.err
}

type registrationSessionsStub struct {
	login      LoginResult
	loginErr   error
	startedID  string
	loginInput LoginCommand
}

func (stub *registrationSessionsStub) Login(_ context.Context, command LoginCommand) (LoginResult, time.Duration, error) {
	stub.loginInput = command
	return stub.login, time.Minute, stub.loginErr
}

func (stub *registrationSessionsStub) StartSession(_ context.Context, accountID string, _ SessionFingerprint) (LoginResult, error) {
	stub.startedID = accountID
	return stub.login, stub.loginErr
}

type registrationChallengesStub struct {
	receipt ChallengeReceipt
	email   string
	count   int
}

func (stub *registrationChallengesStub) Issue(_ context.Context, email string, _ ChallengePurpose, _ SessionFingerprint) (ChallengeReceipt, time.Duration, error) {
	stub.email = email
	stub.count++
	return stub.receipt, 0, nil
}

func newRegistrationServiceForTest(t *testing.T, repository RegistrationRepository, sessions RegistrationSessionService, challenges RegistrationChallengeService) *RegistrationService {
	t.Helper()
	service, err := NewRegistrationService(repository, sessions, challenges, &limiterStub{allowed: true}, "0123456789abcdef0123456789abcdef", "test-v1")
	if err != nil {
		t.Fatal(err)
	}
	return service
}

func TestRegistrationCreatesAccountSessionAndVerificationChallenge(t *testing.T) {
	repository := &registrationRepositoryStub{account: RegistrationAccount{ID: "account-id", Email: "new@example.test"}}
	sessions := &registrationSessionsStub{login: LoginResult{
		Session:   Session{Token: strings.Repeat("a", 43)},
		Principal: Principal{ID: "account-id", Verified: false},
	}}
	challenges := &registrationChallengesStub{receipt: ChallengeReceipt{ChallengeID: "challenge-id"}}
	service := newRegistrationServiceForTest(t, repository, sessions, challenges)
	result, _, err := service.Register(context.Background(), RegistrationCommand{
		DisplayName: "  New   User ", Email: "NEW@EXAMPLE.TEST", Password: "password-123",
		AccountType: "user", Locale: "fr", Timezone: "UTC", TermsAccepted: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if repository.command.DisplayName != "New User" || repository.command.Email != "new@example.test" || repository.hash == "password-123" {
		t.Fatalf("registration was not normalized and hashed: %#v", repository.command)
	}
	if sessions.startedID != "account-id" || challenges.email != "new@example.test" || !result.VerificationRequired {
		t.Fatalf("registration follow-up is incomplete: %#v", result)
	}
	if !verifyPassword("password-123", repository.hash, "bcrypt") {
		t.Fatal("registration password hash cannot be verified")
	}
}

func TestRegistrationRejectsInvalidInputBeforePersistence(t *testing.T) {
	repository := &registrationRepositoryStub{}
	service := newRegistrationServiceForTest(t, repository, &registrationSessionsStub{}, &registrationChallengesStub{})
	_, _, err := service.Register(context.Background(), RegistrationCommand{
		DisplayName: "A", Email: "not-an-email", Password: "short", TermsAccepted: false,
	})
	if !errors.Is(err, ErrRegistrationInput) || repository.count != 0 {
		t.Fatalf("invalid registration returned %v and writes=%d", err, repository.count)
	}
}

func TestRegistrationRetryAuthenticatesExistingAccountWithoutRecreatingIt(t *testing.T) {
	repository := &registrationRepositoryStub{err: ErrRegistrationExists}
	sessions := &registrationSessionsStub{login: LoginResult{
		Session: Session{Token: strings.Repeat("a", 43)}, Principal: Principal{ID: "existing", Verified: false},
	}}
	challenges := &registrationChallengesStub{receipt: ChallengeReceipt{ChallengeID: "challenge-id"}}
	service := newRegistrationServiceForTest(t, repository, sessions, challenges)
	result, _, err := service.Register(context.Background(), RegistrationCommand{
		DisplayName: "Existing User", Email: "existing@example.test", Password: "password-123",
		AccountType: "user", Locale: "fr", Timezone: "UTC", TermsAccepted: true,
	})
	if err != nil || sessions.loginInput.Identifier != "existing@example.test" || challenges.count != 1 || !result.VerificationRequired {
		t.Fatalf("retry did not resume safely: result=%#v err=%v", result, err)
	}
}
