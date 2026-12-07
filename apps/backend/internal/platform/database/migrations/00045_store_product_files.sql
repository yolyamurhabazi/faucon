-- +goose Up
CREATE TABLE commerce.product_files (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    product_id uuid NOT NULL REFERENCES commerce.products(id) ON DELETE CASCADE,
    creator_account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    display_order integer NOT NULL DEFAULT 0 CHECK(display_order >= 0),
    file_kind text NOT NULL CHECK(file_kind IN ('pdf','powerpoint','sound','video','image','archive','document','project')),
    storage_disk text NOT NULL,
    storage_path text NOT NULL CHECK(btrim(storage_path) <> ''),
    original_name text NOT NULL CHECK(btrim(original_name) <> '' AND char_length(original_name) <= 255),
    mime_type text NOT NULL CHECK(btrim(mime_type) <> '' AND char_length(mime_type) <= 255),
    extension varchar(16) NOT NULL,
    checksum_sha256 char(64),
    size_bytes bigint NOT NULL CHECK(size_bytes > 0),
    online_viewer boolean NOT NULL DEFAULT false,
    scan_status text NOT NULL DEFAULT 'ready' CHECK(scan_status IN ('pending','ready','rejected')),
    status text NOT NULL DEFAULT 'active' CHECK(status IN ('active','inactive')),
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at timestamptz,
    CONSTRAINT commerce_product_files_checksum_valid CHECK(
        (scan_status = 'pending' AND checksum_sha256 IS NULL)
        OR (checksum_sha256 IS NOT NULL AND checksum_sha256 ~ '^[0-9a-f]{64}$')
    )
);

CREATE INDEX commerce_product_files_product_idx
    ON commerce.product_files(product_id,status,scan_status,display_order,id)
    WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX commerce_product_files_checksum_unique_idx
    ON commerce.product_files(product_id,checksum_sha256)
    WHERE deleted_at IS NULL;

CREATE TABLE commerce.product_file_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    product_file_id uuid NOT NULL REFERENCES commerce.product_files(id) ON DELETE CASCADE,
    locale varchar(12) NOT NULL,
    title text NOT NULL CHECK(btrim(title) <> '' AND char_length(title) <= 255),
    description text CHECK(description IS NULL OR char_length(description) <= 5000),
    UNIQUE(product_file_id,locale)
);

CREATE TABLE commerce.product_entitlements (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    product_id uuid NOT NULL REFERENCES commerce.products(id) ON DELETE RESTRICT,
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    source_kind text NOT NULL CHECK(source_kind IN ('purchase','gift','admin','legacy')),
    source_reference text,
    status text NOT NULL DEFAULT 'active' CHECK(status IN ('active','revoked','expired')),
    granted_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    expires_at timestamptz,
    revoked_at timestamptz,
    granted_by uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT commerce_product_entitlements_state_consistent CHECK(
        (status = 'revoked' AND revoked_at IS NOT NULL)
        OR (status <> 'revoked' AND revoked_at IS NULL)
    ),
    CONSTRAINT commerce_product_entitlements_expiry_valid CHECK(expires_at IS NULL OR expires_at > granted_at)
);

CREATE UNIQUE INDEX commerce_product_entitlements_active_unique_idx
    ON commerce.product_entitlements(product_id,account_id)
    WHERE status = 'active';
CREATE INDEX commerce_product_entitlements_account_idx
    ON commerce.product_entitlements(account_id,status,granted_at DESC,id);

CREATE TABLE commerce.product_download_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    product_file_id uuid NOT NULL REFERENCES commerce.product_files(id) ON DELETE RESTRICT,
    product_id uuid NOT NULL REFERENCES commerce.products(id) ON DELETE RESTRICT,
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    entitlement_id uuid REFERENCES commerce.product_entitlements(id) ON DELETE SET NULL,
    downloaded_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX commerce_product_download_events_account_idx
    ON commerce.product_download_events(account_id,downloaded_at DESC,id);
CREATE INDEX commerce_product_download_events_file_idx
    ON commerce.product_download_events(product_file_id,downloaded_at DESC,id);

COMMENT ON TABLE commerce.product_files IS
    'Private product binaries. Storage paths are never exposed by API DTOs.';
COMMENT ON TABLE commerce.product_entitlements IS
    'Authoritative grants for product delivery. A browser redirect can never create a grant.';
COMMENT ON TABLE commerce.product_download_events IS
    'Successful authorized file openings used for transparent download metrics.';

REVOKE ALL ON commerce.product_files, commerce.product_file_translations,
    commerce.product_entitlements, commerce.product_download_events FROM PUBLIC;

-- +goose Down
DROP TABLE IF EXISTS commerce.product_download_events;
DROP TABLE IF EXISTS commerce.product_entitlements;
DROP TABLE IF EXISTS commerce.product_file_translations;
DROP TABLE IF EXISTS commerce.product_files;
