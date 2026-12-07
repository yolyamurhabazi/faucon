package events

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"lms.local/platform/internal/identity"
)

var identifierPattern = regexp.MustCompile(`^(?:[0-9a-fA-F-]{36}|[A-Za-z0-9][A-Za-z0-9_-]{0,159})$`)

type Handler struct {
	repository Repository
	middleware *identity.Middleware
	logger     *slog.Logger
}

type envelope struct {
	Success bool `json:"success"`
	Data    any  `json:"data,omitempty"`
	Error   any  `json:"error,omitempty"`
	Meta    any  `json:"meta,omitempty"`
}

type reportInput struct {
	Reason  string `json:"reason"`
	Message string `json:"message"`
}

func NewHandler(repository Repository, middleware *identity.Middleware, logger *slog.Logger) *Handler {
	return &Handler{repository: repository, middleware: middleware, logger: logger}
}

func (handler *Handler) RegisterRoutes(mux *http.ServeMux) {
	public := func(next http.HandlerFunc) http.Handler { return next }
	mutation := func(next http.HandlerFunc) http.Handler { return next }
	managedList := func(next http.HandlerFunc) http.Handler { return next }
	managedRead := func(next http.HandlerFunc) http.Handler { return next }
	managedMutation := func(next http.HandlerFunc) http.Handler { return next }
	adminRead := func(next http.HandlerFunc) http.Handler { return next }
	adminMutation := func(next http.HandlerFunc) http.Handler { return next }
	if handler.middleware != nil {
		public = func(next http.HandlerFunc) http.Handler { return handler.middleware.OptionalSession(next) }
		mutation = func(next http.HandlerFunc) http.Handler {
			return handler.middleware.RequireMutation(identity.RequireVerified(next))
		}
		managedList = func(next http.HandlerFunc) http.Handler {
			return handler.middleware.RequireSession(identity.RequireVerified(identity.RequirePermission("panel_events_lists", next)))
		}
		managedRead = func(next http.HandlerFunc) http.Handler {
			return handler.middleware.RequireSession(identity.RequireVerified(identity.RequirePermission("panel_events_create", next)))
		}
		managedMutation = func(next http.HandlerFunc) http.Handler {
			return handler.middleware.RequireMutation(identity.RequireVerified(identity.RequirePermission("panel_events_create", next)))
		}
		adminRead = func(next http.HandlerFunc) http.Handler {
			return handler.middleware.RequireSession(identity.RequireVerified(identity.RequirePermission("admin_events_lists", next)))
		}
		adminMutation = func(next http.HandlerFunc) http.Handler {
			return handler.middleware.RequireMutation(identity.RequireVerified(identity.RequirePermission("admin_events_create", next)))
		}
	}
	mux.Handle("GET /api/v3/events", public(handler.list))
	mux.Handle("GET /api/v3/events/categories", public(handler.categories))
	mux.Handle("GET /api/v3/events/{identifier}", public(handler.show))
	mux.Handle("POST /api/v3/events/{identifier}/reports", mutation(handler.report))
	mux.Handle("GET /api/v3/me/events", managedList(handler.listManaged))
	mux.Handle("POST /api/v3/me/events", managedMutation(handler.createManaged))
	mux.Handle("GET /api/v3/me/events/options", managedRead(handler.authoringOptions))
	mux.Handle("GET /api/v3/me/events/{identifier}/editor", managedRead(handler.showManaged))
	mux.Handle("PATCH /api/v3/me/events/{identifier}/editor", managedMutation(handler.updateManaged))
	mux.Handle("POST /api/v3/me/events/{identifier}/submit", managedMutation(handler.submitManaged))
	mux.Handle("GET /api/v3/admin/events/moderation", adminRead(handler.listModeration))
	mux.Handle("POST /api/v3/admin/events/{identifier}/moderate", adminMutation(handler.moderate))
}

func (handler *Handler) list(writer http.ResponseWriter, request *http.Request) {
	values := request.URL.Query()
	page, err := handler.repository.List(request.Context(), Query{
		Search: values.Get("search"), Type: values.Get("type"), Timing: values.Get("timing"), Category: values.Get("category"),
		Sort: values.Get("sort"), Locale: requestLocale(request), ViewerID: viewerID(request), Page: positiveInteger(values.Get("page")), PerPage: positiveInteger(values.Get("per_page")),
	})
	if handler.writeError(writer, request, "list events", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: page.Items, Meta: map[string]any{"api_version": "v3", "pagination": page.Page}})
}

func (handler *Handler) categories(writer http.ResponseWriter, request *http.Request) {
	items, err := handler.repository.Categories(request.Context(), requestLocale(request), viewerID(request))
	if handler.writeError(writer, request, "list event categories", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: items, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) show(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	if !identifierPattern.MatchString(identifier) {
		writeError(writer, http.StatusNotFound, "event_not_found", "Événement introuvable.")
		return
	}
	item, err := handler.repository.Find(request.Context(), identifier, requestLocale(request), viewerID(request))
	if handler.writeError(writer, request, "show event", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: item, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) report(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !identifierPattern.MatchString(identifier) || uuid.Validate(key) != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "L’identifiant ou la clé d’idempotence est invalide.")
		return
	}
	var input reportInput
	decoder := json.NewDecoder(io.LimitReader(request.Body, 12*1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeError(writer, http.StatusBadRequest, "invalid_json", "Le contenu envoyé est invalide.")
		return
	}
	input.Reason, input.Message = strings.TrimSpace(input.Reason), strings.TrimSpace(input.Message)
	if !validReason(input.Reason) || len([]rune(input.Message)) < 3 || len([]rune(input.Message)) > 2000 {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Sélectionnez un motif et décrivez le problème.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Report(request.Context(), ReportCommand{EventID: identifier, ReporterID: principal.ID, Reason: input.Reason, Message: input.Message, IdempotencyKey: key})
	if handler.writeError(writer, request, "report event", err) {
		return
	}
	status := http.StatusCreated
	if result.Reused {
		status = http.StatusOK
	}
	writeJSON(writer, status, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) writeError(writer http.ResponseWriter, request *http.Request, operation string, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrNotFound):
		writeError(writer, http.StatusNotFound, "event_not_found", "Événement introuvable.")
	case errors.Is(err, ErrBlocked):
		writeError(writer, http.StatusForbidden, "interaction_blocked", "Cette interaction n’est pas autorisée.")
	case errors.Is(err, ErrIdempotencyConflict):
		writeError(writer, http.StatusConflict, "idempotency_conflict", "Cette clé d’idempotence a déjà été utilisée avec un autre contenu.")
	case errors.Is(err, ErrManagedNotFound):
		writeError(writer, http.StatusNotFound, "event_not_found", "Événement introuvable.")
	case errors.Is(err, ErrManagedLocked):
		writeError(writer, http.StatusConflict, "event_locked", "Cet événement ne peut pas être modifié dans son état actuel.")
	case errors.Is(err, ErrManagedIncomplete):
		writeError(writer, http.StatusConflict, "event_incomplete", "Complétez les dates, la catégorie, le billet et le lieu avant la soumission.")
	case errors.Is(err, ErrManagedCategory):
		writeError(writer, http.StatusUnprocessableEntity, "category_not_found", "La catégorie sélectionnée est indisponible.")
	case errors.Is(err, ErrManagedIdempotency):
		writeError(writer, http.StatusConflict, "idempotency_conflict", "Cette clé d’idempotence a déjà été utilisée pour une autre modification.")
	case errors.Is(err, ErrManagedEconomicLocked):
		writeError(writer, http.StatusConflict, "event_economic_configuration_locked", "Les billets ne peuvent plus être réécrits après une réservation ou une vente.")
	case errors.Is(err, ErrModerationState):
		writeError(writer, http.StatusConflict, "event_moderation_state_conflict", "Cet événement n’est plus en attente de modération.")
	default:
		handler.logger.Error(operation, "error", err, "path", request.URL.Path)
		writeError(writer, http.StatusInternalServerError, "internal_error", "Une erreur inattendue est survenue.")
	}
	return true
}

func validReason(value string) bool {
	switch value {
	case "spam", "misleading", "inappropriate", "copyright", "other":
		return true
	default:
		return false
	}
}

func viewerID(request *http.Request) string {
	if principal, ok := identity.PrincipalFromContext(request.Context()); ok {
		return principal.ID
	}
	return ""
}

func requestLocale(request *http.Request) string {
	value := strings.TrimSpace(request.URL.Query().Get("locale"))
	if value == "" {
		value = request.Header.Get("Accept-Language")
	}
	return normalizeLocale(value)
}

func positiveInteger(value string) int {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || parsed < 1 {
		return 0
	}
	return parsed
}

func writeError(writer http.ResponseWriter, status int, code, message string) {
	writeJSON(writer, status, envelope{Success: false, Error: map[string]string{"code": code, "message": message}, Meta: map[string]string{"api_version": "v3"}})
}

func writeJSON(writer http.ResponseWriter, status int, payload envelope) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.Header().Set("Cache-Control", "no-store")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}
