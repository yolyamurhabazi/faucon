package contact

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/mail"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"lms.local/platform/internal/identity"
)

var phonePattern = regexp.MustCompile(`^[0-9+(). -]{5,40}$`)

type Handler struct {
	repository Repository
	admin      AdminRepository
	limiter    RateLimiter
	auth       *identity.Middleware
	logger     *slog.Logger
	pepper     []byte
	webOrigin  string
	now        func() time.Time
}

type envelope struct {
	Success bool `json:"success"`
	Data    any  `json:"data,omitempty"`
	Error   any  `json:"error,omitempty"`
	Meta    any  `json:"meta,omitempty"`
}

type submissionInput struct {
	Submission
	FormToken string `json:"form_token"`
	Website   string `json:"website"`
}

func NewHandler(repository Repository, limiter RateLimiter, auth *identity.Middleware, logger *slog.Logger, pepper, publicWebURL string) (*Handler, error) {
	if repository == nil || limiter == nil || auth == nil || len(strings.TrimSpace(pepper)) < 16 {
		return nil, errors.New("contact repository, limiter, authentication middleware and pepper are required")
	}
	parsed, err := url.Parse(publicWebURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return nil, errors.New("contact public Web URL must contain a valid origin")
	}
	return &Handler{repository: repository, limiter: limiter, auth: auth, logger: logger, pepper: []byte(pepper), webOrigin: parsed.Scheme + "://" + parsed.Host, now: time.Now}, nil
}

func (handler *Handler) EnableAdministration(repository AdminRepository) *Handler {
	handler.admin = repository
	return handler
}

func (handler *Handler) RegisterRoutes(mux *http.ServeMux) {
	settings := http.Handler(http.HandlerFunc(handler.settings))
	submit := http.Handler(http.HandlerFunc(handler.submit))
	if handler.auth != nil {
		settings = handler.auth.OptionalSession(settings)
		submit = handler.auth.OptionalSession(submit)
	}
	mux.Handle("GET /api/v3/contact", settings)
	mux.Handle("POST /api/v3/contact", submit)
	if handler.admin != nil {
		mux.Handle("GET /api/v3/admin/contact-messages", handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission("admin_contacts_lists", http.HandlerFunc(handler.adminList)))))
		mux.Handle("GET /api/v3/admin/contact-messages/{identifier}", handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission("admin_contacts_lists", http.HandlerFunc(handler.adminShow)))))
		mux.Handle("POST /api/v3/admin/contact-messages/{identifier}/reply", handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission("admin_contacts_reply", http.HandlerFunc(handler.adminReply)))))
		mux.Handle("DELETE /api/v3/admin/contact-messages/{identifier}", handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission("admin_contacts_delete", http.HandlerFunc(handler.adminDelete)))))
	}
}

func (handler *Handler) adminList(writer http.ResponseWriter, request *http.Request) {
	values := request.URL.Query()
	page, _ := strconv.Atoi(values.Get("page"))
	perPage, _ := strconv.Atoi(values.Get("per_page"))
	query := AdminQuery{Search: strings.TrimSpace(values.Get("search")), Status: strings.TrimSpace(values.Get("status")), Page: page, PerPage: perPage}
	if utf8.RuneCountInString(query.Search) > 200 || !oneOf(query.Status, "", "pending", "replied", "closed", "spam") || page < 0 || perPage < 0 || perPage > 100 {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Contact message filters are invalid.")
		return
	}
	result, err := handler.admin.ListAdmin(request.Context(), query)
	if err != nil {
		handler.internalError(writer, request, "list contact messages", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result.Items, Meta: map[string]any{"api_version": "v3", "pagination": result.Page}}, "private, no-store")
}

func (handler *Handler) adminShow(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	if uuid.Validate(identifier) != nil {
		writeError(writer, http.StatusNotFound, "not_found", "Contact message not found.")
		return
	}
	item, err := handler.admin.FindAdmin(request.Context(), identifier)
	if errors.Is(err, ErrNotFound) {
		writeError(writer, http.StatusNotFound, "not_found", "Contact message not found.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "show contact message", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: item, Meta: map[string]string{"api_version": "v3"}}, "private, no-store")
}

func (handler *Handler) adminReply(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	requestID := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if uuid.Validate(identifier) != nil || uuid.Validate(requestID) != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The reply request is invalid.")
		return
	}
	request.Body = http.MaxBytesReader(writer, request.Body, 16<<10)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	var input struct {
		Reply string `json:"reply"`
	}
	if err := decoder.Decode(&input); err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The reply request is invalid.")
		return
	}
	input.Reply = strings.TrimSpace(input.Reply)
	if count := utf8.RuneCountInString(input.Reply); count < 2 || count > 10000 || unsafeControls(input.Reply) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The reply must contain between 2 and 10,000 characters.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.admin.Reply(request.Context(), ReplyCommand{ActorID: principal.ID, MessageID: identifier, RequestID: requestID,
		RequestHash: replyHash(input.Reply), Reply: input.Reply, CorrelationID: correlationID(request), IPAddress: clientIP(request), UserAgent: request.UserAgent()})
	if errors.Is(err, ErrNotFound) {
		writeError(writer, http.StatusNotFound, "not_found", "Contact message not found.")
		return
	}
	if errors.Is(err, ErrInvalidState) {
		writeError(writer, http.StatusConflict, "invalid_state", "This message was already processed.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "reply to contact message", err)
		return
	}
	status := http.StatusAccepted
	if result.Reused {
		status = http.StatusOK
	}
	writeJSON(writer, status, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}}, "private, no-store")
}

func (handler *Handler) adminDelete(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	requestID := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if uuid.Validate(identifier) != nil || uuid.Validate(requestID) != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The deletion request is invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	reused, err := handler.admin.Delete(request.Context(), DeleteCommand{ActorID: principal.ID, MessageID: identifier, RequestID: requestID,
		CorrelationID: correlationID(request), IPAddress: clientIP(request), UserAgent: request.UserAgent()})
	if errors.Is(err, ErrNotFound) {
		writeError(writer, http.StatusNotFound, "not_found", "Contact message not found.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "delete contact message", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: map[string]any{"deleted": true, "reused": reused}, Meta: map[string]string{"api_version": "v3"}}, "private, no-store")
}

func (handler *Handler) settings(writer http.ResponseWriter, request *http.Request) {
	settings, err := handler.repository.Settings(request.Context())
	if err != nil {
		handler.internalError(writer, request, "load contact settings", err)
		return
	}
	issuedAt := handler.now().UTC().Truncate(time.Second)
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: map[string]any{
		"settings": settings, "form_token": handler.formToken(issuedAt), "form_token_expires_at": issuedAt.Add(30 * time.Minute),
	}, Meta: map[string]string{"api_version": "v3"}}, "no-store")
}

func (handler *Handler) submit(writer http.ResponseWriter, request *http.Request) {
	if request.Header.Get("Origin") != handler.webOrigin {
		writeError(writer, http.StatusForbidden, "origin_not_allowed", "Request origin is not allowed.")
		return
	}
	request.Body = http.MaxBytesReader(writer, request.Body, 32<<10)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	var input submissionInput
	if err := decoder.Decode(&input); err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The contact form is invalid.")
		return
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The contact form is invalid.")
		return
	}
	requestID := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if uuid.Validate(requestID) != nil || strings.TrimSpace(input.Website) != "" || !handler.validFormToken(input.FormToken) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The contact form is invalid or expired.")
		return
	}
	input.Submission = normalizeSubmission(input.Submission)
	fields := validateSubmission(input.Submission)
	if len(fields) > 0 {
		writeJSON(writer, http.StatusUnprocessableEntity, envelope{Success: false, Error: map[string]any{"code": "validation_failed", "message": "Please correct the highlighted fields.", "fields": fields}, Meta: map[string]string{"api_version": "v3"}}, "no-store")
		return
	}
	allowed, retry, err := handler.limiter.Allow(request.Context(), "contact:"+handler.contactRateKey(input.Email), 5, time.Hour)
	if err != nil {
		handler.internalError(writer, request, "rate limit contact submission", err)
		return
	}
	if !allowed {
		writer.Header().Set("Retry-After", strconv.Itoa(max(1, int(retry.Seconds()))))
		writeError(writer, http.StatusTooManyRequests, "rate_limited", "Too many messages were submitted. Please try again later.")
		return
	}
	accountID := ""
	if principal, ok := identity.PrincipalFromContext(request.Context()); ok {
		accountID = principal.ID
	}
	hash := submissionHash(input.Submission)
	receipt, err := handler.repository.Submit(request.Context(), accountID, requestID, hash, input.Submission)
	if errors.Is(err, ErrIdempotencyConflict) {
		writeError(writer, http.StatusConflict, "idempotency_conflict", "This request identifier was already used for another message.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "submit contact message", err)
		return
	}
	status := http.StatusCreated
	if receipt.Reused {
		status = http.StatusOK
	}
	writeJSON(writer, status, envelope{Success: true, Data: receipt, Meta: map[string]string{"api_version": "v3"}}, "no-store")
}

func normalizeSubmission(value Submission) Submission {
	value.Name = strings.TrimSpace(value.Name)
	value.Email = strings.ToLower(strings.TrimSpace(value.Email))
	value.Phone = strings.TrimSpace(value.Phone)
	value.Subject = strings.TrimSpace(value.Subject)
	value.Message = strings.TrimSpace(value.Message)
	return value
}

func validateSubmission(value Submission) map[string]string {
	fields := map[string]string{}
	if count := utf8.RuneCountInString(value.Name); count < 2 || count > 120 || unsafeControls(value.Name) {
		fields["name"] = "Enter a name between 2 and 120 characters."
	}
	parsed, err := mail.ParseAddress(value.Email)
	if err != nil || parsed.Address != value.Email || utf8.RuneCountInString(value.Email) > 254 || strings.ContainsAny(value.Email, "\r\n") {
		fields["email"] = "Enter a valid email address."
	}
	if !phonePattern.MatchString(value.Phone) {
		fields["phone"] = "Enter a valid phone number."
	}
	if count := utf8.RuneCountInString(value.Subject); count < 3 || count > 200 || unsafeControls(value.Subject) {
		fields["subject"] = "Enter a subject between 3 and 200 characters."
	}
	if count := utf8.RuneCountInString(value.Message); count < 10 || count > 10000 || unsafeControls(value.Message) {
		fields["message"] = "Enter a message between 10 and 10,000 characters."
	}
	return fields
}

func unsafeControls(value string) bool {
	for _, character := range value {
		if character < 32 && character != '\n' && character != '\r' && character != '\t' {
			return true
		}
	}
	return false
}

func submissionHash(value Submission) string {
	payload, _ := json.Marshal(value)
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:])
}

func replyHash(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func oneOf(value string, allowed ...string) bool {
	for _, candidate := range allowed {
		if value == candidate {
			return true
		}
	}
	return false
}

func correlationID(request *http.Request) string {
	value := strings.TrimSpace(request.Header.Get("X-Request-ID"))
	if len(value) > 200 {
		return ""
	}
	return value
}

func clientIP(request *http.Request) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(request.RemoteAddr))
	if err == nil && net.ParseIP(host) != nil {
		return host
	}
	if net.ParseIP(strings.TrimSpace(request.RemoteAddr)) != nil {
		return strings.TrimSpace(request.RemoteAddr)
	}
	return ""
}

func (handler *Handler) formToken(issuedAt time.Time) string {
	payload := fmt.Sprintf("%d:%s", issuedAt.Unix(), uuid.NewString())
	signature := hmac.New(sha256.New, handler.pepper)
	_, _ = signature.Write([]byte("contact-form:" + payload))
	return base64.RawURLEncoding.EncodeToString([]byte(payload)) + "." + hex.EncodeToString(signature.Sum(nil))
}

func (handler *Handler) validFormToken(token string) bool {
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return false
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	provided, signatureErr := hex.DecodeString(parts[1])
	if err != nil || signatureErr != nil {
		return false
	}
	payload := string(payloadBytes)
	values := strings.Split(payload, ":")
	if len(values) != 2 || uuid.Validate(values[1]) != nil {
		return false
	}
	seconds, err := strconv.ParseInt(values[0], 10, 64)
	if err != nil {
		return false
	}
	issuedAt := time.Unix(seconds, 0)
	age := handler.now().UTC().Sub(issuedAt)
	if age < -30*time.Second || age > 30*time.Minute {
		return false
	}
	expected := hmac.New(sha256.New, handler.pepper)
	_, _ = expected.Write([]byte("contact-form:" + payload))
	return hmac.Equal(provided, expected.Sum(nil))
}

func (handler *Handler) contactRateKey(email string) string {
	signature := hmac.New(sha256.New, handler.pepper)
	_, _ = signature.Write([]byte("contact-rate:" + strings.ToLower(strings.TrimSpace(email))))
	return hex.EncodeToString(signature.Sum(nil))
}

func (handler *Handler) internalError(writer http.ResponseWriter, request *http.Request, operation string, err error) {
	handler.logger.Error(operation, "error", err, "path", request.URL.Path)
	writeError(writer, http.StatusInternalServerError, "internal_error", "An unexpected error occurred.")
}

func writeError(writer http.ResponseWriter, status int, code, message string) {
	writeJSON(writer, status, envelope{Success: false, Error: map[string]string{"code": code, "message": message}, Meta: map[string]string{"api_version": "v3"}}, "no-store")
}

func writeJSON(writer http.ResponseWriter, status int, payload envelope, cache string) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.Header().Set("Cache-Control", cache)
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}
