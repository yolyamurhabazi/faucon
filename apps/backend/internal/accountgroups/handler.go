package accountgroups

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"lms.local/platform/internal/identity"
)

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

func NewHandler(repository Repository, auth *identity.Middleware, logger *slog.Logger) *Handler {
	return &Handler{repository: repository, auth: auth, logger: logger}
}
func (handler *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/v3/admin/account-groups", handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission("admin_group_list", http.HandlerFunc(handler.list)))))
	mux.Handle("GET /api/v3/admin/account-groups/member-options", handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission("admin_group_list", http.HandlerFunc(handler.memberOptions)))))
	mux.Handle("GET /api/v3/admin/account-groups/{identifier}", handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission("admin_group_list", http.HandlerFunc(handler.show)))))
	mux.Handle("POST /api/v3/admin/account-groups", handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission("admin_group_create", http.HandlerFunc(handler.create)))))
	mux.Handle("PATCH /api/v3/admin/account-groups/{identifier}", handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission("admin_group_edit", http.HandlerFunc(handler.update)))))
	mux.Handle("PUT /api/v3/admin/account-groups/{identifier}/quotas", handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission("admin_update_group_registration_package", http.HandlerFunc(handler.updateQuotas)))))
	mux.Handle("DELETE /api/v3/admin/account-groups/{identifier}", handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission("admin_group_delete", http.HandlerFunc(handler.delete)))))
}

func (handler *Handler) list(w http.ResponseWriter, r *http.Request) {
	values := r.URL.Query()
	page, _ := strconv.Atoi(values.Get("page"))
	perPage, _ := strconv.Atoi(values.Get("per_page"))
	query := Query{Search: strings.TrimSpace(values.Get("search")), Status: strings.TrimSpace(values.Get("status")), Page: page, PerPage: perPage}
	if utf8.RuneCountInString(query.Search) > 160 || !oneOf(query.Status, "", "active", "inactive") || page < 0 || perPage < 0 || perPage > 100 {
		writeError(w, 422, "validation_failed", "Les filtres des groupes sont invalides.")
		return
	}
	result, err := handler.repository.List(r.Context(), query)
	if err != nil {
		handler.internalError(w, r, "list account groups", err)
		return
	}
	writeJSON(w, 200, envelope{Success: true, Data: result.Items, Meta: map[string]any{"api_version": "v3", "pagination": result.Page}})
}
func (handler *Handler) memberOptions(w http.ResponseWriter, r *http.Request) {
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	if utf8.RuneCountInString(search) > 160 {
		writeError(w, 422, "validation_failed", "La recherche est invalide.")
		return
	}
	items, err := handler.repository.MemberOptions(r.Context(), search, 20)
	if err != nil {
		handler.internalError(w, r, "list account group member options", err)
		return
	}
	writeJSON(w, 200, envelope{Success: true, Data: items, Meta: map[string]string{"api_version": "v3"}})
}
func (handler *Handler) show(w http.ResponseWriter, r *http.Request) {
	identifier := strings.TrimSpace(r.PathValue("identifier"))
	if uuid.Validate(identifier) != nil {
		writeError(w, 404, "not_found", "Groupe introuvable.")
		return
	}
	item, err := handler.repository.Find(r.Context(), identifier)
	if errors.Is(err, ErrNotFound) {
		writeError(w, 404, "not_found", "Groupe introuvable.")
		return
	}
	if err != nil {
		handler.internalError(w, r, "show account group", err)
		return
	}
	writeJSON(w, 200, envelope{Success: true, Data: item, Meta: map[string]string{"api_version": "v3"}})
}

type groupInput struct {
	Name            string       `json:"name"`
	Status          string       `json:"status"`
	DiscountPercent *float64     `json:"discount_percent"`
	MemberIDs       []string     `json:"member_ids"`
	Commissions     []Commission `json:"commissions"`
}

func (handler *Handler) create(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if uuid.Validate(key) != nil {
		writeError(w, 422, "validation_failed", "La clé d’idempotence est invalide.")
		return
	}
	input, ok := decodeGroupInput(w, r)
	if !ok {
		return
	}
	principal, _ := identity.PrincipalFromContext(r.Context())
	result, err := handler.repository.Create(r.Context(), CreateCommand{ActorID: principal.ID, IdempotencyKey: key, Name: input.Name, Status: input.Status, DiscountPercent: input.DiscountPercent, MemberIDs: input.MemberIDs, Commissions: input.Commissions})
	if handler.mutationError(w, r, "create account group", err) {
		return
	}
	writeJSON(w, 201, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}
func (handler *Handler) update(w http.ResponseWriter, r *http.Request) {
	identifier, key := strings.TrimSpace(r.PathValue("identifier")), strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if uuid.Validate(identifier) != nil || uuid.Validate(key) != nil {
		writeError(w, 422, "validation_failed", "La modification du groupe est invalide.")
		return
	}
	var input struct {
		Version int64 `json:"version"`
		groupInput
	}
	if !decodeStrict(w, r, 64<<10, &input) {
		return
	}
	if input.Version < 1 || !validateGroupInput(&input.groupInput) {
		writeError(w, 422, "validation_failed", "Les données du groupe sont invalides.")
		return
	}
	principal, _ := identity.PrincipalFromContext(r.Context())
	result, err := handler.repository.Update(r.Context(), UpdateCommand{ActorID: principal.ID, GroupID: identifier, IdempotencyKey: key, ExpectedVersion: input.Version, Name: input.Name, Status: input.Status, DiscountPercent: input.DiscountPercent, MemberIDs: input.MemberIDs, Commissions: input.Commissions})
	if handler.mutationError(w, r, "update account group", err) {
		return
	}
	writeJSON(w, 200, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}
func (handler *Handler) updateQuotas(w http.ResponseWriter, r *http.Request) {
	identifier, key := strings.TrimSpace(r.PathValue("identifier")), strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if uuid.Validate(identifier) != nil || uuid.Validate(key) != nil {
		writeError(w, 422, "validation_failed", "La modification des quotas est invalide.")
		return
	}
	var input struct {
		Version int64 `json:"version"`
		Quotas
	}
	if !decodeStrict(w, r, 16<<10, &input) {
		return
	}
	if input.Version < 1 || !oneOf(input.Status, "disabled", "active") || !validQuota(input.Quotas) {
		writeError(w, 422, "validation_failed", "Les quotas du groupe sont invalides.")
		return
	}
	principal, _ := identity.PrincipalFromContext(r.Context())
	result, err := handler.repository.UpdateQuotas(r.Context(), QuotaCommand{ActorID: principal.ID, GroupID: identifier, IdempotencyKey: key, ExpectedVersion: input.Version, Quotas: input.Quotas})
	if handler.mutationError(w, r, "update account group quotas", err) {
		return
	}
	writeJSON(w, 200, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}
func (handler *Handler) delete(w http.ResponseWriter, r *http.Request) {
	identifier, key := strings.TrimSpace(r.PathValue("identifier")), strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if uuid.Validate(identifier) != nil || uuid.Validate(key) != nil {
		writeError(w, 422, "validation_failed", "La suppression du groupe est invalide.")
		return
	}
	var input struct {
		Version int64 `json:"version"`
	}
	if !decodeStrict(w, r, 2048, &input) {
		return
	}
	if input.Version < 1 {
		writeError(w, 422, "validation_failed", "La version du groupe est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(r.Context())
	result, err := handler.repository.Delete(r.Context(), DeleteCommand{ActorID: principal.ID, GroupID: identifier, IdempotencyKey: key, ExpectedVersion: input.Version})
	if handler.mutationError(w, r, "delete account group", err) {
		return
	}
	writeJSON(w, 200, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func decodeGroupInput(w http.ResponseWriter, r *http.Request) (groupInput, bool) {
	var input groupInput
	if !decodeStrict(w, r, 64<<10, &input) {
		return groupInput{}, false
	}
	if !validateGroupInput(&input) {
		writeError(w, 422, "validation_failed", "Les données du groupe sont invalides.")
		return groupInput{}, false
	}
	return input, true
}
func validateGroupInput(input *groupInput) bool {
	input.Name = strings.TrimSpace(input.Name)
	input.Status = strings.ToLower(strings.TrimSpace(input.Status))
	if utf8.RuneCountInString(input.Name) < 1 || utf8.RuneCountInString(input.Name) > 64 || !oneOf(input.Status, "active", "inactive") || len(input.MemberIDs) > 500 || len(input.Commissions) > 7 {
		return false
	}
	if input.DiscountPercent != nil && (*input.DiscountPercent < 0 || *input.DiscountPercent > 100) {
		return false
	}
	seenMembers := map[string]bool{}
	for index, value := range input.MemberIDs {
		value = strings.TrimSpace(value)
		if uuid.Validate(value) != nil || seenMembers[value] {
			return false
		}
		seenMembers[value] = true
		input.MemberIDs[index] = value
	}
	sources := map[string]bool{}
	for index, item := range input.Commissions {
		item.Source = strings.ToLower(strings.TrimSpace(item.Source))
		item.Type = strings.ToLower(strings.TrimSpace(item.Type))
		item.Value = strings.TrimSpace(item.Value)
		number, err := strconv.ParseFloat(item.Value, 64)
		if err != nil || number < 0 || !oneOf(item.Source, "courses", "bundles", "virtual_products", "physical_products", "meetings", "events", "meeting_packages") || !oneOf(item.Type, "percent", "fixed_amount") || sources[item.Source] || (item.Type == "percent" && number > 100) {
			return false
		}
		sources[item.Source] = true
		input.Commissions[index] = item
	}
	return true
}
func validQuota(q Quotas) bool {
	for _, value := range []*int{q.InstructorsCount, q.StudentsCount, q.CoursesCapacity, q.CoursesCount, q.MeetingCount, q.ProductCount, q.EventsCount, q.MeetingPackagesCount, q.JobsCount} {
		if value != nil && *value < 0 {
			return false
		}
	}
	return true
}
func decodeStrict(w http.ResponseWriter, r *http.Request, limit int64, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeError(w, 422, "validation_failed", "Le document JSON est invalide.")
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, 422, "validation_failed", "Un seul document JSON est accepté.")
		return false
	}
	return true
}
func (handler *Handler) mutationError(w http.ResponseWriter, r *http.Request, operation string, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrNotFound):
		writeError(w, 404, "not_found", "Groupe introuvable.")
	case errors.Is(err, ErrVersionConflict):
		writeError(w, 409, "version_conflict", "Le groupe a changé. Rechargez-le avant de réessayer.")
	case errors.Is(err, ErrIdempotencyConflict):
		writeError(w, 409, "idempotency_conflict", "Cette clé d’idempotence est déjà utilisée pour une autre action.")
	case errors.Is(err, ErrInvalidMembers):
		writeError(w, 422, "invalid_members", "Un membre sélectionné est invalide ou n’existe plus.")
	default:
		handler.internalError(w, r, operation, err)
	}
	return true
}
func (handler *Handler) internalError(w http.ResponseWriter, r *http.Request, operation string, err error) {
	handler.logger.Error(operation, "error", err, "request_id", r.Header.Get("X-Request-ID"))
	writeError(w, 500, "internal_error", "L’administration des groupes est temporairement indisponible.")
}
func oneOf(value string, candidates ...string) bool {
	for _, candidate := range candidates {
		if value == candidate {
			return true
		}
	}
	return false
}
func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, envelope{Success: false, Error: map[string]string{"code": code, "message": message}, Meta: map[string]string{"api_version": "v3"}})
}
func writeJSON(w http.ResponseWriter, status int, payload envelope) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
