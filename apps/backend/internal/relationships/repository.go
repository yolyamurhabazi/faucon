package relationships

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	platformdatabase "lms.local/platform/internal/platform/database"
)

const (
	requestScope    = "professional.relationship.request"
	respondScope    = "professional.relationship.respond"
	disconnectScope = "professional.relationship.disconnect"
	followScope     = "professional.relationship.follow"
	blockScope      = "professional.relationship.block"
	unblockScope    = "professional.relationship.unblock"
)

type PostgresRepository struct{ pool *pgxpool.Pool }

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (repository *PostgresRepository) Load(ctx context.Context, accountID string) (Workspace, error) {
	rows, err := repository.pool.Query(ctx, `SELECT relation.id::text,relation.status,relation.source_kind,relation.created_at,
       account.id::text,COALESCE(account.username,''),account.display_name,COALESCE(account_profile.avatar_path,''),
       COALESCE(profile.slug,''),COALESCE(profile.professional_title,''),account.contact_verified,
       CASE WHEN relation.requester_id=$1::uuid THEN 'outgoing' ELSE 'incoming' END
FROM professional.connections relation
JOIN identity.accounts account ON account.id=CASE WHEN relation.requester_id=$1::uuid THEN relation.addressee_id ELSE relation.requester_id END
LEFT JOIN identity.account_profiles account_profile ON account_profile.account_id=account.id
LEFT JOIN professional.profiles profile ON profile.account_id=account.id AND profile.deleted_at IS NULL
WHERE (relation.requester_id=$1::uuid OR relation.addressee_id=$1::uuid)
  AND account.status='active' AND account.deleted_at IS NULL
ORDER BY relation.updated_at DESC,relation.id DESC`, accountID)
	if err != nil {
		return Workspace{}, fmt.Errorf("load professional relationships: %w", err)
	}
	defer rows.Close()
	workspace := Workspace{Incoming: []Relationship{}, Outgoing: []Relationship{}, Connections: []Relationship{}, Following: []Relationship{}, Blocked: []Relationship{}, Suggestions: []Person{}}
	for rows.Next() {
		var item Relationship
		var source, direction string
		var created time.Time
		if err := rows.Scan(&item.PublicID, &item.Status, &source, &created, &item.Person.PublicID, &item.Person.Username, &item.Person.DisplayName, &item.Person.Avatar, &item.Person.ProfileSlug, &item.Person.ProfessionalTitle, &item.Person.ContactVerified, &direction); err != nil {
			return Workspace{}, err
		}
		item.CreatedAt = created.UTC().Format(time.RFC3339Nano)
		if source == "native_follow" || source == "professional_follow" || source == "legacy_follow" {
			if direction == "outgoing" && item.Status == "accepted" {
				workspace.Following = append(workspace.Following, item)
			}
			continue
		}
		switch {
		case item.Status == "pending" && direction == "incoming":
			workspace.Incoming = append(workspace.Incoming, item)
		case item.Status == "pending":
			workspace.Outgoing = append(workspace.Outgoing, item)
		case item.Status == "accepted":
			workspace.Connections = append(workspace.Connections, item)
		}
	}
	if err := rows.Err(); err != nil {
		return Workspace{}, err
	}
	workspace.Blocked, err = repository.loadBlocked(ctx, accountID)
	if err != nil {
		return Workspace{}, err
	}
	workspace.Suggestions, err = repository.loadSuggestions(ctx, accountID)
	if err != nil {
		return Workspace{}, err
	}
	workspace.Counts = Counts{Connections: len(workspace.Connections), Incoming: len(workspace.Incoming), Outgoing: len(workspace.Outgoing), Following: len(workspace.Following), Blocked: len(workspace.Blocked)}
	return workspace, nil
}

func (repository *PostgresRepository) loadBlocked(ctx context.Context, accountID string) ([]Relationship, error) {
	rows, err := repository.pool.Query(ctx, `SELECT block.id::text,block.created_at,account.id::text,COALESCE(account.username,''),account.display_name,
COALESCE(account_profile.avatar_path,''),COALESCE(profile.slug,''),COALESCE(profile.professional_title,''),account.contact_verified
FROM professional.blocks block JOIN identity.accounts account ON account.id=block.blocked_id
LEFT JOIN identity.account_profiles account_profile ON account_profile.account_id=account.id
LEFT JOIN professional.profiles profile ON profile.account_id=account.id AND profile.deleted_at IS NULL
WHERE block.blocker_id=$1::uuid ORDER BY block.created_at DESC,block.id DESC`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Relationship{}
	for rows.Next() {
		var item Relationship
		var created time.Time
		item.Status = "blocked"
		if err := rows.Scan(&item.PublicID, &created, &item.Person.PublicID, &item.Person.Username, &item.Person.DisplayName, &item.Person.Avatar, &item.Person.ProfileSlug, &item.Person.ProfessionalTitle, &item.Person.ContactVerified); err != nil {
			return nil, err
		}
		item.CreatedAt = created.UTC().Format(time.RFC3339Nano)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (repository *PostgresRepository) loadSuggestions(ctx context.Context, accountID string) ([]Person, error) {
	rows, err := repository.pool.Query(ctx, `SELECT account.id::text,COALESCE(account.username,''),account.display_name,COALESCE(account_profile.avatar_path,''),profile.slug,COALESCE(profile.professional_title,''),account.contact_verified
FROM professional.profiles profile JOIN identity.accounts account ON account.id=profile.account_id
LEFT JOIN identity.account_profiles account_profile ON account_profile.account_id=account.id
WHERE profile.is_public AND profile.deleted_at IS NULL AND account.id<>$1::uuid AND account.status='active' AND account.deleted_at IS NULL
AND NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE (block.blocker_id=$1::uuid AND block.blocked_id=account.id) OR (block.blocker_id=account.id AND block.blocked_id=$1::uuid))
AND NOT EXISTS(SELECT 1 FROM professional.connections relation WHERE relation.status IN ('pending','accepted') AND relation.source_kind NOT IN ('native_follow','professional_follow','legacy_follow') AND ((relation.requester_id=$1::uuid AND relation.addressee_id=account.id) OR (relation.requester_id=account.id AND relation.addressee_id=$1::uuid)))
ORDER BY account.contact_verified DESC,profile.updated_at DESC,account.id LIMIT 8`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Person{}
	for rows.Next() {
		var item Person
		if err := rows.Scan(&item.PublicID, &item.Username, &item.DisplayName, &item.Avatar, &item.ProfileSlug, &item.ProfessionalTitle, &item.ContactVerified); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (repository *PostgresRepository) Request(ctx context.Context, actorID, targetID, key string) (Action, error) {
	return repository.mutate(ctx, requestScope, actorID, key, map[string]string{"target_id": targetID}, func(tx pgx.Tx) (Action, error) {
		if err := validateTarget(ctx, tx, actorID, targetID, true); err != nil {
			return Action{}, err
		}
		if err := lockPair(ctx, tx, actorID, targetID); err != nil {
			return Action{}, err
		}
		var id, requester, status string
		err := tx.QueryRow(ctx, `SELECT id::text,requester_id::text,status FROM professional.connections WHERE source_kind NOT IN ('native_follow','professional_follow','legacy_follow') AND status IN ('pending','accepted') AND ((requester_id=$1::uuid AND addressee_id=$2::uuid) OR (requester_id=$2::uuid AND addressee_id=$1::uuid)) ORDER BY updated_at DESC LIMIT 1 FOR UPDATE`, actorID, targetID).Scan(&id, &requester, &status)
		created := false
		if errors.Is(err, pgx.ErrNoRows) {
			id, created, status = uuid.NewString(), true, "pending"
			if _, err = tx.Exec(ctx, `INSERT INTO professional.connections(id,source_kind,source_legacy_id,requester_id,addressee_id,status) VALUES($1::uuid,'native_connection',NULL,$2::uuid,$3::uuid,'pending')`, id, actorID, targetID); err != nil {
				return Action{}, err
			}
			if err = notify(ctx, tx, targetID, "Nouvelle invitation", "New connection request", "Une personne souhaite rejoindre votre réseau professionnel.", "Someone wants to join your professional network.", id); err != nil {
				return Action{}, err
			}
		} else if err != nil {
			return Action{}, err
		} else if status == "pending" && requester == targetID {
			status = "accepted"
			if _, err = tx.Exec(ctx, `UPDATE professional.connections SET status='accepted',updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, id); err != nil {
				return Action{}, err
			}
			if err = notify(ctx, tx, targetID, "Invitation acceptée", "Connection request accepted", "Votre invitation professionnelle a été acceptée.", "Your professional connection request was accepted.", id); err != nil {
				return Action{}, err
			}
		}
		action := "professional.connection.requested"
		event := "ProfessionalConnectionRequested"
		if status == "accepted" {
			action, event = "professional.connection.accepted", "ProfessionalConnectionAccepted"
		}
		if err = record(ctx, tx, actorID, targetID, id, action, event); err != nil {
			return Action{}, err
		}
		return Action{PublicID: id, Status: status, Active: true, Created: created}, nil
	})
}

func (repository *PostgresRepository) Respond(ctx context.Context, actorID, connectionID, decision, key string) (Action, error) {
	return repository.mutate(ctx, respondScope, actorID, key, map[string]string{"connection_id": connectionID, "decision": decision}, func(tx pgx.Tx) (Action, error) {
		var requester string
		err := tx.QueryRow(ctx, `SELECT requester_id::text FROM professional.connections WHERE id=$1::uuid AND addressee_id=$2::uuid AND status='pending' AND source_kind NOT IN ('native_follow','professional_follow','legacy_follow') FOR UPDATE`, connectionID, actorID).Scan(&requester)
		if errors.Is(err, pgx.ErrNoRows) {
			return Action{}, ErrNotFound
		}
		if err != nil {
			return Action{}, err
		}
		status := "declined"
		if decision == "accept" {
			status = "accepted"
		}
		if _, err = tx.Exec(ctx, `UPDATE professional.connections SET status=$2,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, connectionID, status); err != nil {
			return Action{}, err
		}
		if status == "accepted" {
			if err = notify(ctx, tx, requester, "Invitation acceptée", "Connection request accepted", "Votre invitation professionnelle a été acceptée.", "Your professional connection request was accepted.", connectionID); err != nil {
				return Action{}, err
			}
		}
		if err = record(ctx, tx, actorID, requester, connectionID, "professional.connection."+status, "ProfessionalConnection"+title(status)); err != nil {
			return Action{}, err
		}
		return Action{PublicID: connectionID, Status: status, Active: status == "accepted"}, nil
	})
}

func (repository *PostgresRepository) Disconnect(ctx context.Context, actorID, connectionID, key string) (Action, error) {
	return repository.mutate(ctx, disconnectScope, actorID, key, map[string]string{"connection_id": connectionID}, func(tx pgx.Tx) (Action, error) {
		var target string
		err := tx.QueryRow(ctx, `SELECT CASE WHEN requester_id=$2::uuid THEN addressee_id::text ELSE requester_id::text END FROM professional.connections WHERE id=$1::uuid AND (requester_id=$2::uuid OR addressee_id=$2::uuid) AND status IN ('pending','accepted') AND source_kind NOT IN ('native_follow','professional_follow','legacy_follow') FOR UPDATE`, connectionID, actorID).Scan(&target)
		if errors.Is(err, pgx.ErrNoRows) {
			return Action{}, ErrNotFound
		}
		if err != nil {
			return Action{}, err
		}
		if _, err = tx.Exec(ctx, `UPDATE professional.connections SET status='withdrawn',updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, connectionID); err != nil {
			return Action{}, err
		}
		if err = record(ctx, tx, actorID, target, connectionID, "professional.connection.removed", "ProfessionalConnectionRemoved"); err != nil {
			return Action{}, err
		}
		return Action{PublicID: connectionID, Status: "withdrawn", Active: false}, nil
	})
}

func (repository *PostgresRepository) ToggleFollow(ctx context.Context, actorID, targetID, key string) (Action, error) {
	return repository.mutate(ctx, followScope, actorID, key, map[string]string{"target_id": targetID}, func(tx pgx.Tx) (Action, error) {
		if err := validateTarget(ctx, tx, actorID, targetID, true); err != nil {
			return Action{}, err
		}
		if err := lockPair(ctx, tx, actorID, targetID); err != nil {
			return Action{}, err
		}
		var id string
		err := tx.QueryRow(ctx, `SELECT id::text FROM professional.connections WHERE requester_id=$1::uuid AND addressee_id=$2::uuid AND source_kind IN ('native_follow','professional_follow','legacy_follow') AND status='accepted' ORDER BY updated_at DESC LIMIT 1 FOR UPDATE`, actorID, targetID).Scan(&id)
		active, created := false, false
		action, event := "professional.follow.removed", "ProfessionalFollowRemoved"
		if errors.Is(err, pgx.ErrNoRows) {
			id, active, created = uuid.NewString(), true, true
			if _, err = tx.Exec(ctx, `INSERT INTO professional.connections(id,source_kind,source_legacy_id,requester_id,addressee_id,status) VALUES($1::uuid,'native_follow',NULL,$2::uuid,$3::uuid,'accepted')`, id, actorID, targetID); err != nil {
				return Action{}, err
			}
			action, event = "professional.follow.created", "ProfessionalFollowCreated"
		} else if err != nil {
			return Action{}, err
		} else if _, err = tx.Exec(ctx, `UPDATE professional.connections SET status='withdrawn',updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, id); err != nil {
			return Action{}, err
		}
		if err = record(ctx, tx, actorID, targetID, id, action, event); err != nil {
			return Action{}, err
		}
		return Action{PublicID: id, Status: map[bool]string{true: "accepted", false: "withdrawn"}[active], Active: active, Created: created}, nil
	})
}

func (repository *PostgresRepository) Block(ctx context.Context, actorID, targetID, reason, key string) (Action, error) {
	return repository.mutate(ctx, blockScope, actorID, key, map[string]string{"target_id": targetID, "reason": reason}, func(tx pgx.Tx) (Action, error) {
		if err := validateTarget(ctx, tx, actorID, targetID, false); err != nil {
			return Action{}, err
		}
		if err := lockPair(ctx, tx, actorID, targetID); err != nil {
			return Action{}, err
		}
		id := uuid.NewString()
		err := tx.QueryRow(ctx, `INSERT INTO professional.blocks(id,blocker_id,blocked_id,reason) VALUES($1::uuid,$2::uuid,$3::uuid,NULLIF($4,'')) ON CONFLICT(blocker_id,blocked_id) DO UPDATE SET reason=EXCLUDED.reason,updated_at=CURRENT_TIMESTAMP RETURNING id::text`, id, actorID, targetID, reason).Scan(&id)
		if err != nil {
			return Action{}, err
		}
		if _, err = tx.Exec(ctx, `UPDATE professional.connections SET status='blocked',updated_at=CURRENT_TIMESTAMP WHERE status IN ('pending','accepted') AND ((requester_id=$1::uuid AND addressee_id=$2::uuid) OR (requester_id=$2::uuid AND addressee_id=$1::uuid))`, actorID, targetID); err != nil {
			return Action{}, err
		}
		if err = record(ctx, tx, actorID, targetID, id, "professional.user.blocked", "ProfessionalUserBlocked"); err != nil {
			return Action{}, err
		}
		return Action{PublicID: id, Status: "blocked", Active: true}, nil
	})
}

func (repository *PostgresRepository) Unblock(ctx context.Context, actorID, targetID, key string) (Action, error) {
	return repository.mutate(ctx, unblockScope, actorID, key, map[string]string{"target_id": targetID}, func(tx pgx.Tx) (Action, error) {
		var id string
		err := tx.QueryRow(ctx, `DELETE FROM professional.blocks WHERE blocker_id=$1::uuid AND blocked_id=$2::uuid RETURNING id::text`, actorID, targetID).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return Action{}, ErrNotFound
		}
		if err != nil {
			return Action{}, err
		}
		if err = record(ctx, tx, actorID, targetID, id, "professional.user.unblocked", "ProfessionalUserUnblocked"); err != nil {
			return Action{}, err
		}
		return Action{PublicID: id, Status: "unblocked", Active: false}, nil
	})
}

func (repository *PostgresRepository) mutate(ctx context.Context, scope, actorID, key string, input any, callback func(pgx.Tx) (Action, error)) (Action, error) {
	var response Action
	err := retryVoid(ctx, func() error {
		tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		hash := hashInput(input)
		result, err := tx.Exec(ctx, `INSERT INTO platform.idempotency_keys(scope,idempotency_key,request_hash,owner_public_id,expires_at) VALUES($1,$2,$3,$4::uuid,CURRENT_TIMESTAMP+INTERVAL '24 hours') ON CONFLICT DO NOTHING`, scope, key, hash, actorID)
		if err != nil {
			return err
		}
		if result.RowsAffected() == 0 {
			var storedHash, storedOwner string
			var body []byte
			var completed *time.Time
			if err = tx.QueryRow(ctx, `SELECT request_hash,owner_public_id::text,response_body,completed_at FROM platform.idempotency_keys WHERE scope=$1 AND idempotency_key=$2 FOR UPDATE`, scope, key).Scan(&storedHash, &storedOwner, &body, &completed); err != nil {
				return err
			}
			if storedHash != hash || storedOwner != actorID || completed == nil || json.Unmarshal(body, &response) != nil {
				return ErrIdempotencyConflict
			}
			response.Reused = true
			return tx.Commit(ctx)
		}
		response, err = callback(tx)
		if err != nil {
			return err
		}
		body, _ := json.Marshal(response)
		if _, err = tx.Exec(ctx, `UPDATE platform.idempotency_keys SET response_status=200,response_body=$3::jsonb,completed_at=CURRENT_TIMESTAMP WHERE scope=$1 AND idempotency_key=$2`, scope, key, body); err != nil {
			return err
		}
		return tx.Commit(ctx)
	})
	return response, err
}

func validateTarget(ctx context.Context, tx pgx.Tx, actorID, targetID string, requirePublicProfile bool) error {
	if actorID == targetID {
		return ErrSelf
	}
	var exists, blocked bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM identity.accounts account WHERE account.id=$2::uuid AND account.status='active' AND account.deleted_at IS NULL AND (NOT $3 OR EXISTS(SELECT 1 FROM professional.profiles profile WHERE profile.account_id=account.id AND profile.is_public AND profile.deleted_at IS NULL))),EXISTS(SELECT 1 FROM professional.blocks block WHERE (block.blocker_id=$1::uuid AND block.blocked_id=$2::uuid) OR (block.blocker_id=$2::uuid AND block.blocked_id=$1::uuid))`, actorID, targetID, requirePublicProfile).Scan(&exists, &blocked)
	if err != nil {
		return err
	}
	if !exists {
		return ErrNotFound
	}
	if blocked {
		return ErrBlocked
	}
	return nil
}

func lockPair(ctx context.Context, tx pgx.Tx, first, second string) error {
	pair := first + ":" + second
	if second < first {
		pair = second + ":" + first
	}
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, pair)
	return err
}

func notify(ctx context.Context, tx pgx.Tx, recipient, titleFR, titleEN, bodyFR, bodyEN, relationshipID string) error {
	_, err := tx.Exec(ctx, `INSERT INTO platform.notifications(recipient_id,category,title_i18n,body_i18n,action_url,resource_type,resource_public_id,data)
VALUES($1::uuid,'professional',jsonb_build_object('fr',$2::text,'en',$3::text),jsonb_build_object('fr',$4::text,'en',$5::text),'/panel/professional/network','professional_connection',$6,'{}'::jsonb)`, recipient, titleFR, titleEN, bodyFR, bodyEN, relationshipID)
	return err
}

func record(ctx context.Context, tx pgx.Tx, actorID, targetID, relationshipID, action, event string) error {
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes) VALUES($1::uuid,$2,'professional_relationship',$3,jsonb_build_object('target_public_id',$4::text))`, actorID, action, relationshipID, targetID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata) VALUES('professional_relationship',$1,$2,jsonb_build_object('relationship_public_id',$1::text,'actor_public_id',$3::text,'target_public_id',$4::text),'{"contains_private_data":false}'::jsonb)`, relationshipID, event, actorID, targetID)
	return err
}

func hashInput(input any) string {
	payload, _ := json.Marshal(input)
	digest := sha256.Sum256(payload)
	return hex.EncodeToString(digest[:])
}

func retryVoid(ctx context.Context, operation func() error) error {
	_, err := platformdatabase.RetrySerializable(ctx, func() (struct{}, error) { return struct{}{}, operation() })
	return err
}

func title(value string) string {
	if value == "" {
		return value
	}
	return string(value[0]-32) + value[1:]
}
