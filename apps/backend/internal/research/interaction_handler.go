package research

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"lms.local/platform/internal/identity"
)

type researchReactionInput struct {
	Type string `json:"type"`
}

type researchCommentInput struct {
	Body     string `json:"body"`
	ParentID string `json:"parent_public_id"`
}

func (handler *Handler) reactRecord(writer http.ResponseWriter, request *http.Request) {
	handler.changeResearchReaction(writer, request, "record")
}

func (handler *Handler) reactResearchComment(writer http.ResponseWriter, request *http.Request) {
	handler.changeResearchReaction(writer, request, "comment")
}

func (handler *Handler) changeResearchReaction(writer http.ResponseWriter, request *http.Request, kind string) {
	identifier := strings.TrimSpace(request.PathValue("publicID"))
	if kind == "comment" {
		identifier = strings.TrimSpace(request.PathValue("commentID"))
	}
	key, ok := researchIdempotencyKey(writer, request)
	if !ok {
		return
	}
	var input researchReactionInput
	if uuid.Validate(identifier) != nil || !decodeResearchInteractionJSON(writer, request, 2048, &input) {
		if uuid.Validate(identifier) != nil {
			writeAPIError(writer, http.StatusNotFound, "interaction_not_found", "Ressource introuvable.")
		}
		return
	}
	input.Type = normalizeResearchReaction(input.Type)
	if !researchAllowed(input.Type, []string{"like", "celebrate", "support", "insightful"}) {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "Réaction invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	command := InteractionCommand{ActorID: principal.ID, TargetID: identifier, Type: input.Type, IdempotencyKey: key}
	var result InteractionAction
	var err error
	if kind == "comment" {
		result, err = handler.interactions.ToggleCommentReaction(request.Context(), command)
	} else {
		result, err = handler.interactions.ToggleRecordReaction(request.Context(), command)
	}
	if handler.writeInteractionError(writer, request, "change Research reaction", err) {
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: result, Meta: map[string]any{
		"api_version": "v3", "counts": map[string]int64{"reactions": result.Count},
	}})
}

func (handler *Handler) bookmarkRecord(writer http.ResponseWriter, request *http.Request) {
	recordID := strings.TrimSpace(request.PathValue("publicID"))
	key, ok := researchIdempotencyKey(writer, request)
	if !ok {
		return
	}
	if uuid.Validate(recordID) != nil {
		writeAPIError(writer, http.StatusNotFound, "research_not_found", "Publication introuvable.")
		return
	}
	if request.ContentLength > 0 {
		var empty struct{}
		if !decodeResearchInteractionJSON(writer, request, 1024, &empty) {
			return
		}
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.interactions.ToggleBookmark(request.Context(), InteractionCommand{
		ActorID: principal.ID, TargetID: recordID, IdempotencyKey: key,
	})
	if handler.writeInteractionError(writer, request, "change Research bookmark", err) {
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: result, Meta: map[string]any{
		"api_version": "v3", "counts": map[string]int64{"bookmarks": result.Count},
	}})
}

func (handler *Handler) commentRecord(writer http.ResponseWriter, request *http.Request) {
	recordID := strings.TrimSpace(request.PathValue("publicID"))
	key, ok := researchIdempotencyKey(writer, request)
	if !ok {
		return
	}
	var input researchCommentInput
	if uuid.Validate(recordID) != nil || !decodeResearchInteractionJSON(writer, request, 16*1024, &input) {
		if uuid.Validate(recordID) != nil {
			writeAPIError(writer, http.StatusNotFound, "research_not_found", "Publication introuvable.")
		}
		return
	}
	input.Body = strings.TrimSpace(input.Body)
	input.ParentID = strings.TrimSpace(input.ParentID)
	if input.Body == "" || utf8.RuneCountInString(input.Body) > 5000 || (input.ParentID != "" && uuid.Validate(input.ParentID) != nil) {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "Commentaire invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.interactions.CreateComment(request.Context(), CommentCommand{
		ActorID: principal.ID, RecordID: recordID, ParentID: input.ParentID, Body: input.Body, IdempotencyKey: key,
	})
	if handler.writeInteractionError(writer, request, "create Research comment", err) {
		return
	}
	status := http.StatusCreated
	if result.Reused {
		status = http.StatusOK
	}
	writeAPIJSON(writer, status, apiEnvelope{Success: true, Data: result, Meta: map[string]any{
		"api_version": "v3", "counts": map[string]int64{"comments": result.Count},
	}})
}

func decodeResearchInteractionJSON(writer http.ResponseWriter, request *http.Request, maximum int64, destination any) bool {
	decoder := json.NewDecoder(io.LimitReader(request.Body, maximum))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "La requête est invalide.")
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "La requête doit contenir un seul objet JSON.")
		return false
	}
	return true
}

func (handler *Handler) writeInteractionError(writer http.ResponseWriter, request *http.Request, operation string, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrInteractionNotFound), errors.Is(err, ErrNotFound):
		writeAPIError(writer, http.StatusNotFound, "interaction_not_found", "Ressource introuvable.")
	case errors.Is(err, ErrInteractionBlocked):
		writeAPIError(writer, http.StatusForbidden, "interaction_blocked", "Cette interaction n’est pas autorisée.")
	case errors.Is(err, ErrInteractionParent):
		writeAPIError(writer, http.StatusUnprocessableEntity, "invalid_parent", "La réponse doit viser un commentaire racine de cette publication.")
	case errors.Is(err, ErrInteractionIdempotency):
		writeAPIError(writer, http.StatusConflict, "idempotency_conflict", "Cette clé d’idempotence a déjà servi pour une autre action.")
	case errors.Is(err, ErrReportExists):
		writeAPIError(writer, http.StatusConflict, "report_exists", "Un signalement actif existe déjà pour ce contenu.")
	case errors.Is(err, ErrReportOwnContent):
		writeAPIError(writer, http.StatusUnprocessableEntity, "own_content", "Vous ne pouvez pas signaler votre propre contenu.")
	case errors.Is(err, ErrReportState):
		writeAPIError(writer, http.StatusConflict, "report_state_conflict", "Ce signalement ne peut plus recevoir cette décision.")
	default:
		handler.internalError(writer, request, operation, err)
	}
	return true
}
