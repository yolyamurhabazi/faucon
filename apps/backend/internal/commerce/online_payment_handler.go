package commerce

import (
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"lms.local/platform/internal/identity"
)

type OnlinePaymentHandler struct {
	service *OnlinePaymentService
	auth    *identity.Middleware
	logger  *slog.Logger
}

func NewOnlinePaymentHandler(service *OnlinePaymentService, auth *identity.Middleware, logger *slog.Logger) *OnlinePaymentHandler {
	return &OnlinePaymentHandler{service: service, auth: auth, logger: logger}
}
func (handler *OnlinePaymentHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/v3/me/payments/online", handler.auth.RequireSession(identity.RequireVerified(http.HandlerFunc(handler.availability))))
	mux.Handle("POST /api/v3/me/orders/{identifier}/online-payment", handler.auth.RequireMutation(identity.RequireVerified(http.HandlerFunc(handler.initiate))))
	mux.HandleFunc("POST /api/v3/webhooks/payments/{provider}", handler.webhook)
}
func (handler *OnlinePaymentHandler) availability(writer http.ResponseWriter, _ *http.Request) {
	availability := OnlinePaymentAvailability{Enabled: handler.service != nil && handler.service.Enabled()}
	if availability.Enabled {
		availability.Provider = handler.service.provider
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: availability, Meta: map[string]string{"api_version": "v3"}})
}
func (handler *OnlinePaymentHandler) initiate(writer http.ResponseWriter, request *http.Request) {
	identifier, key := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if (!uuidPattern.MatchString(identifier) && !orderReferencePattern.MatchString(identifier)) || !uuidPattern.MatchString(key) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The order and idempotency identifiers must be valid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.service.Initiate(request.Context(), principal.ID, identifier, key)
	if handler.writeError(writer, request, err) {
		return
	}
	writeJSON(writer, http.StatusCreated, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}
func (handler *OnlinePaymentHandler) webhook(writer http.ResponseWriter, request *http.Request) {
	if handler.service == nil || request.PathValue("provider") != handler.service.provider {
		writeError(writer, http.StatusNotFound, "provider_not_found", "Payment provider not found.")
		return
	}
	body, err := io.ReadAll(io.LimitReader(request.Body, 64*1024))
	if err != nil || len(body) == 0 {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The payment event is invalid.")
		return
	}
	timestamp, signature := request.Header.Get("X-LMS-Payment-Timestamp"), request.Header.Get("X-LMS-Payment-Signature")
	if err = handler.service.Verify(timestamp, signature, body, time.Now().UTC()); err != nil {
		writeError(writer, http.StatusUnauthorized, "invalid_signature", "Payment signature is invalid.")
		return
	}
	event, err := decodeOnlineEvent(body)
	if err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The payment event is invalid.")
		return
	}
	result, err := handler.service.Process(request.Context(), event, hashHex(body), hashHex([]byte(signature)))
	if handler.writeError(writer, request, err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}
func (handler *OnlinePaymentHandler) writeError(writer http.ResponseWriter, request *http.Request, err error) bool {
	if err == nil {
		return false
	}
	switch err {
	case ErrNotFound:
		writeError(writer, http.StatusNotFound, "payment_not_found", "Payment resource not found.")
	case ErrPaymentUnavailable:
		writeError(writer, http.StatusServiceUnavailable, "payment_unavailable", "Online payment is not configured.")
	case ErrPaymentState:
		writeError(writer, http.StatusConflict, "payment_state_conflict", "Payment state is inconsistent.")
	case ErrIdempotencyConflict:
		writeError(writer, http.StatusConflict, "idempotency_conflict", "Idempotency key conflict.")
	default:
		handler.logger.Error("online payment", "error", err, "path", request.URL.Path)
		writeError(writer, http.StatusInternalServerError, "internal_error", "An unexpected error occurred.")
	}
	return true
}
