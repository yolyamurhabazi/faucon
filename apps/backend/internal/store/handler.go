package store

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"lms.local/platform/internal/identity"
)

var (
	storeUUIDPattern     = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[1-5][0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}$`)
	storeCurrencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)
	storeSlugPattern     = regexp.MustCompile(`^[\p{L}\p{N}]+(?:-[\p{L}\p{N}]+)*$`)
)

type Handler struct {
	repository Repository
	management ManagementRepository
	auth       *identity.Middleware
	files      ProductFileStore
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
func NewAuthenticatedHandler(repository ManagementRepository, auth *identity.Middleware, logger *slog.Logger) *Handler {
	return &Handler{repository: repository, management: repository, auth: auth, logger: logger}
}
func (handler *Handler) EnableProductFiles(files ProductFileStore) *Handler {
	handler.files = files
	return handler
}
func (handler *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v3/products", handler.list)
	mux.HandleFunc("GET /api/v3/products/categories", handler.categories)
	mux.HandleFunc("GET /api/v3/products/{identifier}", handler.show)
	if handler.auth != nil && handler.management != nil {
		mux.Handle("GET /api/v3/me/products", handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission("panel_products_lists", http.HandlerFunc(handler.owned)))))
		mux.Handle("POST /api/v3/me/products", handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission("panel_products_create", http.HandlerFunc(handler.createOwned)))))
		mux.Handle("PUT /api/v3/me/products/{identifier}", handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission("panel_products_create", http.HandlerFunc(handler.updateOwned)))))
		mux.Handle("POST /api/v3/me/products/{identifier}/submit", handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission("panel_products_create", http.HandlerFunc(handler.submitOwned)))))
		mux.Handle("GET /api/v3/me/products/{identifier}/files", handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission("panel_products_create", http.HandlerFunc(handler.ownedFiles)))))
		mux.Handle("POST /api/v3/me/products/{identifier}/files", handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission("panel_products_create", http.HandlerFunc(handler.createOwnedFile)))))
		mux.Handle("PATCH /api/v3/me/products/{identifier}/files/{file}", handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission("panel_products_create", http.HandlerFunc(handler.updateOwnedFile)))))
		mux.Handle("DELETE /api/v3/me/products/{identifier}/files/{file}", handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission("panel_products_create", http.HandlerFunc(handler.deleteOwnedFile)))))
		mux.Handle("GET /api/v3/products/{identifier}/files/{file}/download", handler.auth.RequireSession(identity.RequireVerified(http.HandlerFunc(handler.downloadProductFile))))
		mux.Handle("GET /api/v3/admin/products/moderation", handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission("admin_store_products", http.HandlerFunc(handler.moderationQueue)))))
		mux.Handle("POST /api/v3/admin/products/{identifier}/moderate", handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission("admin_store_products", http.HandlerFunc(handler.moderate)))))
	}
}
func (handler *Handler) list(writer http.ResponseWriter, request *http.Request) {
	values := request.URL.Query()
	page, _ := strconv.Atoi(values.Get("page"))
	perPage, _ := strconv.Atoi(values.Get("per_page"))
	query := CatalogQuery{Search: strings.TrimSpace(first(values.Get("search"), values.Get("q"))), Category: strings.TrimSpace(values.Get("category")), ProductType: strings.TrimSpace(values.Get("type")), Pricing: strings.TrimSpace(values.Get("pricing")), Availability: strings.TrimSpace(values.Get("availability")), Sort: strings.TrimSpace(values.Get("sort")), Locale: requestLocale(request), Page: page, PerPage: perPage}
	if utf8.RuneCountInString(query.Search) > 200 || utf8.RuneCountInString(query.Category) > 200 || !oneOf(query.ProductType, "", "virtual", "physical") || !oneOf(query.Pricing, "", "free", "paid") || !oneOf(query.Availability, "", "in_stock") || !oneOf(query.Sort, "", "newest", "oldest", "title", "price_low", "price_high") || page < 0 || perPage < 0 || perPage > maximumPageSize {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Store catalogue filters are invalid.")
		return
	}
	result, err := handler.repository.List(request.Context(), query)
	if err != nil {
		handler.internal(writer, request, "list store catalogue", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result.Items, Meta: map[string]any{"api_version": "v3", "pagination": result.Page}})
}
func (handler *Handler) show(writer http.ResponseWriter, request *http.Request) {
	item, err := handler.repository.FindPublic(request.Context(), strings.TrimSpace(request.PathValue("identifier")), requestLocale(request))
	if errors.Is(err, ErrNotFound) {
		writeError(writer, http.StatusNotFound, "not_found", "Product not found.")
		return
	}
	if err != nil {
		handler.internal(writer, request, "show store product", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: item, Meta: map[string]string{"api_version": "v3"}})
}
func (handler *Handler) categories(writer http.ResponseWriter, request *http.Request) {
	items, err := handler.repository.Categories(request.Context(), requestLocale(request))
	if err != nil {
		handler.internal(writer, request, "list store categories", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: items, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) owned(writer http.ResponseWriter, request *http.Request) {
	principal, _ := identity.PrincipalFromContext(request.Context())
	query, valid := managementQuery(request, principal.ID, false)
	if !valid {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Product filters are invalid.")
		return
	}
	result, err := handler.management.ListOwned(request.Context(), query)
	if err != nil {
		handler.internal(writer, request, "list owned products", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result.Items, Meta: map[string]any{"api_version": "v3", "pagination": result.Page}})
}

func (handler *Handler) moderationQueue(writer http.ResponseWriter, request *http.Request) {
	query, valid := managementQuery(request, "", true)
	if !valid {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Moderation filters are invalid.")
		return
	}
	result, err := handler.management.ListForModeration(request.Context(), query)
	if err != nil {
		handler.internal(writer, request, "list product moderation queue", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result.Items, Meta: map[string]any{"api_version": "v3", "pagination": result.Page}})
}

func (handler *Handler) createOwned(writer http.ResponseWriter, request *http.Request) {
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	var input ProductInput
	if !storeUUIDPattern.MatchString(key) || !decodeProductJSON(writer, request, &input) || !validProductInput(input) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The product and Idempotency-Key are invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.management.CreateOwned(request.Context(), principal.ID, key, input)
	if handler.writeMutationError(writer, request, err) {
		return
	}
	status := http.StatusCreated
	if result.Reused {
		status = http.StatusOK
	}
	writeJSON(writer, status, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) updateOwned(writer http.ResponseWriter, request *http.Request) {
	identifier, key := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	var input ProductInput
	if !validStoreIdentifier(identifier) || !storeUUIDPattern.MatchString(key) || !decodeProductJSON(writer, request, &input) || !validProductInput(input) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The product update is invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.management.UpdateOwned(request.Context(), principal.ID, identifier, key, input)
	if handler.writeMutationError(writer, request, err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) submitOwned(writer http.ResponseWriter, request *http.Request) {
	identifier, key := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !validStoreIdentifier(identifier) || !storeUUIDPattern.MatchString(key) || !emptyProductBody(writer, request) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The product submission is invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.management.SubmitOwned(request.Context(), principal.ID, identifier, key)
	if handler.writeMutationError(writer, request, err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) moderate(writer http.ResponseWriter, request *http.Request) {
	identifier, key := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	var input ModerationInput
	if !validStoreIdentifier(identifier) || !storeUUIDPattern.MatchString(key) || !decodeProductJSON(writer, request, &input) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The moderation request is invalid.")
		return
	}
	input.Decision, input.Note = strings.TrimSpace(input.Decision), strings.TrimSpace(input.Note)
	if !oneOf(input.Decision, "approve", "reject") || utf8.RuneCountInString(input.Note) > 2000 || (input.Decision == "reject" && utf8.RuneCountInString(input.Note) < 3) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "A valid decision and rejection reason are required.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.management.Moderate(request.Context(), principal.ID, identifier, key, input)
	if handler.writeMutationError(writer, request, err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) ownedFiles(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	if !validStoreIdentifier(identifier) {
		writeError(writer, http.StatusNotFound, "product_not_found", "Product not found.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	items, err := handler.management.ListOwnedFiles(request.Context(), principal.ID, identifier, requestLocale(request))
	if handler.writeMutationError(writer, request, err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: items, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) createOwnedFile(writer http.ResponseWriter, request *http.Request) {
	identifier, key := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !validStoreIdentifier(identifier) || !storeUUIDPattern.MatchString(key) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The product file request is invalid.")
		return
	}
	if handler.files == nil {
		writeError(writer, http.StatusServiceUnavailable, "product_file_storage_unavailable", "Product file storage is temporarily unavailable.")
		return
	}
	request.Body = http.MaxBytesReader(writer, request.Body, handler.files.MaximumBytes()+256*1024)
	if err := request.ParseMultipartForm(256 * 1024); err != nil {
		writeError(writer, http.StatusRequestEntityTooLarge, "product_file_too_large", "The product file is too large.")
		return
	}
	if request.MultipartForm != nil {
		defer request.MultipartForm.RemoveAll()
	}
	input := ProductFileInput{
		Locale:       normalizeLocale(request.FormValue("locale")),
		Title:        strings.TrimSpace(request.FormValue("title")),
		Description:  strings.TrimSpace(request.FormValue("description")),
		FileKind:     strings.TrimSpace(request.FormValue("file_kind")),
		OnlineViewer: parseStoreBoolean(request.FormValue("online_viewer")),
		Status:       strings.TrimSpace(request.FormValue("status")),
	}
	if input.Status == "" {
		input.Status = "active"
	}
	if !validProductFileMetadata(input.Title, input.Description, input.FileKind, input.Status, 0) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The product file metadata is invalid.")
		return
	}
	part, header, err := request.FormFile("file")
	if err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "product_file_invalid", "A supported product file is required.")
		return
	}
	defer part.Close()
	stored, err := handler.files.Store(request.Context(), part, header.Filename, input.FileKind)
	if errors.Is(err, ErrFileInvalid) {
		writeError(writer, http.StatusUnprocessableEntity, "product_file_invalid", "The file extension or detected MIME type is not allowed.")
		return
	}
	if errors.Is(err, ErrFileTooLarge) {
		writeError(writer, http.StatusRequestEntityTooLarge, "product_file_too_large", "The product file is too large.")
		return
	}
	if err != nil {
		handler.internal(writer, request, "store product file", err)
		return
	}
	input.OriginalName, input.StorageDisk, input.StoragePath = stored.OriginalName, stored.StorageDisk, stored.StoragePath
	input.MIMEType, input.Extension, input.Checksum, input.SizeBytes = stored.MIMEType, stored.Extension, stored.Checksum, stored.SizeBytes
	input.ScanStatus = stored.ScanStatus
	keep := false
	defer func() {
		if !keep {
			_ = handler.files.Delete(request.Context(), ProductFile{StorageDisk: stored.StorageDisk, StoragePath: stored.StoragePath})
		}
	}()
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.management.CreateOwnedFile(request.Context(), principal.ID, identifier, key, input)
	if handler.writeMutationError(writer, request, err) {
		return
	}
	keep = !result.Reused
	status := http.StatusCreated
	if result.Reused {
		status = http.StatusOK
	}
	writeJSON(writer, status, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) updateOwnedFile(writer http.ResponseWriter, request *http.Request) {
	identifier, fileID, key := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.PathValue("file")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	var input ProductFileMetadataInput
	if !validStoreIdentifier(identifier) || !storeUUIDPattern.MatchString(fileID) || !storeUUIDPattern.MatchString(key) || !decodeProductJSON(writer, request, &input) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The product file update is invalid.")
		return
	}
	input.Locale, input.Title, input.Description = normalizeLocale(input.Locale), strings.TrimSpace(input.Title), strings.TrimSpace(input.Description)
	input.FileKind, input.Status = strings.TrimSpace(input.FileKind), strings.TrimSpace(input.Status)
	if !validProductFileMetadata(input.Title, input.Description, input.FileKind, input.Status, input.DisplayOrder) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The product file metadata is invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.management.UpdateOwnedFile(request.Context(), principal.ID, identifier, fileID, key, input)
	if handler.writeMutationError(writer, request, err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) deleteOwnedFile(writer http.ResponseWriter, request *http.Request) {
	identifier, fileID, key := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.PathValue("file")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !validStoreIdentifier(identifier) || !storeUUIDPattern.MatchString(fileID) || !storeUUIDPattern.MatchString(key) || !emptyProductBody(writer, request) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The product file removal is invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.management.DeleteOwnedFile(request.Context(), principal.ID, identifier, fileID, key)
	if handler.writeMutationError(writer, request, err) {
		return
	}
	if !result.Reused && handler.files != nil {
		if err := handler.files.Delete(request.Context(), result.File); err != nil {
			handler.logger.Warn("delete removed product file", "error", err, "file_id", result.File.PublicID)
		}
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: map[string]any{"deleted": true, "file": result.File, "reused": result.Reused}, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) downloadProductFile(writer http.ResponseWriter, request *http.Request) {
	identifier, fileID := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.PathValue("file"))
	if !validStoreIdentifier(identifier) || !storeUUIDPattern.MatchString(fileID) {
		writeError(writer, http.StatusNotFound, "product_file_not_found", "Product file not found.")
		return
	}
	if handler.files == nil {
		writeError(writer, http.StatusServiceUnavailable, "product_file_storage_unavailable", "Product file storage is temporarily unavailable.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	download, err := handler.management.GetAuthorizedFile(request.Context(), principal.ID, identifier, fileID)
	if errors.Is(err, ErrFileNotFound) {
		writeError(writer, http.StatusNotFound, "product_file_not_found", "Product file not found.")
		return
	}
	if err != nil {
		handler.internal(writer, request, "authorize product file", err)
		return
	}
	file, err := handler.files.Open(request.Context(), download)
	if errors.Is(err, ErrFileUnavailable) {
		writeError(writer, http.StatusNotFound, "product_file_unavailable", "Product file is unavailable.")
		return
	}
	if err != nil {
		handler.internal(writer, request, "open product file", err)
		return
	}
	defer file.Close()
	stat, err := file.Stat()
	if err != nil || !stat.Mode().IsRegular() || stat.Size() != download.SizeBytes {
		writeError(writer, http.StatusNotFound, "product_file_unavailable", "Product file is unavailable.")
		return
	}
	if err := handler.management.RecordDownload(request.Context(), principal.ID, download); err != nil {
		handler.internal(writer, request, "record product download", err)
		return
	}
	name := safeProductDownloadName(download.OriginalName)
	writer.Header().Set("Content-Type", download.MIMEType)
	writer.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	writer.Header().Set("Content-Length", strconv.FormatInt(stat.Size(), 10))
	writer.Header().Set("Cache-Control", "private, no-store")
	writer.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(writer, request, name, stat.ModTime(), file)
}

func (handler *Handler) writeMutationError(writer http.ResponseWriter, request *http.Request, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrNotFound):
		writeError(writer, http.StatusNotFound, "product_not_found", "The product or category is unavailable.")
	case errors.Is(err, ErrSlugConflict):
		writeError(writer, http.StatusConflict, "product_slug_conflict", "This product URL is already in use.")
	case errors.Is(err, ErrIdempotencyConflict):
		writeError(writer, http.StatusConflict, "idempotency_conflict", "This Idempotency-Key was already used with another request.")
	case errors.Is(err, ErrInvalidState):
		writeError(writer, http.StatusConflict, "product_state_conflict", "The product has already moved to another editorial state.")
	case errors.Is(err, ErrFileNotFound):
		writeError(writer, http.StatusNotFound, "product_file_not_found", "The product file is unavailable.")
	case errors.Is(err, ErrFileConflict):
		writeError(writer, http.StatusConflict, "product_file_conflict", "This file is already attached to the product.")
	case errors.Is(err, ErrFileInvalid):
		writeError(writer, http.StatusUnprocessableEntity, "product_file_invalid", "The product file is invalid for this product.")
	default:
		handler.internal(writer, request, "mutate store product", err)
	}
	return true
}

func managementQuery(request *http.Request, ownerID string, moderation bool) (ManagementQuery, bool) {
	values := request.URL.Query()
	page, _ := strconv.Atoi(values.Get("page"))
	perPage, _ := strconv.Atoi(values.Get("per_page"))
	if page < 1 {
		page = 1
	}
	if perPage < 1 {
		perPage = 12
	}
	status, search := strings.TrimSpace(values.Get("status")), strings.TrimSpace(values.Get("search"))
	if moderation {
		status = ""
	}
	query := ManagementQuery{OwnerID: ownerID, Status: status, Search: search, Locale: requestLocale(request), Page: page, PerPage: perPage}
	return query, oneOf(status, "", "draft", "pending", "active", "inactive") && utf8.RuneCountInString(search) <= 200 && perPage <= 48
}

func validProductInput(input ProductInput) bool {
	locale := normalizeLocale(input.Locale)
	slug := slugify(first(input.Slug, input.Title))
	if utf8.RuneCountInString(input.Title) < 3 || utf8.RuneCountInString(input.Title) > 160 || !storeSlugPattern.MatchString(slug) || len(slug) > 190 || len(locale) < 2 || len(locale) > 12 {
		return false
	}
	if utf8.RuneCountInString(input.Summary) > 1000 || utf8.RuneCountInString(input.Description) > 50000 || utf8.RuneCountInString(input.SEODescription) > 500 || !oneOf(input.Type, "virtual", "physical") || !storeCurrencyPattern.MatchString(strings.ToUpper(strings.TrimSpace(input.Currency))) {
		return false
	}
	if input.CategoryID != "" && !storeUUIDPattern.MatchString(input.CategoryID) || input.PriceMinor < 0 || input.PriceMinor > 100_000_000_000 {
		return false
	}
	if input.UnlimitedInventory && input.Inventory != nil || !input.UnlimitedInventory && (input.Inventory == nil || *input.Inventory < 0 || *input.Inventory > 1_000_000_000) {
		return false
	}
	if input.InventoryWarning != nil && (*input.InventoryWarning < 0 || *input.InventoryWarning > 1_000_000_000 || input.Inventory != nil && *input.InventoryWarning > *input.Inventory) {
		return false
	}
	if input.DeliveryFeeMinor != nil && (*input.DeliveryFeeMinor < 0 || *input.DeliveryFeeMinor > 100_000_000_000) || input.DeliveryEstimatedDays != nil && (*input.DeliveryEstimatedDays < 0 || *input.DeliveryEstimatedDays > 3650) || input.TaxBasisPoints != nil && (*input.TaxBasisPoints < 0 || *input.TaxBasisPoints > 10000) {
		return false
	}
	if input.Type == "virtual" && (input.DeliveryFeeMinor != nil || input.DeliveryEstimatedDays != nil) {
		return false
	}
	return safeStoreAsset(strings.TrimSpace(input.Thumbnail))
}

func validProductFileMetadata(title, description, fileKind, status string, displayOrder int) bool {
	return utf8.RuneCountInString(strings.TrimSpace(title)) >= 1 && utf8.RuneCountInString(strings.TrimSpace(title)) <= 255 &&
		utf8.RuneCountInString(strings.TrimSpace(description)) <= 5000 &&
		oneOf(strings.TrimSpace(fileKind), "pdf", "powerpoint", "sound", "video", "image", "archive", "document", "project") &&
		oneOf(strings.TrimSpace(status), "active", "inactive") && displayOrder >= 0 && displayOrder <= 10000
}

func parseStoreBoolean(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "on", "yes":
		return true
	default:
		return false
	}
}

func safeProductDownloadName(value string) string {
	name := path.Base(strings.TrimSpace(strings.NewReplacer("\\", "/", "\r", "", "\n", "", "\x00", "").Replace(value)))
	if name == "" || name == "." || name == "/" {
		return "product-file"
	}
	return name
}

func validStoreIdentifier(value string) bool {
	return value != "" && len(value) <= 200 && (storeUUIDPattern.MatchString(value) || storeSlugPattern.MatchString(value))
}

func safeStoreAsset(value string) bool {
	if value == "" {
		return true
	}
	if strings.HasPrefix(value, "/") {
		return len(value) <= 500 && !strings.Contains(value, "..") && !strings.ContainsAny(value, "\\\r\n\x00")
	}
	parsed, err := url.ParseRequestURI(value)
	return err == nil && len(value) <= 500 && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Hostname() != "" && parsed.User == nil
}

func decodeProductJSON(writer http.ResponseWriter, request *http.Request, destination any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 96*1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return false
	}
	var extra any
	return errors.Is(decoder.Decode(&extra), io.EOF)
}

func emptyProductBody(writer http.ResponseWriter, request *http.Request) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1024))
	decoder.DisallowUnknownFields()
	var payload struct{}
	if err := decoder.Decode(&payload); err != nil {
		return false
	}
	var extra any
	return errors.Is(decoder.Decode(&extra), io.EOF)
}
func (handler *Handler) internal(writer http.ResponseWriter, request *http.Request, operation string, err error) {
	handler.logger.Error(operation, "error", err, "method", request.Method, "path", request.URL.Path)
	writeError(writer, http.StatusInternalServerError, "internal_error", "An unexpected error occurred.")
}
func writeError(writer http.ResponseWriter, status int, code, message string) {
	writeJSON(writer, status, envelope{Success: false, Error: map[string]string{"code": code, "message": message}, Meta: map[string]string{"api_version": "v3"}})
}
func writeJSON(writer http.ResponseWriter, status int, payload envelope) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}
func requestLocale(request *http.Request) string {
	if value := strings.TrimSpace(request.URL.Query().Get("locale")); value != "" {
		return normalizeLocale(value)
	}
	accept := request.Header.Get("Accept-Language")
	if accept == "" {
		return "fr"
	}
	return normalizeLocale(strings.TrimSpace(strings.Split(strings.Split(accept, ",")[0], ";")[0]))
}
func first(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
func oneOf(value string, allowed ...string) bool {
	for _, item := range allowed {
		if value == item {
			return true
		}
	}
	return false
}
