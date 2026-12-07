package identity

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"encoding/base64"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

type RegistrationSessionService interface {
	Login(context.Context, LoginCommand) (LoginResult, time.Duration, error)
	StartSession(context.Context, string, SessionFingerprint) (LoginResult, error)
}

type RegistrationChallengeService interface {
	Issue(context.Context, string, ChallengePurpose, SessionFingerprint) (ChallengeReceipt, time.Duration, error)
}

type RegistrationService struct {
	repository    RegistrationRepository
	sessions      RegistrationSessionService
	challenges    RegistrationChallengeService
	limiter       LoginRateLimiter
	pepper        []byte
	defaultPolicy string
}

func NewRegistrationService(
	repository RegistrationRepository,
	sessions RegistrationSessionService,
	challenges RegistrationChallengeService,
	limiter LoginRateLimiter,
	pepper string,
	defaultPolicy string,
) (*RegistrationService, error) {
	if repository == nil || sessions == nil || challenges == nil || limiter == nil || len(pepper) < 32 {
		return nil, errors.New("registration dependencies and a 32-byte authentication pepper are required")
	}
	if strings.TrimSpace(defaultPolicy) == "" {
		return nil, errors.New("registration policy version is required")
	}
	return &RegistrationService{
		repository: repository, sessions: sessions, challenges: challenges, limiter: limiter,
		pepper: []byte(pepper), defaultPolicy: strings.TrimSpace(defaultPolicy),
	}, nil
}

func (service *RegistrationService) Register(ctx context.Context, input RegistrationCommand) (RegistrationResult, time.Duration, error) {
	command, err := service.validate(input)
	if err != nil {
		return RegistrationResult{}, 0, err
	}
	rateHash := base64.RawURLEncoding.EncodeToString(service.privateHash(command.Email + ":" + command.Fingerprint.IPAddress))
	allowed, retry, err := service.limiter.Allow(ctx, "register:"+rateHash, 5, time.Hour)
	if err != nil {
		return RegistrationResult{}, 0, fmt.Errorf("check registration rate: %w", err)
	}
	if !allowed {
		return RegistrationResult{}, retry, ErrRateLimited
	}

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(command.Password), bcrypt.DefaultCost)
	if err != nil {
		return RegistrationResult{}, 0, fmt.Errorf("hash registration password: %w", err)
	}
	ipHash := service.optionalPrivateHash("registration-ip:" + strings.TrimSpace(command.Fingerprint.IPAddress))
	var account RegistrationAccount
	for attempt := 0; attempt < 3; attempt++ {
		username, usernameErr := registrationUsername(command.DisplayName)
		if usernameErr != nil {
			return RegistrationResult{}, 0, usernameErr
		}
		account, err = service.repository.CreateRegistrationAccount(ctx, command, string(passwordHash), username, ipHash)
		if !errors.Is(err, ErrUsernameConflict) {
			break
		}
	}
	if errors.Is(err, ErrRegistrationExists) {
		return service.resumeExisting(ctx, command)
	}
	if err != nil {
		return RegistrationResult{}, 0, err
	}

	login, err := service.sessions.StartSession(ctx, account.ID, command.Fingerprint)
	if err != nil {
		return RegistrationResult{}, 0, fmt.Errorf("start registration session: %w", err)
	}
	challenge, retry, err := service.challenges.Issue(ctx, account.Email, ChallengeEmailVerification, command.Fingerprint)
	if err != nil {
		return RegistrationResult{}, retry, fmt.Errorf("issue registration verification: %w", err)
	}
	_ = service.limiter.Reset(ctx, "register:"+rateHash)
	return RegistrationResult{
		Session: login.Session, Principal: login.Principal, Challenge: challenge,
		VerificationRequired: true,
	}, 0, nil
}

func (service *RegistrationService) resumeExisting(ctx context.Context, command RegistrationCommand) (RegistrationResult, time.Duration, error) {
	login, retry, err := service.sessions.Login(ctx, LoginCommand{
		Identifier: command.Email, Password: command.Password, Fingerprint: command.Fingerprint,
	})
	if err != nil {
		if errors.Is(err, ErrRateLimited) {
			return RegistrationResult{}, retry, err
		}
		return RegistrationResult{}, 0, ErrRegistrationExists
	}
	result := RegistrationResult{Session: login.Session, Principal: login.Principal}
	if login.Principal.Verified {
		return result, 0, nil
	}
	challenge, retry, err := service.challenges.Issue(ctx, command.Email, ChallengeEmailVerification, command.Fingerprint)
	if err != nil {
		return RegistrationResult{}, retry, err
	}
	result.Challenge = challenge
	result.VerificationRequired = true
	return result, 0, nil
}

func (service *RegistrationService) validate(input RegistrationCommand) (RegistrationCommand, error) {
	input.DisplayName = strings.Join(strings.Fields(strings.TrimSpace(input.DisplayName)), " ")
	input.Email = strings.ToLower(strings.TrimSpace(input.Email))
	input.AccountType = strings.ToLower(strings.TrimSpace(input.AccountType))
	input.Locale = normalizeRegistrationLocale(input.Locale)
	input.Timezone = strings.TrimSpace(input.Timezone)
	if input.PolicyVersion == "" {
		input.PolicyVersion = service.defaultPolicy
	}
	if count := utf8.RuneCountInString(input.DisplayName); count < 3 || count > 120 {
		return RegistrationCommand{}, ErrRegistrationInput
	}
	address, err := mail.ParseAddress(input.Email)
	if err != nil || !strings.EqualFold(address.Address, input.Email) || len(input.Email) > 254 {
		return RegistrationCommand{}, ErrRegistrationInput
	}
	if len([]byte(input.Password)) < 8 || len([]byte(input.Password)) > 72 || !input.TermsAccepted {
		return RegistrationCommand{}, ErrRegistrationInput
	}
	if input.AccountType == "" {
		input.AccountType = "user"
	}
	if input.AccountType != "user" && input.AccountType != "teacher" && input.AccountType != "organization" {
		return RegistrationCommand{}, ErrRegistrationInput
	}
	if len(input.Timezone) > 64 || strings.ContainsAny(input.Timezone, "\r\n\x00") {
		return RegistrationCommand{}, ErrRegistrationInput
	}
	if input.Timezone == "" {
		input.Timezone = "UTC"
	}
	if _, err := time.LoadLocation(input.Timezone); err != nil {
		return RegistrationCommand{}, ErrRegistrationInput
	}
	return input, nil
}

func normalizeRegistrationLocale(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return "fr"
	}
	if len(value) > 16 {
		return "fr"
	}
	for _, character := range value {
		if !unicode.IsLetter(character) && !unicode.IsDigit(character) && character != '-' {
			return "fr"
		}
	}
	return value
}

func registrationUsername(displayName string) (string, error) {
	var builder strings.Builder
	lastSeparator := false
	for _, character := range strings.ToLower(displayName) {
		if unicode.IsLetter(character) || unicode.IsDigit(character) {
			builder.WriteRune(character)
			lastSeparator = false
		} else if !lastSeparator && builder.Len() > 0 {
			builder.WriteByte('-')
			lastSeparator = true
		}
		if utf8.RuneCountInString(builder.String()) >= 40 {
			break
		}
	}
	base := strings.Trim(builder.String(), "-")
	if base == "" {
		base = "member"
	}
	random := make([]byte, 5)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	suffix := strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(random))
	return base + "-" + suffix, nil
}

func (service *RegistrationService) privateHash(value string) []byte {
	return (&Service{pepper: service.pepper}).privateHash(value)
}

func (service *RegistrationService) optionalPrivateHash(value string) []byte {
	return (&Service{pepper: service.pepper}).optionalPrivateHash(value)
}
