-- +goose Up
CREATE TABLE commerce.product_badges (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    icon text,
    foreground_color varchar(9) NOT NULL CHECK (foreground_color ~ '^#[0-9A-Fa-f]{6}([0-9A-Fa-f]{2})?$'),
    background_color varchar(9) NOT NULL CHECK (background_color ~ '^#[0-9A-Fa-f]{6}([0-9A-Fa-f]{2})?$'),
    enabled boolean NOT NULL DEFAULT true,
    starts_at timestamptz,
    ends_at timestamptz,
    administration_version bigint NOT NULL DEFAULT 1 CHECK (administration_version > 0),
    created_by uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK (ends_at IS NULL OR starts_at IS NULL OR ends_at > starts_at)
);

CREATE TABLE commerce.product_badge_translations (
    badge_id uuid NOT NULL REFERENCES commerce.product_badges(id) ON DELETE CASCADE,
    locale varchar(16) NOT NULL,
    title varchar(160) NOT NULL,
    PRIMARY KEY (badge_id, locale),
    CHECK (locale ~ '^[a-z][a-z0-9-]{1,15}$'),
    CHECK (length(title) BETWEEN 2 AND 160)
);

CREATE TABLE commerce.product_badge_contents (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    badge_id uuid NOT NULL REFERENCES commerce.product_badges(id) ON DELETE CASCADE,
    content_type text NOT NULL CHECK (content_type IN ('course','bundle','product','blog_article','upcoming_course','event')),
    target_id uuid NOT NULL,
    created_by uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (badge_id, content_type, target_id)
);

CREATE INDEX product_badges_administration_idx
    ON commerce.product_badges (enabled, created_at DESC, id DESC);
CREATE INDEX product_badge_translations_search_idx
    ON commerce.product_badge_translations (locale, lower(title));
CREATE INDEX product_badge_contents_badge_idx
    ON commerce.product_badge_contents (badge_id, content_type, created_at DESC);

COMMENT ON TABLE commerce.product_badges IS
    'Administratively curated visual labels for selected catalogue content.';
COMMENT ON COLUMN commerce.product_badge_contents.target_id IS
    'UUID of a validated target in the native table selected by content_type.';

-- +goose Down
DROP TABLE IF EXISTS commerce.product_badge_contents;
DROP TABLE IF EXISTS commerce.product_badge_translations;
DROP TABLE IF EXISTS commerce.product_badges;
