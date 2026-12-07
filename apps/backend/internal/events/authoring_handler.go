package events

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"lms.local/platform/internal/identity"
)

type moderationInput struct {
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
}

func (handler *Handler) authoringOptions(writer http.ResponseWriter, request *http.Request) {
	options, err := handler.repository.AuthoringOptions(request.Context(), requestLocale(request))
	if handler.writeError(writer, request, "load event authoring options", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: options, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) listManaged(writer http.ResponseWriter, request *http.Request) {
	principal, _ := identity.PrincipalFromContext(request.Context())
	values := request.URL.Query()
	page, err := handler.repository.ListManaged(request.Context(), ManagedQuery{
		ActorID: principal.ID, Status: values.Get("status"), Search: values.Get("search"), Locale: requestLocale(request),
		Page: positiveInteger(values.Get("page")), PerPage: positiveInteger(values.Get("per_page")),
	})
	if handler.writeError(writer, request, "list managed events", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: page.Items, Meta: map[string]any{"api_version": "v3", "pagination": page.Page}})
}

func (handler *Handler) showManaged(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	if !validManagedIdentifier(identifier) {
		writeError(writer, http.StatusNotFound, "event_not_found", "Événement introuvable.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	item, err := handler.repository.FindManaged(request.Context(), principal.ID, identifier, requestLocale(request), principalIsAdmin(principal))
	if handler.writeError(writer, request, "load managed event", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: item, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) createManaged(writer http.ResponseWriter, request *http.Request) {
	key, ok := managedIdempotencyKey(writer, request)
	if !ok {
		return
	}
	input, ok := decodeManagedEventInput(writer, request)
	if !ok {
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.CreateManaged(request.Context(), ManagedCommand{ActorID: principal.ID, IdempotencyKey: key,
		Locale: requestLocale(request), CanManageAll: principalIsAdmin(principal), Input: input})
	if handler.writeError(writer, request, "create managed event", err) {
		return
	}
	status := http.StatusCreated
	if result.Reused {
		status = http.StatusOK
	}
	writeJSON(writer, status, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) updateManaged(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	if !validManagedIdentifier(identifier) {
		writeError(writer, http.StatusNotFound, "event_not_found", "Événement introuvable.")
		return
	}
	key, ok := managedIdempotencyKey(writer, request)
	if !ok {
		return
	}
	input, ok := decodeManagedEventInput(writer, request)
	if !ok {
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.UpdateManaged(request.Context(), ManagedCommand{ActorID: principal.ID, Identifier: identifier,
		IdempotencyKey: key, Locale: requestLocale(request), CanManageAll: principalIsAdmin(principal), Input: input})
	if handler.writeError(writer, request, "update managed event", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) submitManaged(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	if !validManagedIdentifier(identifier) {
		writeError(writer, http.StatusNotFound, "event_not_found", "Événement introuvable.")
		return
	}
	key, ok := managedIdempotencyKey(writer, request)
	if !ok {
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.SubmitManaged(request.Context(), ManagedCommand{ActorID: principal.ID, Identifier: identifier,
		IdempotencyKey: key, Locale: requestLocale(request), CanManageAll: principalIsAdmin(principal)})
	if handler.writeError(writer, request, "submit managed event", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) listModeration(writer http.ResponseWriter, request *http.Request) {
	values := request.URL.Query()
	page, err := handler.repository.ListModeration(request.Context(), ModerationQuery{Status: values.Get("status"), Search: values.Get("search"),
		Locale: requestLocale(request), Page: positiveInteger(values.Get("page")), PerPage: positiveInteger(values.Get("per_page"))})
	if handler.writeError(writer, request, "list event moderation", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: page.Items, Meta: map[string]any{"api_version": "v3", "pagination": page.Page}})
}

func (handler *Handler) moderate(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	if !validManagedIdentifier(identifier) {
		writeError(writer, http.StatusNotFound, "event_not_found", "Événement introuvable.")
		return
	}
	key, ok := managedIdempotencyKey(writer, request)
	if !ok {
		return
	}
	var input moderationInput
	decoder := json.NewDecoder(io.LimitReader(request.Body, 8*1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La décision de modération est invalide.")
		return
	}
	input.Decision, input.Reason = strings.TrimSpace(input.Decision), strings.TrimSpace(input.Reason)
	if (input.Decision != "approve" && input.Decision != "reject") || !runeLength(input.Reason, 0, 2000) || (input.Decision == "reject" && !runeLength(input.Reason, 3, 2000)) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La décision et son motif sont invalides.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Moderate(request.Context(), ModerationCommand{ActorID: principal.ID, Identifier: identifier,
		Decision: input.Decision, Reason: input.Reason, IdempotencyKey: key, Locale: requestLocale(request)})
	if handler.writeError(writer, request, "moderate event", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func decodeManagedEventInput(writer http.ResponseWriter, request *http.Request) (ManagedEventInput, bool) {
	var input ManagedEventInput
	decoder := json.NewDecoder(io.LimitReader(request.Body, 256*1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les informations de l’événement sont invalides.")
		return ManagedEventInput{}, false
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La requête doit contenir un seul objet JSON.")
		return ManagedEventInput{}, false
	}
	normalizeManagedInput(&input)
	if !validManagedInput(input) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Un ou plusieurs champs de l’événement sont invalides.")
		return ManagedEventInput{}, false
	}
	return input, true
}

func normalizeManagedInput(input *ManagedEventInput) {
	input.Type = strings.TrimSpace(input.Type)
	input.Title = strings.TrimSpace(input.Title)
	input.Subtitle = strings.TrimSpace(input.Subtitle)
	input.Summary = strings.TrimSpace(input.Summary)
	input.Description = strings.TrimSpace(input.Description)
	input.SEODescription = strings.TrimSpace(input.SEODescription)
	input.CategoryID = strings.TrimSpace(input.CategoryID)
	input.Thumbnail = strings.TrimSpace(input.Thumbnail)
	input.Cover = strings.TrimSpace(input.Cover)
	input.DemoVideo = strings.TrimSpace(input.DemoVideo)
	input.DemoVideoSource = strings.TrimSpace(input.DemoVideoSource)
	input.Timezone = strings.TrimSpace(input.Timezone)
	input.CountdownReference = strings.TrimSpace(input.CountdownReference)
	input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
	if input.Timezone == "" {
		input.Timezone = "UTC"
	}
	if input.Currency == "" {
		input.Currency = "USD"
	}
	for index := range input.Tickets {
		ticket := &input.Tickets[index]
		ticket.Title = strings.TrimSpace(ticket.Title)
		ticket.Description = strings.TrimSpace(ticket.Description)
		ticket.Icon = strings.TrimSpace(ticket.Icon)
		ticket.Currency = strings.ToUpper(strings.TrimSpace(ticket.Currency))
		if ticket.Currency == "" {
			ticket.Currency = input.Currency
		}
		for option := range ticket.Options {
			ticket.Options[option] = strings.TrimSpace(ticket.Options[option])
		}
	}
	for index := range input.Speakers {
		speaker := &input.Speakers[index]
		speaker.Name = strings.TrimSpace(speaker.Name)
		speaker.JobTitle = strings.TrimSpace(speaker.JobTitle)
		speaker.Description = strings.TrimSpace(speaker.Description)
		speaker.Image = strings.TrimSpace(speaker.Image)
		speaker.ExternalURL = strings.TrimSpace(speaker.ExternalURL)
	}
	if input.Location != nil {
		input.Location.Address = strings.TrimSpace(input.Location.Address)
		input.Location.ZipCode = strings.TrimSpace(input.Location.ZipCode)
	}
}

func validManagedInput(input ManagedEventInput) bool {
	if input.Type != "online" && input.Type != "in_person" {
		return false
	}
	if !runeLength(input.Title, 3, 255) || !runeLength(input.Subtitle, 0, 255) || !runeLength(input.Summary, 0, 1200) ||
		!runeLength(input.Description, 0, 50000) || !runeLength(input.SEODescription, 0, 320) {
		return false
	}
	if input.CategoryID != "" && uuid.Validate(input.CategoryID) != nil {
		return false
	}
	if _, err := time.LoadLocation(input.Timezone); err != nil {
		return false
	}
	if !currencyPattern.MatchString(input.Currency) || !validManagedMedia(input.Thumbnail) || !validManagedMedia(input.Cover) || !validManagedMedia(input.DemoVideo) {
		return false
	}
	if input.DemoVideoSource != "" && input.DemoVideoSource != "youtube" && input.DemoVideoSource != "vimeo" && input.DemoVideoSource != "upload" {
		return false
	}
	if input.Capacity != nil && (*input.Capacity < 1 || *input.Capacity > 1_000_000) {
		return false
	}
	if input.PurchaseLimit != nil && (*input.PurchaseLimit < 1 || *input.PurchaseLimit > 1000) {
		return false
	}
	if input.DurationMinutes != nil && (*input.DurationMinutes < 1 || *input.DurationMinutes > 525600) {
		return false
	}
	if input.StartsAt != nil && input.EndsAt != nil && !input.EndsAt.After(*input.StartsAt) {
		return false
	}
	if input.SalesEndAt != nil && input.StartsAt != nil && input.SalesEndAt.After(*input.StartsAt) {
		return false
	}
	if input.CountdownReference != "" && input.CountdownReference != "start_date" && input.CountdownReference != "sales_end_date" {
		return false
	}
	if len(input.Tickets) > 20 || len(input.Speakers) > 50 {
		return false
	}
	for _, ticket := range input.Tickets {
		if !runeLength(ticket.Title, 2, 255) || !runeLength(ticket.Description, 0, 2000) || ticket.PriceMinor < 0 || ticket.PriceMinor > 1_000_000_000_000 ||
			ticket.Currency != input.Currency || !currencyPattern.MatchString(ticket.Currency) || !runeLength(ticket.Icon, 0, 100) || len(ticket.Options) > 20 {
			return false
		}
		if ticket.Capacity != nil && (*ticket.Capacity < 1 || *ticket.Capacity > 1_000_000 || input.Capacity != nil && *ticket.Capacity > *input.Capacity) {
			return false
		}
		if ticket.RewardPoints != nil && (*ticket.RewardPoints < 0 || *ticket.RewardPoints > 10_000_000) {
			return false
		}
		if ticket.DiscountPercent != nil && (*ticket.DiscountPercent < 0 || *ticket.DiscountPercent > 100) {
			return false
		}
		if ticket.DiscountStarts != nil && ticket.DiscountEnds != nil && !ticket.DiscountEnds.After(*ticket.DiscountStarts) {
			return false
		}
		for _, option := range ticket.Options {
			if !runeLength(option, 1, 255) {
				return false
			}
		}
	}
	for _, speaker := range input.Speakers {
		if !runeLength(speaker.Name, 2, 255) || !runeLength(speaker.JobTitle, 0, 255) || !runeLength(speaker.Description, 0, 3000) ||
			!validManagedMedia(speaker.Image) || !validHTTPSURL(speaker.ExternalURL, 500) {
			return false
		}
	}
	if input.Location != nil && (!runeLength(input.Location.Address, 0, 1000) || !runeLength(input.Location.ZipCode, 0, 32)) {
		return false
	}
	return true
}

var currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)

func validManagedMedia(value string) bool {
	if value == "" {
		return true
	}
	if (strings.HasPrefix(value, "/store/") || strings.HasPrefix(value, "/assets/")) && len(value) <= 500 && !strings.Contains(value, "..") && !strings.ContainsAny(value, "\\\r\n\x00") {
		return true
	}
	return validHTTPSURL(value, 500)
}

func validHTTPSURL(value string, maximum int) bool {
	if value == "" {
		return true
	}
	if len(value) > maximum {
		return false
	}
	parsed, err := url.ParseRequestURI(value)
	return err == nil && parsed.Scheme == "https" && parsed.Hostname() != "" && parsed.User == nil
}

func runeLength(value string, minimum, maximum int) bool {
	length := utf8.RuneCountInString(value)
	return length >= minimum && length <= maximum
}

func validManagedIdentifier(value string) bool {
	return value != "" && len(value) <= 180 && !strings.ContainsAny(value, "\\/\r\n\x00")
}

func managedIdempotencyKey(writer http.ResponseWriter, request *http.Request) (string, bool) {
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if uuid.Validate(key) != nil {
		writeError(writer, http.StatusUnprocessableEntity, "idempotency_key_required", "Une clé d’idempotence UUID est requise.")
		return "", false
	}
	return key, true
}

func principalIsAdmin(principal identity.Principal) bool {
	for _, role := range principal.Roles {
		if role == "admin" {
			return true
		}
	}
	return false
}
