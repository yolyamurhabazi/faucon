package social

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"lms.local/platform/internal/identity"
)

const socialPermission = "panel_professional_network"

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

type createPostInput struct {
	Body            string `json:"body"`
	Language        string `json:"language"`
	Visibility      string `json:"visibility"`
	CommentsEnabled *bool  `json:"comments_enabled"`
}

type reactionInput struct {
	Type string `json:"type"`
}

type commentInput struct {
	Body     string `json:"body"`
	ParentID string `json:"parent_public_id"`
}

type shareInput struct {
	Type        string `json:"type"`
	Destination string `json:"destination"`
}

func NewHandler(repository Repository, auth *identity.Middleware, logger *slog.Logger) *Handler {
	return &Handler{repository: repository, auth: auth, logger: logger}
}

func (handler *Handler) RegisterRoutes(mux *http.ServeMux) {
	public := func(next http.HandlerFunc) http.Handler { return handler.auth.OptionalSession(next) }
	mutate := func(next http.HandlerFunc) http.Handler {
		return handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission(socialPermission, next)))
	}
	mux.Handle("GET /api/v3/social/feed", public(handler.feed))
	mux.Handle("GET /api/v3/social/events", public(handler.events))
	mux.Handle("GET /api/v3/social/posts/{post}", public(handler.show))
	mux.Handle("GET /api/v3/social/media/{media}", public(handler.media))
	mux.Handle("GET /api/v3/social/stories/{story}/media", public(handler.storyMedia))
	mux.Handle("POST /api/v3/social/posts", mutate(handler.create))
	mux.Handle("POST /api/v3/social/posts/{post}/reactions", mutate(handler.reactPost))
	mux.Handle("POST /api/v3/social/comments/{comment}/reactions", mutate(handler.reactComment))
	mux.Handle("POST /api/v3/social/posts/{post}/bookmark", mutate(handler.bookmark))
	mux.Handle("POST /api/v3/social/posts/{post}/comments", mutate(handler.comment))
	mux.Handle("POST /api/v3/social/posts/{post}/shares", mutate(handler.share))
}

func (handler *Handler) feed(writer http.ResponseWriter, request *http.Request) {
	viewerID := principalID(request)
	feed, err := handler.repository.Feed(request.Context(), FeedQuery{
		Tab: request.URL.Query().Get("tab"), Cursor: request.URL.Query().Get("cursor"), Search: strings.TrimSpace(request.URL.Query().Get("search")),
		ViewerID: viewerID, Limit: positiveInteger(request.URL.Query().Get("limit")),
	})
	if handler.writeError(writer, request, "load social feed", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: feed, Meta: map[string]any{"api_version": "v3", "authenticated": viewerID != ""}})
}

func (handler *Handler) show(writer http.ResponseWriter, request *http.Request) {
	postID := strings.TrimSpace(request.PathValue("post"))
	if !validUUID(postID) {
		writeError(writer, http.StatusNotFound, "post_not_found", "Publication introuvable.")
		return
	}
	post, err := handler.repository.FindPost(request.Context(), postID, principalID(request))
	if handler.writeError(writer, request, "load social post", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: map[string]any{"post": post}, Meta: map[string]any{"api_version": "v3", "authenticated": principalID(request) != ""}})
}

func (handler *Handler) events(writer http.ResponseWriter, request *http.Request) {
	after, _ := strconv.ParseInt(strings.TrimSpace(request.URL.Query().Get("after")), 10, 64)
	if after < 0 {
		after = 0
	}
	events, last, err := handler.repository.Events(request.Context(), principalID(request), after, positiveInteger(request.URL.Query().Get("limit")))
	if handler.writeError(writer, request, "load social events", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: events, Meta: map[string]any{"api_version": "v3", "last_event_id": last}})
}

func (handler *Handler) create(writer http.ResponseWriter, request *http.Request) {
	key, ok := requireIdempotency(writer, request)
	if !ok {
		return
	}
	var input createPostInput
	if !decodeJSON(writer, request, 16*1024, &input) {
		return
	}
	input.Body, input.Language, input.Visibility = strings.TrimSpace(input.Body), normalizeLanguage(input.Language), strings.TrimSpace(input.Visibility)
	if input.Body == "" || len([]rune(input.Body)) > 10000 || !allowed(input.Visibility, "public", "connections", "private") {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le contenu ou la visibilité de la publication est invalide.")
		return
	}
	comments := true
	if input.CommentsEnabled != nil {
		comments = *input.CommentsEnabled
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	post, reused, err := handler.repository.CreatePost(request.Context(), CreatePostCommand{AuthorID: principal.ID, Body: input.Body, Language: input.Language, Visibility: input.Visibility, CommentsEnabled: comments, IdempotencyKey: key})
	if handler.writeError(writer, request, "create social post", err) {
		return
	}
	status := http.StatusCreated
	if reused {
		status = http.StatusOK
	}
	writeJSON(writer, status, envelope{Success: true, Data: map[string]any{"post": post, "reused": reused}, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) reactPost(writer http.ResponseWriter, request *http.Request) {
	handler.react(writer, request, "post")
}

func (handler *Handler) reactComment(writer http.ResponseWriter, request *http.Request) {
	handler.react(writer, request, "comment")
}

func (handler *Handler) react(writer http.ResponseWriter, request *http.Request, kind string) {
	identifier := strings.TrimSpace(request.PathValue(kind))
	if !validUUID(identifier) {
		writeError(writer, http.StatusNotFound, kind+"_not_found", "Ressource introuvable.")
		return
	}
	var input reactionInput
	if !decodeJSON(writer, request, 2*1024, &input) {
		return
	}
	input.Type = strings.TrimSpace(input.Type)
	if !allowed(input.Type, "like", "celebrate", "support", "insightful") {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Réaction invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	var result ActionResult
	var err error
	if kind == "post" {
		result, err = handler.repository.TogglePostReaction(request.Context(), identifier, principal.ID, input.Type)
	} else {
		result, err = handler.repository.ToggleCommentReaction(request.Context(), identifier, principal.ID, input.Type)
	}
	if handler.writeError(writer, request, "change social reaction", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]any{"api_version": "v3", "counts": map[string]int64{"reactions": result.Count}}})
}

func (handler *Handler) bookmark(writer http.ResponseWriter, request *http.Request) {
	postID := strings.TrimSpace(request.PathValue("post"))
	if !validUUID(postID) {
		writeError(writer, http.StatusNotFound, "post_not_found", "Publication introuvable.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.ToggleBookmark(request.Context(), postID, principal.ID)
	if handler.writeError(writer, request, "change social bookmark", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) comment(writer http.ResponseWriter, request *http.Request) {
	postID := strings.TrimSpace(request.PathValue("post"))
	key, ok := requireIdempotency(writer, request)
	if !ok {
		return
	}
	var input commentInput
	if !validUUID(postID) || !decodeJSON(writer, request, 8*1024, &input) {
		if !validUUID(postID) {
			writeError(writer, http.StatusNotFound, "post_not_found", "Publication introuvable.")
		}
		return
	}
	input.Body, input.ParentID = strings.TrimSpace(input.Body), strings.TrimSpace(input.ParentID)
	if input.Body == "" || len([]rune(input.Body)) > 5000 || (input.ParentID != "" && !validUUID(input.ParentID)) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Commentaire invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	comment, count, reused, err := handler.repository.AddComment(request.Context(), AddCommentCommand{PostID: postID, AccountID: principal.ID, ParentID: input.ParentID, Body: input.Body, IdempotencyKey: key})
	if handler.writeError(writer, request, "create social comment", err) {
		return
	}
	status := http.StatusCreated
	if reused {
		status = http.StatusOK
	}
	writeJSON(writer, status, envelope{Success: true, Data: map[string]any{"comment": comment, "reused": reused}, Meta: map[string]any{"api_version": "v3", "counts": map[string]int64{"comments": count}}})
}

func (handler *Handler) share(writer http.ResponseWriter, request *http.Request) {
	postID := strings.TrimSpace(request.PathValue("post"))
	key, ok := requireIdempotency(writer, request)
	if !ok {
		return
	}
	var input shareInput
	if !validUUID(postID) || !decodeJSON(writer, request, 4*1024, &input) {
		if !validUUID(postID) {
			writeError(writer, http.StatusNotFound, "post_not_found", "Publication introuvable.")
		}
		return
	}
	input.Type, input.Destination = strings.TrimSpace(input.Type), strings.TrimSpace(input.Destination)
	if !allowed(input.Type, "share", "copy", "repost") || len(input.Destination) > 80 {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Partage invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, reused, err := handler.repository.RecordShare(request.Context(), ShareCommand{PostID: postID, AccountID: principal.ID, Type: input.Type, Destination: input.Destination, IdempotencyKey: key})
	if handler.writeError(writer, request, "record social share", err) {
		return
	}
	status := http.StatusCreated
	if reused {
		status = http.StatusOK
	}
	writeJSON(writer, status, envelope{Success: true, Data: result, Meta: map[string]any{"api_version": "v3", "reused": reused, "counts": map[string]int64{"shares": result.Count}}})
}

func (handler *Handler) media(writer http.ResponseWriter, request *http.Request) {
	handler.serveMedia(writer, request, strings.TrimSpace(request.PathValue("media")), false)
}

func (handler *Handler) storyMedia(writer http.ResponseWriter, request *http.Request) {
	handler.serveMedia(writer, request, strings.TrimSpace(request.PathValue("story")), true)
}

func (handler *Handler) serveMedia(writer http.ResponseWriter, request *http.Request, identifier string, story bool) {
	if !validUUID(identifier) {
		http.NotFound(writer, request)
		return
	}
	var file MediaFile
	var err error
	if story {
		file, err = handler.repository.ResolveStoryMedia(request.Context(), identifier, principalID(request))
	} else {
		file, err = handler.repository.ResolveMedia(request.Context(), identifier, principalID(request))
	}
	if errors.Is(err, ErrMediaNotFound) {
		http.NotFound(writer, request)
		return
	}
	if err != nil {
		handler.logger.Error("serve social media", "error", err, "path", request.URL.Path)
		http.Error(writer, "Media temporarily unavailable.", http.StatusInternalServerError)
		return
	}
	handle, err := os.Open(file.Path)
	if err != nil {
		http.NotFound(writer, request)
		return
	}
	defer handle.Close()
	stat, err := handle.Stat()
	if err != nil || !stat.Mode().IsRegular() {
		http.NotFound(writer, request)
		return
	}
	writer.Header().Set("Content-Type", file.MIMEType)
	writer.Header().Set("Content-Disposition", "inline")
	writer.Header().Set("X-Content-Type-Options", "nosniff")
	if file.CachePublic {
		writer.Header().Set("Cache-Control", "public, max-age=300, immutable")
	} else {
		writer.Header().Set("Cache-Control", "private, max-age=60")
	}
	http.ServeContent(writer, request, stat.Name(), stat.ModTime(), handle)
}

func (handler *Handler) writeError(writer http.ResponseWriter, request *http.Request, operation string, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrPostNotFound):
		writeError(writer, http.StatusNotFound, "post_not_found", "Publication introuvable.")
	case errors.Is(err, ErrCommentNotFound):
		writeError(writer, http.StatusNotFound, "comment_not_found", "Commentaire introuvable.")
	case errors.Is(err, ErrBlocked):
		writeError(writer, http.StatusForbidden, "interaction_blocked", "Cette interaction n’est pas autorisée.")
	case errors.Is(err, ErrCommentsDisabled):
		writeError(writer, http.StatusForbidden, "comments_disabled", "Les commentaires sont désactivés pour cette publication.")
	case errors.Is(err, ErrInvalidParent):
		writeError(writer, http.StatusUnprocessableEntity, "invalid_parent", "La réponse doit viser un commentaire principal de cette publication.")
	case errors.Is(err, ErrInvalidCursor), errors.Is(err, ErrIdempotencyConflict):
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La requête ne peut pas être appliquée.")
	default:
		handler.logger.Error(operation, "error", err, "method", request.Method, "path", request.URL.Path)
		writeError(writer, http.StatusInternalServerError, "internal_error", "Une erreur inattendue est survenue.")
	}
	return true
}

func principalID(request *http.Request) string {
	principal, ok := identity.PrincipalFromContext(request.Context())
	if !ok {
		return ""
	}
	return principal.ID
}

func requireIdempotency(writer http.ResponseWriter, request *http.Request) (string, bool) {
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !validUUID(key) {
		writeError(writer, http.StatusUnprocessableEntity, "idempotency_key_required", "Une clé d’idempotence UUID est obligatoire.")
		return "", false
	}
	return key, true
}

func decodeJSON(writer http.ResponseWriter, request *http.Request, limit int64, destination any) bool {
	decoder := json.NewDecoder(io.LimitReader(request.Body, limit))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le contenu de la requête est invalide.")
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Un seul objet JSON est accepté.")
		return false
	}
	return true
}

func positiveInteger(value string) int {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || parsed < 1 {
		return 0
	}
	return parsed
}

func normalizeLanguage(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if index := strings.IndexAny(value, "-_"); index > 0 {
		value = value[:index]
	}
	if len(value) < 2 || len(value) > 12 {
		return "fr"
	}
	return value
}

func allowed(value string, values ...string) bool {
	for _, candidate := range values {
		if value == candidate {
			return true
		}
	}
	return false
}

func validUUID(value string) bool {
	_, err := uuid.Parse(value)
	return err == nil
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
