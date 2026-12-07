package learning

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"lms.local/platform/internal/identity"
)

func TestAdminEnrollmentRoutesRequireStrictAdminRole(t *testing.T) {
	repository := &deliveryRepositoryStub{}
	mux := newDeliveryTestMux(repository, identity.Principal{
		ID: "10000000-0000-4000-8000-000000000001", Verified: true,
		Roles: []string{"teacher"}, Permissions: []string{"admin_enrollments"},
	})
	request := httptest.NewRequest(http.MethodGet, "/api/v3/admin/enrollments", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden || repository.adminEnrollmentsRequested {
		t.Fatalf("a non-admin permission must not grant enrollment administration: %d %s", response.Code, response.Body.String())
	}
}

func TestAdminEnrollmentListValidatesAndReturnsSummary(t *testing.T) {
	repository := &deliveryRepositoryStub{}
	mux := newDeliveryTestMux(repository, identity.Principal{ID: "10000000-0000-4000-8000-000000000001", Verified: true, Roles: []string{"admin"}})

	invalid := httptest.NewRequest(http.MethodGet, "/api/v3/admin/enrollments?status=unknown", nil)
	invalid.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	invalidResponse := httptest.NewRecorder()
	mux.ServeHTTP(invalidResponse, invalid)
	if invalidResponse.Code != http.StatusUnprocessableEntity || repository.adminEnrollmentsRequested {
		t.Fatalf("expected invalid filter rejection: %d %s", invalidResponse.Code, invalidResponse.Body.String())
	}

	request := httptest.NewRequest(http.MethodGet, "/api/v3/admin/enrollments?status=active&source=manual", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !repository.adminEnrollmentsRequested || !strings.Contains(response.Body.String(), `"manual":1`) {
		t.Fatalf("expected enrollment list: %d %s", response.Code, response.Body.String())
	}
}

func TestAdminEnrollmentMutationRequiresCSRFAndIdempotency(t *testing.T) {
	repository := &deliveryRepositoryStub{}
	principal := identity.Principal{ID: "10000000-0000-4000-8000-000000000001", Verified: true, Roles: []string{"admin"}}
	mux := newDeliveryTestMux(repository, principal)
	body := `{"course_public_id":"20000000-0000-4000-8000-000000000001","learner_public_id":"30000000-0000-4000-8000-000000000001"}`

	withoutCSRF := httptest.NewRequest(http.MethodPost, "/api/v3/admin/enrollments", strings.NewReader(body))
	withoutCSRF.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	failed := httptest.NewRecorder()
	mux.ServeHTTP(failed, withoutCSRF)
	if failed.Code != http.StatusForbidden || repository.adminEnrollmentMutation != "" {
		t.Fatalf("expected CSRF refusal: %d %s", failed.Code, failed.Body.String())
	}

	withoutKey := adminMutationRequest(http.MethodPost, "/api/v3/admin/enrollments", body, "")
	missing := httptest.NewRecorder()
	mux.ServeHTTP(missing, withoutKey)
	if missing.Code != http.StatusUnprocessableEntity || repository.adminEnrollmentMutation != "" {
		t.Fatalf("expected idempotency validation: %d %s", missing.Code, missing.Body.String())
	}

	valid := adminMutationRequest(http.MethodPost, "/api/v3/admin/enrollments", body, "40000000-0000-4000-8000-000000000001")
	created := httptest.NewRecorder()
	mux.ServeHTTP(created, valid)
	if created.Code != http.StatusCreated || repository.adminEnrollmentMutation != "create" || !strings.Contains(created.Body.String(), `"source_kind":"manual"`) {
		t.Fatalf("expected manual enrollment creation: %d %s", created.Code, created.Body.String())
	}
}

func TestAdminEnrollmentMutationRejectsUnknownFieldsAndSupportsLifecycle(t *testing.T) {
	repository := &deliveryRepositoryStub{}
	mux := newDeliveryTestMux(repository, identity.Principal{ID: "10000000-0000-4000-8000-000000000001", Verified: true, Roles: []string{"admin"}})
	id := "20000000-0000-4000-8000-000000000001"

	unknown := adminMutationRequest(http.MethodPost, "/api/v3/admin/enrollments/"+id+"/revoke", `{"reason":"Fraude confirmée","hidden":true}`, "30000000-0000-4000-8000-000000000001")
	unknownResponse := httptest.NewRecorder()
	mux.ServeHTTP(unknownResponse, unknown)
	if unknownResponse.Code != http.StatusUnprocessableEntity || repository.adminEnrollmentMutation != "" {
		t.Fatalf("expected unknown field rejection: %d %s", unknownResponse.Code, unknownResponse.Body.String())
	}

	cases := []struct{ method, path, body, key, operation string }{
		{http.MethodPost, "/api/v3/admin/enrollments/" + id + "/revoke", `{"reason":"Accès retiré par contrôle"}`, "40000000-0000-4000-8000-000000000001", "revoke"},
		{http.MethodPost, "/api/v3/admin/enrollments/" + id + "/restore", `{}`, "50000000-0000-4000-8000-000000000001", "restore"},
		{http.MethodPatch, "/api/v3/admin/enrollments/" + id + "/access", `{"unlimited":true}`, "60000000-0000-4000-8000-000000000001", "access"},
	}
	for _, item := range cases {
		repository.adminEnrollmentMutation = ""
		request := adminMutationRequest(item.method, item.path, item.body, item.key)
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		if response.Code != http.StatusOK || repository.adminEnrollmentMutation != item.operation {
			t.Fatalf("expected %s lifecycle mutation: %d %s", item.operation, response.Code, response.Body.String())
		}
	}
}

func adminMutationRequest(method, target, body, requestID string) *http.Request {
	request := httptest.NewRequest(method, target, strings.NewReader(body))
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	request.Header.Set("X-CSRF-Token", "csrf-token")
	if requestID != "" {
		request.Header.Set("Idempotency-Key", requestID)
	}
	return request
}
