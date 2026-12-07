package iprestrictions

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestResolverIgnoresForwardedHeadersFromUntrustedPeer(t *testing.T) {
	resolver, err := NewResolver(nil, "X-Country-Code")
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = "203.0.113.8:1234"
	request.Header.Set("X-Forwarded-For", "198.51.100.4")
	request.Header.Set("X-Country-Code", "CD")
	client := resolver.Resolve(request)
	if client.Address.String() != "203.0.113.8" || client.Country != "" {
		t.Fatalf("untrusted headers affected resolution: %#v", client)
	}
}

func TestResolverUsesRightmostUntrustedAddressAndTrustedCountry(t *testing.T) {
	resolver, err := NewResolver([]string{"127.0.0.1/32", "10.0.0.0/8"}, "X-Country-Code")
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = "127.0.0.1:1234"
	request.Header.Set("X-Forwarded-For", "192.0.2.99, 198.51.100.20, 10.0.0.2")
	request.Header.Set("X-Country-Code", "cd")
	client := resolver.Resolve(request)
	if client.Address.String() != "198.51.100.20" || client.Country != "CD" {
		t.Fatalf("unexpected trusted resolution: %#v", client)
	}
}

func TestTrustedPeerWithoutForwardedAddressIsNotMistakenForClient(t *testing.T) {
	resolver, _ := NewResolver([]string{"127.0.0.1/32"}, "")
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = "127.0.0.1:1234"
	if client := resolver.Resolve(request); client.Address.IsValid() {
		t.Fatalf("expected unknown client, got %s", client.Address)
	}
}

func TestNormalizeLegacyWildcardRange(t *testing.T) {
	value, err := normalizeRule("ip_range", "203.0.*.*")
	if err != nil {
		t.Fatal(err)
	}
	if value != "203.0.0.0/16" {
		t.Fatalf("expected normalized /16, got %s", value)
	}
}

func TestGuardCombinesRulesWithORSemantics(t *testing.T) {
	repository := &guardRepository{rules: []Rule{{PublicID: "one", Type: "full_ip", Value: "203.0.113.9", Reason: "test", Active: true}, {PublicID: "two", Type: "full_ip", Value: "198.51.100.1", Reason: "test", Active: true}}}
	resolver, _ := NewResolver(nil, "")
	guard, err := NewGuard(context.Background(), repository, resolver, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	next := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) { writer.WriteHeader(http.StatusNoContent) })
	request := httptest.NewRequest(http.MethodGet, "/api/v3/courses", nil)
	request.RemoteAddr = "203.0.113.9:4444"
	response := httptest.NewRecorder()
	guard.Middleware(next).ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("first matching rule must block even when the last rule does not, got %d", response.Code)
	}

	request = httptest.NewRequest(http.MethodGet, "/api/v3/admin/ip-restrictions", nil)
	request.RemoteAddr = "203.0.113.9:4444"
	response = httptest.NewRecorder()
	guard.Middleware(next).ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("recovery administration route must remain reachable, got %d", response.Code)
	}
}

type guardRepository struct{ rules []Rule }

func (repository *guardRepository) Active(context.Context) ([]Rule, error) {
	return repository.rules, nil
}
func (*guardRepository) List(context.Context, Query) (Page, error) { return Page{}, nil }
func (*guardRepository) Create(context.Context, CreateCommand) (MutationReceipt, error) {
	return MutationReceipt{}, nil
}
func (*guardRepository) Update(context.Context, UpdateCommand) (MutationReceipt, error) {
	return MutationReceipt{}, nil
}
func (*guardRepository) Delete(context.Context, DeleteCommand) (DeleteReceipt, error) {
	return DeleteReceipt{}, nil
}
