package learning

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"lms.local/platform/internal/identity"
)

type deliveryAuthenticatorStub struct {
	principal identity.Principal
}

func (stub deliveryAuthenticatorStub) Authenticate(context.Context, string) (identity.Principal, string, error) {
	return stub.principal, "session-id", nil
}

func (stub deliveryAuthenticatorStub) AuthenticateMutation(context.Context, string, string) (identity.Principal, error) {
	return stub.principal, nil
}

type deliveryRepositoryStub struct {
	listed                     bool
	completion                 bool
	quizStarted                bool
	quizSubmitted              bool
	quizReviewGraded           bool
	assignmentSubmitted        bool
	assignmentGraded           bool
	assignmentAttachment       *AssignmentAttachmentInput
	attachmentDownload         AssignmentAttachmentDownload
	attachmentRequested        bool
	courseFileDownload         CourseFileDownload
	courseFileErr              error
	courseFileRequested        bool
	liveSession                LiveSessionOverview
	liveSessionJoin            LiveSessionJoin
	liveSessionErr             error
	liveSessionJoined          bool
	personalNote               PersonalNote
	personalNoteInput          PersonalNoteInput
	personalNoteSaved          bool
	personalNoteDeleted        bool
	personalNoteDownload       AssignmentAttachmentDownload
	calendarRequested          bool
	calendarQuery              CalendarQuery
	resultsRequested           bool
	resultsQuery               LearningResultQuery
	reportRequested            bool
	reportQuery                InstructorCourseReportQuery
	instructorCoursesRequested bool
	instructorCoursesQuery     InstructorCourseQuery
	adminEnrollmentsRequested  bool
	adminEnrollmentMutation    string
	freeEnrollmentRequested    bool
	freeEnrollmentErr          error
	legacyItem                 LegacyLearningItemReference
	legacyItemErr              error
	legacyItemRequested        bool
}

func (stub *deliveryRepositoryStub) ListAdminEnrollments(_ context.Context, query AdminEnrollmentQuery) (AdminEnrollmentPage, error) {
	stub.adminEnrollmentsRequested = true
	return AdminEnrollmentPage{
		Items:   []AdminEnrollment{{PublicID: "10000000-0000-4000-8000-000000000001", LearnerName: "Learner", CourseTitle: "Course", Status: "active", SourceKind: "manual"}},
		Page:    PageMetadata{CurrentPage: 1, LastPage: 1, PerPage: 12, Total: 1},
		Summary: AdminEnrollmentSummary{Total: 1, Active: 1, Manual: 1},
	}, nil
}

func (stub *deliveryRepositoryStub) ListEnrollmentOptions(context.Context, string, string, string) ([]EnrollmentOption, error) {
	return []EnrollmentOption{{PublicID: "10000000-0000-4000-8000-000000000001", Label: "Option"}}, nil
}

func (stub *deliveryRepositoryStub) CreateManualEnrollment(context.Context, string, string, AdminEnrollmentCreate) (AdminEnrollment, error) {
	stub.adminEnrollmentMutation = "create"
	return AdminEnrollment{PublicID: "10000000-0000-4000-8000-000000000001", Status: "active", SourceKind: "manual"}, nil
}

func (stub *deliveryRepositoryStub) RevokeEnrollment(context.Context, string, string, string, AdminEnrollmentRevoke) (AdminEnrollment, error) {
	stub.adminEnrollmentMutation = "revoke"
	return AdminEnrollment{PublicID: "10000000-0000-4000-8000-000000000001", Status: "revoked", SourceKind: "manual"}, nil
}

func (stub *deliveryRepositoryStub) RestoreEnrollment(context.Context, string, string, string, AdminEnrollmentRestore) (AdminEnrollment, error) {
	stub.adminEnrollmentMutation = "restore"
	return AdminEnrollment{PublicID: "10000000-0000-4000-8000-000000000001", Status: "active", SourceKind: "manual"}, nil
}

func (stub *deliveryRepositoryStub) UpdateEnrollmentAccess(context.Context, string, string, string, AdminEnrollmentAccess) (AdminEnrollment, error) {
	stub.adminEnrollmentMutation = "access"
	return AdminEnrollment{PublicID: "10000000-0000-4000-8000-000000000001", Status: "active", SourceKind: "manual"}, nil
}

func (stub *deliveryRepositoryStub) EnrollFreeCourse(_ context.Context, _, identifier, _ string) (FreeEnrollmentResult, error) {
	stub.freeEnrollmentRequested = true
	if stub.freeEnrollmentErr != nil {
		return FreeEnrollmentResult{}, stub.freeEnrollmentErr
	}
	return FreeEnrollmentResult{Enrollment: EnrollmentAccess{PublicID: "10000000-0000-4000-8000-000000000001", Status: "active"}, LearningPath: "/course/" + identifier + "/learning"}, nil
}

func (stub *deliveryRepositoryStub) ListEnrolled(context.Context, string, string) ([]EnrollmentSummary, error) {
	stub.listed = true
	return []EnrollmentSummary{{CoursePublicID: "course-id", Slug: "course", Title: "Course"}}, nil
}

func (stub *deliveryRepositoryStub) ListCalendar(_ context.Context, _ string, query CalendarQuery) ([]LearningCalendarEvent, error) {
	stub.calendarRequested = true
	stub.calendarQuery = query
	return []LearningCalendarEvent{{
		PublicID: "live_session:10000000-0000-4000-8000-000000000001", Type: "live_session",
		ResourceID: "10000000-0000-4000-8000-000000000001", CoursePublicID: "20000000-0000-4000-8000-000000000001",
		CourseSlug: "course", CourseTitle: "Cours", Title: "Session", StartsAt: time.Date(2026, 9, 15, 8, 0, 0, 0, time.UTC),
		ActionPath: "/course/course/learning",
	}}, nil
}

func (stub *deliveryRepositoryStub) ListResults(_ context.Context, _ string, query LearningResultQuery) (LearningResultsPage, error) {
	stub.resultsRequested = true
	stub.resultsQuery = query
	grade, percent := 8.0, 80.0
	return LearningResultsPage{
		Items: []LearningResult{{PublicID: "30000000-0000-4000-8000-000000000001", Kind: "quiz", Status: "passed", Grade: &grade, GradePercent: &percent}},
		Page:  PageMetadata{CurrentPage: 1, LastPage: 1, PerPage: 12, Total: 1},
		Stats: LearningResultStats{Total: 1, Passed: 1, AveragePercent: &percent},
	}, nil
}

func (stub *deliveryRepositoryStub) GetInstructorCourseReport(_ context.Context, _ string, _ string, query InstructorCourseReportQuery) (InstructorCourseReport, error) {
	stub.reportRequested = true
	stub.reportQuery = query
	return InstructorCourseReport{
		Course:          InstructorCourseReportCourse{PublicID: "course-id", Slug: "course", Title: "Cours", ReportPath: "/panel/courses/course/report"},
		Summary:         InstructorCourseReportSummary{LearnersTotal: 2, CompletedLearners: 1, AverageProgressPercent: 75},
		MonthlyActivity: []InstructorCourseMonthlyActivity{{Month: "2026-09", Minutes: 90}},
		Learners:        []InstructorCourseLearner{{PublicID: "learner-id", DisplayName: "Learner", ProgressPercent: 100}},
		Page:            PageMetadata{CurrentPage: 1, LastPage: 1, PerPage: 12, Total: 1},
	}, nil
}

func (stub *deliveryRepositoryStub) ListInstructorCourses(_ context.Context, _ string, query InstructorCourseQuery) (InstructorCoursePage, error) {
	stub.instructorCoursesRequested = true
	stub.instructorCoursesQuery = query
	return InstructorCoursePage{
		Items:   []InstructorCourseItem{{PublicID: "course-id", Slug: "course", Title: "Cours", LearnersCount: 3}},
		Page:    PageMetadata{CurrentPage: 1, LastPage: 1, PerPage: 12, Total: 1},
		Summary: InstructorCourseListSummary{TotalCourses: 1, ActiveCourses: 1, LearnersTotal: 3},
	}, nil
}

func (stub *deliveryRepositoryStub) FindLearning(context.Context, string, string, string) (LearningView, error) {
	return LearningView{}, nil
}

func (stub *deliveryRepositoryStub) ResolveLegacyLearningItem(context.Context, string, bool, string, string) (LegacyLearningItemReference, error) {
	stub.legacyItemRequested = true
	if stub.legacyItemErr != nil {
		return LegacyLearningItemReference{}, stub.legacyItemErr
	}
	return stub.legacyItem, nil
}

func (stub *deliveryRepositoryStub) SetCompletion(_ context.Context, _, _, itemID string, completed bool) (CompletionResult, error) {
	stub.completion = completed
	return CompletionResult{ItemPublicID: itemID, Completed: completed, CompletedItems: 1, TotalItems: 2, Progress: 50}, nil
}

func (stub *deliveryRepositoryStub) GetQuizOverview(context.Context, string, string, string, string) (QuizOverview, error) {
	return QuizOverview{QuizPublicID: "10000000-0000-4000-8000-000000000001", Title: "Quiz", CanStart: true}, nil
}

func (stub *deliveryRepositoryStub) StartQuizAttempt(context.Context, string, string, string, string) (QuizAttempt, error) {
	stub.quizStarted = true
	return QuizAttempt{Attempt: QuizAttemptSummary{PublicID: "20000000-0000-4000-8000-000000000001", Status: "in_progress"}}, nil
}

func (stub *deliveryRepositoryStub) GetQuizAttempt(context.Context, string, string, string, string, string) (QuizAttempt, error) {
	return QuizAttempt{Attempt: QuizAttemptSummary{PublicID: "20000000-0000-4000-8000-000000000001", Status: "in_progress"}}, nil
}

func (stub *deliveryRepositoryStub) SubmitQuizAttempt(_ context.Context, _, _, _, _ string, _ string, submission QuizSubmission) (QuizAttempt, error) {
	stub.quizSubmitted = len(submission.Answers) == 1
	grade := 10.0
	return QuizAttempt{Attempt: QuizAttemptSummary{PublicID: "20000000-0000-4000-8000-000000000001", Status: "passed", Grade: &grade}}, nil
}

func (stub *deliveryRepositoryStub) ListQuizReviews(context.Context, string, QuizReviewQuery) (QuizReviewPage, error) {
	return QuizReviewPage{Items: []QuizReviewItem{{AttemptPublicID: "20000000-0000-4000-8000-000000000001", Status: "waiting", PendingAnswers: 1}}, Page: PageMetadata{CurrentPage: 1, LastPage: 1, PerPage: 12, Total: 1}}, nil
}

func (stub *deliveryRepositoryStub) GetQuizReview(context.Context, string, string, string, string) (QuizReviewDetail, error) {
	return QuizReviewDetail{QuizReviewItem: QuizReviewItem{AttemptPublicID: "20000000-0000-4000-8000-000000000001", QuizPublicID: "10000000-0000-4000-8000-000000000001", Status: "waiting"}, Questions: []QuizReviewQuestion{{QuestionPublicID: "30000000-0000-4000-8000-000000000001", WrittenAnswer: "Réponse", MaximumGrade: 10}}}, nil
}

func (stub *deliveryRepositoryStub) GradeQuizAnswer(_ context.Context, _, _, _, _, _, _ string, grade QuizAnswerGrade) (QuizReviewDetail, error) {
	stub.quizReviewGraded = grade.Grade == 8
	value := grade.Grade
	return QuizReviewDetail{QuizReviewItem: QuizReviewItem{AttemptPublicID: "20000000-0000-4000-8000-000000000001", Status: "passed", Grade: &value}}, nil
}

func (stub *deliveryRepositoryStub) GetAssignment(context.Context, string, string, string, string) (AssignmentOverview, error) {
	return AssignmentOverview{AssignmentPublicID: "10000000-0000-4000-8000-000000000001", Status: "not_submitted", CanSubmit: true}, nil
}

func (stub *deliveryRepositoryStub) SubmitAssignment(_ context.Context, _, _, _, _, _ string, submission AssignmentSubmission) (AssignmentOverview, error) {
	stub.assignmentSubmitted = submission.Message != "" || submission.Attachment != nil
	stub.assignmentAttachment = submission.Attachment
	if submission.Attachment != nil {
		submission.Attachment.Persisted = true
	}
	return AssignmentOverview{AssignmentPublicID: "10000000-0000-4000-8000-000000000001", Status: "pending", AttemptsUsed: 1, Resources: []AssignmentResource{}}, nil
}

func (stub *deliveryRepositoryStub) GradeAssignment(_ context.Context, _, _, _, _, _ string, grade AssignmentGrade) (AssignmentOverview, error) {
	stub.assignmentGraded = grade.Grade == 15
	value := grade.Grade
	return AssignmentOverview{AssignmentPublicID: "10000000-0000-4000-8000-000000000001", Status: "passed", Grade: &value}, nil
}

func (stub *deliveryRepositoryStub) ListAssignmentReviews(context.Context, string, AssignmentReviewQuery) (AssignmentReviewPage, error) {
	return AssignmentReviewPage{Items: []AssignmentReviewItem{{AttemptPublicID: "20000000-0000-4000-8000-000000000001", Status: "pending"}}, Page: PageMetadata{CurrentPage: 1, LastPage: 1, PerPage: 12, Total: 1}}, nil
}

func (stub *deliveryRepositoryStub) GetAssignmentReview(context.Context, string, string, string, string) (AssignmentOverview, error) {
	return AssignmentOverview{AssignmentPublicID: "10000000-0000-4000-8000-000000000001", AttemptPublicID: "20000000-0000-4000-8000-000000000001", Status: "pending"}, nil
}

func (stub *deliveryRepositoryStub) GetAssignmentAttachment(context.Context, string, bool, string, string) (AssignmentAttachmentDownload, error) {
	stub.attachmentRequested = true
	if stub.attachmentDownload.StoragePath == "" {
		return AssignmentAttachmentDownload{}, ErrAssignmentAttachment
	}
	return stub.attachmentDownload, nil
}

func (stub *deliveryRepositoryStub) GetCourseFile(context.Context, string, bool, string, string) (CourseFileDownload, error) {
	stub.courseFileRequested = true
	if stub.courseFileErr != nil {
		return CourseFileDownload{}, stub.courseFileErr
	}
	if stub.courseFileDownload.StoragePath == "" && stub.courseFileDownload.ExternalURL == "" {
		return CourseFileDownload{}, ErrCourseFileNotFound
	}
	return stub.courseFileDownload, nil
}

func (stub *deliveryRepositoryStub) GetLiveSession(context.Context, string, bool, string, string, string) (LiveSessionOverview, error) {
	if stub.liveSessionErr != nil {
		return LiveSessionOverview{}, stub.liveSessionErr
	}
	return stub.liveSession, nil
}

func (stub *deliveryRepositoryStub) JoinLiveSession(context.Context, string, bool, string, string, string) (LiveSessionJoin, error) {
	stub.liveSessionJoined = true
	if stub.liveSessionErr != nil {
		return LiveSessionJoin{}, stub.liveSessionErr
	}
	return stub.liveSessionJoin, nil
}

func (stub *deliveryRepositoryStub) GetPersonalNote(context.Context, string, string, string) (PersonalNote, error) {
	if stub.personalNote.PublicID == "" {
		return PersonalNote{}, ErrPersonalNoteNotFound
	}
	return stub.personalNote, nil
}

func (stub *deliveryRepositoryStub) SavePersonalNote(_ context.Context, _, _, _ string, input PersonalNoteInput) (PersonalNoteMutationResult, error) {
	stub.personalNoteSaved = true
	stub.personalNoteInput = input
	if input.Attachment != nil {
		input.Attachment.Persisted = true
	}
	note := PersonalNote{PublicID: "50000000-0000-4000-8000-000000000001", Body: input.Body}
	return PersonalNoteMutationResult{Note: note}, nil
}

func (stub *deliveryRepositoryStub) DeletePersonalNote(context.Context, string, string, string) (*AssignmentAttachmentInput, error) {
	stub.personalNoteDeleted = true
	return nil, nil
}

func (stub *deliveryRepositoryStub) GetPersonalNoteAttachment(context.Context, string, string, string) (AssignmentAttachmentDownload, error) {
	if stub.personalNoteDownload.StoragePath == "" {
		return AssignmentAttachmentDownload{}, ErrPersonalNoteNotFound
	}
	return stub.personalNoteDownload, nil
}

func newDeliveryTestMux(repository DeliveryRepository, principal identity.Principal, stores ...AssignmentFileStore) *http.ServeMux {
	auth := identity.NewMiddleware(deliveryAuthenticatorStub{principal: principal}, "session", "csrf")
	handler := NewDeliveryHandler(repository, auth, slog.New(slog.NewTextHandler(io.Discard, nil)), stores...)
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)
	return mux
}

func TestAssignmentSubmissionAcceptsPrivateMultipartAttachment(t *testing.T) {
	store, err := NewLocalAssignmentFileStore(t.TempDir(), "", 1024*1024)
	if err != nil {
		t.Fatal(err)
	}
	repository := &deliveryRepositoryStub{}
	mux := newDeliveryTestMux(repository, identity.Principal{ID: "account", Verified: true}, store)
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.WriteField("message", "Voici mon travail")
	_ = writer.WriteField("file_title", "Rapport final")
	part, err := writer.CreateFormFile("attachment", "rapport.pdf")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.WriteString(part, "%PDF-1.4\nproof\n%%EOF")
	_ = writer.Close()

	request := httptest.NewRequest(http.MethodPost, "/api/v3/learning/course/assignments/10000000-0000-4000-8000-000000000001/submissions", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	request.Header.Set("Idempotency-Key", "30000000-0000-4000-8000-000000000001")
	request.Header.Set("X-CSRF-Token", "csrf-token")
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !repository.assignmentSubmitted || repository.assignmentAttachment == nil {
		t.Fatalf("expected multipart submission, got %d %s", response.Code, response.Body.String())
	}
	if repository.assignmentAttachment.Title != "Rapport final" || repository.assignmentAttachment.OriginalName != "rapport.pdf" || len(repository.assignmentAttachment.Checksum) != 64 {
		t.Fatalf("unexpected attachment metadata: %#v", repository.assignmentAttachment)
	}
}

func TestAssignmentAttachmentDownloadUsesAuthorizedPrivateStorage(t *testing.T) {
	store, err := NewLocalAssignmentFileStore(t.TempDir(), "", 1024)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := store.Store(context.Background(), strings.NewReader("%PDF-1.4\nproof\n%%EOF"), "preuve.pdf")
	if err != nil {
		t.Fatal(err)
	}
	repository := &deliveryRepositoryStub{attachmentDownload: AssignmentAttachmentDownload{
		OriginalName: stored.OriginalName, StorageDisk: stored.StorageDisk,
		StoragePath: stored.StoragePath, MIMEType: stored.MIMEType, SizeBytes: stored.SizeBytes,
	}}
	mux := newDeliveryTestMux(repository, identity.Principal{ID: "account", Verified: true}, store)
	request := httptest.NewRequest(http.MethodGet, "/api/v3/assignments/messages/10000000-0000-4000-8000-000000000001/attachment", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !repository.attachmentRequested || response.Body.String() != "%PDF-1.4\nproof\n%%EOF" {
		t.Fatalf("expected protected download, got %d %q", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Header().Get("Content-Disposition"), "preuve.pdf") || response.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("missing private download headers: %#v", response.Header())
	}
}

func TestCourseFileDownloadStreamsLocalFileAndValidatesExternalRedirect(t *testing.T) {
	store, err := NewLocalAssignmentFileStore(t.TempDir(), "", 1024)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := store.Store(context.Background(), strings.NewReader("%PDF-1.4\ncourse proof\n%%EOF"), "cours.pdf")
	if err != nil {
		t.Fatal(err)
	}
	itemID := "10000000-0000-4000-8000-000000000001"
	repository := &deliveryRepositoryStub{courseFileDownload: CourseFileDownload{
		OriginalName: stored.OriginalName, StorageDisk: stored.StorageDisk,
		StoragePath: stored.StoragePath, MIMEType: stored.MIMEType, SizeBytes: stored.SizeBytes,
	}}
	mux := newDeliveryTestMux(repository, identity.Principal{ID: "account", Verified: true}, store)
	request := httptest.NewRequest(http.MethodGet, "/api/v3/learning/course/files/"+itemID+"/download", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !repository.courseFileRequested || response.Body.String() != "%PDF-1.4\ncourse proof\n%%EOF" {
		t.Fatalf("expected protected course file, got %d %q", response.Code, response.Body.String())
	}

	repository.courseFileDownload = CourseFileDownload{ExternalURL: "https://example.org/course.pdf"}
	redirectRequest := httptest.NewRequest(http.MethodGet, "/api/v3/learning/course/files/"+itemID+"/download", nil)
	redirectRequest.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	redirect := httptest.NewRecorder()
	mux.ServeHTTP(redirect, redirectRequest)
	if redirect.Code != http.StatusFound || redirect.Header().Get("Location") != "https://example.org/course.pdf" {
		t.Fatalf("expected validated external redirect, got %d %q", redirect.Code, redirect.Header().Get("Location"))
	}

	repository.courseFileDownload = CourseFileDownload{ExternalURL: "javascript:alert(1)"}
	rejectedRequest := httptest.NewRequest(http.MethodGet, "/api/v3/learning/course/files/"+itemID+"/download", nil)
	rejectedRequest.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	rejected := httptest.NewRecorder()
	mux.ServeHTTP(rejected, rejectedRequest)
	if rejected.Code != http.StatusNotFound {
		t.Fatalf("expected dangerous URL refusal, got %d %s", rejected.Code, rejected.Body.String())
	}
}

func TestCourseFileDownloadAcceptsLegacyIdentifierDuringCutover(t *testing.T) {
	repository := &deliveryRepositoryStub{courseFileDownload: CourseFileDownload{ExternalURL: "https://example.org/course.pdf"}}
	mux := newDeliveryTestMux(repository, identity.Principal{ID: "account", Verified: true})
	request := httptest.NewRequest(http.MethodGet, "/api/v3/learning/course-slug/files/1842/download", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusFound || !repository.courseFileRequested {
		t.Fatalf("expected legacy identifier to reach the authorized repository, got %d %s", response.Code, response.Body.String())
	}

	invalid := httptest.NewRequest(http.MethodGet, "/api/v3/learning/course-slug/files/not-a-resource/download", nil)
	invalid.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	refused := httptest.NewRecorder()
	mux.ServeHTTP(refused, invalid)
	if refused.Code != http.StatusNotFound {
		t.Fatalf("expected malformed legacy identifier refusal, got %d %s", refused.Code, refused.Body.String())
	}
}

func TestLegacyLearningItemResolverReturnsOnlyCanonicalReference(t *testing.T) {
	repository := &deliveryRepositoryStub{legacyItem: LegacyLearningItemReference{
		CoursePublicID: "20000000-0000-4000-8000-000000000001",
		CourseSlug:     "course-slug",
		ItemPublicID:   "10000000-0000-4000-8000-000000000001",
		ItemType:       "file",
	}}
	mux := newDeliveryTestMux(repository, identity.Principal{ID: "account", Verified: true})
	request := httptest.NewRequest(http.MethodGet, "/api/v3/learning/course-slug/legacy-items/1842", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !repository.legacyItemRequested {
		t.Fatalf("expected authorized legacy resolution, got %d %s", response.Code, response.Body.String())
	}
	body := response.Body.String()
	if !strings.Contains(body, `"item_public_id":"10000000-0000-4000-8000-000000000001"`) ||
		strings.Contains(body, "storage_path") || response.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("unsafe legacy resolution response: %d %s %#v", response.Code, body, response.Header())
	}

	invalid := httptest.NewRequest(http.MethodGet, "/api/v3/learning/course-slug/legacy-items/not-an-id", nil)
	invalid.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	refused := httptest.NewRecorder()
	mux.ServeHTTP(refused, invalid)
	if refused.Code != http.StatusNotFound {
		t.Fatalf("expected malformed legacy identifier refusal, got %d %s", refused.Code, refused.Body.String())
	}
}

func TestLiveSessionOverviewAndJoinRequireControlledMutation(t *testing.T) {
	itemID := "10000000-0000-4000-8000-000000000001"
	repository := &deliveryRepositoryStub{
		liveSession:     LiveSessionOverview{SessionPublicID: itemID, Title: "Atelier", Status: "joinable", Joinable: true},
		liveSessionJoin: LiveSessionJoin{RedirectURL: "https://meet.example.org/room", AttendanceRecorded: true},
	}
	mux := newDeliveryTestMux(repository, identity.Principal{ID: "account", Verified: true})
	overviewRequest := httptest.NewRequest(http.MethodGet, "/api/v3/learning/course/sessions/"+itemID, nil)
	overviewRequest.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	overview := httptest.NewRecorder()
	mux.ServeHTTP(overview, overviewRequest)
	if overview.Code != http.StatusOK || !strings.Contains(overview.Body.String(), `"title":"Atelier"`) {
		t.Fatalf("expected safe live session overview, got %d %s", overview.Code, overview.Body.String())
	}

	withoutCSRF := httptest.NewRequest(http.MethodPost, "/api/v3/learning/course/sessions/"+itemID+"/join", strings.NewReader(`{}`))
	withoutCSRF.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	refused := httptest.NewRecorder()
	mux.ServeHTTP(refused, withoutCSRF)
	if refused.Code != http.StatusForbidden || repository.liveSessionJoined {
		t.Fatalf("expected live session CSRF refusal, got %d", refused.Code)
	}

	join := httptest.NewRequest(http.MethodPost, "/api/v3/learning/course/sessions/"+itemID+"/join", strings.NewReader(`{}`))
	join.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	join.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	join.Header.Set("X-CSRF-Token", "csrf-token")
	joined := httptest.NewRecorder()
	mux.ServeHTTP(joined, join)
	if joined.Code != http.StatusOK || !repository.liveSessionJoined || !strings.Contains(joined.Body.String(), `"redirect_url":"https://meet.example.org/room"`) {
		t.Fatalf("expected authorized live session join, got %d %s", joined.Code, joined.Body.String())
	}

	repository.liveSessionJoin = LiveSessionJoin{RedirectURL: "javascript:alert(1)"}
	rejected := httptest.NewRecorder()
	mux.ServeHTTP(rejected, join.Clone(context.Background()))
	if rejected.Code != http.StatusNotFound {
		t.Fatalf("expected dangerous live session URL refusal, got %d %s", rejected.Code, rejected.Body.String())
	}
}

func TestPersonalNoteMultipartSaveDownloadAndDeleteAreProtected(t *testing.T) {
	store, err := NewLocalAssignmentFileStore(t.TempDir(), "", 1024*1024)
	if err != nil {
		t.Fatal(err)
	}
	itemID := "10000000-0000-4000-8000-000000000001"
	noteID := "50000000-0000-4000-8000-000000000001"
	repository := &deliveryRepositoryStub{}
	mux := newDeliveryTestMux(repository, identity.Principal{ID: "account", Verified: true}, store)

	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	_ = form.WriteField("body", "Mon rappel privé")
	part, err := form.CreateFormFile("attachment", "mémo.pdf")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.WriteString(part, "%PDF-1.4\nprivate note\n%%EOF")
	_ = form.Close()
	request := httptest.NewRequest(http.MethodPut, "/api/v3/learning/course/items/"+itemID+"/note", &body)
	request.Header.Set("Content-Type", form.FormDataContentType())
	request.Header.Set("X-CSRF-Token", "csrf-token")
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !repository.personalNoteSaved || repository.personalNoteInput.Body != "Mon rappel privé" || repository.personalNoteInput.Attachment == nil {
		t.Fatalf("expected protected personal note save, got %d %s %#v", response.Code, response.Body.String(), repository.personalNoteInput)
	}
	if repository.personalNoteInput.Attachment.StorageDisk != "private_local" || !strings.HasPrefix(repository.personalNoteInput.Attachment.StoragePath, "personal-notes/") {
		t.Fatalf("unexpected personal note storage metadata: %#v", repository.personalNoteInput.Attachment)
	}

	repository.personalNoteDownload = AssignmentAttachmentDownload{
		OriginalName: repository.personalNoteInput.Attachment.OriginalName,
		StorageDisk:  repository.personalNoteInput.Attachment.StorageDisk,
		StoragePath:  repository.personalNoteInput.Attachment.StoragePath,
		MIMEType:     repository.personalNoteInput.Attachment.MIMEType,
		SizeBytes:    repository.personalNoteInput.Attachment.SizeBytes,
	}
	download := httptest.NewRequest(http.MethodGet, "/api/v3/learning/course/notes/"+noteID+"/attachment", nil)
	download.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	downloaded := httptest.NewRecorder()
	mux.ServeHTTP(downloaded, download)
	if downloaded.Code != http.StatusOK || downloaded.Body.String() != "%PDF-1.4\nprivate note\n%%EOF" || downloaded.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("expected protected personal note download, got %d %q", downloaded.Code, downloaded.Body.String())
	}

	withoutCSRF := httptest.NewRequest(http.MethodDelete, "/api/v3/learning/course/items/"+itemID+"/note", nil)
	withoutCSRF.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	refused := httptest.NewRecorder()
	mux.ServeHTTP(refused, withoutCSRF)
	if refused.Code != http.StatusForbidden || repository.personalNoteDeleted {
		t.Fatalf("expected personal note deletion CSRF refusal, got %d", refused.Code)
	}

	remove := httptest.NewRequest(http.MethodDelete, "/api/v3/learning/course/items/"+itemID+"/note", nil)
	remove.Header.Set("X-CSRF-Token", "csrf-token")
	remove.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	remove.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	deleted := httptest.NewRecorder()
	mux.ServeHTTP(deleted, remove)
	if deleted.Code != http.StatusOK || !repository.personalNoteDeleted || !strings.Contains(deleted.Body.String(), `"deleted":true`) {
		t.Fatalf("expected protected personal note deletion, got %d %s", deleted.Code, deleted.Body.String())
	}
}

func TestDeliveryRoutesRequireAuthentication(t *testing.T) {
	repository := &deliveryRepositoryStub{}
	response := httptest.NewRecorder()
	newDeliveryTestMux(repository, identity.Principal{ID: "account", Verified: true}).ServeHTTP(
		response, httptest.NewRequest(http.MethodGet, "/api/v3/me/courses", nil),
	)
	if response.Code != http.StatusUnauthorized || repository.listed {
		t.Fatalf("expected unauthenticated response without repository access, got %d", response.Code)
	}
}

func TestDeliveryRoutesRejectUnverifiedSession(t *testing.T) {
	repository := &deliveryRepositoryStub{}
	request := httptest.NewRequest(http.MethodGet, "/api/v3/me/courses", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response := httptest.NewRecorder()
	newDeliveryTestMux(repository, identity.Principal{ID: "account", Verified: false}).ServeHTTP(response, request)
	if response.Code != http.StatusForbidden || repository.listed {
		t.Fatalf("expected verification refusal without repository access, got %d", response.Code)
	}
}

func TestDeliveryListUsesVerifiedPrincipal(t *testing.T) {
	repository := &deliveryRepositoryStub{}
	request := httptest.NewRequest(http.MethodGet, "/api/v3/me/courses", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response := httptest.NewRecorder()
	newDeliveryTestMux(repository, identity.Principal{ID: "account", Verified: true}).ServeHTTP(response, request)
	if response.Code != http.StatusOK || !repository.listed || !strings.Contains(response.Body.String(), "course-id") {
		t.Fatalf("expected enrolled course response, got %d %s", response.Code, response.Body.String())
	}
}

func TestCalendarValidatesRangeAndUsesTimezone(t *testing.T) {
	repository := &deliveryRepositoryStub{}
	mux := newDeliveryTestMux(repository, identity.Principal{ID: "account", Verified: true})

	invalid := httptest.NewRequest(http.MethodGet, "/api/v3/me/calendar?from=2026-09-01&to=2026-10-01&timezone=Not/AZone", nil)
	invalid.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	invalidResponse := httptest.NewRecorder()
	mux.ServeHTTP(invalidResponse, invalid)
	if invalidResponse.Code != http.StatusUnprocessableEntity || repository.calendarRequested {
		t.Fatalf("expected timezone validation before repository access, got %d", invalidResponse.Code)
	}

	request := httptest.NewRequest(http.MethodGet, "/api/v3/me/calendar?from=2026-09-01&to=2026-10-01&timezone=Africa%2FJohannesburg", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !repository.calendarRequested || !strings.Contains(response.Body.String(), `"timezone":"Africa/Johannesburg"`) {
		t.Fatalf("expected calendar response, got %d %s", response.Code, response.Body.String())
	}
	if got := repository.calendarQuery.From.Format(time.RFC3339); got != "2026-08-31T22:00:00Z" {
		t.Fatalf("unexpected UTC lower boundary %s", got)
	}
}

func TestResultsValidateFiltersAndReturnStats(t *testing.T) {
	repository := &deliveryRepositoryStub{}
	mux := newDeliveryTestMux(repository, identity.Principal{ID: "account", Verified: true})

	invalid := httptest.NewRequest(http.MethodGet, "/api/v3/me/results?kind=unknown", nil)
	invalid.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	invalidResponse := httptest.NewRecorder()
	mux.ServeHTTP(invalidResponse, invalid)
	if invalidResponse.Code != http.StatusUnprocessableEntity || repository.resultsRequested {
		t.Fatalf("expected result filter validation, got %d", invalidResponse.Code)
	}

	request := httptest.NewRequest(http.MethodGet, "/api/v3/me/results?kind=quiz&status=passed&sort=grade_high&page=1", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !repository.resultsRequested || repository.resultsQuery.Kind != "quiz" || repository.resultsQuery.Status != "passed" || !strings.Contains(response.Body.String(), `"average_percent":80`) {
		t.Fatalf("expected private results response, got %d %s", response.Code, response.Body.String())
	}
}

func TestInstructorCourseReportValidatesFiltersAndPropagatesPermission(t *testing.T) {
	repository := &deliveryRepositoryStub{}
	principal := identity.Principal{ID: "account", Verified: true, Roles: []string{"admin"}}
	mux := newDeliveryTestMux(repository, principal)

	invalid := httptest.NewRequest(http.MethodGet, "/api/v3/instructor/courses/course/report?status=unknown", nil)
	invalid.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	invalidResponse := httptest.NewRecorder()
	mux.ServeHTTP(invalidResponse, invalid)
	if invalidResponse.Code != http.StatusUnprocessableEntity || repository.reportRequested {
		t.Fatalf("expected report filter validation, got %d", invalidResponse.Code)
	}

	request := httptest.NewRequest(http.MethodGet, "/api/v3/instructor/courses/course/report?status=completed&sort=progress_high&page=1", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !repository.reportRequested || repository.reportQuery.Status != "completed" || !repository.reportQuery.CanManageAll || !strings.Contains(response.Body.String(), `"learners_total":2`) {
		t.Fatalf("expected private instructor report, got %d %s", response.Code, response.Body.String())
	}

	teacherRepository := &deliveryRepositoryStub{}
	teacherMux := newDeliveryTestMux(teacherRepository, identity.Principal{ID: "teacher", Verified: true, Roles: []string{"teacher"}, Permissions: []string{"panel_webinars_statistics"}})
	teacherRequest := httptest.NewRequest(http.MethodGet, "/api/v3/instructor/courses/course/report", nil)
	teacherRequest.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	teacherResponse := httptest.NewRecorder()
	teacherMux.ServeHTTP(teacherResponse, teacherRequest)
	if teacherResponse.Code != http.StatusOK || teacherRepository.reportQuery.CanManageAll {
		t.Fatalf("ordinary panel permission must not grant global report access: %d %#v", teacherResponse.Code, teacherRepository.reportQuery)
	}
}

func TestInstructorCoursesValidateFiltersAndKeepDelegationRoleScoped(t *testing.T) {
	repository := &deliveryRepositoryStub{}
	principal := identity.Principal{ID: "teacher", Verified: true, Roles: []string{"teacher"}, Permissions: []string{"panel_webinars_lists"}}
	mux := newDeliveryTestMux(repository, principal)

	invalid := httptest.NewRequest(http.MethodGet, "/api/v3/instructor/courses?type=invalid", nil)
	invalid.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	invalidResponse := httptest.NewRecorder()
	mux.ServeHTTP(invalidResponse, invalid)
	if invalidResponse.Code != http.StatusUnprocessableEntity || repository.instructorCoursesRequested {
		t.Fatalf("expected instructor course filter validation, got %d", invalidResponse.Code)
	}

	request := httptest.NewRequest(http.MethodGet, "/api/v3/instructor/courses?status=active&sort=learners_high", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !repository.instructorCoursesRequested || repository.instructorCoursesQuery.CanManageAll || !strings.Contains(response.Body.String(), `"learners_total":3`) {
		t.Fatalf("expected owner-scoped instructor courses, got %d %s", response.Code, response.Body.String())
	}
}

func TestCompletionRequiresCSRFAndAcceptsBoolean(t *testing.T) {
	repository := &deliveryRepositoryStub{}
	mux := newDeliveryTestMux(repository, identity.Principal{ID: "account", Verified: true})
	itemID := "10000000-0000-4000-8000-000000000001"

	withoutCSRF := httptest.NewRequest(http.MethodPut, "/api/v3/learning/course/items/"+itemID+"/completion", strings.NewReader(`{"completed":true}`))
	withoutCSRF.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	failed := httptest.NewRecorder()
	mux.ServeHTTP(failed, withoutCSRF)
	if failed.Code != http.StatusForbidden || repository.completion {
		t.Fatalf("expected CSRF refusal, got %d", failed.Code)
	}

	request := httptest.NewRequest(http.MethodPut, "/api/v3/learning/course/items/"+itemID+"/completion", strings.NewReader(`{"completed":true}`))
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	request.Header.Set("X-CSRF-Token", "csrf-token")
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !repository.completion || !strings.Contains(response.Body.String(), `"progress_percent":50`) {
		t.Fatalf("expected successful completion update, got %d %s", response.Code, response.Body.String())
	}
}

func TestPlainTextNeverReturnsMarkup(t *testing.T) {
	value := plainText(`<h2>Hello</h2><script>alert(1)</script><p>World &amp; team</p>`)
	if strings.Contains(value, "<") || !strings.Contains(value, "World & team") {
		t.Fatalf("expected inert plain text, got %q", value)
	}
}

func TestQuizMutationsRequireCSRFAndValidateAnswers(t *testing.T) {
	repository := &deliveryRepositoryStub{}
	mux := newDeliveryTestMux(repository, identity.Principal{ID: "account", Verified: true})
	quizID := "10000000-0000-4000-8000-000000000001"
	attemptID := "20000000-0000-4000-8000-000000000001"

	withoutCSRF := httptest.NewRequest(http.MethodPost, "/api/v3/learning/course/quizzes/"+quizID+"/attempts", nil)
	withoutCSRF.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	failed := httptest.NewRecorder()
	mux.ServeHTTP(failed, withoutCSRF)
	if failed.Code != http.StatusForbidden || repository.quizStarted {
		t.Fatalf("expected CSRF refusal before quiz start, got %d", failed.Code)
	}

	start := httptest.NewRequest(http.MethodPost, "/api/v3/learning/course/quizzes/"+quizID+"/attempts", nil)
	start.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	start.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	start.Header.Set("X-CSRF-Token", "csrf-token")
	started := httptest.NewRecorder()
	mux.ServeHTTP(started, start)
	if started.Code != http.StatusCreated || !repository.quizStarted {
		t.Fatalf("expected quiz attempt creation, got %d %s", started.Code, started.Body.String())
	}

	body := `{"answers":[{"question_public_id":"30000000-0000-4000-8000-000000000001","answer_public_id":"40000000-0000-4000-8000-000000000001"}]}`
	submit := httptest.NewRequest(http.MethodPost, "/api/v3/learning/course/quizzes/"+quizID+"/attempts/"+attemptID+"/submit", strings.NewReader(body))
	submit.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	submit.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	submit.Header.Set("X-CSRF-Token", "csrf-token")
	submitted := httptest.NewRecorder()
	mux.ServeHTTP(submitted, submit)
	if submitted.Code != http.StatusOK || !repository.quizSubmitted || !strings.Contains(submitted.Body.String(), `"status":"passed"`) {
		t.Fatalf("expected quiz submission, got %d %s", submitted.Code, submitted.Body.String())
	}
}

func TestInstructorCanReviewDescriptiveQuizAnswers(t *testing.T) {
	repository := &deliveryRepositoryStub{}
	mux := newDeliveryTestMux(repository, identity.Principal{ID: "instructor", Verified: true})
	quizID := "10000000-0000-4000-8000-000000000001"
	attemptID := "20000000-0000-4000-8000-000000000001"
	questionID := "30000000-0000-4000-8000-000000000001"

	list := httptest.NewRequest(http.MethodGet, "/api/v3/instructor/quizzes/reviews?status=waiting", nil)
	list.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	listed := httptest.NewRecorder()
	mux.ServeHTTP(listed, list)
	if listed.Code != http.StatusOK || !strings.Contains(listed.Body.String(), `"pending_answers":1`) {
		t.Fatalf("expected descriptive review queue, got %d %s", listed.Code, listed.Body.String())
	}

	detail := httptest.NewRequest(http.MethodGet, "/api/v3/instructor/quizzes/"+quizID+"/attempts/"+attemptID, nil)
	detail.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	detailed := httptest.NewRecorder()
	mux.ServeHTTP(detailed, detail)
	if detailed.Code != http.StatusOK || !strings.Contains(detailed.Body.String(), questionID) {
		t.Fatalf("expected descriptive review detail, got %d %s", detailed.Code, detailed.Body.String())
	}

	grade := httptest.NewRequest(http.MethodPost, "/api/v3/instructor/quizzes/"+quizID+"/attempts/"+attemptID+"/questions/"+questionID+"/grade", strings.NewReader(`{"grade":8,"feedback":"Bonne analyse"}`))
	grade.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	grade.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	grade.Header.Set("X-CSRF-Token", "csrf-token")
	grade.Header.Set("Idempotency-Key", "40000000-0000-4000-8000-000000000001")
	graded := httptest.NewRecorder()
	mux.ServeHTTP(graded, grade)
	if graded.Code != http.StatusOK || !repository.quizReviewGraded || !strings.Contains(graded.Body.String(), `"status":"passed"`) {
		t.Fatalf("expected descriptive grade, got %d %s", graded.Code, graded.Body.String())
	}
}

func TestAssignmentMutationsRequireCSRFIdempotencyAndValidatePayload(t *testing.T) {
	repository := &deliveryRepositoryStub{}
	mux := newDeliveryTestMux(repository, identity.Principal{ID: "account", Verified: true})
	assignmentID := "10000000-0000-4000-8000-000000000001"
	attemptID := "20000000-0000-4000-8000-000000000001"
	requestID := "30000000-0000-4000-8000-000000000001"

	missingKey := httptest.NewRequest(http.MethodPost, "/api/v3/learning/course/assignments/"+assignmentID+"/submissions", strings.NewReader(`{"message":"Travail terminé"}`))
	missingKey.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	missingKey.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	missingKey.Header.Set("X-CSRF-Token", "csrf-token")
	failed := httptest.NewRecorder()
	mux.ServeHTTP(failed, missingKey)
	if failed.Code != http.StatusUnprocessableEntity || repository.assignmentSubmitted {
		t.Fatalf("expected assignment idempotency refusal, got %d", failed.Code)
	}

	submit := httptest.NewRequest(http.MethodPost, "/api/v3/learning/course/assignments/"+assignmentID+"/submissions", strings.NewReader(`{"message":"Travail terminé"}`))
	submit.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	submit.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	submit.Header.Set("X-CSRF-Token", "csrf-token")
	submit.Header.Set("Idempotency-Key", requestID)
	submitted := httptest.NewRecorder()
	mux.ServeHTTP(submitted, submit)
	if submitted.Code != http.StatusOK || !repository.assignmentSubmitted || !strings.Contains(submitted.Body.String(), `"status":"pending"`) {
		t.Fatalf("expected assignment submission, got %d %s", submitted.Code, submitted.Body.String())
	}

	grade := httptest.NewRequest(http.MethodPost, "/api/v3/instructor/assignments/"+assignmentID+"/attempts/"+attemptID+"/grade", strings.NewReader(`{"grade":15,"feedback":"Très bien"}`))
	grade.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	grade.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	grade.Header.Set("X-CSRF-Token", "csrf-token")
	grade.Header.Set("Idempotency-Key", "40000000-0000-4000-8000-000000000001")
	graded := httptest.NewRecorder()
	mux.ServeHTTP(graded, grade)
	if graded.Code != http.StatusOK || !repository.assignmentGraded || !strings.Contains(graded.Body.String(), `"status":"passed"`) {
		t.Fatalf("expected assignment grade, got %d %s", graded.Code, graded.Body.String())
	}
}

func TestInstructorCanListAndOpenAssignmentReviews(t *testing.T) {
	repository := &deliveryRepositoryStub{}
	mux := newDeliveryTestMux(repository, identity.Principal{ID: "instructor", Verified: true})
	request := httptest.NewRequest(http.MethodGet, "/api/v3/instructor/assignments/reviews?status=pending", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"status":"pending"`) || !strings.Contains(response.Body.String(), `"total":1`) {
		t.Fatalf("expected assignment review page, got %d %s", response.Code, response.Body.String())
	}

	itemID := "10000000-0000-4000-8000-000000000001"
	attemptID := "20000000-0000-4000-8000-000000000001"
	detail := httptest.NewRequest(http.MethodGet, "/api/v3/instructor/assignments/"+itemID+"/attempts/"+attemptID, nil)
	detail.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	detailResponse := httptest.NewRecorder()
	mux.ServeHTTP(detailResponse, detail)
	if detailResponse.Code != http.StatusOK || !strings.Contains(detailResponse.Body.String(), attemptID) {
		t.Fatalf("expected assignment review detail, got %d %s", detailResponse.Code, detailResponse.Body.String())
	}
}
