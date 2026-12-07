-- +goose Up
CREATE TABLE community.forums (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    parent_id uuid REFERENCES community.forums(id) ON DELETE SET NULL,
    slug text NOT NULL UNIQUE,
    legacy_role_id bigint,
    legacy_group_id bigint,
    icon text,
    cover text,
    status varchar(16) NOT NULL DEFAULT 'active' CHECK (status IN ('active','disabled')),
    is_closed boolean NOT NULL DEFAULT false,
    display_order integer NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE community.forum_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    forum_id uuid NOT NULL REFERENCES community.forums(id) ON DELETE CASCADE,
    locale varchar(16) NOT NULL,
    title text NOT NULL CHECK (btrim(title) <> ''),
    description text,
    UNIQUE (forum_id, locale)
);

CREATE TABLE community.forum_topics (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    creator_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    forum_id uuid NOT NULL REFERENCES community.forums(id) ON DELETE CASCADE,
    slug text NOT NULL UNIQUE,
    title text NOT NULL CHECK (btrim(title) <> ''),
    description text NOT NULL CHECK (btrim(description) <> ''),
    cover text,
    is_pinned boolean NOT NULL DEFAULT false,
    is_closed boolean NOT NULL DEFAULT false,
    is_private boolean NOT NULL DEFAULT false,
    posts_count integer NOT NULL DEFAULT 0 CHECK (posts_count >= 0),
    likes_count integer NOT NULL DEFAULT 0 CHECK (likes_count >= 0),
    views_count bigint NOT NULL DEFAULT 0 CHECK (views_count >= 0),
    idempotency_key uuid,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at timestamptz
);

CREATE UNIQUE INDEX community_forum_topics_creator_idempotency_idx
    ON community.forum_topics (creator_id, idempotency_key)
    WHERE idempotency_key IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX community_forum_topics_public_idx
    ON community.forum_topics (is_pinned DESC, created_at DESC, id DESC)
    WHERE deleted_at IS NULL AND NOT is_private;
CREATE INDEX community_forum_topics_forum_idx
    ON community.forum_topics (forum_id, is_pinned DESC, created_at DESC, id DESC)
    WHERE deleted_at IS NULL;
CREATE INDEX community_forum_topics_search_idx
    ON community.forum_topics USING gin (
        to_tsvector('simple', title || ' ' || description)
    );

CREATE TABLE community.forum_topic_attachments (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    topic_id uuid NOT NULL REFERENCES community.forum_topics(id) ON DELETE CASCADE,
    creator_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    storage_path text NOT NULL CHECK (btrim(storage_path) <> ''),
    original_name text,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE community.forum_topic_posts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    topic_id uuid NOT NULL REFERENCES community.forum_topics(id) ON DELETE CASCADE,
    author_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    parent_id uuid REFERENCES community.forum_topic_posts(id) ON DELETE SET NULL,
    body text NOT NULL CHECK (btrim(body) <> ''),
    attachment_path text,
    is_pinned boolean NOT NULL DEFAULT false,
    likes_count integer NOT NULL DEFAULT 0 CHECK (likes_count >= 0),
    idempotency_key uuid,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at timestamptz
);

CREATE UNIQUE INDEX community_forum_posts_author_idempotency_idx
    ON community.forum_topic_posts (author_id, idempotency_key)
    WHERE idempotency_key IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX community_forum_posts_topic_idx
    ON community.forum_topic_posts (topic_id, is_pinned DESC, created_at, id)
    WHERE deleted_at IS NULL;

CREATE TABLE community.forum_topic_likes (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE CASCADE,
    topic_id uuid REFERENCES community.forum_topics(id) ON DELETE CASCADE,
    post_id uuid REFERENCES community.forum_topic_posts(id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK ((topic_id IS NOT NULL)::integer + (post_id IS NOT NULL)::integer = 1)
);

CREATE UNIQUE INDEX community_forum_topic_likes_unique_idx
    ON community.forum_topic_likes (account_id, topic_id) WHERE topic_id IS NOT NULL;
CREATE UNIQUE INDEX community_forum_post_likes_unique_idx
    ON community.forum_topic_likes (account_id, post_id) WHERE post_id IS NOT NULL;

CREATE TABLE community.forum_topic_bookmarks (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE CASCADE,
    topic_id uuid NOT NULL REFERENCES community.forum_topics(id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (account_id, topic_id)
);

CREATE TABLE community.forum_topic_reports (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    reporter_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE CASCADE,
    topic_id uuid REFERENCES community.forum_topics(id) ON DELETE CASCADE,
    post_id uuid REFERENCES community.forum_topic_posts(id) ON DELETE CASCADE,
    message text NOT NULL CHECK (btrim(message) <> ''),
    status varchar(16) NOT NULL DEFAULT 'open' CHECK (status IN ('open','reviewed','dismissed','actioned')),
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK ((topic_id IS NOT NULL)::integer + (post_id IS NOT NULL)::integer = 1)
);

CREATE TABLE community.forum_featured_topics (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    topic_id uuid NOT NULL REFERENCES community.forum_topics(id) ON DELETE CASCADE,
    icon text,
    display_order integer NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (topic_id)
);

CREATE TABLE community.forum_recommended_topics (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    icon text,
    display_order integer NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE community.forum_recommended_topic_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    recommendation_id uuid NOT NULL REFERENCES community.forum_recommended_topics(id) ON DELETE CASCADE,
    locale varchar(16) NOT NULL,
    title text NOT NULL CHECK (btrim(title) <> ''),
    subtitle text,
    UNIQUE (recommendation_id, locale)
);

CREATE TABLE community.forum_recommended_topic_items (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    recommendation_id uuid NOT NULL REFERENCES community.forum_recommended_topics(id) ON DELETE CASCADE,
    topic_id uuid NOT NULL REFERENCES community.forum_topics(id) ON DELETE CASCADE,
    display_order integer NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (recommendation_id, topic_id)
);

CREATE TABLE community.forum_topic_visits (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    forum_id uuid REFERENCES community.forums(id) ON DELETE CASCADE,
    topic_id uuid REFERENCES community.forum_topics(id) ON DELETE CASCADE,
    account_id uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    anonymous_uid text,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK (forum_id IS NOT NULL OR topic_id IS NOT NULL)
);

CREATE INDEX community_forum_topic_visits_topic_idx
    ON community.forum_topic_visits (topic_id, created_at DESC)
    WHERE topic_id IS NOT NULL;

-- +goose Down
DROP TABLE IF EXISTS community.forum_topic_visits;
DROP TABLE IF EXISTS community.forum_recommended_topic_items;
DROP TABLE IF EXISTS community.forum_recommended_topic_translations;
DROP TABLE IF EXISTS community.forum_recommended_topics;
DROP TABLE IF EXISTS community.forum_featured_topics;
DROP TABLE IF EXISTS community.forum_topic_reports;
DROP TABLE IF EXISTS community.forum_topic_bookmarks;
DROP TABLE IF EXISTS community.forum_topic_likes;
DROP TABLE IF EXISTS community.forum_topic_posts;
DROP TABLE IF EXISTS community.forum_topic_attachments;
DROP TABLE IF EXISTS community.forum_topics;
DROP TABLE IF EXISTS community.forum_translations;
DROP TABLE IF EXISTS community.forums;
