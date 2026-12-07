-- +goose Up
CREATE EXTENSION IF NOT EXISTS citext;

COMMENT ON SCHEMA identity IS
    'Accounts, authentication credentials, roles and authorization grants.';

CREATE TABLE identity.roles (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE,
    code citext NOT NULL UNIQUE,
    is_administrator boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT roles_code_not_blank CHECK (btrim(code::text) <> '')
);

CREATE TABLE identity.role_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE,
    role_id uuid NOT NULL REFERENCES identity.roles(id) ON DELETE CASCADE,
    locale varchar(16) NOT NULL,
    caption text NOT NULL,
    UNIQUE (role_id, locale),
    CONSTRAINT role_translations_locale_not_blank CHECK (btrim(locale) <> ''),
    CONSTRAINT role_translations_caption_not_blank CHECK (btrim(caption) <> '')
);

CREATE TABLE identity.permissions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE,
    parent_id uuid REFERENCES identity.permissions(id) ON DELETE SET NULL,
    code citext NOT NULL UNIQUE,
    caption text NOT NULL,
    audience varchar(20) NOT NULL CHECK (audience IN ('admin', 'panel')),
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT permissions_code_not_blank CHECK (btrim(code::text) <> ''),
    CONSTRAINT permissions_caption_not_blank CHECK (btrim(caption) <> '')
);

CREATE INDEX permissions_parent_audience_idx
    ON identity.permissions (parent_id, audience, code);

CREATE TABLE identity.role_permissions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE,
    role_id uuid NOT NULL REFERENCES identity.roles(id) ON DELETE CASCADE,
    permission_id uuid NOT NULL REFERENCES identity.permissions(id) ON DELETE CASCADE,
    allowed boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (role_id, permission_id)
);

ALTER TABLE identity.accounts
    ADD COLUMN username citext,
    ADD COLUMN email citext,
    ADD COLUMN mobile text,
    ADD COLUMN contact_verified boolean NOT NULL DEFAULT false,
    ADD COLUMN login_count integer NOT NULL DEFAULT 0 CHECK (login_count >= 0),
    ADD COLUMN organization_legacy_id bigint,
    ADD COLUMN banned boolean NOT NULL DEFAULT false,
    ADD COLUMN banned_from timestamptz,
    ADD COLUMN banned_until timestamptz,
    ADD COLUMN access_content boolean NOT NULL DEFAULT true;

CREATE UNIQUE INDEX accounts_username_unique_idx
    ON identity.accounts (username) WHERE username IS NOT NULL AND deleted_at IS NULL;
CREATE UNIQUE INDEX accounts_email_unique_idx
    ON identity.accounts (email) WHERE email IS NOT NULL AND deleted_at IS NULL;
CREATE UNIQUE INDEX accounts_mobile_unique_idx
    ON identity.accounts (mobile) WHERE mobile IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX accounts_status_created_idx
    ON identity.accounts (status, created_at DESC) WHERE deleted_at IS NULL;

CREATE TABLE identity.account_credentials (
    account_id uuid PRIMARY KEY REFERENCES identity.accounts(id) ON DELETE CASCADE,
    password_hash text,
    password_algorithm varchar(20),
    auth_version integer NOT NULL DEFAULT 1 CHECK (auth_version > 0),
    password_migrated_at timestamptz,
    password_changed_at timestamptz,
    locked_until timestamptz,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT account_credentials_algorithm_valid CHECK (
        password_algorithm IS NULL OR password_algorithm IN ('bcrypt', 'argon2id', 'unknown')
    ),
    CONSTRAINT account_credentials_hash_consistent CHECK (
        (password_hash IS NULL AND password_algorithm IS NULL)
        OR (password_hash IS NOT NULL AND password_algorithm IS NOT NULL)
    )
);

REVOKE ALL ON identity.account_credentials FROM PUBLIC;

CREATE TABLE identity.account_roles (
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE CASCADE,
    role_id uuid NOT NULL REFERENCES identity.roles(id) ON DELETE RESTRICT,
    is_primary boolean NOT NULL DEFAULT false,
    assigned_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (account_id, role_id)
);

CREATE UNIQUE INDEX account_roles_one_primary_idx
    ON identity.account_roles (account_id) WHERE is_primary;
CREATE INDEX account_roles_role_idx
    ON identity.account_roles (role_id, account_id);

CREATE TABLE identity.external_identities (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE CASCADE,
    provider varchar(32) NOT NULL,
    provider_subject text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (provider, provider_subject),
    UNIQUE (account_id, provider),
    CONSTRAINT external_identities_provider_valid
        CHECK (provider IN ('google', 'github', 'facebook')),
    CONSTRAINT external_identities_subject_not_blank
        CHECK (btrim(provider_subject) <> '')
);

CREATE TABLE identity.account_profiles (
    account_id uuid PRIMARY KEY REFERENCES identity.accounts(id) ON DELETE CASCADE,
    bio text,
    headline text,
    about text,
    address text,
    avatar_path text,
    avatar_settings jsonb,
    cover_path text,
    profile_video_path text,
    secondary_image_path text,
    country_legacy_id bigint,
    province_legacy_id bigint,
    city_legacy_id bigint,
    district_legacy_id bigint,
    offline_message text,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT account_profiles_avatar_settings_is_object
        CHECK (avatar_settings IS NULL OR jsonb_typeof(avatar_settings) = 'object')
);

CREATE TABLE identity.account_preferences (
    account_id uuid PRIMARY KEY REFERENCES identity.accounts(id) ON DELETE CASCADE,
    locale varchar(32),
    currency varchar(16),
    timezone text,
    theme varchar(16) CHECK (theme IS NULL OR theme IN ('light', 'dark')),
    public_chat boolean NOT NULL DEFAULT false,
    public_messages boolean NOT NULL DEFAULT false,
    profile_statistics boolean NOT NULL DEFAULT false,
    ai_content boolean NOT NULL DEFAULT false,
    newsletter boolean NOT NULL DEFAULT false,
    offline_mode boolean NOT NULL DEFAULT false,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- +goose Down
DROP TABLE IF EXISTS identity.account_preferences;
DROP TABLE IF EXISTS identity.account_profiles;
DROP TABLE IF EXISTS identity.external_identities;
DROP TABLE IF EXISTS identity.account_roles;
DROP TABLE IF EXISTS identity.account_credentials;

DROP INDEX IF EXISTS identity.accounts_status_created_idx;
DROP INDEX IF EXISTS identity.accounts_mobile_unique_idx;
DROP INDEX IF EXISTS identity.accounts_email_unique_idx;
DROP INDEX IF EXISTS identity.accounts_username_unique_idx;

ALTER TABLE identity.accounts
    DROP COLUMN IF EXISTS access_content,
    DROP COLUMN IF EXISTS banned_until,
    DROP COLUMN IF EXISTS banned_from,
    DROP COLUMN IF EXISTS banned,
    DROP COLUMN IF EXISTS organization_legacy_id,
    DROP COLUMN IF EXISTS login_count,
    DROP COLUMN IF EXISTS contact_verified,
    DROP COLUMN IF EXISTS mobile,
    DROP COLUMN IF EXISTS email,
    DROP COLUMN IF EXISTS username;

DROP TABLE IF EXISTS identity.role_permissions;
DROP TABLE IF EXISTS identity.permissions;
DROP TABLE IF EXISTS identity.role_translations;
DROP TABLE IF EXISTS identity.roles;
