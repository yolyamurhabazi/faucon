package startupworkspace

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"time"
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
	read := handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission(readPermission, http.HandlerFunc(handler.workspace))))
	mutate := func(next http.HandlerFunc) http.Handler {
		return handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission(managePermission, next)))
	}
	mux.Handle("GET /api/v3/me/startups", read)
	mux.Handle("POST /api/v3/me/startups", mutate(handler.create))
	mux.Handle("POST /api/v3/me/startups/{startup}/invitations", mutate(handler.invite))
	mux.Handle("POST /api/v3/me/startups/{startup}/invitation-response", mutate(handler.respond))
	mux.Handle("POST /api/v3/me/startups/{startup}/milestones", mutate(handler.milestone))
	incubate := func(next http.HandlerFunc) http.Handler {
		return handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission(incubationPermission, next)))
	}
	mux.Handle("POST /api/v3/me/startups/programs", incubate(handler.createProgram))
	mux.Handle("POST /api/v3/me/startups/programs/{program}/applications", incubate(handler.applyProgram))
	mux.Handle("POST /api/v3/me/startups/programs/{program}/applications/{application}/decision", incubate(handler.reviewApplication))
	mux.Handle("POST /api/v3/me/startups/{startup}/mentorship-sessions", incubate(handler.createMentorship))
	mux.Handle("POST /api/v3/me/startups/mentorship-sessions/{session}/status", incubate(handler.updateMentorshipStatus))
}

func (handler *Handler) workspace(writer http.ResponseWriter, request *http.Request) {
	principal, _ := identity.PrincipalFromContext(request.Context())
	workspace, err := handler.repository.Load(request.Context(), principal.ID)
	if err != nil {
		handler.internalError(writer, request, "load startup workspace", err)
		return
	}
	workspace.CanCreatePrograms = principal.HasPermission(incubationPermission) && hasRole(principal, "organization", "teacher")
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: workspace, Meta: map[string]string{"api_version": "v3"}})
}

type createInput struct {
	Name    string `json:"name"`
	Tagline string `json:"tagline"`
	Pitch   string `json:"pitch"`
	Sector  string `json:"sector"`
	Stage   string `json:"stage"`
	Country string `json:"country"`
	Website string `json:"website"`
	Logo    string `json:"logo"`
	Cover   string `json:"cover_image"`
}

func (handler *Handler) create(writer http.ResponseWriter, request *http.Request) {
	key, ok := mutationKey(writer, request)
	if !ok {
		return
	}
	var input createInput
	if !decodeStrict(writer, request, 32*1024, &input) {
		return
	}
	input.Name, input.Tagline, input.Pitch, input.Sector = strings.TrimSpace(input.Name), strings.TrimSpace(input.Tagline), strings.TrimSpace(input.Pitch), strings.TrimSpace(input.Sector)
	input.Stage, input.Country = strings.TrimSpace(input.Stage), strings.ToUpper(strings.TrimSpace(input.Country))
	input.Website, input.Logo, input.Cover = strings.TrimSpace(input.Website), strings.TrimSpace(input.Logo), strings.TrimSpace(input.Cover)
	if !validCreate(input) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Startup fields are invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Create(request.Context(), CreateCommand{ActorID: principal.ID, IdempotencyKey: key, Name: input.Name, Tagline: input.Tagline, Pitch: input.Pitch, Sector: input.Sector, Stage: input.Stage, Country: input.Country, Website: input.Website, Logo: input.Logo, Cover: input.Cover})
	if handler.writeMutationError(writer, request, err) {
		return
	}
	writeJSON(writer, mutationStatus(result), envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

type inviteInput struct {
	Email string `json:"email"`
	Role  string `json:"role"`
	Title string `json:"title"`
}

func (handler *Handler) invite(writer http.ResponseWriter, request *http.Request) {
	key, startupID, ok := mutationIdentity(writer, request)
	if !ok {
		return
	}
	var input inviteInput
	if !decodeStrict(writer, request, 8*1024, &input) {
		return
	}
	input.Email, input.Role, input.Title = strings.ToLower(strings.TrimSpace(input.Email)), strings.TrimSpace(input.Role), strings.TrimSpace(input.Title)
	if !validEmail(input.Email) || !oneOf(input.Role, "admin", "editor", "recruiter", "finance", "member") || utf8.RuneCountInString(input.Title) > 120 {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Invitation fields are invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Invite(request.Context(), InviteCommand{ActorID: principal.ID, IdempotencyKey: key, StartupID: startupID, Email: input.Email, Role: input.Role, Title: input.Title})
	if handler.writeMutationError(writer, request, err) {
		return
	}
	writeJSON(writer, mutationStatus(result), envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

type responseInput struct {
	Action string `json:"action"`
}

func (handler *Handler) respond(writer http.ResponseWriter, request *http.Request) {
	key, startupID, ok := mutationIdentity(writer, request)
	if !ok {
		return
	}
	var input responseInput
	if !decodeStrict(writer, request, 4*1024, &input) {
		return
	}
	input.Action = strings.TrimSpace(input.Action)
	if !oneOf(input.Action, "accept", "decline") {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Invitation response is invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Respond(request.Context(), InvitationResponseCommand{ActorID: principal.ID, IdempotencyKey: key, StartupID: startupID, Action: input.Action})
	if handler.writeMutationError(writer, request, err) {
		return
	}
	writeJSON(writer, mutationStatus(result), envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

type milestoneInput struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	TargetDate  string `json:"target_date"`
	Status      string `json:"status"`
}

func (handler *Handler) milestone(writer http.ResponseWriter, request *http.Request) {
	key, startupID, ok := mutationIdentity(writer, request)
	if !ok {
		return
	}
	var input milestoneInput
	if !decodeStrict(writer, request, 12*1024, &input) {
		return
	}
	input.Title, input.Description, input.TargetDate, input.Status = strings.TrimSpace(input.Title), strings.TrimSpace(input.Description), strings.TrimSpace(input.TargetDate), strings.TrimSpace(input.Status)
	if !runeBetween(input.Title, 1, 160) || !runeBetween(input.Description, 0, 5000) || !validDate(input.TargetDate) || !oneOf(input.Status, "planned", "in_progress", "completed", "blocked") {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Milestone fields are invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.CreateMilestone(request.Context(), MilestoneCommand{ActorID: principal.ID, IdempotencyKey: key, StartupID: startupID, Title: input.Title, Description: input.Description, TargetDate: input.TargetDate, Status: input.Status})
	if handler.writeMutationError(writer, request, err) {
		return
	}
	writeJSON(writer, mutationStatus(result), envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

type programInput struct {
	Title               string `json:"title"`
	Description         string `json:"description"`
	ApplicationsOpenAt  string `json:"applications_open_at"`
	ApplicationsCloseAt string `json:"applications_close_at"`
	StartsAt            string `json:"starts_at"`
	EndsAt              string `json:"ends_at"`
	Capacity            int    `json:"capacity"`
}

func (handler *Handler) createProgram(writer http.ResponseWriter, request *http.Request) {
	key, ok := mutationKey(writer, request)
	if !ok {
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	if !hasRole(principal, "organization", "teacher") {
		writeError(writer, http.StatusForbidden, "forbidden", "Only organizations and instructors can create incubation programs.")
		return
	}
	var input programInput
	if !decodeStrict(writer, request, 24*1024, &input) {
		return
	}
	input.Title, input.Description = strings.TrimSpace(input.Title), strings.TrimSpace(input.Description)
	input.ApplicationsOpenAt, input.ApplicationsCloseAt, input.StartsAt, input.EndsAt = strings.TrimSpace(input.ApplicationsOpenAt), strings.TrimSpace(input.ApplicationsCloseAt), strings.TrimSpace(input.StartsAt), strings.TrimSpace(input.EndsAt)
	if !runeBetween(input.Title, 1, 160) || !runeBetween(input.Description, 0, 20000) || input.Capacity < 0 || input.Capacity > 10000 || !orderedDates(input.ApplicationsOpenAt, input.ApplicationsCloseAt) || !orderedDates(input.StartsAt, input.EndsAt) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Incubation program fields are invalid.")
		return
	}
	result, err := handler.repository.CreateProgram(request.Context(), ProgramCreateCommand{ActorID: principal.ID, IdempotencyKey: key, Title: input.Title, Description: input.Description, ApplicationsOpenAt: input.ApplicationsOpenAt, ApplicationsCloseAt: input.ApplicationsCloseAt, StartsAt: input.StartsAt, EndsAt: input.EndsAt, Capacity: input.Capacity})
	if handler.writeMutationError(writer, request, err) {
		return
	}
	writeJSON(writer, mutationStatus(result), envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

type applicationInput struct {
	StartupID  string `json:"startup_id"`
	Motivation string `json:"motivation"`
}

func (handler *Handler) applyProgram(writer http.ResponseWriter, request *http.Request) {
	key, ok := mutationKey(writer, request)
	if !ok {
		return
	}
	programID := strings.TrimSpace(request.PathValue("program"))
	if _, err := uuid.Parse(programID); err != nil {
		writeError(writer, http.StatusNotFound, "program_not_found", "Incubation program not found.")
		return
	}
	var input applicationInput
	if !decodeStrict(writer, request, 16*1024, &input) {
		return
	}
	input.StartupID, input.Motivation = strings.TrimSpace(input.StartupID), strings.TrimSpace(input.Motivation)
	if _, err := uuid.Parse(input.StartupID); err != nil || !runeBetween(input.Motivation, 1, 10000) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Incubation application fields are invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.ApplyToProgram(request.Context(), ProgramApplyCommand{ActorID: principal.ID, IdempotencyKey: key, ProgramID: programID, StartupID: input.StartupID, Motivation: input.Motivation})
	if handler.writeMutationError(writer, request, err) {
		return
	}
	writeJSON(writer, mutationStatus(result), envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

type applicationDecisionInput struct {
	Status string `json:"status"`
}

func (handler *Handler) reviewApplication(writer http.ResponseWriter, request *http.Request) {
	key, ok := mutationKey(writer, request)
	if !ok {
		return
	}
	programID, applicationID := strings.TrimSpace(request.PathValue("program")), strings.TrimSpace(request.PathValue("application"))
	if _, err := uuid.Parse(programID); err != nil {
		writeError(writer, http.StatusNotFound, "program_not_found", "Incubation program not found.")
		return
	}
	if _, err := uuid.Parse(applicationID); err != nil {
		writeError(writer, http.StatusNotFound, "application_not_found", "Incubation application not found.")
		return
	}
	var input applicationDecisionInput
	if !decodeStrict(writer, request, 4*1024, &input) {
		return
	}
	input.Status = strings.TrimSpace(input.Status)
	if !oneOf(input.Status, "shortlisted", "accepted", "rejected") {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Incubation decision is invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.ReviewApplication(request.Context(), ProgramDecisionCommand{ActorID: principal.ID, IdempotencyKey: key, ProgramID: programID, ApplicationID: applicationID, Status: input.Status})
	if handler.writeMutationError(writer, request, err) {
		return
	}
	writeJSON(writer, mutationStatus(result), envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

type mentorshipInput struct {
	ProgramID       string `json:"program_id"`
	MentorEmail     string `json:"mentor_email"`
	ScheduledAt     string `json:"scheduled_at"`
	DurationMinutes int    `json:"duration_minutes"`
	MeetingLink     string `json:"meeting_link"`
	Agenda          string `json:"agenda"`
}

func (handler *Handler) createMentorship(writer http.ResponseWriter, request *http.Request) {
	key, startupID, ok := mutationIdentity(writer, request)
	if !ok {
		return
	}
	var input mentorshipInput
	if !decodeStrict(writer, request, 16*1024, &input) {
		return
	}
	input.ProgramID, input.MentorEmail = strings.TrimSpace(input.ProgramID), strings.ToLower(strings.TrimSpace(input.MentorEmail))
	input.ScheduledAt, input.MeetingLink, input.Agenda = strings.TrimSpace(input.ScheduledAt), strings.TrimSpace(input.MeetingLink), strings.TrimSpace(input.Agenda)
	if input.ProgramID != "" {
		if _, err := uuid.Parse(input.ProgramID); err != nil {
			writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Mentorship program is invalid.")
			return
		}
	}
	scheduledAt, dateErr := time.Parse(time.RFC3339, input.ScheduledAt)
	if !validEmail(input.MentorEmail) || dateErr != nil || scheduledAt.Before(time.Now().Add(-5*time.Minute)) || input.DurationMinutes < 15 || input.DurationMinutes > 480 || !safeHTTP(input.MeetingLink, 1000) || !runeBetween(input.Agenda, 0, 5000) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Mentorship session fields are invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.CreateMentorship(request.Context(), MentorshipCreateCommand{ActorID: principal.ID, IdempotencyKey: key, StartupID: startupID, ProgramID: input.ProgramID, MentorEmail: input.MentorEmail, ScheduledAt: scheduledAt.UTC().Format(time.RFC3339Nano), DurationMinutes: input.DurationMinutes, MeetingLink: input.MeetingLink, Agenda: input.Agenda})
	if handler.writeMutationError(writer, request, err) {
		return
	}
	writeJSON(writer, mutationStatus(result), envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

type mentorshipStatusInput struct {
	Status string `json:"status"`
	Notes  string `json:"notes"`
}

func (handler *Handler) updateMentorshipStatus(writer http.ResponseWriter, request *http.Request) {
	key, ok := mutationKey(writer, request)
	if !ok {
		return
	}
	sessionID := strings.TrimSpace(request.PathValue("session"))
	if _, err := uuid.Parse(sessionID); err != nil {
		writeError(writer, http.StatusNotFound, "mentorship_not_found", "Mentorship session not found.")
		return
	}
	var input mentorshipStatusInput
	if !decodeStrict(writer, request, 24*1024, &input) {
		return
	}
	input.Status, input.Notes = strings.TrimSpace(input.Status), strings.TrimSpace(input.Notes)
	if !oneOf(input.Status, "completed", "canceled") || !runeBetween(input.Notes, 0, 20000) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Mentorship status is invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.UpdateMentorshipStatus(request.Context(), MentorshipStatusCommand{ActorID: principal.ID, IdempotencyKey: key, SessionID: sessionID, Status: input.Status, Notes: input.Notes})
	if handler.writeMutationError(writer, request, err) {
		return
	}
	writeJSON(writer, mutationStatus(result), envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func validCreate(input createInput) bool {
	return runeBetween(input.Name, 1, 160) && runeBetween(input.Tagline, 0, 255) && runeBetween(input.Pitch, 0, 20000) && runeBetween(input.Sector, 0, 120) && oneOf(input.Stage, "idea", "prototype", "mvp", "early", "growth", "scale") && (input.Country == "" || (len(input.Country) == 2 && input.Country == strings.ToUpper(input.Country))) && safeHTTP(input.Website, 255) && safeAsset(input.Logo) && safeAsset(input.Cover)
}
func safeHTTP(value string, max int) bool {
	if value == "" {
		return true
	}
	if len(value) > max {
		return false
	}
	parsed, err := url.ParseRequestURI(value)
	return err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Hostname() != "" && parsed.User == nil
}
func safeAsset(value string) bool {
	if value == "" {
		return true
	}
	if strings.HasPrefix(value, "/") && !strings.Contains(value, "..") && !strings.ContainsAny(value, "\\\r\n\x00") {
		return len(value) <= 500
	}
	return safeHTTP(value, 500)
}
func validEmail(value string) bool {
	if len(value) > 254 || strings.ContainsAny(value, "\r\n") {
		return false
	}
	parsed, err := mail.ParseAddress(value)
	return err == nil && parsed.Address == value
}
func validDate(value string) bool {
	if value == "" {
		return true
	}
	_, err := time.Parse("2006-01-02", value)
	return err == nil
}
func orderedDates(start, end string) bool {
	if !validDate(start) || !validDate(end) {
		return false
	}
	if start == "" || end == "" {
		return true
	}
	first, _ := time.Parse("2006-01-02", start)
	last, _ := time.Parse("2006-01-02", end)
	return !last.Before(first)
}
func hasRole(principal identity.Principal, roles ...string) bool {
	for _, role := range principal.Roles {
		if oneOf(role, roles...) {
			return true
		}
	}
	return false
}
func runeBetween(value string, min, max int) bool {
	size := utf8.RuneCountInString(value)
	return size >= min && size <= max
}
func oneOf(value string, values ...string) bool {
	for _, candidate := range values {
		if value == candidate {
			return true
		}
	}
	return false
}
func mutationKey(writer http.ResponseWriter, request *http.Request) (string, bool) {
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if _, err := uuid.Parse(key); err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "idempotency_key_required", "A UUID idempotency key is required.")
		return "", false
	}
	return key, true
}
func mutationIdentity(writer http.ResponseWriter, request *http.Request) (string, string, bool) {
	key, ok := mutationKey(writer, request)
	if !ok {
		return "", "", false
	}
	startupID := strings.TrimSpace(request.PathValue("startup"))
	if _, err := uuid.Parse(startupID); err != nil {
		writeError(writer, http.StatusNotFound, "startup_not_found", "Startup not found.")
		return "", "", false
	}
	return key, startupID, true
}
func decodeStrict(writer http.ResponseWriter, request *http.Request, limit int64, destination any) bool {
	decoder := json.NewDecoder(io.LimitReader(request.Body, limit))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The request payload is invalid.")
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The request payload must contain one JSON object.")
		return false
	}
	return true
}
func mutationStatus(result MutationResult) int {
	if result.Reused {
		return http.StatusOK
	}
	return http.StatusCreated
}
func (handler *Handler) writeMutationError(writer http.ResponseWriter, request *http.Request, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrMemberNotFound):
		writeError(writer, http.StatusNotFound, "startup_not_found", "Startup or member not found.")
	case errors.Is(err, ErrMentorNotFound):
		writeError(writer, http.StatusNotFound, "mentor_not_found", "Mentor account not found.")
	case errors.Is(err, ErrForbidden):
		writeError(writer, http.StatusForbidden, "forbidden", "This startup action is not allowed.")
	case errors.Is(err, ErrMemberAlreadyActive):
		writeError(writer, http.StatusConflict, "member_already_active", "This account is already an active member.")
	case errors.Is(err, ErrIdempotencyConflict):
		writeError(writer, http.StatusConflict, "idempotency_conflict", "This idempotency key was already used for another action.")
	default:
		handler.internalError(writer, request, "mutate startup workspace", err)
	}
	return true
}
func (handler *Handler) internalError(writer http.ResponseWriter, request *http.Request, operation string, err error) {
	handler.logger.Error(operation, "error", err, "method", request.Method, "path", request.URL.Path)
	writeError(writer, http.StatusInternalServerError, "internal_error", "An unexpected error occurred.")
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
