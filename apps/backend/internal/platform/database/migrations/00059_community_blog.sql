-- +goose Up
CREATE SCHEMA IF NOT EXISTS community;

CREATE TABLE community.blog_categories (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    slug text NOT NULL UNIQUE,
    cover_image text,
    icon text,
    secondary_icon text,
    secondary_icon_box_color text,
    overlay_image text,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE community.blog_category_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    category_id uuid NOT NULL REFERENCES community.blog_categories(id) ON DELETE CASCADE,
    locale varchar(16) NOT NULL,
    title text NOT NULL CHECK (btrim(title) <> ''),
    subtitle text,
    UNIQUE (category_id, locale)
);

CREATE TABLE community.blog_posts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    category_id uuid REFERENCES community.blog_categories(id) ON DELETE SET NULL,
    author_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    slug text NOT NULL UNIQUE,
    image text,
    study_time_minutes integer CHECK (study_time_minutes IS NULL OR study_time_minutes >= 0),
    view_count bigint NOT NULL DEFAULT 0 CHECK (view_count >= 0),
    comments_enabled boolean NOT NULL DEFAULT true,
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','published','withdrawn')),
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at timestamptz
);

CREATE TABLE community.blog_post_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    post_id uuid NOT NULL REFERENCES community.blog_posts(id) ON DELETE CASCADE,
    locale varchar(16) NOT NULL,
    title text NOT NULL CHECK (btrim(title) <> ''),
    subtitle text,
    description text,
    meta_description text,
    content text NOT NULL DEFAULT '',
    UNIQUE (post_id, locale)
);

CREATE TABLE community.blog_related_posts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    post_id uuid NOT NULL REFERENCES community.blog_posts(id) ON DELETE CASCADE,
    related_post_id uuid NOT NULL REFERENCES community.blog_posts(id) ON DELETE CASCADE,
    display_order integer NOT NULL DEFAULT 0,
    CHECK (post_id <> related_post_id),
    UNIQUE (post_id, related_post_id)
);

CREATE TABLE community.blog_featured_categories (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    category_id uuid NOT NULL REFERENCES community.blog_categories(id) ON DELETE CASCADE,
    thumbnail text,
    display_order integer NOT NULL DEFAULT 0,
    UNIQUE (category_id)
);

CREATE INDEX community_blog_posts_public_idx
    ON community.blog_posts (created_at DESC, id DESC)
    WHERE status = 'published' AND deleted_at IS NULL;
CREATE INDEX community_blog_posts_category_idx
    ON community.blog_posts (category_id, created_at DESC, id DESC)
    WHERE status = 'published' AND deleted_at IS NULL;
CREATE INDEX community_blog_posts_author_idx
    ON community.blog_posts (author_id, created_at DESC, id DESC)
    WHERE status = 'published' AND deleted_at IS NULL;
CREATE INDEX community_blog_post_translations_search_idx
    ON community.blog_post_translations USING gin (
        to_tsvector('simple', title || ' ' || COALESCE(subtitle, '') || ' ' ||
            COALESCE(description, '') || ' ' || COALESCE(content, ''))
    );
CREATE INDEX community_blog_related_posts_order_idx
    ON community.blog_related_posts (post_id, display_order, id);

-- +goose Down
DROP TABLE IF EXISTS community.blog_featured_categories;
DROP TABLE IF EXISTS community.blog_related_posts;
DROP TABLE IF EXISTS community.blog_post_translations;
DROP TABLE IF EXISTS community.blog_posts;
DROP TABLE IF EXISTS community.blog_category_translations;
DROP TABLE IF EXISTS community.blog_categories;
DROP SCHEMA IF EXISTS community;
