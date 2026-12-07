-- +goose Up
CREATE TABLE learning.bundles (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    creator_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    teacher_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    category_id uuid REFERENCES learning.categories(id) ON DELETE SET NULL,
    slug text NOT NULL UNIQUE,
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('active','pending','is_draft','inactive')),
    is_private boolean NOT NULL DEFAULT false,
    only_for_students boolean NOT NULL DEFAULT false,
    subscription_enabled boolean NOT NULL DEFAULT false,
    certificate_enabled boolean NOT NULL DEFAULT false,
    price_minor bigint NOT NULL DEFAULT 0 CHECK (price_minor >= 0),
    currency char(3) NOT NULL DEFAULT 'USD' CHECK (currency ~ '^[A-Z]{3}$'),
    access_days integer CHECK (access_days IS NULL OR access_days > 0),
    points integer NOT NULL DEFAULT 0 CHECK (points >= 0),
    thumbnail text,
    cover_image text,
    demo_video text,
    demo_video_source text,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at timestamptz
);

CREATE TABLE learning.bundle_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    bundle_id uuid NOT NULL REFERENCES learning.bundles(id) ON DELETE CASCADE,
    locale varchar(16) NOT NULL,
    title text NOT NULL CHECK (btrim(title) <> ''),
    summary text,
    description text,
    seo_description text,
    UNIQUE (bundle_id, locale)
);

CREATE TABLE learning.bundle_courses (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    bundle_id uuid NOT NULL REFERENCES learning.bundles(id) ON DELETE CASCADE,
    course_id uuid NOT NULL REFERENCES learning.courses(id) ON DELETE RESTRICT,
    creator_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    display_order integer NOT NULL DEFAULT 0,
    UNIQUE (bundle_id, course_id)
);

CREATE INDEX learning_bundles_public_idx
    ON learning.bundles (status, updated_at DESC, id)
    WHERE deleted_at IS NULL AND NOT is_private AND NOT only_for_students;
CREATE INDEX learning_bundles_category_idx
    ON learning.bundles (category_id, status, updated_at DESC)
    WHERE deleted_at IS NULL;
CREATE INDEX learning_bundle_translations_search_idx
    ON learning.bundle_translations USING gin (to_tsvector('simple', title || ' ' || COALESCE(summary,'') || ' ' || COALESCE(description,'')));
CREATE INDEX learning_bundle_courses_order_idx
    ON learning.bundle_courses (bundle_id, display_order, id);

-- +goose Down
DROP TABLE IF EXISTS learning.bundle_courses;
DROP TABLE IF EXISTS learning.bundle_translations;
DROP TABLE IF EXISTS learning.bundles;
