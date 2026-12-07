package storeproducts

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"lms.local/platform/internal/identity"
)

var (
	productIdentifierPattern = regexp.MustCompile(`^(?:-?[1-9][0-9]{0,18}|[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})$`)
	productLocalePattern     = regexp.MustCompile(`^[a-z]{2,3}(?:-[a-z0-9]{2,8})*$`)
	productSlugPattern       = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	productStatusValues      = map[string]bool{"": true, "active": true, "pending": true, "draft": true, "inactive": true}
	// Les tris de la source, moins `has_discount`, qui filtrait au lieu de
	// trier et devient un filtre nommé.
	productSortValues = map[string]bool{"": true, "created_at_asc": true, "created_at_desc": true,
		"updated_at_asc": true, "updated_at_desc": true, "price_asc": true, "price_desc": true,
		"sales_asc": true, "sales_desc": true, "income_asc": true, "income_desc": true,
		"inventory_asc": true, "inventory_desc": true}
)

type Handler struct {
	repository Repository
	auth       *identity.Middleware
	logger     *slog.Logger
}

func NewHandler(repository Repository, auth *identity.Middleware, logger *slog.Logger) *Handler {
	return &Handler{repository: repository, auth: auth, logger: logger}
}

// RegisterRoutes rétablit la permission attendue sur chaque action. La source
// gardait `update` derrière `admin_store_delete_product` : modifier un produit
// exigeait le droit de le supprimer, et ce droit suffisait à tout réécrire.
func (handler *Handler) RegisterRoutes(mux *http.ServeMux) {
	read := func(permission string, next http.HandlerFunc) http.Handler {
		return handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission(permission, next)))
	}
	write := func(permission string, next http.HandlerFunc) http.Handler {
		return handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission(permission, next)))
	}
	mux.Handle("GET /api/v3/admin/store-products", read("admin_store_products", handler.list))
	mux.Handle("GET /api/v3/admin/store-products/in-house", read("admin_store_in_house_products", handler.inHouse))
	mux.Handle("GET /api/v3/admin/store-products/export", read("admin_store_export_products", handler.export))
	mux.Handle("GET /api/v3/admin/store-products/form-options", read("admin_store_new_product", handler.formOptions))
	mux.Handle("GET /api/v3/admin/store-products/category-filters/{category}", read("admin_store_edit_product", handler.categoryFilters))
	mux.Handle("GET /api/v3/admin/store-products/category-specifications/{category}", read("admin_store_edit_product", handler.categorySpecifications))
	mux.Handle("GET /api/v3/admin/store-products/{identifier}", read("admin_store_edit_product", handler.show))
	mux.Handle("POST /api/v3/admin/store-products", write("admin_store_new_product", handler.create))
	mux.Handle("PATCH /api/v3/admin/store-products/{identifier}", write("admin_store_edit_product", handler.update))
	mux.Handle("PATCH /api/v3/admin/store-products/{identifier}/status", write("admin_store_edit_product", handler.moderate))
	mux.Handle("DELETE /api/v3/admin/store-products/{identifier}", write("admin_store_delete_product", handler.delete))
	mux.Handle("POST /api/v3/admin/store-products/{identifier}/faqs", write("admin_store_edit_product", handler.createFaq))
	mux.Handle("PATCH /api/v3/admin/store-products/{identifier}/faqs/{faq}", write("admin_store_edit_product", handler.updateFaq))
	mux.Handle("DELETE /api/v3/admin/store-products/{identifier}/faqs/{faq}", write("admin_store_edit_product", handler.deleteFaq))
	mux.Handle("DELETE /api/v3/admin/store-products/{identifier}/files/{file}", write("admin_store_edit_product", handler.deleteFile))
}

func (handler *Handler) list(writer http.ResponseWriter, request *http.Request) {
	handler.listing(writer, request, false)
}

// inHouse reproduit `/admin/store/in-house-products`, qui avait sa propre
// permission dans la source : les produits créés par le personnel.
func (handler *Handler) inHouse(writer http.ResponseWriter, request *http.Request) {
	handler.listing(writer, request, true)
}

func (handler *Handler) listing(writer http.ResponseWriter, request *http.Request, forceInHouse bool) {
	query, ok := handler.readQuery(writer, request, forceInHouse)
	if !ok {
		return
	}
	result, err := handler.repository.List(request.Context(), query)
	if err != nil {
		handler.internal(writer, request, "list store products", err)
		return
	}
	writeProductJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result.Items,
		"meta": map[string]any{"api_version": "v3", "pagination": result.Page, "summary": result.Summary}})
}

func (handler *Handler) export(writer http.ResponseWriter, request *http.Request) {
	query, ok := handler.readQuery(writer, request, false)
	if !ok {
		return
	}
	items, err := handler.repository.Export(request.Context(), query)
	if errors.Is(err, ErrExportTooLarge) {
		productError(writer, http.StatusRequestEntityTooLarge, "export_too_large", "L’export dépasse 100 000 produits. Ajoutez des filtres.")
		return
	}
	if err != nil {
		handler.internal(writer, request, "export store products", err)
		return
	}
	writer.Header().Set("Content-Type", "text/csv; charset=utf-8")
	writer.Header().Set("Content-Disposition", `attachment; filename="store-products-`+time.Now().UTC().Format("20060102-150405")+`.csv"`)
	writer.Header().Set("Cache-Control", "private, no-store")
	writer.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = writer.Write([]byte{0xef, 0xbb, 0xbf})
	csvWriter := csv.NewWriter(writer)
	_ = csvWriter.Write([]string{"public_id", "legacy_id", "slug", "title", "product_type", "status", "creator", "category",
		"currency", "price_minor", "inventory", "remaining_inventory", "sales_count", "net_income_minor", "created_at"})
	for _, item := range items {
		legacyID, inventory, remaining := "", "", ""
		price := strconv.FormatInt(item.PriceMinor, 10)
		if item.LegacyID != nil {
			legacyID = strconv.FormatInt(*item.LegacyID, 10)
		}
		if item.Inventory != nil {
			inventory = strconv.Itoa(*item.Inventory)
		}
		if item.RemainingInventory != nil {
			remaining = strconv.Itoa(*item.RemainingInventory)
		}
		_ = csvWriter.Write([]string{safeProductCSVCell(item.PublicID), safeProductCSVCell(legacyID), safeProductCSVCell(item.Slug),
			safeProductCSVCell(item.Title), safeProductCSVCell(item.ProductType), safeProductCSVCell(item.Status),
			safeProductCSVCell(item.CreatorName), safeProductCSVCell(item.CategoryTitle), safeProductCSVCell(item.Currency),
			safeProductCSVCell(price), safeProductCSVCell(inventory), safeProductCSVCell(remaining),
			strconv.Itoa(item.SalesCount), strconv.FormatInt(item.NetIncomeMinor, 10), item.CreatedAt.UTC().Format(time.RFC3339)})
	}
	csvWriter.Flush()
	if err := csvWriter.Error(); err != nil {
		handler.logger.Error("write store product export", "error", err, "request_id", request.Header.Get("X-Request-ID"))
	}
}

// safeProductCSVCell neutralise l'injection de formule : un titre commençant
// par `=` ne doit pas s'exécuter dans un tableur.
func safeProductCSVCell(value string) string {
	value = strings.ReplaceAll(value, "\x00", "")
	value = strings.ReplaceAll(value, "\r", " ")
	value = strings.ReplaceAll(value, "\n", " ")
	trimmed := strings.TrimLeft(value, " \t")
	if trimmed != "" && strings.ContainsRune("=+-@", rune(trimmed[0])) {
		return "'" + value
	}
	return value
}

func (handler *Handler) readQuery(writer http.ResponseWriter, request *http.Request, forceInHouse bool) (Query, bool) {
	input := request.URL.Query()
	page, _ := strconv.Atoi(input.Get("page"))
	perPage, _ := strconv.Atoi(input.Get("per_page"))
	search := strings.TrimSpace(input.Get("search"))
	category := strings.TrimSpace(input.Get("category"))
	status := strings.TrimSpace(input.Get("status"))
	sort := strings.TrimSpace(input.Get("sort"))
	creator := strings.TrimSpace(input.Get("creator"))
	locale := normalizeLocale(input.Get("locale"))
	inHouse := forceInHouse || input.Get("in_house") == "1"
	discounted := input.Get("discounted") == "1"
	// La source offrait `sort=has_discount`, qui filtrait. On l'accepte encore
	// pour ne rien perdre, en le traduisant vers le filtre qu'il était.
	if sort == "has_discount" {
		sort, discounted = "", true
	}
	if utf8.RuneCountInString(search) > 160 || page < 0 || perPage < 0 || perPage > 100 ||
		!productStatusValues[status] || !productSortValues[sort] || !productLocalePattern.MatchString(locale) ||
		(category != "" && !productIdentifierPattern.MatchString(category)) ||
		(creator != "" && uuid.Validate(creator) != nil) {
		productError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les filtres des produits sont invalides.")
		return Query{}, false
	}
	return Query{Search: search, CategoryID: category, Status: status, Sort: sort, Creator: creator,
		Locale: locale, InHouseOnly: inHouse, Discounted: discounted, Page: page, PerPage: perPage}, true
}

func (handler *Handler) formOptions(writer http.ResponseWriter, request *http.Request) {
	locale := normalizeLocale(request.URL.Query().Get("locale"))
	if !productLocalePattern.MatchString(locale) {
		productError(writer, http.StatusUnprocessableEntity, "validation_failed", "La langue est invalide.")
		return
	}
	options, err := handler.repository.FormOptions(request.Context(), locale)
	if err != nil {
		handler.internal(writer, request, "list store product form options", err)
		return
	}
	writeProductJSON(writer, http.StatusOK, map[string]any{"success": true, "data": options, "meta": map[string]string{"api_version": "v3"}})
}

func (handler *Handler) categoryFilters(writer http.ResponseWriter, request *http.Request) {
	category, locale, ok := handler.categoryRequest(writer, request)
	if !ok {
		return
	}
	items, err := handler.repository.CategoryFilters(request.Context(), category, locale)
	if err != nil {
		handler.internal(writer, request, "list store product category filters", err)
		return
	}
	writeProductJSON(writer, http.StatusOK, map[string]any{"success": true, "data": items, "meta": map[string]any{"api_version": "v3", "count": len(items)}})
}

func (handler *Handler) categorySpecifications(writer http.ResponseWriter, request *http.Request) {
	category, locale, ok := handler.categoryRequest(writer, request)
	if !ok {
		return
	}
	items, err := handler.repository.CategorySpecifications(request.Context(), category, locale)
	if err != nil {
		handler.internal(writer, request, "list store product category specifications", err)
		return
	}
	writeProductJSON(writer, http.StatusOK, map[string]any{"success": true, "data": items, "meta": map[string]any{"api_version": "v3", "count": len(items)}})
}

func (handler *Handler) categoryRequest(writer http.ResponseWriter, request *http.Request) (string, string, bool) {
	category := strings.TrimSpace(request.PathValue("category"))
	locale := normalizeLocale(request.URL.Query().Get("locale"))
	if !productIdentifierPattern.MatchString(category) || !productLocalePattern.MatchString(locale) {
		productError(writer, http.StatusUnprocessableEntity, "validation_failed", "La catégorie est invalide.")
		return "", "", false
	}
	return category, locale, true
}

func (handler *Handler) show(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	locale := normalizeLocale(request.URL.Query().Get("locale"))
	if !productIdentifierPattern.MatchString(identifier) || !productLocalePattern.MatchString(locale) {
		productError(writer, http.StatusNotFound, "not_found", "Produit introuvable.")
		return
	}
	item, err := handler.repository.Find(request.Context(), identifier, locale)
	if errors.Is(err, ErrNotFound) {
		productError(writer, http.StatusNotFound, "not_found", "Produit introuvable.")
		return
	}
	if err != nil {
		handler.internal(writer, request, "show store product", err)
		return
	}
	writeProductJSON(writer, http.StatusOK, map[string]any{"success": true, "data": item, "meta": map[string]string{"api_version": "v3"}})
}

type commissionInput struct {
	Kind        string `json:"kind"`
	BasisPoints *int   `json:"basis_points"`
	FixedMinor  *int64 `json:"fixed_minor"`
}

type createInput struct {
	CreatorID       string          `json:"creator_id"`
	ProductType     string          `json:"product_type"`
	Slug            string          `json:"slug"`
	Locale          string          `json:"locale"`
	Title           string          `json:"title"`
	Summary         string          `json:"summary"`
	Description     string          `json:"description"`
	SEODescription  string          `json:"seo_description"`
	RewardPoints    *int64          `json:"reward_points"`
	TaxBasisPoints  *int            `json:"tax_basis_points"`
	Commission      commissionInput `json:"commission"`
	OrderingEnabled bool            `json:"ordering_enabled"`
}

type updateInput struct {
	Version            int64                `json:"version"`
	CreatorID          string               `json:"creator_id"`
	CategoryID         string               `json:"category_id"`
	ProductType        string               `json:"product_type"`
	Slug               string               `json:"slug"`
	Status             string               `json:"status"`
	Locale             string               `json:"locale"`
	Title              string               `json:"title"`
	Summary            string               `json:"summary"`
	Description        string               `json:"description"`
	SEODescription     string               `json:"seo_description"`
	PriceMinor         *int64               `json:"price_minor"`
	RewardPoints       *int64               `json:"reward_points"`
	TaxBasisPoints     *int                 `json:"tax_basis_points"`
	Commission         commissionInput      `json:"commission"`
	DeliveryFeeMinor   *int64               `json:"delivery_fee_minor"`
	DeliveryDays       *int                 `json:"delivery_estimated_days"`
	OrderingEnabled    bool                 `json:"ordering_enabled"`
	UnlimitedInventory bool                 `json:"unlimited_inventory"`
	Inventory          *int                 `json:"inventory"`
	InventoryWarning   *int                 `json:"inventory_warning"`
	MessageForReviewer string               `json:"message_for_reviewer"`
	Thumbnail          string               `json:"thumbnail"`
	Images             []string             `json:"images"`
	VideoDemo          string               `json:"video_demo"`
	FilterOptionIDs    []string             `json:"filter_option_ids"`
	Specifications     []SpecificationInput `json:"specifications"`
}

func (handler *Handler) create(writer http.ResponseWriter, request *http.Request) {
	key, ok := idempotencyKey(writer, request)
	if !ok {
		return
	}
	var input createInput
	if !decodeProductJSON(writer, request, 256*1024, &input) {
		return
	}
	input.CreatorID = strings.TrimSpace(input.CreatorID)
	input.Slug = strings.ToLower(strings.TrimSpace(input.Slug))
	input.Locale = normalizeLocale(input.Locale)
	input.Title = strings.TrimSpace(input.Title)
	if uuid.Validate(input.CreatorID) != nil ||
		(input.ProductType != "virtual" && input.ProductType != "physical") ||
		!productLocalePattern.MatchString(input.Locale) ||
		utf8.RuneCountInString(input.Title) < 1 || utf8.RuneCountInString(input.Title) > 255 ||
		utf8.RuneCountInString(input.SEODescription) > 255 ||
		strings.TrimSpace(input.Summary) == "" || strings.TrimSpace(input.Description) == "" ||
		(input.Slug != "" && !productSlugPattern.MatchString(input.Slug)) ||
		!validCommission(input.Commission) {
		productError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les informations du produit sont invalides.")
		return
	}
	if input.Slug == "" {
		input.Slug = slugify(input.Title)
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Create(request.Context(), CreateCommand{ActorID: principal.ID, IdempotencyKey: key, Input: CreateInput{
		CreatorID: input.CreatorID, ProductType: input.ProductType, Slug: input.Slug, Locale: input.Locale,
		Title: input.Title, Summary: input.Summary, Description: input.Description, SEODescription: input.SEODescription,
		RewardPoints: input.RewardPoints, TaxBasisPoints: input.TaxBasisPoints,
		Commission: input.Commission.toDomain(), OrderingEnabled: input.OrderingEnabled,
	}})
	if handler.mutationError(writer, request, "create store product", err) {
		return
	}
	writeProductJSON(writer, http.StatusCreated, map[string]any{"success": true, "data": result, "meta": map[string]string{"api_version": "v3"}})
}

func (handler *Handler) update(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	key, ok := idempotencyKey(writer, request)
	if !ok {
		return
	}
	var input updateInput
	if !decodeProductJSON(writer, request, 1024*1024, &input) {
		return
	}
	input.CreatorID = strings.TrimSpace(input.CreatorID)
	input.CategoryID = strings.TrimSpace(input.CategoryID)
	input.Slug = strings.ToLower(strings.TrimSpace(input.Slug))
	input.Locale = normalizeLocale(input.Locale)
	input.Title = strings.TrimSpace(input.Title)
	images := make([]string, 0, len(input.Images))
	for _, image := range input.Images {
		if trimmed := strings.TrimSpace(image); trimmed != "" {
			images = append(images, trimmed)
		}
	}
	input.Images = images
	if !productIdentifierPattern.MatchString(identifier) || input.Version < 1 ||
		uuid.Validate(input.CreatorID) != nil || uuid.Validate(input.CategoryID) != nil ||
		(input.ProductType != "virtual" && input.ProductType != "physical") ||
		input.Status == "" || !productStatusValues[input.Status] ||
		!productLocalePattern.MatchString(input.Locale) ||
		utf8.RuneCountInString(input.Title) < 1 || utf8.RuneCountInString(input.Title) > 255 ||
		utf8.RuneCountInString(input.SEODescription) > 255 ||
		strings.TrimSpace(input.Summary) == "" || strings.TrimSpace(input.Description) == "" ||
		(input.Slug != "" && !productSlugPattern.MatchString(input.Slug)) ||
		!validCommission(input.Commission) ||
		(input.PriceMinor != nil && *input.PriceMinor < 0) ||
		(input.DeliveryFeeMinor != nil && *input.DeliveryFeeMinor < 0) ||
		(input.Inventory != nil && *input.Inventory < 0) ||
		(input.InventoryWarning != nil && *input.InventoryWarning < 0) ||
		(!input.UnlimitedInventory && input.Inventory == nil) ||
		strings.TrimSpace(input.Thumbnail) == "" || len(input.Images) == 0 ||
		len(input.FilterOptionIDs) > 100 || len(input.Specifications) > 100 ||
		utf8.RuneCountInString(input.MessageForReviewer) > 2000 {
		productError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les informations du produit sont invalides.")
		return
	}
	if input.Slug == "" {
		input.Slug = slugify(input.Title)
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Update(request.Context(), UpdateCommand{ActorID: principal.ID, ProductID: identifier,
		IdempotencyKey: key, ExpectedVersion: input.Version, Input: UpdateInput{
			CreatorID: input.CreatorID, CategoryID: input.CategoryID, ProductType: input.ProductType, Slug: input.Slug,
			Status: input.Status, Locale: input.Locale, Title: input.Title, Summary: input.Summary,
			Description: input.Description, SEODescription: input.SEODescription,
			PriceMinor: input.PriceMinor, RewardPoints: input.RewardPoints, TaxBasisPoints: input.TaxBasisPoints,
			Commission: input.Commission.toDomain(), DeliveryFeeMinor: input.DeliveryFeeMinor, DeliveryDays: input.DeliveryDays,
			OrderingEnabled: input.OrderingEnabled, UnlimitedInventory: input.UnlimitedInventory,
			Inventory: input.Inventory, InventoryWarning: input.InventoryWarning, MessageForReviewer: input.MessageForReviewer,
			Thumbnail: input.Thumbnail, Images: input.Images, VideoDemo: input.VideoDemo,
			FilterOptionIDs: input.FilterOptionIDs, Specifications: input.Specifications,
		}})
	if handler.mutationError(writer, request, "update store product", err) {
		return
	}
	writeProductJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result, "meta": map[string]string{"api_version": "v3"}})
}

// moderate remplace les trois mutations GET `approve`, `reject` et `unpublish`.
func (handler *Handler) moderate(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	key, ok := idempotencyKey(writer, request)
	if !ok {
		return
	}
	var input struct {
		Version int64  `json:"version"`
		Status  string `json:"status"`
		Note    string `json:"note"`
	}
	if !decodeProductJSON(writer, request, 8*1024, &input) {
		return
	}
	input.Status = strings.TrimSpace(input.Status)
	if !productIdentifierPattern.MatchString(identifier) || input.Version < 1 ||
		(input.Status != "active" && input.Status != "inactive" && input.Status != "pending") ||
		utf8.RuneCountInString(input.Note) > 2000 {
		productError(writer, http.StatusUnprocessableEntity, "validation_failed", "La modération est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Moderate(request.Context(), ModerateCommand{ActorID: principal.ID, ProductID: identifier,
		IdempotencyKey: key, ExpectedVersion: input.Version, Status: input.Status, Note: input.Note})
	if handler.mutationError(writer, request, "moderate store product", err) {
		return
	}
	writeProductJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result, "meta": map[string]string{"api_version": "v3"}})
}

func (handler *Handler) delete(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	key, ok := idempotencyKey(writer, request)
	if !ok {
		return
	}
	var input struct {
		Version int64 `json:"version"`
	}
	if !decodeProductJSON(writer, request, 2048, &input) {
		return
	}
	if !productIdentifierPattern.MatchString(identifier) || input.Version < 1 {
		productError(writer, http.StatusUnprocessableEntity, "validation_failed", "La suppression est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Delete(request.Context(), DeleteCommand{ActorID: principal.ID, ProductID: identifier,
		IdempotencyKey: key, ExpectedVersion: input.Version})
	if handler.mutationError(writer, request, "delete store product", err) {
		return
	}
	writeProductJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result, "meta": map[string]string{"api_version": "v3"}})
}

func (handler *Handler) createFaq(writer http.ResponseWriter, request *http.Request) {
	handler.saveFaq(writer, request, "")
}

func (handler *Handler) updateFaq(writer http.ResponseWriter, request *http.Request) {
	handler.saveFaq(writer, request, strings.TrimSpace(request.PathValue("faq")))
}

func (handler *Handler) saveFaq(writer http.ResponseWriter, request *http.Request, faqID string) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	key, ok := idempotencyKey(writer, request)
	if !ok {
		return
	}
	var input struct {
		Version int64  `json:"version"`
		Order   int    `json:"display_order"`
		Locale  string `json:"locale"`
		Title   string `json:"title"`
		Answer  string `json:"answer"`
	}
	if !decodeProductJSON(writer, request, 64*1024, &input) {
		return
	}
	input.Locale = normalizeLocale(input.Locale)
	input.Title = strings.TrimSpace(input.Title)
	input.Answer = strings.TrimSpace(input.Answer)
	if !productIdentifierPattern.MatchString(identifier) ||
		(faqID != "" && (!productIdentifierPattern.MatchString(faqID) || input.Version < 1)) ||
		!productLocalePattern.MatchString(input.Locale) ||
		utf8.RuneCountInString(input.Title) < 1 || utf8.RuneCountInString(input.Title) > 255 ||
		input.Answer == "" || utf8.RuneCountInString(input.Answer) > 20000 ||
		input.Order < 0 || input.Order > 10000 {
		productError(writer, http.StatusUnprocessableEntity, "validation_failed", "La question fréquente est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.SaveFaq(request.Context(), FaqCommand{ActorID: principal.ID, ProductID: identifier,
		FaqID: faqID, IdempotencyKey: key, ExpectedVersion: input.Version,
		Input: FaqInput{Order: input.Order, Title: input.Title, Answer: input.Answer, Locale: input.Locale}})
	if handler.mutationError(writer, request, "save store product faq", err) {
		return
	}
	status := http.StatusOK
	if faqID == "" {
		status = http.StatusCreated
	}
	writeProductJSON(writer, status, map[string]any{"success": true, "data": result, "meta": map[string]string{"api_version": "v3"}})
}

func (handler *Handler) deleteFaq(writer http.ResponseWriter, request *http.Request) {
	identifier, child := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.PathValue("faq"))
	key, ok := idempotencyKey(writer, request)
	if !ok {
		return
	}
	if !productIdentifierPattern.MatchString(identifier) || !productIdentifierPattern.MatchString(child) {
		productError(writer, http.StatusUnprocessableEntity, "validation_failed", "La suppression est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.DeleteFaq(request.Context(), FaqCommand{ActorID: principal.ID, ProductID: identifier, FaqID: child, IdempotencyKey: key})
	if handler.mutationError(writer, request, "delete store product faq", err) {
		return
	}
	writeProductJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result, "meta": map[string]string{"api_version": "v3"}})
}

func (handler *Handler) deleteFile(writer http.ResponseWriter, request *http.Request) {
	identifier, child := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.PathValue("file"))
	key, ok := idempotencyKey(writer, request)
	if !ok {
		return
	}
	if !productIdentifierPattern.MatchString(identifier) || !productIdentifierPattern.MatchString(child) {
		productError(writer, http.StatusUnprocessableEntity, "validation_failed", "La suppression est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.DeleteFile(request.Context(), FileCommand{ActorID: principal.ID, ProductID: identifier, FileID: child, IdempotencyKey: key})
	if handler.mutationError(writer, request, "delete store product file", err) {
		return
	}
	writeProductJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result, "meta": map[string]string{"api_version": "v3"}})
}

func (input commissionInput) toDomain() Commission {
	kind := strings.TrimSpace(input.Kind)
	if kind == "" {
		kind = "percent"
	}
	return Commission{Kind: kind, BasisPoints: input.BasisPoints, FixedMinor: input.FixedMinor}
}

func validCommission(input commissionInput) bool {
	kind := strings.TrimSpace(input.Kind)
	switch kind {
	case "", "percent":
		return input.FixedMinor == nil && (input.BasisPoints == nil || (*input.BasisPoints >= 0 && *input.BasisPoints <= 10000))
	case "fixed_amount":
		return input.BasisPoints == nil && (input.FixedMinor == nil || *input.FixedMinor >= 0)
	default:
		return false
	}
}

// slugify reproduit `Product::makeSlug` sans ses surprises : seulement des
// minuscules, des chiffres et des tirets simples.
func slugify(title string) string {
	var builder strings.Builder
	lastDash := true
	for _, symbol := range strings.ToLower(title) {
		switch {
		case symbol >= 'a' && symbol <= 'z', symbol >= '0' && symbol <= '9':
			builder.WriteRune(symbol)
			lastDash = false
		default:
			if !lastDash {
				builder.WriteByte('-')
				lastDash = true
			}
		}
	}
	return strings.Trim(builder.String(), "-")
}

func idempotencyKey(writer http.ResponseWriter, request *http.Request) (string, bool) {
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if uuid.Validate(key) != nil {
		productError(writer, http.StatusUnprocessableEntity, "validation_failed", "La clé d’idempotence est invalide.")
		return "", false
	}
	return key, true
}

func decodeProductJSON(writer http.ResponseWriter, request *http.Request, maximum int64, destination any) bool {
	request.Body = http.MaxBytesReader(writer, request.Body, maximum)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		productError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le document JSON est invalide.")
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		productError(writer, http.StatusUnprocessableEntity, "validation_failed", "Un seul document JSON est accepté.")
		return false
	}
	return true
}

func (handler *Handler) mutationError(writer http.ResponseWriter, request *http.Request, operation string, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrNotFound):
		productError(writer, http.StatusNotFound, "not_found", "Produit introuvable.")
	case errors.Is(err, ErrFaqNotFound):
		productError(writer, http.StatusNotFound, "not_found", "Question fréquente introuvable.")
	case errors.Is(err, ErrFileNotFound):
		productError(writer, http.StatusNotFound, "not_found", "Fichier introuvable.")
	case errors.Is(err, ErrVersionConflict):
		productError(writer, http.StatusConflict, "version_conflict", "Le produit a changé. Rechargez-le.")
	case errors.Is(err, ErrIdempotencyConflict):
		productError(writer, http.StatusConflict, "idempotency_conflict", "Cette clé est déjà utilisée pour une autre action.")
	case errors.Is(err, ErrSlugTaken):
		productError(writer, http.StatusConflict, "slug_taken", "Ce slug est déjà utilisé par un autre produit.")
	case errors.Is(err, ErrInvalidCategory):
		productError(writer, http.StatusUnprocessableEntity, "invalid_category", "La catégorie sélectionnée est invalide.")
	case errors.Is(err, ErrInvalidCreator):
		productError(writer, http.StatusUnprocessableEntity, "invalid_creator", "Le créateur sélectionné est invalide.")
	case errors.Is(err, ErrInvalidFilterOption):
		productError(writer, http.StatusUnprocessableEntity, "invalid_filter_option", "Une option de filtre n’appartient pas à la catégorie du produit.")
	case errors.Is(err, ErrInvalidSpecification):
		productError(writer, http.StatusUnprocessableEntity, "invalid_specification", "Une spécification n’appartient pas à la catégorie du produit, ou sa valeur ne correspond pas à son type.")
	case errors.Is(err, ErrInvalidInput):
		productError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les informations du produit sont invalides ou incomplètes pour cette action.")
	default:
		handler.internal(writer, request, operation, err)
	}
	return true
}

func (handler *Handler) internal(writer http.ResponseWriter, request *http.Request, operation string, err error) {
	handler.logger.Error(operation, "error", err, "request_id", request.Header.Get("X-Request-ID"))
	productError(writer, http.StatusInternalServerError, "internal_error", "L’administration des produits est temporairement indisponible.")
}

func productError(writer http.ResponseWriter, status int, code, message string) {
	writeProductJSON(writer, status, map[string]any{"success": false, "error": map[string]string{"code": code, "message": message}, "meta": map[string]string{"api_version": "v3"}})
}

func writeProductJSON(writer http.ResponseWriter, status int, payload any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.Header().Set("Cache-Control", "private, no-store")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}
