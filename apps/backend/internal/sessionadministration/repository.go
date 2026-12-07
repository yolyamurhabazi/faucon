package sessionadministration

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresRepository struct{ pool *pgxpool.Pool }

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (repository *PostgresRepository) List(ctx context.Context, query Query) (Page, error) {
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PerPage < 1 {
		query.PerPage = 20
	}
	arguments := []any{query.ActorID, query.Search, query.Source, query.Status, query.From, query.To}
	var total int
	if err := repository.pool.QueryRow(ctx, sessionRecordsCTE+` SELECT count(*)::int FROM records WHERE
($2='' OR display_name ILIKE '%'||$2||'%' OR email ILIKE '%'||$2||'%') AND
($3='' OR source=$3) AND ($4='' OR status=$4) AND
($5::timestamptz IS NULL OR started_at >= $5) AND ($6::timestamptz IS NULL OR started_at < $6)`, arguments...).Scan(&total); err != nil {
		return Page{}, fmt.Errorf("count administrative sessions: %w", err)
	}
	rows, err := repository.pool.Query(ctx, sessionRecordsCTE+` SELECT public_id,source,account_id,display_name,email,status,browser,device,operating_system,location,started_at,last_seen_at,ended_at,expires_at,end_reason,can_revoke FROM records WHERE
($2='' OR display_name ILIKE '%'||$2||'%' OR email ILIKE '%'||$2||'%') AND
($3='' OR source=$3) AND ($4='' OR status=$4) AND
($5::timestamptz IS NULL OR started_at >= $5) AND ($6::timestamptz IS NULL OR started_at < $6)
ORDER BY started_at DESC,public_id DESC LIMIT $7 OFFSET $8`, append(arguments, query.PerPage, (query.Page-1)*query.PerPage)...)
	if err != nil {
		return Page{}, fmt.Errorf("list administrative sessions: %w", err)
	}
	defer rows.Close()
	items := make([]Record, 0, query.PerPage)
	for rows.Next() {
		var item Record
		if err := rows.Scan(&item.PublicID, &item.Source, &item.AccountID, &item.DisplayName, &item.Email, &item.Status, &item.Browser, &item.Device, &item.OperatingSystem, &item.Location, &item.StartedAt, &item.LastSeenAt, &item.EndedAt, &item.ExpiresAt, &item.EndReason, &item.CanRevoke); err != nil {
			return Page{}, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return Page{}, err
	}
	last := int(math.Ceil(float64(total) / float64(query.PerPage)))
	if last < 1 {
		last = 1
	}
	return Page{Items: items, Page: PageMetadata{CurrentPage: query.Page, LastPage: last, PerPage: query.PerPage, Total: total}}, nil
}

const sessionRecordsCTE = `WITH records AS (
SELECT session.id::text public_id,'native'::text source,account.id::text account_id,account.display_name,COALESCE(account.email::text,'') email,
CASE WHEN session.revoked_at IS NOT NULL THEN 'revoked' WHEN session.expires_at<=CURRENT_TIMESTAMP THEN 'expired' ELSE 'active' END status,
''::text browser,''::text device,''::text operating_system,''::text location,session.created_at started_at,session.last_seen_at,
session.revoked_at ended_at,session.expires_at,CASE WHEN session.revoked_at IS NOT NULL THEN 'revoked' ELSE '' END end_reason,
(session.revoked_at IS NULL AND session.expires_at>CURRENT_TIMESTAMP AND account.id<>$1::uuid) can_revoke
FROM identity.sessions session JOIN identity.accounts account ON account.id=session.account_id
UNION ALL
SELECT history.public_id::text,'legacy'::text,COALESCE(account.id::text,''),COALESCE(account.display_name,'Compte historique'),COALESCE(account.email::text,''),
'archived'::text,COALESCE(history.browser,''),COALESCE(history.device,''),COALESCE(history.operating_system,''),concat_ws(', ',history.city,history.country),
COALESCE(history.session_started_at,history.source_created_at),NULL::timestamptz,history.session_ended_at,NULL::timestamptz,COALESCE(history.end_session_type,''),false
FROM archive.user_login_histories history LEFT JOIN identity.accounts account ON account.id=history.account_id
)`

func (repository *PostgresRepository) Revoke(ctx context.Context, command RevokeCommand) (RevokeReceipt, error) {
	hash, _ := requestHash(struct {
		SessionID string `json:"session_id"`
	}{command.SessionID})
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return RevokeReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserveIdempotency(ctx, tx, "identity.session.admin_revoke", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return RevokeReceipt{}, err
	}
	if reused {
		var receipt RevokeReceipt
		if err := json.Unmarshal(stored, &receipt); err != nil {
			return RevokeReceipt{}, err
		}
		receipt.Reused = true
		if err := tx.Commit(ctx); err != nil {
			return RevokeReceipt{}, err
		}
		return receipt, nil
	}
	var accountID string
	var revokedAt *time.Time
	var expiresAt time.Time
	err = tx.QueryRow(ctx, `SELECT account_id::text,revoked_at,expires_at FROM identity.sessions WHERE id=$1::uuid FOR UPDATE`, command.SessionID).Scan(&accountID, &revokedAt, &expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return RevokeReceipt{}, ErrNotFound
	}
	if err != nil {
		return RevokeReceipt{}, err
	}
	if accountID == command.ActorID {
		return RevokeReceipt{}, ErrSelfLockout
	}
	if revokedAt != nil || !expiresAt.After(time.Now()) {
		return RevokeReceipt{}, ErrInvalidTransition
	}
	if _, err = tx.Exec(ctx, `UPDATE identity.sessions SET revoked_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, command.SessionID); err != nil {
		return RevokeReceipt{}, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO identity.authentication_events(account_id,event_type,success,reason,session_id) VALUES($1::uuid,'logout',true,'admin_session_revoked',$2::uuid)`, accountID, command.SessionID); err != nil {
		return RevokeReceipt{}, err
	}
	changes, _ := json.Marshal(map[string]string{"status": "revoked", "account_public_id": accountID})
	if _, err = tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes,context) VALUES($1::uuid,'identity.session.admin_revoked','identity_session',$2,$3::jsonb,'{"contains_private_data":false}'::jsonb)`, command.ActorID, command.SessionID, changes); err != nil {
		return RevokeReceipt{}, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata) VALUES('identity_session',$1,'IdentitySessionRevoked',jsonb_build_object('session_public_id',$1::text,'account_public_id',$2::text),'{"contains_private_data":false}'::jsonb)`, command.SessionID, accountID); err != nil {
		return RevokeReceipt{}, err
	}
	receipt := RevokeReceipt{SessionID: command.SessionID, AccountID: accountID, Status: "revoked"}
	if err = completeIdempotency(ctx, tx, "identity.session.admin_revoke", command.IdempotencyKey, receipt); err != nil {
		return RevokeReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return RevokeReceipt{}, err
	}
	return receipt, nil
}

func requestHash(value any) (string, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(encoded)
	return hex.EncodeToString(digest[:]), nil
}
func reserveIdempotency(ctx context.Context, tx pgx.Tx, scope, key, hash, actorID string) (bool, []byte, error) {
	result, err := tx.Exec(ctx, `INSERT INTO platform.idempotency_keys(scope,idempotency_key,request_hash,owner_public_id,expires_at) VALUES($1,$2,$3,$4::uuid,CURRENT_TIMESTAMP+INTERVAL '24 hours') ON CONFLICT DO NOTHING`, scope, key, hash, actorID)
	if err != nil {
		return false, nil, err
	}
	if result.RowsAffected() == 1 {
		return false, nil, nil
	}
	var storedHash, ownerID string
	var completedAt *time.Time
	var response []byte
	if err := tx.QueryRow(ctx, `SELECT request_hash,COALESCE(owner_public_id::text,''),completed_at,response_body FROM platform.idempotency_keys WHERE scope=$1 AND idempotency_key=$2 FOR UPDATE`, scope, key).Scan(&storedHash, &ownerID, &completedAt, &response); err != nil {
		return false, nil, err
	}
	if storedHash != hash || ownerID != actorID || completedAt == nil {
		return false, nil, ErrIdempotencyConflict
	}
	return true, response, nil
}
func completeIdempotency(ctx context.Context, tx pgx.Tx, scope, key string, value any) error {
	response, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE platform.idempotency_keys SET response_status=200,response_body=$3::jsonb,completed_at=CURRENT_TIMESTAMP WHERE scope=$1 AND idempotency_key=$2`, scope, key, response)
	return err
}
