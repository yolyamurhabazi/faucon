package research

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"lms.local/platform/internal/identity"
)

type Handler struct {
	repository       Repository
	authoring        AuthoringRepository
	interoperability InteroperabilityRepository
	fileDelivery     FileDeliveryRepository
	fileAuthoring    ManagedFileRepository
	interactions     InteractionRepository
	governance       ResearchGovernanceRepository
	files            ResearchFileStore
	uploads          ResearchFileUploadStore
	middleware       *identity.Middleware
	logger           *slog.Logger
	publicWebURL     string
	repositoryName   string
	adminEmail       string
	metricKey        []byte
	requireAntivirus bool
	maximumFileBytes int64
	maximumFiles     int
}

type apiEnvelope struct {
	Success bool        `json:"success"`
	Data    interface{} `json:"data,omitempty"`
	Error   interface{} `json:"error,omitempty"`
	Meta    interface{} `json:"meta,omitempty"`
}

func NewHandler(repository Repository, logger *slog.Logger, middlewares ...*identity.Middleware) *Handler {
	var middleware *identity.Middleware
	if len(middlewares) > 0 {
		middleware = middlewares[0]
	}
	authoring, _ := repository.(AuthoringRepository)
	interoperability, _ := repository.(InteroperabilityRepository)
	fileDelivery, _ := repository.(FileDeliveryRepository)
	fileAuthoring, _ := repository.(ManagedFileRepository)
	interactions, _ := repository.(InteractionRepository)
	governance, _ := repository.(ResearchGovernanceRepository)
	return &Handler{
		repository:       repository,
		authoring:        authoring,
		interoperability: interoperability,
		fileDelivery:     fileDelivery,
		fileAuthoring:    fileAuthoring,
		interactions:     interactions,
		governance:       governance,
		middleware:       middleware,
		logger:           logger,
		publicWebURL:     "http://localhost:3000",
		repositoryName:   "LMS Research Repository",
		adminEmail:       "noreply@localhost",
		maximumFileBytes: 50 * 1024 * 1024,
		maximumFiles:     10,
	}
}

func (handler *Handler) EnableFileDelivery(files ResearchFileStore, metricKey string, requireAntivirus bool) *Handler {
	handler.files = files
	handler.uploads, _ = files.(ResearchFileUploadStore)
	handler.metricKey = []byte(metricKey)
	handler.requireAntivirus = requireAntivirus
	return handler
}

func (handler *Handler) ConfigureFileAuthoring(maximumBytes int64, maximumFiles int) *Handler {
	if maximumBytes > 0 {
		handler.maximumFileBytes = maximumBytes
	}
	if maximumFiles > 0 {
		handler.maximumFiles = maximumFiles
	}
	return handler
}

func (handler *Handler) ConfigureInteroperability(publicWebURL string, repositoryName string, adminEmail string) *Handler {
	if value := strings.TrimRight(strings.TrimSpace(publicWebURL), "/"); value != "" {
		handler.publicWebURL = value
	}
	if value := strings.TrimSpace(repositoryName); value != "" {
		handler.repositoryName = value
	}
	if value := strings.TrimSpace(adminEmail); value != "" {
		handler.adminEmail = value
	}
	return handler
}

func (handler *Handler) RegisterRoutes(mux *http.ServeMux) {
	managedList := func(next http.HandlerFunc) http.Handler { return next }
	managedRead := func(next http.HandlerFunc) http.Handler { return next }
	managedMutation := func(next http.HandlerFunc) http.Handler { return next }
	adminRead := func(next http.HandlerFunc) http.Handler { return next }
	adminMutation := func(next http.HandlerFunc) http.Handler { return next }
	interactionMutation := func(next http.HandlerFunc) http.Handler { return next }
	publicWithViewer := func(next http.HandlerFunc) http.Handler { return next }
	if handler.middleware != nil {
		publicWithViewer = func(next http.HandlerFunc) http.Handler {
			return handler.middleware.OptionalSession(next)
		}
		managedList = func(next http.HandlerFunc) http.Handler {
			return handler.middleware.RequireSession(identity.RequireVerified(identity.RequirePermission("panel_research", next)))
		}
		managedRead = func(next http.HandlerFunc) http.Handler {
			return handler.middleware.RequireSession(identity.RequireVerified(identity.RequirePermission("panel_research_manage", next)))
		}
		managedMutation = func(next http.HandlerFunc) http.Handler {
			return handler.middleware.RequireMutation(identity.RequireVerified(identity.RequirePermission("panel_research_create", next)))
		}
		adminRead = func(next http.HandlerFunc) http.Handler {
			return handler.middleware.RequireSession(identity.RequireVerified(identity.RequirePermission("admin_research_moderation", next)))
		}
		adminMutation = func(next http.HandlerFunc) http.Handler {
			return handler.middleware.RequireMutation(identity.RequireVerified(identity.RequirePermission("admin_research_moderation", next)))
		}
		interactionMutation = func(next http.HandlerFunc) http.Handler {
			return handler.middleware.RequireMutation(identity.RequireVerified(next))
		}
	}
	mux.HandleFunc("GET /api/v3/research", handler.list)
	mux.HandleFunc("GET /api/v3/research/subjects", handler.subjects)
	mux.HandleFunc("GET /api/v3/research/authors/{publicID}", handler.author)
	mux.Handle("GET /api/v3/research/{publicID}", publicWithViewer(handler.show))
	if handler.interactions != nil {
		mux.Handle("POST /api/v3/research/{publicID}/reactions", interactionMutation(handler.reactRecord))
		mux.Handle("POST /api/v3/research/{publicID}/bookmark", interactionMutation(handler.bookmarkRecord))
		mux.Handle("POST /api/v3/research/{publicID}/comments", interactionMutation(handler.commentRecord))
		mux.Handle("POST /api/v3/research/comments/{commentID}/reactions", interactionMutation(handler.reactResearchComment))
	}
	if handler.governance != nil {
		mux.Handle("POST /api/v3/research/{publicID}/reports", interactionMutation(handler.reportRecord))
		mux.Handle("POST /api/v3/research/comments/{commentID}/reports", interactionMutation(handler.reportComment))
		mux.Handle("GET /api/v3/admin/research/reports", adminRead(handler.listCommunityReports))
		mux.Handle("POST /api/v3/admin/research/reports/{reportID}/decide", adminMutation(handler.decideCommunityReport))
	}
	if handler.interoperability != nil {
		mux.HandleFunc("GET /api/v3/research/{publicID}/citations/{format}", handler.citation)
		mux.HandleFunc("GET /oai/research", handler.oai)
	}
	if handler.fileDelivery != nil && handler.files != nil {
		mux.Handle("GET /api/v3/research/{publicID}/files/{fileID}/{disposition}", publicWithViewer(handler.serveFile))
	}
	if handler.authoring != nil {
		mux.Handle("GET /api/v3/me/research", managedList(handler.listManaged))
		mux.Handle("POST /api/v3/me/research", managedMutation(handler.createManaged))
		mux.Handle("GET /api/v3/me/research/options", managedRead(handler.authoringOptions))
		mux.Handle("GET /api/v3/me/research/{identifier}/editor", managedRead(handler.showManaged))
		mux.Handle("PATCH /api/v3/me/research/{identifier}/editor", managedMutation(handler.updateManaged))
		mux.Handle("POST /api/v3/me/research/{identifier}/submit", managedMutation(handler.submitManaged))
		mux.Handle("GET /api/v3/admin/research/moderation", adminRead(handler.listModeration))
		mux.Handle("POST /api/v3/admin/research/{identifier}/moderate", adminMutation(handler.moderate))
	}
	if handler.fileAuthoring != nil && handler.uploads != nil {
		mux.Handle("POST /api/v3/me/research/{identifier}/files", managedMutation(handler.uploadManagedFile))
		mux.Handle("DELETE /api/v3/me/research/{identifier}/files/{fileID}", managedMutation(handler.deleteManagedFile))
	}
}

func (handler *Handler) list(writer http.ResponseWriter, request *http.Request) {
	query := request.URL.Query()
	catalogQuery := CatalogQuery{
		Search:           firstNonEmpty(query.Get("search"), query.Get("q")),
		Type:             strings.TrimSpace(query.Get("type")),
		Subject:          strings.TrimSpace(query.Get("subject")),
		Author:           strings.TrimSpace(query.Get("author")),
		Institution:      strings.TrimSpace(query.Get("institution")),
		Language:         strings.TrimSpace(query.Get("language")),
		Country:          strings.TrimSpace(strings.ToUpper(query.Get("country"))),
		LicenseCode:      strings.TrimSpace(query.Get("license_code")),
		PublicationClaim: strings.TrimSpace(query.Get("publication_claim")),
		Availability:     strings.TrimSpace(query.Get("availability")),
		Sort:             strings.TrimSpace(query.Get("sort")),
		Locale:           requestLocale(request),
		YearFrom:         positiveInteger(query.Get("year_from")),
		YearTo:           positiveInteger(query.Get("year_to")),
		Page:             positiveInteger(query.Get("page")),
		PerPage:          positiveInteger(query.Get("per_page")),
	}

	page, err := handler.repository.List(request.Context(), catalogQuery)
	if err != nil {
		handler.internalError(writer, request, "list Research catalogue", err)
		return
	}

	writeAPIJSON(writer, http.StatusOK, apiEnvelope{
		Success: true,
		Data:    page.Items,
		Meta: map[string]any{
			"api_version": "v3",
			"pagination":  page.Page,
		},
	})
}

func (handler *Handler) show(writer http.ResponseWriter, request *http.Request) {
	publicID := strings.TrimSpace(request.PathValue("publicID"))
	var identifier pgtype.UUID
	if err := identifier.Scan(publicID); err != nil || !identifier.Valid {
		writeAPIError(writer, http.StatusNotFound, "not_found", "Research publication not found.")
		return
	}

	viewerID := ""
	if principal, ok := identity.PrincipalFromContext(request.Context()); ok {
		viewerID = principal.ID
	}
	var record Record
	var err error
	if handler.interactions != nil {
		record, err = handler.interactions.FindPublicForViewer(request.Context(), publicID, requestLocale(request), viewerID)
	} else {
		record, err = handler.repository.FindPublic(request.Context(), publicID, requestLocale(request))
	}
	if errors.Is(err, ErrNotFound) {
		writeAPIError(writer, http.StatusNotFound, "not_found", "Research publication not found.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "show Research publication", err)
		return
	}

	writeAPIJSON(writer, http.StatusOK, apiEnvelope{
		Success: true,
		Data:    record,
		Meta:    map[string]any{"api_version": "v3", "authenticated": viewerID != ""},
	})
}

func (handler *Handler) subjects(writer http.ResponseWriter, request *http.Request) {
	subjects, err := handler.repository.Subjects(request.Context(), requestLocale(request))
	if err != nil {
		handler.internalError(writer, request, "list Research subjects", err)
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{
		Success: true,
		Data:    subjects,
		Meta:    map[string]string{"api_version": "v3"},
	})
}

func (handler *Handler) author(writer http.ResponseWriter, request *http.Request) {
	publicID := strings.TrimSpace(request.PathValue("publicID"))
	var identifier pgtype.UUID
	if err := identifier.Scan(publicID); err != nil || !identifier.Valid {
		writeAPIError(writer, http.StatusNotFound, "not_found", "Research author not found.")
		return
	}

	contributor, err := handler.repository.FindAuthor(request.Context(), publicID)
	if errors.Is(err, ErrNotFound) {
		writeAPIError(writer, http.StatusNotFound, "not_found", "Research author not found.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "show Research author", err)
		return
	}

	query := request.URL.Query()
	authorKey := contributor.ORCID
	if authorKey == "" {
		authorKey = contributor.DisplayName
	}
	page, err := handler.repository.List(request.Context(), CatalogQuery{
		Author:  authorKey,
		Locale:  requestLocale(request),
		Sort:    strings.TrimSpace(query.Get("sort")),
		Page:    positiveInteger(query.Get("page")),
		PerPage: positiveInteger(query.Get("per_page")),
	})
	if err != nil {
		handler.internalError(writer, request, "list Research author publications", err)
		return
	}

	writeAPIJSON(writer, http.StatusOK, apiEnvelope{
		Success: true,
		Data: AuthorCatalog{
			Contributor: contributor,
			Items:       page.Items,
		},
		Meta: map[string]any{
			"api_version": "v3",
			"pagination":  page.Page,
		},
	})
}

func (handler *Handler) internalError(writer http.ResponseWriter, request *http.Request, operation string, err error) {
	handler.logger.Error(operation,
		"error", err,
		"method", request.Method,
		"path", request.URL.Path,
	)
	writeAPIError(writer, http.StatusInternalServerError, "internal_error", "An unexpected error occurred.")
}

func writeAPIError(writer http.ResponseWriter, status int, code string, message string) {
	writeAPIJSON(writer, status, apiEnvelope{
		Success: false,
		Error: map[string]string{
			"code":    code,
			"message": message,
		},
		Meta: map[string]string{"api_version": "v3"},
	})
}

func writeAPIJSON(writer http.ResponseWriter, status int, payload apiEnvelope) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	if err := json.NewEncoder(writer).Encode(payload); err != nil {
		return
	}
}

func requestLocale(request *http.Request) string {
	if locale := strings.TrimSpace(request.URL.Query().Get("locale")); locale != "" {
		return normalizeLocale(locale)
	}
	acceptLanguage := request.Header.Get("Accept-Language")
	if acceptLanguage == "" {
		return "fr"
	}
	first := strings.TrimSpace(strings.Split(acceptLanguage, ",")[0])
	first = strings.TrimSpace(strings.Split(first, ";")[0])
	return normalizeLocale(first)
}

func positiveInteger(value string) int {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || parsed < 1 {
		return 0
	}
	return parsed
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}
