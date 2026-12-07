package research

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (repository *PostgresRepository) ToggleRecordReaction(ctx context.Context, command InteractionCommand) (InteractionAction, error) {
	return repository.toggleResearchReaction(ctx, "record", command)
}

func (repository *PostgresRepository) ToggleCommentReaction(ctx context.Context, command InteractionCommand) (InteractionAction, error) {
	return repository.toggleResearchReaction(ctx, "comment", command)
}

func (repository *PostgresRepository) toggleResearchReaction(ctx context.Context, kind string, command InteractionCommand) (InteractionAction, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return InteractionAction{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	scope := "research." + kind + ".reaction"
	hash := researchInteractionHash(scope, command.TargetID, command.Type, "", "")
	var replay InteractionAction
	reused, err := reserveResearchInteraction(ctx, tx, scope, command.IdempotencyKey, hash, command.ActorID, &replay)
	if err != nil {
		return InteractionAction{}, err
	}
	if reused {
		replay.Reused = true
		if err := tx.Commit(ctx); err != nil {
			return InteractionAction{}, err
		}
		return replay, nil
	}

	recordID := command.TargetID
	if kind == "comment" {
		err = tx.QueryRow(ctx, `SELECT record_id::text FROM research.comments
WHERE id=$1::uuid AND status='published' AND deleted_at IS NULL`, command.TargetID).Scan(&recordID)
		if errors.Is(err, pgx.ErrNoRows) {
			return InteractionAction{}, ErrInteractionNotFound
		}
		if err != nil {
			return InteractionAction{}, err
		}
	}
	if err := repository.ensureResearchInteraction(ctx, tx, recordID, command.ActorID); err != nil {
		return InteractionAction{}, err
	}

	targetColumn := "record_id"
	if kind == "comment" {
		targetColumn = "comment_id"
	}
	var existingID, existingType string
	err = tx.QueryRow(ctx, `SELECT id::text,type FROM research.reactions
WHERE actor_id=$1::uuid AND `+targetColumn+`=$2::uuid FOR UPDATE`, command.ActorID, command.TargetID).Scan(&existingID, &existingType)
	result := InteractionAction{Active: true, Type: command.Type}
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		_, err = tx.Exec(ctx, `INSERT INTO research.reactions(actor_id,`+targetColumn+`,type,created_at,updated_at)
VALUES($1::uuid,$2::uuid,$3,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, command.ActorID, command.TargetID, command.Type)
	case err != nil:
		return InteractionAction{}, err
	case existingType == command.Type:
		result.Active = false
		_, err = tx.Exec(ctx, `DELETE FROM research.reactions WHERE id=$1::uuid`, existingID)
	default:
		_, err = tx.Exec(ctx, `UPDATE research.reactions SET type=$2,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, existingID, command.Type)
	}
	if err != nil {
		return InteractionAction{}, fmt.Errorf("mutate Research reaction: %w", err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*)::bigint FROM research.reactions WHERE `+targetColumn+`=$1::uuid`, command.TargetID).Scan(&result.Count); err != nil {
		return InteractionAction{}, err
	}
	if err := recordResearchInteraction(ctx, tx, command.ActorID, recordID, "ResearchReactionChanged", "research.reaction.changed", kind, command.TargetID, map[string]any{"active": result.Active, "type": command.Type}); err != nil {
		return InteractionAction{}, err
	}
	if err := completeResearchInteraction(ctx, tx, scope, command.IdempotencyKey, result, httpStatusOK); err != nil {
		return InteractionAction{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return InteractionAction{}, err
	}
	return result, nil
}

func (repository *PostgresRepository) ToggleBookmark(ctx context.Context, command InteractionCommand) (InteractionAction, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return InteractionAction{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	const scope = "research.record.bookmark"
	hash := researchInteractionHash(scope, command.TargetID, "", "", "")
	var replay InteractionAction
	reused, err := reserveResearchInteraction(ctx, tx, scope, command.IdempotencyKey, hash, command.ActorID, &replay)
	if err != nil {
		return InteractionAction{}, err
	}
	if reused {
		replay.Reused = true
		if err := tx.Commit(ctx); err != nil {
			return InteractionAction{}, err
		}
		return replay, nil
	}
	if err := repository.ensureResearchInteraction(ctx, tx, command.TargetID, command.ActorID); err != nil {
		return InteractionAction{}, err
	}

	var bookmarkID string
	err = tx.QueryRow(ctx, `SELECT id::text FROM research.bookmarks
WHERE account_id=$1::uuid AND record_id=$2::uuid FOR UPDATE`, command.ActorID, command.TargetID).Scan(&bookmarkID)
	result := InteractionAction{Active: true}
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		_, err = tx.Exec(ctx, `INSERT INTO research.bookmarks(account_id,record_id,created_at,updated_at)
VALUES($1::uuid,$2::uuid,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, command.ActorID, command.TargetID)
	case err != nil:
		return InteractionAction{}, err
	default:
		result.Active = false
		_, err = tx.Exec(ctx, `DELETE FROM research.bookmarks WHERE id=$1::uuid`, bookmarkID)
	}
	if err != nil {
		return InteractionAction{}, fmt.Errorf("mutate Research bookmark: %w", err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*)::bigint FROM research.bookmarks WHERE record_id=$1::uuid`, command.TargetID).Scan(&result.Count); err != nil {
		return InteractionAction{}, err
	}
	if err := recordResearchInteraction(ctx, tx, command.ActorID, command.TargetID, "ResearchBookmarkChanged", "research.bookmark.changed", "record", command.TargetID, map[string]any{"active": result.Active}); err != nil {
		return InteractionAction{}, err
	}
	if err := completeResearchInteraction(ctx, tx, scope, command.IdempotencyKey, result, httpStatusOK); err != nil {
		return InteractionAction{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return InteractionAction{}, err
	}
	return result, nil
}

func (repository *PostgresRepository) CreateComment(ctx context.Context, command CommentCommand) (CommentMutation, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return CommentMutation{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	const scope = "research.comment.create"
	hash := researchInteractionHash(scope, command.RecordID, "", command.ParentID, command.Body)
	var replay struct {
		CommentID string `json:"comment_public_id"`
		Count     int64  `json:"count"`
	}
	reused, err := reserveResearchInteraction(ctx, tx, scope, command.IdempotencyKey, hash, command.ActorID, &replay)
	if err != nil {
		return CommentMutation{}, err
	}
	if reused {
		if err := tx.Commit(ctx); err != nil {
			return CommentMutation{}, err
		}
		comment, err := repository.loadResearchComment(ctx, replay.CommentID, command.ActorID)
		return CommentMutation{Comment: comment, Count: replay.Count, Reused: true}, err
	}
	if err := repository.ensureResearchInteraction(ctx, tx, command.RecordID, command.ActorID); err != nil {
		return CommentMutation{}, err
	}
	if command.ParentID != "" {
		var parentParent string
		err := tx.QueryRow(ctx, `SELECT COALESCE(parent_id::text,'') FROM research.comments
WHERE id=$1::uuid AND record_id=$2::uuid AND status='published' AND deleted_at IS NULL`, command.ParentID, command.RecordID).Scan(&parentParent)
		if errors.Is(err, pgx.ErrNoRows) || parentParent != "" {
			return CommentMutation{}, ErrInteractionParent
		}
		if err != nil {
			return CommentMutation{}, err
		}
	}

	commentID := uuid.NewString()
	if _, err := tx.Exec(ctx, `INSERT INTO research.comments(id,record_id,author_id,parent_id,body,status,created_at,updated_at)
VALUES($1::uuid,$2::uuid,$3::uuid,NULLIF($4,'')::uuid,$5,'published',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`,
		commentID, command.RecordID, command.ActorID, command.ParentID, command.Body); err != nil {
		return CommentMutation{}, fmt.Errorf("create Research comment: %w", err)
	}
	var count int64
	if err := tx.QueryRow(ctx, `SELECT count(*)::bigint FROM research.comments
WHERE record_id=$1::uuid AND status='published' AND deleted_at IS NULL`, command.RecordID).Scan(&count); err != nil {
		return CommentMutation{}, err
	}
	if err := recordResearchInteraction(ctx, tx, command.ActorID, command.RecordID, "ResearchCommentCreated", "research.comment.created", "comment", commentID, map[string]any{"reply": command.ParentID != ""}); err != nil {
		return CommentMutation{}, err
	}
	if err := notifyResearchComment(ctx, tx, command.RecordID, commentID, command.ActorID, command.ParentID); err != nil {
		return CommentMutation{}, err
	}
	response := struct {
		CommentID string `json:"comment_public_id"`
		Count     int64  `json:"count"`
	}{commentID, count}
	if err := completeResearchInteraction(ctx, tx, scope, command.IdempotencyKey, response, httpStatusCreated); err != nil {
		return CommentMutation{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return CommentMutation{}, err
	}
	comment, err := repository.loadResearchComment(ctx, commentID, command.ActorID)
	return CommentMutation{Comment: comment, Count: count}, err
}

func (repository *PostgresRepository) ensureResearchInteraction(ctx context.Context, tx pgx.Tx, recordID, actorID string) error {
	var blocked bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(
    SELECT 1 FROM professional.blocks block
    WHERE (block.blocker_id=$2::uuid AND block.blocked_id=record.owner_id)
       OR (block.blocked_id=$2::uuid AND block.blocker_id=record.owner_id)
)
FROM research.records record
JOIN identity.accounts owner ON owner.id=record.owner_id AND owner.status='active' AND owner.deleted_at IS NULL
WHERE record.id=$1::uuid AND record.deleted_at IS NULL AND record.status='published'
  AND record.published_at IS NOT NULL AND record.published_at<=CURRENT_TIMESTAMP
FOR UPDATE OF record`, recordID, actorID).Scan(&blocked)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrInteractionNotFound
	}
	if err != nil {
		return err
	}
	if blocked {
		return ErrInteractionBlocked
	}
	return nil
}

func (repository *PostgresRepository) loadResearchComment(ctx context.Context, commentID, viewerID string) (Comment, error) {
	var comment Comment
	err := repository.pool.QueryRow(ctx, `SELECT comment.id::text,comment.body,COALESCE(comment.gif_url,''),comment.created_at,
       author.id::text,author.display_name,
       (SELECT count(*)::bigint FROM research.reactions reaction WHERE reaction.comment_id=comment.id),
       COALESCE((SELECT reaction.type FROM research.reactions reaction WHERE reaction.comment_id=comment.id AND reaction.actor_id=$2::uuid LIMIT 1),''),
       comment.author_id=$2::uuid
FROM research.comments comment
JOIN identity.accounts author ON author.id=comment.author_id AND author.status='active' AND author.deleted_at IS NULL
WHERE comment.id=$1::uuid AND comment.status='published' AND comment.deleted_at IS NULL`, commentID, viewerID).Scan(
		&comment.PublicID, &comment.Body, &comment.GIFURL, &comment.CreatedAt,
		&comment.Author.PublicID, &comment.Author.DisplayName, &comment.Reactions,
		&comment.ViewerReaction, &comment.Owner,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Comment{}, ErrInteractionNotFound
	}
	comment.Replies = []Comment{}
	return comment, err
}

func reserveResearchInteraction(ctx context.Context, tx pgx.Tx, scope, key, hash, actorID string, response any) (bool, error) {
	result, err := tx.Exec(ctx, `INSERT INTO platform.idempotency_keys(scope,idempotency_key,request_hash,owner_public_id,expires_at)
VALUES($1,$2,$3,$4::uuid,CURRENT_TIMESTAMP+INTERVAL '24 hours') ON CONFLICT DO NOTHING`, scope, key, hash, actorID)
	if err != nil {
		return false, err
	}
	if result.RowsAffected() == 1 {
		return false, nil
	}
	var storedHash, storedOwner string
	var body []byte
	var completedAt *time.Time
	if err := tx.QueryRow(ctx, `SELECT request_hash,COALESCE(owner_public_id::text,''),response_body,completed_at
FROM platform.idempotency_keys WHERE scope=$1 AND idempotency_key=$2 FOR UPDATE`, scope, key).Scan(&storedHash, &storedOwner, &body, &completedAt); err != nil {
		return false, err
	}
	if storedHash != hash || storedOwner != actorID || completedAt == nil || len(body) == 0 || json.Unmarshal(body, response) != nil {
		return false, ErrInteractionIdempotency
	}
	return true, nil
}

func completeResearchInteraction(ctx context.Context, tx pgx.Tx, scope, key string, response any, status int) error {
	body, err := json.Marshal(response)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE platform.idempotency_keys
SET response_status=$3,response_body=$4::jsonb,completed_at=CURRENT_TIMESTAMP
WHERE scope=$1 AND idempotency_key=$2`, scope, key, status, body)
	return err
}

func researchInteractionHash(action, targetID, reactionType, parentID, body string) string {
	payload, _ := json.Marshal(struct {
		Action       string `json:"action"`
		TargetID     string `json:"target_id"`
		ReactionType string `json:"reaction_type,omitempty"`
		ParentID     string `json:"parent_id,omitempty"`
		Body         string `json:"body,omitempty"`
	}{action, targetID, reactionType, parentID, body})
	digest := sha256.Sum256(payload)
	return hex.EncodeToString(digest[:])
}

func recordResearchInteraction(ctx context.Context, tx pgx.Tx, actorID, recordID, eventType, action, targetType, targetID string, changes map[string]any) error {
	payload, err := json.Marshal(map[string]any{"record_public_id": recordID, "target_type": targetType, "target_public_id": targetID})
	if err != nil {
		return err
	}
	encodedChanges, err := json.Marshal(changes)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata)
VALUES('research_record',$1,$2,$3::jsonb,'{"contains_private_data":false}'::jsonb)`, recordID, eventType, payload); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes)
VALUES($1::uuid,$2,'research_record',$3,$4::jsonb)`, actorID, action, recordID, encodedChanges)
	return err
}

const (
	httpStatusOK      = 200
	httpStatusCreated = 201
)

func normalizeResearchReaction(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}
