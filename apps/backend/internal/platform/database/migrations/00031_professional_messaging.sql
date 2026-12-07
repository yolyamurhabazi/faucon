-- +goose Up
CREATE TABLE professional.connections (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint,
    source_kind varchar(32) NOT NULL DEFAULT 'professional_connection',
    source_legacy_id bigint NOT NULL,
    requester_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE CASCADE,
    addressee_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE CASCADE,
    status varchar(16) NOT NULL DEFAULT 'pending',
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT professional_connection_source_unique UNIQUE (source_kind,source_legacy_id),
    CONSTRAINT professional_connection_accounts_differ CHECK (requester_id<>addressee_id),
    CONSTRAINT professional_connection_source_valid CHECK (source_kind IN ('professional_connection','legacy_follow','professional_follow')),
    CONSTRAINT professional_connection_status_valid CHECK (status IN ('pending','accepted','declined','withdrawn','blocked'))
);

CREATE INDEX professional_connections_requester_status_idx
    ON professional.connections(requester_id,status,updated_at DESC);
CREATE INDEX professional_connections_addressee_status_idx
    ON professional.connections(addressee_id,status,updated_at DESC);

CREATE TABLE professional.blocks (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    blocker_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE CASCADE,
    blocked_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE CASCADE,
    reason text,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT professional_block_accounts_unique UNIQUE (blocker_id,blocked_id),
    CONSTRAINT professional_block_accounts_differ CHECK (blocker_id<>blocked_id)
);

CREATE INDEX professional_blocks_blocked_idx ON professional.blocks(blocked_id,blocker_id);

CREATE TABLE professional.conversations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    type varchar(16) NOT NULL DEFAULT 'direct',
    context_type text,
    context_legacy_id bigint,
    title varchar(255),
    created_by uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at timestamptz,
    CONSTRAINT professional_conversation_type_valid CHECK (type IN ('direct','group','context')),
    CONSTRAINT professional_conversation_context_consistent CHECK (
        (context_type IS NULL AND context_legacy_id IS NULL) OR
        (context_type IS NOT NULL AND context_legacy_id IS NOT NULL)
    )
);

CREATE INDEX professional_conversations_updated_idx
    ON professional.conversations(updated_at DESC,id DESC) WHERE deleted_at IS NULL;

CREATE TABLE professional.conversation_participants (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    conversation_id uuid NOT NULL REFERENCES professional.conversations(id) ON DELETE CASCADE,
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE CASCADE,
    role varchar(16) NOT NULL DEFAULT 'member',
    last_read_at timestamptz,
    muted_until timestamptz,
    archived_at timestamptz,
    joined_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT professional_conversation_participant_unique UNIQUE (conversation_id,account_id),
    CONSTRAINT professional_conversation_participant_role_valid CHECK (role IN ('owner','member'))
);

CREATE INDEX professional_conversation_participants_account_idx
    ON professional.conversation_participants(account_id,conversation_id);

CREATE TABLE professional.messages (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    conversation_id uuid NOT NULL REFERENCES professional.conversations(id) ON DELETE CASCADE,
    sender_id uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    reply_to_id uuid REFERENCES professional.messages(id) ON DELETE SET NULL,
    type varchar(16) NOT NULL DEFAULT 'text',
    body text NOT NULL,
    metadata jsonb NOT NULL DEFAULT '{}'::jsonb,
    idempotency_key uuid,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at timestamptz,
    CONSTRAINT professional_message_type_valid CHECK (type IN ('text','system','file')),
    CONSTRAINT professional_message_body_not_blank CHECK (type='system' OR btrim(body)<>'')
);

CREATE INDEX professional_messages_conversation_cursor_idx
    ON professional.messages(conversation_id,created_at DESC,id DESC) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX professional_messages_idempotency_idx
    ON professional.messages(conversation_id,sender_id,idempotency_key)
    WHERE idempotency_key IS NOT NULL AND deleted_at IS NULL;

REVOKE ALL ON ALL TABLES IN SCHEMA professional FROM PUBLIC;

-- +goose Down
DROP TABLE IF EXISTS professional.messages;
DROP TABLE IF EXISTS professional.conversation_participants;
DROP TABLE IF EXISTS professional.conversations;
DROP TABLE IF EXISTS professional.blocks;
DROP TABLE IF EXISTS professional.connections;
