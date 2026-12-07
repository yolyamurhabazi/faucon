package forums

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"lms.local/platform/internal/identity"
)

var identifierPattern = regexp.MustCompile(`^(?:[0-9a-fA-F-]{36}|[A-Za-z0-9][A-Za-z0-9_-]{0,159})$`)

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

type createTopicInput struct {
	ForumID     string `json:"forum_public_id"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

type createPostInput struct {
	Body     string `json:"body"`
	ParentID string `json:"parent_public_id"`
}

func NewHandler(repository Repository, auth *identity.Middleware, logger *slog.Logger) *Handler {
	return &Handler{repository: repository, auth: auth, logger: logger}
}

func (handler *Handler) RegisterRoutes(mux *http.ServeMux) {
	public := func(next http.HandlerFunc) http.Handler { return next }
	mutation := func(next http.HandlerFunc) http.Handler { return next }
	if handler.auth != nil {
		public = func(next http.HandlerFunc) http.Handler { return handler.auth.OptionalSession(next) }
		mutation = func(next http.HandlerFunc) http.Handler {
			return handler.auth.RequireMutation(identity.RequireVerified(next))
		}
	}
	mux.Handle("GET /api/v3/forums", public(handler.home))
	mux.Handle("GET /api/v3/forums/search", public(handler.search))
	mux.Handle("GET /api/v3/forums/{forum}/topics", public(handler.topics))
	mux.Handle("GET /api/v3/forums/{forum}/topics/{topic}/posts", public(handler.show))
	mux.Handle("POST /api/v3/forums/topics", mutation(handler.createTopic))
	mux.Handle("POST /api/v3/forums/{forum}/topics/{topic}/posts", mutation(handler.createPost))
	mux.Handle("POST /api/v3/forums/topics/{topic}/like", mutation(handler.likeTopic))
	mux.Handle("POST /api/v3/forums/topics/{topic}/bookmark", mutation(handler.bookmarkTopic))
	mux.Handle("POST /api/v3/forums/posts/{post}/like", mutation(handler.likePost))
}

func (handler *Handler) home(writer http.ResponseWriter, request *http.Request) {
	home, err := handler.repository.Home(request.Context(), requestLocale(request), principalID(request))
	if handler.writeError(writer, request, "load forums", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: home, Meta: map[string]any{"api_version": "v3", "authenticated": principalID(request) != ""}})
}

func (handler *Handler) search(writer http.ResponseWriter, request *http.Request) {
	handler.listTopics(writer, request, "")
}

func (handler *Handler) topics(writer http.ResponseWriter, request *http.Request) {
	forum := strings.TrimSpace(request.PathValue("forum"))
	if !validIdentifier(forum) {
		writeError(writer, http.StatusNotFound, "forum_not_found", "Forum introuvable.")
		return
	}
	handler.listTopics(writer, request, forum)
}

func (handler *Handler) listTopics(writer http.ResponseWriter, request *http.Request, forum string) {
	values := request.URL.Query()
	page, err := handler.repository.ListTopics(request.Context(), TopicQuery{
		Search: strings.TrimSpace(values.Get("search")), Forum: forum, Sort: strings.TrimSpace(values.Get("sort")),
		Locale: requestLocale(request), ViewerID: principalID(request), Page: positiveInteger(values.Get("page")), PerPage: positiveInteger(values.Get("per_page")),
	})
	if handler.writeError(writer, request, "list forum topics", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: page.Items, Meta: map[string]any{"api_version": "v3", "pagination": page.Page, "authenticated": principalID(request) != ""}})
}

func (handler *Handler) show(writer http.ResponseWriter, request *http.Request) {
	forum, topic := strings.TrimSpace(request.PathValue("forum")), strings.TrimSpace(request.PathValue("topic"))
	if !validIdentifier(forum) || !validIdentifier(topic) {
		writeError(writer, http.StatusNotFound, "topic_not_found", "Discussion introuvable.")
		return
	}
	values := request.URL.Query()
	detail, err := handler.repository.FindTopic(request.Context(), forum, topic, requestLocale(request), principalID(request), positiveInteger(values.Get("page")), positiveInteger(values.Get("per_page")))
	if handler.writeError(writer, request, "load forum topic", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: detail, Meta: map[string]any{"api_version": "v3", "authenticated": principalID(request) != ""}})
}

func (handler *Handler) createTopic(writer http.ResponseWriter, request *http.Request) {
	key, ok := requireIdempotency(writer, request)
	if !ok {
		return
	}
	var input createTopicInput
	if !decodeJSON(writer, request, 16*1024, &input) {
		return
	}
	input.ForumID, input.Title, input.Description = strings.TrimSpace(input.ForumID), strings.TrimSpace(input.Title), strings.TrimSpace(input.Description)
	if !validIdentifier(input.ForumID) || len([]rune(input.Title)) < 3 || len([]rune(input.Title)) > 180 || len([]rune(input.Description)) < 3 || len([]rune(input.Description)) > 10000 {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le forum, le titre ou la description est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	topic, reused, err := handler.repository.CreateTopic(request.Context(), CreateTopicCommand{ForumID: input.ForumID, CreatorID: principal.ID, Title: input.Title, Description: input.Description, IdempotencyKey: key})
	if handler.writeError(writer, request, "create forum topic", err) {
		return
	}
	status := http.StatusCreated
	if reused {
		status = http.StatusOK
	}
	writeJSON(writer, status, envelope{Success: true, Data: map[string]any{"topic": topic, "reused": reused}, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) createPost(writer http.ResponseWriter, request *http.Request) {
	forum, topic := strings.TrimSpace(request.PathValue("forum")), strings.TrimSpace(request.PathValue("topic"))
	key, ok := requireIdempotency(writer, request)
	if !ok {
		return
	}
	var input createPostInput
	if !decodeJSON(writer, request, 12*1024, &input) {
		return
	}
	input.Body, input.ParentID = strings.TrimSpace(input.Body), strings.TrimSpace(input.ParentID)
	if !validIdentifier(forum) || !validIdentifier(topic) || len([]rune(input.Body)) < 3 || len([]rune(input.Body)) > 5000 || (input.ParentID != "" && !validUUID(input.ParentID)) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La réponse est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	post, count, reused, err := handler.repository.AddPost(request.Context(), AddPostCommand{ForumID: forum, TopicID: topic, AuthorID: principal.ID, ParentID: input.ParentID, Body: input.Body, IdempotencyKey: key})
	if handler.writeError(writer, request, "create forum post", err) {
		return
	}
	status := http.StatusCreated
	if reused {
		status = http.StatusOK
	}
	writeJSON(writer, status, envelope{Success: true, Data: map[string]any{"post": post, "reused": reused}, Meta: map[string]any{"api_version": "v3", "counts": map[string]int{"posts": count}}})
}

func (handler *Handler) likeTopic(writer http.ResponseWriter, request *http.Request) {
	handler.toggle(writer, request, "topic", "like")
}

func (handler *Handler) bookmarkTopic(writer http.ResponseWriter, request *http.Request) {
	handler.toggle(writer, request, "topic", "bookmark")
}

func (handler *Handler) likePost(writer http.ResponseWriter, request *http.Request) {
	handler.toggle(writer, request, "post", "like")
}

func (handler *Handler) toggle(writer http.ResponseWriter, request *http.Request, kind, action string) {
	identifier := strings.TrimSpace(request.PathValue(kind))
	if !validUUID(identifier) {
		writeError(writer, http.StatusNotFound, kind+"_not_found", "Ressource introuvable.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	var result ActionResult
	var err error
	switch {
	case kind == "topic" && action == "like":
		result, err = handler.repository.ToggleTopicLike(request.Context(), identifier, principal.ID)
	case kind == "topic" && action == "bookmark":
		result, err = handler.repository.ToggleTopicBookmark(request.Context(), identifier, principal.ID)
	default:
		result, err = handler.repository.TogglePostLike(request.Context(), identifier, principal.ID)
	}
	if handler.writeError(writer, request, "change forum interaction", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]any{"api_version": "v3", "counts": map[string]int64{"likes": result.Count}}})
}

func (handler *Handler) writeError(writer http.ResponseWriter, request *http.Request, operation string, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrForumNotFound):
		writeError(writer, http.StatusNotFound, "forum_not_found", "Forum introuvable.")
	case errors.Is(err, ErrTopicNotFound):
		writeError(writer, http.StatusNotFound, "topic_not_found", "Discussion introuvable.")
	case errors.Is(err, ErrPostNotFound):
		writeError(writer, http.StatusNotFound, "post_not_found", "Réponse introuvable.")
	case errors.Is(err, ErrForumClosed), errors.Is(err, ErrTopicClosed):
		writeError(writer, http.StatusConflict, "discussion_closed", "Cette discussion est fermée.")
	case errors.Is(err, ErrBlocked):
		writeError(writer, http.StatusForbidden, "interaction_blocked", "Cette interaction n’est pas autorisée.")
	case errors.Is(err, ErrInvalidParent), errors.Is(err, ErrIdempotencyConflict):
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

func requestLocale(request *http.Request) string {
	value := strings.TrimSpace(request.URL.Query().Get("locale"))
	if value == "" {
		value = request.Header.Get("Accept-Language")
	}
	return normalizeLocale(value)
}

func positiveInteger(value string) int {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || parsed < 1 {
		return 0
	}
	return parsed
}

func validIdentifier(value string) bool { return identifierPattern.MatchString(value) }
func validUUID(value string) bool       { _, err := uuid.Parse(value); return err == nil }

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

func writeError(writer http.ResponseWriter, status int, code, message string) {
	writeJSON(writer, status, envelope{Success: false, Error: map[string]string{"code": code, "message": message}, Meta: map[string]string{"api_version": "v3"}})
}

func writeJSON(writer http.ResponseWriter, status int, payload envelope) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.Header().Set("Cache-Control", "private, no-store")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}
