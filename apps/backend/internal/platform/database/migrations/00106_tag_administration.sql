-- +goose Up
CREATE SEQUENCE content.tag_native_legacy_id_seq
    AS bigint INCREMENT BY -1 MINVALUE -9223372036854775807 MAXVALUE -1 START WITH -1;

CREATE TABLE content.tags (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE DEFAULT nextval('content.tag_native_legacy_id_seq'),
    title varchar(128) NOT NULL CHECK (char_length(btrim(title)) BETWEEN 3 AND 128),
    administration_version bigint NOT NULL DEFAULT 1 CHECK (administration_version > 0),
    created_by uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX content_tags_administration_idx
    ON content.tags (lower(title), updated_at DESC, id DESC);

CREATE TABLE content.course_tags (
    tag_id uuid NOT NULL REFERENCES content.tags(id) ON DELETE RESTRICT,
    course_id uuid NOT NULL REFERENCES learning.courses(id) ON DELETE CASCADE,
    PRIMARY KEY (tag_id, course_id)
);
CREATE TABLE content.bundle_tags (
    tag_id uuid NOT NULL REFERENCES content.tags(id) ON DELETE RESTRICT,
    bundle_id uuid NOT NULL REFERENCES learning.bundles(id) ON DELETE CASCADE,
    PRIMARY KEY (tag_id, bundle_id)
);
CREATE TABLE content.upcoming_course_tags (
    tag_id uuid NOT NULL REFERENCES content.tags(id) ON DELETE RESTRICT,
    upcoming_course_id uuid NOT NULL REFERENCES learning.upcoming_courses(id) ON DELETE CASCADE,
    PRIMARY KEY (tag_id, upcoming_course_id)
);
CREATE TABLE content.event_tags (
    tag_id uuid NOT NULL REFERENCES content.tags(id) ON DELETE RESTRICT,
    event_id uuid NOT NULL REFERENCES community.events(id) ON DELETE CASCADE,
    PRIMARY KEY (tag_id, event_id)
);
CREATE TABLE content.job_tags (
    tag_id uuid NOT NULL REFERENCES content.tags(id) ON DELETE RESTRICT,
    job_id uuid NOT NULL REFERENCES professional.jobs(id) ON DELETE CASCADE,
    PRIMARY KEY (tag_id, job_id)
);

CREATE INDEX content_course_tags_course_idx ON content.course_tags(course_id, tag_id);
CREATE INDEX content_bundle_tags_bundle_idx ON content.bundle_tags(bundle_id, tag_id);
CREATE INDEX content_upcoming_course_tags_course_idx ON content.upcoming_course_tags(upcoming_course_id, tag_id);
CREATE INDEX content_event_tags_event_idx ON content.event_tags(event_id, tag_id);
CREATE INDEX content_job_tags_job_idx ON content.job_tags(job_id, tag_id);

COMMENT ON TABLE content.tags IS 'Governed catalogue tags replacing the legacy denormalized tags table.';
COMMENT ON COLUMN content.tags.administration_version IS 'Optimistic concurrency token for native tag administration.';

-- +goose Down
DROP TABLE IF EXISTS content.job_tags;
DROP TABLE IF EXISTS content.event_tags;
DROP TABLE IF EXISTS content.upcoming_course_tags;
DROP TABLE IF EXISTS content.bundle_tags;
DROP TABLE IF EXISTS content.course_tags;
DROP TABLE IF EXISTS content.tags;
DROP SEQUENCE IF EXISTS content.tag_native_legacy_id_seq;
