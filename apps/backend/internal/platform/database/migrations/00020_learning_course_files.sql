-- +goose Up
CREATE TABLE learning.course_files (
    chapter_item_id uuid PRIMARY KEY REFERENCES learning.chapter_items(id) ON DELETE CASCADE,
    legacy_id bigint UNIQUE,
    creator_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    accessibility varchar(16) NOT NULL DEFAULT 'paid',
    downloadable boolean NOT NULL DEFAULT true,
    source_kind varchar(32) NOT NULL,
    storage_disk varchar(32),
    storage_path text,
    external_url text,
    original_name text,
    mime_type varchar(255),
    size_bytes bigint CHECK (size_bytes IS NULL OR size_bytes >= 0),
    checksum_sha256 char(64),
    volume_label varchar(64),
    file_type varchar(64),
    online_viewer boolean NOT NULL DEFAULT false,
    access_after_days integer NOT NULL DEFAULT 0 CHECK (access_after_days >= 0),
    check_previous_parts boolean NOT NULL DEFAULT false,
    scan_status varchar(24) NOT NULL DEFAULT 'pending',
    status varchar(24) NOT NULL DEFAULT 'active',
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at timestamptz,
    CHECK (accessibility IN ('free', 'paid')),
    CHECK (source_kind IN ('upload', 'upload_archive', 'youtube', 'vimeo', 'external_link', 'google_drive', 'dropbox', 'iframe', 's3', 'secure_host', 'private_local')),
    CHECK (scan_status IN ('pending', 'ready', 'rejected', 'unavailable')),
    CHECK (status IN ('active', 'inactive')),
    CHECK (checksum_sha256 IS NULL OR checksum_sha256 ~ '^[0-9a-f]{64}$'),
    CHECK (storage_path IS NOT NULL OR external_url IS NOT NULL OR scan_status = 'unavailable')
);

CREATE TABLE learning.course_file_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    chapter_item_id uuid NOT NULL REFERENCES learning.course_files(chapter_item_id) ON DELETE CASCADE,
    locale varchar(12) NOT NULL,
    title text NOT NULL,
    description text,
    UNIQUE (chapter_item_id, locale)
);

CREATE INDEX learning_course_files_delivery_idx
    ON learning.course_files (status, accessibility, access_after_days, chapter_item_id)
    WHERE deleted_at IS NULL;

COMMENT ON TABLE learning.course_files IS
    'Course learning resources. Local object paths never cross the API boundary; delivery requires an authorized controller.';

REVOKE ALL ON learning.course_files FROM PUBLIC;
REVOKE ALL ON learning.course_file_translations FROM PUBLIC;

-- +goose Down
DROP TABLE IF EXISTS learning.course_file_translations;
DROP TABLE IF EXISTS learning.course_files;
