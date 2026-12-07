package identity

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type MFAMethod struct {
	ID               string
	AccountID        string
	SecretCiphertext []byte
	SecretNonce      []byte
	Status           string
	LastUsedStep     *int64
	ConfirmedAt      *time.Time
}

type MFALoginChallenge struct {
	ID               string
	AccountID        string
	MethodID         string
	SecretCiphertext []byte
	SecretNonce      []byte
	UserAgentHash    []byte
	IPHash           []byte
	AttemptCount     int
	ExpiresAt        time.Time
}

type MFARepository interface {
	Status(context.Context, string) (MFAStatus, error)
	UpsertPendingMethod(context.Context, string, []byte, []byte) (string, error)
	FindMethod(context.Context, string, string) (MFAMethod, error)
	ActivateMethod(context.Context, string, string, string, int64, [][]byte) error
	CreateLoginChallenge(context.Context, string, int, []byte, []byte, time.Time) (MFAChallengeReceipt, error)
	FindLoginChallenge(context.Context, string) (MFALoginChallenge, error)
	RecordChallengeFailure(context.Context, string) error
	ConsumeTOTPChallenge(context.Context, string, string, int64) error
	ConsumeRecoveryChallenge(context.Context, string, string, []byte) error
	DisableMethod(context.Context, string, string, string, *int64, []byte) error
}

type PostgresMFARepository struct{ pool *pgxpool.Pool }

func NewPostgresMFARepository(pool *pgxpool.Pool) *PostgresMFARepository {
	return &PostgresMFARepository{pool: pool}
}

func (repository *PostgresMFARepository) Status(ctx context.Context, accountID string) (MFAStatus, error) {
	var status MFAStatus
	var methodStatus *string
	err := repository.pool.QueryRow(ctx, `SELECT method.status,method.confirmed_at,
CASE WHEN method.status='active' THEN COALESCE((SELECT count(*) FROM identity.mfa_recovery_codes code WHERE code.method_id=method.id AND code.used_at IS NULL),0) ELSE 0 END
FROM (SELECT $1::uuid AS account_id) account
LEFT JOIN identity.mfa_methods method ON method.account_id=account.account_id`, accountID).Scan(&methodStatus, &status.ConfirmedAt, &status.RecoveryCodesRemaining)
	if err != nil {
		return MFAStatus{}, fmt.Errorf("read MFA status: %w", err)
	}
	status.Enabled = methodStatus != nil && *methodStatus == "active"
	status.Pending = methodStatus != nil && *methodStatus == "pending"
	return status, nil
}

func (repository *PostgresMFARepository) UpsertPendingMethod(ctx context.Context, accountID string, ciphertext, nonce []byte) (string, error) {
	var methodID string
	err := repository.pool.QueryRow(ctx, `INSERT INTO identity.mfa_methods(account_id,secret_ciphertext,secret_nonce,status)
VALUES($1::uuid,$2,$3,'pending')
ON CONFLICT(account_id) DO UPDATE SET secret_ciphertext=EXCLUDED.secret_ciphertext,secret_nonce=EXCLUDED.secret_nonce,
status='pending',last_used_step=NULL,confirmed_at=NULL,disabled_at=NULL,updated_at=CURRENT_TIMESTAMP
WHERE identity.mfa_methods.status<>'active'
RETURNING id::text`, accountID, ciphertext, nonce).Scan(&methodID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrMFAUnavailable
	}
	if err != nil {
		return "", fmt.Errorf("create pending MFA method: %w", err)
	}
	if _, err := repository.pool.Exec(ctx, `DELETE FROM identity.mfa_recovery_codes WHERE method_id=$1::uuid`, methodID); err != nil {
		return "", err
	}
	return methodID, nil
}

func (repository *PostgresMFARepository) FindMethod(ctx context.Context, accountID, status string) (MFAMethod, error) {
	var method MFAMethod
	err := repository.pool.QueryRow(ctx, `SELECT id::text,account_id::text,secret_ciphertext,secret_nonce,status,last_used_step,confirmed_at
FROM identity.mfa_methods WHERE account_id=$1::uuid AND status=$2`, accountID, status).Scan(
		&method.ID, &method.AccountID, &method.SecretCiphertext, &method.SecretNonce, &method.Status, &method.LastUsedStep, &method.ConfirmedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return MFAMethod{}, ErrNotFound
	}
	if err != nil {
		return MFAMethod{}, fmt.Errorf("find MFA method: %w", err)
	}
	return method, nil
}

func (repository *PostgresMFARepository) ActivateMethod(ctx context.Context, accountID, methodID, currentSessionID string, step int64, codeHashes [][]byte) error {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	result, err := tx.Exec(ctx, `UPDATE identity.mfa_methods SET status='active',confirmed_at=CURRENT_TIMESTAMP,disabled_at=NULL,last_used_step=$3,updated_at=CURRENT_TIMESTAMP
WHERE id=$1::uuid AND account_id=$2::uuid AND status='pending'`, methodID, accountID, step)
	if err != nil {
		return err
	}
	if result.RowsAffected() != 1 {
		return ErrMFAInvalid
	}
	if _, err := tx.Exec(ctx, `DELETE FROM identity.mfa_recovery_codes WHERE method_id=$1::uuid`, methodID); err != nil {
		return err
	}
	for _, hash := range codeHashes {
		if _, err := tx.Exec(ctx, `INSERT INTO identity.mfa_recovery_codes(method_id,code_hash) VALUES($1::uuid,$2)`, methodID, hash); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE identity.sessions SET revoked_at=CURRENT_TIMESTAMP WHERE account_id=$1::uuid AND id<>$2::uuid AND revoked_at IS NULL`, accountID, currentSessionID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes,context)
VALUES($1::uuid,'identity.mfa.enable','identity_account',$1,'{"mfa":"enabled"}'::jsonb,'{"contains_private_data":false}'::jsonb)`, accountID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (repository *PostgresMFARepository) CreateLoginChallenge(ctx context.Context, accountID string, authVersion int, userAgentHash, ipHash []byte, expiresAt time.Time) (MFAChallengeReceipt, error) {
	var receipt MFAChallengeReceipt
	err := repository.pool.QueryRow(ctx, `WITH expired AS (
  DELETE FROM identity.mfa_login_challenges WHERE expires_at<=CURRENT_TIMESTAMP OR consumed_at<CURRENT_TIMESTAMP-INTERVAL '24 hours' RETURNING id
), active_method AS (
  SELECT id FROM identity.mfa_methods WHERE account_id=$1::uuid AND status='active'
), inserted AS (
  INSERT INTO identity.mfa_login_challenges(account_id,method_id,auth_version,user_agent_hash,ip_hash,expires_at)
  SELECT $1::uuid,id,$2,NULLIF($3,''::bytea),NULLIF($4,''::bytea),$5 FROM active_method
  RETURNING id,expires_at
)
SELECT id::text,expires_at FROM inserted`, accountID, authVersion, nullableBytes(userAgentHash), nullableBytes(ipHash), expiresAt).Scan(&receipt.ChallengeID, &receipt.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return MFAChallengeReceipt{}, ErrNotFound
	}
	if err != nil {
		return MFAChallengeReceipt{}, fmt.Errorf("create MFA login challenge: %w", err)
	}
	return receipt, nil
}

func (repository *PostgresMFARepository) FindLoginChallenge(ctx context.Context, challengeID string) (MFALoginChallenge, error) {
	var challenge MFALoginChallenge
	err := repository.pool.QueryRow(ctx, `SELECT challenge.id::text,challenge.account_id::text,challenge.method_id::text,
method.secret_ciphertext,method.secret_nonce,challenge.user_agent_hash,challenge.ip_hash,challenge.attempt_count,challenge.expires_at
FROM identity.mfa_login_challenges challenge
JOIN identity.mfa_methods method ON method.id=challenge.method_id AND method.account_id=challenge.account_id AND method.status='active'
JOIN identity.account_credentials credentials ON credentials.account_id=challenge.account_id AND credentials.auth_version=challenge.auth_version
WHERE challenge.id=$1::uuid AND challenge.consumed_at IS NULL AND challenge.expires_at>CURRENT_TIMESTAMP AND challenge.attempt_count<5`, challengeID).Scan(
		&challenge.ID, &challenge.AccountID, &challenge.MethodID, &challenge.SecretCiphertext, &challenge.SecretNonce,
		&challenge.UserAgentHash, &challenge.IPHash, &challenge.AttemptCount, &challenge.ExpiresAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return MFALoginChallenge{}, ErrMFAInvalid
	}
	if err != nil {
		return MFALoginChallenge{}, fmt.Errorf("find MFA login challenge: %w", err)
	}
	return challenge, nil
}

func (repository *PostgresMFARepository) RecordChallengeFailure(ctx context.Context, challengeID string) error {
	_, err := repository.pool.Exec(ctx, `UPDATE identity.mfa_login_challenges SET attempt_count=LEAST(attempt_count+1,5),
consumed_at=CASE WHEN attempt_count+1>=5 THEN CURRENT_TIMESTAMP ELSE consumed_at END
WHERE id=$1::uuid AND consumed_at IS NULL`, challengeID)
	return err
}

func (repository *PostgresMFARepository) ConsumeTOTPChallenge(ctx context.Context, challengeID, methodID string, step int64) error {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	result, err := tx.Exec(ctx, `UPDATE identity.mfa_methods SET last_used_step=$2,updated_at=CURRENT_TIMESTAMP
WHERE id=$1::uuid AND status='active' AND (last_used_step IS NULL OR last_used_step<$2)`, methodID, step)
	if err != nil || result.RowsAffected() != 1 {
		return ErrMFAInvalid
	}
	result, err = tx.Exec(ctx, `UPDATE identity.mfa_login_challenges SET consumed_at=CURRENT_TIMESTAMP
WHERE id=$1::uuid AND method_id=$2::uuid AND consumed_at IS NULL AND expires_at>CURRENT_TIMESTAMP AND attempt_count<5`, challengeID, methodID)
	if err != nil || result.RowsAffected() != 1 {
		return ErrMFAInvalid
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes,context)
SELECT account_id,'identity.mfa.login','identity_account',account_id::text,'{"factor":"totp"}'::jsonb,'{"contains_private_data":false}'::jsonb
FROM identity.mfa_login_challenges WHERE id=$1::uuid`, challengeID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (repository *PostgresMFARepository) ConsumeRecoveryChallenge(ctx context.Context, challengeID, methodID string, codeHash []byte) error {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	result, err := tx.Exec(ctx, `UPDATE identity.mfa_recovery_codes SET used_at=CURRENT_TIMESTAMP
WHERE method_id=$1::uuid AND code_hash=$2 AND used_at IS NULL`, methodID, codeHash)
	if err != nil || result.RowsAffected() != 1 {
		return ErrMFAInvalid
	}
	result, err = tx.Exec(ctx, `UPDATE identity.mfa_login_challenges SET consumed_at=CURRENT_TIMESTAMP
WHERE id=$1::uuid AND method_id=$2::uuid AND consumed_at IS NULL AND expires_at>CURRENT_TIMESTAMP AND attempt_count<5`, challengeID, methodID)
	if err != nil || result.RowsAffected() != 1 {
		return ErrMFAInvalid
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes,context)
SELECT account_id,'identity.mfa.login','identity_account',account_id::text,'{"factor":"recovery_code"}'::jsonb,'{"contains_private_data":false}'::jsonb
FROM identity.mfa_login_challenges WHERE id=$1::uuid`, challengeID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (repository *PostgresMFARepository) DisableMethod(ctx context.Context, accountID, methodID, currentSessionID string, step *int64, recoveryHash []byte) error {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if step != nil {
		result, err := tx.Exec(ctx, `UPDATE identity.mfa_methods SET last_used_step=$3 WHERE id=$1::uuid AND account_id=$2::uuid AND status='active' AND (last_used_step IS NULL OR last_used_step<$3)`, methodID, accountID, *step)
		if err != nil || result.RowsAffected() != 1 {
			return ErrMFAInvalid
		}
	} else {
		result, err := tx.Exec(ctx, `UPDATE identity.mfa_recovery_codes SET used_at=CURRENT_TIMESTAMP WHERE method_id=$1::uuid AND code_hash=$2 AND used_at IS NULL`, methodID, recoveryHash)
		if err != nil || result.RowsAffected() != 1 {
			return ErrMFAInvalid
		}
	}
	result, err := tx.Exec(ctx, `UPDATE identity.mfa_methods SET status='disabled',disabled_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid AND account_id=$2::uuid AND status='active'`, methodID, accountID)
	if err != nil || result.RowsAffected() != 1 {
		return ErrMFAInvalid
	}
	if _, err := tx.Exec(ctx, `UPDATE identity.sessions SET revoked_at=CURRENT_TIMESTAMP WHERE account_id=$1::uuid AND id<>$2::uuid AND revoked_at IS NULL`, accountID, currentSessionID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE identity.mfa_login_challenges SET consumed_at=CURRENT_TIMESTAMP WHERE account_id=$1::uuid AND consumed_at IS NULL`, accountID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes,context)
VALUES($1::uuid,'identity.mfa.disable','identity_account',$1,'{"mfa":"disabled"}'::jsonb,'{"contains_private_data":false}'::jsonb)`, accountID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
