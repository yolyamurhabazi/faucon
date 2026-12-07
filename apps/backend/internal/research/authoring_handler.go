package research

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

type researchModerationInput struct {
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
}

func (handler *Handler) authoringOptions(writer http.ResponseWriter, request *http.Request) {
	options, err := handler.authoring.AuthoringOptions(request.Context(), requestLocale(request))
	if handler.writeAuthoringError(writer, request, "load Research authoring options", err) {
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: options, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) listManaged(writer http.ResponseWriter, request *http.Request) {
	principal, _ := identity.PrincipalFromContext(request.Context())
	values := request.URL.Query()
	page, err := handler.authoring.ListManaged(request.Context(), ManagedQuery{ActorID: principal.ID, Status: values.Get("status"), Search: values.Get("search"),
		Locale: requestLocale(request), Page: positiveInteger(values.Get("page")), PerPage: positiveInteger(values.Get("per_page"))})
	if handler.writeAuthoringError(writer, request, "list managed Research records", err) {
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: page.Items, Meta: map[string]any{"api_version": "v3", "pagination": page.Page}})
}

func (handler *Handler) showManaged(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	if !validResearchManagedIdentifier(identifier) {
		writeAPIError(writer, http.StatusNotFound, "research_not_found", "Publication introuvable.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	item, err := handler.authoring.FindManaged(request.Context(), principal.ID, identifier, requestLocale(request), researchPrincipalIsAdmin(principal))
	if handler.writeAuthoringError(writer, request, "load managed Research record", err) {
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: item, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) createManaged(writer http.ResponseWriter, request *http.Request) {
	key, ok := researchIdempotencyKey(writer, request)
	if !ok {
		return
	}
	input, ok := decodeManagedResearchInput(writer, request)
	if !ok {
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.authoring.CreateManaged(request.Context(), ManagedCommand{ActorID: principal.ID, IdempotencyKey: key, Locale: requestLocale(request), CanManageAll: researchPrincipalIsAdmin(principal), Input: input})
	if handler.writeAuthoringError(writer, request, "create managed Research record", err) {
		return
	}
	status := http.StatusCreated
	if result.Reused {
		status = http.StatusOK
	}
	writeAPIJSON(writer, status, apiEnvelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) updateManaged(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	if !validResearchManagedIdentifier(identifier) {
		writeAPIError(writer, http.StatusNotFound, "research_not_found", "Publication introuvable.")
		return
	}
	key, ok := researchIdempotencyKey(writer, request)
	if !ok {
		return
	}
	input, ok := decodeManagedResearchInput(writer, request)
	if !ok {
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.authoring.UpdateManaged(request.Context(), ManagedCommand{ActorID: principal.ID, Identifier: identifier, IdempotencyKey: key, Locale: requestLocale(request), CanManageAll: researchPrincipalIsAdmin(principal), Input: input})
	if handler.writeAuthoringError(writer, request, "update managed Research record", err) {
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) submitManaged(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	if !validResearchManagedIdentifier(identifier) {
		writeAPIError(writer, http.StatusNotFound, "research_not_found", "Publication introuvable.")
		return
	}
	key, ok := researchIdempotencyKey(writer, request)
	if !ok {
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.authoring.SubmitManaged(request.Context(), ManagedCommand{ActorID: principal.ID, Identifier: identifier, IdempotencyKey: key, Locale: requestLocale(request), CanManageAll: researchPrincipalIsAdmin(principal)})
	if handler.writeAuthoringError(writer, request, "submit managed Research record", err) {
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) listModeration(writer http.ResponseWriter, request *http.Request) {
	values := request.URL.Query()
	page, err := handler.authoring.ListModeration(request.Context(), ModerationQuery{Status: values.Get("status"), Search: values.Get("search"),
		Locale: requestLocale(request), Page: positiveInteger(values.Get("page")), PerPage: positiveInteger(values.Get("per_page"))})
	if handler.writeAuthoringError(writer, request, "list Research moderation", err) {
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: page.Items, Meta: map[string]any{"api_version": "v3", "pagination": page.Page}})
}

func (handler *Handler) moderate(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	if !validResearchManagedIdentifier(identifier) {
		writeAPIError(writer, http.StatusNotFound, "research_not_found", "Publication introuvable.")
		return
	}
	key, ok := researchIdempotencyKey(writer, request)
	if !ok {
		return
	}
	var input researchModerationInput
	decoder := json.NewDecoder(io.LimitReader(request.Body, 12*1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "La décision de modération est invalide.")
		return
	}
	input.Decision, input.Reason = strings.TrimSpace(input.Decision), strings.TrimSpace(input.Reason)
	validDecision := input.Decision == "approve" || input.Decision == "request_changes" || input.Decision == "reject" || input.Decision == "withdraw" || input.Decision == "retract"
	reasonRequired := input.Decision != "approve"
	if !validDecision || !researchRuneLength(input.Reason, 0, 2000) || (reasonRequired && !researchRuneLength(input.Reason, 3, 2000)) {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "La décision et son motif sont invalides.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.authoring.Moderate(request.Context(), ModerationCommand{ActorID: principal.ID, Identifier: identifier, Decision: input.Decision, Reason: input.Reason, IdempotencyKey: key, Locale: requestLocale(request)})
	if handler.writeAuthoringError(writer, request, "moderate Research record", err) {
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func decodeManagedResearchInput(writer http.ResponseWriter, request *http.Request) (ManagedRecordInput, bool) {
	var input ManagedRecordInput
	decoder := json.NewDecoder(io.LimitReader(request.Body, 256*1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les métadonnées de la publication sont invalides.")
		return ManagedRecordInput{}, false
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "La requête doit contenir un seul objet JSON.")
		return ManagedRecordInput{}, false
	}
	normalizeManagedResearchInput(&input)
	if !validManagedResearchInput(input) {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "Un ou plusieurs champs de la publication sont invalides.")
		return ManagedRecordInput{}, false
	}
	return input, true
}

func normalizeManagedResearchInput(input *ManagedRecordInput) {
	input.Type = strings.TrimSpace(input.Type)
	input.Language = strings.ToLower(strings.TrimSpace(input.Language))
	input.Locale = strings.ToLower(strings.TrimSpace(input.Locale))
	if input.Locale == "" {
		input.Locale = input.Language
	}
	if input.Language == "" {
		input.Language = "fr"
	}
	if input.Locale == "" {
		input.Locale = "fr"
	}
	input.Title = strings.TrimSpace(input.Title)
	input.Abstract = strings.TrimSpace(input.Abstract)
	input.Description = strings.TrimSpace(input.Description)
	input.Methodology = strings.TrimSpace(input.Methodology)
	input.Results = strings.TrimSpace(input.Results)
	input.Limitations = strings.TrimSpace(input.Limitations)
	input.Context = strings.TrimSpace(input.Context)
	input.PublicationClaim = strings.TrimSpace(input.PublicationClaim)
	if input.PublicationClaim == "" {
		input.PublicationClaim = "community_deposit"
	}
	input.AccessLevel = strings.TrimSpace(input.AccessLevel)
	if input.AccessLevel == "" {
		input.AccessLevel = "public"
	}
	input.LicenseCode = strings.ToUpper(strings.TrimSpace(input.LicenseCode))
	input.LicenseURL = strings.TrimSpace(input.LicenseURL)
	input.PublicationDate = strings.TrimSpace(input.PublicationDate)
	input.JournalTitle = strings.TrimSpace(input.JournalTitle)
	input.Volume = strings.TrimSpace(input.Volume)
	input.Issue = strings.TrimSpace(input.Issue)
	input.PageRange = strings.TrimSpace(input.PageRange)
	input.Publisher = strings.TrimSpace(input.Publisher)
	input.Edition = strings.TrimSpace(input.Edition)
	input.Institution = strings.TrimSpace(input.Institution)
	input.Degree = strings.TrimSpace(input.Degree)
	input.ConferenceName = strings.TrimSpace(input.ConferenceName)
	input.Country = strings.ToUpper(strings.TrimSpace(input.Country))
	input.ExternalURL = strings.TrimSpace(input.ExternalURL)
	input.SubjectIDs = uniqueResearchValues(input.SubjectIDs, func(v string) string { return strings.TrimSpace(v) })
	input.Keywords = uniqueResearchValues(input.Keywords, func(v string) string { return strings.ToLower(strings.TrimSpace(v)) })
	for index := range input.Contributors {
		contributor := &input.Contributors[index]
		contributor.DisplayName = strings.TrimSpace(contributor.DisplayName)
		contributor.GivenName = strings.TrimSpace(contributor.GivenName)
		contributor.FamilyName = strings.TrimSpace(contributor.FamilyName)
		contributor.Role = strings.ToLower(strings.TrimSpace(contributor.Role))
		if contributor.Role == "" {
			contributor.Role = "author"
		}
		contributor.ORCID = normalizeORCID(contributor.ORCID)
		for a := range contributor.Affiliations {
			affiliation := &contributor.Affiliations[a]
			affiliation.Name = strings.TrimSpace(affiliation.Name)
			affiliation.Department = strings.TrimSpace(affiliation.Department)
			affiliation.Country = strings.ToUpper(strings.TrimSpace(affiliation.Country))
			affiliation.RORID = normalizeROR(affiliation.RORID)
		}
	}
	for index := range input.Identifiers {
		input.Identifiers[index].Scheme = strings.ToLower(strings.TrimSpace(input.Identifiers[index].Scheme))
		input.Identifiers[index].Value = strings.TrimSpace(input.Identifiers[index].Value)
	}
}

func validManagedResearchInput(input ManagedRecordInput) bool {
	if !researchAllowed(input.Type, []string{"journal_article", "preprint", "book", "book_chapter", "thesis", "conference_paper", "report", "dataset"}) || !languagePattern.MatchString(input.Language) || !languagePattern.MatchString(input.Locale) {
		return false
	}
	if !researchRuneLength(input.Title, 3, 500) || !researchRuneLength(input.Abstract, 0, 10000) || !researchRuneLength(input.Description, 0, 50000) || !researchRuneLength(input.Methodology, 0, 30000) || !researchRuneLength(input.Results, 0, 30000) || !researchRuneLength(input.Limitations, 0, 20000) || !researchRuneLength(input.Context, 0, 20000) {
		return false
	}
	if !researchAllowed(input.PublicationClaim, []string{"community_deposit", "external_publication", "peer_reviewed", "corrected"}) || !researchAllowed(input.AccessLevel, []string{"public", "authenticated", "embargo", "private"}) {
		return false
	}
	if input.AccessLevel == "embargo" && input.EmbargoUntil == nil {
		return false
	}
	if input.EmbargoUntil != nil && input.EmbargoUntil.Before(time.Now().Add(-24*time.Hour)) {
		return false
	}
	if !researchRuneLength(input.LicenseCode, 0, 40) || !researchHTTPSURL(input.LicenseURL, 500) || !researchHTTPSURL(input.ExternalURL, 1000) {
		return false
	}
	if input.PublicationDate != "" {
		if _, err := time.Parse("2006-01-02", input.PublicationDate); err != nil {
			return false
		}
	}
	if input.Country != "" && !countryPattern.MatchString(input.Country) {
		return false
	}
	if !researchRuneLength(input.JournalTitle, 0, 500) || !researchRuneLength(input.Volume, 0, 40) || !researchRuneLength(input.Issue, 0, 40) || !researchRuneLength(input.PageRange, 0, 60) || !researchRuneLength(input.Publisher, 0, 500) || !researchRuneLength(input.Edition, 0, 60) || !researchRuneLength(input.Institution, 0, 500) || !researchRuneLength(input.Degree, 0, 255) || !researchRuneLength(input.ConferenceName, 0, 500) {
		return false
	}
	if len(input.SubjectIDs) > 20 || len(input.Keywords) > 30 || len(input.Contributors) > 100 || len(input.Identifiers) > 20 {
		return false
	}
	for _, id := range input.SubjectIDs {
		if uuid.Validate(id) != nil {
			return false
		}
	}
	for _, keyword := range input.Keywords {
		if !researchRuneLength(keyword, 2, 100) {
			return false
		}
	}
	corresponding := 0
	for _, contributor := range input.Contributors {
		if !researchRuneLength(contributor.DisplayName, 2, 255) || !researchRuneLength(contributor.GivenName, 0, 255) || !researchRuneLength(contributor.FamilyName, 0, 255) || !researchAllowed(contributor.Role, []string{"author", "co_author", "editor", "supervisor", "translator"}) || (contributor.ORCID != "" && !orcidPattern.MatchString(contributor.ORCID)) || len(contributor.Affiliations) > 20 {
			return false
		}
		if contributor.IsCorresponding {
			corresponding++
		}
		for _, affiliation := range contributor.Affiliations {
			if !researchRuneLength(affiliation.Name, 2, 500) || !researchRuneLength(affiliation.Department, 0, 500) || (affiliation.Country != "" && !countryPattern.MatchString(affiliation.Country)) || (affiliation.RORID != "" && !rorPattern.MatchString(affiliation.RORID)) {
				return false
			}
		}
	}
	if corresponding > 1 {
		return false
	}
	seen := map[string]bool{}
	for _, identifier := range input.Identifiers {
		if !researchAllowed(identifier.Scheme, []string{"doi", "isbn", "issn", "pmid", "handle", "other"}) || !researchRuneLength(identifier.Value, 1, 500) {
			return false
		}
		key := identifier.Scheme + ":" + normalizeIdentifier(identifier.Value)
		if seen[key] {
			return false
		}
		seen[key] = true
		if identifier.Scheme == "doi" && !doiPattern.MatchString(normalizeIdentifier(identifier.Value)) {
			return false
		}
	}
	return true
}

func (handler *Handler) writeAuthoringError(writer http.ResponseWriter, request *http.Request, operation string, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrManagedNotFound):
		writeAPIError(writer, http.StatusNotFound, "research_not_found", "Publication introuvable.")
	case errors.Is(err, ErrManagedLocked):
		writeAPIError(writer, http.StatusConflict, "research_locked", "Cette publication ne peut pas être modifiée dans son état actuel.")
	case errors.Is(err, ErrManagedIncomplete):
		writeAPIError(writer, http.StatusConflict, "research_incomplete", "Confirmez les droits et ajoutez un domaine ainsi qu’un auteur avant la soumission.")
	case errors.Is(err, ErrManagedSubject):
		writeAPIError(writer, http.StatusUnprocessableEntity, "subject_not_found", "Un domaine sélectionné est indisponible.")
	case errors.Is(err, ErrManagedIdentifier):
		writeAPIError(writer, http.StatusConflict, "identifier_conflict", "Cet identifiant documentaire existe déjà.")
	case errors.Is(err, ErrManagedIdempotency):
		writeAPIError(writer, http.StatusConflict, "idempotency_conflict", "Cette clé d’idempotence a déjà été utilisée pour une autre modification.")
	case errors.Is(err, ErrManagedFileLimit):
		writeAPIError(writer, http.StatusConflict, "research_file_limit", "Le nombre maximal de fichiers pour cette publication est atteint.")
	case errors.Is(err, ErrManagedFileExists):
		writeAPIError(writer, http.StatusConflict, "research_file_duplicate", "Ce fichier est déjà associé à cette publication.")
	case errors.Is(err, ErrModerationState):
		writeAPIError(writer, http.StatusConflict, "research_moderation_state_conflict", "La publication n’est plus dans un état compatible avec cette décision.")
	default:
		handler.internalError(writer, request, operation, err)
	}
	return true
}

var languagePattern = regexp.MustCompile(`^[a-z]{2,3}(?:-[a-z0-9]{2,8})*$`)
var countryPattern = regexp.MustCompile(`^[A-Z]{2}$`)
var doiPattern = regexp.MustCompile(`^10\.[0-9]{4,9}/[-._;()/:a-z0-9]+$`)
var orcidPattern = regexp.MustCompile(`^\d{4}-\d{4}-\d{4}-\d{3}[\dX]$`)
var rorPattern = regexp.MustCompile(`^0[a-z0-9]{8}$`)

func researchRuneLength(value string, minimum, maximum int) bool {
	length := utf8.RuneCountInString(value)
	return length >= minimum && length <= maximum
}
func researchAllowed(value string, allowed []string) bool {
	for _, candidate := range allowed {
		if value == candidate {
			return true
		}
	}
	return false
}
func researchHTTPSURL(value string, maximum int) bool {
	if value == "" {
		return true
	}
	if len(value) > maximum {
		return false
	}
	parsed, err := url.ParseRequestURI(value)
	return err == nil && parsed.Scheme == "https" && parsed.Hostname() != "" && parsed.User == nil
}
func validResearchManagedIdentifier(value string) bool {
	return value != "" && len(value) <= 180 && !strings.ContainsAny(value, "\\/\r\n\x00")
}
func researchIdempotencyKey(writer http.ResponseWriter, request *http.Request) (string, bool) {
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if uuid.Validate(key) != nil {
		writeAPIError(writer, http.StatusUnprocessableEntity, "idempotency_key_required", "Une clé d’idempotence UUID est requise.")
		return "", false
	}
	return key, true
}
func researchPrincipalIsAdmin(principal identity.Principal) bool {
	for _, role := range principal.Roles {
		if role == "admin" {
			return true
		}
	}
	return false
}
func normalizeORCID(value string) string {
	value = strings.TrimSpace(value)
	value = strings.TrimPrefix(value, "https://orcid.org/")
	return strings.ToUpper(value)
}
func normalizeROR(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.TrimPrefix(value, "https://ror.org/")
	return value
}
func uniqueResearchValues(values []string, normalize func(string) string) []string {
	seen := map[string]bool{}
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = normalize(value)
		if value != "" && !seen[value] {
			seen[value] = true
			result = append(result, value)
		}
	}
	return result
}
