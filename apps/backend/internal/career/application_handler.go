package career

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"lms.local/platform/internal/identity"
)

type submitApplicationInput struct {
	CoverLetter    string `json:"cover_letter"`
	ResumeLegacyID *int64 `json:"resume_legacy_id"`
}

type withdrawApplicationInput struct {
	Version int `json:"version"`
}

type updatePipelineInput struct {
	Status       string  `json:"status"`
	PrivateNotes *string `json:"private_notes"`
	Note         string  `json:"note"`
	Version      int     `json:"version"`
}

type scheduleInterviewInput struct {
	ScheduledAt   string `json:"scheduled_at"`
	Duration      int    `json:"duration_minutes"`
	Mode          string `json:"mode"`
	Location      string `json:"location"`
	MeetingURL    string `json:"meeting_url"`
	CandidateNote string `json:"candidate_note"`
	PrivateNote   string `json:"private_note"`
	Version       int    `json:"version"`
}

func (handler *Handler) applicationContext(writer http.ResponseWriter, request *http.Request) {
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.applications.GetApplicationContext(request.Context(), principal.ID, strings.TrimSpace(request.PathValue("identifier")), requestLocale(request))
	if handler.writeApplicationError(writer, request, "load job application context", err) {
		return
	}
	writePrivateJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) submitApplication(writer http.ResponseWriter, request *http.Request) {
	identifier, key := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !identifierPattern.MatchString(identifier) || !validUUID(key) {
		writePrivateError(writer, http.StatusUnprocessableEntity, "validation_failed", "The job and Idempotency-Key identifiers must be valid.")
		return
	}
	var input submitApplicationInput
	if !decodeApplicationJSON(writer, request, 16*1024, &input) {
		return
	}
	input.CoverLetter = strings.TrimSpace(input.CoverLetter)
	if len([]rune(input.CoverLetter)) > 10000 || (input.ResumeLegacyID != nil && *input.ResumeLegacyID < 1) {
		writePrivateError(writer, http.StatusUnprocessableEntity, "validation_failed", "The cover letter or resume selection is invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.applications.SubmitApplication(request.Context(), SubmitApplicationCommand{
		JobIdentifier: identifier, ApplicantID: principal.ID, SubmissionKey: key,
		CoverLetter: input.CoverLetter, ResumeLegacyID: input.ResumeLegacyID,
	}, requestLocale(request))
	if handler.writeApplicationError(writer, request, "submit job application", err) {
		return
	}
	status := http.StatusCreated
	if result.Reused {
		status = http.StatusOK
	}
	writePrivateJSON(writer, status, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) applicantApplications(writer http.ResponseWriter, request *http.Request) {
	principal, _ := identity.PrincipalFromContext(request.Context())
	page, err := handler.applications.ListApplicantApplications(request.Context(), principal.ID, applicationQuery(request))
	if handler.writeApplicationError(writer, request, "list applicant job applications", err) {
		return
	}
	writePrivateJSON(writer, http.StatusOK, envelope{Success: true, Data: page.Items, Meta: map[string]any{"api_version": "v3", "pagination": page.Page}})
}

func (handler *Handler) withdrawApplication(writer http.ResponseWriter, request *http.Request) {
	applicationID := strings.TrimSpace(request.PathValue("application"))
	if !validUUID(applicationID) {
		writePrivateError(writer, http.StatusNotFound, "application_not_found", "Job application not found.")
		return
	}
	var input withdrawApplicationInput
	if !decodeApplicationJSON(writer, request, 2048, &input) {
		return
	}
	if input.Version < 1 {
		writePrivateError(writer, http.StatusUnprocessableEntity, "validation_failed", "The application version is required.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	application, err := handler.applications.WithdrawApplication(request.Context(), principal.ID, applicationID, input.Version, requestLocale(request))
	if handler.writeApplicationError(writer, request, "withdraw job application", err) {
		return
	}
	writePrivateJSON(writer, http.StatusOK, envelope{Success: true, Data: application, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) recruiterApplications(writer http.ResponseWriter, request *http.Request) {
	principal, _ := identity.PrincipalFromContext(request.Context())
	page, err := handler.applications.ListRecruiterApplications(request.Context(), principal.ID, strings.TrimSpace(request.PathValue("identifier")), applicationQuery(request))
	if handler.writeApplicationError(writer, request, "list recruiter job applications", err) {
		return
	}
	writePrivateJSON(writer, http.StatusOK, envelope{Success: true, Data: page.Items, Meta: map[string]any{"api_version": "v3", "pagination": page.Page}})
}

func (handler *Handler) updatePipeline(writer http.ResponseWriter, request *http.Request) {
	jobID, applicationID := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.PathValue("application"))
	if !identifierPattern.MatchString(jobID) || !validUUID(applicationID) {
		writePrivateError(writer, http.StatusNotFound, "application_not_found", "Job application not found.")
		return
	}
	var input updatePipelineInput
	if !decodeApplicationJSON(writer, request, 16*1024, &input) {
		return
	}
	input.Status, input.Note = strings.TrimSpace(input.Status), strings.TrimSpace(input.Note)
	if !validPipelineStatus(input.Status) || input.Status == "withdrawn" || input.Version < 1 || len([]rune(input.Note)) > 3000 || (input.PrivateNotes != nil && len([]rune(*input.PrivateNotes)) > 10000) {
		writePrivateError(writer, http.StatusUnprocessableEntity, "validation_failed", "The pipeline update is invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	application, err := handler.applications.UpdatePipeline(request.Context(), PipelineCommand{
		JobIdentifier: jobID, ApplicationID: applicationID, ActorID: principal.ID,
		Status: input.Status, PrivateNotes: input.PrivateNotes, Note: input.Note, Version: input.Version,
	}, requestLocale(request))
	if handler.writeApplicationError(writer, request, "update job application pipeline", err) {
		return
	}
	writePrivateJSON(writer, http.StatusOK, envelope{Success: true, Data: application, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) scheduleInterview(writer http.ResponseWriter, request *http.Request) {
	jobID, applicationID := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.PathValue("application"))
	if !identifierPattern.MatchString(jobID) || !validUUID(applicationID) {
		writePrivateError(writer, http.StatusNotFound, "application_not_found", "Job application not found.")
		return
	}
	var input scheduleInterviewInput
	if !decodeApplicationJSON(writer, request, 16*1024, &input) {
		return
	}
	scheduledAt, err := time.Parse(time.RFC3339, strings.TrimSpace(input.ScheduledAt))
	input.Mode, input.Location, input.MeetingURL = strings.TrimSpace(input.Mode), strings.TrimSpace(input.Location), strings.TrimSpace(input.MeetingURL)
	input.CandidateNote, input.PrivateNote = strings.TrimSpace(input.CandidateNote), strings.TrimSpace(input.PrivateNote)
	if err != nil || !scheduledAt.After(time.Now()) || input.Duration < 15 || input.Duration > 480 || !validInterviewMode(input.Mode) || input.Version < 1 ||
		len([]rune(input.Location)) > 500 || len([]rune(input.MeetingURL)) > 500 || len([]rune(input.CandidateNote)) > 3000 || len([]rune(input.PrivateNote)) > 3000 ||
		(input.Mode == "video" && !validHTTPURL(input.MeetingURL)) || (input.Mode != "video" && input.Location == "") {
		writePrivateError(writer, http.StatusUnprocessableEntity, "validation_failed", "The interview schedule is invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	application, err := handler.applications.ScheduleInterview(request.Context(), InterviewCommand{
		JobIdentifier: jobID, ApplicationID: applicationID, ActorID: principal.ID, ScheduledAt: scheduledAt,
		Duration: input.Duration, Mode: input.Mode, Location: input.Location, MeetingURL: input.MeetingURL,
		CandidateNote: input.CandidateNote, PrivateNote: input.PrivateNote, Version: input.Version,
	}, requestLocale(request))
	if handler.writeApplicationError(writer, request, "schedule job interview", err) {
		return
	}
	writePrivateJSON(writer, http.StatusCreated, envelope{Success: true, Data: application, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) writeApplicationError(writer http.ResponseWriter, request *http.Request, operation string, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrNotFound):
		writePrivateError(writer, http.StatusNotFound, "job_not_found", "Job not found.")
	case errors.Is(err, ErrApplicationNotFound):
		writePrivateError(writer, http.StatusNotFound, "application_not_found", "Job application not found.")
	case errors.Is(err, ErrApplicationDenied):
		writePrivateError(writer, http.StatusForbidden, "forbidden", "You cannot manage applications for this job.")
	case errors.Is(err, ErrJobClosed):
		writePrivateError(writer, http.StatusUnprocessableEntity, "job_closed", "Applications for this job are closed.")
	case errors.Is(err, ErrOwnJob):
		writePrivateError(writer, http.StatusUnprocessableEntity, "own_job", "You cannot apply to your own job.")
	case errors.Is(err, ErrAlreadyApplied):
		writePrivateError(writer, http.StatusConflict, "already_applied", "An active application already exists for this job.")
	case errors.Is(err, ErrVersionConflict):
		writePrivateError(writer, http.StatusConflict, "version_conflict", "This application changed. Refresh it before trying again.")
	case errors.Is(err, ErrInvalidTransition):
		writePrivateError(writer, http.StatusUnprocessableEntity, "invalid_transition", "This application status change is not allowed.")
	default:
		handler.logger.Error(operation, "error", err, "method", request.Method, "path", request.URL.Path)
		writePrivateError(writer, http.StatusInternalServerError, "internal_error", "An unexpected error occurred.")
	}
	return true
}

func applicationQuery(request *http.Request) ApplicationQuery {
	query := request.URL.Query()
	return ApplicationQuery{Status: strings.TrimSpace(query.Get("status")), Search: strings.TrimSpace(query.Get("search")), Locale: requestLocale(request), Page: positiveInteger(query.Get("page")), PerPage: positiveInteger(query.Get("per_page"))}
}

func decodeApplicationJSON(writer http.ResponseWriter, request *http.Request, limit int64, destination any) bool {
	decoder := json.NewDecoder(io.LimitReader(request.Body, limit))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		writePrivateError(writer, http.StatusUnprocessableEntity, "validation_failed", "The request payload is invalid.")
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		writePrivateError(writer, http.StatusUnprocessableEntity, "validation_failed", "The request payload must contain one JSON object.")
		return false
	}
	return true
}

func validUUID(value string) bool {
	_, err := uuid.Parse(value)
	return err == nil
}

func validPipelineStatus(value string) bool {
	switch value {
	case "received", "shortlisted", "interview", "offer", "accepted", "rejected", "withdrawn":
		return true
	default:
		return false
	}
}

func validInterviewMode(value string) bool {
	return value == "video" || value == "phone" || value == "on_site"
}

func validHTTPURL(value string) bool {
	parsed, err := url.ParseRequestURI(value)
	if err != nil {
		return false
	}
	return (parsed.Scheme == "https" || parsed.Scheme == "http") && parsed.Host != ""
}

func writePrivateError(writer http.ResponseWriter, status int, code, message string) {
	writePrivateJSON(writer, status, envelope{Success: false, Error: map[string]string{"code": code, "message": message}, Meta: map[string]string{"api_version": "v3"}})
}

func writePrivateJSON(writer http.ResponseWriter, status int, payload envelope) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.Header().Set("Cache-Control", "private, no-store")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}
