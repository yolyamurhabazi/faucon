package instructorapplications

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"lms.local/platform/internal/identity"
)

func (handler *Handler) registerAdministrationRoutes(mux *http.ServeMux) {
	read := func(next http.Handler) http.Handler {
		return handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission("admin_become_instructors_list", next)))
	}
	mutation := func(permission string, next http.Handler) http.Handler {
		return handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission(permission, next)))
	}
	mux.Handle("GET /api/v3/admin/instructor-applications", read(http.HandlerFunc(handler.adminList)))
	mux.Handle("GET /api/v3/admin/instructor-applications/{applicationID}", read(http.HandlerFunc(handler.adminShow)))
	mux.Handle("GET /api/v3/admin/instructor-applications/{applicationID}/files/{fileID}", read(http.HandlerFunc(handler.adminFile)))
	mux.Handle("POST /api/v3/admin/instructor-applications/{applicationID}/accept", mutation("admin_users_edit", http.HandlerFunc(handler.adminAccept)))
	mux.Handle("POST /api/v3/admin/instructor-applications/{applicationID}/request-changes", mutation("admin_become_instructors_reject", http.HandlerFunc(handler.adminRequestChanges)))
	mux.Handle("POST /api/v3/admin/instructor-applications/{applicationID}/reject", mutation("admin_become_instructors_reject", http.HandlerFunc(handler.adminReject)))
}

func (handler *Handler) adminList(writer http.ResponseWriter, request *http.Request) {
	query := ReviewQuery{
		Search:        strings.TrimSpace(request.URL.Query().Get("search")),
		Status:        strings.TrimSpace(request.URL.Query().Get("status")),
		RequestedRole: strings.TrimSpace(request.URL.Query().Get("role")),
		Page:          positiveInteger(request.URL.Query().Get("page"), 1),
		PerPage:       positiveInteger(request.URL.Query().Get("per_page"), 12),
	}
	if utf8.RuneCountInString(query.Search) > 160 || !allowedReviewStatus(query.Status) || (query.RequestedRole != "" && query.RequestedRole != "teacher" && query.RequestedRole != "organization") || query.Page < 1 || query.PerPage < 1 || query.PerPage > 50 {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les filtres de modération sont invalides.")
		return
	}
	page, err := handler.administration.ListForReview(request.Context(), query, request.Header.Get("Accept-Language"))
	if handler.adminError(writer, request, "list instructor applications", err) {
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: page.Items, Meta: map[string]any{"api_version": "v3", "pagination": page.Page, "permissions": map[string]bool{"accept": principal.HasPermission("admin_users_edit"), "review": principal.HasPermission("admin_become_instructors_reject")}}})
}

func (handler *Handler) adminShow(writer http.ResponseWriter, request *http.Request) {
	applicationID, ok := reviewIdentifier(writer, request.PathValue("applicationID"))
	if !ok {
		return
	}
	item, err := handler.administration.ReviewApplication(request.Context(), applicationID, request.Header.Get("Accept-Language"))
	if handler.adminError(writer, request, "show instructor application", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: item, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) adminAccept(writer http.ResponseWriter, request *http.Request) {
	handler.adminDecision(writer, request, "accept")
}

func (handler *Handler) adminRequestChanges(writer http.ResponseWriter, request *http.Request) {
	handler.adminDecision(writer, request, "request_changes")
}

func (handler *Handler) adminReject(writer http.ResponseWriter, request *http.Request) {
	handler.adminDecision(writer, request, "reject")
}

func (handler *Handler) adminDecision(writer http.ResponseWriter, request *http.Request, decision string) {
	applicationID, ok := reviewIdentifier(writer, request.PathValue("applicationID"))
	if !ok {
		return
	}
	key, ok := idempotencyKey(writer, request)
	if !ok {
		return
	}
	var input struct {
		Version int64  `json:"version"`
		Note    string `json:"note"`
	}
	if !decodeJSON(writer, request, 8*1024, &input) {
		return
	}
	input.Note = strings.TrimSpace(input.Note)
	if input.Version < 1 || utf8.RuneCountInString(input.Note) > 2000 || ((decision == "reject" || decision == "request_changes") && input.Note == "") {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La version est obligatoire et un motif de 2 000 caractères maximum est requis pour cette décision.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	receipt, err := handler.administration.Decide(request.Context(), ReviewCommand{ActorID: principal.ID, ApplicationID: applicationID, IdempotencyKey: key, Decision: decision, Note: input.Note, ExpectedVersion: input.Version}, request.Header.Get("Accept-Language"))
	if handler.adminError(writer, request, "decide instructor application", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: receipt, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) adminFile(writer http.ResponseWriter, request *http.Request) {
	applicationID, ok := reviewIdentifier(writer, request.PathValue("applicationID"))
	if !ok {
		return
	}
	fileID, ok := reviewIdentifier(writer, request.PathValue("fileID"))
	if !ok {
		return
	}
	if handler.privateFiles == nil {
		writeError(writer, http.StatusServiceUnavailable, "file_delivery_unavailable", "La consultation sécurisée du document est indisponible.")
		return
	}
	metadata, err := handler.administration.ResolvePrivateFile(request.Context(), applicationID, fileID)
	if handler.adminError(writer, request, "resolve instructor application file", err) {
		return
	}
	if metadata.MIMEType != "application/pdf" && metadata.MIMEType != "image/jpeg" && metadata.MIMEType != "image/png" {
		writeError(writer, http.StatusUnprocessableEntity, "file_type_invalid", "Le type réel du document privé n’est pas autorisé.")
		return
	}
	file, err := handler.privateFiles.Open(request.Context(), metadata.StoragePath)
	if handler.adminError(writer, request, "open instructor application file", err) {
		return
	}
	defer file.Close()
	disposition := mime.FormatMediaType("inline", map[string]string{"filename": metadata.OriginalName})
	writer.Header().Set("Content-Type", metadata.MIMEType)
	writer.Header().Set("Content-Disposition", disposition)
	writer.Header().Set("Content-Length", strconv.FormatInt(metadata.SizeBytes, 10))
	writer.Header().Set("Cache-Control", "private, no-store")
	writer.Header().Set("X-Content-Type-Options", "nosniff")
	writer.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'")
	writer.WriteHeader(http.StatusOK)
	if _, err = io.Copy(writer, file); err != nil {
		handler.logger.Warn("stream instructor application file", "error", err, "request_id", request.Header.Get("X-Request-ID"))
	}
}

func (handler *Handler) adminError(writer http.ResponseWriter, request *http.Request, operation string, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrFileNotFound):
		writeError(writer, http.StatusNotFound, "not_found", "Candidature ou document introuvable.")
	case errors.Is(err, ErrVersionConflict):
		writeError(writer, http.StatusConflict, "version_conflict", "La candidature a été modifiée. Actualisez la page.")
	case errors.Is(err, ErrStateConflict):
		writeError(writer, http.StatusConflict, "invalid_transition", "Cette candidature ne peut plus recevoir cette décision.")
	case errors.Is(err, ErrRoleUnavailable):
		writeError(writer, http.StatusConflict, "role_unavailable", "Le rôle demandé n’est pas disponible dans la configuration actuelle.")
	case errors.Is(err, ErrSelfReview):
		writeError(writer, http.StatusConflict, "self_review", "Vous ne pouvez pas évaluer votre propre candidature.")
	case errors.Is(err, ErrIdempotencyConflict):
		writeError(writer, http.StatusConflict, "idempotency_conflict", "Cette clé d’idempotence est déjà utilisée.")
	case errors.Is(err, ErrIdempotencyBusy):
		writeError(writer, http.StatusConflict, "mutation_in_progress", "Cette décision est déjà en cours.")
	default:
		handler.internalError(writer, request, operation, err)
	}
	return true
}

func reviewIdentifier(writer http.ResponseWriter, value string) (string, bool) {
	value = strings.ToLower(strings.TrimSpace(value))
	if uuid.Validate(value) != nil {
		writeError(writer, http.StatusNotFound, "not_found", "Candidature introuvable.")
		return "", false
	}
	return value, true
}

func positiveInteger(value string, fallback int) int {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0
	}
	return parsed
}

func allowedReviewStatus(value string) bool {
	switch value {
	case "", "draft", "pending", "pending_pay_package", "changes_requested", "accepted", "rejected", "withdrawn":
		return true
	default:
		return false
	}
}
