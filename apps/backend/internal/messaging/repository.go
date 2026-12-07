package messaging

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	platformdatabase "lms.local/platform/internal/platform/database"
)

type PostgresRepository struct{ pool *pgxpool.Pool }

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

type conversationCursor struct {
	UpdatedAt time.Time `json:"updated_at"`
	ID        string    `json:"id"`
}

func (repository *PostgresRepository) Workspace(ctx context.Context, accountID, activeID, cursor string, limit int) (Workspace, error) {
	limit = bounded(limit, 1, 40, 40)
	var cursorTime *time.Time
	var cursorID string
	if cursor != "" {
		decoded, err := decodeConversationCursor(cursor)
		if err != nil {
			return Workspace{}, err
		}
		cursorTime, cursorID = &decoded.UpdatedAt, decoded.ID
	}
	conversations, err := repository.listConversations(ctx, accountID, "", cursorTime, cursorID, limit+1)
	if err != nil {
		return Workspace{}, err
	}
	workspace := Workspace{Conversations: conversations, UnreadTotal: 0}
	if len(conversations) > limit {
		last := conversations[limit-1]
		workspace.NextCursor = encodeConversationCursor(last.UpdatedAt, last.PublicID)
		workspace.Conversations = conversations[:limit]
	}
	workspace.UnreadTotal, err = repository.UnreadCount(ctx, accountID)
	if err != nil {
		return Workspace{}, err
	}
	selected := strings.TrimSpace(activeID)
	if selected == "" && len(workspace.Conversations) > 0 {
		selected = workspace.Conversations[0].PublicID
	}
	if selected != "" {
		conversation, err := repository.Conversation(ctx, accountID, selected, "", 50)
		if err != nil {
			return Workspace{}, err
		}
		workspace.ActiveConversation = &conversation
	}
	return workspace, nil
}

func (repository *PostgresRepository) Conversation(ctx context.Context, accountID, conversationID, before string, limit int) (Conversation, error) {
	limit = bounded(limit, 1, 100, 50)
	items, err := repository.listConversations(ctx, accountID, conversationID, nil, "", 1)
	if err != nil {
		return Conversation{}, err
	}
	if len(items) == 0 {
		return Conversation{}, ErrConversationNotFound
	}
	conversation := items[0]
	var beforeTime *time.Time
	var beforeID string
	if before != "" {
		var value time.Time
		err := repository.pool.QueryRow(ctx, `SELECT created_at FROM professional.messages WHERE id::text=$1 AND conversation_id=$2::uuid AND deleted_at IS NULL`, before, conversationID).Scan(&value)
		if errors.Is(err, pgx.ErrNoRows) {
			return Conversation{}, ErrMessageNotFound
		}
		if err != nil {
			return Conversation{}, fmt.Errorf("resolve message cursor: %w", err)
		}
		beforeTime, beforeID = &value, before
	}
	rows, err := repository.pool.Query(ctx, messageSelect+`
WHERE message.conversation_id=$1::uuid AND message.deleted_at IS NULL
  AND ($2::timestamptz IS NULL OR (message.created_at,message.id)<($2::timestamptz,$3::uuid))
ORDER BY message.created_at DESC,message.id DESC LIMIT $4`, conversationID, beforeTime, nullableUUID(beforeID), limit+1)
	if err != nil {
		return Conversation{}, fmt.Errorf("query conversation messages: %w", err)
	}
	defer rows.Close()
	messages := make([]Message, 0, limit+1)
	for rows.Next() {
		message, err := scanMessage(rows, accountID)
		if err != nil {
			return Conversation{}, err
		}
		messages = append(messages, message)
	}
	if err := rows.Err(); err != nil {
		return Conversation{}, err
	}
	if len(messages) > limit {
		conversation.HasMore = true
		messages = messages[:limit]
	}
	for left, right := 0, len(messages)-1; left < right; left, right = left+1, right-1 {
		messages[left], messages[right] = messages[right], messages[left]
	}
	conversation.Messages = messages
	if conversation.HasMore && len(messages) > 0 {
		conversation.NextBefore = messages[0].PublicID
	}
	return conversation, nil
}

func (repository *PostgresRepository) listConversations(ctx context.Context, accountID, targetID string, cursorTime *time.Time, cursorID string, limit int) ([]Conversation, error) {
	rows, err := repository.pool.Query(ctx, `
SELECT conversation.id::text,conversation.type,
       COALESCE(NULLIF(conversation.title,''),NULLIF(others.names,''),'Conversation'),
       COALESCE(others.avatar_path,''),COALESCE(latest.body,''),conversation.updated_at,
       (SELECT count(*)::int FROM professional.messages unread
        WHERE unread.conversation_id=conversation.id AND unread.deleted_at IS NULL
          AND unread.sender_id IS DISTINCT FROM $1::uuid
          AND (participant.last_read_at IS NULL OR unread.created_at>participant.last_read_at)),
       participant.muted_until IS NOT NULL AND participant.muted_until>CURRENT_TIMESTAMP,
       participant.archived_at IS NOT NULL
FROM professional.conversation_participants participant
JOIN professional.conversations conversation ON conversation.id=participant.conversation_id AND conversation.deleted_at IS NULL
LEFT JOIN LATERAL (
    SELECT string_agg(account.display_name,', ' ORDER BY account.display_name) names,
           (array_agg(COALESCE(account_profile.avatar_path,'') ORDER BY account.display_name,account.id))[1] avatar_path
    FROM professional.conversation_participants other_participant
    JOIN identity.accounts account ON account.id=other_participant.account_id AND account.status='active' AND account.deleted_at IS NULL
    LEFT JOIN identity.account_profiles account_profile ON account_profile.account_id=account.id
    WHERE other_participant.conversation_id=conversation.id AND other_participant.account_id<>$1::uuid
) others ON true
LEFT JOIN LATERAL (
    SELECT message.body FROM professional.messages message
    WHERE message.conversation_id=conversation.id AND message.deleted_at IS NULL
    ORDER BY message.created_at DESC,message.id DESC LIMIT 1
) latest ON true
WHERE participant.account_id=$1::uuid
  AND ($2::text='' OR conversation.id::text=$2)
  AND ($3::timestamptz IS NULL OR (conversation.updated_at,conversation.id)<($3::timestamptz,$4::uuid))
ORDER BY conversation.updated_at DESC,conversation.id DESC LIMIT $5`, accountID, targetID, cursorTime, nullableUUID(cursorID), limit)
	if err != nil {
		return nil, fmt.Errorf("query conversations: %w", err)
	}
	defer rows.Close()
	items := make([]Conversation, 0, limit)
	ids := make([]string, 0, limit)
	indexes := map[string]int{}
	for rows.Next() {
		var item Conversation
		var updatedAt time.Time
		if err := rows.Scan(&item.PublicID, &item.Type, &item.Title, &item.Avatar, &item.LastMessage, &updatedAt, &item.Unread, &item.Muted, &item.Archived); err != nil {
			return nil, fmt.Errorf("scan conversation: %w", err)
		}
		item.UpdatedAt = updatedAt.UTC().Format(time.RFC3339Nano)
		item.Participants = []Participant{}
		indexes[item.PublicID] = len(items)
		ids = append(ids, item.PublicID)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return items, nil
	}
	participantRows, err := repository.pool.Query(ctx, `
SELECT participant.conversation_id::text,account.id::text,COALESCE(account.username,''),account.display_name,
       COALESCE(account_profile.avatar_path,''),COALESCE(profile.slug,''),COALESCE(profile.professional_title,'')
FROM professional.conversation_participants participant
JOIN identity.accounts account ON account.id=participant.account_id AND account.status='active' AND account.deleted_at IS NULL
LEFT JOIN identity.account_profiles account_profile ON account_profile.account_id=account.id
LEFT JOIN professional.profiles profile ON profile.account_id=account.id AND profile.deleted_at IS NULL
WHERE participant.conversation_id=ANY($1::uuid[]) AND participant.account_id<>$2::uuid
ORDER BY participant.conversation_id,account.display_name,account.id`, ids, accountID)
	if err != nil {
		return nil, fmt.Errorf("query conversation participants: %w", err)
	}
	defer participantRows.Close()
	for participantRows.Next() {
		var conversationID string
		var participant Participant
		if err := participantRows.Scan(&conversationID, &participant.PublicID, &participant.Username, &participant.DisplayName, &participant.Avatar, &participant.PortfolioSlug, &participant.ProfessionalTitle); err != nil {
			return nil, err
		}
		if index, ok := indexes[conversationID]; ok {
			items[index].Participants = append(items[index].Participants, participant)
		}
	}
	return items, participantRows.Err()
}

func (repository *PostgresRepository) UnreadCount(ctx context.Context, accountID string) (int, error) {
	var total int
	err := repository.pool.QueryRow(ctx, `SELECT count(*)::int
FROM professional.messages message
JOIN professional.conversation_participants participant ON participant.conversation_id=message.conversation_id AND participant.account_id=$1::uuid
JOIN professional.conversations conversation ON conversation.id=message.conversation_id AND conversation.deleted_at IS NULL
WHERE message.deleted_at IS NULL AND message.sender_id IS DISTINCT FROM $1::uuid
  AND (participant.last_read_at IS NULL OR message.created_at>participant.last_read_at)`, accountID).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("count unread messages: %w", err)
	}
	return total, nil
}

func (repository *PostgresRepository) Recipients(ctx context.Context, accountID, search string, limit int) (RecipientPage, error) {
	limit = bounded(limit, 1, 20, 12)
	rows, err := repository.pool.Query(ctx, `
SELECT DISTINCT account.id::text,COALESCE(account.username,''),account.display_name,COALESCE(account_profile.avatar_path,''),COALESCE(profile.slug,''),COALESCE(profile.professional_title,'')
FROM professional.connections connection
JOIN identity.accounts account ON account.id=CASE WHEN connection.requester_id=$1::uuid THEN connection.addressee_id ELSE connection.requester_id END
LEFT JOIN identity.account_profiles account_profile ON account_profile.account_id=account.id
LEFT JOIN professional.profiles profile ON profile.account_id=account.id AND profile.deleted_at IS NULL
WHERE connection.status='accepted' AND (connection.requester_id=$1::uuid OR connection.addressee_id=$1::uuid)
  AND account.status='active' AND account.deleted_at IS NULL
  AND NOT EXISTS (SELECT 1 FROM professional.blocks block WHERE (block.blocker_id=$1::uuid AND block.blocked_id=account.id) OR (block.blocker_id=account.id AND block.blocked_id=$1::uuid))
  AND (account.display_name ILIKE $2 ESCAPE '\' OR COALESCE(account.username,'') ILIKE $2 ESCAPE '\' OR COALESCE(profile.professional_title,'') ILIKE $2 ESCAPE '\')
ORDER BY account.display_name,account.id::text LIMIT $3`, accountID, "%"+escapeLike(search)+"%", limit)
	if err != nil {
		return RecipientPage{}, fmt.Errorf("query messaging recipients: %w", err)
	}
	defer rows.Close()
	page := RecipientPage{Recipients: []Participant{}}
	for rows.Next() {
		var participant Participant
		if err := rows.Scan(&participant.PublicID, &participant.Username, &participant.DisplayName, &participant.Avatar, &participant.PortfolioSlug, &participant.ProfessionalTitle); err != nil {
			return RecipientPage{}, err
		}
		page.Recipients = append(page.Recipients, participant)
	}
	return page, rows.Err()
}

func (repository *PostgresRepository) StartDirect(ctx context.Context, accountID, targetIdentifier string) (Conversation, error) {
	return platformdatabase.RetrySerializable(ctx, func() (Conversation, error) {
		return repository.startDirect(ctx, accountID, targetIdentifier)
	})
}

func (repository *PostgresRepository) startDirect(ctx context.Context, accountID, targetIdentifier string) (Conversation, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return Conversation{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	var targetID string
	if strings.HasPrefix(targetIdentifier, "legacy:") {
		legacyID := strings.TrimPrefix(targetIdentifier, "legacy:")
		if legacyID == "" || strings.Trim(legacyID, "0123456789") != "" {
			return Conversation{}, ErrRecipientNotFound
		}
		err = tx.QueryRow(ctx, `SELECT id::text FROM identity.accounts WHERE legacy_id::text=$1 AND status='active' AND deleted_at IS NULL`, legacyID).Scan(&targetID)
	} else {
		err = tx.QueryRow(ctx, `SELECT id::text FROM identity.accounts WHERE (id::text=$1 OR username=$1) AND status='active' AND deleted_at IS NULL`, targetIdentifier).Scan(&targetID)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return Conversation{}, ErrRecipientNotFound
	}
	if err != nil {
		return Conversation{}, err
	}
	if targetID == accountID {
		return Conversation{}, ErrCannotMessage
	}
	pair := []string{accountID, targetID}
	sort.Strings(pair)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, "direct-conversation:"+pair[0]+":"+pair[1]); err != nil {
		return Conversation{}, err
	}
	blocked, err := relationshipBlocked(ctx, tx, accountID, targetID)
	if err != nil {
		return Conversation{}, err
	}
	if blocked {
		return Conversation{}, ErrBlocked
	}
	var conversationID string
	err = tx.QueryRow(ctx, `SELECT conversation.id::text
FROM professional.conversations conversation
JOIN professional.conversation_participants first ON first.conversation_id=conversation.id AND first.account_id=$1::uuid
JOIN professional.conversation_participants second ON second.conversation_id=conversation.id AND second.account_id=$2::uuid
WHERE conversation.type='direct' AND conversation.deleted_at IS NULL
  AND (SELECT count(*) FROM professional.conversation_participants count_participant WHERE count_participant.conversation_id=conversation.id)=2
ORDER BY conversation.updated_at DESC LIMIT 1`, accountID, targetID).Scan(&conversationID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return Conversation{}, err
	}
	if errors.Is(err, pgx.ErrNoRows) {
		var connected bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM professional.connections connection WHERE connection.status='accepted' AND ((connection.requester_id=$1::uuid AND connection.addressee_id=$2::uuid) OR (connection.requester_id=$2::uuid AND connection.addressee_id=$1::uuid)))`, accountID, targetID).Scan(&connected); err != nil {
			return Conversation{}, err
		}
		if !connected {
			return Conversation{}, ErrCannotMessage
		}
		if err := tx.QueryRow(ctx, `INSERT INTO professional.conversations(type,created_by) VALUES('direct',$1::uuid) RETURNING id::text`, accountID).Scan(&conversationID); err != nil {
			return Conversation{}, fmt.Errorf("create direct conversation: %w", err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO professional.conversation_participants(conversation_id,account_id,role) VALUES($1::uuid,$2::uuid,'owner'),($1::uuid,$3::uuid,'member')`, conversationID, accountID, targetID); err != nil {
			return Conversation{}, err
		}
		if err := recordEvent(ctx, tx, accountID, conversationID, "ProfessionalConversationCreated", "professional.conversation.created", map[string]any{"target_public_id": targetID}); err != nil {
			return Conversation{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Conversation{}, err
	}
	return repository.Conversation(ctx, accountID, conversationID, "", 50)
}

func (repository *PostgresRepository) Send(ctx context.Context, command SendCommand) (SendResult, error) {
	return platformdatabase.RetrySerializable(ctx, func() (SendResult, error) {
		return repository.send(ctx, command)
	})
}

func (repository *PostgresRepository) send(ctx context.Context, command SendCommand) (SendResult, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return SendResult{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, "message:"+command.ConversationID+":"+command.SenderID); err != nil {
		return SendResult{}, err
	}
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM professional.conversation_participants participant JOIN professional.conversations conversation ON conversation.id=participant.conversation_id WHERE conversation.id=$1::uuid AND participant.account_id=$2::uuid AND conversation.deleted_at IS NULL)`, command.ConversationID, command.SenderID).Scan(&exists); err != nil {
		return SendResult{}, err
	}
	if !exists {
		return SendResult{}, ErrConversationNotFound
	}
	blocked, err := conversationBlocked(ctx, tx, command.ConversationID, command.SenderID)
	if err != nil {
		return SendResult{}, err
	}
	if blocked {
		return SendResult{}, ErrBlocked
	}
	var messageID string
	err = tx.QueryRow(ctx, `SELECT id::text FROM professional.messages WHERE conversation_id=$1::uuid AND sender_id=$2::uuid AND idempotency_key=$3::uuid AND deleted_at IS NULL`, command.ConversationID, command.SenderID, command.IdempotencyKey).Scan(&messageID)
	if err == nil {
		if err := tx.Commit(ctx); err != nil {
			return SendResult{}, err
		}
		message, err := repository.loadMessage(ctx, messageID, command.SenderID)
		return SendResult{Message: message, Reused: true}, err
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return SendResult{}, err
	}
	var replyID any
	if command.ReplyToID != "" || command.ReplyToLegacyID != nil {
		var value string
		err := tx.QueryRow(ctx, `SELECT id::text FROM professional.messages
WHERE conversation_id=$1::uuid AND deleted_at IS NULL
  AND (($2<>'' AND id::text=$2) OR ($3::bigint IS NOT NULL AND legacy_id=$3::bigint))`, command.ConversationID, command.ReplyToID, command.ReplyToLegacyID).Scan(&value)
		if errors.Is(err, pgx.ErrNoRows) {
			return SendResult{}, ErrMessageNotFound
		}
		if err != nil {
			return SendResult{}, err
		}
		replyID = value
	}
	err = tx.QueryRow(ctx, `INSERT INTO professional.messages(conversation_id,sender_id,reply_to_id,type,body,idempotency_key) VALUES($1::uuid,$2::uuid,$3::uuid,'text',$4,$5::uuid) RETURNING id::text`, command.ConversationID, command.SenderID, replyID, command.Body, command.IdempotencyKey).Scan(&messageID)
	if err != nil {
		return SendResult{}, fmt.Errorf("create professional message: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE professional.conversations SET updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, command.ConversationID); err != nil {
		return SendResult{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE professional.conversation_participants SET last_read_at=CURRENT_TIMESTAMP WHERE conversation_id=$1::uuid AND account_id=$2::uuid`, command.ConversationID, command.SenderID); err != nil {
		return SendResult{}, err
	}
	if err := recordMessageEvent(ctx, tx, command.SenderID, command.ConversationID, messageID); err != nil {
		return SendResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return SendResult{}, err
	}
	message, err := repository.loadMessage(ctx, messageID, command.SenderID)
	return SendResult{Message: message}, err
}

func (repository *PostgresRepository) MarkRead(ctx context.Context, accountID, conversationID string) error {
	result, err := repository.pool.Exec(ctx, `UPDATE professional.conversation_participants participant SET last_read_at=CURRENT_TIMESTAMP
WHERE participant.conversation_id=$1::uuid AND participant.account_id=$2::uuid
  AND EXISTS (SELECT 1 FROM professional.conversations conversation WHERE conversation.id=participant.conversation_id AND conversation.deleted_at IS NULL)`, conversationID, accountID)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return ErrConversationNotFound
	}
	return nil
}

func (repository *PostgresRepository) MarkAllRead(ctx context.Context, accountID string) error {
	_, err := repository.pool.Exec(ctx, `UPDATE professional.conversation_participants SET last_read_at=CURRENT_TIMESTAMP WHERE account_id=$1::uuid`, accountID)
	return err
}

func (repository *PostgresRepository) UpdatePreferences(ctx context.Context, accountID, conversationID string, command PreferenceCommand) (Conversation, error) {
	result, err := repository.pool.Exec(ctx, `UPDATE professional.conversation_participants SET
muted_until=CASE WHEN $3::boolean IS NULL THEN muted_until WHEN $3::boolean THEN CURRENT_TIMESTAMP+INTERVAL '10 years' ELSE NULL END,
archived_at=CASE WHEN $4::boolean IS NULL THEN archived_at WHEN $4::boolean THEN CURRENT_TIMESTAMP ELSE NULL END
WHERE conversation_id=$1::uuid AND account_id=$2::uuid`, conversationID, accountID, command.Muted, command.Archived)
	if err != nil {
		return Conversation{}, err
	}
	if result.RowsAffected() == 0 {
		return Conversation{}, ErrConversationNotFound
	}
	return repository.Conversation(ctx, accountID, conversationID, "", 50)
}

func (repository *PostgresRepository) SearchMessages(ctx context.Context, accountID, conversationID, search string, limit int) ([]Message, error) {
	limit = bounded(limit, 1, 50, 30)
	rows, err := repository.pool.Query(ctx, messageSelect+`
WHERE message.conversation_id=$1::uuid AND message.deleted_at IS NULL AND message.body ILIKE $3 ESCAPE '\'
  AND EXISTS (SELECT 1 FROM professional.conversation_participants participant WHERE participant.conversation_id=message.conversation_id AND participant.account_id=$2::uuid)
ORDER BY message.created_at DESC,message.id DESC LIMIT $4`, conversationID, accountID, "%"+escapeLike(search)+"%", limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Message{}
	for rows.Next() {
		message, err := scanMessage(rows, accountID)
		if err != nil {
			return nil, err
		}
		items = append(items, message)
	}
	if len(items) == 0 {
		var participant bool
		if err := repository.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM professional.conversation_participants WHERE conversation_id=$1::uuid AND account_id=$2::uuid)`, conversationID, accountID).Scan(&participant); err != nil {
			return nil, err
		}
		if !participant {
			return nil, ErrConversationNotFound
		}
	}
	return items, rows.Err()
}

const messageSelect = `SELECT message.id::text,message.body,message.type,message.created_at,
       COALESCE(sender.id::text,''),COALESCE(sender.username,''),COALESCE(sender.display_name,''),COALESCE(sender_profile.avatar_path,''),COALESCE(profile.slug,''),COALESCE(profile.professional_title,''),
       COALESCE(reply.id::text,''),COALESCE(reply.body,'')
FROM professional.messages message
LEFT JOIN identity.accounts sender ON sender.id=message.sender_id
LEFT JOIN identity.account_profiles sender_profile ON sender_profile.account_id=sender.id
LEFT JOIN professional.profiles profile ON profile.account_id=sender.id AND profile.deleted_at IS NULL
LEFT JOIN professional.messages reply ON reply.id=message.reply_to_id AND reply.deleted_at IS NULL`

func (repository *PostgresRepository) loadMessage(ctx context.Context, messageID, viewerID string) (Message, error) {
	row := repository.pool.QueryRow(ctx, messageSelect+` WHERE message.id=$1::uuid AND message.deleted_at IS NULL`, messageID)
	message, err := scanMessage(row, viewerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Message{}, ErrMessageNotFound
	}
	return message, err
}

func scanMessage(row pgx.Row, viewerID string) (Message, error) {
	var message Message
	var sentAt time.Time
	var sender Participant
	var reply MessageReference
	if err := row.Scan(&message.PublicID, &message.Body, &message.Type, &sentAt,
		&sender.PublicID, &sender.Username, &sender.DisplayName, &sender.Avatar, &sender.PortfolioSlug, &sender.ProfessionalTitle,
		&reply.PublicID, &reply.Body); err != nil {
		return Message{}, err
	}
	message.SentAt = sentAt.UTC().Format(time.RFC3339Nano)
	message.Mine = sender.PublicID == viewerID
	if sender.PublicID != "" {
		message.Sender = &sender
	}
	if reply.PublicID != "" {
		message.ReplyTo = &reply
	}
	return message, nil
}

func relationshipBlocked(ctx context.Context, query interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, first, second string) (bool, error) {
	var blocked bool
	err := query.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM professional.blocks block WHERE (block.blocker_id=$1::uuid AND block.blocked_id=$2::uuid) OR (block.blocker_id=$2::uuid AND block.blocked_id=$1::uuid))`, first, second).Scan(&blocked)
	return blocked, err
}

func conversationBlocked(ctx context.Context, query interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, conversationID, senderID string) (bool, error) {
	var blocked bool
	err := query.QueryRow(ctx, `SELECT EXISTS(
SELECT 1 FROM professional.conversation_participants participant
JOIN professional.blocks block ON (block.blocker_id=$2::uuid AND block.blocked_id=participant.account_id) OR (block.blocked_id=$2::uuid AND block.blocker_id=participant.account_id)
WHERE participant.conversation_id=$1::uuid AND participant.account_id<>$2::uuid)`, conversationID, senderID).Scan(&blocked)
	return blocked, err
}

func recordMessageEvent(ctx context.Context, tx pgx.Tx, actorID, conversationID, messageID string) error {
	if _, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata)
VALUES('professional_conversation',$1::text,'ProfessionalMessageSent',jsonb_build_object('conversation_public_id',$1::text,'message_public_id',$2::text,'sender_public_id',$3::text),'{"contains_private_data":false}'::jsonb)`, conversationID, messageID, actorID); err != nil {
		return fmt.Errorf("record professional message event: %w", err)
	}
	_, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes,context)
VALUES($1::uuid,'professional.message.sent','professional_message',$2,'{"created":true}'::jsonb,jsonb_build_object('conversation_public_id',$3::text))`, actorID, messageID, conversationID)
	return err
}

func recordEvent(ctx context.Context, tx pgx.Tx, actorID, aggregateID, eventType, action string, changes map[string]any) error {
	encoded, err := json.Marshal(changes)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata) VALUES('professional_conversation',$1::text,$2::text,jsonb_build_object('conversation_public_id',$1::text),'{"contains_private_data":false}'::jsonb)`, aggregateID, eventType); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes) VALUES($1::uuid,$2,'professional_conversation',$3,$4::jsonb)`, actorID, action, aggregateID, encoded)
	return err
}

func encodeConversationCursor(updatedAt, id string) string {
	parsed, err := time.Parse(time.RFC3339Nano, updatedAt)
	if err != nil {
		return ""
	}
	payload, _ := json.Marshal(conversationCursor{UpdatedAt: parsed, ID: id})
	return base64.RawURLEncoding.EncodeToString(payload)
}

func decodeConversationCursor(value string) (conversationCursor, error) {
	payload, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return conversationCursor{}, ErrInvalidCursor
	}
	var cursor conversationCursor
	if err := json.Unmarshal(payload, &cursor); err != nil || cursor.UpdatedAt.IsZero() || cursor.ID == "" {
		return conversationCursor{}, ErrInvalidCursor
	}
	return cursor, nil
}

func bounded(value, minimum, maximum, fallback int) int {
	if value < minimum {
		return fallback
	}
	if value > maximum {
		return maximum
	}
	return value
}

func nullableUUID(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func escapeLike(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `%`, `\%`)
	return strings.ReplaceAll(value, `_`, `\_`)
}
