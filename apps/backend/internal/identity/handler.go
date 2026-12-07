package identity

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"lms.local/platform/internal/platform/config"
)

type AuthService interface {
	Login(context.Context, LoginCommand) (LoginResult, time.Duration, error)
	Authenticate(context.Context, string) (Principal, string, error)
	Logout(context.Context, string, string, SessionFingerprint, bool) error
}

type ChallengeAuthService interface {
	Issue(context.Context, string, ChallengePurpose, SessionFingerprint) (ChallengeReceipt, time.Duration, error)
	VerifyEmail(context.Context, ChallengeProof) error
	ResetPassword(context.Context, ChallengeProof, string) error
}

type RegistrationAuthService interface {
	Register(context.Context, RegistrationCommand) (RegistrationResult, time.Duration, error)
}

type SessionSecurityService interface {
	ListSessions(context.Context, string) ([]ActiveSession, error)
	RevokeManagedSession(context.Context, string, string, string, SessionFingerprint) (bool, error)
}

type MFAAuthService interface {
	Status(context.Context, string) (MFAStatus, error)
	BeginEnrollment(context.Context, string, string) (MFAEnrollment, error)
	ConfirmEnrollment(context.Context, string, string, string) ([]string, error)
	VerifyLogin(context.Context, string, MFAProof, SessionFingerprint) (LoginResult, time.Duration, error)
	Disable(context.Context, string, string, MFAProof) error
}

type Handler struct {
	service             AuthService
	challengeService    ChallengeAuthService
	registrationService RegistrationAuthService
	securityService     SessionSecurityService
	mfaService          MFAAuthService
	logger              *slog.Logger
	cfg                 config.Config
	webOrigin           string
}

func (handler *Handler) EnableSessionSecurity(service SessionSecurityService) *Handler {
	handler.securityService = service
	return handler
}

func (handler *Handler) EnableMFA(service MFAAuthService) *Handler {
	handler.mfaService = service
	return handler
}

type apiEnvelope struct {
	Success bool `json:"success"`
	Data    any  `json:"data,omitempty"`
	Error   any  `json:"error,omitempty"`
	Meta    any  `json:"meta,omitempty"`
}

func NewHandler(service AuthService, challengeService ChallengeAuthService, registrationService RegistrationAuthService, logger *slog.Logger, cfg config.Config) (*Handler, error) {
	if service == nil || challengeService == nil || registrationService == nil {
		return nil, errors.New("identity, challenge and registration services are required")
	}
	parsed, err := url.Parse(cfg.PublicWebURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return nil, errors.New("public Web URL must contain a valid origin")
	}
	return &Handler{
		service: service, challengeService: challengeService, registrationService: registrationService, logger: logger, cfg: cfg,
		webOrigin: parsed.Scheme + "://" + parsed.Host,
	}, nil
}

func (handler *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v3/auth/login", handler.login)
	mux.HandleFunc("POST /api/v3/auth/register", handler.register)
	mux.HandleFunc("GET /api/v3/auth/me", handler.me)
	mux.HandleFunc("POST /api/v3/auth/logout", handler.logout(false))
	mux.HandleFunc("POST /api/v3/auth/logout-all", handler.logout(true))
	mux.HandleFunc("POST /api/v3/auth/email/request", handler.requestChallenge(ChallengeEmailVerification))
	mux.HandleFunc("POST /api/v3/auth/email/verify", handler.verifyEmail)
	mux.HandleFunc("POST /api/v3/auth/password/forgot", handler.requestChallenge(ChallengePasswordReset))
	mux.HandleFunc("POST /api/v3/auth/password/reset", handler.resetPassword)
	if handler.securityService != nil {
		mux.HandleFunc("GET /api/v3/auth/sessions", handler.listSessions)
		mux.HandleFunc("DELETE /api/v3/auth/sessions/{session}", handler.revokeManagedSession)
	}
	if handler.mfaService != nil {
		mux.HandleFunc("GET /api/v3/auth/mfa", handler.mfaStatus)
		mux.HandleFunc("POST /api/v3/auth/mfa/totp/enroll", handler.beginMFAEnrollment)
		mux.HandleFunc("POST /api/v3/auth/mfa/totp/confirm", handler.confirmMFAEnrollment)
		mux.HandleFunc("POST /api/v3/auth/mfa/totp/disable", handler.disableMFA)
		mux.HandleFunc("POST /api/v3/auth/mfa/login", handler.verifyMFALogin)
	}
}

func (handler *Handler) mfaStatus(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Cache-Control", "private, no-store")
	token, err := request.Cookie(handler.cfg.AuthCookieName)
	if err != nil || strings.TrimSpace(token.Value) == "" {
		handler.writeError(writer, http.StatusUnauthorized, "unauthenticated", "Authentication is required.")
		return
	}
	status, err := handler.mfaService.Status(request.Context(), token.Value)
	if err != nil {
		handler.handleMFAError(writer, request, "read MFA status", err)
		return
	}
	handler.writeJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: status, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) beginMFAEnrollment(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Cache-Control", "private, no-store")
	token, csrf, ok := handler.mutationCredentials(writer, request)
	if !ok {
		return
	}
	enrollment, err := handler.mfaService.BeginEnrollment(request.Context(), token, csrf)
	if errors.Is(err, ErrMFAUnavailable) {
		handler.writeError(writer, http.StatusConflict, "mfa_already_enabled", "Multi-factor authentication is already enabled.")
		return
	}
	if err != nil {
		handler.handleMFAError(writer, request, "begin MFA enrollment", err)
		return
	}
	handler.writeJSON(writer, http.StatusCreated, apiEnvelope{Success: true, Data: enrollment, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) confirmMFAEnrollment(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Cache-Control", "private, no-store")
	token, csrf, ok := handler.mutationCredentials(writer, request)
	if !ok {
		return
	}
	var input struct {
		Code string `json:"code"`
	}
	if err := decodeJSON(writer, request, &input); err != nil {
		handler.writeError(writer, http.StatusUnprocessableEntity, "invalid_mfa_code", "The authentication code is invalid.")
		return
	}
	codes, err := handler.mfaService.ConfirmEnrollment(request.Context(), token, csrf, input.Code)
	if err != nil {
		handler.handleMFAError(writer, request, "confirm MFA enrollment", err)
		return
	}
	handler.writeJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: map[string]any{"enabled": true, "recovery_codes": codes}, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) disableMFA(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Cache-Control", "private, no-store")
	token, csrf, ok := handler.mutationCredentials(writer, request)
	if !ok {
		return
	}
	var proof MFAProof
	if err := decodeJSON(writer, request, &proof); err != nil {
		handler.writeError(writer, http.StatusUnprocessableEntity, "invalid_mfa_code", "The authentication proof is invalid.")
		return
	}
	if err := handler.mfaService.Disable(request.Context(), token, csrf, proof); err != nil {
		handler.handleMFAError(writer, request, "disable MFA", err)
		return
	}
	handler.writeJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: map[string]bool{"disabled": true}, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) verifyMFALogin(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Cache-Control", "private, no-store")
	if !handler.originAllowed(request) {
		handler.writeError(writer, http.StatusForbidden, "origin_not_allowed", "Request origin is not allowed.")
		return
	}
	var input struct {
		ChallengeID  string `json:"challenge_id"`
		Code         string `json:"code,omitempty"`
		RecoveryCode string `json:"recovery_code,omitempty"`
	}
	if err := decodeJSON(writer, request, &input); err != nil || uuid.Validate(input.ChallengeID) != nil {
		handler.writeError(writer, http.StatusUnprocessableEntity, "invalid_mfa_code", "The authentication proof is invalid or expired.")
		return
	}
	result, retry, err := handler.mfaService.VerifyLogin(request.Context(), input.ChallengeID, MFAProof{Code: input.Code, RecoveryCode: input.RecoveryCode}, requestFingerprint(request))
	if errors.Is(err, ErrRateLimited) {
		writer.Header().Set("Retry-After", strconv.Itoa(max(1, int(retry.Seconds()))))
		handler.writeError(writer, http.StatusTooManyRequests, "too_many_attempts", "Too many authentication attempts. Try again later.")
		return
	}
	if err != nil {
		handler.handleMFAError(writer, request, "verify MFA login", err)
		return
	}
	handler.setSessionCookies(writer, result.Session)
	handler.writeJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: map[string]any{"user": result.Principal, "csrf_token": result.CSRFToken}, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) mutationCredentials(writer http.ResponseWriter, request *http.Request) (string, string, bool) {
	if !handler.originAllowed(request) {
		handler.writeError(writer, http.StatusForbidden, "origin_not_allowed", "Request origin is not allowed.")
		return "", "", false
	}
	tokenCookie, tokenErr := request.Cookie(handler.cfg.AuthCookieName)
	csrfCookie, csrfErr := request.Cookie(handler.cfg.AuthCSRFCookie)
	csrfHeader := strings.TrimSpace(request.Header.Get("X-CSRF-Token"))
	if tokenErr != nil || csrfErr != nil || csrfHeader == "" || !constantStringEqual(csrfHeader, csrfCookie.Value) {
		handler.writeError(writer, http.StatusForbidden, "csrf_invalid", "The security token is invalid.")
		return "", "", false
	}
	return tokenCookie.Value, csrfHeader, true
}

func (handler *Handler) handleMFAError(writer http.ResponseWriter, request *http.Request, operation string, err error) {
	if errors.Is(err, ErrSessionInvalid) {
		handler.clearSessionCookies(writer)
		handler.writeError(writer, http.StatusUnauthorized, "unauthenticated", "Authentication is required.")
		return
	}
	if errors.Is(err, ErrCSRFInvalid) {
		handler.writeError(writer, http.StatusForbidden, "csrf_invalid", "The security token is invalid.")
		return
	}
	if errors.Is(err, ErrMFAInvalid) || errors.Is(err, ErrNotFound) {
		handler.writeError(writer, http.StatusUnprocessableEntity, "invalid_mfa_code", "The authentication proof is invalid or expired.")
		return
	}
	handler.internalError(writer, request, operation, err)
}

func (handler *Handler) listSessions(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Cache-Control", "private, no-store")
	token, err := request.Cookie(handler.cfg.AuthCookieName)
	if err != nil || strings.TrimSpace(token.Value) == "" {
		handler.writeError(writer, http.StatusUnauthorized, "unauthenticated", "Authentication is required.")
		return
	}
	items, err := handler.securityService.ListSessions(request.Context(), token.Value)
	if errors.Is(err, ErrSessionInvalid) {
		handler.clearSessionCookies(writer)
		handler.writeError(writer, http.StatusUnauthorized, "unauthenticated", "Authentication is required.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "list sessions", err)
		return
	}
	handler.writeJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: map[string]any{"items": items}, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) revokeManagedSession(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Cache-Control", "private, no-store")
	if !handler.originAllowed(request) {
		handler.writeError(writer, http.StatusForbidden, "origin_not_allowed", "Request origin is not allowed.")
		return
	}
	target := strings.TrimSpace(request.PathValue("session"))
	if uuid.Validate(target) != nil {
		handler.writeError(writer, http.StatusNotFound, "session_not_found", "Session not found.")
		return
	}
	tokenCookie, tokenErr := request.Cookie(handler.cfg.AuthCookieName)
	csrfCookie, csrfErr := request.Cookie(handler.cfg.AuthCSRFCookie)
	csrfHeader := strings.TrimSpace(request.Header.Get("X-CSRF-Token"))
	if tokenErr != nil || csrfErr != nil || csrfHeader == "" || !constantStringEqual(csrfHeader, csrfCookie.Value) {
		handler.writeError(writer, http.StatusForbidden, "csrf_invalid", "The security token is invalid.")
		return
	}
	current, err := handler.securityService.RevokeManagedSession(request.Context(), tokenCookie.Value, csrfHeader, target, requestFingerprint(request))
	if errors.Is(err, ErrCSRFInvalid) {
		handler.writeError(writer, http.StatusForbidden, "csrf_invalid", "The security token is invalid.")
		return
	}
	if errors.Is(err, ErrSessionInvalid) {
		handler.clearSessionCookies(writer)
		handler.writeError(writer, http.StatusUnauthorized, "unauthenticated", "Authentication is required.")
		return
	}
	if errors.Is(err, ErrNotFound) {
		handler.writeError(writer, http.StatusNotFound, "session_not_found", "Session not found.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "revoke session", err)
		return
	}
	if current {
		handler.clearSessionCookies(writer)
	}
	handler.writeJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: map[string]any{"revoked": true, "current": current}, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) register(writer http.ResponseWriter, request *http.Request) {
	if !handler.originAllowed(request) {
		handler.writeError(writer, http.StatusForbidden, "origin_not_allowed", "Request origin is not allowed.")
		return
	}
	var input struct {
		DisplayName          string `json:"display_name"`
		Email                string `json:"email"`
		Password             string `json:"password"`
		PasswordConfirmation string `json:"password_confirmation"`
		AccountType          string `json:"account_type"`
		Locale               string `json:"locale"`
		Timezone             string `json:"timezone"`
		TermsAccepted        bool   `json:"terms_accepted"`
	}
	if err := decodeJSON(writer, request, &input); err != nil || input.Password != input.PasswordConfirmation {
		handler.writeValidationError(writer, "registration_invalid", "The registration form is invalid.")
		return
	}
	result, retryAfter, err := handler.registrationService.Register(request.Context(), RegistrationCommand{
		DisplayName: input.DisplayName, Email: input.Email, Password: input.Password,
		AccountType: input.AccountType, Locale: input.Locale, Timezone: input.Timezone,
		TermsAccepted: input.TermsAccepted, PolicyVersion: handler.cfg.TermsPolicyVersion,
		Fingerprint: requestFingerprint(request),
	})
	if errors.Is(err, ErrRateLimited) {
		writer.Header().Set("Retry-After", strconv.Itoa(max(1, int(retryAfter.Seconds()))))
		handler.writeError(writer, http.StatusTooManyRequests, "too_many_attempts", "Too many registration attempts. Try again later.")
		return
	}
	if errors.Is(err, ErrRegistrationInput) || errors.Is(err, ErrRoleUnavailable) {
		handler.writeValidationError(writer, "registration_invalid", "The registration form is invalid.")
		return
	}
	if errors.Is(err, ErrRegistrationExists) {
		handler.writeValidationError(writer, "registration_conflict", "An account already uses these details.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "register", err)
		return
	}
	handler.setSessionCookies(writer, result.Session)
	data := map[string]any{
		"user":                  result.Principal,
		"verification_required": result.VerificationRequired,
	}
	if result.VerificationRequired {
		data["challenge_id"] = result.Challenge.ChallengeID
		data["expires_at"] = result.Challenge.ExpiresAt
	}
	handler.writeJSON(writer, http.StatusCreated, apiEnvelope{
		Success: true, Data: data, Meta: map[string]string{"api_version": "v3"},
	})
}

func (handler *Handler) requestChallenge(purpose ChallengePurpose) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		if !handler.originAllowed(request) {
			handler.writeError(writer, http.StatusForbidden, "origin_not_allowed", "Request origin is not allowed.")
			return
		}
		var input struct {
			Identifier string `json:"identifier"`
		}
		if err := decodeJSON(writer, request, &input); err != nil || strings.TrimSpace(input.Identifier) == "" {
			handler.writeError(writer, http.StatusUnprocessableEntity, "invalid_request", "The request is invalid.")
			return
		}
		receipt, retryAfter, err := handler.challengeService.Issue(
			request.Context(), input.Identifier, purpose, requestFingerprint(request),
		)
		if errors.Is(err, ErrRateLimited) {
			writer.Header().Set("Retry-After", strconv.Itoa(max(1, int(retryAfter.Seconds()))))
			handler.writeError(writer, http.StatusTooManyRequests, "too_many_attempts", "Too many requests. Try again later.")
			return
		}
		if errors.Is(err, ErrChallengeInvalid) {
			handler.writeError(writer, http.StatusUnprocessableEntity, "invalid_request", "The request is invalid.")
			return
		}
		if err != nil {
			handler.internalError(writer, request, "request challenge", err)
			return
		}
		handler.writeJSON(writer, http.StatusAccepted, apiEnvelope{
			Success: true,
			Data: map[string]any{
				"challenge_id": receipt.ChallengeID,
				"expires_at":   receipt.ExpiresAt,
				"message":      "If the account is eligible, a confirmation message has been sent.",
			},
			Meta: map[string]string{"api_version": "v3"},
		})
	}
}

func (handler *Handler) verifyEmail(writer http.ResponseWriter, request *http.Request) {
	if !handler.originAllowed(request) {
		handler.writeError(writer, http.StatusForbidden, "origin_not_allowed", "Request origin is not allowed.")
		return
	}
	var proof ChallengeProof
	if err := decodeJSON(writer, request, &proof); err != nil {
		handler.writeError(writer, http.StatusUnprocessableEntity, "invalid_request", "The confirmation proof is invalid or expired.")
		return
	}
	if err := handler.challengeService.VerifyEmail(request.Context(), proof); err != nil {
		if errors.Is(err, ErrChallengeInvalid) {
			handler.writeError(writer, http.StatusUnprocessableEntity, "invalid_or_expired_challenge", "The confirmation proof is invalid or expired.")
			return
		}
		handler.internalError(writer, request, "verify email", err)
		return
	}
	handler.writeJSON(writer, http.StatusOK, apiEnvelope{
		Success: true, Data: map[string]bool{"email_verified": true},
		Meta: map[string]string{"api_version": "v3"},
	})
}

func (handler *Handler) resetPassword(writer http.ResponseWriter, request *http.Request) {
	if !handler.originAllowed(request) {
		handler.writeError(writer, http.StatusForbidden, "origin_not_allowed", "Request origin is not allowed.")
		return
	}
	var input struct {
		ChallengeID string `json:"challenge_id"`
		Code        string `json:"code,omitempty"`
		Token       string `json:"token,omitempty"`
		NewPassword string `json:"new_password"`
	}
	if err := decodeJSON(writer, request, &input); err != nil {
		handler.writeError(writer, http.StatusUnprocessableEntity, "invalid_request", "The password reset request is invalid.")
		return
	}
	err := handler.challengeService.ResetPassword(request.Context(), ChallengeProof{
		ChallengeID: input.ChallengeID, Code: input.Code, Token: input.Token,
	}, input.NewPassword)
	if errors.Is(err, ErrPasswordPolicy) {
		handler.writeError(writer, http.StatusUnprocessableEntity, "password_policy", "The password must contain between 8 and 4096 characters.")
		return
	}
	if errors.Is(err, ErrChallengeInvalid) {
		handler.writeError(writer, http.StatusUnprocessableEntity, "invalid_or_expired_challenge", "The confirmation proof is invalid or expired.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "reset password", err)
		return
	}
	handler.clearSessionCookies(writer)
	handler.writeJSON(writer, http.StatusOK, apiEnvelope{
		Success: true, Data: map[string]bool{"password_reset": true},
		Meta: map[string]string{"api_version": "v3"},
	})
}

func (handler *Handler) login(writer http.ResponseWriter, request *http.Request) {
	if !handler.originAllowed(request) {
		handler.writeError(writer, http.StatusForbidden, "origin_not_allowed", "Request origin is not allowed.")
		return
	}
	var input struct {
		Identifier string `json:"identifier"`
		Password   string `json:"password"`
	}
	if err := decodeJSON(writer, request, &input); err != nil {
		handler.writeError(writer, http.StatusUnprocessableEntity, "invalid_request", "The login request is invalid.")
		return
	}
	result, retryAfter, err := handler.service.Login(request.Context(), LoginCommand{
		Identifier: input.Identifier, Password: input.Password, Fingerprint: requestFingerprint(request),
	})
	if errors.Is(err, ErrInvalidCredentials) {
		handler.writeError(writer, http.StatusUnauthorized, "invalid_credentials", "The credentials are invalid.")
		return
	}
	if errors.Is(err, ErrRateLimited) {
		writer.Header().Set("Retry-After", strconv.Itoa(max(1, int(retryAfter.Seconds()))))
		handler.writeError(writer, http.StatusTooManyRequests, "too_many_attempts", "Too many login attempts. Try again later.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "login", err)
		return
	}
	if result.MFARequired {
		handler.writeJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: map[string]any{
			"mfa_required": true, "challenge_id": result.MFAChallengeID, "expires_at": result.MFAExpiresAt,
		}, Meta: map[string]string{"api_version": "v3"}})
		return
	}
	handler.setSessionCookies(writer, result.Session)
	handler.writeJSON(writer, http.StatusOK, apiEnvelope{
		Success: true, Data: map[string]any{"user": result.Principal, "csrf_token": result.CSRFToken},
		Meta: map[string]string{"api_version": "v3"},
	})
}

func (handler *Handler) me(writer http.ResponseWriter, request *http.Request) {
	token, err := request.Cookie(handler.cfg.AuthCookieName)
	if err != nil || token.Value == "" {
		handler.writeError(writer, http.StatusUnauthorized, "unauthenticated", "Authentication is required.")
		return
	}
	principal, _, err := handler.service.Authenticate(request.Context(), token.Value)
	if err != nil {
		handler.clearSessionCookies(writer)
		handler.writeError(writer, http.StatusUnauthorized, "unauthenticated", "Authentication is required.")
		return
	}
	handler.writeJSON(writer, http.StatusOK, apiEnvelope{
		Success: true, Data: principal, Meta: map[string]string{"api_version": "v3"},
	})
}

func (handler *Handler) logout(all bool) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		if !handler.originAllowed(request) {
			handler.writeError(writer, http.StatusForbidden, "origin_not_allowed", "Request origin is not allowed.")
			return
		}
		tokenCookie, tokenErr := request.Cookie(handler.cfg.AuthCookieName)
		csrfCookie, csrfErr := request.Cookie(handler.cfg.AuthCSRFCookie)
		csrfHeader := strings.TrimSpace(request.Header.Get("X-CSRF-Token"))
		if tokenErr != nil || csrfErr != nil || csrfHeader == "" || !constantStringEqual(csrfHeader, csrfCookie.Value) {
			handler.writeError(writer, http.StatusForbidden, "csrf_invalid", "The security token is invalid.")
			return
		}
		if err := handler.service.Logout(request.Context(), tokenCookie.Value, csrfHeader, requestFingerprint(request), all); err != nil {
			if errors.Is(err, ErrCSRFInvalid) {
				handler.writeError(writer, http.StatusForbidden, "csrf_invalid", "The security token is invalid.")
				return
			}
			if errors.Is(err, ErrSessionInvalid) {
				handler.clearSessionCookies(writer)
				handler.writeError(writer, http.StatusUnauthorized, "unauthenticated", "Authentication is required.")
				return
			}
			handler.internalError(writer, request, "logout", err)
			return
		}
		handler.clearSessionCookies(writer)
		handler.writeJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: map[string]bool{"logged_out": true}})
	}
}

func decodeJSON(writer http.ResponseWriter, request *http.Request, destination any) error {
	request.Body = http.MaxBytesReader(writer, request.Body, 64*1024)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("request contains multiple JSON values")
	}
	return nil
}

func (handler *Handler) originAllowed(request *http.Request) bool {
	origin := strings.TrimSpace(request.Header.Get("Origin"))
	return origin == "" || origin == handler.webOrigin
}

func requestFingerprint(request *http.Request) SessionFingerprint {
	host, _, err := net.SplitHostPort(request.RemoteAddr)
	if err != nil {
		host = request.RemoteAddr
	}
	return SessionFingerprint{UserAgent: request.UserAgent(), IPAddress: host}
}

func (handler *Handler) setSessionCookies(writer http.ResponseWriter, session Session) {
	maxAge := max(1, int(time.Until(session.ExpiresAt).Seconds()))
	http.SetCookie(writer, &http.Cookie{
		Name: handler.cfg.AuthCookieName, Value: session.Token, Path: "/", HttpOnly: true,
		Secure: handler.cfg.AuthCookieSecure, SameSite: http.SameSiteLaxMode, MaxAge: maxAge, Expires: session.ExpiresAt,
	})
	http.SetCookie(writer, &http.Cookie{
		Name: handler.cfg.AuthCSRFCookie, Value: session.CSRFToken, Path: "/", HttpOnly: false,
		Secure: handler.cfg.AuthCookieSecure, SameSite: http.SameSiteLaxMode, MaxAge: maxAge, Expires: session.ExpiresAt,
	})
}

func (handler *Handler) clearSessionCookies(writer http.ResponseWriter) {
	for _, name := range []string{handler.cfg.AuthCookieName, handler.cfg.AuthCSRFCookie} {
		http.SetCookie(writer, &http.Cookie{
			Name: name, Value: "", Path: "/", HttpOnly: name == handler.cfg.AuthCookieName,
			Secure: handler.cfg.AuthCookieSecure, SameSite: http.SameSiteLaxMode, MaxAge: -1, Expires: time.Unix(1, 0),
		})
	}
}

func constantStringEqual(left, right string) bool {
	if len(left) != len(right) {
		return false
	}
	var difference byte
	for index := range left {
		difference |= left[index] ^ right[index]
	}
	return difference == 0
}

func (handler *Handler) writeError(writer http.ResponseWriter, status int, code, message string) {
	handler.writeJSON(writer, status, apiEnvelope{
		Success: false, Error: map[string]string{"code": code, "message": message},
		Meta: map[string]string{"api_version": "v3"},
	})
}

func (handler *Handler) writeValidationError(writer http.ResponseWriter, code, message string) {
	handler.writeJSON(writer, http.StatusUnprocessableEntity, apiEnvelope{
		Success: false,
		Error: map[string]any{
			"code": code, "message": message,
			"fields": map[string]string{"form": message},
		},
		Meta: map[string]string{"api_version": "v3"},
	})
}

func (handler *Handler) internalError(writer http.ResponseWriter, request *http.Request, operation string, err error) {
	handler.logger.Error("identity "+operation, "error", err, "method", request.Method, "path", request.URL.Path)
	handler.writeError(writer, http.StatusInternalServerError, "internal_error", "An unexpected error occurred.")
}

func (handler *Handler) writeJSON(writer http.ResponseWriter, status int, payload apiEnvelope) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}
