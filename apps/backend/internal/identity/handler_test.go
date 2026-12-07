package identity

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"lms.local/platform/internal/platform/config"
)

type authServiceStub struct {
	loginResult  LoginResult
	loginErr     error
	logoutCalled bool
}

type challengeServiceStub struct {
	receipt       ChallengeReceipt
	issueErr      error
	verifyErr     error
	resetErr      error
	issuedPurpose ChallengePurpose
}

type registrationServiceStub struct {
	result RegistrationResult
	err    error
	called bool
}

type sessionSecurityServiceStub struct {
	items   []ActiveSession
	target  string
	current bool
	err     error
}

type mfaServiceStub struct {
	status      MFAStatus
	enrollment  MFAEnrollment
	recovery    []string
	loginResult LoginResult
	loginProof  MFAProof
	disabled    bool
	err         error
}

func (stub *mfaServiceStub) Status(context.Context, string) (MFAStatus, error) {
	return stub.status, stub.err
}
func (stub *mfaServiceStub) BeginEnrollment(context.Context, string, string) (MFAEnrollment, error) {
	return stub.enrollment, stub.err
}
func (stub *mfaServiceStub) ConfirmEnrollment(context.Context, string, string, string) ([]string, error) {
	return stub.recovery, stub.err
}
func (stub *mfaServiceStub) VerifyLogin(_ context.Context, _ string, proof MFAProof, _ SessionFingerprint) (LoginResult, time.Duration, error) {
	stub.loginProof = proof
	return stub.loginResult, 0, stub.err
}
func (stub *mfaServiceStub) Disable(context.Context, string, string, MFAProof) error {
	stub.disabled = true
	return stub.err
}

func (stub *sessionSecurityServiceStub) ListSessions(context.Context, string) ([]ActiveSession, error) {
	return stub.items, stub.err
}
func (stub *sessionSecurityServiceStub) RevokeManagedSession(_ context.Context, _, _ string, target string, _ SessionFingerprint) (bool, error) {
	stub.target = target
	return stub.current, stub.err
}

func (stub *registrationServiceStub) Register(context.Context, RegistrationCommand) (RegistrationResult, time.Duration, error) {
	stub.called = true
	return stub.result, time.Minute, stub.err
}

func (stub *challengeServiceStub) Issue(_ context.Context, _ string, purpose ChallengePurpose, _ SessionFingerprint) (ChallengeReceipt, time.Duration, error) {
	stub.issuedPurpose = purpose
	return stub.receipt, time.Minute, stub.issueErr
}
func (stub *challengeServiceStub) VerifyEmail(context.Context, ChallengeProof) error {
	return stub.verifyErr
}
func (stub *challengeServiceStub) ResetPassword(context.Context, ChallengeProof, string) error {
	return stub.resetErr
}

func (stub *authServiceStub) Login(context.Context, LoginCommand) (LoginResult, time.Duration, error) {
	return stub.loginResult, 0, stub.loginErr
}
func (stub *authServiceStub) Authenticate(context.Context, string) (Principal, string, error) {
	return stub.loginResult.Principal, "session-id", stub.loginErr
}
func (stub *authServiceStub) Logout(context.Context, string, string, SessionFingerprint, bool) error {
	stub.logoutCalled = true
	return stub.loginErr
}

func testHandler(t *testing.T, service AuthService) *Handler {
	t.Helper()
	handler, err := NewHandler(service, &challengeServiceStub{}, &registrationServiceStub{}, slog.New(slog.NewTextHandler(io.Discard, nil)), config.Config{
		PublicWebURL: "https://lms.example.test", AuthCookieName: "session", AuthCSRFCookie: "csrf",
		AuthCookieSecure: true, TermsPolicyVersion: "test-v1",
	})
	if err != nil {
		t.Fatal(err)
	}
	return handler
}

func TestLoginRejectsForeignOrigin(t *testing.T) {
	service := &authServiceStub{}
	handler := testHandler(t, service)
	request := httptest.NewRequest(http.MethodPost, "/api/v3/auth/login", strings.NewReader(`{"identifier":"a","password":"b"}`))
	request.Header.Set("Origin", "https://attacker.invalid")
	response := httptest.NewRecorder()
	handler.login(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("status = %d", response.Code)
	}
}

func TestLoginSetsOpaqueAndCSRFCookies(t *testing.T) {
	service := &authServiceStub{loginResult: LoginResult{
		Session:   Session{Token: strings.Repeat("a", 43), CSRFToken: strings.Repeat("b", 43), ExpiresAt: time.Now().Add(time.Hour)},
		Principal: Principal{ID: "account-id", DisplayName: "User"}, CSRFToken: strings.Repeat("b", 43),
	}}
	handler := testHandler(t, service)
	request := httptest.NewRequest(http.MethodPost, "/api/v3/auth/login", strings.NewReader(`{"identifier":"user@example.test","password":"password"}`))
	request.Header.Set("Origin", "https://lms.example.test")
	response := httptest.NewRecorder()
	handler.login(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
	cookies := response.Result().Cookies()
	if len(cookies) != 2 || !cookies[0].HttpOnly || cookies[1].HttpOnly || !cookies[0].Secure || !cookies[1].Secure {
		t.Fatalf("unexpected cookies: %#v", cookies)
	}
}

func TestLoginReturnsMFAChallengeWithoutSessionCookie(t *testing.T) {
	service := &authServiceStub{loginResult: LoginResult{MFARequired: true, MFAChallengeID: "10000000-0000-4000-8000-000000000001", MFAExpiresAt: time.Now().Add(5 * time.Minute)}}
	handler := testHandler(t, service)
	request := httptest.NewRequest(http.MethodPost, "/api/v3/auth/login", strings.NewReader(`{"identifier":"user@example.test","password":"password"}`))
	request.Header.Set("Origin", "https://lms.example.test")
	response := httptest.NewRecorder()
	handler.login(response, request)
	if response.Code != http.StatusOK || len(response.Result().Cookies()) != 0 || !strings.Contains(response.Body.String(), `"mfa_required":true`) {
		t.Fatalf("unexpected MFA login response: status=%d cookies=%d body=%s", response.Code, len(response.Result().Cookies()), response.Body.String())
	}
}

func TestMFALoginAndEnrollmentUseBoundSecurityContext(t *testing.T) {
	mfa := &mfaServiceStub{
		status:      MFAStatus{Enabled: true, RecoveryCodesRemaining: 8},
		enrollment:  MFAEnrollment{Secret: "ABCDEFGHIJKLMNOP", OTPAuthURI: "otpauth://totp/test"},
		recovery:    []string{"ABCD-EFGH"},
		loginResult: LoginResult{Session: Session{Token: strings.Repeat("a", 43), CSRFToken: strings.Repeat("b", 43), ExpiresAt: time.Now().Add(time.Hour)}, Principal: Principal{ID: "account-id"}, CSRFToken: strings.Repeat("b", 43)},
	}
	handler := testHandler(t, &authServiceStub{}).EnableMFA(mfa)
	statusRequest := httptest.NewRequest(http.MethodGet, "/api/v3/auth/mfa", nil)
	statusRequest.AddCookie(&http.Cookie{Name: "session", Value: "opaque"})
	statusResponse := httptest.NewRecorder()
	handler.mfaStatus(statusResponse, statusRequest)
	if statusResponse.Code != http.StatusOK || !strings.Contains(statusResponse.Body.String(), `"recovery_codes_remaining":8`) {
		t.Fatalf("MFA status failed: %d %s", statusResponse.Code, statusResponse.Body.String())
	}
	enrollRequest := httptest.NewRequest(http.MethodPost, "/api/v3/auth/mfa/totp/enroll", strings.NewReader(`{}`))
	enrollRequest.Header.Set("Origin", "https://lms.example.test")
	enrollRequest.Header.Set("X-CSRF-Token", "csrf-token")
	enrollRequest.AddCookie(&http.Cookie{Name: "session", Value: "opaque"})
	enrollRequest.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	enrollResponse := httptest.NewRecorder()
	handler.beginMFAEnrollment(enrollResponse, enrollRequest)
	if enrollResponse.Code != http.StatusCreated || !strings.Contains(enrollResponse.Body.String(), "otpauth_uri") || enrollResponse.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("MFA enrollment failed: %d %s", enrollResponse.Code, enrollResponse.Body.String())
	}
	loginRequest := httptest.NewRequest(http.MethodPost, "/api/v3/auth/mfa/login", strings.NewReader(`{"challenge_id":"10000000-0000-4000-8000-000000000001","recovery_code":"ABCD-EFGH"}`))
	loginRequest.Header.Set("Origin", "https://lms.example.test")
	loginResponse := httptest.NewRecorder()
	handler.verifyMFALogin(loginResponse, loginRequest)
	if loginResponse.Code != http.StatusOK || len(loginResponse.Result().Cookies()) != 2 || mfa.loginProof.RecoveryCode != "ABCD-EFGH" {
		t.Fatalf("MFA verification failed: %d %s", loginResponse.Code, loginResponse.Body.String())
	}
}

func TestLogoutRejectsMissingDoubleSubmitCSRF(t *testing.T) {
	service := &authServiceStub{}
	handler := testHandler(t, service)
	request := httptest.NewRequest(http.MethodPost, "/api/v3/auth/logout", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	response := httptest.NewRecorder()
	handler.logout(false)(response, request)
	if response.Code != http.StatusForbidden || service.logoutCalled {
		t.Fatalf("status=%d called=%v", response.Code, service.logoutCalled)
	}
}

func TestSessionSecurityListsAndRevokesWithCSRF(t *testing.T) {
	security := &sessionSecurityServiceStub{items: []ActiveSession{{PublicID: "10000000-0000-4000-8000-000000000001", Current: true, CreatedAt: time.Now(), LastSeenAt: time.Now(), ExpiresAt: time.Now().Add(time.Hour)}}}
	handler := testHandler(t, &authServiceStub{}).EnableSessionSecurity(security)
	listRequest := httptest.NewRequest(http.MethodGet, "/api/v3/auth/sessions", nil)
	listRequest.AddCookie(&http.Cookie{Name: "session", Value: "opaque"})
	listResponse := httptest.NewRecorder()
	handler.listSessions(listResponse, listRequest)
	if listResponse.Code != http.StatusOK || !strings.Contains(listResponse.Body.String(), "10000000-0000-4000-8000-000000000001") || listResponse.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("list sessions failed: %d %s", listResponse.Code, listResponse.Body.String())
	}
	revokeRequest := httptest.NewRequest(http.MethodDelete, "/api/v3/auth/sessions/20000000-0000-4000-8000-000000000001", nil)
	revokeRequest.SetPathValue("session", "20000000-0000-4000-8000-000000000001")
	revokeRequest.Header.Set("Origin", "https://lms.example.test")
	revokeRequest.Header.Set("X-CSRF-Token", "csrf-token")
	revokeRequest.AddCookie(&http.Cookie{Name: "session", Value: "opaque"})
	revokeRequest.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	revokeResponse := httptest.NewRecorder()
	handler.revokeManagedSession(revokeResponse, revokeRequest)
	if revokeResponse.Code != http.StatusOK || security.target != "20000000-0000-4000-8000-000000000001" {
		t.Fatalf("revoke session failed: %d %s target=%s", revokeResponse.Code, revokeResponse.Body.String(), security.target)
	}
}

func TestChallengeRequestReturnsGenericReceipt(t *testing.T) {
	service := &authServiceStub{}
	challenge := &challengeServiceStub{receipt: ChallengeReceipt{
		ChallengeID: "b120361e-f276-488c-a20b-0e1178fb0051",
		ExpiresAt:   time.Date(2026, 9, 23, 12, 15, 0, 0, time.UTC),
	}}
	handler, err := NewHandler(service, challenge, &registrationServiceStub{}, slog.New(slog.NewTextHandler(io.Discard, nil)), config.Config{
		PublicWebURL: "https://lms.example.test", AuthCookieName: "session", AuthCSRFCookie: "csrf", AuthCookieSecure: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/v3/auth/email/request", strings.NewReader(`{"identifier":"user@example.test"}`))
	request.Header.Set("Origin", "https://lms.example.test")
	response := httptest.NewRecorder()
	handler.requestChallenge(ChallengeEmailVerification)(response, request)
	if response.Code != http.StatusAccepted || challenge.issuedPurpose != ChallengeEmailVerification {
		t.Fatalf("status=%d purpose=%s body=%s", response.Code, challenge.issuedPurpose, response.Body.String())
	}
	if strings.Contains(response.Body.String(), "user@example.test") {
		t.Fatal("generic challenge response leaked the identifier")
	}
}

func TestPasswordResetReturnsValidationWithoutClearingInputServerSide(t *testing.T) {
	service := &authServiceStub{}
	challenge := &challengeServiceStub{resetErr: ErrPasswordPolicy}
	handler, err := NewHandler(service, challenge, &registrationServiceStub{}, slog.New(slog.NewTextHandler(io.Discard, nil)), config.Config{
		PublicWebURL: "https://lms.example.test", AuthCookieName: "session", AuthCSRFCookie: "csrf", AuthCookieSecure: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	body := `{"challenge_id":"b120361e-f276-488c-a20b-0e1178fb0051","code":"123456","new_password":"short"}`
	request := httptest.NewRequest(http.MethodPost, "/api/v3/auth/password/reset", strings.NewReader(body))
	request.Header.Set("Origin", "https://lms.example.test")
	response := httptest.NewRecorder()
	handler.resetPassword(response, request)
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), "password_policy") {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestRegistrationSetsProvisionalSessionAndReturnsChallenge(t *testing.T) {
	service := &authServiceStub{}
	registration := &registrationServiceStub{result: RegistrationResult{
		Session:              Session{Token: strings.Repeat("a", 43), CSRFToken: strings.Repeat("b", 43), ExpiresAt: time.Now().Add(time.Hour)},
		Principal:            Principal{ID: "account-id", DisplayName: "New User", Verified: false},
		Challenge:            ChallengeReceipt{ChallengeID: "b120361e-f276-488c-a20b-0e1178fb0051", ExpiresAt: time.Now().Add(15 * time.Minute)},
		VerificationRequired: true,
	}}
	handler, err := NewHandler(service, &challengeServiceStub{}, registration, slog.New(slog.NewTextHandler(io.Discard, nil)), config.Config{
		PublicWebURL: "https://lms.example.test", AuthCookieName: "session", AuthCSRFCookie: "csrf",
		AuthCookieSecure: true, TermsPolicyVersion: "test-v1",
	})
	if err != nil {
		t.Fatal(err)
	}
	body := `{"display_name":"New User","email":"new@example.test","password":"password-123","password_confirmation":"password-123","account_type":"user","locale":"fr","timezone":"UTC","terms_accepted":true}`
	request := httptest.NewRequest(http.MethodPost, "/api/v3/auth/register", strings.NewReader(body))
	request.Header.Set("Origin", "https://lms.example.test")
	response := httptest.NewRecorder()
	handler.register(response, request)
	if response.Code != http.StatusCreated || !registration.called || !strings.Contains(response.Body.String(), "verification_required") {
		t.Fatalf("status=%d called=%v body=%s", response.Code, registration.called, response.Body.String())
	}
	if len(response.Result().Cookies()) != 2 {
		t.Fatal("registration session cookies were not returned")
	}
}
