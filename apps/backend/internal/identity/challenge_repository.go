package identity

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ChallengeRepository interface {
	FindChallengeAccount(context.Context, string) (ChallengeAccount, error)
	CreateChallenge(context.Context, Challenge) error
	ConsumeEmailVerification(context.Context, string, []byte, bool, time.Time) error
	ConsumePasswordReset(context.Context, string, []byte, bool, string, time.Time) error
}

type PostgresChallengeRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresChallengeRepository(pool *pgxpool.Pool) *PostgresChallengeRepository {
	return &PostgresChallengeRepository{pool: pool}
}

func (repository *PostgresChallengeRepository) FindChallengeAccount(ctx context.Context, identifier string) (ChallengeAccount, error) {
	var account ChallengeAccount
	err := repository.pool.QueryRow(ctx, `SELECT id::text, email::text, status, contact_verified
FROM identity.accounts
WHERE deleted_at IS NULL AND email IS NOT NULL
  AND (email = $1 OR username = $1 OR mobile = $1)
LIMIT 1`, identifier).Scan(&account.ID, &account.Email, &account.Status, &account.Verified)
	if errors.Is(err, pgx.ErrNoRows) {
		return ChallengeAccount{}, ErrNotFound
	}
	if err != nil {
		return ChallengeAccount{}, err
	}
	return account, nil
}

func (repository *PostgresChallengeRepository) CreateChallenge(ctx context.Context, challenge Challenge) error {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx, `UPDATE identity.challenges SET consumed_at = CURRENT_TIMESTAMP
WHERE account_id = $1::uuid AND purpose = $2 AND consumed_at IS NULL`, challenge.AccountID, challenge.Purpose); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO identity.challenges (
    id, account_id, purpose, destination_hash, code_hash, link_token_hash,
    encrypted_delivery, attempts_remaining, resend_available_at, expires_at
) VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7, 6, $8, $9)`,
		challenge.ID, challenge.AccountID, challenge.Purpose, challenge.DestinationHash,
		challenge.CodeHash, challenge.LinkTokenHash, challenge.EncryptedDelivery,
		challenge.ResendAvailableAt, challenge.ExpiresAt); err != nil {
		return err
	}
	payload, _ := json.Marshal(map[string]any{
		"challenge_id": challenge.ID, "account_id": challenge.AccountID,
		"purpose": challenge.Purpose, "template": string(challenge.Purpose),
	})
	if _, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events (
    aggregate_type, aggregate_id, event_type, payload, metadata
) VALUES ('identity_account', $1, 'IdentityChallengeRequested', $2::jsonb, $3::jsonb)`,
		challenge.AccountID, string(payload), `{"contains_plaintext_secret":false}`); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (repository *PostgresChallengeRepository) ConsumeEmailVerification(ctx context.Context, challengeID string, proofHash []byte, linkProof bool, now time.Time) error {
	return repository.consume(ctx, challengeID, ChallengeEmailVerification, proofHash, linkProof, now, func(ctx context.Context, tx pgx.Tx, accountID string) error {
		_, err := tx.Exec(ctx, `UPDATE identity.accounts SET contact_verified = true,
updated_at = CURRENT_TIMESTAMP WHERE id = $1::uuid`, accountID)
		return err
	})
}

func (repository *PostgresChallengeRepository) ConsumePasswordReset(ctx context.Context, challengeID string, proofHash []byte,
	linkProof bool, passwordHash string, now time.Time) error {
	return repository.consume(ctx, challengeID, ChallengePasswordReset, proofHash, linkProof, now, func(ctx context.Context, tx pgx.Tx, accountID string) error {
		if _, err := tx.Exec(ctx, `UPDATE identity.account_credentials
SET password_hash = $2, password_algorithm = 'bcrypt', auth_version = auth_version + 1,
    password_changed_at = CURRENT_TIMESTAMP, locked_until = NULL, updated_at = CURRENT_TIMESTAMP
WHERE account_id = $1::uuid`, accountID, passwordHash); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE identity.sessions SET revoked_at = CURRENT_TIMESTAMP
WHERE account_id = $1::uuid AND revoked_at IS NULL`, accountID)
		return err
	})
}

func (repository *PostgresChallengeRepository) consume(ctx context.Context, challengeID string, purpose ChallengePurpose,
	proofHash []byte, linkProof bool, now time.Time, apply func(context.Context, pgx.Tx, string) error) error {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	var accountID string
	var codeHash, tokenHash []byte
	var attempts int
	var expiresAt time.Time
	var consumedAt *time.Time
	err = tx.QueryRow(ctx, `SELECT account_id::text, code_hash, link_token_hash,
attempts_remaining, expires_at, consumed_at
FROM identity.challenges WHERE id = $1::uuid AND purpose = $2 FOR UPDATE`, challengeID, purpose).Scan(
		&accountID, &codeHash, &tokenHash, &attempts, &expiresAt, &consumedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrChallengeInvalid
	}
	if err != nil {
		return err
	}
	if consumedAt != nil || attempts < 1 || !expiresAt.After(now) {
		return ErrChallengeInvalid
	}
	expected := codeHash
	if linkProof {
		expected = tokenHash
	}
	if len(expected) != len(proofHash) || subtle.ConstantTimeCompare(expected, proofHash) != 1 {
		if _, err := tx.Exec(ctx, `UPDATE identity.challenges
SET attempts_remaining = GREATEST(attempts_remaining - 1, 0) WHERE id = $1::uuid`, challengeID); err != nil {
			return err
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
		return ErrChallengeInvalid
	}
	if err := apply(ctx, tx, accountID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE identity.challenges SET consumed_at = $2,
attempts_remaining = 0 WHERE id = $1::uuid`, challengeID, now); err != nil {
		return err
	}
	payload, _ := json.Marshal(map[string]any{"challenge_id": challengeID, "account_id": accountID, "purpose": purpose})
	if _, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events (
    aggregate_type, aggregate_id, event_type, payload, metadata
) VALUES ('identity_account', $1, $2, $3::jsonb, '{}'::jsonb)`,
		accountID, challengeConsumedEvent(purpose), string(payload)); err != nil {
		return fmt.Errorf("record challenge consumption event: %w", err)
	}
	return tx.Commit(ctx)
}

func challengeConsumedEvent(purpose ChallengePurpose) string {
	if purpose == ChallengePasswordReset {
		return "PasswordResetCompleted"
	}
	return "EmailVerified"
}
