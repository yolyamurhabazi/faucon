package identity

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository interface {
	FindCredential(context.Context, string) (CredentialAccount, error)
	FindCredentialByID(context.Context, string) (CredentialAccount, error)
	CreateSession(context.Context, string, []byte, []byte, int, []byte, []byte, time.Time) (string, error)
	FindSession(context.Context, []byte) (Principal, []byte, string, error)
	TouchSession(context.Context, string, time.Time) error
	RevokeSession(context.Context, string, string, []byte, []byte) error
	RevokeAllSessions(context.Context, string, string, []byte, []byte) error
	RecordLoginFailure(context.Context, *string, string, []byte, []byte) error
}

type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (repository *PostgresRepository) FindCredential(ctx context.Context, identifier string) (CredentialAccount, error) {
	return repository.findCredential(ctx, `account.email = $1 OR account.username = $1 OR account.mobile = $1`, identifier)
}

func (repository *PostgresRepository) FindCredentialByID(ctx context.Context, accountID string) (CredentialAccount, error) {
	return repository.findCredential(ctx, `account.id = $1::uuid`, accountID)
}

func (repository *PostgresRepository) findCredential(ctx context.Context, predicate string, value any) (CredentialAccount, error) {
	var account CredentialAccount
	err := repository.pool.QueryRow(ctx, `
SELECT account.id::text, account.display_name, account.status,
       COALESCE(credentials.password_hash, ''), COALESCE(credentials.password_algorithm, ''),
       credentials.auth_version, account.banned, account.banned_from, account.banned_until,
       credentials.locked_until,
       account.access_content, account.deleted_at
FROM identity.accounts account
JOIN identity.account_credentials credentials ON credentials.account_id = account.id
WHERE account.deleted_at IS NULL
  AND (`+predicate+`)
LIMIT 1`, value).Scan(
		&account.ID, &account.DisplayName, &account.Status, &account.PasswordHash,
		&account.PasswordAlgorithm, &account.AuthVersion, &account.Banned,
		&account.BannedFrom, &account.BannedUntil, &account.LockedUntil,
		&account.AccessContent, &account.DeletedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return CredentialAccount{}, ErrNotFound
	}
	if err != nil {
		return CredentialAccount{}, fmt.Errorf("find credential: %w", err)
	}
	return account, nil
}

func (repository *PostgresRepository) CreateSession(ctx context.Context, accountID string, tokenHash, csrfHash []byte,
	authVersion int, userAgentHash, ipHash []byte, expiresAt time.Time) (string, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	var sessionID string
	if err := tx.QueryRow(ctx, `INSERT INTO identity.sessions (
    account_id, token_hash, csrf_hash, auth_version, user_agent_hash, ip_hash, expires_at
) VALUES ($1::uuid, $2, $3, $4, NULLIF($5, ''::bytea), NULLIF($6, ''::bytea), $7)
RETURNING id::text`, accountID, tokenHash, csrfHash, authVersion, nullableBytes(userAgentHash), nullableBytes(ipHash), expiresAt).Scan(&sessionID); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `UPDATE identity.accounts SET login_count = login_count + 1,
updated_at = CURRENT_TIMESTAMP WHERE id = $1::uuid`, accountID); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO identity.authentication_events (
    account_id, event_type, success, reason, ip_hash, session_id
) VALUES ($1::uuid, 'login', true, 'authenticated', NULLIF($2, ''::bytea), $3::uuid)`,
		accountID, nullableBytes(ipHash), sessionID); err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return sessionID, nil
}

func (repository *PostgresRepository) FindSession(ctx context.Context, tokenHash []byte) (Principal, []byte, string, error) {
	var principal Principal
	var csrfHash []byte
	var sessionID string
	err := repository.pool.QueryRow(ctx, `
SELECT account.id::text, account.display_name, COALESCE(account.username::text, ''),
       account.contact_verified, session.expires_at, session.csrf_hash, session.id::text,
       COALESCE(array_agg(DISTINCT role.code::text) FILTER (WHERE role.id IS NOT NULL), ARRAY[]::text[]),
       COALESCE(array_agg(DISTINCT permission.code::text) FILTER (
           WHERE permission.id IS NOT NULL AND role_permission.allowed
       ), ARRAY[]::text[])
FROM identity.sessions session
JOIN identity.accounts account ON account.id = session.account_id
JOIN identity.account_credentials credentials ON credentials.account_id = account.id
LEFT JOIN identity.account_roles account_role ON account_role.account_id = account.id
LEFT JOIN identity.roles role ON role.id = account_role.role_id
LEFT JOIN identity.role_permissions role_permission ON role_permission.role_id = role.id
LEFT JOIN identity.permissions permission ON permission.id = role_permission.permission_id
WHERE session.token_hash = $1
  AND session.revoked_at IS NULL AND session.expires_at > CURRENT_TIMESTAMP
  AND session.auth_version = credentials.auth_version
  AND account.deleted_at IS NULL AND account.status = 'active'
  AND account.access_content
  AND (
      NOT account.banned
      OR account.banned_from > CURRENT_TIMESTAMP
      OR (account.banned_until IS NOT NULL AND account.banned_until <= CURRENT_TIMESTAMP)
  )
GROUP BY account.id, session.id
LIMIT 1`, tokenHash).Scan(
		&principal.ID, &principal.DisplayName, &principal.Username, &principal.Verified,
		&principal.ExpiresAt, &csrfHash, &sessionID, &principal.Roles, &principal.Permissions,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Principal{}, nil, "", ErrSessionInvalid
	}
	if err != nil {
		return Principal{}, nil, "", fmt.Errorf("find session: %w", err)
	}
	return principal, csrfHash, sessionID, nil
}

func (repository *PostgresRepository) TouchSession(ctx context.Context, sessionID string, now time.Time) error {
	_, err := repository.pool.Exec(ctx, `UPDATE identity.sessions SET last_seen_at = $2
WHERE id = $1::uuid AND last_seen_at < $2 - INTERVAL '5 minutes'`, sessionID, now)
	return err
}

func (repository *PostgresRepository) RevokeSession(ctx context.Context, sessionID, accountID string, identifierHash, ipHash []byte) error {
	return repository.revoke(ctx, accountID, sessionID, "logout", identifierHash, ipHash)
}

func (repository *PostgresRepository) RevokeAllSessions(ctx context.Context, accountID, currentSessionID string, identifierHash, ipHash []byte) error {
	return repository.revoke(ctx, accountID, "", "logout_all", identifierHash, ipHash)
}

func (repository *PostgresRepository) revoke(ctx context.Context, accountID, sessionID, eventType string, identifierHash, ipHash []byte) error {
	tx, err := repository.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if sessionID == "" {
		_, err = tx.Exec(ctx, `UPDATE identity.sessions SET revoked_at = CURRENT_TIMESTAMP
WHERE account_id = $1::uuid AND revoked_at IS NULL`, accountID)
	} else {
		_, err = tx.Exec(ctx, `UPDATE identity.sessions SET revoked_at = CURRENT_TIMESTAMP
WHERE id = $1::uuid AND account_id = $2::uuid AND revoked_at IS NULL`, sessionID, accountID)
	}
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO identity.authentication_events (
    account_id, event_type, success, reason, identifier_hash, ip_hash, session_id
) VALUES ($1::uuid, $2, true, 'user_requested', NULLIF($3, ''::bytea), NULLIF($4, ''::bytea), NULLIF($5, '')::uuid)`,
		accountID, eventType, nullableBytes(identifierHash), nullableBytes(ipHash), sessionID)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (repository *PostgresRepository) RecordLoginFailure(ctx context.Context, accountID *string, reason string, identifierHash, ipHash []byte) error {
	var account any
	if accountID != nil && *accountID != "" {
		account = *accountID
	}
	_, err := repository.pool.Exec(ctx, `INSERT INTO identity.authentication_events (
    account_id, event_type, success, reason, identifier_hash, ip_hash
) VALUES (NULLIF($1, '')::uuid, 'login', false, $2, NULLIF($3, ''::bytea), NULLIF($4, ''::bytea))`,
		account, reason, nullableBytes(identifierHash), nullableBytes(ipHash))
	return err
}

func (repository *PostgresRepository) ListActiveSessions(ctx context.Context, accountID, currentSessionID string) ([]ActiveSession, error) {
	rows, err := repository.pool.Query(ctx, `SELECT id::text,id=$2::uuid,created_at,last_seen_at,expires_at
FROM identity.sessions
WHERE account_id=$1::uuid AND revoked_at IS NULL AND expires_at>CURRENT_TIMESTAMP
ORDER BY (id=$2::uuid) DESC,last_seen_at DESC,id`, accountID, currentSessionID)
	if err != nil {
		return nil, fmt.Errorf("list active sessions: %w", err)
	}
	defer rows.Close()
	items := make([]ActiveSession, 0)
	for rows.Next() {
		var item ActiveSession
		if err := rows.Scan(&item.PublicID, &item.Current, &item.CreatedAt, &item.LastSeenAt, &item.ExpiresAt); err != nil {
			return nil, fmt.Errorf("scan active session: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func (repository *PostgresRepository) RevokeManagedSession(ctx context.Context, accountID, targetSessionID string, identifierHash, ipHash []byte) error {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	var found bool
	if err := tx.QueryRow(ctx, `SELECT true FROM identity.sessions WHERE id=$1::uuid AND account_id=$2::uuid AND revoked_at IS NULL AND expires_at>CURRENT_TIMESTAMP FOR UPDATE`, targetSessionID, accountID).Scan(&found); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE identity.sessions SET revoked_at=CURRENT_TIMESTAMP WHERE id=$1::uuid AND account_id=$2::uuid`, targetSessionID, accountID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO identity.authentication_events(account_id,event_type,success,reason,identifier_hash,ip_hash,session_id)
VALUES($1::uuid,'logout',true,'session_revoked',NULLIF($2,''::bytea),NULLIF($3,''::bytea),$4::uuid)`, accountID, nullableBytes(identifierHash), nullableBytes(ipHash), targetSessionID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes,context)
VALUES($1::uuid,'identity.session.revoke','identity_session',$2,'{"status":"revoked"}'::jsonb,'{"contains_private_data":false}'::jsonb)`, accountID, targetSessionID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func nullableBytes(value []byte) []byte {
	if len(value) == 0 {
		return nil
	}
	return value
}
