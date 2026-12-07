-- +goose Up
CREATE TABLE professional.posts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    author_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    publisher_kind varchar(16),
    publisher_id uuid,
    repost_of_id uuid REFERENCES professional.posts(id) ON DELETE SET NULL,
    body text,
    post_type varchar(24) NOT NULL DEFAULT 'post',
    visibility varchar(16) NOT NULL DEFAULT 'public',
    metadata jsonb NOT NULL DEFAULT '{}'::jsonb,
    status varchar(16) NOT NULL DEFAULT 'published',
    language varchar(12) NOT NULL DEFAULT 'fr',
    lifecycle_status varchar(24) NOT NULL DEFAULT 'published',
    comments_enabled boolean NOT NULL DEFAULT true,
    media_status varchar(24) NOT NULL DEFAULT 'none',
    published_at timestamptz,
    scheduled_at timestamptz,
    edited_at timestamptz,
    last_activity_at timestamptz,
    reactions_count bigint NOT NULL DEFAULT 0,
    comments_count bigint NOT NULL DEFAULT 0,
    views_count bigint NOT NULL DEFAULT 0,
    shares_count bigint NOT NULL DEFAULT 0,
    idempotency_key uuid,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at timestamptz,
    CONSTRAINT professional_post_type_valid CHECK (post_type IN ('post','link','poll','project_update')),
    CONSTRAINT professional_post_visibility_valid CHECK (visibility IN ('public','connections','members','private')),
    CONSTRAINT professional_post_status_valid CHECK (status IN ('draft','published','pending','hidden','archived')),
    CONSTRAINT professional_post_lifecycle_valid CHECK (lifecycle_status IN ('draft','scheduled','published','hidden','archived','removed')),
    CONSTRAINT professional_post_publisher_consistent CHECK (
        (publisher_kind IS NULL AND publisher_id IS NULL) OR
        (publisher_kind IN ('startup','project') AND publisher_id IS NOT NULL)
    ),
    CONSTRAINT professional_post_metadata_is_object CHECK (jsonb_typeof(metadata)='object'),
    CONSTRAINT professional_post_counts_nonnegative CHECK (
        reactions_count>=0 AND comments_count>=0 AND views_count>=0 AND shares_count>=0
    )
);

CREATE INDEX professional_posts_public_feed_idx
    ON professional.posts(published_at DESC,id DESC)
    WHERE deleted_at IS NULL AND status='published' AND lifecycle_status='published' AND visibility='public';
CREATE INDEX professional_posts_author_feed_idx
    ON professional.posts(author_id,published_at DESC,id DESC) WHERE deleted_at IS NULL;
CREATE INDEX professional_posts_media_feed_idx
    ON professional.posts(published_at DESC,id DESC)
    WHERE deleted_at IS NULL AND media_status<>'none' AND status='published' AND lifecycle_status='published';
CREATE UNIQUE INDEX professional_posts_idempotency_idx
    ON professional.posts(author_id,idempotency_key) WHERE idempotency_key IS NOT NULL AND deleted_at IS NULL;

CREATE TABLE professional.post_media (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    post_id uuid NOT NULL REFERENCES professional.posts(id) ON DELETE CASCADE,
    type varchar(16) NOT NULL,
    disk varchar(40) NOT NULL DEFAULT 'social',
    path text,
    external_url text,
    title text,
    display_order integer NOT NULL DEFAULT 0,
    original_name text,
    mime_type varchar(120),
    checksum varchar(64),
    size_bytes bigint NOT NULL DEFAULT 0,
    duration_seconds integer,
    width integer,
    height integer,
    orientation varchar(20),
    poster_path text,
    hls_path text,
    variants jsonb NOT NULL DEFAULT '{}'::jsonb,
    alt_text varchar(500),
    caption text,
    subtitles_path text,
    status varchar(24) NOT NULL DEFAULT 'ready',
    processing_error text,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT professional_post_media_type_valid CHECK (type IN ('image','video','document','link')),
    CONSTRAINT professional_post_media_status_valid CHECK (status IN ('pending','scanning','processing','ready','failed','quarantined')),
    CONSTRAINT professional_post_media_location_present CHECK (path IS NOT NULL OR external_url IS NOT NULL),
    CONSTRAINT professional_post_media_size_nonnegative CHECK (size_bytes>=0),
    CONSTRAINT professional_post_media_variants_is_object CHECK (jsonb_typeof(variants)='object')
);

CREATE INDEX professional_post_media_post_idx ON professional.post_media(post_id,display_order,id);
CREATE INDEX professional_post_media_checksum_idx ON professional.post_media(checksum) WHERE checksum IS NOT NULL;

CREATE TABLE professional.comments (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    post_id uuid NOT NULL REFERENCES professional.posts(id) ON DELETE CASCADE,
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    parent_id uuid REFERENCES professional.comments(id) ON DELETE CASCADE,
    body text NOT NULL,
    gif_url text,
    status varchar(16) NOT NULL DEFAULT 'published',
    reactions_count bigint NOT NULL DEFAULT 0,
    idempotency_key uuid,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at timestamptz,
    CONSTRAINT professional_comment_body_not_blank CHECK (btrim(body)<>'' OR gif_url IS NOT NULL),
    CONSTRAINT professional_comment_status_valid CHECK (status IN ('published','pending','hidden','removed')),
    CONSTRAINT professional_comment_reactions_nonnegative CHECK (reactions_count>=0)
);

CREATE INDEX professional_comments_post_cursor_idx
    ON professional.comments(post_id,created_at DESC,id DESC) WHERE deleted_at IS NULL AND status='published';
CREATE INDEX professional_comments_parent_idx
    ON professional.comments(parent_id,created_at,id) WHERE deleted_at IS NULL AND status='published';
CREATE UNIQUE INDEX professional_comments_idempotency_idx
    ON professional.comments(account_id,idempotency_key) WHERE idempotency_key IS NOT NULL AND deleted_at IS NULL;

CREATE TABLE professional.reactions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE CASCADE,
    post_id uuid REFERENCES professional.posts(id) ON DELETE CASCADE,
    comment_id uuid REFERENCES professional.comments(id) ON DELETE CASCADE,
    type varchar(16) NOT NULL DEFAULT 'like',
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT professional_reaction_target_exactly_one CHECK ((post_id IS NOT NULL)::integer+(comment_id IS NOT NULL)::integer=1),
    CONSTRAINT professional_reaction_type_valid CHECK (type IN ('like','celebrate','support','insightful'))
);

CREATE UNIQUE INDEX professional_reactions_post_account_idx
    ON professional.reactions(account_id,post_id) WHERE post_id IS NOT NULL;
CREATE UNIQUE INDEX professional_reactions_comment_account_idx
    ON professional.reactions(account_id,comment_id) WHERE comment_id IS NOT NULL;
CREATE INDEX professional_reactions_post_idx ON professional.reactions(post_id) WHERE post_id IS NOT NULL;
CREATE INDEX professional_reactions_comment_idx ON professional.reactions(comment_id) WHERE comment_id IS NOT NULL;

CREATE TABLE professional.bookmarks (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE CASCADE,
    post_id uuid NOT NULL REFERENCES professional.posts(id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT professional_bookmark_account_post_unique UNIQUE (account_id,post_id)
);

CREATE TABLE professional.post_shares (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    post_id uuid NOT NULL REFERENCES professional.posts(id) ON DELETE CASCADE,
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE CASCADE,
    type varchar(16) NOT NULL DEFAULT 'share',
    destination varchar(80),
    idempotency_key uuid,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT professional_post_share_type_valid CHECK (type IN ('share','copy','repost'))
);

CREATE UNIQUE INDEX professional_post_shares_legacy_action_idx
    ON professional.post_shares(post_id,account_id,type,destination) WHERE legacy_id IS NOT NULL;
CREATE UNIQUE INDEX professional_post_shares_idempotency_idx
    ON professional.post_shares(account_id,idempotency_key) WHERE idempotency_key IS NOT NULL;

CREATE TABLE professional.stories (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    author_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    caption text,
    media_type varchar(16) NOT NULL,
    disk varchar(40) NOT NULL DEFAULT 'social',
    path text NOT NULL,
    mime_type varchar(120) NOT NULL,
    size_bytes bigint NOT NULL DEFAULT 0,
    visibility varchar(16) NOT NULL DEFAULT 'public',
    status varchar(16) NOT NULL DEFAULT 'published',
    views_count bigint NOT NULL DEFAULT 0,
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at timestamptz,
    CONSTRAINT professional_story_media_type_valid CHECK (media_type IN ('image','video')),
    CONSTRAINT professional_story_visibility_valid CHECK (visibility IN ('public','connections','private')),
    CONSTRAINT professional_story_status_valid CHECK (status IN ('published','hidden','removed')),
    CONSTRAINT professional_story_counts_nonnegative CHECK (views_count>=0 AND size_bytes>=0)
);

CREATE INDEX professional_stories_active_idx
    ON professional.stories(expires_at DESC,id DESC)
    WHERE deleted_at IS NULL AND status='published' AND visibility='public';

CREATE TABLE professional.social_events (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    event_type varchar(80) NOT NULL,
    actor_id uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    subject_type varchar(24) NOT NULL,
    subject_id uuid NOT NULL,
    visibility varchar(16) NOT NULL DEFAULT 'public',
    payload jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT professional_social_event_visibility_valid CHECK (visibility IN ('public','connections','members','private')),
    CONSTRAINT professional_social_event_payload_is_object CHECK (jsonb_typeof(payload)='object')
);

CREATE INDEX professional_social_events_cursor_idx ON professional.social_events(id,created_at);

REVOKE ALL ON ALL TABLES IN SCHEMA professional FROM PUBLIC;

-- +goose Down
DROP TABLE IF EXISTS professional.social_events;
DROP TABLE IF EXISTS professional.stories;
DROP TABLE IF EXISTS professional.post_shares;
DROP TABLE IF EXISTS professional.bookmarks;
DROP TABLE IF EXISTS professional.reactions;
DROP TABLE IF EXISTS professional.comments;
DROP TABLE IF EXISTS professional.post_media;
DROP TABLE IF EXISTS professional.posts;
