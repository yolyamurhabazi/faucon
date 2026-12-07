package contact

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
)

type rowScanner interface{ Scan(...any) error }

func (repository *PostgresRepository) ListAdmin(ctx context.Context, query AdminQuery) (AdminPage, error) {
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PerPage < 1 {
		query.PerPage = 20
	}
	var total int
	if err := repository.pool.QueryRow(ctx, `
SELECT count(*)::int FROM platform.contact_messages value
WHERE value.deleted_at IS NULL
  AND ($1='' OR value.status=$1)
  AND ($2='' OR value.name ILIKE '%'||$2||'%' OR value.email ILIKE '%'||$2||'%'
       OR value.subject ILIKE '%'||$2||'%' OR value.message ILIKE '%'||$2||'%')`, query.Status, query.Search).Scan(&total); err != nil {
		return AdminPage{}, fmt.Errorf("count contact messages: %w", err)
	}
	rows, err := repository.pool.Query(ctx, `
SELECT value.id::text,value.name,value.email,value.phone,value.subject,value.message,value.status,
       COALESCE(value.reply,''),value.reply_delivery_status,COALESCE(value.reply_delivery_error,''),
       value.submitted_at,value.replied_at,value.reply_delivered_at
FROM platform.contact_messages value
WHERE value.deleted_at IS NULL
  AND ($1='' OR value.status=$1)
  AND ($2='' OR value.name ILIKE '%'||$2||'%' OR value.email ILIKE '%'||$2||'%'
       OR value.subject ILIKE '%'||$2||'%' OR value.message ILIKE '%'||$2||'%')
ORDER BY CASE value.status WHEN 'pending' THEN 0 WHEN 'replied' THEN 1 WHEN 'closed' THEN 2 ELSE 3 END,
         value.submitted_at DESC,value.id DESC
LIMIT $3 OFFSET $4`, query.Status, query.Search, query.PerPage, (query.Page-1)*query.PerPage)
	if err != nil {
		return AdminPage{}, fmt.Errorf("list contact messages: %w", err)
	}
	defer rows.Close()
	items := make([]AdminMessage, 0, query.PerPage)
	for rows.Next() {
		item, scanErr := scanAdminMessage(rows)
		if scanErr != nil {
			return AdminPage{}, fmt.Errorf("scan contact message: %w", scanErr)
		}
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		return AdminPage{}, fmt.Errorf("iterate contact messages: %w", err)
	}
	last := int(math.Ceil(float64(total) / float64(query.PerPage)))
	if last < 1 {
		last = 1
	}
	return AdminPage{Items: items, Page: PageMetadata{CurrentPage: query.Page, LastPage: last, PerPage: query.PerPage, Total: total}}, nil
}

func (repository *PostgresRepository) FindAdmin(ctx context.Context, identifier string) (AdminMessage, error) {
	item, err := scanAdminMessage(repository.pool.QueryRow(ctx, `
SELECT value.id::text,value.name,value.email,value.phone,value.subject,value.message,value.status,
       COALESCE(value.reply,''),value.reply_delivery_status,COALESCE(value.reply_delivery_error,''),
       value.submitted_at,value.replied_at,value.reply_delivered_at
FROM platform.contact_messages value WHERE value.id=$1::uuid AND value.deleted_at IS NULL`, identifier))
	if errors.Is(err, pgx.ErrNoRows) {
		return AdminMessage{}, ErrNotFound
	}
	if err != nil {
		return AdminMessage{}, fmt.Errorf("find contact message: %w", err)
	}
	return item, nil
}

func (repository *PostgresRepository) Reply(ctx context.Context, command ReplyCommand) (MutationReceipt, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationReceipt{}, fmt.Errorf("begin contact reply: %w", err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	var existingRequest, existingHash, status string
	if err = tx.QueryRow(ctx, `SELECT COALESCE(reply_request_id::text,''),COALESCE(reply_request_hash,''),status
FROM platform.contact_messages WHERE id=$1::uuid AND deleted_at IS NULL FOR UPDATE`, command.MessageID).
		Scan(&existingRequest, &existingHash, &status); errors.Is(err, pgx.ErrNoRows) {
		return MutationReceipt{}, ErrNotFound
	} else if err != nil {
		return MutationReceipt{}, fmt.Errorf("lock contact message for reply: %w", err)
	}
	if existingRequest != "" {
		if existingRequest != command.RequestID || existingHash != command.RequestHash {
			return MutationReceipt{}, ErrInvalidState
		}
		item, loadErr := scanAdminMessage(tx.QueryRow(ctx, adminMessageByIDSQL, command.MessageID))
		if loadErr != nil {
			return MutationReceipt{}, fmt.Errorf("load replayed contact reply: %w", loadErr)
		}
		if err = tx.Commit(ctx); err != nil {
			return MutationReceipt{}, fmt.Errorf("commit replayed contact reply: %w", err)
		}
		return MutationReceipt{Message: item, Reused: true}, nil
	}
	if status != "pending" {
		return MutationReceipt{}, ErrInvalidState
	}
	if _, err = tx.Exec(ctx, `UPDATE platform.contact_messages SET reply=$2,status='replied',replied_at=CURRENT_TIMESTAMP,
reply_request_id=$3::uuid,reply_request_hash=$4,reply_requested_at=CURRENT_TIMESTAMP,
reply_delivery_status='pending',reply_delivery_attempts=0,reply_delivery_next_attempt_at=CURRENT_TIMESTAMP,
reply_delivery_locked_by=NULL,reply_delivery_locked_at=NULL,reply_delivery_error=NULL,reply_delivered_at=NULL,
updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, command.MessageID, command.Reply, command.RequestID, command.RequestHash); err != nil {
		return MutationReceipt{}, fmt.Errorf("store contact reply: %w", err)
	}
	if err = recordContactAdministration(ctx, tx, command.ActorID, "contact.reply_requested", command.MessageID, command.CorrelationID, command.RequestID, command.IPAddress, command.UserAgent, `{"status":{"from":"pending","to":"replied"}}`, "ContactMessageReplyRequested"); err != nil {
		return MutationReceipt{}, err
	}
	item, err := scanAdminMessage(tx.QueryRow(ctx, adminMessageByIDSQL, command.MessageID))
	if err != nil {
		return MutationReceipt{}, fmt.Errorf("load contact reply: %w", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return MutationReceipt{}, fmt.Errorf("commit contact reply: %w", err)
	}
	return MutationReceipt{Message: item}, nil
}

func (repository *PostgresRepository) Delete(ctx context.Context, command DeleteCommand) (bool, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return false, fmt.Errorf("begin contact deletion: %w", err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	var existingRequest string
	var deleted bool
	if err = tx.QueryRow(ctx, `SELECT COALESCE(delete_request_id::text,''),deleted_at IS NOT NULL
FROM platform.contact_messages WHERE id=$1::uuid FOR UPDATE`, command.MessageID).Scan(&existingRequest, &deleted); errors.Is(err, pgx.ErrNoRows) {
		return false, ErrNotFound
	} else if err != nil {
		return false, fmt.Errorf("lock contact message for deletion: %w", err)
	}
	if deleted {
		if existingRequest == command.RequestID {
			if err = tx.Commit(ctx); err != nil {
				return false, fmt.Errorf("commit replayed contact deletion: %w", err)
			}
			return true, nil
		}
		return false, ErrNotFound
	}
	if _, err = tx.Exec(ctx, `UPDATE platform.contact_messages SET status='closed',delete_request_id=$2::uuid,
deleted_at=CURRENT_TIMESTAMP,reply_delivery_status=CASE WHEN reply_delivery_status IN ('pending','processing','failed') THEN 'not_requested' ELSE reply_delivery_status END,
reply_delivery_locked_by=NULL,reply_delivery_locked_at=NULL,reply_delivery_next_attempt_at=NULL,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, command.MessageID, command.RequestID); err != nil {
		return false, fmt.Errorf("delete contact message: %w", err)
	}
	if err = recordContactAdministration(ctx, tx, command.ActorID, "contact.deleted", command.MessageID, command.CorrelationID, command.RequestID, command.IPAddress, command.UserAgent, `{"deleted":true}`, "ContactMessageDeleted"); err != nil {
		return false, err
	}
	if err = tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit contact deletion: %w", err)
	}
	return false, nil
}

func (repository *PostgresRepository) ClaimReply(ctx context.Context, workerID string, now time.Time) (ReplyDelivery, error) {
	var delivery ReplyDelivery
	err := repository.pool.QueryRow(ctx, `
WITH candidate AS (
  SELECT id FROM platform.contact_messages
  WHERE deleted_at IS NULL AND reply_delivery_status IN ('pending','failed')
    AND reply_delivery_attempts < 5
    AND COALESCE(reply_delivery_next_attempt_at,'epoch'::timestamptz) <= $2
    AND (reply_delivery_locked_at IS NULL OR reply_delivery_locked_at < $2 - interval '5 minutes')
  ORDER BY reply_requested_at,id FOR UPDATE SKIP LOCKED LIMIT 1
)
UPDATE platform.contact_messages value SET reply_delivery_status='processing',reply_delivery_locked_by=$1,
reply_delivery_locked_at=$2,reply_delivery_attempts=value.reply_delivery_attempts+1,reply_delivery_error=NULL,updated_at=$2
FROM candidate WHERE value.id=candidate.id
RETURNING value.id::text,value.email,value.name,value.subject,COALESCE(value.reply,''),value.reply_delivery_attempts`, workerID, now).
		Scan(&delivery.MessageID, &delivery.Email, &delivery.Name, &delivery.Subject, &delivery.Reply, &delivery.Attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return ReplyDelivery{}, ErrNotFound
	}
	if err != nil {
		return ReplyDelivery{}, fmt.Errorf("claim contact reply delivery: %w", err)
	}
	return delivery, nil
}

func (repository *PostgresRepository) MarkReplyDelivered(ctx context.Context, messageID, workerID string, now time.Time) error {
	result, err := repository.pool.Exec(ctx, `UPDATE platform.contact_messages SET reply_delivery_status='sent',reply_delivered_at=$3,
reply_delivery_locked_by=NULL,reply_delivery_locked_at=NULL,reply_delivery_next_attempt_at=NULL,reply_delivery_error=NULL,updated_at=$3
WHERE id=$1::uuid AND reply_delivery_status='processing' AND reply_delivery_locked_by=$2`, messageID, workerID, now)
	if err != nil {
		return fmt.Errorf("mark contact reply delivered: %w", err)
	}
	if result.RowsAffected() != 1 {
		return ErrInvalidState
	}
	return nil
}

func (repository *PostgresRepository) MarkReplyFailed(ctx context.Context, messageID, workerID, reason string, next time.Time) error {
	result, err := repository.pool.Exec(ctx, `UPDATE platform.contact_messages SET reply_delivery_status='failed',
reply_delivery_locked_by=NULL,reply_delivery_locked_at=NULL,reply_delivery_next_attempt_at=$4,reply_delivery_error=left($3,500),updated_at=CURRENT_TIMESTAMP
WHERE id=$1::uuid AND reply_delivery_status='processing' AND reply_delivery_locked_by=$2`, messageID, workerID, reason, next)
	if err != nil {
		return fmt.Errorf("mark contact reply failed: %w", err)
	}
	if result.RowsAffected() != 1 {
		return ErrInvalidState
	}
	return nil
}

const adminMessageByIDSQL = `SELECT value.id::text,value.name,value.email,value.phone,value.subject,value.message,value.status,
COALESCE(value.reply,''),value.reply_delivery_status,COALESCE(value.reply_delivery_error,''),value.submitted_at,value.replied_at,value.reply_delivered_at
FROM platform.contact_messages value WHERE value.id=$1::uuid AND value.deleted_at IS NULL`

func scanAdminMessage(row rowScanner) (AdminMessage, error) {
	var item AdminMessage
	err := row.Scan(&item.PublicID, &item.Name, &item.Email, &item.Phone, &item.Subject, &item.Message, &item.Status,
		&item.Reply, &item.ReplyDelivery, &item.ReplyDeliveryError, &item.SubmittedAt, &item.RepliedAt, &item.ReplyDeliveredAt)
	return item, err
}

func recordContactAdministration(ctx context.Context, tx pgx.Tx, actorID, action, messageID, correlationID, requestID, ipAddress, userAgent, changes, eventType string) error {
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,correlation_id,request_id,ip_address,user_agent,changes)
VALUES($1::uuid,$2,'contact_message',$3,NULLIF($4,''),NULLIF($5,''),NULLIF($6,'')::inet,NULLIF($7,''),$8::jsonb)`, actorID, action, messageID, correlationID, requestID, ipAddress, userAgent, changes); err != nil {
		return fmt.Errorf("record contact administration audit: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata)
VALUES('contact_message',$1,$2,jsonb_build_object('contact_message_public_id',$1::text),'{"contains_private_data":false}'::jsonb)`, messageID, eventType); err != nil {
		return fmt.Errorf("record contact administration event: %w", err)
	}
	return nil
}
