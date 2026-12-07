-- +goose Up
CREATE TABLE community.events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    creator_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    category_id uuid REFERENCES learning.categories(id) ON DELETE SET NULL,
    slug text NOT NULL UNIQUE,
    event_type varchar(16) NOT NULL DEFAULT 'online' CHECK (event_type IN ('online','in_person')),
    status varchar(16) NOT NULL DEFAULT 'draft' CHECK (status IN ('published','draft','pending','unpublished','canceled','rejected')),
    is_private boolean NOT NULL DEFAULT false,
    thumbnail_path text,
    cover_path text,
    icon_path text,
    demo_video_source text,
    demo_video_path text,
    sales_count bigint NOT NULL DEFAULT 0 CHECK (sales_count >= 0),
    capacity integer CHECK (capacity IS NULL OR capacity >= 0),
    purchase_limit integer CHECK (purchase_limit IS NULL OR purchase_limit >= 0),
    duration_minutes integer CHECK (duration_minutes IS NULL OR duration_minutes >= 0),
    starts_at timestamptz,
    ends_at timestamptz,
    sales_end_at timestamptz,
    countdown_enabled boolean NOT NULL DEFAULT false,
    countdown_reference varchar(16) CHECK (countdown_reference IS NULL OR countdown_reference IN ('start_date','sales_end_date')),
    timezone text NOT NULL DEFAULT 'UTC',
    support_enabled boolean NOT NULL DEFAULT false,
    certificate_enabled boolean NOT NULL DEFAULT false,
    currency char(3) NOT NULL DEFAULT 'USD' CHECK (currency=upper(currency) AND currency~'^[A-Z]{3}$'),
    reviewer_message text,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at timestamptz
);

CREATE INDEX community_events_public_idx
    ON community.events (starts_at DESC,created_at DESC,id DESC)
    WHERE status='published' AND NOT is_private AND deleted_at IS NULL;
CREATE INDEX community_events_creator_idx
    ON community.events (creator_id,status,updated_at DESC)
    WHERE deleted_at IS NULL;
CREATE INDEX community_events_category_idx
    ON community.events (category_id,status,starts_at DESC)
    WHERE deleted_at IS NULL;

CREATE TABLE community.event_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    event_id uuid NOT NULL REFERENCES community.events(id) ON DELETE CASCADE,
    locale varchar(16) NOT NULL,
    title text NOT NULL CHECK (btrim(title)<>''),
    subtitle text,
    seo_description text,
    summary text,
    description text,
    search_document tsvector GENERATED ALWAYS AS (
        to_tsvector('simple',coalesce(title,'')||' '||coalesce(subtitle,'')||' '||coalesce(summary,'')||' '||coalesce(description,'')||' '||coalesce(seo_description,''))
    ) STORED,
    UNIQUE(event_id,locale)
);

CREATE INDEX community_event_translations_search_idx ON community.event_translations USING gin(search_document);
CREATE INDEX community_event_translations_title_idx ON community.event_translations USING gin(title gin_trgm_ops);

CREATE TABLE community.event_tickets (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    event_id uuid NOT NULL REFERENCES community.events(id) ON DELETE CASCADE,
    price_minor bigint NOT NULL DEFAULT 0 CHECK(price_minor>=0),
    currency char(3) NOT NULL DEFAULT 'USD' CHECK(currency=upper(currency) AND currency~'^[A-Z]{3}$'),
    icon text,
    capacity integer CHECK(capacity IS NULL OR capacity>=0),
    reward_points integer CHECK(reward_points IS NULL OR reward_points>=0),
    discount_percent integer CHECK(discount_percent IS NULL OR discount_percent BETWEEN 0 AND 100),
    discount_starts_at timestamptz,
    discount_ends_at timestamptz,
    display_order integer NOT NULL DEFAULT 0,
    enabled boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX community_event_tickets_event_idx ON community.event_tickets(event_id,enabled,display_order,id);

CREATE TABLE community.event_ticket_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    ticket_id uuid NOT NULL REFERENCES community.event_tickets(id) ON DELETE CASCADE,
    locale varchar(16) NOT NULL,
    title text NOT NULL CHECK(btrim(title)<>''),
    description text,
    options jsonb NOT NULL DEFAULT '[]'::jsonb,
    UNIQUE(ticket_id,locale)
);

CREATE TABLE community.event_speakers (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    event_id uuid NOT NULL REFERENCES community.events(id) ON DELETE CASCADE,
    image_path text,
    external_url text,
    display_order integer NOT NULL DEFAULT 0,
    enabled boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX community_event_speakers_event_idx ON community.event_speakers(event_id,enabled,display_order,id);

CREATE TABLE community.event_speaker_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    speaker_id uuid NOT NULL REFERENCES community.event_speakers(id) ON DELETE CASCADE,
    locale varchar(16) NOT NULL,
    name text NOT NULL CHECK(btrim(name)<>''),
    job_title text,
    description text,
    UNIQUE(speaker_id,locale)
);

CREATE TABLE community.event_locations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    event_id uuid NOT NULL UNIQUE REFERENCES community.events(id) ON DELETE CASCADE,
    legacy_country_id bigint,
    legacy_province_id bigint,
    legacy_city_id bigint,
    legacy_district_id bigint,
    geo_center text,
    address text,
    zip_code text,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE community.event_filter_options (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    event_id uuid NOT NULL REFERENCES community.events(id) ON DELETE CASCADE,
    legacy_filter_option_id bigint NOT NULL,
    UNIQUE(event_id,legacy_filter_option_id)
);

CREATE TABLE community.event_reports (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    reporter_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE CASCADE,
    event_id uuid NOT NULL REFERENCES community.events(id) ON DELETE CASCADE,
    reason text NOT NULL CHECK(btrim(reason)<>''),
    message text,
    status varchar(16) NOT NULL DEFAULT 'open' CHECK(status IN ('open','reviewed','dismissed','actioned')),
    idempotency_key uuid,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX community_event_reports_status_idx ON community.event_reports(status,created_at,id);
CREATE UNIQUE INDEX community_event_reports_reporter_idempotency_idx
    ON community.event_reports(reporter_id,idempotency_key)
    WHERE idempotency_key IS NOT NULL;

CREATE TABLE community.event_ticket_sales (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    buyer_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    ticket_id uuid NOT NULL REFERENCES community.event_tickets(id) ON DELETE RESTRICT,
    legacy_sale_id bigint,
    code text NOT NULL UNIQUE,
    paid_amount_minor bigint NOT NULL CHECK(paid_amount_minor>=0),
    currency char(3) NOT NULL DEFAULT 'USD' CHECK(currency=upper(currency) AND currency~'^[A-Z]{3}$'),
    paid_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX community_event_ticket_sales_buyer_idx ON community.event_ticket_sales(buyer_id,paid_at DESC,id);
CREATE INDEX community_event_ticket_sales_ticket_idx ON community.event_ticket_sales(ticket_id,paid_at DESC,id);

-- +goose Down
DROP TABLE IF EXISTS community.event_ticket_sales;
DROP TABLE IF EXISTS community.event_reports;
DROP TABLE IF EXISTS community.event_filter_options;
DROP TABLE IF EXISTS community.event_locations;
DROP TABLE IF EXISTS community.event_speaker_translations;
DROP TABLE IF EXISTS community.event_speakers;
DROP TABLE IF EXISTS community.event_ticket_translations;
DROP TABLE IF EXISTS community.event_tickets;
DROP TABLE IF EXISTS community.event_translations;
DROP TABLE IF EXISTS community.events;
