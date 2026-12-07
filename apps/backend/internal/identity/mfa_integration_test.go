package identity

import (
	"context"
	"encoding/base32"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

func TestMFAEnrollmentLoginRecoveryReplayAndDisable(t *testing.T) {
	databaseURL := os.Getenv("LMS_TEST_POSTGRES_URL")
	if databaseURL == "" {
		t.Skip("LMS_TEST_POSTGRES_URL is not configured")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	accountID := uuid.NewString()
	email := "mfa-" + accountID[:8] + "@example.test"
	cleanup := func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.audit_events WHERE actor_public_id=$1::uuid`, accountID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM identity.authentication_events WHERE account_id=$1::uuid`, accountID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM identity.accounts WHERE id=$1::uuid`, accountID)
	}
	cleanup()
	defer cleanup()
	passwordHash, err := bcrypt.GenerateFromPassword([]byte("MFA-test-password!"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES($1::uuid,$2,'MFA Integration','active',true)`, accountID, email); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO identity.account_credentials(account_id,password_hash,password_algorithm,auth_version) VALUES($1::uuid,$2,'bcrypt',1)`, accountID, string(passwordHash)); err != nil {
		t.Fatal(err)
	}
	identityRepository := NewPostgresRepository(pool)
	limiter := &limiterStub{allowed: true}
	identityService := newServiceForTest(t, identityRepository, limiter)
	now := time.Now().UTC().Truncate(time.Second)
	identityService.now = func() time.Time { return now }
	mfaService, err := NewMFAService(NewPostgresMFARepository(pool), identityService, limiter, "0123456789abcdef0123456789abcdef", "0123456789abcdef0123456789abcdef", "FAUCON TECH")
	if err != nil {
		t.Fatal(err)
	}
	mfaService.now = func() time.Time { return now }
	identityService.EnableMFA(mfaService)

	initialSession, err := identityService.StartSession(ctx, accountID, SessionFingerprint{UserAgent: "mfa-test", IPAddress: "127.0.0.9"})
	if err != nil {
		t.Fatal(err)
	}
	enrollment, err := mfaService.BeginEnrollment(ctx, initialSession.Session.Token, initialSession.CSRFToken)
	if err != nil || enrollment.Secret == "" || !strings.HasPrefix(enrollment.OTPAuthURI, "otpauth://totp/") {
		t.Fatalf("unexpected enrollment: %+v err=%v", enrollment, err)
	}
	secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(enrollment.Secret)
	if err != nil {
		t.Fatal(err)
	}
	codes, err := mfaService.ConfirmEnrollment(ctx, initialSession.Session.Token, initialSession.CSRFToken, totpCode(secret, now.Unix()/30))
	if err != nil || len(codes) != 10 {
		t.Fatalf("MFA confirmation failed: codes=%d err=%v", len(codes), err)
	}
	status, err := mfaService.Status(ctx, initialSession.Session.Token)
	if err != nil || !status.Enabled || status.RecoveryCodesRemaining != 10 {
		t.Fatalf("unexpected enabled status: %+v err=%v", status, err)
	}
	now = now.Add(30 * time.Second)

	fingerprint := SessionFingerprint{UserAgent: "mfa-login-test", IPAddress: "127.0.0.10"}
	login, _, err := identityService.Login(ctx, LoginCommand{Identifier: email, Password: "MFA-test-password!", Fingerprint: fingerprint})
	if err != nil || !login.MFARequired || login.Session.Token != "" {
		t.Fatalf("password login bypassed MFA: %+v err=%v", login, err)
	}
	if _, _, err := mfaService.VerifyLogin(ctx, login.MFAChallengeID, MFAProof{Code: "000000"}, fingerprint); !errors.Is(err, ErrMFAInvalid) {
		t.Fatalf("invalid MFA code accepted: %v", err)
	}
	authenticated, _, err := mfaService.VerifyLogin(ctx, login.MFAChallengeID, MFAProof{Code: totpCode(secret, now.Unix()/30)}, fingerprint)
	if err != nil || authenticated.Principal.ID != accountID || authenticated.Session.Token == "" {
		t.Fatalf("valid MFA login failed: %+v err=%v", authenticated, err)
	}

	replayLogin, _, err := identityService.Login(ctx, LoginCommand{Identifier: email, Password: "MFA-test-password!", Fingerprint: fingerprint})
	if err != nil || !replayLogin.MFARequired {
		t.Fatal("second MFA challenge was not created")
	}
	if _, _, err := mfaService.VerifyLogin(ctx, replayLogin.MFAChallengeID, MFAProof{Code: totpCode(secret, now.Unix()/30)}, fingerprint); !errors.Is(err, ErrMFAInvalid) {
		t.Fatalf("TOTP replay accepted: %v", err)
	}
	recoveryLogin, _, err := identityService.Login(ctx, LoginCommand{Identifier: email, Password: "MFA-test-password!", Fingerprint: fingerprint})
	if err != nil || !recoveryLogin.MFARequired {
		t.Fatal("recovery MFA challenge was not created")
	}
	recoverySession, _, err := mfaService.VerifyLogin(ctx, recoveryLogin.MFAChallengeID, MFAProof{RecoveryCode: codes[0]}, fingerprint)
	if err != nil || recoverySession.Session.Token == "" {
		t.Fatalf("recovery login failed: %v", err)
	}
	status, err = mfaService.Status(ctx, recoverySession.Session.Token)
	if err != nil || status.RecoveryCodesRemaining != 9 {
		t.Fatalf("recovery code was not consumed: %+v err=%v", status, err)
	}

	now = now.Add(30 * time.Second)
	if err := mfaService.Disable(ctx, recoverySession.Session.Token, recoverySession.CSRFToken, MFAProof{Code: totpCode(secret, now.Unix()/30)}); err != nil {
		t.Fatalf("disable MFA failed: %v", err)
	}
	status, err = mfaService.Status(ctx, recoverySession.Session.Token)
	if err != nil || status.Enabled {
		t.Fatalf("MFA remains enabled: %+v err=%v", status, err)
	}
	plainLogin, _, err := identityService.Login(ctx, LoginCommand{Identifier: email, Password: "MFA-test-password!", Fingerprint: fingerprint})
	if err != nil || plainLogin.MFARequired || plainLogin.Session.Token == "" {
		t.Fatalf("disabled MFA still gates login: %+v err=%v", plainLogin, err)
	}
	var methods, recoveryUsed, challengesConsumed, enableAudits, loginAudits, disableAudits int
	if err := pool.QueryRow(ctx, `SELECT
(SELECT count(*) FROM identity.mfa_methods WHERE account_id=$1::uuid AND status='disabled'),
(SELECT count(*) FROM identity.mfa_recovery_codes code JOIN identity.mfa_methods method ON method.id=code.method_id WHERE method.account_id=$1::uuid AND code.used_at IS NOT NULL),
(SELECT count(*) FROM identity.mfa_login_challenges WHERE account_id=$1::uuid AND consumed_at IS NOT NULL),
(SELECT count(*) FROM platform.audit_events WHERE actor_public_id=$1::uuid AND action='identity.mfa.enable'),
(SELECT count(*) FROM platform.audit_events WHERE actor_public_id=$1::uuid AND action='identity.mfa.login'),
(SELECT count(*) FROM platform.audit_events WHERE actor_public_id=$1::uuid AND action='identity.mfa.disable')`, accountID).Scan(&methods, &recoveryUsed, &challengesConsumed, &enableAudits, &loginAudits, &disableAudits); err != nil {
		t.Fatal(err)
	}
	if methods != 1 || recoveryUsed != 1 || challengesConsumed < 3 || enableAudits != 1 || loginAudits != 2 || disableAudits != 1 {
		t.Fatalf("unexpected MFA proof methods=%d recovery=%d challenges=%d audits=%d/%d/%d", methods, recoveryUsed, challengesConsumed, enableAudits, loginAudits, disableAudits)
	}
}
