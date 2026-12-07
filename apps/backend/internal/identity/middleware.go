package identity

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

type SessionAuthenticator interface {
	Authenticate(context.Context, string) (Principal, string, error)
	AuthenticateMutation(context.Context, string, string) (Principal, error)
}

type Middleware struct {
	authenticator SessionAuthenticator
	sessionCookie string
	csrfCookie    string
}

type principalContextKey struct{}

func NewMiddleware(authenticator SessionAuthenticator, sessionCookie, csrfCookie string) *Middleware {
	return &Middleware{authenticator: authenticator, sessionCookie: sessionCookie, csrfCookie: csrfCookie}
}

// OptionalSession enriches public requests when a valid session is present.
// Missing, expired or malformed credentials remain anonymous and never turn a
// public resource into an authentication oracle.
func (middleware *Middleware) OptionalSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		cookie, err := request.Cookie(middleware.sessionCookie)
		if err != nil || strings.TrimSpace(cookie.Value) == "" {
			next.ServeHTTP(writer, request)
			return
		}
		principal, _, err := middleware.authenticator.Authenticate(request.Context(), cookie.Value)
		if err != nil {
			next.ServeHTTP(writer, request)
			return
		}
		next.ServeHTTP(writer, request.WithContext(context.WithValue(request.Context(), principalContextKey{}, principal)))
	})
}

func (middleware *Middleware) RequireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		cookie, err := request.Cookie(middleware.sessionCookie)
		if err != nil || cookie.Value == "" {
			writeMiddlewareError(writer, http.StatusUnauthorized, "unauthenticated", "Authentication is required.")
			return
		}
		principal, _, err := middleware.authenticator.Authenticate(request.Context(), cookie.Value)
		if err != nil {
			writeMiddlewareError(writer, http.StatusUnauthorized, "unauthenticated", "Authentication is required.")
			return
		}
		next.ServeHTTP(writer, request.WithContext(context.WithValue(request.Context(), principalContextKey{}, principal)))
	})
}

func (middleware *Middleware) RequireMutation(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		sessionCookie, sessionErr := request.Cookie(middleware.sessionCookie)
		csrfCookie, csrfErr := request.Cookie(middleware.csrfCookie)
		csrfHeader := strings.TrimSpace(request.Header.Get("X-CSRF-Token"))
		if sessionErr != nil || csrfErr != nil || csrfHeader == "" || !secureStringEqual(csrfHeader, csrfCookie.Value) {
			writeMiddlewareError(writer, http.StatusForbidden, "csrf_invalid", "The security token is invalid.")
			return
		}
		principal, err := middleware.authenticator.AuthenticateMutation(request.Context(), sessionCookie.Value, csrfHeader)
		if errors.Is(err, ErrCSRFInvalid) {
			writeMiddlewareError(writer, http.StatusForbidden, "csrf_invalid", "The security token is invalid.")
			return
		}
		if err != nil {
			writeMiddlewareError(writer, http.StatusUnauthorized, "unauthenticated", "Authentication is required.")
			return
		}
		next.ServeHTTP(writer, request.WithContext(context.WithValue(request.Context(), principalContextKey{}, principal)))
	})
}

func RequirePermission(permission string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		principal, ok := PrincipalFromContext(request.Context())
		if !ok || !principal.HasPermission(permission) {
			writeMiddlewareError(writer, http.StatusForbidden, "forbidden", "You do not have permission to perform this action.")
			return
		}
		next.ServeHTTP(writer, request)
	})
}

// RequireVerified must be composed after RequireSession or RequireMutation.
// Registration deliberately creates a provisional session so the user can
// complete email confirmation in the same UI, but that session must not grant
// access to protected business resources until the contact is verified.
func RequireVerified(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		principal, ok := PrincipalFromContext(request.Context())
		if !ok {
			writeMiddlewareError(writer, http.StatusUnauthorized, "unauthenticated", "Authentication is required.")
			return
		}
		if !principal.Verified {
			writeMiddlewareError(writer, http.StatusForbidden, "email_verification_required", "Email verification is required.")
			return
		}
		next.ServeHTTP(writer, request)
	})
}

func PrincipalFromContext(ctx context.Context) (Principal, bool) {
	principal, ok := ctx.Value(principalContextKey{}).(Principal)
	return principal, ok
}

func (principal Principal) HasPermission(permission string) bool {
	for _, role := range principal.Roles {
		if role == "admin" {
			return true
		}
	}
	for _, granted := range principal.Permissions {
		if granted == permission {
			return true
		}
	}
	return false
}

func secureStringEqual(left, right string) bool {
	if len(left) != len(right) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(left), []byte(right)) == 1
}

func writeMiddlewareError(writer http.ResponseWriter, status int, code, message string) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(map[string]any{
		"success": false,
		"error":   map[string]string{"code": code, "message": message},
		"meta":    map[string]string{"api_version": "v3"},
	})
}
