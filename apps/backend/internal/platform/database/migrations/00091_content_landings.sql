-- +goose Up
CREATE SCHEMA IF NOT EXISTS content;

CREATE TABLE content.pages (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    path text NOT NULL UNIQUE,
    internal_name text NOT NULL,
    icon text,
    cover_image text,
    header_icon text,
    indexable boolean NOT NULL DEFAULT false,
    status varchar(16) NOT NULL DEFAULT 'draft' CHECK (status IN ('published','draft')),
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT content_page_path CHECK (path ~ '^/[A-Za-z0-9][A-Za-z0-9/_-]{0,254}$'),
    CONSTRAINT content_page_name CHECK (btrim(internal_name)<>'')
);

CREATE TABLE content.page_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    page_id uuid NOT NULL REFERENCES content.pages(id) ON DELETE CASCADE,
    locale varchar(16) NOT NULL,
    title text NOT NULL,
    subtitle text,
    seo_description text,
    content_html text NOT NULL DEFAULT '',
    UNIQUE(page_id,locale),
    CONSTRAINT content_page_translation_locale CHECK (btrim(locale)<>''),
    CONSTRAINT content_page_translation_title CHECK (btrim(title)<>'')
);

CREATE INDEX content_pages_public_idx ON content.pages(status,path,id);

CREATE TABLE content.landings (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    slug varchar(160) NOT NULL UNIQUE,
    enabled boolean NOT NULL DEFAULT false,
    preview_image text,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT content_landing_slug CHECK (slug ~ '^[A-Za-z0-9][A-Za-z0-9_-]{0,159}$')
);

CREATE TABLE content.landing_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    landing_id uuid NOT NULL REFERENCES content.landings(id) ON DELETE CASCADE,
    locale varchar(16) NOT NULL,
    title text NOT NULL,
    UNIQUE(landing_id,locale),
    CONSTRAINT content_landing_translation_locale CHECK (btrim(locale)<>''),
    CONSTRAINT content_landing_translation_title CHECK (btrim(title)<>'')
);

CREATE TABLE content.landing_components (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    landing_id uuid NOT NULL REFERENCES content.landings(id) ON DELETE CASCADE,
    component_key varchar(100) NOT NULL,
    category varchar(64) NOT NULL,
    enabled boolean NOT NULL DEFAULT true,
    position integer NOT NULL DEFAULT 0,
    preview_image text,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT content_landing_component_key CHECK (component_key ~ '^[a-z][a-z0-9_]{0,99}$'),
    CONSTRAINT content_landing_component_category CHECK (category ~ '^[a-z][a-z0-9_]{0,63}$')
);

CREATE INDEX content_landing_components_order_idx
    ON content.landing_components(landing_id,enabled,position,id);

CREATE TABLE content.landing_component_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    landing_component_id uuid NOT NULL REFERENCES content.landing_components(id) ON DELETE CASCADE,
    locale varchar(16) NOT NULL,
    content jsonb NOT NULL DEFAULT '{}'::jsonb,
    UNIQUE(landing_component_id,locale),
    CONSTRAINT content_landing_component_translation_locale CHECK (btrim(locale)<>''),
    CONSTRAINT content_landing_component_translation_object CHECK (jsonb_typeof(content)='object')
);

CREATE INDEX content_landings_public_idx ON content.landings(enabled,slug,id);

REVOKE ALL ON SCHEMA content FROM PUBLIC;
REVOKE ALL ON ALL TABLES IN SCHEMA content FROM PUBLIC;

-- +goose Down
DROP TABLE IF EXISTS content.landing_component_translations;
DROP TABLE IF EXISTS content.landing_components;
DROP TABLE IF EXISTS content.landing_translations;
DROP TABLE IF EXISTS content.landings;
DROP TABLE IF EXISTS content.page_translations;
DROP TABLE IF EXISTS content.pages;
DROP SCHEMA IF EXISTS content;
