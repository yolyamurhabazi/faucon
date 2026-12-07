-- +goose Up
CREATE TABLE platform.notifications (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    recipient_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE CASCADE,
    sender_id uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    sender_type varchar(20) NOT NULL DEFAULT 'system'
        CHECK (sender_type IN ('system','administrator','account')),
    category varchar(40) NOT NULL DEFAULT 'general'
        CHECK (category ~ '^[a-z][a-z0-9_]{1,39}$'),
    template_code varchar(80),
    title_i18n jsonb NOT NULL,
    body_i18n jsonb NOT NULL,
    action_url text,
    resource_type varchar(60),
    resource_public_id text,
    data jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    expires_at timestamptz,
    deleted_at timestamptz,
    CONSTRAINT platform_notifications_title_object CHECK (
        jsonb_typeof(title_i18n)='object' AND title_i18n <> '{}'::jsonb
    ),
    CONSTRAINT platform_notifications_body_object CHECK (
        jsonb_typeof(body_i18n)='object' AND body_i18n <> '{}'::jsonb
    ),
    CONSTRAINT platform_notifications_data_object CHECK (jsonb_typeof(data)='object'),
    CONSTRAINT platform_notifications_action_internal CHECK (
        action_url IS NULL OR action_url ~ '^/[A-Za-z0-9/_?&=%+.,:#-]*$'
    )
);

CREATE INDEX platform_notifications_recipient_idx
    ON platform.notifications(recipient_id,created_at DESC,id DESC)
    WHERE deleted_at IS NULL;
CREATE INDEX platform_notifications_resource_idx
    ON platform.notifications(resource_type,resource_public_id,created_at DESC)
    WHERE resource_type IS NOT NULL AND resource_public_id IS NOT NULL;

CREATE TABLE platform.notification_receipts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    notification_id uuid NOT NULL REFERENCES platform.notifications(id) ON DELETE CASCADE,
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE CASCADE,
    read_at timestamptz,
    dismissed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(notification_id,account_id)
);

CREATE INDEX platform_notification_receipts_account_idx
    ON platform.notification_receipts(account_id,read_at,dismissed_at,notification_id);

COMMENT ON TABLE platform.notifications IS
    'Private user notifications. Localized title/body snapshots avoid rendering untrusted templates at read time.';
COMMENT ON TABLE platform.notification_receipts IS
    'Per-account read and dismissal state; absence means unread and visible.';

-- +goose Down
DROP TABLE IF EXISTS platform.notification_receipts;
DROP TABLE IF EXISTS platform.notifications;
