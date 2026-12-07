package identity

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type RegistrationRepository interface {
	CreateRegistrationAccount(context.Context, RegistrationCommand, string, string, []byte) (RegistrationAccount, error)
}

type PostgresRegistrationRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRegistrationRepository(pool *pgxpool.Pool) *PostgresRegistrationRepository {
	return &PostgresRegistrationRepository{pool: pool}
}

func (repository *PostgresRegistrationRepository) CreateRegistrationAccount(
	ctx context.Context,
	command RegistrationCommand,
	passwordHash string,
	username string,
	ipHash []byte,
) (RegistrationAccount, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return RegistrationAccount{}, fmt.Errorf("begin registration: %w", err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	var roleID string
	err = tx.QueryRow(ctx, `SELECT id::text FROM identity.roles
WHERE code = $1 AND NOT is_administrator LIMIT 1`, command.AccountType).Scan(&roleID)
	if errors.Is(err, pgx.ErrNoRows) {
		return RegistrationAccount{}, ErrRoleUnavailable
	}
	if err != nil {
		return RegistrationAccount{}, fmt.Errorf("find registration role: %w", err)
	}

	account := RegistrationAccount{
		DisplayName: command.DisplayName,
		Email:       command.Email,
		Username:    username,
		AccountType: command.AccountType,
		AuthVersion: 1,
	}
	err = tx.QueryRow(ctx, `INSERT INTO identity.accounts (
    display_name, status, username, email, contact_verified, access_content
) VALUES ($1, 'active', $2, $3, false, true)
RETURNING id::text`, command.DisplayName, username, command.Email).Scan(&account.ID)
	if err != nil {
		return RegistrationAccount{}, registrationPersistenceError(err)
	}

	if _, err := tx.Exec(ctx, `INSERT INTO identity.account_credentials (
    account_id, password_hash, password_algorithm, auth_version,
    password_changed_at, updated_at
) VALUES ($1::uuid, $2, 'bcrypt', 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`, account.ID, passwordHash); err != nil {
		return RegistrationAccount{}, fmt.Errorf("create registration credentials: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO identity.account_roles (
    account_id, role_id, is_primary
) VALUES ($1::uuid, $2::uuid, true)`, account.ID, roleID); err != nil {
		return RegistrationAccount{}, fmt.Errorf("assign registration role: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO identity.account_profiles (account_id)
VALUES ($1::uuid)`, account.ID); err != nil {
		return RegistrationAccount{}, fmt.Errorf("create registration profile: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO identity.account_preferences (
    account_id, locale, timezone
) VALUES ($1::uuid, NULLIF($2, ''), NULLIF($3, ''))`, account.ID, command.Locale, command.Timezone); err != nil {
		return RegistrationAccount{}, fmt.Errorf("create registration preferences: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO identity.account_consents (
    account_id, consent_type, policy_version, source, ip_hash
) VALUES
    ($1::uuid, 'terms', $2, 'web_registration', NULLIF($3, ''::bytea)),
    ($1::uuid, 'privacy', $2, 'web_registration', NULLIF($3, ''::bytea))`, account.ID, command.PolicyVersion, nullableBytes(ipHash)); err != nil {
		return RegistrationAccount{}, fmt.Errorf("record registration consent: %w", err)
	}

	payload, _ := json.Marshal(map[string]any{
		"account_id": account.ID, "role": command.AccountType, "contact_verified": false,
	})
	if _, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events (
    aggregate_type, aggregate_id, event_type, payload, metadata
) VALUES ('identity_account', $1, 'IdentityAccountRegistered', $2::jsonb,
          '{"contains_plaintext_secret":false}'::jsonb)`, account.ID, string(payload)); err != nil {
		return RegistrationAccount{}, fmt.Errorf("record registration event: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events (
    actor_public_id, actor_type, action, resource_type, resource_public_id,
    changes, context
) VALUES ($1::uuid, 'user', 'identity.account_registered', 'identity_account', $1,
          '{"created":true}'::jsonb, $2::jsonb)`, account.ID,
		fmt.Sprintf(`{"role":%q,"source":"web_registration"}`, command.AccountType)); err != nil {
		return RegistrationAccount{}, fmt.Errorf("record registration audit: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return RegistrationAccount{}, registrationPersistenceError(err)
	}
	return account, nil
}

func registrationPersistenceError(err error) error {
	var postgresError *pgconn.PgError
	if !errors.As(err, &postgresError) {
		return fmt.Errorf("persist registration: %w", err)
	}
	switch postgresError.ConstraintName {
	case "accounts_email_unique_idx", "accounts_mobile_unique_idx":
		return ErrRegistrationExists
	case "accounts_username_unique_idx":
		return ErrUsernameConflict
	default:
		return fmt.Errorf("persist registration: %w", err)
	}
}
