package identity

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type authenticatorStub struct {
	principal Principal
	err       error
}

func (stub authenticatorStub) Authenticate(context.Context, string) (Principal, string, error) {
	return stub.principal, "session", stub.err
}
func (stub authenticatorStub) AuthenticateMutation(context.Context, string, string) (Principal, error) {
	return stub.principal, stub.err
}

func TestRequireSessionInjectsMinimalPrincipal(t *testing.T) {
	middleware := NewMiddleware(authenticatorStub{principal: Principal{ID: "account", Roles: []string{"user"}}}, "session", "csrf")
	next := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		principal, ok := PrincipalFromContext(request.Context())
		if !ok || principal.ID != "account" {
			t.Fatal("principal was not added to the context")
		}
		writer.WriteHeader(http.StatusNoContent)
	})
	request := httptest.NewRequest(http.MethodGet, "/private", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "opaque"})
	response := httptest.NewRecorder()
	middleware.RequireSession(next).ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("status = %d", response.Code)
	}
}

func TestRequireMutationRejectsMismatchedDoubleSubmitToken(t *testing.T) {
	middleware := NewMiddleware(authenticatorStub{}, "session", "csrf")
	request := httptest.NewRequest(http.MethodPost, "/private", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "opaque"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "cookie-token"})
	request.Header.Set("X-CSRF-Token", "different-token")
	response := httptest.NewRecorder()
	middleware.RequireMutation(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("protected handler must not run")
	})).ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("status = %d", response.Code)
	}
}

func TestRequirePermissionAllowsAdminAndExplicitGrant(t *testing.T) {
	for name, principal := range map[string]Principal{
		"admin": {Roles: []string{"admin"}},
		"grant": {Permissions: []string{"projects_manage"}},
	} {
		t.Run(name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/private", nil)
			request = request.WithContext(context.WithValue(request.Context(), principalContextKey{}, principal))
			response := httptest.NewRecorder()
			RequirePermission("projects_manage", http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				writer.WriteHeader(http.StatusNoContent)
			})).ServeHTTP(response, request)
			if response.Code != http.StatusNoContent {
				t.Fatalf("status = %d", response.Code)
			}
		})
	}
}

func TestRequireSessionRejectsInvalidSession(t *testing.T) {
	middleware := NewMiddleware(authenticatorStub{err: errors.New("invalid")}, "session", "csrf")
	request := httptest.NewRequest(http.MethodGet, "/private", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "opaque"})
	response := httptest.NewRecorder()
	middleware.RequireSession(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("protected handler must not run")
	})).ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", response.Code)
	}
}

func TestRequireVerifiedRejectsProvisionalSession(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/private", nil)
	request = request.WithContext(context.WithValue(request.Context(), principalContextKey{}, Principal{
		ID: "account", Verified: false,
	}))
	response := httptest.NewRecorder()
	RequireVerified(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("protected handler must not run for an unverified account")
	})).ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("status = %d", response.Code)
	}
	if !strings.Contains(response.Body.String(), `"code":"email_verification_required"`) {
		t.Fatalf("response = %s", response.Body.String())
	}
}

func TestRequireVerifiedAllowsVerifiedSession(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/private", nil)
	request = request.WithContext(context.WithValue(request.Context(), principalContextKey{}, Principal{
		ID: "account", Verified: true,
	}))
	response := httptest.NewRecorder()
	RequireVerified(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusNoContent)
	})).ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("status = %d", response.Code)
	}
}
