package relationships

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"lms.local/platform/internal/identity"
)

const networkPermission = "panel_professional_network"

type Handler struct {
	repository Repository
	auth       *identity.Middleware
	logger     *slog.Logger
}

type envelope struct {
	Success bool `json:"success"`
	Data    any  `json:"data,omitempty"`
	Error   any  `json:"error,omitempty"`
	Meta    any  `json:"meta,omitempty"`
}

type decisionInput struct {
	Action string `json:"action"`
}
type blockInput struct {
	Reason string `json:"reason"`
}

func NewHandler(repository Repository, auth *identity.Middleware, logger *slog.Logger) *Handler {
	return &Handler{repository: repository, auth: auth, logger: logger}
}

func (handler *Handler) RegisterRoutes(mux *http.ServeMux) {
	read := func(next http.HandlerFunc) http.Handler {
		return handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission(networkPermission, next)))
	}
	mutate := func(next http.HandlerFunc) http.Handler {
		return handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission(networkPermission, next)))
	}
	mux.Handle("GET /api/v3/me/network", read(handler.workspace))
	mux.Handle("POST /api/v3/me/network/connections/{accountID}", mutate(handler.requestConnection))
	mux.Handle("POST /api/v3/me/network/connections/{connectionID}/respond", mutate(handler.respond))
	mux.Handle("DELETE /api/v3/me/network/connections/{connectionID}", mutate(handler.disconnect))
	mux.Handle("POST /api/v3/me/network/follows/{accountID}", mutate(handler.follow))
	mux.Handle("POST /api/v3/me/network/blocks/{accountID}", mutate(handler.block))
	mux.Handle("DELETE /api/v3/me/network/blocks/{accountID}", mutate(handler.unblock))
}

func (handler *Handler) workspace(writer http.ResponseWriter, request *http.Request) {
	principal, _ := identity.PrincipalFromContext(request.Context())
	workspace, err := handler.repository.Load(request.Context(), principal.ID)
	if err != nil {
		handler.internal(writer, request, "load professional network", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: workspace, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) requestConnection(writer http.ResponseWriter, request *http.Request) {
	handler.targetMutation(writer, request, "accountID", func(actor, target, key string) (Action, error) {
		return handler.repository.Request(request.Context(), actor, target, key)
	}, true)
}

func (handler *Handler) respond(writer http.ResponseWriter, request *http.Request) {
	connectionID, ok := identifier(writer, request.PathValue("connectionID"))
	if !ok {
		return
	}
	key, ok := idempotency(writer, request)
	if !ok {
		return
	}
	var input decisionInput
	if !decode(writer, request, 2048, &input) {
		return
	}
	input.Action = strings.TrimSpace(input.Action)
	if input.Action != "accept" && input.Action != "decline" {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Connection decision is invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	action, err := handler.repository.Respond(request.Context(), principal.ID, connectionID, input.Action, key)
	handler.writeAction(writer, request, action, err, false)
}

func (handler *Handler) disconnect(writer http.ResponseWriter, request *http.Request) {
	connectionID, ok := identifier(writer, request.PathValue("connectionID"))
	if !ok {
		return
	}
	key, ok := idempotency(writer, request)
	if !ok {
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	action, err := handler.repository.Disconnect(request.Context(), principal.ID, connectionID, key)
	handler.writeAction(writer, request, action, err, false)
}

func (handler *Handler) follow(writer http.ResponseWriter, request *http.Request) {
	handler.targetMutation(writer, request, "accountID", func(actor, target, key string) (Action, error) {
		return handler.repository.ToggleFollow(request.Context(), actor, target, key)
	}, false)
}

func (handler *Handler) block(writer http.ResponseWriter, request *http.Request) {
	target, ok := identifier(writer, request.PathValue("accountID"))
	if !ok {
		return
	}
	key, ok := idempotency(writer, request)
	if !ok {
		return
	}
	var input blockInput
	if !decode(writer, request, 4096, &input) {
		return
	}
	input.Reason = strings.TrimSpace(input.Reason)
	if len([]rune(input.Reason)) > 1000 {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Block reason is too long.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	action, err := handler.repository.Block(request.Context(), principal.ID, target, input.Reason, key)
	handler.writeAction(writer, request, action, err, false)
}

func (handler *Handler) unblock(writer http.ResponseWriter, request *http.Request) {
	handler.targetMutation(writer, request, "accountID", func(actor, target, key string) (Action, error) {
		return handler.repository.Unblock(request.Context(), actor, target, key)
	}, false)
}

func (handler *Handler) targetMutation(writer http.ResponseWriter, request *http.Request, pathKey string, operation func(string, string, string) (Action, error), createdStatus bool) {
	target, ok := identifier(writer, request.PathValue(pathKey))
	if !ok {
		return
	}
	key, ok := idempotency(writer, request)
	if !ok {
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	action, err := operation(principal.ID, target, key)
	handler.writeAction(writer, request, action, err, createdStatus)
}

func (handler *Handler) writeAction(writer http.ResponseWriter, request *http.Request, action Action, err error, createdStatus bool) {
	if err != nil {
		switch {
		case errors.Is(err, ErrNotFound):
			writeError(writer, http.StatusNotFound, "relationship_not_found", "Relationship resource not found.")
		case errors.Is(err, ErrBlocked):
			writeError(writer, http.StatusForbidden, "relationship_blocked", "This relationship is blocked.")
		case errors.Is(err, ErrSelf):
			writeError(writer, http.StatusUnprocessableEntity, "self_relationship", "You cannot perform this action on your own account.")
		case errors.Is(err, ErrIdempotencyConflict):
			writeError(writer, http.StatusConflict, "idempotency_conflict", "This idempotency key was already used for another request.")
		default:
			handler.internal(writer, request, "mutate professional relationship", err)
		}
		return
	}
	status := http.StatusOK
	if createdStatus && action.Created && !action.Reused {
		status = http.StatusCreated
	}
	writeJSON(writer, status, envelope{Success: true, Data: action, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) internal(writer http.ResponseWriter, request *http.Request, operation string, err error) {
	handler.logger.Error(operation, "error", err, "method", request.Method, "path", request.URL.Path)
	writeError(writer, http.StatusInternalServerError, "internal_error", "An unexpected error occurred.")
}

func identifier(writer http.ResponseWriter, value string) (string, bool) {
	value = strings.TrimSpace(value)
	if _, err := uuid.Parse(value); err != nil {
		writeError(writer, http.StatusNotFound, "relationship_not_found", "Relationship resource not found.")
		return "", false
	}
	return value, true
}

func idempotency(writer http.ResponseWriter, request *http.Request) (string, bool) {
	value := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if _, err := uuid.Parse(value); err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "idempotency_key_required", "A UUID idempotency key is required.")
		return "", false
	}
	return value, true
}

func decode(writer http.ResponseWriter, request *http.Request, limit int64, destination any) bool {
	decoder := json.NewDecoder(io.LimitReader(request.Body, limit))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The request payload is invalid.")
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The request payload must contain one JSON object.")
		return false
	}
	return true
}

func writeError(writer http.ResponseWriter, status int, code, message string) {
	writeJSON(writer, status, envelope{Success: false, Error: map[string]string{"code": code, "message": message}, Meta: map[string]string{"api_version": "v3"}})
}

func writeJSON(writer http.ResponseWriter, status int, payload envelope) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.Header().Set("Cache-Control", "private, no-store")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}
