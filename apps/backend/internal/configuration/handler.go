package configuration

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"lms.local/platform/internal/identity"
)

const (
	adminSettingsPermission = "admin_settings_general"
	adminThemesPermission   = "admin_themes"
)

var (
	idempotencyPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{15,127}$`)
	timezonePattern    = regexp.MustCompile(`^(?:UTC|[A-Za-z_]+(?:/[A-Za-z0-9_+.-]+)+)$`)
)

type Handler struct {
	repository Repository
	admin      AdminRepository
	auth       *identity.Middleware
	logger     *slog.Logger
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

func (handler *Handler) EnableAdministration(repository AdminRepository, auth *identity.Middleware) *Handler {
	handler.admin, handler.auth = repository, auth
	return handler
}

func (handler *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v3/configuration/public", handler.public)
	if handler.admin != nil && handler.auth != nil {
		read := handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission(adminSettingsPermission, identity.RequirePermission(adminThemesPermission, http.HandlerFunc(handler.adminShow)))))
		update := handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission(adminSettingsPermission, identity.RequirePermission(adminThemesPermission, http.HandlerFunc(handler.adminUpdate)))))
		mux.Handle("GET /api/v3/admin/configuration/public", read)
		mux.Handle("PATCH /api/v3/admin/configuration/public", update)
	}
}

type updateInput struct {
	Version int64 `json:"version"`
	Brand   Brand `json:"brand"`
	Theme   struct {
		DefaultColorMode string            `json:"default_color_mode"`
		LightColors      map[string]string `json:"light_colors"`
		DarkColors       map[string]string `json:"dark_colors"`
	} `json:"theme"`
	Navigation      Navigation      `json:"navigation"`
	Footer          Footer          `json:"footer"`
	Features        map[string]bool `json:"features"`
	HomeLandingSlug string          `json:"home_landing_slug"`
}

func (handler *Handler) public(writer http.ResponseWriter, request *http.Request) {
	configuration, err := handler.repository.Public(request.Context(), locale(request))
	if err != nil {
		handler.logger.Error("load public configuration", "error", err, "request_id", request.Header.Get("X-Request-ID"))
		writeJSON(writer, http.StatusInternalServerError, envelope{Success: false, Error: map[string]string{"code": "internal_error", "message": "La configuration publique est temporairement indisponible."}, Meta: map[string]string{"api_version": "v3"}})
		return
	}
	writer.Header().Set("Cache-Control", "public, max-age=300, stale-while-revalidate=900")
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: configuration, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) adminShow(writer http.ResponseWriter, request *http.Request) {
	result, err := handler.admin.Admin(request.Context(), locale(request))
	if err != nil {
		handler.internalError(writer, request, "load administrative configuration", err)
		return
	}
	writer.Header().Set("Cache-Control", "private, no-store")
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) adminUpdate(writer http.ResponseWriter, request *http.Request) {
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !idempotencyPattern.MatchString(key) {
		writeJSON(writer, http.StatusUnprocessableEntity, envelope{Success: false, Error: map[string]string{"code": "validation_failed", "message": "Une clé d’idempotence valide est obligatoire."}})
		return
	}
	var input updateInput
	request.Body = http.MaxBytesReader(writer, request.Body, 256<<10)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeJSON(writer, http.StatusUnprocessableEntity, envelope{Success: false, Error: map[string]string{"code": "validation_failed", "message": "La configuration envoyée est invalide."}})
		return
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeJSON(writer, http.StatusUnprocessableEntity, envelope{Success: false, Error: map[string]string{"code": "validation_failed", "message": "Une seule configuration JSON est acceptée."}})
		return
	}
	normalizeUpdate(&input)
	if message := validateUpdate(input); message != "" {
		writeJSON(writer, http.StatusUnprocessableEntity, envelope{Success: false, Error: map[string]string{"code": "validation_failed", "message": message}})
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.admin.Update(request.Context(), UpdateCommand{
		ActorID: principal.ID, IdempotencyKey: key, ExpectedVersion: input.Version, Brand: input.Brand,
		DefaultColorMode: input.Theme.DefaultColorMode, LightColors: input.Theme.LightColors, DarkColors: input.Theme.DarkColors,
		Navigation: input.Navigation, Footer: input.Footer, Features: input.Features, HomeLandingSlug: input.HomeLandingSlug,
	}, locale(request))
	if err != nil {
		switch {
		case errors.Is(err, ErrVersionConflict):
			writeJSON(writer, http.StatusConflict, envelope{Success: false, Error: map[string]string{"code": "version_conflict", "message": "La configuration a changé. Rechargez-la avant de réessayer."}})
		case errors.Is(err, ErrIdempotencyConflict):
			writeJSON(writer, http.StatusConflict, envelope{Success: false, Error: map[string]string{"code": "idempotency_conflict", "message": "Cette clé d’idempotence est déjà utilisée pour une autre modification."}})
		case errors.Is(err, ErrLandingNotFound):
			writeJSON(writer, http.StatusUnprocessableEntity, envelope{Success: false, Error: map[string]string{"code": "validation_failed", "message": "La page d’accueil sélectionnée est introuvable ou désactivée."}})
		default:
			handler.internalError(writer, request, "update administrative configuration", err)
		}
		return
	}
	writer.Header().Set("Cache-Control", "private, no-store")
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func normalizeUpdate(input *updateInput) {
	input.Brand.Name = strings.TrimSpace(input.Brand.Name)
	input.Brand.DefaultLocale = normalizeLocale(input.Brand.DefaultLocale)
	input.Brand.Timezone = strings.TrimSpace(input.Brand.Timezone)
	input.Brand.Currency = strings.ToUpper(strings.TrimSpace(input.Brand.Currency))
	input.Brand.Logo, input.Brand.DarkLogo = strings.TrimSpace(input.Brand.Logo), strings.TrimSpace(input.Brand.DarkLogo)
	input.Brand.Mark, input.Brand.DarkMark, input.Brand.Favicon = strings.TrimSpace(input.Brand.Mark), strings.TrimSpace(input.Brand.DarkMark), strings.TrimSpace(input.Brand.Favicon)
	input.Theme.DefaultColorMode = strings.ToLower(strings.TrimSpace(input.Theme.DefaultColorMode))
	input.Footer.Copyright, input.HomeLandingSlug = strings.TrimSpace(input.Footer.Copyright), strings.TrimSpace(input.HomeLandingSlug)
	input.Brand.SupportedLocales = normalizeLocaleValues(input.Brand.SupportedLocales)
	input.Brand.RTLLocales = normalizeLocaleValues(input.Brand.RTLLocales)
	for index := range input.Navigation.Links {
		input.Navigation.Links[index].Title, input.Navigation.Links[index].URL = strings.TrimSpace(input.Navigation.Links[index].Title), strings.TrimSpace(input.Navigation.Links[index].URL)
	}
	for index := range input.Navigation.Buttons {
		entry := &input.Navigation.Buttons[index]
		entry.Title, entry.URL, entry.Icon, entry.Role = strings.TrimSpace(entry.Title), strings.TrimSpace(entry.URL), strings.TrimSpace(entry.Icon), strings.TrimSpace(entry.Role)
	}
}

func validateUpdate(input updateInput) string {
	if input.Version < 1 || utf8.RuneCountInString(input.Brand.Name) < 2 || utf8.RuneCountInString(input.Brand.Name) > 120 {
		return "Le nom de la plateforme et la version courante sont obligatoires."
	}
	for _, asset := range []string{input.Brand.Logo, input.Brand.DarkLogo, input.Brand.Mark, input.Brand.DarkMark, input.Brand.Favicon} {
		if asset != "" && !assetPattern.MatchString(asset) {
			return "Un chemin d’identité visuelle est invalide."
		}
	}
	if input.Brand.DefaultLocale == "" || len(input.Brand.SupportedLocales) == 0 || len(input.Brand.SupportedLocales) > 20 || !containsString(input.Brand.SupportedLocales, input.Brand.DefaultLocale) {
		return "La langue par défaut doit appartenir aux langues disponibles."
	}
	if !timezonePattern.MatchString(input.Brand.Timezone) || !currencyPattern.MatchString(input.Brand.Currency) {
		return "Le fuseau horaire ou la devise est invalide."
	}
	if input.Theme.DefaultColorMode != "light" && input.Theme.DefaultColorMode != "dark" {
		return "Le mode de couleur par défaut est invalide."
	}
	if message := validateColors(input.Theme.LightColors, input.Theme.DarkColors); message != "" {
		return message
	}
	if len(input.Navigation.Links) > 20 || len(input.Navigation.Buttons) > 10 {
		return "La navigation contient trop d’éléments."
	}
	for _, entry := range append(append([]NavigationLink{}, input.Navigation.Links...), input.Navigation.Buttons...) {
		if utf8.RuneCountInString(entry.Title) < 1 || utf8.RuneCountInString(entry.Title) > 80 || !urlPattern.MatchString(entry.URL) || (entry.Icon != "" && !iconPattern.MatchString(entry.Icon)) || (entry.Role != "" && !keyPattern.MatchString(entry.Role)) {
			return "Un lien de navigation est invalide."
		}
	}
	if utf8.RuneCountInString(input.Footer.Copyright) < 1 || utf8.RuneCountInString(input.Footer.Copyright) > 240 {
		return "Le copyright est obligatoire et ne peut pas dépasser 240 caractères."
	}
	if len(input.Features) > 128 {
		return "Trop de fonctionnalités ont été envoyées."
	}
	for key := range input.Features {
		if !keyPattern.MatchString(key) {
			return "Une clé de fonctionnalité est invalide."
		}
	}
	if input.HomeLandingSlug != "" && !slugPattern.MatchString(input.HomeLandingSlug) {
		return "L’identifiant de la page d’accueil est invalide."
	}
	return ""
}

func validateColors(groups ...map[string]string) string {
	for _, group := range groups {
		if len(group) == 0 || len(group) > len(colorKeys) {
			return "Chaque palette doit contenir les couleurs du thème."
		}
		for key, value := range group {
			if !colorKeys[key] || !colorPattern.MatchString(value) {
				return "Une couleur du thème est invalide."
			}
		}
	}
	return ""
}

func normalizeLocaleValues(values []string) []string {
	result, seen := []string{}, map[string]bool{}
	for _, value := range values {
		value = normalizeLocale(value)
		if value != "" && !seen[value] {
			seen[value] = true
			result = append(result, value)
		}
	}
	return result
}

func containsString(values []string, expected string) bool {
	for _, value := range values {
		if value == expected {
			return true
		}
	}
	return false
}

func (handler *Handler) internalError(writer http.ResponseWriter, request *http.Request, operation string, err error) {
	handler.logger.Error(operation, "error", err, "request_id", request.Header.Get("X-Request-ID"))
	writeJSON(writer, http.StatusInternalServerError, envelope{Success: false, Error: map[string]string{"code": "internal_error", "message": "La configuration est temporairement indisponible."}})
}

func locale(request *http.Request) string {
	value := strings.ToLower(strings.TrimSpace(request.URL.Query().Get("locale")))
	if value == "" {
		value = strings.ToLower(strings.TrimSpace(request.Header.Get("Accept-Language")))
	}
	if index := strings.IndexAny(value, ",;"); index >= 0 {
		value = value[:index]
	}
	if index := strings.Index(value, "-"); index >= 0 {
		value = value[:index]
	}
	if value == "" || len(value) > 16 {
		return "fr"
	}
	return value
}

func writeJSON(writer http.ResponseWriter, status int, payload envelope) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}
