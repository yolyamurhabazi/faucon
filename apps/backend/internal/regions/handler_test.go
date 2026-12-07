package regions

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type repositoryStub struct{ identifier string }

func (stub *repositoryStub) Countries(context.Context) ([]Region, error) {
	return []Region{{PublicID: "11111111-1111-4111-8111-111111111111", Type: "country", Title: "Congo", CreatedAt: "2026-01-01T00:00:00Z"}}, nil
}
func (stub *repositoryStub) Provinces(_ context.Context, identifier string) ([]Region, error) {
	stub.identifier = identifier
	return []Region{}, nil
}
func (stub *repositoryStub) Cities(context.Context, string) ([]Region, error) { return []Region{}, nil }
func (stub *repositoryStub) Districts(context.Context, string) ([]Region, error) {
	return []Region{}, nil
}

func TestRegionRoutesReturnPublicEnvelopeAndValidateParent(t *testing.T) {
	stub := &repositoryStub{}
	mux := http.NewServeMux()
	NewHandler(stub, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)
	countries := httptest.NewRecorder()
	mux.ServeHTTP(countries, httptest.NewRequest(http.MethodGet, "/api/v3/regions/countries", nil))
	if countries.Code != http.StatusOK || !strings.Contains(countries.Body.String(), `"title":"Congo"`) {
		t.Fatalf("countries status=%d body=%s", countries.Code, countries.Body.String())
	}
	provinces := httptest.NewRecorder()
	mux.ServeHTTP(provinces, httptest.NewRequest(http.MethodGet, "/api/v3/regions/countries/42/provinces", nil))
	if provinces.Code != http.StatusOK || stub.identifier != "42" {
		t.Fatalf("provinces status=%d identifier=%s", provinces.Code, stub.identifier)
	}
	invalid := httptest.NewRecorder()
	mux.ServeHTTP(invalid, httptest.NewRequest(http.MethodGet, "/api/v3/regions/countries/bad%20id/provinces", nil))
	if invalid.Code != http.StatusNotFound {
		t.Fatalf("invalid status=%d", invalid.Code)
	}
	malformedUUID := httptest.NewRecorder()
	mux.ServeHTTP(malformedUUID, httptest.NewRequest(http.MethodGet, "/api/v3/regions/countries/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/provinces", nil))
	if malformedUUID.Code != http.StatusNotFound {
		t.Fatalf("malformed UUID status=%d", malformedUUID.Code)
	}
}
