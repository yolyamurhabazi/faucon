-- +goose Up
CREATE TABLE research.comments (
    id uuid PRIMARY KEY,
    legacy_id bigint NOT NULL UNIQUE,
    record_id uuid NOT NULL REFERENCES research.records(id) ON DELETE CASCADE,
    author_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    parent_id uuid REFERENCES research.comments(id) ON DELETE CASCADE,
    body text NOT NULL,
    gif_url text,
    status varchar(20) NOT NULL DEFAULT 'published'
        CHECK (status IN ('published', 'pending', 'hidden')),
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    deleted_at timestamptz,
    CONSTRAINT comments_body_or_gif_present
        CHECK (btrim(body) <> '' OR gif_url IS NOT NULL)
);

CREATE INDEX comments_public_thread_idx
    ON research.comments (record_id, parent_id, created_at, id)
    WHERE status = 'published' AND deleted_at IS NULL;

CREATE TABLE research.reactions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE,
    actor_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE CASCADE,
    record_id uuid REFERENCES research.records(id) ON DELETE CASCADE,
    comment_id uuid REFERENCES research.comments(id) ON DELETE CASCADE,
    type varchar(20) NOT NULL DEFAULT 'like'
        CHECK (type IN ('like', 'celebrate', 'support', 'insightful')),
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT reactions_exactly_one_target CHECK (
        (record_id IS NOT NULL AND comment_id IS NULL)
        OR (record_id IS NULL AND comment_id IS NOT NULL)
    )
);

CREATE UNIQUE INDEX reactions_actor_record_idx
    ON research.reactions (actor_id, record_id)
    WHERE record_id IS NOT NULL;
CREATE UNIQUE INDEX reactions_actor_comment_idx
    ON research.reactions (actor_id, comment_id)
    WHERE comment_id IS NOT NULL;
CREATE INDEX reactions_record_type_idx
    ON research.reactions (record_id, type) WHERE record_id IS NOT NULL;
CREATE INDEX reactions_comment_type_idx
    ON research.reactions (comment_id, type) WHERE comment_id IS NOT NULL;

CREATE TABLE research.bookmarks (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE,
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE CASCADE,
    record_id uuid NOT NULL REFERENCES research.records(id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    UNIQUE (account_id, record_id)
);

CREATE INDEX bookmarks_record_idx ON research.bookmarks (record_id, created_at DESC);

CREATE TABLE research.reports (
    id uuid PRIMARY KEY,
    legacy_id bigint NOT NULL UNIQUE,
    reporter_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    record_id uuid NOT NULL REFERENCES research.records(id) ON DELETE CASCADE,
    reason text NOT NULL,
    details text,
    risk_score smallint NOT NULL DEFAULT 0 CHECK (risk_score BETWEEN 0 AND 255),
    status varchar(20) NOT NULL DEFAULT 'open'
        CHECK (status IN ('open', 'reviewing', 'resolved', 'dismissed', 'appealed')),
    moderator_id uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    resolution text,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL
);

CREATE INDEX reports_moderation_idx
    ON research.reports (status, risk_score DESC, created_at);
CREATE INDEX reports_record_idx ON research.reports (record_id, created_at DESC);

-- +goose Down
DROP TABLE IF EXISTS research.reports;
DROP TABLE IF EXISTS research.bookmarks;
DROP TABLE IF EXISTS research.reactions;
DROP TABLE IF EXISTS research.comments;
