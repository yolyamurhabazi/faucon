package accountadministration

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/mail"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"lms.local/platform/internal/identity"
)

type Handler struct {
	repository Repository
	auth       *identity.Middleware
	logger     *slog.Logger
	pepper     []byte
}

var roleCodePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{2,63}$`)
var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{2,63}$`)
var localePattern = regexp.MustCompile(`^[A-Za-z]{2,8}(?:-[A-Za-z0-9]{1,8})*$`)
var currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)

type envelope struct {
	Success bool `json:"success"`
	Data    any  `json:"data,omitempty"`
	Error   any  `json:"error,omitempty"`
	Meta    any  `json:"meta,omitempty"`
}

func NewHandler(repository Repository, auth *identity.Middleware, logger *slog.Logger, pepper string) *Handler {
	return &Handler{repository: repository, auth: auth, logger: logger, pepper: []byte(pepper)}
}

func (handler *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/v3/admin/accounts", handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission("admin_users_list", http.HandlerFunc(handler.list)))))
	mux.Handle("GET /api/v3/admin/accounts/export", handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission("admin_users_export_excel", http.HandlerFunc(handler.export)))))
	mux.Handle("POST /api/v3/admin/accounts", handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission("admin_users_create", http.HandlerFunc(handler.create)))))
	mux.Handle("GET /api/v3/admin/account-role-options", handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission("admin_users_edit", http.HandlerFunc(handler.roleOptions)))))
	mux.Handle("GET /api/v3/admin/account-editing-options", handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission("admin_users_edit", http.HandlerFunc(handler.editingOptions)))))
	mux.Handle("GET /api/v3/admin/account-provisioning-options", handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission("admin_users_create", http.HandlerFunc(handler.provisioningOptions)))))
	mux.Handle("GET /api/v3/admin/accounts/legacy/{legacyID}", handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission("admin_users_list", http.HandlerFunc(handler.showLegacy)))))
	mux.Handle("GET /api/v3/admin/accounts/{identifier}", handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission("admin_users_list", http.HandlerFunc(handler.show)))))
	mux.Handle("PATCH /api/v3/admin/accounts/{identifier}", handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission("admin_users_edit", http.HandlerFunc(handler.update)))))
	mux.Handle("PATCH /api/v3/admin/accounts/{identifier}/profile", handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission("admin_users_edit", http.HandlerFunc(handler.updateIdentity)))))
	mux.Handle("PATCH /api/v3/admin/accounts/{identifier}/suspension", handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission("admin_users_edit", http.HandlerFunc(handler.updateSuspension)))))
	mux.Handle("POST /api/v3/admin/accounts/{identifier}/revoke-sessions", handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission("admin_users_edit", http.HandlerFunc(handler.revokeSessions)))))
}

func (handler *Handler) editingOptions(writer http.ResponseWriter, request *http.Request) {
	groups, err := handler.repository.GroupOptions(request.Context())
	if err != nil {
		handler.internalError(writer, request, "list account editing groups", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: map[string]any{"groups": groups}, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) provisioningOptions(writer http.ResponseWriter, request *http.Request) {
	locale := strings.ToLower(strings.TrimSpace(strings.Split(request.Header.Get("Accept-Language"), ",")[0]))
	if separator := strings.Index(locale, "-"); separator > 0 {
		locale = locale[:separator]
	}
	if locale == "" || utf8.RuneCountInString(locale) > 16 {
		locale = "fr"
	}
	roles, err := handler.repository.RoleOptions(request.Context(), locale)
	if err != nil {
		handler.internalError(writer, request, "list account provisioning roles", err)
		return
	}
	groups, err := handler.repository.GroupOptions(request.Context())
	if err != nil {
		handler.internalError(writer, request, "list account provisioning groups", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: map[string]any{"roles": roles, "groups": groups}, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) create(writer http.ResponseWriter, request *http.Request) {
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if uuid.Validate(key) != nil || len(handler.pepper) < 32 {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La création du compte est invalide.")
		return
	}
	var input struct {
		DisplayName     string   `json:"display_name"`
		Username        string   `json:"username"`
		Email           string   `json:"email"`
		Mobile          string   `json:"mobile"`
		Password        string   `json:"password"`
		Status          string   `json:"status"`
		ContactVerified bool     `json:"contact_verified"`
		AccessContent   bool     `json:"access_content"`
		RoleIDs         []string `json:"role_ids"`
		PrimaryRoleID   string   `json:"primary_role_id"`
		GroupID         string   `json:"group_id"`
		Locale          string   `json:"locale"`
		Timezone        string   `json:"timezone"`
	}
	request.Body = http.MaxBytesReader(writer, request.Body, 32<<10)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les informations du compte sont invalides.")
		return
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Un seul document JSON est accepté.")
		return
	}
	input.DisplayName = strings.Join(strings.Fields(strings.TrimSpace(input.DisplayName)), " ")
	input.Username = strings.TrimSpace(input.Username)
	input.Email = strings.ToLower(strings.TrimSpace(input.Email))
	var mobileValid bool
	input.Mobile, mobileValid = normalizeMobile(input.Mobile)
	input.Status = strings.ToLower(strings.TrimSpace(input.Status))
	input.PrimaryRoleID = strings.TrimSpace(input.PrimaryRoleID)
	input.GroupID = strings.TrimSpace(input.GroupID)
	input.Locale = strings.TrimSpace(input.Locale)
	input.Timezone = strings.TrimSpace(input.Timezone)
	if input.Locale == "" {
		input.Locale = "fr"
	}
	if input.Timezone == "" {
		input.Timezone = "UTC"
	}
	if count := utf8.RuneCountInString(input.DisplayName); count < 3 || count > 120 || (input.Username != "" && !usernamePattern.MatchString(input.Username)) || !oneOf(input.Status, "active", "pending", "inactive") || !localePattern.MatchString(input.Locale) || len(input.Locale) > 32 || len(input.Timezone) > 64 {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le nom, l’identifiant, le statut ou les préférences sont invalides.")
		return
	}
	if input.Email == "" && input.Mobile == "" {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Renseignez un e-mail ou un numéro de mobile.")
		return
	}
	if input.Email != "" {
		address, err := mail.ParseAddress(input.Email)
		if err != nil || !strings.EqualFold(address.Address, input.Email) || len(input.Email) > 254 {
			writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "L’adresse e-mail est invalide.")
			return
		}
	}
	if !mobileValid {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le numéro de mobile est invalide.")
		return
	}
	if len([]byte(input.Password)) < 8 || len([]byte(input.Password)) > 72 {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le mot de passe doit contenir entre 8 et 72 caractères.")
		return
	}
	if len(input.RoleIDs) < 1 || len(input.RoleIDs) > 32 || uuid.Validate(input.PrimaryRoleID) != nil || (input.GroupID != "" && uuid.Validate(input.GroupID) != nil) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Sélectionnez des rôles valides et un rôle principal.")
		return
	}
	seen := make(map[string]struct{}, len(input.RoleIDs))
	roles := make([]string, 0, len(input.RoleIDs))
	for _, roleID := range input.RoleIDs {
		roleID = strings.TrimSpace(roleID)
		if uuid.Validate(roleID) != nil {
			writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Un rôle sélectionné est invalide.")
			return
		}
		if _, duplicate := seen[roleID]; duplicate {
			writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Un rôle ne peut être sélectionné qu’une fois.")
			return
		}
		seen[roleID] = struct{}{}
		roles = append(roles, roleID)
	}
	if _, selected := seen[input.PrimaryRoleID]; !selected {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le rôle principal doit faire partie des rôles sélectionnés.")
		return
	}
	if _, err := time.LoadLocation(input.Timezone); err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le fuseau horaire est invalide.")
		return
	}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		handler.internalError(writer, request, "hash administrative account password", err)
		return
	}
	fingerprint := hmac.New(sha256.New, handler.pepper)
	_, _ = fingerprint.Write([]byte("administrative-account-password:" + input.Password))
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Create(request.Context(), CreateCommand{ActorID: principal.ID, IdempotencyKey: key, DisplayName: input.DisplayName, Username: input.Username, Email: input.Email, Mobile: input.Mobile, PasswordHash: string(passwordHash), PasswordFingerprint: string(fingerprint.Sum(nil)), Status: input.Status, ContactVerified: input.ContactVerified, AccessContent: input.AccessContent, RoleIDs: roles, PrimaryRoleID: input.PrimaryRoleID, GroupID: input.GroupID, Locale: input.Locale, Timezone: input.Timezone})
	if handler.mutationError(writer, request, "create administrative account", err) {
		return
	}
	status := http.StatusCreated
	if result.Reused {
		status = http.StatusOK
	}
	writeJSON(writer, status, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) roleOptions(writer http.ResponseWriter, request *http.Request) {
	locale := strings.ToLower(strings.TrimSpace(strings.Split(request.Header.Get("Accept-Language"), ",")[0]))
	if separator := strings.Index(locale, "-"); separator > 0 {
		locale = locale[:separator]
	}
	if locale == "" || utf8.RuneCountInString(locale) > 16 {
		locale = "fr"
	}
	items, err := handler.repository.RoleOptions(request.Context(), locale)
	if err != nil {
		handler.internalError(writer, request, "list assignable account roles", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: items, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) list(writer http.ResponseWriter, request *http.Request) {
	values := request.URL.Query()
	page, _ := strconv.Atoi(values.Get("page"))
	perPage, _ := strconv.Atoi(values.Get("per_page"))
	query := Query{Search: strings.TrimSpace(values.Get("search")), Status: strings.TrimSpace(values.Get("status")), Role: strings.TrimSpace(values.Get("role")), Verification: strings.TrimSpace(values.Get("verification")), Access: strings.TrimSpace(values.Get("access")), Suspension: strings.TrimSpace(values.Get("suspension")), Page: page, PerPage: perPage}
	if utf8.RuneCountInString(query.Search) > 160 || !oneOf(query.Status, "", "active", "pending", "inactive") || (query.Role != "" && !roleCodePattern.MatchString(query.Role)) || !oneOf(query.Verification, "", "verified", "unverified") || !oneOf(query.Access, "", "allowed", "blocked") || !oneOf(query.Suspension, "", "none", "scheduled", "active", "expired") || page < 0 || perPage < 0 || perPage > 100 {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les filtres des comptes sont invalides.")
		return
	}
	result, err := handler.repository.List(request.Context(), query)
	if err != nil {
		handler.internalError(writer, request, "list administrative accounts", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result.Items, Meta: map[string]any{"api_version": "v3", "pagination": result.Page}})
}

func (handler *Handler) export(writer http.ResponseWriter, request *http.Request) {
	values := request.URL.Query()
	query := Query{Search: strings.TrimSpace(values.Get("search")), Status: strings.TrimSpace(values.Get("status")), Role: strings.TrimSpace(values.Get("role")), Verification: strings.TrimSpace(values.Get("verification")), Access: strings.TrimSpace(values.Get("access")), Suspension: strings.TrimSpace(values.Get("suspension"))}
	if utf8.RuneCountInString(query.Search) > 160 || !oneOf(query.Status, "", "active", "pending", "inactive") || (query.Role != "" && !roleCodePattern.MatchString(query.Role)) || !oneOf(query.Verification, "", "verified", "unverified") || !oneOf(query.Access, "", "allowed", "blocked") || !oneOf(query.Suspension, "", "none", "scheduled", "active", "expired") {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les filtres de l’export sont invalides.")
		return
	}
	items, err := handler.repository.Export(request.Context(), query)
	if errors.Is(err, ErrExportTooLarge) {
		writeError(writer, http.StatusRequestEntityTooLarge, "export_too_large", "L’export dépasse 100 000 comptes. Ajoutez des filtres.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "export administrative accounts", err)
		return
	}
	writer.Header().Set("Content-Type", "text/csv; charset=utf-8")
	writer.Header().Set("Content-Disposition", `attachment; filename="accounts-`+time.Now().UTC().Format("20060102-150405")+`.csv"`)
	writer.Header().Set("Cache-Control", "private, no-store")
	writer.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = writer.Write([]byte{0xef, 0xbb, 0xbf})
	csvWriter := csv.NewWriter(writer)
	_ = csvWriter.Write([]string{"public_id", "legacy_id", "name", "roles", "email", "mobile", "status", "verified", "content_access", "banned", "group", "created_at", "updated_at"})
	for _, item := range items {
		legacyID := ""
		if item.LegacyID != nil {
			legacyID = strconv.FormatInt(*item.LegacyID, 10)
		}
		_ = csvWriter.Write([]string{safeCSVCell(item.PublicID), safeCSVCell(legacyID), safeCSVCell(item.DisplayName), safeCSVCell(strings.Join(item.Roles, "|")), safeCSVCell(item.Email), safeCSVCell(item.Mobile), safeCSVCell(item.Status), strconv.FormatBool(item.ContactVerified), strconv.FormatBool(item.AccessContent), strconv.FormatBool(item.Banned), safeCSVCell(item.GroupName), item.CreatedAt.UTC().Format(time.RFC3339), item.UpdatedAt.UTC().Format(time.RFC3339)})
	}
	csvWriter.Flush()
	if err := csvWriter.Error(); err != nil {
		handler.logger.Error("write administrative account export", "error", err, "request_id", request.Header.Get("X-Request-ID"))
	}
}

func (handler *Handler) show(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	if uuid.Validate(identifier) != nil {
		writeError(writer, http.StatusNotFound, "not_found", "Compte introuvable.")
		return
	}
	item, err := handler.repository.Find(request.Context(), identifier)
	if errors.Is(err, ErrNotFound) {
		writeError(writer, http.StatusNotFound, "not_found", "Compte introuvable.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "show administrative account", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: item, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) showLegacy(writer http.ResponseWriter, request *http.Request) {
	legacyID, err := strconv.ParseInt(strings.TrimSpace(request.PathValue("legacyID")), 10, 64)
	if err != nil || legacyID < 1 {
		writeError(writer, http.StatusNotFound, "not_found", "Compte introuvable.")
		return
	}
	item, err := handler.repository.FindLegacy(request.Context(), legacyID)
	if errors.Is(err, ErrNotFound) {
		writeError(writer, http.StatusNotFound, "not_found", "Compte introuvable.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "resolve legacy administrative account", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: item, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) update(writer http.ResponseWriter, request *http.Request) {
	identifier, key := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if uuid.Validate(identifier) != nil || uuid.Validate(key) != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La modification du compte est invalide.")
		return
	}
	var input struct {
		Version         int64     `json:"version"`
		Status          string    `json:"status"`
		ContactVerified bool      `json:"contact_verified"`
		AccessContent   bool      `json:"access_content"`
		RoleIDs         *[]string `json:"role_ids"`
		PrimaryRoleID   *string   `json:"primary_role_id"`
	}
	request.Body = http.MaxBytesReader(writer, request.Body, 16<<10)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La modification du compte est invalide.")
		return
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Un seul document JSON est accepté.")
		return
	}
	input.Status = strings.ToLower(strings.TrimSpace(input.Status))
	if input.Version < 1 || !oneOf(input.Status, "active", "pending", "inactive") {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La version ou le statut du compte est invalide.")
		return
	}
	changeRoles := input.RoleIDs != nil || input.PrimaryRoleID != nil
	roleIDs := []string(nil)
	primaryRoleID := ""
	if changeRoles {
		if input.RoleIDs == nil || input.PrimaryRoleID == nil || len(*input.RoleIDs) < 1 || len(*input.RoleIDs) > 32 {
			writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Sélectionnez entre un et trente-deux rôles et un rôle principal.")
			return
		}
		roleIDs = make([]string, 0, len(*input.RoleIDs))
		seen := make(map[string]struct{}, len(*input.RoleIDs))
		for _, value := range *input.RoleIDs {
			value = strings.TrimSpace(value)
			if uuid.Validate(value) != nil {
				writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Un rôle sélectionné est invalide.")
				return
			}
			if _, duplicate := seen[value]; duplicate {
				writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Un rôle ne peut être sélectionné qu’une fois.")
				return
			}
			seen[value] = struct{}{}
			roleIDs = append(roleIDs, value)
		}
		primaryRoleID = strings.TrimSpace(*input.PrimaryRoleID)
		if uuid.Validate(primaryRoleID) != nil {
			writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le rôle principal est invalide.")
			return
		}
		if _, selected := seen[primaryRoleID]; !selected {
			writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le rôle principal doit faire partie des rôles sélectionnés.")
			return
		}
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Update(request.Context(), UpdateCommand{ActorID: principal.ID, AccountID: identifier, IdempotencyKey: key, ExpectedVersion: input.Version, Status: input.Status, ContactVerified: input.ContactVerified, AccessContent: input.AccessContent, ChangeRoles: changeRoles, RoleIDs: roleIDs, PrimaryRoleID: primaryRoleID})
	if handler.mutationError(writer, request, "update administrative account", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) updateIdentity(writer http.ResponseWriter, request *http.Request) {
	identifier, key := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if uuid.Validate(identifier) != nil || uuid.Validate(key) != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La modification de l’identité est invalide.")
		return
	}
	var input struct {
		Version     int64  `json:"version"`
		DisplayName string `json:"display_name"`
		Username    string `json:"username"`
		Email       string `json:"email"`
		Mobile      string `json:"mobile"`
		Locale      string `json:"locale"`
		Timezone    string `json:"timezone"`
		Currency    string `json:"currency"`
		GroupID     string `json:"group_id"`
	}
	request.Body = http.MaxBytesReader(writer, request.Body, 32<<10)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les informations d’identité sont invalides.")
		return
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Un seul document JSON est accepté.")
		return
	}
	input.DisplayName = strings.Join(strings.Fields(strings.TrimSpace(input.DisplayName)), " ")
	input.Username = strings.TrimSpace(input.Username)
	input.Email = strings.ToLower(strings.TrimSpace(input.Email))
	var mobileValid bool
	input.Mobile, mobileValid = normalizeMobile(input.Mobile)
	input.Locale = strings.TrimSpace(input.Locale)
	input.Timezone = strings.TrimSpace(input.Timezone)
	input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
	input.GroupID = strings.TrimSpace(input.GroupID)
	if input.Locale == "" {
		input.Locale = "fr"
	}
	if input.Timezone == "" {
		input.Timezone = "UTC"
	}
	if count := utf8.RuneCountInString(input.DisplayName); input.Version < 1 || count < 3 || count > 120 || (input.Username != "" && !usernamePattern.MatchString(input.Username)) || !localePattern.MatchString(input.Locale) || len(input.Locale) > 32 || len(input.Timezone) > 64 || (input.Currency != "" && !currencyPattern.MatchString(input.Currency)) || (input.GroupID != "" && uuid.Validate(input.GroupID) != nil) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le nom, l’identifiant, les préférences ou le groupe sont invalides.")
		return
	}
	if input.Username == "" && input.Email == "" && input.Mobile == "" {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Conservez au moins un identifiant, un e-mail ou un numéro de mobile.")
		return
	}
	if input.Email != "" {
		address, err := mail.ParseAddress(input.Email)
		if err != nil || !strings.EqualFold(address.Address, input.Email) || len(input.Email) > 254 {
			writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "L’adresse e-mail est invalide.")
			return
		}
	}
	if !mobileValid {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le numéro de mobile est invalide.")
		return
	}
	if _, err := time.LoadLocation(input.Timezone); err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le fuseau horaire est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.UpdateIdentity(request.Context(), UpdateIdentityCommand{ActorID: principal.ID, AccountID: identifier, IdempotencyKey: key, ExpectedVersion: input.Version, DisplayName: input.DisplayName, Username: input.Username, Email: input.Email, Mobile: input.Mobile, Locale: input.Locale, Timezone: input.Timezone, Currency: input.Currency, GroupID: input.GroupID})
	if handler.mutationError(writer, request, "update administrative account identity", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) updateSuspension(writer http.ResponseWriter, request *http.Request) {
	identifier, key := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if uuid.Validate(identifier) != nil || uuid.Validate(key) != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La suspension du compte est invalide.")
		return
	}
	var input struct {
		Version     int64  `json:"version"`
		Banned      bool   `json:"banned"`
		BannedFrom  string `json:"banned_from"`
		BannedUntil string `json:"banned_until"`
	}
	request.Body = http.MaxBytesReader(writer, request.Body, 8<<10)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les paramètres de suspension sont invalides.")
		return
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Un seul document JSON est accepté.")
		return
	}
	input.BannedFrom, input.BannedUntil = strings.TrimSpace(input.BannedFrom), strings.TrimSpace(input.BannedUntil)
	if input.Version < 1 || (!input.Banned && (input.BannedFrom != "" || input.BannedUntil != "")) || (input.Banned && input.BannedFrom == "") {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La version et la période de suspension sont invalides.")
		return
	}
	var startsAt, endsAt *time.Time
	if input.Banned {
		parsedStart, err := time.Parse(time.RFC3339, input.BannedFrom)
		if err != nil {
			writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La date de début de suspension est invalide.")
			return
		}
		parsedStart = parsedStart.UTC().Truncate(time.Second)
		startsAt = &parsedStart
		if input.BannedUntil != "" {
			parsedEnd, err := time.Parse(time.RFC3339, input.BannedUntil)
			if err != nil {
				writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La date de fin de suspension est invalide.")
				return
			}
			parsedEnd = parsedEnd.UTC().Truncate(time.Second)
			if !parsedEnd.After(parsedStart) || !parsedEnd.After(time.Now().UTC()) {
				writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La fin de suspension doit être postérieure au début et à l’heure actuelle.")
				return
			}
			endsAt = &parsedEnd
		}
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.UpdateSuspension(request.Context(), UpdateSuspensionCommand{ActorID: principal.ID, AccountID: identifier, IdempotencyKey: key, ExpectedVersion: input.Version, Banned: input.Banned, BannedFrom: startsAt, BannedUntil: endsAt})
	if handler.mutationError(writer, request, "update administrative account suspension", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) revokeSessions(writer http.ResponseWriter, request *http.Request) {
	identifier, key := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if uuid.Validate(identifier) != nil || uuid.Validate(key) != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La révocation des sessions est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.RevokeSessions(request.Context(), RevokeSessionsCommand{ActorID: principal.ID, AccountID: identifier, IdempotencyKey: key})
	if handler.mutationError(writer, request, "revoke administrative account sessions", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) mutationError(writer http.ResponseWriter, request *http.Request, operation string, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrNotFound):
		writeError(writer, http.StatusNotFound, "not_found", "Compte introuvable.")
	case errors.Is(err, ErrVersionConflict):
		writeError(writer, http.StatusConflict, "version_conflict", "Le compte a changé. Rechargez-le avant de réessayer.")
	case errors.Is(err, ErrIdempotencyConflict):
		writeError(writer, http.StatusConflict, "idempotency_conflict", "Cette clé d’idempotence est déjà utilisée pour une autre action.")
	case errors.Is(err, ErrSelfLockout):
		writeError(writer, http.StatusConflict, "self_lockout", "Cette action fermerait votre propre accès administrateur.")
	case errors.Is(err, ErrLastAdministrator):
		writeError(writer, http.StatusConflict, "last_administrator", "Le dernier administrateur actif ne peut pas être bloqué.")
	case errors.Is(err, ErrInvalidTransition):
		writeError(writer, http.StatusConflict, "invalid_transition", "Une vérification confirmée ne peut pas être retirée depuis cette interface.")
	case errors.Is(err, ErrInvalidRoles):
		writeError(writer, http.StatusUnprocessableEntity, "invalid_roles", "Les rôles sélectionnés sont invalides ou n’existent plus.")
	case errors.Is(err, ErrInvalidGroup):
		writeError(writer, http.StatusUnprocessableEntity, "invalid_group", "Le groupe sélectionné est introuvable ou inactif.")
	case errors.Is(err, ErrContactConflict):
		writeError(writer, http.StatusConflict, "contact_conflict", "Cet e-mail, ce mobile ou cet identifiant est déjà utilisé.")
	default:
		handler.internalError(writer, request, operation, err)
	}
	return true
}

func normalizeMobile(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", true
	}
	var builder strings.Builder
	for index, character := range value {
		if character >= '0' && character <= '9' {
			builder.WriteRune(character)
		} else if character == '+' && index == 0 {
			builder.WriteRune(character)
		} else if character != ' ' && character != '-' && character != '(' && character != ')' && character != '.' {
			return "", false
		}
	}
	normalized := builder.String()
	digits := normalized
	if strings.HasPrefix(digits, "+") {
		digits = digits[1:]
	}
	if len(digits) < 7 || len(digits) > 20 {
		return "", false
	}
	for _, character := range digits {
		if character < '0' || character > '9' {
			return "", false
		}
	}
	return normalized, true
}

func safeCSVCell(value string) string {
	value = strings.ReplaceAll(value, "\x00", "")
	value = strings.ReplaceAll(value, "\r", " ")
	value = strings.ReplaceAll(value, "\n", " ")
	trimmed := strings.TrimLeft(value, " \t")
	if trimmed != "" && strings.ContainsRune("=+-@", rune(trimmed[0])) {
		return "'" + value
	}
	return value
}

func (handler *Handler) internalError(writer http.ResponseWriter, request *http.Request, operation string, err error) {
	handler.logger.Error(operation, "error", err, "request_id", request.Header.Get("X-Request-ID"))
	writeError(writer, http.StatusInternalServerError, "internal_error", "L’administration des comptes est temporairement indisponible.")
}

func oneOf(value string, candidates ...string) bool {
	for _, candidate := range candidates {
		if value == candidate {
			return true
		}
	}
	return false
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
