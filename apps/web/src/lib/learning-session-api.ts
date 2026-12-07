import "server-only";
import { cookies, headers } from "next/headers";
import type { LearningCourse } from "@/lib/learning-api";

export interface LearningItem { public_id: string; type: "file" | "session" | "text_lesson" | "quiz" | "assignment"; title: string; summary?: string; content_text?: string; display_order: number; completed: boolean; metadata?: Record<string, string | number | boolean | null>; }
export interface LearningChapter { public_id: string; title: string; display_order: number; require_all_contents: boolean; items: LearningItem[]; }
export interface LearningCertificate { public_id: string; verification_code: string; kind: "course" | "quiz" | "bundle"; status: "active" | "revoked"; title: string; learner_name: string; issuer_name: string; course_public_id?: string; course_slug?: string; quiz_public_id?: string; grade?: number; issued_at: string; revoked_at?: string; revocation_reason?: string; verification_path: string; print_path: string; }
export interface LearningView { course: LearningCourse; enrollment: { public_id: string; status: string; granted_at: string; expires_at?: string; last_viewed_item?: string }; progress_percent: number; completed_items: number; total_items: number; chapters: LearningChapter[]; certificates: LearningCertificate[]; }
export interface LiveSessionOverview { session_public_id: string; course_public_id: string; course_slug: string; title: string; description?: string; provider?: string; scheduled_at?: string; duration_minutes: number; join_opens_at?: string; join_closes_at?: string; status: "locked" | "unscheduled" | "scheduled" | "joinable" | "ended" | "unavailable"; access_available: boolean; joinable: boolean; join_path?: string; attendance_enabled: boolean; attendance_status?: "present" | "late" | "absent"; }
export interface PersonalNote { public_id: string; course_public_id: string; item_public_id: string; body: string; attachment_name?: string; attachment_mime?: string; attachment_size_bytes?: number; attachment_ready: boolean; attachment_download_path?: string; created_at: string; updated_at: string; }
export type LearningCalendarEventType = "course_start" | "course_access_expiry" | "live_session" | "quiz_expiry" | "assignment_deadline";
export interface LearningCalendarEvent { public_id: string; type: LearningCalendarEventType; resource_public_id: string; course_public_id: string; course_slug: string; course_title: string; title: string; starts_at: string; ends_at?: string; all_day: boolean; completed: boolean; action_path: string; }
export interface LearningCalendar { events: LearningCalendarEvent[]; from: string; to: string; timezone: string; total: number; }
export type LearningResultStatus = "passed" | "failed" | "pending" | "in_progress" | "expired";
export interface LearningResult { public_id: string; kind: "quiz" | "assignment"; resource_public_id: string; course_public_id: string; course_slug: string; course_title: string; title: string; instructor_name: string; status: LearningResultStatus; grade?: number; maximum_grade: number; pass_grade: number; grade_percent?: number; attempt_number: number; attempted_at: string; completed_at?: string; action_path: string; }
export interface LearningResultStats { total: number; passed: number; failed: number; pending: number; in_progress: number; expired: number; average_percent?: number; }
export interface LearningResultsPage { items: LearningResult[]; pagination: { current_page: number; last_page: number; per_page: number; total: number }; stats: LearningResultStats; }
export type InstructorCourseLearnerStatus = "completed" | "in_progress" | "not_started";
export interface InstructorCourseReportSummary { learners_total: number; completed_learners: number; in_progress_learners: number; not_started_learners: number; average_progress_percent: number; learning_minutes: number; quiz_passed: number; quiz_failed: number; quiz_pending: number; quiz_average_percent?: number; assignment_passed: number; assignment_failed: number; assignment_pending: number; assignment_average_percent?: number; live_sessions_total: number; attendance_present: number; attendance_late: number; attendance_absent: number; unique_attendees: number; }
export interface InstructorCourseLearner { public_id: string; display_name: string; enrollment_status: "active" | "completed" | "expired"; enrolled_at: string; access_expires_at?: string; completed_items: number; total_items: number; progress_percent: number; learning_minutes: number; passed_quizzes: number; quiz_attempts: number; passed_assignments: number; assignment_attempts: number; attended_sessions: number; last_activity_at?: string; }
export interface InstructorCourseReport { course: { public_id: string; slug: string; title: string; type: string; status: string; report_path: string }; summary: InstructorCourseReportSummary; monthly_activity: Array<{ month: string; minutes: number }>; learners: InstructorCourseLearner[]; pagination: { current_page: number; last_page: number; per_page: number; total: number }; }
export interface InstructorCourseItem { public_id: string; slug: string; title: string; summary?: string; thumbnail?: string; type: "webinar" | "course" | "text_lesson"; status: "active" | "pending" | "is_draft" | "inactive"; duration_minutes: number; learners_count: number; completed_learners: number; pending_reviews: number; updated_at: string; public_path: string; report_path: string; }
export interface InstructorCourseListSummary { total_courses: number; active_courses: number; draft_courses: number; total_duration_minutes: number; learners_total: number; pending_reviews: number; }
export interface InstructorCoursePage { items: InstructorCourseItem[]; pagination: { current_page: number; last_page: number; per_page: number; total: number }; summary: InstructorCourseListSummary; }
export type CourseAuthoringType = "course" | "webinar" | "text_lesson";
export type CourseAuthoringStatus = "active" | "pending" | "is_draft" | "inactive";
export interface CourseAuthoringCategory { public_id: string; title: string; }
export interface CourseAuthoringOptions { categories: CourseAuthoringCategory[]; currencies: string[]; types: CourseAuthoringType[]; }
export interface CourseAuthoringInput { type: CourseAuthoringType; title: string; summary: string; description: string; seo_description: string; category_id: string; duration_minutes: number; capacity: number | null; access_days: number | null; timezone: string; starts_at: string | null; price_minor: number; currency: string; thumbnail: string; cover_image: string; private: boolean; only_for_students: boolean; certificate: boolean; support: boolean; forum: boolean; downloadable: boolean; waitlist: boolean; }
export interface CourseAuthoringDraft extends Omit<CourseAuthoringInput, "category_id"> { public_id: string; slug: string; status: CourseAuthoringStatus; category?: CourseAuthoringCategory; can_edit: boolean; can_submit: boolean; editor_path: string; public_path: string; created_at: string; updated_at: string; }
export interface CourseAuthoringMutation { course: CourseAuthoringDraft; reused: boolean; }
export interface CurriculumQuizAnswer { public_id: string; title: string; correct: boolean; image?: string; }
export interface CurriculumQuizQuestion { public_id: string; type: "multiple" | "descriptive" | "true_false"; title: string; correct_text?: string; grade: number; negative_grade: number; display_order: number; image?: string; video?: string; answers: CurriculumQuizAnswer[]; }
export interface CurriculumAssignmentResource { public_id: string; title: string; original_name: string; mime_type?: string; size_bytes?: number; scan_status: "pending" | "ready" | "rejected" | "unavailable"; display_order: number; download_path?: string; created_at: string; }
export interface CurriculumItem { public_id: string; type: "text_lesson" | "file" | "session" | "quiz" | "assignment"; title: string; summary?: string; content?: string; status: string; display_order: number; accessibility?: "free" | "paid"; study_time_minutes?: number; access_after_days: number; check_previous_parts: boolean; image?: string; downloadable?: boolean; source_kind?: string; external_url?: string; original_name?: string; mime_type?: string; size_bytes?: number; scan_status?: string; online_viewer?: boolean; provider?: string; scheduled_at?: string; duration_minutes?: number; attendance_enabled?: boolean; extra_join_minutes?: number; join_before_minutes?: number; join_url?: string; time_limit_minutes?: number; attempt_limit?: number; pass_mark?: number; total_mark?: number; expiry_days?: number; certificate_enabled?: boolean; randomize_questions?: boolean; display_question_count?: number; display_limited_questions?: boolean; question_count?: number; questions?: CurriculumQuizQuestion[]; grade?: number; pass_grade?: number; deadline_days?: number; assignment_resources?: CurriculumAssignmentResource[]; editable: boolean; }
export interface CurriculumChapter { public_id: string; title: string; status: "active" | "inactive"; display_order: number; require_all_contents: boolean; items: CurriculumItem[]; }
export interface CourseCurriculum { course_public_id: string; course_title: string; course_status: CourseAuthoringStatus; can_edit: boolean; chapters: CurriculumChapter[]; }
export interface CurriculumMutation { curriculum: CourseCurriculum; reused: boolean; }
export type AdminEnrollmentStatus = "active" | "completed" | "expired" | "revoked";
export type AdminEnrollmentSource = "purchase" | "free" | "manual" | "gift" | "bundle" | "subscription" | "installment";
export interface AdminEnrollment { public_id: string; learner_public_id: string; learner_name: string; course_public_id: string; course_slug: string; course_title: string; source_kind: AdminEnrollmentSource; status: AdminEnrollmentStatus; access_granted_at: string; access_expires_at?: string; revoked_at?: string; revocation_reason?: string; updated_at: string; can_revoke: boolean; can_restore: boolean; }
export interface AdminEnrollmentSummary { total: number; active: number; expired: number; revoked: number; manual: number; }
export interface AdminEnrollmentPage { items: AdminEnrollment[]; pagination: { current_page: number; last_page: number; per_page: number; total: number }; summary: AdminEnrollmentSummary; }
export interface EnrollmentOption { public_id: string; label: string; meta?: string; }
export interface QuizAttemptSummary { public_id: string; attempt_number: number; status: "in_progress" | "waiting" | "passed" | "failed" | "expired"; grade?: number; started_at: string; expires_at?: string; submitted_at?: string; }
export interface QuizOverview { quiz_public_id: string; course_public_id: string; course_slug: string; title: string; description?: string; question_count: number; time_limit_minutes?: number; attempt_limit?: number; attempts_used: number; attempts_remaining?: number; pass_mark: number; total_mark: number; can_start: boolean; access_expired: boolean; passed: boolean; active_attempt_id?: string; latest_attempt?: QuizAttemptSummary; }
export interface QuizQuestionResult { selected_answer_id?: string; written_answer?: string; correct?: boolean; awarded_grade?: number; feedback?: string; correct_text?: string; }
export interface QuizQuestion { public_id: string; type: "multiple" | "descriptive"; title: string; grade: number; image?: string; video?: string; display_order: number; answers: Array<{ public_id: string; title: string; image?: string }>; result?: QuizQuestionResult; }
export interface QuizAttempt { quiz: QuizOverview; attempt: QuizAttemptSummary; questions: QuizQuestion[]; seconds_remaining?: number; progress?: { completed: boolean; progress_percent: number; completed_items: number; total_items: number; certificates?: LearningCertificate[] }; }
export interface QuizReviewItem { attempt_public_id: string; quiz_public_id: string; course_public_id: string; course_slug: string; course_title: string; quiz_title: string; learner_public_id: string; learner_name: string; status: "waiting" | "passed" | "failed"; grade?: number; pending_answers: number; submitted_at?: string; reviewed_at?: string; }
export interface QuizReviewQuestion { question_public_id: string; title: string; written_answer: string; maximum_grade: number; awarded_grade?: number; feedback?: string; reviewed_at?: string; }
export interface QuizReviewDetail extends QuizReviewItem { pass_mark: number; total_mark: number; questions: QuizReviewQuestion[]; }
export interface QuizReviewPage { items: QuizReviewItem[]; pagination: { current_page: number; last_page: number; per_page: number; total: number }; }
export interface AssignmentMessage { public_id: string; sender_public_id: string; sender_name: string; sender_role: "learner" | "instructor"; kind: "learner_submission" | "instructor_feedback" | "comment"; message?: string; attachment_name?: string; attachment_ready: boolean; attachment_mime?: string; attachment_size_bytes?: number; attachment_download_path?: string; created_at: string; }
export interface AssignmentResource { public_id: string; title: string; original_name: string; mime_type?: string; size_bytes?: number; ready: boolean; download_path?: string; created_at: string; }
export interface AssignmentOverview { assignment_public_id: string; course_public_id: string; course_slug: string; title: string; description?: string; maximum_grade: number; pass_grade: number; attempt_limit?: number; attempts_used: number; attempts_remaining?: number; deadline_at?: string; deadline_expired: boolean; attempt_public_id?: string; status: "not_submitted" | "pending" | "passed" | "not_passed"; grade?: number; can_submit: boolean; updated_at?: string; messages: AssignmentMessage[]; resources: AssignmentResource[]; progress?: { completed: boolean; progress_percent: number; completed_items: number; total_items: number; certificates?: LearningCertificate[] }; }
export interface AssignmentReviewItem { attempt_public_id: string; assignment_public_id: string; course_public_id: string; course_slug: string; course_title: string; assignment_title: string; learner_public_id: string; learner_name: string; status: AssignmentOverview["status"]; grade?: number; attempts_used: number; updated_at: string; graded_at?: string; }
export interface AssignmentReviewPage { items: AssignmentReviewItem[]; pagination: { current_page: number; last_page: number; per_page: number; total: number }; }
interface Envelope<T> { success: boolean; data?: T; error?: { code?: string; message?: string }; }

export class LearningSessionError extends Error { constructor(public readonly status: number, message: string) { super(message); } }
const apiBaseURL = process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081";

export async function getLearningView(identifier: string) {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const response = await fetch(`${apiBaseURL}/api/v3/learning/${encodeURIComponent(identifier)}?locale=fr`, { headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" }, cache: "no-store", signal: AbortSignal.timeout(10_000) });
  const payload = (await response.json()) as Envelope<LearningView>;
  if (!response.ok || !payload.success || !payload.data) throw new LearningSessionError(response.status, payload.error?.message ?? "Learning course unavailable");
  return payload.data;
}

export async function getLearningCalendar(from: string, to: string, timezone = "UTC") {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const query = new URLSearchParams({ from, to, timezone, locale: "fr" });
  const response = await fetch(`${apiBaseURL}/api/v3/me/calendar?${query}`, { headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" }, cache: "no-store", signal: AbortSignal.timeout(10_000) });
  const payload = (await response.json()) as Envelope<LearningCalendar>;
  if (!response.ok || !payload.success || !payload.data) throw new LearningSessionError(response.status, payload.error?.message ?? "Learning calendar unavailable");
  return payload.data;
}

export async function getLearningResults(filters: { kind?: string; status?: string; search?: string; course?: string; sort?: string; page?: number } = {}): Promise<LearningResultsPage> {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const query = new URLSearchParams({ locale: "fr", per_page: "12", page: String(filters.page ?? 1) });
  for (const key of ["kind", "status", "search", "course", "sort"] as const) if (filters[key]) query.set(key, filters[key]);
  const response = await fetch(`${apiBaseURL}/api/v3/me/results?${query}`, { headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" }, cache: "no-store", signal: AbortSignal.timeout(10_000) });
  const payload = (await response.json()) as Envelope<LearningResult[]> & { meta?: { pagination?: LearningResultsPage["pagination"]; stats?: LearningResultStats } };
  if (!response.ok || !payload.success || !payload.data || !payload.meta?.pagination || !payload.meta.stats) throw new LearningSessionError(response.status, payload.error?.message ?? "Learning results unavailable");
  return { items: payload.data, pagination: payload.meta.pagination, stats: payload.meta.stats };
}

export async function getInstructorCourseReport(identifier: string, filters: { status?: string; search?: string; sort?: string; page?: number } = {}): Promise<InstructorCourseReport> {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const query = new URLSearchParams({ locale: "fr", per_page: "12", page: String(filters.page ?? 1) });
  for (const key of ["status", "search", "sort"] as const) if (filters[key]) query.set(key, filters[key]);
  const response = await fetch(`${apiBaseURL}/api/v3/instructor/courses/${encodeURIComponent(identifier)}/report?${query}`, { headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" }, cache: "no-store", signal: AbortSignal.timeout(10_000) });
  const payload = (await response.json()) as Envelope<InstructorCourseReport>;
  if (!response.ok || !payload.success || !payload.data) throw new LearningSessionError(response.status, payload.error?.message ?? "Course report unavailable");
  return payload.data;
}

export async function getInstructorCourses(filters: { status?: string; type?: string; search?: string; sort?: string; page?: number } = {}): Promise<InstructorCoursePage> {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const query = new URLSearchParams({ locale: "fr", per_page: "12", page: String(filters.page ?? 1) });
  for (const key of ["status", "type", "search", "sort"] as const) if (filters[key]) query.set(key, filters[key]);
  const response = await fetch(`${apiBaseURL}/api/v3/instructor/courses?${query}`, { headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" }, cache: "no-store", signal: AbortSignal.timeout(10_000) });
  const payload = (await response.json()) as Envelope<InstructorCourseItem[]> & { meta?: { pagination?: InstructorCoursePage["pagination"]; summary?: InstructorCourseListSummary } };
  if (!response.ok || !payload.success || !payload.data || !payload.meta?.pagination || !payload.meta.summary) throw new LearningSessionError(response.status, payload.error?.message ?? "Instructor courses unavailable");
  return { items: payload.data, pagination: payload.meta.pagination, summary: payload.meta.summary };
}

export async function getCourseAuthoringOptions(): Promise<CourseAuthoringOptions> {
  return getPrivateLearningData<CourseAuthoringOptions>("/api/v3/instructor/courses/options?locale=fr", "Course authoring options unavailable");
}

export async function getCourseAuthoringDraft(identifier: string): Promise<CourseAuthoringDraft> {
  return getPrivateLearningData<CourseAuthoringDraft>(`/api/v3/instructor/courses/${encodeURIComponent(identifier)}/editor?locale=fr`, "Course editor unavailable");
}

export async function getCourseCurriculum(identifier: string): Promise<CourseCurriculum> {
  return getPrivateLearningData<CourseCurriculum>(`/api/v3/instructor/courses/${encodeURIComponent(identifier)}/curriculum?locale=fr`, "Course curriculum unavailable");
}

async function getPrivateLearningData<T>(path: string, fallback: string): Promise<T> {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const response = await fetch(`${apiBaseURL}${path}`, { headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" }, cache: "no-store", signal: AbortSignal.timeout(10_000) });
  const payload = (await response.json()) as Envelope<T>;
  if (!response.ok || !payload.success || !payload.data) throw new LearningSessionError(response.status, payload.error?.message ?? fallback);
  return payload.data;
}

export async function getAdminEnrollments(filters: { status?: string; source?: string; search?: string; course?: string; page?: number } = {}): Promise<AdminEnrollmentPage> {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const query = new URLSearchParams({ locale: "fr", per_page: "12", page: String(filters.page ?? 1) });
  for (const key of ["status", "source", "search", "course"] as const) if (filters[key]) query.set(key, filters[key]);
  const response = await fetch(`${apiBaseURL}/api/v3/admin/enrollments?${query}`, { headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" }, cache: "no-store", signal: AbortSignal.timeout(10_000) });
  const payload = (await response.json()) as Envelope<AdminEnrollment[]> & { meta?: { pagination?: AdminEnrollmentPage["pagination"]; summary?: AdminEnrollmentSummary } };
  if (!response.ok || !payload.success || !payload.data || !payload.meta?.pagination || !payload.meta.summary) throw new LearningSessionError(response.status, payload.error?.message ?? "Enrollment administration unavailable");
  return { items: payload.data, pagination: payload.meta.pagination, summary: payload.meta.summary };
}

export async function getAssignmentReviews(status = "pending", search = "", page = 1): Promise<AssignmentReviewPage> {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const query = new URLSearchParams({ locale: "fr", status, search, page: String(page), per_page: "12" });
  const response = await fetch(`${apiBaseURL}/api/v3/instructor/assignments/reviews?${query}`, { headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" }, cache: "no-store", signal: AbortSignal.timeout(10_000) });
  const payload = (await response.json()) as Envelope<AssignmentReviewItem[]> & { meta?: { pagination?: AssignmentReviewPage["pagination"] } };
  if (!response.ok || !payload.success || !payload.data || !payload.meta?.pagination) throw new LearningSessionError(response.status, payload.error?.message ?? "Assignment reviews unavailable");
  return { items: payload.data, pagination: payload.meta.pagination };
}

export async function getQuizReviews(status = "waiting", search = "", page = 1): Promise<QuizReviewPage> {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const query = new URLSearchParams({ locale: "fr", status, search, page: String(page), per_page: "12" });
  const response = await fetch(`${apiBaseURL}/api/v3/instructor/quizzes/reviews?${query}`, { headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" }, cache: "no-store", signal: AbortSignal.timeout(10_000) });
  const payload = (await response.json()) as Envelope<QuizReviewItem[]> & { meta?: { pagination?: QuizReviewPage["pagination"] } };
  if (!response.ok || !payload.success || !payload.data || !payload.meta?.pagination) throw new LearningSessionError(response.status, payload.error?.message ?? "Quiz reviews unavailable");
  return { items: payload.data, pagination: payload.meta.pagination };
}
