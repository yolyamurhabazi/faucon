package research

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"lms.local/platform/internal/identity"
)

type researchReportInput struct {
	Reason  string `json:"reason"`
	Details string `json:"details"`
}

type researchReportDecisionInput struct {
	Action string `json:"action"`
	Note   string `json:"note"`
}

func (handler *Handler) reportRecord(writer http.ResponseWriter, request *http.Request) {
	handler.reportResearchTarget(writer, request, "record")
}

func (handler *Handler) reportComment(writer http.ResponseWriter, request *http.Request) {
	handler.reportResearchTarget(writer, request, "comment")
}

func (handler *Handler) reportResearchTarget(writer http.ResponseWriter, request *http.Request, targetType string) {
	identifier := strings.TrimSpace(request.PathValue("publicID"))
	if targetType == "comment" {
		identifier = strings.TrimSpace(request.PathValue("commentID"))
	}
	key, ok := researchIdempotencyKey(writer, request)
	if !ok {
		return
	}
	var input researchReportInput
	if uuid.Validate(identifier) != nil || !decodeResearchInteractionJSON(writer, request, 8*1024, &input) {
		if uuid.Validate(identifier) != nil {
			writeAPIError(writer, http.StatusNotFound, "interaction_not_found", "Ressource introuvable.")
		}
		return
	}
	input.Reason = strings.ToLower(strings.TrimSpace(input.Reason))
	input.Details = strings.TrimSpace(input.Details)
	if !researchAllowed(input.Reason, []string{"spam", "harassment", "dangerous_link", "copyright", "misinformation", "privacy", "other"}) ||
		utf8.RuneCountInString(input.Details) > 2000 || (input.Reason == "other" && utf8.RuneCountInString(input.Details) < 10) {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le motif du signalement est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.governance.ReportResearch(request.Context(), ReportCommand{
		ActorID: principal.ID, TargetID: identifier, TargetType: targetType,
		Reason: input.Reason, Details: input.Details, IdempotencyKey: key,
	})
	if handler.writeInteractionError(writer, request, "report Research content", err) {
		return
	}
	status := http.StatusCreated
	if result.Reused {
		status = http.StatusOK
	}
	writeAPIJSON(writer, status, apiEnvelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) listCommunityReports(writer http.ResponseWriter, request *http.Request) {
	query := request.URL.Query()
	status := strings.ToLower(strings.TrimSpace(query.Get("status")))
	if status == "" {
		status = "open"
	}
	if !researchAllowed(status, []string{"open", "reviewing", "resolved", "dismissed", "appealed"}) || utf8.RuneCountInString(query.Get("search")) > 255 {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les filtres de signalement sont invalides.")
		return
	}
	page, err := handler.governance.ListReports(request.Context(), ReportQuery{
		Status: status, Search: strings.TrimSpace(query.Get("search")), Locale: requestLocale(request),
		Page: positiveInteger(query.Get("page")), PerPage: positiveInteger(query.Get("per_page")),
	})
	if err != nil {
		handler.internalError(writer, request, "list Research community reports", err)
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: page.Items, Meta: map[string]any{"api_version": "v3", "pagination": page.Page}})
}

func (handler *Handler) decideCommunityReport(writer http.ResponseWriter, request *http.Request) {
	reportID := strings.TrimSpace(request.PathValue("reportID"))
	key, ok := researchIdempotencyKey(writer, request)
	if !ok {
		return
	}
	var input researchReportDecisionInput
	if uuid.Validate(reportID) != nil || !decodeResearchInteractionJSON(writer, request, 8*1024, &input) {
		if uuid.Validate(reportID) != nil {
			writeAPIError(writer, http.StatusNotFound, "report_not_found", "Signalement introuvable.")
		}
		return
	}
	input.Action = strings.ToLower(strings.TrimSpace(input.Action))
	input.Note = strings.TrimSpace(input.Note)
	if !researchAllowed(input.Action, []string{"review", "dismiss", "resolve", "hide_comment"}) || utf8.RuneCountInString(input.Note) > 2000 ||
		(input.Action != "review" && utf8.RuneCountInString(input.Note) < 3) {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "La décision de modération est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.governance.DecideReport(request.Context(), ReportDecisionCommand{
		ModeratorID: principal.ID, ReportID: reportID, Action: input.Action, Note: input.Note,
		Locale: requestLocale(request), IdempotencyKey: key,
	})
	if handler.writeInteractionError(writer, request, "moderate Research community report", err) {
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}
