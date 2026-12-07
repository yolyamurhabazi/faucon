-- +goose Up
CREATE SEQUENCE learning.course_filter_native_legacy_id_seq AS bigint INCREMENT BY -1 MINVALUE -9223372036854775807 MAXVALUE -1 START WITH -1;
CREATE SEQUENCE learning.course_filter_translation_native_legacy_id_seq AS bigint INCREMENT BY -1 MINVALUE -9223372036854775807 MAXVALUE -1 START WITH -1;
CREATE SEQUENCE learning.course_filter_option_native_legacy_id_seq AS bigint INCREMENT BY -1 MINVALUE -9223372036854775807 MAXVALUE -1 START WITH -1;
CREATE SEQUENCE learning.course_filter_option_translation_native_legacy_id_seq AS bigint INCREMENT BY -1 MINVALUE -9223372036854775807 MAXVALUE -1 START WITH -1;

CREATE TABLE learning.course_filters (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE DEFAULT nextval('learning.course_filter_native_legacy_id_seq'),
    category_id uuid NOT NULL REFERENCES learning.categories(id) ON DELETE RESTRICT,
    administration_version bigint NOT NULL DEFAULT 1 CHECK (administration_version > 0),
    created_by uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE learning.course_filter_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE DEFAULT nextval('learning.course_filter_translation_native_legacy_id_seq'),
    filter_id uuid NOT NULL REFERENCES learning.course_filters(id) ON DELETE CASCADE,
    locale varchar(12) NOT NULL CHECK (btrim(locale) <> ''),
    title varchar(255) NOT NULL CHECK (char_length(btrim(title)) BETWEEN 3 AND 255),
    UNIQUE (filter_id, locale)
);

CREATE TABLE learning.course_filter_options (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE DEFAULT nextval('learning.course_filter_option_native_legacy_id_seq'),
    filter_id uuid NOT NULL REFERENCES learning.course_filters(id) ON DELETE CASCADE,
    display_order integer NOT NULL CHECK (display_order > 0),
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT course_filter_options_order_unique UNIQUE (filter_id, display_order) DEFERRABLE INITIALLY IMMEDIATE
);

CREATE TABLE learning.course_filter_option_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE DEFAULT nextval('learning.course_filter_option_translation_native_legacy_id_seq'),
    option_id uuid NOT NULL REFERENCES learning.course_filter_options(id) ON DELETE CASCADE,
    locale varchar(12) NOT NULL CHECK (btrim(locale) <> ''),
    title varchar(255) NOT NULL CHECK (char_length(btrim(title)) BETWEEN 1 AND 255),
    UNIQUE (option_id, locale)
);

CREATE TABLE learning.course_filter_course_options (
    course_id uuid NOT NULL REFERENCES learning.courses(id) ON DELETE CASCADE,
    option_id uuid NOT NULL REFERENCES learning.course_filter_options(id) ON DELETE RESTRICT,
    PRIMARY KEY (course_id, option_id)
);

CREATE TABLE learning.course_filter_bundle_options (
    bundle_id uuid NOT NULL REFERENCES learning.bundles(id) ON DELETE CASCADE,
    option_id uuid NOT NULL REFERENCES learning.course_filter_options(id) ON DELETE RESTRICT,
    PRIMARY KEY (bundle_id, option_id)
);

CREATE TABLE learning.course_filter_upcoming_options (
    upcoming_course_id uuid NOT NULL REFERENCES learning.upcoming_courses(id) ON DELETE CASCADE,
    option_id uuid NOT NULL REFERENCES learning.course_filter_options(id) ON DELETE RESTRICT,
    PRIMARY KEY (upcoming_course_id, option_id)
);

ALTER TABLE community.event_filter_options
    ADD COLUMN filter_option_id uuid REFERENCES learning.course_filter_options(id) ON DELETE RESTRICT;
CREATE UNIQUE INDEX community_event_filter_options_native_unique
    ON community.event_filter_options(event_id, filter_option_id)
    WHERE filter_option_id IS NOT NULL;

CREATE INDEX learning_course_filters_admin_idx ON learning.course_filters(category_id, updated_at DESC, id DESC);
CREATE INDEX learning_course_filter_options_filter_idx ON learning.course_filter_options(filter_id, display_order, id);

COMMENT ON TABLE learning.course_filters IS 'Native replacement for the empty legacy filters catalogue.';
COMMENT ON TABLE learning.course_filter_options IS 'Ordered, translated values available for a learning catalogue filter.';

-- +goose Down
DROP INDEX IF EXISTS community.community_event_filter_options_native_unique;
ALTER TABLE community.event_filter_options DROP COLUMN IF EXISTS filter_option_id;
DROP TABLE IF EXISTS learning.course_filter_upcoming_options;
DROP TABLE IF EXISTS learning.course_filter_bundle_options;
DROP TABLE IF EXISTS learning.course_filter_course_options;
DROP TABLE IF EXISTS learning.course_filter_option_translations;
DROP TABLE IF EXISTS learning.course_filter_options;
DROP TABLE IF EXISTS learning.course_filter_translations;
DROP TABLE IF EXISTS learning.course_filters;
DROP SEQUENCE IF EXISTS learning.course_filter_option_translation_native_legacy_id_seq;
DROP SEQUENCE IF EXISTS learning.course_filter_option_native_legacy_id_seq;
DROP SEQUENCE IF EXISTS learning.course_filter_translation_native_legacy_id_seq;
DROP SEQUENCE IF EXISTS learning.course_filter_native_legacy_id_seq;
