-- +goose Up
CREATE TABLE learning.enrollments (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_sale_id bigint UNIQUE,
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    course_id uuid NOT NULL REFERENCES learning.courses(id) ON DELETE RESTRICT,
    source_kind varchar(32) NOT NULL DEFAULT 'purchase',
    status varchar(24) NOT NULL DEFAULT 'active',
    access_granted_at timestamptz NOT NULL,
    access_expires_at timestamptz,
    revoked_at timestamptz,
    completed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK (status IN ('active', 'completed', 'expired', 'revoked')),
    CHECK (source_kind IN ('purchase', 'free', 'manual', 'gift', 'bundle', 'subscription', 'installment')),
    CHECK (access_expires_at IS NULL OR access_expires_at >= access_granted_at)
);

CREATE INDEX learning_enrollments_account_status_idx
    ON learning.enrollments (account_id, status, access_granted_at DESC);
CREATE INDEX learning_enrollments_course_status_idx
    ON learning.enrollments (course_id, status, access_granted_at DESC);
CREATE UNIQUE INDEX learning_enrollments_native_active_idx
    ON learning.enrollments (account_id, course_id, source_kind)
    WHERE legacy_sale_id IS NULL AND status IN ('active', 'completed');

CREATE TABLE learning.text_lessons (
    chapter_item_id uuid PRIMARY KEY REFERENCES learning.chapter_items(id) ON DELETE CASCADE,
    legacy_id bigint NOT NULL UNIQUE,
    creator_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    status varchar(24) NOT NULL DEFAULT 'active',
    accessibility varchar(24),
    study_time_minutes integer CHECK (study_time_minutes IS NULL OR study_time_minutes >= 0),
    access_after_days integer NOT NULL DEFAULT 0 CHECK (access_after_days >= 0),
    check_previous_parts boolean NOT NULL DEFAULT false,
    image text,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL
);

CREATE TABLE learning.text_lesson_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE,
    chapter_item_id uuid NOT NULL REFERENCES learning.text_lessons(chapter_item_id) ON DELETE CASCADE,
    locale varchar(12) NOT NULL,
    title text NOT NULL,
    summary text,
    content_html text,
    UNIQUE (chapter_item_id, locale)
);

CREATE TABLE learning.live_sessions (
    chapter_item_id uuid PRIMARY KEY REFERENCES learning.chapter_items(id) ON DELETE CASCADE,
    legacy_id bigint NOT NULL UNIQUE,
    creator_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    status varchar(24) NOT NULL DEFAULT 'active',
    provider varchar(32),
    scheduled_at timestamptz,
    duration_minutes integer CHECK (duration_minutes IS NULL OR duration_minutes >= 0),
    access_after_days integer NOT NULL DEFAULT 0 CHECK (access_after_days >= 0),
    check_previous_parts boolean NOT NULL DEFAULT false,
    attendance_enabled boolean NOT NULL DEFAULT false,
    extra_join_minutes integer NOT NULL DEFAULT 0 CHECK (extra_join_minutes >= 0),
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    deleted_at timestamptz
);

COMMENT ON TABLE learning.live_sessions IS
    'Learner-safe session metadata. Provider API keys, moderator secrets and host URLs are deliberately excluded.';

CREATE TABLE learning.live_session_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE,
    chapter_item_id uuid NOT NULL REFERENCES learning.live_sessions(chapter_item_id) ON DELETE CASCADE,
    locale varchar(12) NOT NULL,
    title text NOT NULL,
    description text,
    UNIQUE (chapter_item_id, locale)
);

CREATE TABLE learning.quizzes (
    chapter_item_id uuid PRIMARY KEY REFERENCES learning.chapter_items(id) ON DELETE CASCADE,
    legacy_id bigint NOT NULL UNIQUE,
    creator_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    status varchar(24) NOT NULL DEFAULT 'active',
    time_limit_minutes integer CHECK (time_limit_minutes IS NULL OR time_limit_minutes >= 0),
    attempt_limit integer CHECK (attempt_limit IS NULL OR attempt_limit >= 0),
    pass_mark numeric(8,2) NOT NULL DEFAULT 0,
    total_mark numeric(8,2) NOT NULL DEFAULT 0,
    expiry_days integer CHECK (expiry_days IS NULL OR expiry_days >= 0),
    certificate_enabled boolean NOT NULL DEFAULT false,
    randomize_questions boolean NOT NULL DEFAULT false,
    display_question_count integer CHECK (display_question_count IS NULL OR display_question_count >= 0),
    display_limited_questions boolean NOT NULL DEFAULT false,
    icon text,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL
);

CREATE TABLE learning.quiz_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE,
    chapter_item_id uuid NOT NULL REFERENCES learning.quizzes(chapter_item_id) ON DELETE CASCADE,
    locale varchar(12) NOT NULL,
    title text NOT NULL,
    description text,
    UNIQUE (chapter_item_id, locale)
);

CREATE TABLE learning.quiz_questions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE,
    quiz_item_id uuid NOT NULL REFERENCES learning.quizzes(chapter_item_id) ON DELETE CASCADE,
    creator_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    question_type varchar(32) NOT NULL,
    grade numeric(8,2) NOT NULL DEFAULT 0,
    negative_grade numeric(8,2) NOT NULL DEFAULT 0,
    display_order integer NOT NULL DEFAULT 0,
    image text,
    video text,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL
);

CREATE INDEX learning_quiz_questions_order_idx
    ON learning.quiz_questions (quiz_item_id, display_order, id);

CREATE TABLE learning.quiz_question_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE,
    question_id uuid NOT NULL REFERENCES learning.quiz_questions(id) ON DELETE CASCADE,
    locale varchar(12) NOT NULL,
    title text NOT NULL,
    correct_text text,
    UNIQUE (question_id, locale)
);

CREATE TABLE learning.quiz_answers (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE,
    question_id uuid NOT NULL REFERENCES learning.quiz_questions(id) ON DELETE CASCADE,
    creator_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    is_correct boolean NOT NULL DEFAULT false,
    image text,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL
);

CREATE TABLE learning.quiz_answer_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE,
    answer_id uuid NOT NULL REFERENCES learning.quiz_answers(id) ON DELETE CASCADE,
    locale varchar(12) NOT NULL,
    title text NOT NULL,
    UNIQUE (answer_id, locale)
);

CREATE TABLE learning.assignments (
    chapter_item_id uuid PRIMARY KEY REFERENCES learning.chapter_items(id) ON DELETE CASCADE,
    legacy_id bigint NOT NULL UNIQUE,
    creator_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    status varchar(24) NOT NULL DEFAULT 'active',
    grade numeric(8,2) NOT NULL DEFAULT 0,
    pass_grade numeric(8,2) NOT NULL DEFAULT 0,
    attempt_limit integer CHECK (attempt_limit IS NULL OR attempt_limit >= 0),
    deadline_days integer CHECK (deadline_days IS NULL OR deadline_days >= 0),
    access_after_days integer NOT NULL DEFAULT 0 CHECK (access_after_days >= 0),
    check_previous_parts boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL
);

CREATE TABLE learning.assignment_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE,
    chapter_item_id uuid NOT NULL REFERENCES learning.assignments(chapter_item_id) ON DELETE CASCADE,
    locale varchar(12) NOT NULL,
    title text NOT NULL,
    description text,
    UNIQUE (chapter_item_id, locale)
);

CREATE TABLE learning.quiz_attempts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE,
    quiz_item_id uuid NOT NULL REFERENCES learning.quizzes(chapter_item_id) ON DELETE RESTRICT,
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    status varchar(24) NOT NULL,
    user_grade numeric(8,2),
    result_payload jsonb,
    submitted_at timestamptz NOT NULL
);

CREATE INDEX learning_quiz_attempts_account_idx
    ON learning.quiz_attempts (account_id, quiz_item_id, submitted_at DESC);

CREATE TABLE learning.assignment_attempts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE,
    assignment_item_id uuid NOT NULL REFERENCES learning.assignments(chapter_item_id) ON DELETE RESTRICT,
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    instructor_id uuid REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    status varchar(32) NOT NULL,
    grade numeric(8,2),
    submitted_at timestamptz NOT NULL
);

CREATE INDEX learning_assignment_attempts_account_idx
    ON learning.assignment_attempts (account_id, assignment_item_id, submitted_at DESC);

CREATE TABLE learning.item_completions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    chapter_item_id uuid NOT NULL REFERENCES learning.chapter_items(id) ON DELETE RESTRICT,
    source_kind varchar(24) NOT NULL,
    legacy_source_id bigint,
    completed_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (account_id, chapter_item_id),
    CHECK (source_kind IN ('manual', 'quiz_passed', 'assignment_passed', 'system'))
);

CREATE INDEX learning_item_completions_account_idx
    ON learning.item_completions (account_id, completed_at DESC);

CREATE TABLE learning.last_views (
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE CASCADE,
    course_id uuid NOT NULL REFERENCES learning.courses(id) ON DELETE CASCADE,
    chapter_item_id uuid NOT NULL REFERENCES learning.chapter_items(id) ON DELETE CASCADE,
    viewed_at timestamptz NOT NULL,
    PRIMARY KEY (account_id, course_id)
);

CREATE TABLE learning.activity_sessions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE,
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    course_id uuid NOT NULL REFERENCES learning.courses(id) ON DELETE RESTRICT,
    page text,
    entered_at timestamptz,
    exited_at timestamptz,
    seconds_spent integer NOT NULL DEFAULT 0 CHECK (seconds_spent >= 0),
    CHECK (exited_at IS NULL OR entered_at IS NULL OR exited_at >= entered_at)
);

CREATE INDEX learning_activity_sessions_account_course_idx
    ON learning.activity_sessions (account_id, course_id, entered_at DESC);

REVOKE ALL ON ALL TABLES IN SCHEMA learning FROM PUBLIC;

-- +goose Down
DROP TABLE IF EXISTS learning.activity_sessions;
DROP TABLE IF EXISTS learning.last_views;
DROP TABLE IF EXISTS learning.item_completions;
DROP TABLE IF EXISTS learning.assignment_attempts;
DROP TABLE IF EXISTS learning.quiz_attempts;
DROP TABLE IF EXISTS learning.assignment_translations;
DROP TABLE IF EXISTS learning.assignments;
DROP TABLE IF EXISTS learning.quiz_answer_translations;
DROP TABLE IF EXISTS learning.quiz_answers;
DROP TABLE IF EXISTS learning.quiz_question_translations;
DROP TABLE IF EXISTS learning.quiz_questions;
DROP TABLE IF EXISTS learning.quiz_translations;
DROP TABLE IF EXISTS learning.quizzes;
DROP TABLE IF EXISTS learning.live_session_translations;
DROP TABLE IF EXISTS learning.live_sessions;
DROP TABLE IF EXISTS learning.text_lesson_translations;
DROP TABLE IF EXISTS learning.text_lessons;
DROP TABLE IF EXISTS learning.enrollments;
