package identity

import (
	"errors"
	"time"
)

var (
	ErrNotFound           = errors.New("identity not found")
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrSessionInvalid     = errors.New("session invalid")
	ErrCSRFInvalid        = errors.New("csrf token invalid")
	ErrRateLimited        = errors.New("authentication rate limited")
	ErrChallengeInvalid   = errors.New("identity challenge invalid")
	ErrPasswordPolicy     = errors.New("password does not satisfy policy")
	ErrRegistrationInput  = errors.New("registration input is invalid")
	ErrRegistrationExists = errors.New("registration account already exists")
	ErrRoleUnavailable    = errors.New("registration role is unavailable")
	ErrUsernameConflict   = errors.New("registration username is unavailable")
	ErrMFAInvalid         = errors.New("multi-factor proof is invalid")
	ErrMFAUnavailable     = errors.New("multi-factor authentication is unavailable")
)

type CredentialAccount struct {
	ID                string
	DisplayName       string
	Status            string
	PasswordHash      string
	PasswordAlgorithm string
	AuthVersion       int
	Banned            bool
	BannedFrom        *time.Time
	BannedUntil       *time.Time
	LockedUntil       *time.Time
	AccessContent     bool
	DeletedAt         *time.Time
}

type ChallengePurpose string

const (
	ChallengeEmailVerification ChallengePurpose = "email_verification"
	ChallengePasswordReset     ChallengePurpose = "password_reset"
)

type ChallengeAccount struct {
	ID       string
	Email    string
	Status   string
	Verified bool
}

type Challenge struct {
	ID                string
	AccountID         string
	Purpose           ChallengePurpose
	DestinationHash   []byte
	CodeHash          []byte
	LinkTokenHash     []byte
	EncryptedDelivery []byte
	ResendAvailableAt time.Time
	ExpiresAt         time.Time
}

type ChallengeReceipt struct {
	ChallengeID string        `json:"challenge_id"`
	ExpiresIn   time.Duration `json:"-"`
	ExpiresAt   time.Time     `json:"expires_at"`
}

type ChallengeProof struct {
	ChallengeID string `json:"challenge_id"`
	Code        string `json:"code,omitempty"`
	Token       string `json:"token,omitempty"`
}

type Principal struct {
	ID          string    `json:"id"`
	DisplayName string    `json:"display_name"`
	Username    string    `json:"username,omitempty"`
	Roles       []string  `json:"roles"`
	Permissions []string  `json:"permissions"`
	Verified    bool      `json:"verified"`
	ExpiresAt   time.Time `json:"session_expires_at"`
}

type Session struct {
	ID        string
	Token     string
	CSRFToken string
	ExpiresAt time.Time
}

type SessionFingerprint struct {
	UserAgent string
	IPAddress string
}

type ActiveSession struct {
	PublicID   string    `json:"public_id"`
	Current    bool      `json:"current"`
	CreatedAt  time.Time `json:"created_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
	ExpiresAt  time.Time `json:"expires_at"`
}

type LoginCommand struct {
	Identifier  string
	Password    string
	Fingerprint SessionFingerprint
}

type LoginResult struct {
	Session        Session   `json:"-"`
	Principal      Principal `json:"user"`
	CSRFToken      string    `json:"csrf_token"`
	MFARequired    bool      `json:"mfa_required,omitempty"`
	MFAChallengeID string    `json:"challenge_id,omitempty"`
	MFAExpiresAt   time.Time `json:"expires_at,omitempty"`
}

type MFAStatus struct {
	Enabled                bool       `json:"enabled"`
	Pending                bool       `json:"pending"`
	ConfirmedAt            *time.Time `json:"confirmed_at,omitempty"`
	RecoveryCodesRemaining int        `json:"recovery_codes_remaining"`
}

type MFAEnrollment struct {
	Secret     string `json:"secret"`
	OTPAuthURI string `json:"otpauth_uri"`
}

type MFAChallengeReceipt struct {
	ChallengeID string    `json:"challenge_id"`
	ExpiresAt   time.Time `json:"expires_at"`
}

type MFAProof struct {
	Code         string `json:"code,omitempty"`
	RecoveryCode string `json:"recovery_code,omitempty"`
}

type RegistrationCommand struct {
	DisplayName   string
	Email         string
	Password      string
	AccountType   string
	Locale        string
	Timezone      string
	TermsAccepted bool
	PolicyVersion string
	Fingerprint   SessionFingerprint
}

type RegistrationAccount struct {
	ID          string
	DisplayName string
	Email       string
	Username    string
	AccountType string
	AuthVersion int
}

type RegistrationResult struct {
	Session              Session
	Principal            Principal
	Challenge            ChallengeReceipt
	VerificationRequired bool
}
