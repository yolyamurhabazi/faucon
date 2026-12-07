package learning

import (
	"context"
	"errors"
	"time"
)

const (
	defaultPageSize = 12
	maximumPageSize = 48
)

var (
	ErrNotFound               = errors.New("course not found")
	ErrAccessDenied           = errors.New("course access denied")
	ErrItemInvalid            = errors.New("course item cannot be completed manually")
	ErrQuizCannotStart        = errors.New("quiz cannot be started")
	ErrQuizAttemptNotFound    = errors.New("quiz attempt not found")
	ErrQuizAttemptExpired     = errors.New("quiz attempt expired")
	ErrQuizAttemptClosed      = errors.New("quiz attempt already closed")
	ErrQuizSubmissionInvalid  = errors.New("quiz submission invalid")
	ErrQuizReviewNotFound     = errors.New("quiz review not found")
	ErrQuizReviewGrade        = errors.New("quiz review grade invalid")
	ErrQuizReviewIdempotency  = errors.New("quiz review idempotency key reused with another payload")
	ErrCertificateNotFound    = errors.New("certificate not found")
	ErrAssignmentDeadline     = errors.New("assignment deadline passed")
	ErrAssignmentLimit        = errors.New("assignment attempt limit reached")
	ErrAssignmentPassed       = errors.New("assignment already passed")
	ErrAssignmentNotFound     = errors.New("assignment attempt not found")
	ErrAssignmentGrade        = errors.New("assignment grade invalid")
	ErrAssignmentIdempotency  = errors.New("assignment idempotency key reused with another payload")
	ErrAssignmentAttachment   = errors.New("assignment attachment not found")
	ErrCourseFileNotFound     = errors.New("course file not found")
	ErrCourseFileUnavailable  = errors.New("course file unavailable")
	ErrLegacyItemNotFound     = errors.New("legacy learning item not found")
	ErrLiveSessionNotFound    = errors.New("live session not found")
	ErrLiveSessionClosed      = errors.New("live session is outside its join window")
	ErrLiveSessionUnavailable = errors.New("live session destination unavailable")
	ErrPersonalNoteNotFound   = errors.New("personal note not found")
	ErrPersonalNoteInvalid    = errors.New("personal note invalid")
	ErrEnrollmentNotFound     = errors.New("enrollment not found")
	ErrEnrollmentExists       = errors.New("active enrollment already exists")
	ErrEnrollmentOwner        = errors.New("course owner cannot be enrolled")
	ErrEnrollmentInvalid      = errors.New("enrollment mutation invalid")
	ErrEnrollmentIdempotency  = errors.New("enrollment idempotency key reused with another payload")
	ErrFreeEnrollmentPaid     = errors.New("course requires payment")
	ErrFreeEnrollmentClosed   = errors.New("course enrollment is closed")
	ErrFreeEnrollmentCapacity = errors.New("course capacity reached")
	ErrFreeEnrollmentRequired = errors.New("required course prerequisite missing")
)

type CatalogQuery struct {
	Search   string
	Category string
	Type     string
	Pricing  string
	Sort     string
	Locale   string
	Page     int
	PerPage  int
}

type PageMetadata struct {
	CurrentPage int `json:"current_page"`
	LastPage    int `json:"last_page"`
	PerPage     int `json:"per_page"`
	Total       int `json:"total"`
}

type CatalogPage struct {
	Items []Course
	Page  PageMetadata
}

type Teacher struct {
	PublicID    string `json:"public_id"`
	DisplayName string `json:"display_name"`
	Username    string `json:"username,omitempty"`
}

type Category struct {
	PublicID    string `json:"public_id"`
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	Subtitle    string `json:"subtitle,omitempty"`
	CoverImage  string `json:"cover_image,omitempty"`
	CourseCount int    `json:"course_count"`
}

type CourseCounters struct {
	Chapters int `json:"chapters"`
	Items    int `json:"items"`
	Sales    int `json:"sales"`
}

type Course struct {
	PublicID        string               `json:"public_id"`
	Slug            string               `json:"slug"`
	Type            string               `json:"type"`
	Title           string               `json:"title"`
	Summary         string               `json:"summary,omitempty"`
	Description     string               `json:"description,omitempty"`
	SEODescription  string               `json:"seo_description,omitempty"`
	Thumbnail       string               `json:"thumbnail,omitempty"`
	CoverImage      string               `json:"cover_image,omitempty"`
	DurationMinutes int                  `json:"duration_minutes"`
	Capacity        *int                 `json:"capacity,omitempty"`
	StartsAt        *time.Time           `json:"starts_at,omitempty"`
	PriceMinor      int64                `json:"price_minor"`
	Currency        string               `json:"currency"`
	Certificate     bool                 `json:"certificate"`
	Support         bool                 `json:"support"`
	Forum           bool                 `json:"forum"`
	Downloadable    bool                 `json:"downloadable"`
	Teacher         Teacher              `json:"teacher"`
	Category        *Category            `json:"category,omitempty"`
	Counters        CourseCounters       `json:"counters"`
	CreatedAt       time.Time            `json:"created_at"`
	UpdatedAt       time.Time            `json:"updated_at"`
	CanonicalPath   string               `json:"canonical_path"`
	Chapters        []Chapter            `json:"chapters,omitempty"`
	Prerequisites   []CoursePrerequisite `json:"prerequisites,omitempty"`
}

type CoursePrerequisite struct {
	PublicID      string `json:"public_id"`
	Slug          string `json:"slug"`
	Title         string `json:"title"`
	Required      bool   `json:"required"`
	CanonicalPath string `json:"canonical_path"`
}

type Chapter struct {
	PublicID          string        `json:"public_id"`
	Title             string        `json:"title"`
	DisplayOrder      int           `json:"display_order"`
	RequireAllContent bool          `json:"require_all_contents"`
	Items             []ChapterItem `json:"items"`
}

type ChapterItem struct {
	PublicID     string `json:"public_id"`
	Type         string `json:"type"`
	DisplayOrder int    `json:"display_order"`
}

type EnrollmentSummary struct {
	CoursePublicID  string              `json:"course_public_id"`
	Slug            string              `json:"slug"`
	Title           string              `json:"title"`
	Summary         string              `json:"summary,omitempty"`
	Thumbnail       string              `json:"thumbnail,omitempty"`
	ProgressPercent float64             `json:"progress_percent"`
	CompletedItems  int                 `json:"completed_items"`
	TotalItems      int                 `json:"total_items"`
	AccessGrantedAt time.Time           `json:"access_granted_at"`
	AccessExpiresAt *time.Time          `json:"access_expires_at,omitempty"`
	LastViewedItem  string              `json:"last_viewed_item,omitempty"`
	Certificate     *CertificateSummary `json:"certificate,omitempty"`
}

type LearningView struct {
	Course          Course               `json:"course"`
	Enrollment      EnrollmentAccess     `json:"enrollment"`
	ProgressPercent float64              `json:"progress_percent"`
	CompletedItems  int                  `json:"completed_items"`
	TotalItems      int                  `json:"total_items"`
	Chapters        []LearningChapter    `json:"chapters"`
	Certificates    []CertificateSummary `json:"certificates"`
}

type EnrollmentAccess struct {
	PublicID       string     `json:"public_id"`
	Status         string     `json:"status"`
	GrantedAt      time.Time  `json:"granted_at"`
	ExpiresAt      *time.Time `json:"expires_at,omitempty"`
	LastViewedItem string     `json:"last_viewed_item,omitempty"`
}

type FreeEnrollmentResult struct {
	Enrollment   EnrollmentAccess `json:"enrollment"`
	LearningPath string           `json:"learning_path"`
}

type LearningChapter struct {
	PublicID          string         `json:"public_id"`
	Title             string         `json:"title"`
	DisplayOrder      int            `json:"display_order"`
	RequireAllContent bool           `json:"require_all_contents"`
	Items             []LearningItem `json:"items"`
}

type LearningItem struct {
	PublicID     string         `json:"public_id"`
	Type         string         `json:"type"`
	Title        string         `json:"title"`
	Summary      string         `json:"summary,omitempty"`
	ContentText  string         `json:"content_text,omitempty"`
	DisplayOrder int            `json:"display_order"`
	Completed    bool           `json:"completed"`
	Metadata     map[string]any `json:"metadata,omitempty"`
}

// LegacyLearningItemReference is the minimal, authorized bridge from an old
// numeric Laravel resource identifier to the canonical learning workspace.
// Storage details and unpublished curriculum data must never be added here.
type LegacyLearningItemReference struct {
	CoursePublicID string `json:"course_public_id"`
	CourseSlug     string `json:"course_slug"`
	ItemPublicID   string `json:"item_public_id"`
	ItemType       string `json:"item_type"`
}

type CompletionResult struct {
	ItemPublicID   string               `json:"item_public_id"`
	Completed      bool                 `json:"completed"`
	CompletedItems int                  `json:"completed_items"`
	TotalItems     int                  `json:"total_items"`
	Progress       float64              `json:"progress_percent"`
	Certificates   []CertificateSummary `json:"certificates,omitempty"`
}

type LiveSessionOverview struct {
	SessionPublicID   string     `json:"session_public_id"`
	CoursePublicID    string     `json:"course_public_id"`
	CourseSlug        string     `json:"course_slug"`
	Title             string     `json:"title"`
	Description       string     `json:"description,omitempty"`
	Provider          string     `json:"provider,omitempty"`
	ScheduledAt       *time.Time `json:"scheduled_at,omitempty"`
	DurationMinutes   int        `json:"duration_minutes"`
	JoinOpensAt       *time.Time `json:"join_opens_at,omitempty"`
	JoinClosesAt      *time.Time `json:"join_closes_at,omitempty"`
	Status            string     `json:"status"`
	AccessAvailable   bool       `json:"access_available"`
	Joinable          bool       `json:"joinable"`
	JoinPath          string     `json:"join_path,omitempty"`
	AttendanceEnabled bool       `json:"attendance_enabled"`
	AttendanceStatus  string     `json:"attendance_status,omitempty"`
}

type LiveSessionJoin struct {
	RedirectURL        string `json:"redirect_url"`
	AttendanceRecorded bool   `json:"attendance_recorded"`
}

type PersonalNote struct {
	PublicID               string    `json:"public_id"`
	CoursePublicID         string    `json:"course_public_id"`
	ItemPublicID           string    `json:"item_public_id"`
	Body                   string    `json:"body"`
	AttachmentName         string    `json:"attachment_name,omitempty"`
	AttachmentMIME         string    `json:"attachment_mime,omitempty"`
	AttachmentSizeBytes    int64     `json:"attachment_size_bytes,omitempty"`
	AttachmentReady        bool      `json:"attachment_ready"`
	AttachmentDownloadPath string    `json:"attachment_download_path,omitempty"`
	CreatedAt              time.Time `json:"created_at"`
	UpdatedAt              time.Time `json:"updated_at"`
}

type PersonalNoteInput struct {
	Body             string
	Attachment       *AssignmentAttachmentInput
	RemoveAttachment bool
}

type PersonalNoteMutationResult struct {
	Note               PersonalNote
	PreviousAttachment *AssignmentAttachmentInput
}

type CertificateSummary struct {
	PublicID         string     `json:"public_id"`
	VerificationCode string     `json:"verification_code"`
	Kind             string     `json:"kind"`
	Status           string     `json:"status"`
	Title            string     `json:"title"`
	LearnerName      string     `json:"learner_name"`
	IssuerName       string     `json:"issuer_name"`
	CoursePublicID   string     `json:"course_public_id,omitempty"`
	CourseSlug       string     `json:"course_slug,omitempty"`
	QuizPublicID     string     `json:"quiz_public_id,omitempty"`
	Grade            *float64   `json:"grade,omitempty"`
	IssuedAt         time.Time  `json:"issued_at"`
	RevokedAt        *time.Time `json:"revoked_at,omitempty"`
	RevocationReason string     `json:"revocation_reason,omitempty"`
	VerificationPath string     `json:"verification_path"`
	PrintPath        string     `json:"print_path"`
}

type CertificatePage struct {
	Items []CertificateSummary
	Page  PageMetadata
}

type CertificateQuery struct {
	Kind    string
	Status  string
	Search  string
	Page    int
	PerPage int
}

type CertificateRepository interface {
	ListCertificates(context.Context, string, CertificateQuery) (CertificatePage, error)
	FindCertificate(context.Context, string) (CertificateSummary, error)
}

type QuizOverview struct {
	QuizPublicID      string              `json:"quiz_public_id"`
	CoursePublicID    string              `json:"course_public_id"`
	CourseSlug        string              `json:"course_slug"`
	Title             string              `json:"title"`
	Description       string              `json:"description,omitempty"`
	QuestionCount     int                 `json:"question_count"`
	TimeLimitMinutes  *int                `json:"time_limit_minutes,omitempty"`
	AttemptLimit      *int                `json:"attempt_limit,omitempty"`
	AttemptsUsed      int                 `json:"attempts_used"`
	AttemptsRemaining *int                `json:"attempts_remaining,omitempty"`
	PassMark          float64             `json:"pass_mark"`
	TotalMark         float64             `json:"total_mark"`
	CanStart          bool                `json:"can_start"`
	AccessExpired     bool                `json:"access_expired"`
	Passed            bool                `json:"passed"`
	ActiveAttemptID   string              `json:"active_attempt_id,omitempty"`
	LatestAttempt     *QuizAttemptSummary `json:"latest_attempt,omitempty"`
}

type QuizAttemptSummary struct {
	PublicID      string     `json:"public_id"`
	AttemptNumber int        `json:"attempt_number"`
	Status        string     `json:"status"`
	Grade         *float64   `json:"grade,omitempty"`
	StartedAt     time.Time  `json:"started_at"`
	ExpiresAt     *time.Time `json:"expires_at,omitempty"`
	SubmittedAt   *time.Time `json:"submitted_at,omitempty"`
}

type QuizAnswerChoice struct {
	PublicID string `json:"public_id"`
	Title    string `json:"title"`
	Image    string `json:"image,omitempty"`
}

type QuizQuestionResult struct {
	SelectedAnswerID string   `json:"selected_answer_id,omitempty"`
	WrittenAnswer    string   `json:"written_answer,omitempty"`
	Correct          *bool    `json:"correct,omitempty"`
	AwardedGrade     *float64 `json:"awarded_grade,omitempty"`
	Feedback         string   `json:"feedback,omitempty"`
	CorrectText      string   `json:"correct_text,omitempty"`
}

type QuizQuestion struct {
	PublicID     string              `json:"public_id"`
	Type         string              `json:"type"`
	Title        string              `json:"title"`
	Grade        float64             `json:"grade"`
	Image        string              `json:"image,omitempty"`
	Video        string              `json:"video,omitempty"`
	DisplayOrder int                 `json:"display_order"`
	Answers      []QuizAnswerChoice  `json:"answers"`
	Result       *QuizQuestionResult `json:"result,omitempty"`
}

type QuizAttempt struct {
	Quiz             QuizOverview       `json:"quiz"`
	Attempt          QuizAttemptSummary `json:"attempt"`
	Questions        []QuizQuestion     `json:"questions"`
	SecondsRemaining *int               `json:"seconds_remaining,omitempty"`
	Progress         *CompletionResult  `json:"progress,omitempty"`
}

type QuizAnswerInput struct {
	QuestionPublicID string `json:"question_public_id"`
	AnswerPublicID   string `json:"answer_public_id,omitempty"`
	WrittenAnswer    string `json:"written_answer,omitempty"`
}

type QuizSubmission struct {
	Answers []QuizAnswerInput `json:"answers"`
}

type QuizReviewQuery struct {
	Status  string
	Search  string
	Locale  string
	Page    int
	PerPage int
}

type QuizReviewItem struct {
	AttemptPublicID string     `json:"attempt_public_id"`
	QuizPublicID    string     `json:"quiz_public_id"`
	CoursePublicID  string     `json:"course_public_id"`
	CourseSlug      string     `json:"course_slug"`
	CourseTitle     string     `json:"course_title"`
	QuizTitle       string     `json:"quiz_title"`
	LearnerPublicID string     `json:"learner_public_id"`
	LearnerName     string     `json:"learner_name"`
	Status          string     `json:"status"`
	Grade           *float64   `json:"grade,omitempty"`
	PendingAnswers  int        `json:"pending_answers"`
	SubmittedAt     *time.Time `json:"submitted_at,omitempty"`
	ReviewedAt      *time.Time `json:"reviewed_at,omitempty"`
}

type QuizReviewQuestion struct {
	QuestionPublicID string     `json:"question_public_id"`
	Title            string     `json:"title"`
	WrittenAnswer    string     `json:"written_answer"`
	MaximumGrade     float64    `json:"maximum_grade"`
	AwardedGrade     *float64   `json:"awarded_grade,omitempty"`
	Feedback         string     `json:"feedback,omitempty"`
	ReviewedAt       *time.Time `json:"reviewed_at,omitempty"`
}

type QuizReviewDetail struct {
	QuizReviewItem
	PassMark  float64              `json:"pass_mark"`
	TotalMark float64              `json:"total_mark"`
	Questions []QuizReviewQuestion `json:"questions"`
}

type QuizAnswerGrade struct {
	Grade    float64 `json:"grade"`
	Feedback string  `json:"feedback,omitempty"`
}

type QuizReviewPage struct {
	Items []QuizReviewItem
	Page  PageMetadata
}

type AssignmentMessage struct {
	PublicID        string    `json:"public_id"`
	SenderPublicID  string    `json:"sender_public_id"`
	SenderName      string    `json:"sender_name"`
	SenderRole      string    `json:"sender_role"`
	Kind            string    `json:"kind"`
	Message         string    `json:"message,omitempty"`
	AttachmentName  string    `json:"attachment_name,omitempty"`
	AttachmentReady bool      `json:"attachment_ready"`
	AttachmentMIME  string    `json:"attachment_mime,omitempty"`
	AttachmentSize  int64     `json:"attachment_size_bytes,omitempty"`
	DownloadPath    string    `json:"attachment_download_path,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
}

type AssignmentResource struct {
	PublicID     string    `json:"public_id"`
	Title        string    `json:"title"`
	OriginalName string    `json:"original_name"`
	MIMEType     string    `json:"mime_type,omitempty"`
	SizeBytes    int64     `json:"size_bytes,omitempty"`
	Ready        bool      `json:"ready"`
	DownloadPath string    `json:"download_path,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

type AssignmentAttachmentInput struct {
	Title        string
	OriginalName string
	StorageDisk  string
	StoragePath  string
	MIMEType     string
	SizeBytes    int64
	Checksum     string
	ScanStatus   string
	Persisted    bool
}

type AssignmentAttachmentDownload struct {
	OriginalName string
	StorageDisk  string
	StoragePath  string
	MIMEType     string
	SizeBytes    int64
}

type CourseFileDownload struct {
	OriginalName string
	StorageDisk  string
	StoragePath  string
	ExternalURL  string
	MIMEType     string
	SizeBytes    int64
}

type AssignmentOverview struct {
	AssignmentPublicID string               `json:"assignment_public_id"`
	CoursePublicID     string               `json:"course_public_id"`
	CourseSlug         string               `json:"course_slug"`
	Title              string               `json:"title"`
	Description        string               `json:"description,omitempty"`
	MaximumGrade       float64              `json:"maximum_grade"`
	PassGrade          float64              `json:"pass_grade"`
	AttemptLimit       *int                 `json:"attempt_limit,omitempty"`
	AttemptsUsed       int                  `json:"attempts_used"`
	AttemptsRemaining  *int                 `json:"attempts_remaining,omitempty"`
	DeadlineAt         *time.Time           `json:"deadline_at,omitempty"`
	DeadlineExpired    bool                 `json:"deadline_expired"`
	AttemptPublicID    string               `json:"attempt_public_id,omitempty"`
	Status             string               `json:"status"`
	Grade              *float64             `json:"grade,omitempty"`
	CanSubmit          bool                 `json:"can_submit"`
	UpdatedAt          *time.Time           `json:"updated_at,omitempty"`
	Messages           []AssignmentMessage  `json:"messages"`
	Resources          []AssignmentResource `json:"resources"`
	Progress           *CompletionResult    `json:"progress,omitempty"`
}

type AssignmentSubmission struct {
	Message    string                     `json:"message"`
	Attachment *AssignmentAttachmentInput `json:"-"`
}

type AssignmentGrade struct {
	Grade    float64 `json:"grade"`
	Feedback string  `json:"feedback,omitempty"`
}

type AssignmentReviewQuery struct {
	Status  string
	Search  string
	Locale  string
	Page    int
	PerPage int
}

type AssignmentReviewItem struct {
	AttemptPublicID    string     `json:"attempt_public_id"`
	AssignmentPublicID string     `json:"assignment_public_id"`
	CoursePublicID     string     `json:"course_public_id"`
	CourseSlug         string     `json:"course_slug"`
	CourseTitle        string     `json:"course_title"`
	AssignmentTitle    string     `json:"assignment_title"`
	LearnerPublicID    string     `json:"learner_public_id"`
	LearnerName        string     `json:"learner_name"`
	Status             string     `json:"status"`
	Grade              *float64   `json:"grade,omitempty"`
	AttemptsUsed       int        `json:"attempts_used"`
	UpdatedAt          time.Time  `json:"updated_at"`
	GradedAt           *time.Time `json:"graded_at,omitempty"`
}

type AssignmentReviewPage struct {
	Items []AssignmentReviewItem
	Page  PageMetadata
}

type CalendarQuery struct {
	From   time.Time
	To     time.Time
	Locale string
}

type LearningCalendarEvent struct {
	PublicID       string     `json:"public_id"`
	Type           string     `json:"type"`
	ResourceID     string     `json:"resource_public_id"`
	CoursePublicID string     `json:"course_public_id"`
	CourseSlug     string     `json:"course_slug"`
	CourseTitle    string     `json:"course_title"`
	Title          string     `json:"title"`
	StartsAt       time.Time  `json:"starts_at"`
	EndsAt         *time.Time `json:"ends_at,omitempty"`
	AllDay         bool       `json:"all_day"`
	Completed      bool       `json:"completed"`
	ActionPath     string     `json:"action_path"`
}

type LearningCalendar struct {
	Events   []LearningCalendarEvent `json:"events"`
	From     time.Time               `json:"from"`
	To       time.Time               `json:"to"`
	Timezone string                  `json:"timezone"`
	Total    int                     `json:"total"`
}

type LearningResultQuery struct {
	Kind    string
	Status  string
	Search  string
	Course  string
	Sort    string
	Locale  string
	Page    int
	PerPage int
}

type LearningResult struct {
	PublicID       string     `json:"public_id"`
	Kind           string     `json:"kind"`
	ResourceID     string     `json:"resource_public_id"`
	CoursePublicID string     `json:"course_public_id"`
	CourseSlug     string     `json:"course_slug"`
	CourseTitle    string     `json:"course_title"`
	Title          string     `json:"title"`
	InstructorName string     `json:"instructor_name"`
	Status         string     `json:"status"`
	Grade          *float64   `json:"grade,omitempty"`
	MaximumGrade   float64    `json:"maximum_grade"`
	PassGrade      float64    `json:"pass_grade"`
	GradePercent   *float64   `json:"grade_percent,omitempty"`
	AttemptNumber  int        `json:"attempt_number"`
	AttemptedAt    time.Time  `json:"attempted_at"`
	CompletedAt    *time.Time `json:"completed_at,omitempty"`
	ActionPath     string     `json:"action_path"`
}

type LearningResultStats struct {
	Total          int      `json:"total"`
	Passed         int      `json:"passed"`
	Failed         int      `json:"failed"`
	Pending        int      `json:"pending"`
	InProgress     int      `json:"in_progress"`
	Expired        int      `json:"expired"`
	AveragePercent *float64 `json:"average_percent,omitempty"`
}

type LearningResultsPage struct {
	Items []LearningResult
	Page  PageMetadata
	Stats LearningResultStats
}

type InstructorCourseReportQuery struct {
	Search       string
	Status       string
	Sort         string
	Locale       string
	Page         int
	PerPage      int
	CanManageAll bool
}

type InstructorCourseReportCourse struct {
	PublicID   string `json:"public_id"`
	Slug       string `json:"slug"`
	Title      string `json:"title"`
	Type       string `json:"type"`
	Status     string `json:"status"`
	ReportPath string `json:"report_path"`
}

type InstructorCourseReportSummary struct {
	LearnersTotal            int      `json:"learners_total"`
	CompletedLearners        int      `json:"completed_learners"`
	InProgressLearners       int      `json:"in_progress_learners"`
	NotStartedLearners       int      `json:"not_started_learners"`
	AverageProgressPercent   float64  `json:"average_progress_percent"`
	LearningMinutes          float64  `json:"learning_minutes"`
	QuizPassed               int      `json:"quiz_passed"`
	QuizFailed               int      `json:"quiz_failed"`
	QuizPending              int      `json:"quiz_pending"`
	QuizAveragePercent       *float64 `json:"quiz_average_percent,omitempty"`
	AssignmentPassed         int      `json:"assignment_passed"`
	AssignmentFailed         int      `json:"assignment_failed"`
	AssignmentPending        int      `json:"assignment_pending"`
	AssignmentAveragePercent *float64 `json:"assignment_average_percent,omitempty"`
	LiveSessionsTotal        int      `json:"live_sessions_total"`
	AttendancePresent        int      `json:"attendance_present"`
	AttendanceLate           int      `json:"attendance_late"`
	AttendanceAbsent         int      `json:"attendance_absent"`
	UniqueAttendees          int      `json:"unique_attendees"`
}

type InstructorCourseMonthlyActivity struct {
	Month   string  `json:"month"`
	Minutes float64 `json:"minutes"`
}

type InstructorCourseLearner struct {
	PublicID           string     `json:"public_id"`
	DisplayName        string     `json:"display_name"`
	EnrollmentStatus   string     `json:"enrollment_status"`
	EnrolledAt         time.Time  `json:"enrolled_at"`
	AccessExpiresAt    *time.Time `json:"access_expires_at,omitempty"`
	CompletedItems     int        `json:"completed_items"`
	TotalItems         int        `json:"total_items"`
	ProgressPercent    float64    `json:"progress_percent"`
	LearningMinutes    float64    `json:"learning_minutes"`
	PassedQuizzes      int        `json:"passed_quizzes"`
	QuizAttempts       int        `json:"quiz_attempts"`
	PassedAssignments  int        `json:"passed_assignments"`
	AssignmentAttempts int        `json:"assignment_attempts"`
	AttendedSessions   int        `json:"attended_sessions"`
	LastActivityAt     *time.Time `json:"last_activity_at,omitempty"`
}

type InstructorCourseReport struct {
	Course          InstructorCourseReportCourse      `json:"course"`
	Summary         InstructorCourseReportSummary     `json:"summary"`
	MonthlyActivity []InstructorCourseMonthlyActivity `json:"monthly_activity"`
	Learners        []InstructorCourseLearner         `json:"learners"`
	Page            PageMetadata                      `json:"pagination"`
}

type InstructorCourseQuery struct {
	Search       string
	Status       string
	Type         string
	Sort         string
	Locale       string
	Page         int
	PerPage      int
	CanManageAll bool
}

type InstructorCourseItem struct {
	PublicID          string    `json:"public_id"`
	Slug              string    `json:"slug"`
	Title             string    `json:"title"`
	Summary           string    `json:"summary,omitempty"`
	Thumbnail         string    `json:"thumbnail,omitempty"`
	Type              string    `json:"type"`
	Status            string    `json:"status"`
	DurationMinutes   int       `json:"duration_minutes"`
	LearnersCount     int       `json:"learners_count"`
	CompletedLearners int       `json:"completed_learners"`
	PendingReviews    int       `json:"pending_reviews"`
	UpdatedAt         time.Time `json:"updated_at"`
	PublicPath        string    `json:"public_path"`
	ReportPath        string    `json:"report_path"`
}

type InstructorCourseListSummary struct {
	TotalCourses         int `json:"total_courses"`
	ActiveCourses        int `json:"active_courses"`
	DraftCourses         int `json:"draft_courses"`
	TotalDurationMinutes int `json:"total_duration_minutes"`
	LearnersTotal        int `json:"learners_total"`
	PendingReviews       int `json:"pending_reviews"`
}

type InstructorCoursePage struct {
	Items   []InstructorCourseItem
	Page    PageMetadata
	Summary InstructorCourseListSummary
}

type AdminEnrollmentQuery struct {
	Search  string
	Status  string
	Source  string
	Course  string
	Locale  string
	Page    int
	PerPage int
}

type AdminEnrollment struct {
	PublicID         string     `json:"public_id"`
	LearnerPublicID  string     `json:"learner_public_id"`
	LearnerName      string     `json:"learner_name"`
	CoursePublicID   string     `json:"course_public_id"`
	CourseSlug       string     `json:"course_slug"`
	CourseTitle      string     `json:"course_title"`
	SourceKind       string     `json:"source_kind"`
	Status           string     `json:"status"`
	AccessGrantedAt  time.Time  `json:"access_granted_at"`
	AccessExpiresAt  *time.Time `json:"access_expires_at,omitempty"`
	RevokedAt        *time.Time `json:"revoked_at,omitempty"`
	RevocationReason string     `json:"revocation_reason,omitempty"`
	UpdatedAt        time.Time  `json:"updated_at"`
	CanRevoke        bool       `json:"can_revoke"`
	CanRestore       bool       `json:"can_restore"`
}

type AdminEnrollmentSummary struct {
	Total   int `json:"total"`
	Active  int `json:"active"`
	Expired int `json:"expired"`
	Revoked int `json:"revoked"`
	Manual  int `json:"manual"`
}

type AdminEnrollmentPage struct {
	Items   []AdminEnrollment
	Page    PageMetadata
	Summary AdminEnrollmentSummary
}

type AdminEnrollmentCreate struct {
	CoursePublicID  string
	LearnerPublicID string
	AccessExpiresAt *time.Time
}

type AdminEnrollmentRevoke struct {
	Reason string
}

type AdminEnrollmentRestore struct {
	AccessExpiresAt *time.Time
}

type AdminEnrollmentAccess struct {
	AccessExpiresAt *time.Time
	Unlimited       bool
}

type EnrollmentOption struct {
	PublicID string `json:"public_id"`
	Label    string `json:"label"`
	Meta     string `json:"meta,omitempty"`
}

type DeliveryRepository interface {
	ListEnrolled(context.Context, string, string) ([]EnrollmentSummary, error)
	ListCalendar(context.Context, string, CalendarQuery) ([]LearningCalendarEvent, error)
	ListResults(context.Context, string, LearningResultQuery) (LearningResultsPage, error)
	ListInstructorCourses(context.Context, string, InstructorCourseQuery) (InstructorCoursePage, error)
	GetInstructorCourseReport(context.Context, string, string, InstructorCourseReportQuery) (InstructorCourseReport, error)
	ListAdminEnrollments(context.Context, AdminEnrollmentQuery) (AdminEnrollmentPage, error)
	ListEnrollmentOptions(context.Context, string, string, string) ([]EnrollmentOption, error)
	CreateManualEnrollment(context.Context, string, string, AdminEnrollmentCreate) (AdminEnrollment, error)
	RevokeEnrollment(context.Context, string, string, string, AdminEnrollmentRevoke) (AdminEnrollment, error)
	RestoreEnrollment(context.Context, string, string, string, AdminEnrollmentRestore) (AdminEnrollment, error)
	UpdateEnrollmentAccess(context.Context, string, string, string, AdminEnrollmentAccess) (AdminEnrollment, error)
	EnrollFreeCourse(context.Context, string, string, string) (FreeEnrollmentResult, error)
	FindLearning(context.Context, string, string, string) (LearningView, error)
	ResolveLegacyLearningItem(context.Context, string, bool, string, string) (LegacyLearningItemReference, error)
	SetCompletion(context.Context, string, string, string, bool) (CompletionResult, error)
	GetQuizOverview(context.Context, string, string, string, string) (QuizOverview, error)
	StartQuizAttempt(context.Context, string, string, string, string) (QuizAttempt, error)
	GetQuizAttempt(context.Context, string, string, string, string, string) (QuizAttempt, error)
	SubmitQuizAttempt(context.Context, string, string, string, string, string, QuizSubmission) (QuizAttempt, error)
	ListQuizReviews(context.Context, string, QuizReviewQuery) (QuizReviewPage, error)
	GetQuizReview(context.Context, string, string, string, string) (QuizReviewDetail, error)
	GradeQuizAnswer(context.Context, string, string, string, string, string, string, QuizAnswerGrade) (QuizReviewDetail, error)
	GetAssignment(context.Context, string, string, string, string) (AssignmentOverview, error)
	SubmitAssignment(context.Context, string, string, string, string, string, AssignmentSubmission) (AssignmentOverview, error)
	GradeAssignment(context.Context, string, string, string, string, string, AssignmentGrade) (AssignmentOverview, error)
	ListAssignmentReviews(context.Context, string, AssignmentReviewQuery) (AssignmentReviewPage, error)
	GetAssignmentReview(context.Context, string, string, string, string) (AssignmentOverview, error)
	GetAssignmentAttachment(context.Context, string, bool, string, string) (AssignmentAttachmentDownload, error)
	GetCourseFile(context.Context, string, bool, string, string) (CourseFileDownload, error)
	GetLiveSession(context.Context, string, bool, string, string, string) (LiveSessionOverview, error)
	JoinLiveSession(context.Context, string, bool, string, string, string) (LiveSessionJoin, error)
	GetPersonalNote(context.Context, string, string, string) (PersonalNote, error)
	SavePersonalNote(context.Context, string, string, string, PersonalNoteInput) (PersonalNoteMutationResult, error)
	DeletePersonalNote(context.Context, string, string, string) (*AssignmentAttachmentInput, error)
	GetPersonalNoteAttachment(context.Context, string, string, string) (AssignmentAttachmentDownload, error)
}

type Repository interface {
	List(context.Context, CatalogQuery) (CatalogPage, error)
	FindPublic(context.Context, string, string) (Course, error)
	Categories(context.Context, string) ([]Category, error)
}
