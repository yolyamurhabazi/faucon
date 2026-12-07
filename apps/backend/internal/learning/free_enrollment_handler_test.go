package learning

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"lms.local/platform/internal/identity"
)

func TestFreeEnrollmentRequiresVerifiedMutationAndIdempotency(t *testing.T) {
	repository := &deliveryRepositoryStub{}
	mux := newDeliveryTestMux(repository, identity.Principal{ID: "10000000-0000-4000-8000-000000000001", Verified: true})

	withoutCSRF := httptest.NewRequest(http.MethodPost, "/api/v3/courses/free-course/enroll-free", strings.NewReader(`{}`))
	withoutCSRF.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	failed := httptest.NewRecorder()
	mux.ServeHTTP(failed, withoutCSRF)
	if failed.Code != http.StatusForbidden || repository.freeEnrollmentRequested {
		t.Fatalf("expected CSRF refusal: %d %s", failed.Code, failed.Body.String())
	}

	missingKey := adminMutationRequest(http.MethodPost, "/api/v3/courses/free-course/enroll-free", `{}`, "")
	missingResponse := httptest.NewRecorder()
	mux.ServeHTTP(missingResponse, missingKey)
	if missingResponse.Code != http.StatusUnprocessableEntity || repository.freeEnrollmentRequested {
		t.Fatalf("expected idempotency refusal: %d %s", missingResponse.Code, missingResponse.Body.String())
	}

	request := adminMutationRequest(http.MethodPost, "/api/v3/courses/free-course/enroll-free", `{}`, "20000000-0000-4000-8000-000000000001")
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusCreated || !repository.freeEnrollmentRequested || !strings.Contains(response.Body.String(), `"learning_path":"/course/free-course/learning"`) {
		t.Fatalf("expected free enrollment: %d %s", response.Code, response.Body.String())
	}
}

func TestFreeEnrollmentRejectsUnknownPayloadAndMapsBusinessRules(t *testing.T) {
	repository := &deliveryRepositoryStub{}
	mux := newDeliveryTestMux(repository, identity.Principal{ID: "10000000-0000-4000-8000-000000000001", Verified: true})
	unknown := adminMutationRequest(http.MethodPost, "/api/v3/courses/free-course/enroll-free", `{"price":0}`, "20000000-0000-4000-8000-000000000001")
	unknownResponse := httptest.NewRecorder()
	mux.ServeHTTP(unknownResponse, unknown)
	if unknownResponse.Code != http.StatusUnprocessableEntity || repository.freeEnrollmentRequested {
		t.Fatalf("expected strict empty payload: %d %s", unknownResponse.Code, unknownResponse.Body.String())
	}

	cases := []struct {
		err  error
		code int
		key  string
	}{
		{ErrEnrollmentExists, http.StatusConflict, "30000000-0000-4000-8000-000000000001"},
		{ErrFreeEnrollmentPaid, http.StatusUnprocessableEntity, "30000000-0000-4000-8000-000000000002"},
		{ErrFreeEnrollmentCapacity, http.StatusConflict, "30000000-0000-4000-8000-000000000003"},
		{ErrFreeEnrollmentRequired, http.StatusConflict, "30000000-0000-4000-8000-000000000004"},
		{ErrEnrollmentIdempotency, http.StatusConflict, "30000000-0000-4000-8000-000000000005"},
	}
	for _, item := range cases {
		repository.freeEnrollmentErr = item.err
		request := adminMutationRequest(http.MethodPost, "/api/v3/courses/free-course/enroll-free", `{}`, item.key)
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		if response.Code != item.code {
			t.Fatalf("expected %d for %v, got %d %s", item.code, item.err, response.Code, response.Body.String())
		}
	}
	repository.freeEnrollmentErr = errors.New("database details")
	request := adminMutationRequest(http.MethodPost, "/api/v3/courses/free-course/enroll-free", `{}`, "30000000-0000-4000-8000-000000000006")
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusInternalServerError || strings.Contains(response.Body.String(), "database details") {
		t.Fatalf("internal error leaked details: %d %s", response.Code, response.Body.String())
	}
}
