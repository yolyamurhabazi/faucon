package learning

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"lms.local/platform/internal/identity"
)

// CertificateHandler exposes owner-scoped certificate lists and a deliberately
// small public verification record. The repository DTO contains immutable
// display snapshots only; private account fields never cross this boundary.
type CertificateHandler struct {
	repository CertificateRepository
	auth       *identity.Middleware
	logger     *slog.Logger
}

func NewCertificateHandler(repository CertificateRepository, auth *identity.Middleware, logger *slog.Logger) *CertificateHandler {
	return &CertificateHandler{repository: repository, auth: auth, logger: logger}
}

func (handler *CertificateHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/v3/me/certificates", handler.auth.RequireSession(identity.RequireVerified(http.HandlerFunc(handler.list))))
	mux.HandleFunc("GET /api/v3/certificates/{code}", handler.show)
}

func (handler *CertificateHandler) list(writer http.ResponseWriter, request *http.Request) {
	values := request.URL.Query()
	kind := strings.TrimSpace(values.Get("kind"))
	if kind != "" && kind != "course" && kind != "quiz" && kind != "bundle" {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The certificate kind is invalid.")
		return
	}
	status := strings.TrimSpace(values.Get("status"))
	if status != "" && status != "active" && status != "revoked" {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The certificate status is invalid.")
		return
	}
	search := strings.TrimSpace(values.Get("search"))
	if len([]rune(search)) > 255 {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The search value is too long.")
		return
	}

	principal, _ := identity.PrincipalFromContext(request.Context())
	page, err := handler.repository.ListCertificates(request.Context(), principal.ID, CertificateQuery{
		Kind: kind, Status: status, Search: search,
		Page: positiveInteger(values.Get("page")), PerPage: positiveInteger(values.Get("per_page")),
	})
	if err != nil {
		handler.internalError(writer, request, "list certificates", err)
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: page.Items, Meta: map[string]any{
		"api_version": "v3", "pagination": page.Page,
	}})
}

func (handler *CertificateHandler) show(writer http.ResponseWriter, request *http.Request) {
	code := strings.TrimSpace(request.PathValue("code"))
	if !validUUID(code) {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The verification code is invalid.")
		return
	}
	certificate, err := handler.repository.FindCertificate(request.Context(), code)
	if errors.Is(err, ErrCertificateNotFound) {
		writeAPIError(writer, http.StatusNotFound, "certificate_not_found", "Certificate not found.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "verify certificate", err)
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: certificate, Meta: map[string]string{
		"api_version": "v3", "verification": "public",
	}})
}

func (handler *CertificateHandler) internalError(writer http.ResponseWriter, request *http.Request, operation string, err error) {
	handler.logger.Error(operation, "error", err, "method", request.Method, "path", request.URL.Path)
	writeAPIError(writer, http.StatusInternalServerError, "internal_error", "An unexpected error occurred.")
}
