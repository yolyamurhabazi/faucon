package regions

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"lms.local/platform/internal/identity"
)

var identifierPattern = regexp.MustCompile(`^(?:[1-9][0-9]{0,18}|[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})$`)

type Handler struct {
	repository Repository
	admin      AdminRepository
	auth       *identity.Middleware
	logger     *slog.Logger
}

func NewHandler(repository Repository, logger *slog.Logger) *Handler {
	return &Handler{repository: repository, logger: logger}
}

func (handler *Handler) EnableAdministration(repository AdminRepository, auth *identity.Middleware) *Handler {
	handler.admin = repository
	handler.auth = auth
	return handler
}

func (handler *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v3/regions/countries", handler.countries)
	mux.HandleFunc("GET /api/v3/regions/countries/{country}/provinces", handler.provinces)
	mux.HandleFunc("GET /api/v3/regions/provinces/{province}/cities", handler.cities)
	mux.HandleFunc("GET /api/v3/regions/cities/{city}/districts", handler.districts)
	if handler.admin != nil && handler.auth != nil {
		read := func(permission string, next http.HandlerFunc) http.Handler {
			return handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission(permission, next)))
		}
		write := func(permission string, next http.HandlerFunc) http.Handler {
			return handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission(permission, next)))
		}
		mux.Handle("GET /api/v3/admin/regions/countries", read("admin_regions_countries", handler.adminCountries))
		mux.Handle("GET /api/v3/admin/regions/provinces", read("admin_regions_provinces", handler.adminProvinces))
		mux.Handle("GET /api/v3/admin/regions/cities", read("admin_regions_cities", handler.adminCities))
		mux.Handle("GET /api/v3/admin/regions/districts", read("admin_regions_districts", handler.adminDistricts))
		mux.Handle("GET /api/v3/admin/regions/{identifier}", read("admin_regions_edit", handler.adminShow))
		mux.Handle("POST /api/v3/admin/regions", write("admin_regions_create", handler.adminCreate))
		mux.Handle("PATCH /api/v3/admin/regions/{identifier}", write("admin_regions_edit", handler.adminUpdate))
		mux.Handle("DELETE /api/v3/admin/regions/{identifier}", write("admin_regions_delete", handler.adminDelete))
	}
}

func (handler *Handler) adminCountries(writer http.ResponseWriter, request *http.Request) {
	handler.adminList(writer, request, "country")
}
func (handler *Handler) adminProvinces(writer http.ResponseWriter, request *http.Request) {
	handler.adminList(writer, request, "province")
}
func (handler *Handler) adminCities(writer http.ResponseWriter, request *http.Request) {
	handler.adminList(writer, request, "city")
}
func (handler *Handler) adminDistricts(writer http.ResponseWriter, request *http.Request) {
	handler.adminList(writer, request, "district")
}

func (handler *Handler) adminList(writer http.ResponseWriter, request *http.Request, kind string) {
	page, _ := strconv.Atoi(request.URL.Query().Get("page"))
	perPage, _ := strconv.Atoi(request.URL.Query().Get("per_page"))
	search := strings.TrimSpace(request.URL.Query().Get("search"))
	if utf8.RuneCountInString(search) > 160 || page < 0 || perPage < 0 || perPage > 100 {
		adminError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les filtres géographiques sont invalides.")
		return
	}
	result, err := handler.admin.ListAdmin(request.Context(), AdminQuery{Type: kind, Search: search, Page: page, PerPage: perPage})
	if err != nil {
		handler.adminInternal(writer, request, "list administrative regions", err)
		return
	}
	writeAdminJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result.Items, "meta": map[string]any{"api_version": "v3", "pagination": result.Page, "types": RegionTypes}})
}

func (handler *Handler) adminShow(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	if !identifierPattern.MatchString(identifier) {
		adminError(writer, http.StatusNotFound, "not_found", "Région introuvable.")
		return
	}
	item, err := handler.admin.FindAdmin(request.Context(), identifier)
	if errors.Is(err, ErrAdminNotFound) {
		adminError(writer, http.StatusNotFound, "not_found", "Région introuvable.")
		return
	}
	if err != nil {
		handler.adminInternal(writer, request, "show administrative region", err)
		return
	}
	writeAdminJSON(writer, http.StatusOK, map[string]any{"success": true, "data": item, "meta": map[string]string{"api_version": "v3"}})
}

type adminRegionInput struct {
	Version    int64    `json:"version"`
	Type       string   `json:"type"`
	Title      string   `json:"title"`
	CountryID  string   `json:"country_id"`
	ProvinceID string   `json:"province_id"`
	CityID     string   `json:"city_id"`
	Latitude   *float64 `json:"latitude"`
	Longitude  *float64 `json:"longitude"`
}

func (handler *Handler) adminCreate(writer http.ResponseWriter, request *http.Request) {
	input, key, ok := decodeAdminRegion(writer, request, false)
	if !ok {
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.admin.CreateAdmin(request.Context(), AdminCreateCommand{ActorID: principal.ID, IdempotencyKey: key, Input: toAdminInput(input)})
	if handler.adminMutationError(writer, request, "create administrative region", err) {
		return
	}
	writeAdminJSON(writer, http.StatusCreated, map[string]any{"success": true, "data": result, "meta": map[string]string{"api_version": "v3"}})
}

func (handler *Handler) adminUpdate(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	input, key, ok := decodeAdminRegion(writer, request, true)
	if !ok {
		return
	}
	if !identifierPattern.MatchString(identifier) {
		adminError(writer, http.StatusUnprocessableEntity, "validation_failed", "La région est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.admin.UpdateAdmin(request.Context(), AdminUpdateCommand{ActorID: principal.ID, RegionID: identifier, IdempotencyKey: key, ExpectedVersion: input.Version, Input: toAdminInput(input)})
	if handler.adminMutationError(writer, request, "update administrative region", err) {
		return
	}
	writeAdminJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result, "meta": map[string]string{"api_version": "v3"}})
}

func (handler *Handler) adminDelete(writer http.ResponseWriter, request *http.Request) {
	identifier, key := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !identifierPattern.MatchString(identifier) || uuid.Validate(key) != nil {
		adminError(writer, http.StatusUnprocessableEntity, "validation_failed", "La suppression est invalide.")
		return
	}
	var input struct {
		Version int64 `json:"version"`
	}
	if !decodeAdminJSON(writer, request, 2048, &input) {
		return
	}
	if input.Version < 1 {
		adminError(writer, http.StatusUnprocessableEntity, "validation_failed", "La suppression est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.admin.DeleteAdmin(request.Context(), AdminDeleteCommand{ActorID: principal.ID, RegionID: identifier, IdempotencyKey: key, ExpectedVersion: input.Version})
	if handler.adminMutationError(writer, request, "delete administrative region", err) {
		return
	}
	writeAdminJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result, "meta": map[string]string{"api_version": "v3"}})
}

func decodeAdminRegion(writer http.ResponseWriter, request *http.Request, updating bool) (adminRegionInput, string, bool) {
	var input adminRegionInput
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if uuid.Validate(key) != nil || !decodeAdminJSON(writer, request, 16*1024, &input) {
		if uuid.Validate(key) != nil {
			adminError(writer, http.StatusUnprocessableEntity, "validation_failed", "La clé d’idempotence est invalide.")
		}
		return input, key, false
	}
	input.Type, input.Title = strings.TrimSpace(input.Type), strings.TrimSpace(input.Title)
	input.CountryID, input.ProvinceID, input.CityID = strings.TrimSpace(input.CountryID), strings.TrimSpace(input.ProvinceID), strings.TrimSpace(input.CityID)
	validParents := true
	for _, value := range []string{input.CountryID, input.ProvinceID, input.CityID} {
		validParents = validParents && (value == "" || uuid.Validate(value) == nil)
	}
	validCoordinates := input.Latitude != nil && input.Longitude != nil && !math.IsNaN(*input.Latitude) && !math.IsNaN(*input.Longitude) && !math.IsInf(*input.Latitude, 0) && !math.IsInf(*input.Longitude, 0) && *input.Latitude >= -90 && *input.Latitude <= 90 && *input.Longitude >= -180 && *input.Longitude <= 180
	if (updating && input.Version < 1) || !validRegionType(input.Type) || utf8.RuneCountInString(input.Title) < 2 || utf8.RuneCountInString(input.Title) > 255 || !validParents || !validCoordinates {
		adminError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les informations géographiques sont invalides.")
		return input, key, false
	}
	return input, key, true
}

func toAdminInput(input adminRegionInput) AdminRegionInput {
	return AdminRegionInput{Type: input.Type, Title: input.Title, CountryID: input.CountryID, ProvinceID: input.ProvinceID, CityID: input.CityID, Latitude: *input.Latitude, Longitude: *input.Longitude}
}

func validRegionType(value string) bool {
	for _, candidate := range RegionTypes {
		if value == candidate {
			return true
		}
	}
	return false
}

func decodeAdminJSON(writer http.ResponseWriter, request *http.Request, maximum int64, destination any) bool {
	request.Body = http.MaxBytesReader(writer, request.Body, maximum)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		adminError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le document JSON est invalide.")
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		adminError(writer, http.StatusUnprocessableEntity, "validation_failed", "Un seul document JSON est accepté.")
		return false
	}
	return true
}

func (handler *Handler) adminMutationError(writer http.ResponseWriter, request *http.Request, operation string, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrAdminNotFound):
		adminError(writer, http.StatusNotFound, "not_found", "Région introuvable.")
	case errors.Is(err, ErrAdminVersionConflict):
		adminError(writer, http.StatusConflict, "version_conflict", "La région a changé. Rechargez-la.")
	case errors.Is(err, ErrAdminInvalidHierarchy):
		adminError(writer, http.StatusUnprocessableEntity, "invalid_hierarchy", "La hiérarchie géographique est incohérente.")
	case errors.Is(err, ErrAdminRegionInUse):
		adminError(writer, http.StatusConflict, "region_in_use", "Cette région possède encore des dépendances.")
	case errors.Is(err, ErrAdminIdempotencyConflict):
		adminError(writer, http.StatusConflict, "idempotency_conflict", "Cette clé est déjà utilisée pour une autre action.")
	default:
		handler.adminInternal(writer, request, operation, err)
	}
	return true
}

func (handler *Handler) adminInternal(writer http.ResponseWriter, request *http.Request, operation string, err error) {
	handler.logger.Error(operation, "error", err, "request_id", request.Header.Get("X-Request-ID"))
	adminError(writer, http.StatusInternalServerError, "internal_error", "L’administration géographique est temporairement indisponible.")
}

func adminError(writer http.ResponseWriter, status int, code, message string) {
	writeAdminJSON(writer, status, map[string]any{"success": false, "error": map[string]string{"code": code, "message": message}, "meta": map[string]string{"api_version": "v3"}})
}

func writeAdminJSON(writer http.ResponseWriter, status int, payload any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.Header().Set("Cache-Control", "private, no-store")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}

func (handler *Handler) countries(writer http.ResponseWriter, request *http.Request) {
	items, err := handler.repository.Countries(request.Context())
	handler.respond(writer, request, "list countries", items, err)
}

func (handler *Handler) provinces(writer http.ResponseWriter, request *http.Request) {
	handler.children(writer, request, "country", request.PathValue("country"), handler.repository.Provinces)
}

func (handler *Handler) cities(writer http.ResponseWriter, request *http.Request) {
	handler.children(writer, request, "province", request.PathValue("province"), handler.repository.Cities)
}

func (handler *Handler) districts(writer http.ResponseWriter, request *http.Request) {
	handler.children(writer, request, "city", request.PathValue("city"), handler.repository.Districts)
}

func (handler *Handler) children(writer http.ResponseWriter, request *http.Request, parentType, identifier string, load func(context.Context, string) ([]Region, error)) {
	identifier = strings.TrimSpace(identifier)
	if !identifierPattern.MatchString(identifier) {
		writeJSON(writer, http.StatusNotFound, map[string]any{"success": false, "error": map[string]string{"code": parentType + "_not_found", "message": "Geographic parent not found."}})
		return
	}
	items, err := load(request.Context(), identifier)
	handler.respond(writer, request, "list "+parentType+" children", items, err)
}

func (handler *Handler) respond(writer http.ResponseWriter, request *http.Request, operation string, items []Region, err error) {
	if err != nil {
		handler.logger.Error(operation, "error", err, "path", request.URL.Path)
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"success": false, "error": map[string]string{"code": "internal_error", "message": "An unexpected error occurred."}})
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"success": true, "data": items, "meta": map[string]any{"api_version": "v3", "count": len(items)}})
}

func writeJSON(writer http.ResponseWriter, status int, payload any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.Header().Set("Cache-Control", "public, max-age=300, stale-while-revalidate=600")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}
