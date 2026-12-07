package meetingbookings

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"lms.local/platform/internal/identity"
)

type repositoryStub struct {
	query          Query
	value          Workspace
	access         AccessDetails
	mutation       MutationResult
	err            error
	accessView     string
	accessActor    string
	accessBooking  string
	configureInput ConfigureAccessCommand
	finishInput    FinishCommand
}

type publicRepositoryStub struct {
	*repositoryStub
	availabilityQuery PublicAvailabilityQuery
	availability      PublicAvailability
	reserveCommand    ReserveCommand
	reserveResult     ReserveResult
	publicErr         error
}

func (stub *publicRepositoryStub) Availability(_ context.Context, query PublicAvailabilityQuery) (PublicAvailability, error) {
	stub.availabilityQuery = query
	return stub.availability, stub.publicErr
}

func (stub *publicRepositoryStub) Reserve(_ context.Context, command ReserveCommand) (ReserveResult, error) {
	stub.reserveCommand = command
	return stub.reserveResult, stub.publicErr
}

func (stub *repositoryStub) List(_ context.Context, query Query) (Workspace, error) {
	stub.query = query
	return stub.value, stub.err
}
func (stub *repositoryStub) Access(_ context.Context, actorID, bookingID, view string) (AccessDetails, error) {
	stub.accessActor, stub.accessBooking, stub.accessView = actorID, bookingID, view
	return stub.access, stub.err
}
func (stub *repositoryStub) ConfigureAccess(_ context.Context, command ConfigureAccessCommand) (MutationResult, error) {
	stub.configureInput = command
	return stub.mutation, stub.err
}
func (stub *repositoryStub) Finish(_ context.Context, command FinishCommand) (MutationResult, error) {
	stub.finishInput = command
	return stub.mutation, stub.err
}

type authenticatorStub struct{ principal identity.Principal }

func (stub authenticatorStub) Authenticate(context.Context, string) (identity.Principal, string, error) {
	return stub.principal, "session", nil
}
func (stub authenticatorStub) AuthenticateMutation(context.Context, string, string) (identity.Principal, error) {
	return stub.principal, nil
}

func TestMeetingBookingRoutesRequireVerifiedPermissionAndNormalizeFilters(t *testing.T) {
	accountID := uuid.NewString()
	repository := &repositoryStub{value: Workspace{View: ReservationsView, Items: []Booking{}, Pagination: Pagination{CurrentPage: 1, PerPage: 12, LastPage: 1}}}
	principal := identity.Principal{ID: accountID, Verified: true, ExpiresAt: time.Now().Add(time.Hour), Permissions: []string{reservationsPermission}}
	auth := identity.NewMiddleware(authenticatorStub{principal: principal}, "session", "csrf")
	mux := http.NewServeMux()
	NewHandler(repository, auth, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)

	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v3/me/meeting-bookings/reservations", nil))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous status=%d", response.Code)
	}

	request := httptest.NewRequest(http.MethodGet, "/api/v3/me/meeting-bookings/reservations?status=open&meeting_type=unsafe&from=not-a-date&to=2026-11-30&page=2&per_page=24&search=%20mentor%20", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("authorized status=%d cache=%q body=%s", response.Code, response.Header().Get("Cache-Control"), response.Body.String())
	}
	if repository.query.AccountID != accountID || repository.query.View != ReservationsView || repository.query.Status != "open" || repository.query.MeetingType != "" || repository.query.From != "" || repository.query.To != "2026-11-30" || repository.query.Page != 2 || repository.query.PerPage != 24 || repository.query.Search != "mentor" {
		t.Fatalf("unexpected normalized query %#v", repository.query)
	}
}

func TestMeetingRequestRouteRequiresInstructorPermission(t *testing.T) {
	principal := identity.Principal{ID: uuid.NewString(), Verified: true, ExpiresAt: time.Now().Add(time.Hour), Permissions: []string{reservationsPermission}}
	repository := &repositoryStub{}
	auth := identity.NewMiddleware(authenticatorStub{principal: principal}, "session", "csrf")
	mux := http.NewServeMux()
	NewHandler(repository, auth, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)
	request := httptest.NewRequest(http.MethodGet, "/api/v3/me/meeting-bookings/requests", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("missing instructor permission status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestMeetingAccessURLValidation(t *testing.T) {
	for _, value := range []string{"https://meet.example.test/room", "http://localhost:3000/room", "http://127.0.0.1/room"} {
		if !validMeetingAccessURL(value) {
			t.Fatalf("valid meeting URL rejected: %s", value)
		}
	}
	for _, value := range []string{"http://meet.example.test/room", "javascript:alert(1)", "https://user:pass@example.test/room", "not-a-url"} {
		if validMeetingAccessURL(value) {
			t.Fatalf("unsafe meeting URL accepted: %s", value)
		}
	}
}

func TestPublicMeetingAvailabilityAllowsGuestsAndCarriesOptionalViewer(t *testing.T) {
	accountID := uuid.NewString()
	repository := &publicRepositoryStub{repositoryStub: &repositoryStub{}, availability: PublicAvailability{Instructor: PublicInstructor{Username: "mentor"}, SelectedDate: "2026-11-04", Slots: []PublicSlot{}}}
	principal := identity.Principal{ID: accountID, Verified: true, ExpiresAt: time.Now().Add(time.Hour)}
	auth := identity.NewMiddleware(authenticatorStub{principal: principal}, "session", "csrf")
	mux := http.NewServeMux()
	NewHandler(repository, auth, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)

	guest := httptest.NewRecorder()
	mux.ServeHTTP(guest, httptest.NewRequest(http.MethodGet, "/api/v3/instructors/mentor/meetings?date=unsafe", nil))
	if guest.Code != http.StatusOK || repository.availabilityQuery.Username != "mentor" || repository.availabilityQuery.ViewerID != "" || repository.availabilityQuery.Date != "" {
		t.Fatalf("guest availability status=%d query=%#v body=%s", guest.Code, repository.availabilityQuery, guest.Body.String())
	}

	request := httptest.NewRequest(http.MethodGet, "/api/v3/instructors/mentor/meetings?date=2026-11-04", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "private, no-store" || repository.availabilityQuery.ViewerID != accountID || repository.availabilityQuery.Date != "2026-11-04" {
		t.Fatalf("viewer availability status=%d query=%#v body=%s", response.Code, repository.availabilityQuery, response.Body.String())
	}
}

func TestPublicMeetingReservationRequiresCSRFAndNormalizesCommand(t *testing.T) {
	accountID, slotID, requestID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	repository := &publicRepositoryStub{repositoryStub: &repositoryStub{}, reserveResult: ReserveResult{BookingPublicID: uuid.NewString(), AmountMinor: 4500, Currency: "USD", RedirectTo: "/cart"}}
	principal := identity.Principal{ID: accountID, Verified: true, ExpiresAt: time.Now().Add(time.Hour)}
	auth := identity.NewMiddleware(authenticatorStub{principal: principal}, "session", "csrf")
	mux := http.NewServeMux()
	NewHandler(repository, auth, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)
	payload := `{"slot_public_id":"` + slotID + `","date":"2026-11-04","meeting_type":" ONLINE ","participant_count":2,"description":"  Objectif professionnel  "}`

	for name, configure := range map[string]func(*http.Request){
		"anonymous":    func(*http.Request) {},
		"missing csrf": func(request *http.Request) { request.AddCookie(&http.Cookie{Name: "session", Value: "token"}) },
	} {
		t.Run(name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/api/v3/instructors/mentor/meeting-bookings", strings.NewReader(payload))
			request.Header.Set("Idempotency-Key", requestID)
			configure(request)
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, request)
			if response.Code != http.StatusForbidden {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
		})
	}

	request := httptest.NewRequest(http.MethodPost, "/api/v3/instructors/mentor/meeting-bookings", strings.NewReader(payload))
	request.Header.Set("Idempotency-Key", requestID)
	request.Header.Set("X-CSRF-Token", "csrf-token")
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusCreated || !strings.Contains(response.Body.String(), `"amount_minor":4500`) {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	command := repository.reserveCommand
	if command.ActorID != accountID || command.Username != "mentor" || command.SlotID != slotID || command.Date != "2026-11-04" || command.MeetingType != "online" || command.ParticipantCount != 2 || command.Description != "Objectif professionnel" || command.IdempotencyKey != requestID {
		t.Fatalf("unexpected reserve command %#v", command)
	}
}
