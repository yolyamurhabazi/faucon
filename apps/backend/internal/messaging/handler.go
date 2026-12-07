package messaging

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"lms.local/platform/internal/identity"
)

const messagingPermission = "panel_professional_messages"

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

type sendInput struct {
	Body            string `json:"body"`
	ReplyToID       string `json:"reply_to_public_id"`
	ReplyToLegacyID *int64 `json:"reply_to_legacy_id"`
}

type preferenceInput struct {
	Muted    *bool `json:"muted"`
	Archived *bool `json:"archived"`
}

func NewHandler(repository Repository, auth *identity.Middleware, logger *slog.Logger) *Handler {
	return &Handler{repository: repository, auth: auth, logger: logger}
}

func (handler *Handler) RegisterRoutes(mux *http.ServeMux) {
	read := func(next http.HandlerFunc) http.Handler {
		return handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission(messagingPermission, next)))
	}
	mutate := func(next http.HandlerFunc) http.Handler {
		return handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission(messagingPermission, next)))
	}
	mux.Handle("GET /api/v3/me/conversations", read(handler.workspace))
	mux.Handle("GET /api/v3/me/conversations/unread-count", read(handler.unreadCount))
	mux.Handle("GET /api/v3/me/conversations/recipients", read(handler.recipients))
	mux.Handle("POST /api/v3/me/conversations/read-all", mutate(handler.readAll))
	mux.Handle("POST /api/v3/me/messaging/contacts/{recipient}/conversation", mutate(handler.start))
	mux.Handle("GET /api/v3/me/conversations/{conversation}", read(handler.show))
	mux.Handle("GET /api/v3/me/conversations/{conversation}/search", read(handler.search))
	mux.Handle("POST /api/v3/me/conversations/{conversation}/read", mutate(handler.read))
	mux.Handle("PATCH /api/v3/me/conversations/{conversation}/preferences", mutate(handler.preferences))
	mux.Handle("POST /api/v3/me/conversations/{conversation}/messages", mutate(handler.send))
}

func (handler *Handler) workspace(writer http.ResponseWriter, request *http.Request) {
	principal, _ := identity.PrincipalFromContext(request.Context())
	workspace, err := handler.repository.Workspace(request.Context(), principal.ID, strings.TrimSpace(request.URL.Query().Get("active")), strings.TrimSpace(request.URL.Query().Get("cursor")), positiveInteger(request.URL.Query().Get("limit")))
	if handler.writeError(writer, request, "load messaging workspace", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: workspace, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) show(writer http.ResponseWriter, request *http.Request) {
	conversationID := strings.TrimSpace(request.PathValue("conversation"))
	if !validUUID(conversationID) {
		writeError(writer, http.StatusNotFound, "conversation_not_found", "Conversation not found.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	conversation, err := handler.repository.Conversation(request.Context(), principal.ID, conversationID, strings.TrimSpace(request.URL.Query().Get("before")), positiveInteger(request.URL.Query().Get("limit")))
	if handler.writeError(writer, request, "load conversation", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: conversation, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) unreadCount(writer http.ResponseWriter, request *http.Request) {
	principal, _ := identity.PrincipalFromContext(request.Context())
	total, err := handler.repository.UnreadCount(request.Context(), principal.ID)
	if handler.writeError(writer, request, "count unread messages", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: map[string]int{"unread": total}, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) recipients(writer http.ResponseWriter, request *http.Request) {
	search := strings.TrimSpace(request.URL.Query().Get("search"))
	if len([]rune(search)) < 2 || len([]rune(search)) > 80 {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Search must contain between 2 and 80 characters.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	page, err := handler.repository.Recipients(request.Context(), principal.ID, search, positiveInteger(request.URL.Query().Get("limit")))
	if handler.writeError(writer, request, "search messaging recipients", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: page, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) start(writer http.ResponseWriter, request *http.Request) {
	recipient := strings.TrimSpace(request.PathValue("recipient"))
	if len(recipient) == 0 || len(recipient) > 120 {
		writeError(writer, http.StatusNotFound, "recipient_not_found", "Recipient not found.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	conversation, err := handler.repository.StartDirect(request.Context(), principal.ID, recipient)
	if handler.writeError(writer, request, "start direct conversation", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: conversation, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) send(writer http.ResponseWriter, request *http.Request) {
	conversationID := strings.TrimSpace(request.PathValue("conversation"))
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !validUUID(conversationID) || !validUUID(key) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Conversation and idempotency identifiers must be valid UUIDs.")
		return
	}
	var input sendInput
	if !decodeJSON(writer, request, 16*1024, &input) {
		return
	}
	input.Body, input.ReplyToID = strings.TrimSpace(input.Body), strings.TrimSpace(input.ReplyToID)
	if input.Body == "" || len([]rune(input.Body)) > 10000 || (input.ReplyToID != "" && !validUUID(input.ReplyToID)) || (input.ReplyToLegacyID != nil && *input.ReplyToLegacyID < 1) || (input.ReplyToID != "" && input.ReplyToLegacyID != nil) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Message content is invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Send(request.Context(), SendCommand{ConversationID: conversationID, SenderID: principal.ID, Body: input.Body, ReplyToID: input.ReplyToID, ReplyToLegacyID: input.ReplyToLegacyID, IdempotencyKey: key})
	if handler.writeError(writer, request, "send professional message", err) {
		return
	}
	status := http.StatusCreated
	if result.Reused {
		status = http.StatusOK
	}
	writeJSON(writer, status, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) read(writer http.ResponseWriter, request *http.Request) {
	handler.markRead(writer, request, false)
}

func (handler *Handler) readAll(writer http.ResponseWriter, request *http.Request) {
	handler.markRead(writer, request, true)
}

func (handler *Handler) markRead(writer http.ResponseWriter, request *http.Request, all bool) {
	principal, _ := identity.PrincipalFromContext(request.Context())
	var err error
	if all {
		err = handler.repository.MarkAllRead(request.Context(), principal.ID)
	} else {
		conversationID := strings.TrimSpace(request.PathValue("conversation"))
		if !validUUID(conversationID) {
			writeError(writer, http.StatusNotFound, "conversation_not_found", "Conversation not found.")
			return
		}
		err = handler.repository.MarkRead(request.Context(), principal.ID, conversationID)
	}
	if handler.writeError(writer, request, "mark professional messages read", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: map[string]bool{"read": true}, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) preferences(writer http.ResponseWriter, request *http.Request) {
	conversationID := strings.TrimSpace(request.PathValue("conversation"))
	if !validUUID(conversationID) {
		writeError(writer, http.StatusNotFound, "conversation_not_found", "Conversation not found.")
		return
	}
	var input preferenceInput
	if !decodeJSON(writer, request, 4*1024, &input) {
		return
	}
	if input.Muted == nil && input.Archived == nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "At least one preference is required.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	conversation, err := handler.repository.UpdatePreferences(request.Context(), principal.ID, conversationID, PreferenceCommand{Muted: input.Muted, Archived: input.Archived})
	if handler.writeError(writer, request, "update conversation preferences", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: conversation, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) search(writer http.ResponseWriter, request *http.Request) {
	conversationID := strings.TrimSpace(request.PathValue("conversation"))
	search := strings.TrimSpace(request.URL.Query().Get("search"))
	if !validUUID(conversationID) {
		writeError(writer, http.StatusNotFound, "conversation_not_found", "Conversation not found.")
		return
	}
	if len([]rune(search)) < 2 || len([]rune(search)) > 120 {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Search must contain between 2 and 120 characters.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	messages, err := handler.repository.SearchMessages(request.Context(), principal.ID, conversationID, search, positiveInteger(request.URL.Query().Get("limit")))
	if handler.writeError(writer, request, "search conversation messages", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: map[string]any{"messages": messages}, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) writeError(writer http.ResponseWriter, request *http.Request, operation string, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrConversationNotFound):
		writeError(writer, http.StatusNotFound, "conversation_not_found", "Conversation not found.")
	case errors.Is(err, ErrRecipientNotFound):
		writeError(writer, http.StatusNotFound, "recipient_not_found", "Recipient not found.")
	case errors.Is(err, ErrMessageNotFound):
		writeError(writer, http.StatusUnprocessableEntity, "message_not_found", "The replied message was not found in this conversation.")
	case errors.Is(err, ErrBlocked):
		writeError(writer, http.StatusForbidden, "messaging_blocked", "Messaging is unavailable between these accounts.")
	case errors.Is(err, ErrCannotMessage):
		writeError(writer, http.StatusForbidden, "messaging_relationship_required", "An established professional relationship is required.")
	case errors.Is(err, ErrInvalidCursor):
		writeError(writer, http.StatusUnprocessableEntity, "cursor_invalid", "The pagination cursor is invalid.")
	default:
		handler.logger.Error(operation, "error", err, "method", request.Method, "path", request.URL.Path)
		writeError(writer, http.StatusInternalServerError, "internal_error", "An unexpected error occurred.")
	}
	return true
}

func decodeJSON(writer http.ResponseWriter, request *http.Request, limit int64, destination any) bool {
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

func positiveInteger(value string) int {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || parsed < 1 {
		return 0
	}
	return parsed
}

func validUUID(value string) bool {
	_, err := uuid.Parse(value)
	return err == nil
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
