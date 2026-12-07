-- +goose Up
CREATE TABLE identity.badge_definitions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    badge_type text NOT NULL CHECK (badge_type IN (
        'register_date','course_count','course_rate','sale_count','support_rate',
        'product_sale_count','make_topic','send_post_in_topic','instructor_blog','jobs_count'
    )),
    image_path text NOT NULL CHECK (length(image_path) BETWEEN 1 AND 1024),
    condition_from bigint NOT NULL CHECK (condition_from >= 0),
    condition_to bigint NOT NULL CHECK (condition_to >= condition_from),
    reward_score integer CHECK (reward_score IS NULL OR reward_score >= 0),
    administration_version bigint NOT NULL DEFAULT 1 CHECK (administration_version > 0),
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (badge_type, condition_from)
);

CREATE TABLE identity.badge_definition_translations (
    badge_id uuid NOT NULL REFERENCES identity.badge_definitions(id) ON DELETE CASCADE,
    locale varchar(16) NOT NULL,
    title varchar(160) NOT NULL,
    description text NOT NULL,
    PRIMARY KEY (badge_id, locale),
    CHECK (locale ~ '^[a-z][a-z0-9-]{1,15}$'),
    CHECK (length(title) BETWEEN 2 AND 160),
    CHECK (length(description) BETWEEN 3 AND 4000)
);

CREATE TABLE identity.account_badges (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE CASCADE,
    badge_id uuid NOT NULL REFERENCES identity.badge_definitions(id) ON DELETE RESTRICT,
    source_type text NOT NULL DEFAULT 'automatic' CHECK (source_type IN ('automatic','manual','credential','challenge')),
    source_public_id uuid,
    awarded_by uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    awarded_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (account_id, badge_id, source_type, source_public_id)
);

CREATE INDEX badge_definitions_administration_idx
    ON identity.badge_definitions (badge_type, condition_from, created_at);
CREATE INDEX badge_definition_translations_search_idx
    ON identity.badge_definition_translations (locale, lower(title));
CREATE INDEX account_badges_account_idx
    ON identity.account_badges (account_id, awarded_at DESC);

COMMENT ON COLUMN identity.badge_definitions.administration_version IS
    'Optimistic concurrency token for native badge administration.';
COMMENT ON TABLE identity.account_badges IS
    'Portable account badge awards; definitions cannot be deleted while an award exists.';

-- +goose Down
DROP TABLE IF EXISTS identity.account_badges;
DROP TABLE IF EXISTS identity.badge_definition_translations;
DROP TABLE IF EXISTS identity.badge_definitions;
