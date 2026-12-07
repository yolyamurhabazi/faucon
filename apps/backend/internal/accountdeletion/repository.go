package accountdeletion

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

type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (repository *PostgresRepository) FindByAccount(ctx context.Context, accountID string) (*Request, error) {
	item, err := scanRequest(repository.pool.QueryRow(ctx, requestSelect+` WHERE deletion.account_id=$1::uuid`, accountID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find account deletion request: %w", err)
	}
	return &item, nil
}

func (repository *PostgresRepository) List(ctx context.Context, query Query) (Page, error) {
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PerPage < 1 {
		query.PerPage = 12
	}
	arguments := []any{query.Search, query.Status, query.From, query.To}
	predicate := ` WHERE ($1='' OR account.display_name ILIKE '%'||$1||'%' OR COALESCE(account.email::text,'') ILIKE '%'||$1||'%')
		AND ($2='' OR deletion.status=$2)
		AND ($3::timestamptz IS NULL OR deletion.requested_at >= $3)
		AND ($4::timestamptz IS NULL OR deletion.requested_at < $4)`
	var total int
	if err := repository.pool.QueryRow(ctx, `SELECT count(*)::int FROM identity.account_deletion_requests deletion JOIN identity.accounts account ON account.id=deletion.account_id`+predicate, arguments...).Scan(&total); err != nil {
		return Page{}, fmt.Errorf("count account deletion requests: %w", err)
	}
	rows, err := repository.pool.Query(ctx, requestSelect+predicate+` ORDER BY deletion.requested_at DESC,deletion.id DESC LIMIT $5 OFFSET $6`, append(arguments, query.PerPage, (query.Page-1)*query.PerPage)...)
	if err != nil {
		return Page{}, fmt.Errorf("list account deletion requests: %w", err)
	}
	defer rows.Close()
	items := make([]Request, 0, query.PerPage)
	for rows.Next() {
		item, scanErr := scanRequest(rows)
		if scanErr != nil {
			return Page{}, fmt.Errorf("scan account deletion request: %w", scanErr)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return Page{}, fmt.Errorf("iterate account deletion requests: %w", err)
	}
	lastPage := int(math.Ceil(float64(total) / float64(query.PerPage)))
	if lastPage < 1 {
		lastPage = 1
	}
	return Page{Items: items, Page: PageMetadata{CurrentPage: query.Page, LastPage: lastPage, PerPage: query.PerPage, Total: total}}, nil
}

func (repository *PostgresRepository) Submit(ctx context.Context, command SubmitCommand) (MutationReceipt, error) {
	hash, err := requestHash(struct {
		AccountID string `json:"account_id"`
	}{command.AccountID})
	if err != nil {
		return MutationReceipt{}, err
	}
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationReceipt{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	reused, stored, err := reserve(ctx, tx, "identity.account_deletion.submit", command.IdempotencyKey, hash, command.AccountID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if reused {
		return replay(ctx, tx, stored)
	}
	var requestID, status string
	err = tx.QueryRow(ctx, `SELECT id::text,status FROM identity.account_deletion_requests WHERE account_id=$1::uuid FOR UPDATE`, command.AccountID).Scan(&requestID, &status)
	changed := false
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, `INSERT INTO identity.account_deletion_requests(account_id)
			SELECT id FROM identity.accounts WHERE id=$1::uuid AND deleted_at IS NULL
			RETURNING id::text,status`, command.AccountID).Scan(&requestID, &status)
		if errors.Is(err, pgx.ErrNoRows) {
			return MutationReceipt{}, ErrNotFound
		}
		changed = err == nil
	}
	if err != nil {
		return MutationReceipt{}, fmt.Errorf("lock account deletion request: %w", err)
	}
	if status == "approved" {
		return MutationReceipt{}, ErrInvalidTransition
	}
	if status != "pending" {
		if _, err = tx.Exec(ctx, `UPDATE identity.account_deletion_requests
			SET status='pending',administration_version=administration_version+1,requested_at=CURRENT_TIMESTAMP,
				reviewed_by=NULL,reviewed_at=NULL,decision_reason=NULL,updated_at=CURRENT_TIMESTAMP
			WHERE id=$1::uuid`, requestID); err != nil {
			return MutationReceipt{}, fmt.Errorf("resubmit account deletion request: %w", err)
		}
		changed = true
	}
	if changed {
		if err = record(ctx, tx, command.AccountID, requestID, "identity.account_deletion.requested", "AccountDeletionRequested", map[string]any{"status": "pending"}); err != nil {
			return MutationReceipt{}, err
		}
	}
	item, err := scanRequest(tx.QueryRow(ctx, requestSelect+` WHERE deletion.id=$1::uuid`, requestID))
	if err != nil {
		return MutationReceipt{}, err
	}
	receipt := MutationReceipt{Request: item}
	if err = complete(ctx, tx, "identity.account_deletion.submit", command.IdempotencyKey, receipt); err != nil {
		return MutationReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return MutationReceipt{}, err
	}
	return receipt, nil
}

func (repository *PostgresRepository) Cancel(ctx context.Context, command CancelCommand) (MutationReceipt, error) {
	hash, err := requestHash(command)
	if err != nil {
		return MutationReceipt{}, err
	}
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationReceipt{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	reused, stored, err := reserve(ctx, tx, "identity.account_deletion.cancel", command.IdempotencyKey, hash, command.AccountID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if reused {
		return replay(ctx, tx, stored)
	}
	var status string
	var version int64
	err = tx.QueryRow(ctx, `SELECT status,administration_version FROM identity.account_deletion_requests WHERE id=$1::uuid AND account_id=$2::uuid FOR UPDATE`, command.RequestID, command.AccountID).Scan(&status, &version)
	if errors.Is(err, pgx.ErrNoRows) {
		return MutationReceipt{}, ErrNotFound
	}
	if err != nil {
		return MutationReceipt{}, err
	}
	if version != command.ExpectedVersion {
		return MutationReceipt{}, ErrVersionConflict
	}
	if status != "pending" {
		return MutationReceipt{}, ErrInvalidTransition
	}
	if _, err = tx.Exec(ctx, `UPDATE identity.account_deletion_requests
		SET status='canceled',administration_version=administration_version+1,reviewed_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid`, command.RequestID); err != nil {
		return MutationReceipt{}, err
	}
	if err = record(ctx, tx, command.AccountID, command.RequestID, "identity.account_deletion.canceled", "AccountDeletionCanceled", map[string]any{"status": "canceled"}); err != nil {
		return MutationReceipt{}, err
	}
	item, err := scanRequest(tx.QueryRow(ctx, requestSelect+` WHERE deletion.id=$1::uuid`, command.RequestID))
	if err != nil {
		return MutationReceipt{}, err
	}
	receipt := MutationReceipt{Request: item}
	if err = complete(ctx, tx, "identity.account_deletion.cancel", command.IdempotencyKey, receipt); err != nil {
		return MutationReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return MutationReceipt{}, err
	}
	return receipt, nil
}

func (repository *PostgresRepository) Decide(ctx context.Context, command DecideCommand) (MutationReceipt, error) {
	if command.Decision != "approve" && command.Decision != "reject" {
		return MutationReceipt{}, ErrInvalidTransition
	}
	hash, err := requestHash(command)
	if err != nil {
		return MutationReceipt{}, err
	}
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationReceipt{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	reused, stored, err := reserve(ctx, tx, "identity.account_deletion.decide", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if reused {
		return replay(ctx, tx, stored)
	}
	var accountID, status string
	var version int64
	err = tx.QueryRow(ctx, `SELECT account_id::text,status,administration_version FROM identity.account_deletion_requests WHERE id=$1::uuid FOR UPDATE`, command.RequestID).Scan(&accountID, &status, &version)
	if errors.Is(err, pgx.ErrNoRows) {
		return MutationReceipt{}, ErrNotFound
	}
	if err != nil {
		return MutationReceipt{}, err
	}
	if version != command.ExpectedVersion {
		return MutationReceipt{}, ErrVersionConflict
	}
	if status != "pending" {
		return MutationReceipt{}, ErrInvalidTransition
	}
	if command.Decision == "approve" && accountID == command.ActorID {
		return MutationReceipt{}, ErrSelfApproval
	}
	if command.Decision == "approve" {
		if err = protectLastAdministrator(ctx, tx, accountID); err != nil {
			return MutationReceipt{}, err
		}
	}
	decisionStatus := approvedStatus(command.Decision)
	if _, err = tx.Exec(ctx, `UPDATE identity.account_deletion_requests
		SET status=$2,administration_version=administration_version+1,reviewed_by=$3::uuid,
			reviewed_at=CURRENT_TIMESTAMP,decision_reason=NULLIF($4,''),updated_at=CURRENT_TIMESTAMP
		WHERE id=$1::uuid`, command.RequestID, decisionStatus, command.ActorID, command.Reason); err != nil {
		return MutationReceipt{}, err
	}
	var revoked int64
	if command.Decision == "approve" {
		result, revokeErr := tx.Exec(ctx, `UPDATE identity.sessions SET revoked_at=CURRENT_TIMESTAMP WHERE account_id=$1::uuid AND revoked_at IS NULL AND expires_at>CURRENT_TIMESTAMP`, accountID)
		if revokeErr != nil {
			return MutationReceipt{}, revokeErr
		}
		revoked = result.RowsAffected()
		if _, err = tx.Exec(ctx, `UPDATE identity.account_credentials SET auth_version=auth_version+1,updated_at=CURRENT_TIMESTAMP WHERE account_id=$1::uuid`, accountID); err != nil {
			return MutationReceipt{}, err
		}
		if _, err = tx.Exec(ctx, `UPDATE identity.accounts
			SET status='inactive',access_content=false,administration_version=administration_version+1,
				deleted_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP
			WHERE id=$1::uuid`, accountID); err != nil {
			return MutationReceipt{}, err
		}
	}
	action := "identity.account_deletion." + decisionStatus
	eventType := "AccountDeletionRejected"
	if command.Decision == "approve" {
		eventType = "AccountDeletionApproved"
	}
	if err = record(ctx, tx, command.ActorID, command.RequestID, action, eventType, map[string]any{"status": decisionStatus, "revoked_sessions": revoked}); err != nil {
		return MutationReceipt{}, err
	}
	item, err := scanRequest(tx.QueryRow(ctx, requestSelect+` WHERE deletion.id=$1::uuid`, command.RequestID))
	if err != nil {
		return MutationReceipt{}, err
	}
	receipt := MutationReceipt{Request: item, RevokedSessions: revoked}
	if err = complete(ctx, tx, "identity.account_deletion.decide", command.IdempotencyKey, receipt); err != nil {
		return MutationReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return MutationReceipt{}, err
	}
	return receipt, nil
}

func protectLastAdministrator(ctx context.Context, tx pgx.Tx, accountID string) error {
	var isAdmin bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(
		SELECT 1 FROM identity.account_roles link JOIN identity.roles role ON role.id=link.role_id
		WHERE link.account_id=$1::uuid AND role.code='admin')`, accountID).Scan(&isAdmin); err != nil {
		return err
	}
	if !isAdmin {
		return nil
	}
	var activeAdmins int
	if err := tx.QueryRow(ctx, `SELECT count(DISTINCT account.id)::int
		FROM identity.accounts account
		JOIN identity.account_roles link ON link.account_id=account.id
		JOIN identity.roles role ON role.id=link.role_id
		WHERE role.code='admin' AND account.status='active' AND account.deleted_at IS NULL AND account.access_content`).Scan(&activeAdmins); err != nil {
		return err
	}
	return validateAdministratorDeletion(isAdmin, activeAdmins)
}

func validateAdministratorDeletion(isAdmin bool, activeAdministrators int) error {
	if isAdmin && activeAdministrators <= 1 {
		return ErrLastAdministrator
	}
	return nil
}

func approvedStatus(decision string) string {
	if decision == "approve" {
		return "approved"
	}
	return "rejected"
}

const requestSelect = `SELECT deletion.id::text,deletion.account_id::text,account.display_name,
	COALESCE(account.email::text,''),deletion.status,deletion.administration_version,deletion.requested_at,
	COALESCE(deletion.reviewed_by::text,''),COALESCE(reviewer.display_name,''),deletion.reviewed_at,
	COALESCE(deletion.decision_reason,''),deletion.created_at,deletion.updated_at
	FROM identity.account_deletion_requests deletion
	JOIN identity.accounts account ON account.id=deletion.account_id
	LEFT JOIN identity.accounts reviewer ON reviewer.id=deletion.reviewed_by`

type scanner interface {
	Scan(...any) error
}

func scanRequest(row scanner) (Request, error) {
	var item Request
	err := row.Scan(&item.PublicID, &item.AccountID, &item.DisplayName, &item.Email, &item.Status, &item.Version, &item.RequestedAt, &item.ReviewedBy, &item.ReviewerName, &item.ReviewedAt, &item.DecisionReason, &item.CreatedAt, &item.UpdatedAt)
	return item, err
}

func requestHash(value any) (string, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(encoded)
	return hex.EncodeToString(digest[:]), nil
}

func reserve(ctx context.Context, tx pgx.Tx, scope, key, hash, owner string) (bool, []byte, error) {
	result, err := tx.Exec(ctx, `INSERT INTO platform.idempotency_keys(scope,idempotency_key,request_hash,owner_public_id,expires_at)
		VALUES($1,$2,$3,$4::uuid,CURRENT_TIMESTAMP+INTERVAL '24 hours') ON CONFLICT DO NOTHING`, scope, key, hash, owner)
	if err != nil {
		return false, nil, err
	}
	if result.RowsAffected() == 1 {
		return false, nil, nil
	}
	var storedHash, ownerID string
	var completedAt *time.Time
	var response []byte
	if err = tx.QueryRow(ctx, `SELECT request_hash,COALESCE(owner_public_id::text,''),completed_at,response_body
		FROM platform.idempotency_keys WHERE scope=$1 AND idempotency_key=$2 FOR UPDATE`, scope, key).Scan(&storedHash, &ownerID, &completedAt, &response); err != nil {
		return false, nil, err
	}
	if storedHash != hash || ownerID != owner || completedAt == nil {
		return false, nil, ErrIdempotencyConflict
	}
	return true, response, nil
}

func complete(ctx context.Context, tx pgx.Tx, scope, key string, value any) error {
	response, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE platform.idempotency_keys SET response_status=200,response_body=$3::jsonb,completed_at=CURRENT_TIMESTAMP WHERE scope=$1 AND idempotency_key=$2`, scope, key, response)
	return err
}

func replay(ctx context.Context, tx pgx.Tx, stored []byte) (MutationReceipt, error) {
	var receipt MutationReceipt
	if err := json.Unmarshal(stored, &receipt); err != nil {
		return MutationReceipt{}, err
	}
	receipt.Reused = true
	if err := tx.Commit(ctx); err != nil {
		return MutationReceipt{}, err
	}
	return receipt, nil
}

func record(ctx context.Context, tx pgx.Tx, actorID, requestID, action, eventType string, changes any) error {
	encoded, err := json.Marshal(changes)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes,context)
		VALUES($1::uuid,$2,'account_deletion_request',$3,$4::jsonb,'{"contains_private_data":false}'::jsonb)`, actorID, action, requestID, encoded); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata)
		VALUES('account_deletion_request',$1,$2,jsonb_build_object('request_public_id',$1::text),'{"contains_private_data":false}'::jsonb)`, requestID, eventType)
	return err
}
