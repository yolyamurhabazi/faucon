package learning

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"lms.local/platform/internal/identity"
)

type certificateRepositoryStub struct {
	query       CertificateQuery
	accountID   string
	certificate CertificateSummary
	err         error
}

func (stub *certificateRepositoryStub) ListCertificates(_ context.Context, accountID string, query CertificateQuery) (CertificatePage, error) {
	stub.accountID, stub.query = accountID, query
	return CertificatePage{Items: []CertificateSummary{stub.certificate}, Page: PageMetadata{CurrentPage: 1, LastPage: 1, PerPage: 12, Total: 1}}, stub.err
}

func (stub *certificateRepositoryStub) FindCertificate(context.Context, string) (CertificateSummary, error) {
	return stub.certificate, stub.err
}

func newCertificateTestMux(repository CertificateRepository, principal identity.Principal) *http.ServeMux {
	auth := identity.NewMiddleware(deliveryAuthenticatorStub{principal: principal}, "session", "csrf")
	handler := NewCertificateHandler(repository, auth, slog.New(slog.NewTextHandler(io.Discard, nil)))
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)
	return mux
}

func TestCertificateOwnerListRequiresVerifiedSessionAndValidatesFilters(t *testing.T) {
	code := "10000000-0018-4000-8000-000000000001"
	repository := &certificateRepositoryStub{certificate: CertificateSummary{
		PublicID: "20000000-0018-4000-8000-000000000001", VerificationCode: code,
		Kind: "course", Status: "active", Title: "Architecture", LearnerName: "Aubin",
		IssuerName: "Formateur", IssuedAt: time.Now(),
	}}
	mux := newCertificateTestMux(repository, identity.Principal{ID: "30000000-0018-4000-8000-000000000001", Verified: true})

	unauthenticated := httptest.NewRecorder()
	mux.ServeHTTP(unauthenticated, httptest.NewRequest(http.MethodGet, "/api/v3/me/certificates", nil))
	if unauthenticated.Code != http.StatusUnauthorized || repository.accountID != "" {
		t.Fatalf("owner list must require authentication, got %d", unauthenticated.Code)
	}

	request := httptest.NewRequest(http.MethodGet, "/api/v3/me/certificates?kind=course&status=active&search=arch&page=1", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK || repository.accountID == "" || repository.query.Kind != "course" || repository.query.Status != "active" || repository.query.Search != "arch" {
		t.Fatalf("owner list failed: status=%d query=%#v body=%s", response.Code, repository.query, response.Body.String())
	}

	invalid := httptest.NewRequest(http.MethodGet, "/api/v3/me/certificates?kind=unknown", nil)
	invalid.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	invalidResponse := httptest.NewRecorder()
	mux.ServeHTTP(invalidResponse, invalid)
	if invalidResponse.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid filter status=%d body=%s", invalidResponse.Code, invalidResponse.Body.String())
	}
}

func TestCertificatePublicVerificationExposesOnlyCredentialSnapshot(t *testing.T) {
	code := "10000000-0018-4000-8000-000000000001"
	repository := &certificateRepositoryStub{certificate: CertificateSummary{
		PublicID: "20000000-0018-4000-8000-000000000001", VerificationCode: code,
		Kind: "course", Status: "active", Title: "Architecture", LearnerName: "Aubin",
		IssuerName: "Formateur", IssuedAt: time.Now(), VerificationPath: "/certificate_validation/" + code,
	}}
	mux := newCertificateTestMux(repository, identity.Principal{})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v3/certificates/"+code, nil))
	body := response.Body.String()
	if response.Code != http.StatusOK || !strings.Contains(body, `"verification":"public"`) || strings.Contains(strings.ToLower(body), "email") || strings.Contains(strings.ToLower(body), "phone") {
		t.Fatalf("public verification status=%d body=%s", response.Code, body)
	}

	invalid := httptest.NewRecorder()
	mux.ServeHTTP(invalid, httptest.NewRequest(http.MethodGet, "/api/v3/certificates/not-a-uuid", nil))
	if invalid.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid public code status=%d", invalid.Code)
	}

	repository.err = ErrCertificateNotFound
	missing := httptest.NewRecorder()
	mux.ServeHTTP(missing, httptest.NewRequest(http.MethodGet, "/api/v3/certificates/"+code, nil))
	if missing.Code != http.StatusNotFound || !strings.Contains(missing.Body.String(), "certificate_not_found") {
		t.Fatalf("missing certificate status=%d body=%s", missing.Code, missing.Body.String())
	}
}
