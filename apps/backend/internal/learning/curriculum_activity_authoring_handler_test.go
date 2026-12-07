package learning

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"lms.local/platform/internal/identity"
)

type curriculumUploadStoreStub struct {
	stored  AssignmentAttachmentInput
	deleted int
}

func (stub *curriculumUploadStoreStub) Store(context.Context, io.Reader, string) (AssignmentAttachmentInput, error) {
	return stub.stored, nil
}
func (stub *curriculumUploadStoreStub) StoreFor(context.Context, string, io.Reader, string) (AssignmentAttachmentInput, error) {
	return stub.stored, nil
}
func (stub *curriculumUploadStoreStub) Open(context.Context, AssignmentAttachmentDownload) (*os.File, error) {
	return nil, ErrAssignmentFileUnavailable
}
func (stub *curriculumUploadStoreStub) Delete(context.Context, AssignmentAttachmentInput) error {
	stub.deleted++
	return nil
}
func (stub *curriculumUploadStoreStub) MaximumBytes() int64 { return 1024 * 1024 }

type curriculumActivityRepositoryStub struct {
	file                   CurriculumCourseFileInput
	upload                 CurriculumUploadedFileInput
	uploadMeta             CurriculumUploadedFileMetadataInput
	session                CurriculumLiveSessionInput
	quiz                   CurriculumQuizInput
	assignment             CurriculumAssignmentInput
	assignmentResource     CurriculumAssignmentResourceInput
	assignmentResourceMeta CurriculumAssignmentResourceMetadataInput
	assignmentResourceMove CurriculumAssignmentResourceMoveInput
	reused                 bool
}

func (stub *curriculumActivityRepositoryStub) result() CurriculumMutation {
	return CurriculumMutation{Curriculum: CourseCurriculum{CoursePublicID: "10000000-0000-4000-8000-000000000001", CanEdit: true, Chapters: []CurriculumChapter{}}, Reused: stub.reused}
}
func (stub *curriculumActivityRepositoryStub) CreateCurriculumCourseFile(_ context.Context, _ CurriculumCommand, input CurriculumCourseFileInput) (CurriculumMutation, error) {
	stub.file = input
	return stub.result(), nil
}
func (stub *curriculumActivityRepositoryStub) UpdateCurriculumCourseFile(_ context.Context, _ CurriculumCommand, input CurriculumCourseFileInput) (CurriculumMutation, error) {
	stub.file = input
	return stub.result(), nil
}
func (stub *curriculumActivityRepositoryStub) ArchiveCurriculumCourseFile(context.Context, CurriculumCommand) (CurriculumMutation, error) {
	return stub.result(), nil
}
func (stub *curriculumActivityRepositoryStub) CreateCurriculumUploadedFile(_ context.Context, _ CurriculumCommand, input CurriculumUploadedFileInput) (CurriculumMutation, error) {
	stub.upload = input
	return stub.result(), nil
}
func (stub *curriculumActivityRepositoryStub) UpdateCurriculumUploadedFile(_ context.Context, _ CurriculumCommand, input CurriculumUploadedFileMetadataInput) (CurriculumMutation, error) {
	stub.uploadMeta = input
	return stub.result(), nil
}
func (stub *curriculumActivityRepositoryStub) CreateCurriculumLiveSession(_ context.Context, _ CurriculumCommand, input CurriculumLiveSessionInput) (CurriculumMutation, error) {
	stub.session = input
	return stub.result(), nil
}
func (stub *curriculumActivityRepositoryStub) UpdateCurriculumLiveSession(_ context.Context, _ CurriculumCommand, input CurriculumLiveSessionInput) (CurriculumMutation, error) {
	stub.session = input
	return stub.result(), nil
}
func (stub *curriculumActivityRepositoryStub) ArchiveCurriculumLiveSession(context.Context, CurriculumCommand) (CurriculumMutation, error) {
	return stub.result(), nil
}
func (stub *curriculumActivityRepositoryStub) CreateCurriculumQuiz(_ context.Context, _ CurriculumCommand, input CurriculumQuizInput) (CurriculumMutation, error) {
	stub.quiz = input
	return stub.result(), nil
}
func (stub *curriculumActivityRepositoryStub) UpdateCurriculumQuiz(_ context.Context, _ CurriculumCommand, input CurriculumQuizInput) (CurriculumMutation, error) {
	stub.quiz = input
	return stub.result(), nil
}
func (stub *curriculumActivityRepositoryStub) ArchiveCurriculumQuiz(context.Context, CurriculumCommand) (CurriculumMutation, error) {
	return stub.result(), nil
}
func (stub *curriculumActivityRepositoryStub) CreateCurriculumAssignment(_ context.Context, _ CurriculumCommand, input CurriculumAssignmentInput) (CurriculumMutation, error) {
	stub.assignment = input
	return stub.result(), nil
}
func (stub *curriculumActivityRepositoryStub) UpdateCurriculumAssignment(_ context.Context, _ CurriculumCommand, input CurriculumAssignmentInput) (CurriculumMutation, error) {
	stub.assignment = input
	return stub.result(), nil
}
func (stub *curriculumActivityRepositoryStub) ArchiveCurriculumAssignment(context.Context, CurriculumCommand) (CurriculumMutation, error) {
	return stub.result(), nil
}
func (stub *curriculumActivityRepositoryStub) CreateCurriculumAssignmentResource(_ context.Context, _ CurriculumCommand, input CurriculumAssignmentResourceInput) (CurriculumMutation, error) {
	stub.assignmentResource = input
	return stub.result(), nil
}
func (stub *curriculumActivityRepositoryStub) UpdateCurriculumAssignmentResource(_ context.Context, _ CurriculumCommand, input CurriculumAssignmentResourceMetadataInput) (CurriculumMutation, error) {
	stub.assignmentResourceMeta = input
	return stub.result(), nil
}
func (stub *curriculumActivityRepositoryStub) ArchiveCurriculumAssignmentResource(context.Context, CurriculumCommand) (CurriculumMutation, error) {
	return stub.result(), nil
}
func (stub *curriculumActivityRepositoryStub) ReorderCurriculumAssignmentResource(_ context.Context, _ CurriculumCommand, input CurriculumAssignmentResourceMoveInput) (CurriculumMutation, error) {
	stub.assignmentResourceMove = input
	return stub.result(), nil
}

func newCurriculumActivityTestMux(repository CurriculumActivityAuthoringRepository) *http.ServeMux {
	return newCurriculumActivityTestMuxWithStore(repository, nil)
}

func newCurriculumActivityTestMuxWithStore(repository CurriculumActivityAuthoringRepository, store AssignmentFileStore) *http.ServeMux {
	principal := identity.Principal{ID: "10000000-0000-4000-8000-000000000001", Verified: true, Permissions: []string{courseAuthoringPermission}}
	auth := identity.NewMiddleware(deliveryAuthenticatorStub{principal: principal}, "session", "csrf")
	handler := NewCurriculumActivityAuthoringHandler(repository, auth, slog.New(slog.NewTextHandler(io.Discard, nil)), store)
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)
	return mux
}

func TestCurriculumActivityHandlerUploadsPrivateCourseFileAndUpdatesMetadata(t *testing.T) {
	stub := &curriculumActivityRepositoryStub{}
	store := &curriculumUploadStoreStub{stored: AssignmentAttachmentInput{OriginalName: "guide.pdf", StorageDisk: "private_local", StoragePath: "course-files/guide.pdf", MIMEType: "application/pdf", SizeBytes: 8, Checksum: strings.Repeat("a", 64), ScanStatus: "ready"}}
	mux := newCurriculumActivityTestMuxWithStore(stub, store)
	course, chapter, item := "20000000-0000-4000-8000-000000000001", "30000000-0000-4000-8000-000000000001", "50000000-0000-4000-8000-000000000001"
	request := newCurriculumUploadRequest(t, "/api/v3/instructor/courses/"+course+"/chapters/"+chapter+"/file-uploads")
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusCreated || stub.upload.Title != "Guide privé" || stub.upload.StoragePath != "course-files/guide.pdf" || !stub.upload.Downloadable || !stub.upload.OnlineViewer || store.deleted != 0 {
		t.Fatalf("private upload failed: %d %s input=%+v deleted=%d", response.Code, response.Body.String(), stub.upload, store.deleted)
	}
	stub.reused = true
	replay := httptest.NewRecorder()
	mux.ServeHTTP(replay, newCurriculumUploadRequest(t, "/api/v3/instructor/courses/"+course+"/chapters/"+chapter+"/file-uploads"))
	if replay.Code != http.StatusOK || store.deleted != 1 {
		t.Fatalf("replayed upload must remove its duplicate physical file: %d deleted=%d", replay.Code, store.deleted)
	}
	stub.reused = false

	update := authorizedCurriculumRequest(http.MethodPatch, "/api/v3/instructor/courses/"+course+"/items/"+item+"/uploaded-file", `{"title":"Guide révisé","description":"Métadonnées","accessibility":"free","downloadable":true,"online_viewer":false,"access_after_days":0,"check_previous_parts":false}`)
	updated := httptest.NewRecorder()
	mux.ServeHTTP(updated, update)
	if updated.Code != http.StatusOK || stub.uploadMeta.Title != "Guide révisé" || stub.uploadMeta.Accessibility != "free" {
		t.Fatalf("uploaded metadata update failed: %d %s", updated.Code, updated.Body.String())
	}
}

func TestCurriculumActivityHandlerManagesPrivateAssignmentResources(t *testing.T) {
	stub := &curriculumActivityRepositoryStub{}
	store := &curriculumUploadStoreStub{stored: AssignmentAttachmentInput{OriginalName: "brief.pdf", StorageDisk: "private_local", StoragePath: "assignment-resources/brief.pdf", MIMEType: "application/pdf", SizeBytes: 9, Checksum: strings.Repeat("c", 64), ScanStatus: "ready"}}
	mux := newCurriculumActivityTestMuxWithStore(stub, store)
	course, assignment, resource := "20000000-0000-4000-8000-000000000001", "30000000-0000-4000-8000-000000000001", "50000000-0000-4000-8000-000000000001"
	path := "/api/v3/instructor/courses/" + course + "/items/" + assignment + "/assignment-resources"
	request := newAssignmentResourceUploadRequest(t, path)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusCreated || stub.assignmentResource.Title != "Cahier des charges" || stub.assignmentResource.StoragePath != "assignment-resources/brief.pdf" || store.deleted != 0 {
		t.Fatalf("assignment resource upload failed: %d %s input=%+v deleted=%d", response.Code, response.Body.String(), stub.assignmentResource, store.deleted)
	}
	stub.reused = true
	replay := httptest.NewRecorder()
	mux.ServeHTTP(replay, newAssignmentResourceUploadRequest(t, path))
	if replay.Code != http.StatusOK || store.deleted != 1 {
		t.Fatalf("replayed assignment upload must remove duplicate: %d deleted=%d", replay.Code, store.deleted)
	}
	stub.reused = false

	updatePath := path + "/" + resource
	updated := httptest.NewRecorder()
	mux.ServeHTTP(updated, authorizedCurriculumRequest(http.MethodPatch, updatePath, `{"title":"Brief révisé"}`))
	if updated.Code != http.StatusOK || stub.assignmentResourceMeta.Title != "Brief révisé" {
		t.Fatalf("assignment resource metadata update failed: %d %s", updated.Code, updated.Body.String())
	}
	moved := httptest.NewRecorder()
	mux.ServeHTTP(moved, authorizedCurriculumRequest(http.MethodPost, updatePath+"/move", `{"direction":"up"}`))
	if moved.Code != http.StatusOK || stub.assignmentResourceMove.Direction != "up" {
		t.Fatalf("assignment resource move failed: %d %s", moved.Code, moved.Body.String())
	}
	archived := httptest.NewRecorder()
	mux.ServeHTTP(archived, authorizedCurriculumRequest(http.MethodDelete, updatePath, ""))
	if archived.Code != http.StatusOK {
		t.Fatalf("assignment resource archive failed: %d %s", archived.Code, archived.Body.String())
	}
}

func newCurriculumUploadRequest(t *testing.T, path string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	for name, value := range map[string]string{"title": "Guide privé", "description": "Document protégé", "accessibility": "paid", "downloadable": "true", "online_viewer": "true", "access_after_days": "2", "check_previous_parts": "true"} {
		if err := form.WriteField(name, value); err != nil {
			t.Fatal(err)
		}
	}
	part, err := form.CreateFormFile("file", "guide.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("%PDF-1.7")); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, path, &body)
	request.Header.Set("Content-Type", form.FormDataContentType())
	request.Header.Set("Idempotency-Key", "40000000-0000-4000-8000-000000000001")
	request.Header.Set("X-CSRF-Token", "csrf-token")
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	return request
}

func newAssignmentResourceUploadRequest(t *testing.T, path string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	if err := form.WriteField("title", "Cahier des charges"); err != nil {
		t.Fatal(err)
	}
	part, err := form.CreateFormFile("file", "brief.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("%PDF-1.7")); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, path, &body)
	request.Header.Set("Content-Type", form.FormDataContentType())
	request.Header.Set("Idempotency-Key", "60000000-0000-4000-8000-000000000001")
	request.Header.Set("X-CSRF-Token", "csrf-token")
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	return request
}

func TestCurriculumActivityHandlerValidatesEveryActivity(t *testing.T) {
	stub := &curriculumActivityRepositoryStub{}
	mux := newCurriculumActivityTestMux(stub)
	course, chapter := "20000000-0000-4000-8000-000000000001", "30000000-0000-4000-8000-000000000001"
	tests := []struct {
		name, suffix, body string
		assertion          func() bool
	}{
		{"file", "files", `{"title":"Guide externe","description":"Documentation","external_url":"https://docs.example.test/guide","accessibility":"paid","downloadable":true,"online_viewer":false,"access_after_days":1,"check_previous_parts":true}`, func() bool {
			return stub.file.ExternalURL == "https://docs.example.test/guide" && stub.file.Downloadable
		}},
		{"session", "sessions", `{"title":"Atelier direct","description":"Session pratique","provider":"jitsi","scheduled_at":"2026-10-12T08:00:00Z","duration_minutes":60,"access_after_days":0,"check_previous_parts":false,"attendance_enabled":true,"extra_join_minutes":15,"join_before_minutes":10,"join_url":"https://meet.example.test/private","remove_join_url":false}`, func() bool {
			return stub.session.Provider == "jitsi" && stub.session.AttendanceEnabled && stub.session.ScheduledAt != nil
		}},
		{"quiz", "quizzes", `{"title":"Quiz final","description":"Validation","time_limit_minutes":30,"attempt_limit":2,"pass_mark":12,"total_mark":20,"expiry_days":30,"certificate_enabled":true,"randomize_questions":true,"display_question_count":5,"display_limited_questions":true}`, func() bool { return stub.quiz.TotalMark == 20 && stub.quiz.DisplayLimitedQuestions }},
		{"assignment", "assignments", `{"title":"Projet final","description":"Livrable","grade":20,"pass_grade":10,"attempt_limit":2,"deadline_days":14,"access_after_days":2,"check_previous_parts":true}`, func() bool { return stub.assignment.Grade == 20 && stub.assignment.CheckPreviousParts }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := authorizedCurriculumRequest(http.MethodPost, "/api/v3/instructor/courses/"+course+"/chapters/"+chapter+"/"+test.suffix, test.body)
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, request)
			if response.Code != http.StatusCreated || !test.assertion() {
				t.Fatalf("activity failed: %d %s", response.Code, response.Body.String())
			}
		})
	}
}

func TestCurriculumActivityHandlerRejectsUnsafeAndInconsistentInputs(t *testing.T) {
	stub := &curriculumActivityRepositoryStub{}
	mux := newCurriculumActivityTestMux(stub)
	base := "/api/v3/instructor/courses/20000000-0000-4000-8000-000000000001/chapters/30000000-0000-4000-8000-000000000001/"
	invalid := []struct{ suffix, body string }{
		{"files", `{"title":"Guide","external_url":"javascript:alert(1)","accessibility":"paid","downloadable":true,"online_viewer":false,"access_after_days":0,"check_previous_parts":false}`},
		{"sessions", `{"title":"Direct","provider":"INVALID PROVIDER","duration_minutes":60,"access_after_days":0,"extra_join_minutes":0,"join_before_minutes":15,"join_url":"https://meet.example.test/room"}`},
		{"quizzes", `{"title":"Quiz","pass_mark":21,"total_mark":20,"certificate_enabled":false,"randomize_questions":false,"display_limited_questions":false}`},
		{"assignments", `{"title":"Devoir","grade":10,"pass_grade":11,"access_after_days":0,"check_previous_parts":false}`},
	}
	for _, test := range invalid {
		request := authorizedCurriculumRequest(http.MethodPost, base+test.suffix, test.body)
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		if response.Code != http.StatusUnprocessableEntity {
			t.Fatalf("%s expected 422, got %d: %s", test.suffix, response.Code, response.Body.String())
		}
	}
}

func TestCurriculumActivityHandlerRequiresCSRF(t *testing.T) {
	stub := &curriculumActivityRepositoryStub{}
	mux := newCurriculumActivityTestMux(stub)
	request := httptest.NewRequest(http.MethodPost, "/api/v3/instructor/courses/20000000-0000-4000-8000-000000000001/chapters/30000000-0000-4000-8000-000000000001/files", strings.NewReader(`{"title":"Guide","description":"","external_url":"https://docs.example.test/guide","accessibility":"paid","downloadable":true,"online_viewer":false,"access_after_days":0,"check_previous_parts":false}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Idempotency-Key", "40000000-0000-4000-8000-000000000001")
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden || stub.file.Title != "" {
		t.Fatalf("expected CSRF rejection, got %d", response.Code)
	}
}
