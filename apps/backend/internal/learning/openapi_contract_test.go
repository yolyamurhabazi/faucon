package learning

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenAPIContractPublishesLearningProofAndPrivateFileRoutes(t *testing.T) {
	contractPath := filepath.Join("..", "..", "api", "openapi.v3.json")
	raw, err := os.ReadFile(contractPath)
	if err != nil {
		t.Fatalf("read OpenAPI contract: %v", err)
	}
	var contract struct {
		OpenAPI    string                     `json:"openapi"`
		Paths      map[string]json.RawMessage `json:"paths"`
		Components struct {
			Schemas map[string]json.RawMessage `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(raw, &contract); err != nil {
		t.Fatalf("parse OpenAPI contract: %v", err)
	}
	if contract.OpenAPI != "3.1.0" {
		t.Fatalf("unexpected OpenAPI version %q", contract.OpenAPI)
	}
	for _, route := range []string{
		"/api/v3/courses/{identifier}/enroll-free",
		"/api/v3/learning/{identifier}/files/{item}/download",
		"/api/v3/learning/{identifier}/legacy-items/{legacy}",
		"/api/v3/learning/{identifier}/sessions/{item}",
		"/api/v3/learning/{identifier}/sessions/{item}/join",
		"/api/v3/learning/{identifier}/items/{item}/note",
		"/api/v3/learning/{identifier}/notes/{note}/attachment",
		"/api/v3/me/calendar",
		"/api/v3/me/results",
		"/api/v3/instructor/courses",
		"/api/v3/instructor/courses/options",
		"/api/v3/instructor/courses/{identifier}/editor",
		"/api/v3/instructor/courses/{identifier}/submit",
		"/api/v3/instructor/courses/{identifier}/curriculum",
		"/api/v3/instructor/courses/{identifier}/chapters",
		"/api/v3/instructor/courses/{identifier}/chapters/{resource}",
		"/api/v3/instructor/courses/{identifier}/chapters/{resource}/text-lessons",
		"/api/v3/instructor/courses/{identifier}/items/{resource}/text-lesson",
		"/api/v3/instructor/courses/{identifier}/chapters/{resource}/files",
		"/api/v3/instructor/courses/{identifier}/chapters/{resource}/file-uploads",
		"/api/v3/instructor/courses/{identifier}/items/{resource}/file",
		"/api/v3/instructor/courses/{identifier}/items/{resource}/uploaded-file",
		"/api/v3/instructor/courses/{identifier}/chapters/{resource}/sessions",
		"/api/v3/instructor/courses/{identifier}/items/{resource}/session",
		"/api/v3/instructor/courses/{identifier}/chapters/{resource}/quizzes",
		"/api/v3/instructor/courses/{identifier}/items/{resource}/quiz",
		"/api/v3/instructor/courses/{identifier}/items/{resource}/questions",
		"/api/v3/instructor/courses/{identifier}/items/{resource}/questions/{question}",
		"/api/v3/instructor/courses/{identifier}/items/{resource}/questions/reorder",
		"/api/v3/instructor/courses/{identifier}/chapters/{resource}/assignments",
		"/api/v3/instructor/courses/{identifier}/items/{resource}/assignment",
		"/api/v3/instructor/courses/{identifier}/items/{resource}/assignment-resources",
		"/api/v3/instructor/courses/{identifier}/items/{resource}/assignment-resources/{subresource}",
		"/api/v3/instructor/courses/{identifier}/items/{resource}/assignment-resources/{subresource}/move",
		"/api/v3/instructor/courses/{identifier}/curriculum/reorder",
		"/api/v3/instructor/courses/{identifier}/report",
		"/api/v3/admin/enrollments",
		"/api/v3/admin/enrollments/options",
		"/api/v3/admin/enrollments/{identifier}/revoke",
		"/api/v3/admin/enrollments/{identifier}/restore",
		"/api/v3/admin/enrollments/{identifier}/access",
		"/api/v3/learning/{identifier}/assignments/{item}/submissions",
		"/api/v3/assignments/{kind}/{attachment}/attachment",
		"/api/v3/me/certificates",
		"/api/v3/certificates/{code}",
	} {
		if _, ok := contract.Paths[route]; !ok {
			t.Errorf("OpenAPI contract omits %s", route)
		}
	}
	for _, schema := range []string{"CoursePrerequisite", "EnrollmentAccess", "FreeEnrollmentResult", "AssignmentMessage", "AssignmentResource", "AssignmentOverview", "CertificateSummary", "LiveSessionOverview", "LiveSessionJoin", "PersonalNote", "LearningCalendar", "LearningCalendarEvent", "LearningResult", "LearningResultStats", "CourseAuthoringCategory", "CourseAuthoringOptions", "CourseAuthoringInput", "CourseAuthoringDraft", "CourseAuthoringMutation", "CourseCurriculum", "CurriculumChapter", "CurriculumTextLesson", "CurriculumQuizQuestion", "CurriculumQuizAnswer", "CurriculumChapterInput", "CurriculumTextLessonInput", "CurriculumCourseFileInput", "CurriculumUploadedFileMetadataInput", "CurriculumUploadedFileUpload", "CurriculumLiveSessionInput", "CurriculumQuizInput", "CurriculumQuizAnswerInput", "CurriculumQuizQuestionInput", "CurriculumQuizQuestionReorderInput", "CurriculumAssignmentInput", "CurriculumAssignmentResource", "CurriculumAssignmentResourceUpload", "CurriculumAssignmentResourceMetadataInput", "CurriculumAssignmentResourceMoveInput", "CurriculumReorderInput", "CurriculumMutationResult", "InstructorCourseItem", "InstructorCourseListSummary", "InstructorCourseReport", "InstructorCourseReportSummary", "InstructorCourseMonthlyActivity", "InstructorCourseLearner", "AdminEnrollment", "AdminEnrollmentSummary", "EnrollmentOption", "AdminEnrollmentCreate", "AdminEnrollmentRevoke", "AdminEnrollmentRestore", "AdminEnrollmentAccess"} {
		if _, ok := contract.Components.Schemas[schema]; !ok {
			t.Errorf("OpenAPI contract omits schema %s", schema)
		}
	}
}
