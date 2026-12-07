package avatars

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type repositoryStub struct {
	identifier string
	style      AccountStyle
	err        error
}

func (stub *repositoryStub) FindStyle(_ context.Context, identifier string) (AccountStyle, error) {
	stub.identifier = identifier
	return stub.style, stub.err
}

func TestAvatarUsesStoredStyleAndEscapesInitials(t *testing.T) {
	stub := &repositoryStub{style: AccountStyle{DisplayName: `Admin & User`, Background: "ABCDEF", Color: "123456"}}
	mux := http.NewServeMux()
	NewHandler(stub, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v3/avatars/42?size=999&length=3", nil))
	if recorder.Code != http.StatusOK || stub.identifier != "42" {
		t.Fatalf("status=%d identifier=%s", recorder.Code, stub.identifier)
	}
	body := recorder.Body.String()
	for _, expected := range []string{`width="512"`, `fill="#abcdef"`, `fill="#123456"`, `aria-label="A&amp;U"`} {
		if !strings.Contains(body, expected) {
			t.Fatalf("avatar omitted %s: %s", expected, body)
		}
	}
	if recorder.Header().Get("Content-Type") != "image/svg+xml; charset=utf-8" || recorder.Header().Get("ETag") == "" {
		t.Fatalf("headers=%v", recorder.Header())
	}
}

func TestGeneratedAvatarIsDeterministicAndRejectsBadIdentifier(t *testing.T) {
	stub := &repositoryStub{}
	mux := http.NewServeMux()
	NewHandler(stub, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)
	first := httptest.NewRecorder()
	second := httptest.NewRecorder()
	request := "/api/v3/avatars/generated?name=Aubin+Murhaba&rounded=false"
	mux.ServeHTTP(first, httptest.NewRequest(http.MethodGet, request, nil))
	mux.ServeHTTP(second, httptest.NewRequest(http.MethodGet, request, nil))
	if first.Code != http.StatusOK || first.Body.String() != second.Body.String() || !strings.Contains(first.Body.String(), `rx="0"`) || !strings.Contains(first.Body.String(), `>AM</text>`) {
		t.Fatalf("first=%d %s second=%d %s", first.Code, first.Body.String(), second.Code, second.Body.String())
	}
	invalid := httptest.NewRecorder()
	mux.ServeHTTP(invalid, httptest.NewRequest(http.MethodGet, "/api/v3/avatars/not%20valid", nil))
	if invalid.Code != http.StatusNotFound {
		t.Fatalf("invalid status=%d", invalid.Code)
	}
}
