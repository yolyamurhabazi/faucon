-- +goose Up
CREATE TABLE learning.upcoming_courses (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    creator_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    teacher_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    category_id uuid REFERENCES learning.categories(id) ON DELETE SET NULL,
    assigned_course_id uuid REFERENCES learning.courses(id) ON DELETE SET NULL,
    slug text NOT NULL UNIQUE CHECK (btrim(slug) <> ''),
    type varchar(24) NOT NULL DEFAULT 'course' CHECK (type IN ('webinar','course','text_lesson')),
    status varchar(24) NOT NULL DEFAULT 'pending' CHECK (status IN ('active','pending','is_draft','inactive')),
    thumbnail text,
    cover_image text,
    demo_video text,
    demo_video_source varchar(32) CHECK (demo_video_source IS NULL OR demo_video_source IN ('upload','youtube','vimeo','external_link','google_drive','iframe','s3','secure_host')),
    publish_at timestamptz,
    timezone varchar(64),
    points integer NOT NULL DEFAULT 0 CHECK (points >= 0),
    capacity integer CHECK (capacity IS NULL OR capacity >= 0),
    price_minor bigint NOT NULL DEFAULT 0 CHECK (price_minor >= 0),
    currency char(3) NOT NULL DEFAULT 'USD' CHECK (currency ~ '^[A-Z]{3}$'),
    duration_minutes integer CHECK (duration_minutes IS NULL OR duration_minutes >= 0),
    sections_count integer CHECK (sections_count IS NULL OR sections_count >= 0),
    parts_count integer CHECK (parts_count IS NULL OR parts_count >= 0),
    planned_progress_percent numeric(5,2) CHECK (planned_progress_percent IS NULL OR planned_progress_percent BETWEEN 0 AND 100),
    support_enabled boolean NOT NULL DEFAULT false,
    certificate_enabled boolean NOT NULL DEFAULT false,
    quizzes_enabled boolean NOT NULL DEFAULT false,
    downloadable boolean NOT NULL DEFAULT false,
    forum_enabled boolean NOT NULL DEFAULT false,
    assignments_enabled boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at timestamptz
);

CREATE TABLE learning.upcoming_course_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    upcoming_course_id uuid NOT NULL REFERENCES learning.upcoming_courses(id) ON DELETE CASCADE,
    locale varchar(16) NOT NULL,
    title text NOT NULL CHECK (btrim(title) <> ''),
    summary text,
    description text,
    seo_description text,
    UNIQUE (upcoming_course_id, locale)
);

CREATE TABLE learning.upcoming_course_followers (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    upcoming_course_id uuid NOT NULL REFERENCES learning.upcoming_courses(id) ON DELETE CASCADE,
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (upcoming_course_id, account_id)
);

CREATE INDEX learning_upcoming_courses_public_idx
    ON learning.upcoming_courses (status, publish_at, created_at DESC, id)
    WHERE deleted_at IS NULL;
CREATE INDEX learning_upcoming_courses_category_idx
    ON learning.upcoming_courses (category_id, status, created_at DESC)
    WHERE deleted_at IS NULL;
CREATE INDEX learning_upcoming_courses_teacher_idx
    ON learning.upcoming_courses (teacher_id, status, created_at DESC)
    WHERE deleted_at IS NULL;
CREATE INDEX learning_upcoming_course_translations_search_idx
    ON learning.upcoming_course_translations USING gin (
        to_tsvector('simple', title || ' ' || COALESCE(summary, '') || ' ' || COALESCE(description, ''))
    );
CREATE INDEX learning_upcoming_course_followers_course_idx
    ON learning.upcoming_course_followers (upcoming_course_id, created_at DESC, id);

-- +goose Down
DROP TABLE IF EXISTS learning.upcoming_course_followers;
DROP TABLE IF EXISTS learning.upcoming_course_translations;
DROP TABLE IF EXISTS learning.upcoming_courses;
