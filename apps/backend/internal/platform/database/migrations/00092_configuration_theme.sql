-- +goose Up
CREATE SCHEMA IF NOT EXISTS configuration;

CREATE TABLE configuration.settings (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    name varchar(100) NOT NULL UNIQUE,
    page varchar(100) NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT configuration_setting_name CHECK(name~'^[a-z][a-z0-9_]{0,99}$'),
    CONSTRAINT configuration_setting_page CHECK(page~'^[a-z][a-z0-9_]{0,99}$')
);

CREATE TABLE configuration.setting_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    setting_id uuid NOT NULL REFERENCES configuration.settings(id) ON DELETE CASCADE,
    locale varchar(16) NOT NULL,
    value jsonb NOT NULL DEFAULT '{}'::jsonb,
    UNIQUE(setting_id,locale),
    CONSTRAINT configuration_setting_translation_locale CHECK(btrim(locale)<>''),
    CONSTRAINT configuration_setting_translation_object CHECK(jsonb_typeof(value)='object')
);

CREATE TABLE configuration.theme_assets (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    asset_type varchar(16) NOT NULL CHECK(asset_type IN ('font','color')),
    title text NOT NULL CHECK(btrim(title)<>''),
    content jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT configuration_theme_asset_object CHECK(jsonb_typeof(content)='object')
);

CREATE TABLE configuration.theme_shells (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    shell_type varchar(16) NOT NULL CHECK(shell_type IN ('header','footer')),
    component_name varchar(100) NOT NULL,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT configuration_theme_shell_component CHECK(component_name~'^[a-z][a-z0-9_]{0,99}$')
);

CREATE TABLE configuration.theme_shell_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    theme_shell_id uuid NOT NULL REFERENCES configuration.theme_shells(id) ON DELETE CASCADE,
    locale varchar(16) NOT NULL,
    title text NOT NULL CHECK(btrim(title)<>''),
    content jsonb NOT NULL DEFAULT '{}'::jsonb,
    UNIQUE(theme_shell_id,locale),
    CONSTRAINT configuration_theme_shell_translation_locale CHECK(btrim(locale)<>''),
    CONSTRAINT configuration_theme_shell_translation_object CHECK(jsonb_typeof(content)='object')
);

CREATE TABLE configuration.themes (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    title text NOT NULL CHECK(btrim(title)<>''),
    enabled boolean NOT NULL DEFAULT false,
    is_default boolean NOT NULL DEFAULT false,
    default_color_mode varchar(16) NOT NULL DEFAULT 'light' CHECK(default_color_mode IN ('light','dark')),
    font_asset_id uuid REFERENCES configuration.theme_assets(id) ON DELETE RESTRICT,
    color_asset_id uuid REFERENCES configuration.theme_assets(id) ON DELETE RESTRICT,
    header_id uuid REFERENCES configuration.theme_shells(id) ON DELETE RESTRICT,
    footer_id uuid REFERENCES configuration.theme_shells(id) ON DELETE RESTRICT,
    home_landing_id uuid REFERENCES content.landings(id) ON DELETE SET NULL,
    preview_image text,
    contents jsonb,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT configuration_theme_contents_object CHECK(contents IS NULL OR jsonb_typeof(contents)='object')
);

CREATE UNIQUE INDEX configuration_themes_one_default_idx ON configuration.themes(is_default) WHERE is_default;
CREATE INDEX configuration_themes_enabled_idx ON configuration.themes(enabled,is_default DESC,id);
CREATE INDEX configuration_theme_shell_translations_locale_idx ON configuration.theme_shell_translations(theme_shell_id,locale);
CREATE INDEX configuration_setting_translations_locale_idx ON configuration.setting_translations(setting_id,locale);

REVOKE ALL ON SCHEMA configuration FROM PUBLIC;
REVOKE ALL ON ALL TABLES IN SCHEMA configuration FROM PUBLIC;

-- +goose Down
DROP TABLE IF EXISTS configuration.themes;
DROP TABLE IF EXISTS configuration.theme_shell_translations;
DROP TABLE IF EXISTS configuration.theme_shells;
DROP TABLE IF EXISTS configuration.theme_assets;
DROP TABLE IF EXISTS configuration.setting_translations;
DROP TABLE IF EXISTS configuration.settings;
DROP SCHEMA IF EXISTS configuration;
