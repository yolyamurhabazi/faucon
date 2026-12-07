-- +goose Up
CREATE SEQUENCE identity.native_role_legacy_id_seq
    AS bigint INCREMENT BY -1 START WITH -1 MINVALUE -9223372036854775807 MAXVALUE -1;
CREATE SEQUENCE identity.native_role_translation_legacy_id_seq
    AS bigint INCREMENT BY -1 START WITH -1 MINVALUE -9223372036854775807 MAXVALUE -1;
CREATE SEQUENCE identity.native_role_permission_legacy_id_seq
    AS bigint INCREMENT BY -1 START WITH -1 MINVALUE -9223372036854775807 MAXVALUE -1;

ALTER TABLE identity.roles
    ALTER COLUMN legacy_id SET DEFAULT nextval('identity.native_role_legacy_id_seq'),
    ADD COLUMN administration_version bigint NOT NULL DEFAULT 1 CHECK (administration_version > 0),
    ADD COLUMN is_system boolean NOT NULL DEFAULT false;

UPDATE identity.roles
SET is_system = true
WHERE code::text IN ('admin', 'organization', 'teacher', 'user');

ALTER TABLE identity.role_translations
    ALTER COLUMN legacy_id SET DEFAULT nextval('identity.native_role_translation_legacy_id_seq');

ALTER TABLE identity.role_permissions
    ALTER COLUMN legacy_id SET DEFAULT nextval('identity.native_role_permission_legacy_id_seq');

CREATE INDEX roles_administration_idx
    ON identity.roles (is_system DESC, created_at, code);

COMMENT ON COLUMN identity.roles.administration_version IS
    'Optimistic concurrency token for native role and permission administration.';
COMMENT ON COLUMN identity.roles.is_system IS
    'Protects the four imported platform roles from deletion and the administrator role from mutation.';

-- +goose Down
DROP INDEX IF EXISTS identity.roles_administration_idx;

ALTER TABLE identity.role_permissions ALTER COLUMN legacy_id DROP DEFAULT;
ALTER TABLE identity.role_translations ALTER COLUMN legacy_id DROP DEFAULT;
ALTER TABLE identity.roles
    ALTER COLUMN legacy_id DROP DEFAULT,
    DROP COLUMN IF EXISTS is_system,
    DROP COLUMN IF EXISTS administration_version;

DROP SEQUENCE IF EXISTS identity.native_role_permission_legacy_id_seq;
DROP SEQUENCE IF EXISTS identity.native_role_translation_legacy_id_seq;
DROP SEQUENCE IF EXISTS identity.native_role_legacy_id_seq;
