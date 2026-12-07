-- +goose Up
CREATE SCHEMA IF NOT EXISTS learning;

COMMENT ON SCHEMA learning IS
    'Course catalogue and LMS learning resources migrated from the Laravel webinars domain.';

CREATE TABLE learning.categories (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE,
    parent_id uuid REFERENCES learning.categories(id) ON DELETE SET NULL,
    slug text NOT NULL UNIQUE,
    enabled boolean NOT NULL DEFAULT true,
    display_order integer NOT NULL DEFAULT 0,
    icon text,
    secondary_icon text,
    cover_image text,
    overlay_image text,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX learning_categories_enabled_order_idx
    ON learning.categories (enabled, display_order, slug);

CREATE TABLE learning.category_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE,
    category_id uuid NOT NULL REFERENCES learning.categories(id) ON DELETE CASCADE,
    locale varchar(12) NOT NULL,
    title text NOT NULL,
    subtitle text,
    seo_title text,
    seo_content text,
    UNIQUE (category_id, locale)
);

CREATE INDEX learning_category_translations_title_trgm_idx
    ON learning.category_translations USING gin (title gin_trgm_ops);

CREATE TABLE learning.courses (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE,
    creator_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    teacher_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    category_id uuid REFERENCES learning.categories(id) ON DELETE SET NULL,
    slug text NOT NULL UNIQUE,
    type varchar(32) NOT NULL DEFAULT 'course',
    status varchar(32) NOT NULL DEFAULT 'pending',
    is_private boolean NOT NULL DEFAULT false,
    only_for_students boolean NOT NULL DEFAULT false,
    support_enabled boolean NOT NULL DEFAULT false,
    forum_enabled boolean NOT NULL DEFAULT false,
    certificate_enabled boolean NOT NULL DEFAULT false,
    downloadable boolean NOT NULL DEFAULT false,
    waitlist_enabled boolean NOT NULL DEFAULT false,
    capacity integer CHECK (capacity IS NULL OR capacity >= 0),
    duration_minutes integer CHECK (duration_minutes IS NULL OR duration_minutes >= 0),
    access_days integer CHECK (access_days IS NULL OR access_days >= 0),
    timezone text NOT NULL DEFAULT 'UTC',
    starts_at timestamptz,
    price_minor bigint NOT NULL DEFAULT 0 CHECK (price_minor >= 0),
    organization_price_minor bigint CHECK (organization_price_minor IS NULL OR organization_price_minor >= 0),
    currency char(3) NOT NULL DEFAULT 'USD',
    thumbnail text,
    cover_image text,
    demo_video text,
    demo_video_source text,
    sales_count bigint NOT NULL DEFAULT 0 CHECK (sales_count >= 0),
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    deleted_at timestamptz
);

CREATE INDEX learning_courses_public_catalog_idx
    ON learning.courses (status, is_private, only_for_students, starts_at DESC)
    WHERE deleted_at IS NULL;
CREATE INDEX learning_courses_category_idx
    ON learning.courses (category_id, status)
    WHERE deleted_at IS NULL;
CREATE INDEX learning_courses_teacher_idx
    ON learning.courses (teacher_id, status)
    WHERE deleted_at IS NULL;
CREATE INDEX learning_courses_price_idx
    ON learning.courses (price_minor, currency)
    WHERE deleted_at IS NULL;

CREATE TABLE learning.course_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE,
    course_id uuid NOT NULL REFERENCES learning.courses(id) ON DELETE CASCADE,
    locale varchar(12) NOT NULL,
    title text NOT NULL,
    summary text,
    description text,
    seo_description text,
    search_document tsvector GENERATED ALWAYS AS (
        to_tsvector('simple',
            coalesce(title, '') || ' ' || coalesce(summary, '') || ' ' ||
            coalesce(description, '') || ' ' || coalesce(seo_description, '')
        )
    ) STORED,
    UNIQUE (course_id, locale)
);

CREATE INDEX learning_course_translations_search_idx
    ON learning.course_translations USING gin (search_document);
CREATE INDEX learning_course_translations_title_trgm_idx
    ON learning.course_translations USING gin (title gin_trgm_ops);

CREATE TABLE learning.chapters (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE,
    course_id uuid NOT NULL REFERENCES learning.courses(id) ON DELETE CASCADE,
    author_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    status varchar(24) NOT NULL DEFAULT 'active',
    display_order integer NOT NULL DEFAULT 0,
    require_all_contents boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX learning_chapters_course_order_idx
    ON learning.chapters (course_id, display_order, id);

CREATE TABLE learning.chapter_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE,
    chapter_id uuid NOT NULL REFERENCES learning.chapters(id) ON DELETE CASCADE,
    locale varchar(12) NOT NULL,
    title text NOT NULL,
    UNIQUE (chapter_id, locale)
);

CREATE TABLE learning.chapter_items (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE,
    chapter_id uuid NOT NULL REFERENCES learning.chapters(id) ON DELETE CASCADE,
    author_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    item_type varchar(32) NOT NULL,
    item_legacy_id bigint NOT NULL,
    display_order integer NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL,
    UNIQUE (chapter_id, item_type, item_legacy_id)
);

CREATE INDEX learning_chapter_items_order_idx
    ON learning.chapter_items (chapter_id, display_order, id);

REVOKE ALL ON ALL TABLES IN SCHEMA learning FROM PUBLIC;

-- +goose Down
DROP SCHEMA IF EXISTS learning CASCADE;
