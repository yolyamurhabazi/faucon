package professional

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"lms.local/platform/internal/identity"
)

var profileIdentifierPattern = regexp.MustCompile(`^(?:[0-9a-fA-F-]{36}|[A-Za-z0-9][A-Za-z0-9_-]{0,119})$`)

type Handler struct {
	repository           Repository
	credentialRepository CredentialRepository
	dashboardRepository  DashboardRepository
	portfolioRepository  PortfolioEditorRepository
	auth                 *identity.Middleware
	logger               *slog.Logger
}

type envelope struct {
	Success bool `json:"success"`
	Data    any  `json:"data,omitempty"`
	Error   any  `json:"error,omitempty"`
	Meta    any  `json:"meta,omitempty"`
}

func NewHandler(repository Repository, logger *slog.Logger) *Handler {
	return &Handler{repository: repository, logger: logger}
}

func (handler *Handler) EnableCredentials(repository CredentialRepository) *Handler {
	handler.credentialRepository = repository
	return handler
}

func (handler *Handler) EnableDashboard(repository DashboardRepository, auth *identity.Middleware) *Handler {
	handler.dashboardRepository = repository
	handler.auth = auth
	return handler
}

func (handler *Handler) EnablePortfolioEditor(repository PortfolioEditorRepository, auth *identity.Middleware) *Handler {
	handler.portfolioRepository = repository
	handler.auth = auth
	return handler
}

func (handler *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v3/profiles", handler.list)
	mux.HandleFunc("GET /api/v3/freelancers", handler.freelancers)
	mux.HandleFunc("GET /api/v3/profiles/{identifier}", handler.show)
	if handler.credentialRepository != nil {
		mux.HandleFunc("GET /api/v3/credentials/{publicId}", handler.credential)
	}
	if handler.dashboardRepository != nil && handler.auth != nil {
		read := handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission(dashboardPermission, http.HandlerFunc(handler.dashboard))))
		mux.Handle("GET /api/v3/me/professional/dashboard", read)
	}
	if handler.portfolioRepository != nil && handler.auth != nil {
		portfolioRead := handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission(portfolioPermission, http.HandlerFunc(handler.portfolioEditor))))
		portfolioMutation := handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission(portfolioPermission, http.HandlerFunc(handler.updatePortfolio))))
		skillAdd := handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission(skillsPermission, http.HandlerFunc(handler.addPortfolioSkill))))
		skillVisibility := handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission(skillsPermission, http.HandlerFunc(handler.setPortfolioSkillVisibility))))
		mux.Handle("GET /api/v3/me/professional/profile", portfolioRead)
		mux.Handle("PUT /api/v3/me/professional/profile", portfolioMutation)
		mux.Handle("POST /api/v3/me/professional/skills", skillAdd)
		mux.Handle("PUT /api/v3/me/professional/skills/{skill}/visibility", skillVisibility)
	}
}

func (handler *Handler) credential(writer http.ResponseWriter, request *http.Request) {
	publicID := strings.TrimSpace(request.PathValue("publicId"))
	if _, err := uuid.Parse(publicID); err != nil {
		writeError(writer, http.StatusNotFound, "credential_not_found", "Credential not found.")
		return
	}
	credential, err := handler.credentialRepository.FindCredential(request.Context(), publicID, requestLocale(request))
	if errors.Is(err, ErrNotFound) {
		writeError(writer, http.StatusNotFound, "credential_not_found", "Credential not found.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "show professional credential", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: credential, Meta: map[string]string{"api_version": "v3", "credential_format": "lms-evidence-passport-v1"}})
}

func (handler *Handler) dashboard(writer http.ResponseWriter, request *http.Request) {
	principal, _ := identity.PrincipalFromContext(request.Context())
	dashboard, err := handler.dashboardRepository.LoadDashboard(request.Context(), principal.ID, requestLocale(request))
	if err != nil {
		handler.internalError(writer, request, "load professional dashboard", err)
		return
	}
	writer.Header().Set("Cache-Control", "private, no-store")
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: dashboard, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) portfolioEditor(writer http.ResponseWriter, request *http.Request) {
	principal, _ := identity.PrincipalFromContext(request.Context())
	editor, err := handler.portfolioRepository.LoadPortfolioEditor(request.Context(), principal.ID, requestLocale(request), principal.HasPermission(skillsPermission))
	if err != nil {
		handler.internalError(writer, request, "load portfolio editor", err)
		return
	}
	writer.Header().Set("Cache-Control", "private, no-store")
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: editor, Meta: map[string]string{"api_version": "v3"}})
}

type portfolioUpdateInput struct {
	Slug                 string `json:"slug"`
	ProfessionalTitle    string `json:"professional_title"`
	Summary              string `json:"summary"`
	Availability         string `json:"availability"`
	Location             string `json:"location"`
	PreferredArrangement string `json:"preferred_work_arrangement"`
	PreferredCurrency    string `json:"preferred_currency"`
	Public               *bool  `json:"is_public"`
	AnalyticsConsent     *bool  `json:"analytics_consent"`
}

func (handler *Handler) updatePortfolio(writer http.ResponseWriter, request *http.Request) {
	key, ok := idempotencyKey(writer, request)
	if !ok {
		return
	}
	var input portfolioUpdateInput
	if !decodeStrictJSON(writer, request, 16*1024, &input) {
		return
	}
	input.Slug = strings.ToLower(strings.TrimSpace(input.Slug))
	input.ProfessionalTitle, input.Summary, input.Location = strings.TrimSpace(input.ProfessionalTitle), strings.TrimSpace(input.Summary), strings.TrimSpace(input.Location)
	input.Availability, input.PreferredArrangement = strings.TrimSpace(input.Availability), strings.TrimSpace(input.PreferredArrangement)
	input.PreferredCurrency = strings.ToUpper(strings.TrimSpace(input.PreferredCurrency))
	if !validPortfolioInput(input) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Portfolio fields are invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.portfolioRepository.UpdatePortfolio(request.Context(), PortfolioUpdateCommand{
		ActorID: principal.ID, IdempotencyKey: key, Slug: input.Slug, ProfessionalTitle: input.ProfessionalTitle, Summary: input.Summary,
		Availability: input.Availability, Location: input.Location, PreferredArrangement: input.PreferredArrangement,
		PreferredCurrency: input.PreferredCurrency, Public: *input.Public, AnalyticsConsent: *input.AnalyticsConsent,
	})
	if handler.portfolioMutationError(writer, request, err) {
		return
	}
	writer.Header().Set("Cache-Control", "private, no-store")
	writeJSON(writer, mutationStatus(result), envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

type skillAddInput struct {
	SkillID string `json:"skill_id"`
	Level   int    `json:"level"`
	Status  string `json:"status"`
}

func (handler *Handler) addPortfolioSkill(writer http.ResponseWriter, request *http.Request) {
	key, ok := idempotencyKey(writer, request)
	if !ok {
		return
	}
	var input skillAddInput
	if !decodeStrictJSON(writer, request, 8*1024, &input) {
		return
	}
	input.SkillID, input.Status = strings.TrimSpace(input.SkillID), strings.TrimSpace(input.Status)
	if _, err := uuid.Parse(input.SkillID); err != nil || input.Level < 1 || input.Level > 4 || (input.Status != "declared" && input.Status != "learning") {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Skill fields are invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.portfolioRepository.AddPortfolioSkill(request.Context(), SkillAddCommand{ActorID: principal.ID, IdempotencyKey: key, SkillID: input.SkillID, Level: input.Level, Status: input.Status})
	if handler.portfolioMutationError(writer, request, err) {
		return
	}
	writer.Header().Set("Cache-Control", "private, no-store")
	writeJSON(writer, mutationStatus(result), envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

type skillVisibilityInput struct {
	Visible *bool `json:"visible"`
}

func (handler *Handler) setPortfolioSkillVisibility(writer http.ResponseWriter, request *http.Request) {
	key, ok := idempotencyKey(writer, request)
	if !ok {
		return
	}
	skillID := strings.TrimSpace(request.PathValue("skill"))
	var input skillVisibilityInput
	if _, err := uuid.Parse(skillID); err != nil {
		writeError(writer, http.StatusNotFound, "skill_not_found", "Professional skill not found.")
		return
	}
	if !decodeStrictJSON(writer, request, 4*1024, &input) {
		return
	}
	if input.Visible == nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Skill visibility is invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.portfolioRepository.SetPortfolioSkillVisibility(request.Context(), SkillVisibilityCommand{ActorID: principal.ID, IdempotencyKey: key, SkillID: skillID, Visible: *input.Visible})
	if handler.portfolioMutationError(writer, request, err) {
		return
	}
	writer.Header().Set("Cache-Control", "private, no-store")
	writeJSON(writer, mutationStatus(result), envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

var portfolioSlugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,99}$`)
var currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)

func validPortfolioInput(input portfolioUpdateInput) bool {
	availability := map[string]bool{"unavailable": true, "open_to_work": true, "open_to_freelance": true, "open_to_both": true}
	arrangement := map[string]bool{"": true, "on_site": true, "remote": true, "hybrid": true}
	return portfolioSlugPattern.MatchString(input.Slug) && utf8.RuneCountInString(input.ProfessionalTitle) <= 150 && utf8.RuneCountInString(input.Summary) <= 3000 &&
		utf8.RuneCountInString(input.Location) <= 160 && availability[input.Availability] && arrangement[input.PreferredArrangement] &&
		(input.PreferredCurrency == "" || currencyPattern.MatchString(input.PreferredCurrency)) && input.Public != nil && input.AnalyticsConsent != nil
}

func idempotencyKey(writer http.ResponseWriter, request *http.Request) (string, bool) {
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if _, err := uuid.Parse(key); err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "idempotency_key_required", "A UUID idempotency key is required.")
		return "", false
	}
	return key, true
}

func decodeStrictJSON(writer http.ResponseWriter, request *http.Request, limit int64, destination any) bool {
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

func mutationStatus(result EditorMutationResult) int {
	if result.Reused {
		return http.StatusOK
	}
	return http.StatusCreated
}

func (handler *Handler) portfolioMutationError(writer http.ResponseWriter, request *http.Request, err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrPortfolioSlugConflict) {
		writeError(writer, http.StatusConflict, "slug_unavailable", "This portfolio URL is unavailable.")
		return true
	}
	if errors.Is(err, ErrPortfolioSkillMissing) || errors.Is(err, ErrPortfolioSkillAbsent) {
		writeError(writer, http.StatusNotFound, "skill_not_found", "Professional skill not found.")
		return true
	}
	if errors.Is(err, ErrPortfolioIdempotency) {
		writeError(writer, http.StatusConflict, "idempotency_conflict", "This idempotency key was already used for another action.")
		return true
	}
	handler.internalError(writer, request, "mutate professional portfolio", err)
	return true
}

func (handler *Handler) list(writer http.ResponseWriter, request *http.Request) {
	handler.listProfiles(writer, request, false)
}

func (handler *Handler) freelancers(writer http.ResponseWriter, request *http.Request) {
	handler.listProfiles(writer, request, true)
}

func (handler *Handler) listProfiles(writer http.ResponseWriter, request *http.Request, freelancersOnly bool) {
	query := request.URL.Query()
	page, err := handler.repository.List(request.Context(), DirectoryQuery{
		Search: strings.TrimSpace(query.Get("search")), Skill: strings.TrimSpace(query.Get("skill")),
		Availability: strings.TrimSpace(query.Get("availability")), Location: strings.TrimSpace(query.Get("location")),
		WorkArrangement: strings.TrimSpace(query.Get("work_arrangement")), Sort: strings.TrimSpace(query.Get("sort")),
		Locale: requestLocale(request), FreelancersOnly: freelancersOnly,
		Page: positiveInteger(query.Get("page")), PerPage: positiveInteger(query.Get("per_page")),
	})
	if err != nil {
		handler.internalError(writer, request, "list professional profiles", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: page.Items, Meta: map[string]any{"api_version": "v3", "pagination": page.Page}})
}

func (handler *Handler) show(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	if !profileIdentifierPattern.MatchString(identifier) {
		writeError(writer, http.StatusNotFound, "profile_not_found", "Professional profile not found.")
		return
	}
	profile, err := handler.repository.FindPublic(request.Context(), identifier, requestLocale(request))
	if errors.Is(err, ErrNotFound) {
		writeError(writer, http.StatusNotFound, "profile_not_found", "Professional profile not found.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "show professional profile", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: profile, Meta: map[string]string{"api_version": "v3"}})
}

func requestLocale(request *http.Request) string {
	if value := strings.TrimSpace(request.URL.Query().Get("locale")); value != "" {
		return normalizeLocale(value)
	}
	return normalizeLocale(request.Header.Get("Accept-Language"))
}

func positiveInteger(value string) int {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || parsed < 1 {
		return 0
	}
	return parsed
}

func (handler *Handler) internalError(writer http.ResponseWriter, request *http.Request, operation string, err error) {
	handler.logger.Error(operation, "error", err, "method", request.Method, "path", request.URL.Path)
	writeError(writer, http.StatusInternalServerError, "internal_error", "An unexpected error occurred.")
}

func writeError(writer http.ResponseWriter, status int, code, message string) {
	writeJSON(writer, status, envelope{Success: false, Error: map[string]string{"code": code, "message": message}, Meta: map[string]string{"api_version": "v3"}})
}

func writeJSON(writer http.ResponseWriter, status int, payload envelope) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	if writer.Header().Get("Cache-Control") == "" {
		writer.Header().Set("Cache-Control", "public, max-age=30, stale-while-revalidate=60")
	}
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}
