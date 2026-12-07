package meetingpackages

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"lms.local/platform/internal/identity"
)

const packagesPermission = "panel_meetings_settings"
const purchasedPackagesPermission = "panel_meetings_my_reservation"

var localePattern = regexp.MustCompile(`^[a-z]{2,3}(?:-[a-z0-9]{2,8})*$`)
var currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)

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

type packageInput struct {
	Locale                 string `json:"locale"`
	Title                  string `json:"title"`
	IconPath               string `json:"icon_path"`
	DurationQuantity       *int   `json:"duration_quantity"`
	DurationUnit           string `json:"duration_unit"`
	SessionCount           *int   `json:"session_count"`
	SessionDurationMinutes *int   `json:"session_duration_minutes"`
	Currency               string `json:"currency"`
	PriceMinor             *int64 `json:"price_minor"`
	DiscountPercent        *int   `json:"discount_percent"`
	Enabled                bool   `json:"enabled"`
}

func NewHandler(repository Repository, auth *identity.Middleware, logger *slog.Logger) *Handler {
	return &Handler{repository: repository, auth: auth, logger: logger}
}

func (handler *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/v3/meeting-packages", handler.auth.OptionalSession(http.HandlerFunc(handler.catalog)))
	read := handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission(packagesPermission, http.HandlerFunc(handler.list))))
	mutate := func(next http.HandlerFunc) http.Handler {
		return handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission(packagesPermission, next)))
	}
	mux.Handle("GET /api/v3/me/meeting-packages", read)
	mux.Handle("POST /api/v3/me/meeting-packages", mutate(handler.create))
	mux.Handle("PATCH /api/v3/me/meeting-packages/{identifier}", mutate(handler.update))
	mux.Handle("DELETE /api/v3/me/meeting-packages/{identifier}", mutate(handler.delete))
	mux.Handle("GET /api/v3/me/meeting-package-sales/sold", handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission(packagesPermission, http.HandlerFunc(handler.listSales)))))
	mux.Handle("GET /api/v3/me/meeting-package-sales/purchased", handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission(purchasedPackagesPermission, http.HandlerFunc(handler.listSales)))))
	mux.Handle("GET /api/v3/me/meeting-package-sales/sold/{sale}/sessions", handler.sessionRead(packagesPermission, SoldView, handler.listSessions))
	mux.Handle("GET /api/v3/me/meeting-package-sales/purchased/{sale}/sessions", handler.sessionRead(purchasedPackagesPermission, PurchasedView, handler.listSessions))
	mux.Handle("PATCH /api/v3/me/meeting-package-sales/sold/{sale}/sessions/{session}/schedule", handler.sessionMutation(packagesPermission, SoldView, handler.scheduleSession))
	mux.Handle("PUT /api/v3/me/meeting-package-sales/sold/{sale}/sessions/{session}/access", handler.sessionMutation(packagesPermission, SoldView, handler.configureSessionAccess))
	mux.Handle("GET /api/v3/me/meeting-package-sales/sold/{sale}/sessions/{session}/access", handler.sessionRead(packagesPermission, SoldView, handler.sessionAccess))
	mux.Handle("GET /api/v3/me/meeting-package-sales/purchased/{sale}/sessions/{session}/access", handler.sessionRead(purchasedPackagesPermission, PurchasedView, handler.sessionAccess))
	mux.Handle("POST /api/v3/me/meeting-package-sales/sold/{sale}/sessions/{session}/finish", handler.sessionMutation(packagesPermission, SoldView, handler.finishSession))
	mux.Handle("POST /api/v3/me/meeting-package-sales/purchased/{sale}/sessions/{session}/finish", handler.sessionMutation(purchasedPackagesPermission, PurchasedView, handler.finishSession))
}

func (handler *Handler) catalog(writer http.ResponseWriter, request *http.Request) {
	values := request.URL.Query()
	search := strings.TrimSpace(values.Get("search"))
	if search == "" {
		search = strings.TrimSpace(values.Get("q"))
	}
	pricing, sortValue := strings.ToLower(strings.TrimSpace(values.Get("pricing"))), strings.ToLower(strings.TrimSpace(values.Get("sort")))
	page, _ := strconv.Atoi(values.Get("page"))
	perPage, _ := strconv.Atoi(values.Get("per_page"))
	if page < 1 {
		page = 1
	}
	if perPage < 1 {
		perPage = 12
	}
	if utf8.RuneCountInString(search) > 200 || strings.ContainsAny(search, "\r\n\x00") ||
		(pricing != "" && pricing != "free" && pricing != "paid") ||
		(sortValue != "" && sortValue != "recent" && sortValue != "title" && sortValue != "price_asc" && sortValue != "price_desc" && sortValue != "popular") || perPage > 48 {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Meeting package filters are invalid.")
		return
	}
	viewerID := ""
	if principal, ok := identity.PrincipalFromContext(request.Context()); ok {
		viewerID = principal.ID
	}
	result, err := handler.repository.Catalog(request.Context(), CatalogQuery{Locale: requestLocale(request), Search: search, Pricing: pricing, Sort: sortValue, ViewerID: viewerID, Page: page, PerPage: perPage})
	if err != nil {
		handler.internalError(writer, request, "list public meeting packages", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result.Items, Meta: map[string]any{"api_version": "v3", "pagination": map[string]int{"current_page": result.Current, "last_page": result.Last, "per_page": result.PerPage, "total": result.Total}}})
}

type sessionOperation func(http.ResponseWriter, *http.Request, string)

func (handler *Handler) sessionRead(permission, view string, operation sessionOperation) http.Handler {
	next := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) { operation(writer, request, view) })
	return handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission(permission, next)))
}

func (handler *Handler) sessionMutation(permission, view string, operation sessionOperation) http.Handler {
	next := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) { operation(writer, request, view) })
	return handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission(permission, next)))
}

func (handler *Handler) list(writer http.ResponseWriter, request *http.Request) {
	principal, _ := identity.PrincipalFromContext(request.Context())
	workspace, err := handler.repository.List(request.Context(), principal.ID, requestLocale(request))
	if err != nil {
		handler.internalError(writer, request, "list meeting packages", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: workspace, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) listSales(writer http.ResponseWriter, request *http.Request) {
	view := SoldView
	if strings.HasSuffix(request.URL.Path, "/purchased") {
		view = PurchasedView
	}
	query, message := salesQuery(request, view)
	if message != "" {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", message)
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	query.AccountID = principal.ID
	workspace, err := handler.repository.ListSales(request.Context(), query)
	if err != nil {
		handler.internalError(writer, request, "list meeting package sales", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: workspace, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) listSessions(writer http.ResponseWriter, request *http.Request, view string) {
	saleID, _, ok := sessionIdentifiers(writer, request, false)
	if !ok {
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	workspace, err := handler.repository.ListSessions(request.Context(), principal.ID, saleID, view, requestLocale(request))
	if handler.writeSessionError(writer, request, "list meeting package sessions", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: workspace, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) sessionAccess(writer http.ResponseWriter, request *http.Request, view string) {
	saleID, sessionID, ok := sessionIdentifiers(writer, request, true)
	if !ok {
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	details, err := handler.repository.SessionAccess(request.Context(), principal.ID, saleID, sessionID, view)
	if handler.writeSessionError(writer, request, "read meeting package session access", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: details, Meta: map[string]string{"api_version": "v3"}})
}

type scheduleSessionInput struct {
	ScheduledAt string `json:"scheduled_at"`
}

func (handler *Handler) scheduleSession(writer http.ResponseWriter, request *http.Request, _ string) {
	saleID, sessionID, ok := sessionIdentifiers(writer, request, true)
	if !ok {
		return
	}
	key, ok := idempotencyKey(writer, request)
	if !ok {
		return
	}
	var input scheduleSessionInput
	if !decodeJSON(writer, request, &input) {
		return
	}
	scheduledAt, err := time.Parse(time.RFC3339, strings.TrimSpace(input.ScheduledAt))
	if err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "A valid ISO 8601 session date is required.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.ScheduleSession(request.Context(), ScheduleSessionCommand{ActorID: principal.ID, SaleID: saleID, SessionID: sessionID, IdempotencyKey: key, ScheduledAt: scheduledAt})
	if handler.writeSessionError(writer, request, "schedule meeting package session", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

type sessionAccessInput struct {
	Link     string `json:"link"`
	Password string `json:"password"`
}

func (handler *Handler) configureSessionAccess(writer http.ResponseWriter, request *http.Request, _ string) {
	saleID, sessionID, ok := sessionIdentifiers(writer, request, true)
	if !ok {
		return
	}
	key, ok := idempotencyKey(writer, request)
	if !ok {
		return
	}
	var input sessionAccessInput
	if !decodeJSON(writer, request, &input) {
		return
	}
	input.Link, input.Password = strings.TrimSpace(input.Link), strings.TrimSpace(input.Password)
	if !validSessionAccessURL(input.Link) || utf8.RuneCountInString(input.Link) > 2048 || utf8.RuneCountInString(input.Password) > 200 {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "A secure meeting link and an optional password of at most 200 characters are required.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.ConfigureSessionAccess(request.Context(), ConfigureSessionAccessCommand{ActorID: principal.ID, SaleID: saleID, SessionID: sessionID, IdempotencyKey: key, Link: input.Link, Password: input.Password})
	if handler.writeSessionError(writer, request, "configure meeting package session access", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) finishSession(writer http.ResponseWriter, request *http.Request, view string) {
	saleID, sessionID, ok := sessionIdentifiers(writer, request, true)
	if !ok {
		return
	}
	key, ok := idempotencyKey(writer, request)
	if !ok {
		return
	}
	var input map[string]any
	if !decodeJSON(writer, request, &input) {
		return
	}
	if len(input) != 0 {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "This action does not accept fields.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.FinishSession(request.Context(), FinishSessionCommand{ActorID: principal.ID, View: view, SaleID: saleID, SessionID: sessionID, IdempotencyKey: key})
	if handler.writeSessionError(writer, request, "finish meeting package session", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func sessionIdentifiers(writer http.ResponseWriter, request *http.Request, requireSession bool) (string, string, bool) {
	saleID := strings.TrimSpace(request.PathValue("sale"))
	if _, err := uuid.Parse(saleID); err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The package purchase identifier is invalid.")
		return "", "", false
	}
	if !requireSession {
		return saleID, "", true
	}
	sessionID := strings.TrimSpace(request.PathValue("session"))
	if _, err := uuid.Parse(sessionID); err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The session identifier is invalid.")
		return "", "", false
	}
	return saleID, sessionID, true
}

func validSessionAccessURL(value string) bool {
	parsed, err := url.ParseRequestURI(value)
	if err != nil || parsed.Host == "" || parsed.User != nil {
		return false
	}
	if parsed.Scheme == "https" {
		return true
	}
	host := strings.ToLower(parsed.Hostname())
	return parsed.Scheme == "http" && (host == "localhost" || host == "127.0.0.1" || host == "::1")
}

func (handler *Handler) writeSessionError(writer http.ResponseWriter, request *http.Request, operation string, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, ErrSaleNotFound):
		writeError(writer, http.StatusNotFound, "meeting_package_sale_not_found", "The meeting package purchase was not found.")
	case errors.Is(err, ErrSessionNotFound):
		writeError(writer, http.StatusNotFound, "meeting_package_session_not_found", "The meeting package session was not found.")
	case errors.Is(err, ErrAccessUnavailable):
		writeError(writer, http.StatusConflict, "access_unavailable", "Online access is not available for this session.")
	case errors.Is(err, ErrInvalidTransition):
		writeError(writer, http.StatusConflict, "invalid_transition", "The session status or date does not allow this action.")
	case errors.Is(err, ErrIdempotencyConflict):
		writeError(writer, http.StatusConflict, "idempotency_conflict", "This idempotency key was already used with another request.")
	default:
		handler.internalError(writer, request, operation, err)
	}
	return true
}

func salesQuery(request *http.Request, view string) (SalesQuery, string) {
	values := request.URL.Query()
	page, _ := strconv.Atoi(values.Get("page"))
	perPage, _ := strconv.Atoi(values.Get("per_page"))
	if page < 1 {
		page = 1
	}
	if perPage == 0 {
		perPage = 12
	}
	if perPage < 1 || perPage > 50 {
		return SalesQuery{}, "The page size must be between 1 and 50."
	}
	query := SalesQuery{View: view, Locale: requestLocale(request), Search: strings.TrimSpace(values.Get("search")),
		Status: strings.ToLower(strings.TrimSpace(values.Get("status"))), PackageID: strings.TrimSpace(values.Get("package_id")),
		Sort: strings.ToLower(strings.TrimSpace(values.Get("sort"))), Page: page, PerPage: perPage}
	if utf8.RuneCountInString(query.Search) > 255 || (query.Status != "" && query.Status != "open" && query.Status != "finished") {
		return SalesQuery{}, "The search or status filter is invalid."
	}
	if query.PackageID != "" {
		if _, err := uuid.Parse(query.PackageID); err != nil {
			return SalesQuery{}, "The package filter is invalid."
		}
	}
	allowedSort := map[string]bool{"": true, "paid_amount_asc": true, "paid_amount_desc": true, "purchase_date_asc": true, "purchase_date_desc": true, "expiry_date_asc": true, "expiry_date_desc": true}
	if !allowedSort[query.Sort] {
		return SalesQuery{}, "The sort option is invalid."
	}
	var message string
	query.From, message = parseDate(values.Get("from"))
	if message != "" {
		return SalesQuery{}, message
	}
	query.To, message = parseDate(values.Get("to"))
	if message != "" {
		return SalesQuery{}, message
	}
	if query.From != nil && query.To != nil && query.From.After(*query.To) {
		return SalesQuery{}, "The start date cannot be after the end date."
	}
	return query, ""
}

func parseDate(value string) (*time.Time, string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, ""
	}
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		return nil, "The date filter is invalid."
	}
	return &parsed, ""
}

func (handler *Handler) create(writer http.ResponseWriter, request *http.Request) {
	handler.persist(writer, request, "", true)
}

func (handler *Handler) update(writer http.ResponseWriter, request *http.Request) {
	handler.persist(writer, request, strings.TrimSpace(request.PathValue("identifier")), false)
}

func (handler *Handler) persist(writer http.ResponseWriter, request *http.Request, packageID string, create bool) {
	key, ok := idempotencyKey(writer, request)
	if !ok {
		return
	}
	if !create {
		if _, err := uuid.Parse(packageID); err != nil {
			writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The package identifier is invalid.")
			return
		}
	}
	var input packageInput
	if !decodeJSON(writer, request, &input) {
		return
	}
	normalizeInput(&input)
	if message := validateInput(input); message != "" {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", message)
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	command := UpsertCommand{ActorID: principal.ID, IdempotencyKey: key, PackageID: packageID, Locale: input.Locale,
		Title: input.Title, IconPath: input.IconPath, DurationQuantity: *input.DurationQuantity, DurationUnit: input.DurationUnit,
		SessionCount: *input.SessionCount, SessionDurationMinutes: *input.SessionDurationMinutes, Currency: input.Currency,
		PriceMinor: input.PriceMinor, DiscountPercent: input.DiscountPercent, Enabled: input.Enabled}
	var result MutationResult
	var err error
	if create {
		result, err = handler.repository.Create(request.Context(), command)
	} else {
		result, err = handler.repository.Update(request.Context(), command)
	}
	if handler.writeMutationError(writer, request, "persist meeting package", err) {
		return
	}
	status := http.StatusOK
	if create && !result.Reused {
		status = http.StatusCreated
	}
	writeJSON(writer, status, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) delete(writer http.ResponseWriter, request *http.Request) {
	key, ok := idempotencyKey(writer, request)
	if !ok {
		return
	}
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	if _, err := uuid.Parse(identifier); err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The package identifier is invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Delete(request.Context(), DeleteCommand{ActorID: principal.ID, IdempotencyKey: key, PackageID: identifier})
	if handler.writeMutationError(writer, request, "delete meeting package", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func normalizeInput(input *packageInput) {
	input.Locale = strings.ToLower(strings.TrimSpace(input.Locale))
	input.Title = strings.TrimSpace(input.Title)
	input.IconPath = strings.TrimSpace(input.IconPath)
	input.DurationUnit = strings.ToLower(strings.TrimSpace(input.DurationUnit))
	input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
}

func validateInput(input packageInput) string {
	if !localePattern.MatchString(input.Locale) || input.Title == "" || utf8.RuneCountInString(input.Title) > 255 {
		return "A valid locale and a title of at most 255 characters are required."
	}
	if input.DurationQuantity == nil || *input.DurationQuantity < 1 || *input.DurationQuantity > 3650 || !validDurationUnit(input.DurationUnit) {
		return "The package duration is invalid."
	}
	if input.SessionCount == nil || *input.SessionCount < 1 || *input.SessionCount > 365 || input.SessionDurationMinutes == nil || *input.SessionDurationMinutes < 5 || *input.SessionDurationMinutes > 1440 {
		return "The session count or duration is invalid."
	}
	if !currencyPattern.MatchString(input.Currency) || (input.PriceMinor != nil && *input.PriceMinor < 0) {
		return "The currency or price is invalid."
	}
	if input.DiscountPercent != nil && (*input.DiscountPercent < 0 || *input.DiscountPercent > 100) {
		return "The discount must be between 0 and 100."
	}
	if input.IconPath != "" && (!strings.HasPrefix(input.IconPath, "/") || strings.Contains(input.IconPath, "..") || utf8.RuneCountInString(input.IconPath) > 2048) {
		return "The icon path is invalid."
	}
	return ""
}

func validDurationUnit(value string) bool {
	return value == "day" || value == "week" || value == "month" || value == "year"
}

func requestLocale(request *http.Request) string {
	value := strings.ToLower(strings.TrimSpace(strings.Split(request.Header.Get("Accept-Language"), ",")[0]))
	value = strings.TrimSpace(strings.Split(value, ";")[0])
	if !localePattern.MatchString(value) {
		return "fr"
	}
	return value
}

func idempotencyKey(writer http.ResponseWriter, request *http.Request) (string, bool) {
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if _, err := uuid.Parse(key); err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "idempotency_key_required", "A UUID idempotency key is required.")
		return "", false
	}
	return key, true
}

func decodeJSON(writer http.ResponseWriter, request *http.Request, destination any) bool {
	decoder := json.NewDecoder(io.LimitReader(request.Body, 32*1024))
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

func (handler *Handler) writeMutationError(writer http.ResponseWriter, request *http.Request, operation string, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, ErrIdempotencyConflict):
		writeError(writer, http.StatusConflict, "idempotency_conflict", "This idempotency key was already used with another request.")
	case errors.Is(err, ErrNotFound):
		writeError(writer, http.StatusNotFound, "meeting_package_not_found", "The meeting package was not found.")
	case errors.Is(err, ErrAlreadySold):
		writeError(writer, http.StatusConflict, "meeting_package_already_sold", "A package with purchases cannot be deleted.")
	default:
		handler.internalError(writer, request, operation, err)
	}
	return true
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
	writer.Header().Set("Cache-Control", "private, no-store")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}
