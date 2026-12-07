package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"lms.local/platform/internal/platform/config"
)

type transformStep struct {
	name string
	sql  string
}

type countCheck struct {
	name        string
	sourceTable string
	targetTable string
	expected    int64
	actual      int64
	passed      bool
	details     map[string]any
}

func main() {
	runID := flag.String("run", "", "reconciled migration run UUID; defaults to the latest run")
	flag.Parse()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	cfg := config.Load()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	pool, err := pgxpool.New(ctx, cfg.PostgresURL)
	if err != nil {
		logger.Error("open PostgreSQL pool", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	selectedRun, err := selectReconciledRun(ctx, pool, strings.TrimSpace(*runID))
	if err != nil {
		logger.Error("select reconciled migration run", "error", err)
		os.Exit(1)
	}
	checks, err := transformIdentity(ctx, pool, selectedRun, logger)
	if err != nil {
		logger.Error("transform identity domain", "run_id", selectedRun, "error", err)
		os.Exit(1)
	}
	logger.Info("identity domain transformed",
		"run_id", selectedRun,
		"checks", len(checks),
		"passed", len(checks),
	)
}

func selectReconciledRun(ctx context.Context, pool *pgxpool.Pool, requested string) (string, error) {
	query := `SELECT id::text FROM migration.runs WHERE status = 'reconciled'`
	args := []any{}
	if requested != "" {
		query += " AND id = $1::uuid"
		args = append(args, requested)
	}
	query += " ORDER BY started_at DESC LIMIT 1"
	var runID string
	err := pool.QueryRow(ctx, query, args...).Scan(&runID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errors.New("no reconciled migration run found")
	}
	if err != nil {
		return "", fmt.Errorf("query reconciled migration run: %w", err)
	}
	return runID, nil
}

func transformIdentity(ctx context.Context, pool *pgxpool.Pool, runID string, logger *slog.Logger) ([]countCheck, error) {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return nil, fmt.Errorf("begin identity transformation: %w", err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	for _, step := range identityTransformSteps() {
		result, err := tx.Exec(ctx, step.sql, runID)
		if err != nil {
			return nil, fmt.Errorf("execute %s: %w", step.name, err)
		}
		logger.Info("identity transform step completed", "step", step.name, "affected", result.RowsAffected())
	}

	checks, err := identityChecks(ctx, tx, runID)
	if err != nil {
		return nil, err
	}
	for _, check := range checks {
		if !check.passed {
			return nil, fmt.Errorf("identity reconciliation failed for %s: source=%d target=%d", check.name, check.expected, check.actual)
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM migration.reconciliation_results
WHERE run_id = $1::uuid AND domain = 'identity'`, runID); err != nil {
		return nil, fmt.Errorf("clear identity reconciliation results: %w", err)
	}
	for _, check := range checks {
		if err := saveIdentityCheck(ctx, tx, runID, check); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit identity transformation: %w", err)
	}
	return checks, nil
}

func identityTransformSteps() []transformStep {
	return []transformStep{
		{name: "roles", sql: `
INSERT INTO identity.roles (legacy_id, code, is_administrator, created_at, updated_at)
SELECT (payload->>'id')::bigint,
       payload->>'name',
       COALESCE((payload->>'is_admin')::integer, 0) <> 0,
       COALESCE(to_timestamp(NULLIF(payload->>'created_at', '')::double precision), CURRENT_TIMESTAMP),
       CURRENT_TIMESTAMP
FROM migration.active_source_rows
WHERE run_id = $1::uuid AND table_name = 'roles'
ON CONFLICT (legacy_id) DO UPDATE SET
    code = EXCLUDED.code,
    is_administrator = EXCLUDED.is_administrator,
    updated_at = CURRENT_TIMESTAMP`},
		{name: "role_translations", sql: `
INSERT INTO identity.role_translations (legacy_id, role_id, locale, caption)
SELECT (source.payload->>'id')::bigint,
       role.id,
       source.payload->>'locale',
       source.payload->>'caption'
FROM migration.active_source_rows source
JOIN identity.roles role ON role.legacy_id = (source.payload->>'role_id')::bigint
WHERE source.run_id = $1::uuid AND source.table_name = 'role_translations'
ON CONFLICT (legacy_id) DO UPDATE SET
    role_id = EXCLUDED.role_id,
    locale = EXCLUDED.locale,
    caption = EXCLUDED.caption`},
		{name: "permissions", sql: `
INSERT INTO identity.permissions (legacy_id, parent_id, code, caption, audience, updated_at)
SELECT (payload->>'id')::bigint,
       NULL,
       payload->>'name',
       payload->>'caption',
       payload->>'type',
       CURRENT_TIMESTAMP
FROM migration.active_source_rows
WHERE run_id = $1::uuid AND table_name = 'sections'
ON CONFLICT (legacy_id) DO UPDATE SET
    code = EXCLUDED.code,
    caption = EXCLUDED.caption,
    audience = EXCLUDED.audience,
    updated_at = CURRENT_TIMESTAMP`},
		{name: "permission_hierarchy", sql: `
UPDATE identity.permissions child
SET parent_id = parent.id,
    updated_at = CURRENT_TIMESTAMP
FROM migration.active_source_rows source
LEFT JOIN identity.permissions parent
  ON parent.legacy_id = NULLIF(source.payload->>'section_group_id', '')::bigint
WHERE source.run_id = $1::uuid
  AND source.table_name = 'sections'
  AND child.legacy_id = (source.payload->>'id')::bigint
  AND child.parent_id IS DISTINCT FROM parent.id`},
		{name: "role_permissions", sql: `
INSERT INTO identity.role_permissions (
    legacy_id, role_id, permission_id, allowed, updated_at
)
SELECT (source.payload->>'id')::bigint,
       role.id,
       permission.id,
       COALESCE((source.payload->>'allow')::integer, 0) <> 0,
       CURRENT_TIMESTAMP
FROM migration.active_source_rows source
JOIN identity.roles role ON role.legacy_id = (source.payload->>'role_id')::bigint
JOIN identity.permissions permission ON permission.legacy_id = (source.payload->>'section_id')::bigint
WHERE source.run_id = $1::uuid AND source.table_name = 'permissions'
ON CONFLICT (legacy_id) DO UPDATE SET
    role_id = EXCLUDED.role_id,
    permission_id = EXCLUDED.permission_id,
    allowed = EXCLUDED.allowed,
    updated_at = CURRENT_TIMESTAMP`},
		{name: "accounts", sql: `
INSERT INTO identity.accounts (
    legacy_id, display_name, status, username, email, mobile, contact_verified,
    login_count, organization_legacy_id, banned, banned_from, banned_until,
    access_content, created_at, updated_at, deleted_at
)
SELECT (payload->>'id')::bigint,
       COALESCE(NULLIF(payload->>'full_name', ''), 'User ' || (payload->>'id')),
       CASE WHEN payload->>'status' IN ('active', 'pending', 'inactive')
            THEN payload->>'status' ELSE 'inactive' END,
       NULLIF(payload->>'username', ''),
       NULLIF(lower(payload->>'email'), ''),
       NULLIF(payload->>'mobile', ''),
       COALESCE((payload->>'verified')::integer, 0) <> 0,
       GREATEST(COALESCE((payload->>'logged_count')::integer, 0), 0),
       NULLIF(payload->>'organ_id', '')::bigint,
       COALESCE((payload->>'ban')::integer, 0) <> 0,
       CASE WHEN NULLIF(payload->>'ban_start_at', '') IS NULL THEN NULL
            ELSE to_timestamp((payload->>'ban_start_at')::double precision) END,
       CASE WHEN NULLIF(payload->>'ban_end_at', '') IS NULL THEN NULL
            ELSE to_timestamp((payload->>'ban_end_at')::double precision) END,
       COALESCE((payload->>'access_content')::integer, 1) <> 0,
       COALESCE(to_timestamp(NULLIF(payload->>'created_at', '')::double precision), CURRENT_TIMESTAMP),
       COALESCE(to_timestamp(NULLIF(payload->>'updated_at', '')::double precision),
                to_timestamp(NULLIF(payload->>'created_at', '')::double precision), CURRENT_TIMESTAMP),
       CASE WHEN NULLIF(payload->>'deleted_at', '') IS NULL THEN NULL
            ELSE to_timestamp((payload->>'deleted_at')::double precision) END
FROM migration.active_source_rows
WHERE run_id = $1::uuid AND table_name = 'users'
ON CONFLICT (legacy_id) DO UPDATE SET
    display_name = EXCLUDED.display_name,
    status = EXCLUDED.status,
    username = EXCLUDED.username,
    email = EXCLUDED.email,
    mobile = EXCLUDED.mobile,
    contact_verified = EXCLUDED.contact_verified,
    login_count = EXCLUDED.login_count,
    organization_legacy_id = EXCLUDED.organization_legacy_id,
    banned = EXCLUDED.banned,
    banned_from = EXCLUDED.banned_from,
    banned_until = EXCLUDED.banned_until,
    access_content = EXCLUDED.access_content,
    updated_at = EXCLUDED.updated_at,
    deleted_at = EXCLUDED.deleted_at`},
		{name: "account_credentials", sql: `
INSERT INTO identity.account_credentials (
    account_id, password_hash, password_algorithm, password_migrated_at, updated_at
)
SELECT account.id,
       NULLIF(source.payload->>'password', ''),
       CASE
           WHEN source.payload->>'password' LIKE '$2a$%'
             OR source.payload->>'password' LIKE '$2b$%'
             OR source.payload->>'password' LIKE '$2y$%' THEN 'bcrypt'
           WHEN source.payload->>'password' LIKE '$argon2id$%' THEN 'argon2id'
           WHEN NULLIF(source.payload->>'password', '') IS NULL THEN NULL
           ELSE 'unknown'
       END,
       CASE WHEN NULLIF(source.payload->>'password', '') IS NULL THEN NULL ELSE CURRENT_TIMESTAMP END,
       CURRENT_TIMESTAMP
FROM migration.active_source_rows source
JOIN identity.accounts account ON account.legacy_id = (source.payload->>'id')::bigint
WHERE source.run_id = $1::uuid AND source.table_name = 'users'
ON CONFLICT (account_id) DO UPDATE SET
    password_hash = EXCLUDED.password_hash,
    password_algorithm = EXCLUDED.password_algorithm,
    password_migrated_at = CASE
        WHEN identity.account_credentials.password_hash IS DISTINCT FROM EXCLUDED.password_hash
        THEN EXCLUDED.password_migrated_at
        ELSE identity.account_credentials.password_migrated_at
    END,
    auth_version = CASE
        WHEN identity.account_credentials.password_hash IS DISTINCT FROM EXCLUDED.password_hash
        THEN identity.account_credentials.auth_version + 1
        ELSE identity.account_credentials.auth_version
    END,
    updated_at = CURRENT_TIMESTAMP`},
		{name: "account_roles", sql: `
INSERT INTO identity.account_roles (account_id, role_id, is_primary, assigned_at)
SELECT account.id,
       role.id,
       true,
       COALESCE(to_timestamp(NULLIF(source.payload->>'created_at', '')::double precision), CURRENT_TIMESTAMP)
FROM migration.active_source_rows source
JOIN identity.accounts account ON account.legacy_id = (source.payload->>'id')::bigint
JOIN identity.roles role ON role.legacy_id = (source.payload->>'role_id')::bigint
WHERE source.run_id = $1::uuid AND source.table_name = 'users'
ON CONFLICT (account_id, role_id) DO UPDATE SET is_primary = true`},
		{name: "account_profiles", sql: `
INSERT INTO identity.account_profiles (
    account_id, bio, headline, about, address, avatar_path, avatar_settings,
    cover_path, profile_video_path, secondary_image_path,
    country_legacy_id, province_legacy_id, city_legacy_id, district_legacy_id,
    offline_message, updated_at
)
SELECT account.id,
       NULLIF(source.payload->>'bio', ''),
       NULLIF(source.payload->>'headline', ''),
       NULLIF(source.payload->>'about', ''),
       NULLIF(source.payload->>'address', ''),
       NULLIF(source.payload->>'avatar', ''),
       CASE WHEN NULLIF(source.payload->>'avatar_settings', '') IS NULL THEN NULL
            ELSE jsonb_build_object('legacy', source.payload->>'avatar_settings') END,
       NULLIF(source.payload->>'cover_img', ''),
       NULLIF(source.payload->>'profile_video', ''),
       NULLIF(source.payload->>'profile_secondary_image', ''),
       NULLIF(source.payload->>'country_id', '')::bigint,
       NULLIF(source.payload->>'province_id', '')::bigint,
       NULLIF(source.payload->>'city_id', '')::bigint,
       NULLIF(source.payload->>'district_id', '')::bigint,
       NULLIF(source.payload->>'offline_message', ''),
       COALESCE(to_timestamp(NULLIF(source.payload->>'updated_at', '')::double precision), CURRENT_TIMESTAMP)
FROM migration.active_source_rows source
JOIN identity.accounts account ON account.legacy_id = (source.payload->>'id')::bigint
WHERE source.run_id = $1::uuid AND source.table_name = 'users'
ON CONFLICT (account_id) DO UPDATE SET
    bio = EXCLUDED.bio,
    headline = EXCLUDED.headline,
    about = EXCLUDED.about,
    address = EXCLUDED.address,
    avatar_path = EXCLUDED.avatar_path,
    avatar_settings = EXCLUDED.avatar_settings,
    cover_path = EXCLUDED.cover_path,
    profile_video_path = EXCLUDED.profile_video_path,
    secondary_image_path = EXCLUDED.secondary_image_path,
    country_legacy_id = EXCLUDED.country_legacy_id,
    province_legacy_id = EXCLUDED.province_legacy_id,
    city_legacy_id = EXCLUDED.city_legacy_id,
    district_legacy_id = EXCLUDED.district_legacy_id,
    offline_message = EXCLUDED.offline_message,
    updated_at = EXCLUDED.updated_at`},
		{name: "account_preferences", sql: `
INSERT INTO identity.account_preferences (
    account_id, locale, currency, timezone, theme, public_chat, public_messages,
    profile_statistics, ai_content, newsletter, offline_mode, updated_at
)
SELECT account.id,
       NULLIF(source.payload->>'language', ''),
       NULLIF(source.payload->>'currency', ''),
       NULLIF(source.payload->>'timezone', ''),
       CASE WHEN source.payload->>'theme_color_mode' IN ('light', 'dark')
            THEN source.payload->>'theme_color_mode' ELSE NULL END,
       COALESCE((source.payload->>'enable_public_chat')::integer, 0) <> 0,
       COALESCE((source.payload->>'public_message')::integer, 0) <> 0,
       COALESCE((source.payload->>'enable_profile_statistics')::integer, 0) <> 0,
       COALESCE((source.payload->>'enable_ai_content')::integer, 0) <> 0,
       COALESCE((source.payload->>'newsletter')::integer, 0) <> 0,
       COALESCE((source.payload->>'offline')::integer, 0) <> 0,
       CURRENT_TIMESTAMP
FROM migration.active_source_rows source
JOIN identity.accounts account ON account.legacy_id = (source.payload->>'id')::bigint
WHERE source.run_id = $1::uuid AND source.table_name = 'users'
ON CONFLICT (account_id) DO UPDATE SET
    locale = EXCLUDED.locale,
    currency = EXCLUDED.currency,
    timezone = EXCLUDED.timezone,
    theme = EXCLUDED.theme,
    public_chat = EXCLUDED.public_chat,
    public_messages = EXCLUDED.public_messages,
    profile_statistics = EXCLUDED.profile_statistics,
    ai_content = EXCLUDED.ai_content,
    newsletter = EXCLUDED.newsletter,
    offline_mode = EXCLUDED.offline_mode,
    updated_at = CURRENT_TIMESTAMP`},
		{name: "external_identities", sql: `
WITH providers AS (
    SELECT account.id AS account_id, source.payload,
           unnest(ARRAY['google', 'github', 'facebook']) AS provider,
           unnest(ARRAY[
               NULLIF(source.payload->>'google_id', ''),
               NULLIF(source.payload->>'github_id', ''),
               NULLIF(source.payload->>'facebook_id', '')
           ]) AS provider_subject
    FROM migration.active_source_rows source
    JOIN identity.accounts account ON account.legacy_id = (source.payload->>'id')::bigint
    WHERE source.run_id = $1::uuid AND source.table_name = 'users'
)
INSERT INTO identity.external_identities (
    account_id, provider, provider_subject, updated_at
)
SELECT account_id, provider, provider_subject, CURRENT_TIMESTAMP
FROM providers
WHERE provider_subject IS NOT NULL
ON CONFLICT (account_id, provider) DO UPDATE SET
    provider_subject = EXCLUDED.provider_subject,
    updated_at = CURRENT_TIMESTAMP`},
		{name: "identity_id_map", sql: `
INSERT INTO migration.id_map (
    run_id, domain, source_table, source_key, target_schema, target_table, target_id
)
SELECT $1::uuid, 'identity', 'users', legacy_id::text, 'identity', 'accounts', id
FROM identity.accounts WHERE legacy_id IS NOT NULL
UNION ALL
SELECT $1::uuid, 'identity', 'roles', legacy_id::text, 'identity', 'roles', id
FROM identity.roles
UNION ALL
SELECT $1::uuid, 'identity', 'sections', legacy_id::text, 'identity', 'permissions', id
FROM identity.permissions
UNION ALL
SELECT $1::uuid, 'identity', 'permissions', legacy_id::text, 'identity', 'role_permissions', id
FROM identity.role_permissions
ON CONFLICT (run_id, source_table, source_key) DO UPDATE SET
    target_schema = EXCLUDED.target_schema,
    target_table = EXCLUDED.target_table,
    target_id = EXCLUDED.target_id`},
	}
}

func identityChecks(ctx context.Context, tx pgx.Tx, runID string) ([]countCheck, error) {
	definitions := []struct {
		name        string
		sourceTable string
		targetTable string
		expectedSQL string
		actualSQL   string
	}{
		{"roles", "roles", "identity.roles", sourceTableCountSQL("roles"), `SELECT count(*) FROM identity.roles target JOIN migration.active_source_rows source ON source.run_id = $1::uuid AND source.table_name = 'roles' AND (source.payload->>'id')::bigint = target.legacy_id`},
		{"role_translations", "role_translations", "identity.role_translations", sourceTableCountSQL("role_translations"), `SELECT count(*) FROM identity.role_translations target JOIN migration.active_source_rows source ON source.run_id = $1::uuid AND source.table_name = 'role_translations' AND (source.payload->>'id')::bigint = target.legacy_id`},
		{"permissions", "sections", "identity.permissions", sourceTableCountSQL("sections"), `SELECT count(*) FROM identity.permissions target JOIN migration.active_source_rows source ON source.run_id = $1::uuid AND source.table_name = 'sections' AND (source.payload->>'id')::bigint = target.legacy_id`},
		{"role_permissions", "permissions", "identity.role_permissions", sourceTableCountSQL("permissions"), `SELECT count(*) FROM identity.role_permissions target JOIN migration.active_source_rows source ON source.run_id = $1::uuid AND source.table_name = 'permissions' AND (source.payload->>'id')::bigint = target.legacy_id`},
		{"accounts", "users", "identity.accounts", sourceTableCountSQL("users"), `SELECT count(*) FROM identity.accounts target JOIN migration.active_source_rows source ON source.run_id = $1::uuid AND source.table_name = 'users' AND (source.payload->>'id')::bigint = target.legacy_id`},
		{"account_credentials", "users", "identity.account_credentials", sourceTableCountSQL("users"), `SELECT count(*) FROM identity.account_credentials target JOIN identity.accounts account ON account.id = target.account_id JOIN migration.active_source_rows source ON source.run_id = $1::uuid AND source.table_name = 'users' AND (source.payload->>'id')::bigint = account.legacy_id`},
		{"account_roles", "users", "identity.account_roles", sourceTableCountSQL("users"), `SELECT count(*) FROM identity.account_roles target JOIN identity.accounts account ON account.id = target.account_id JOIN migration.active_source_rows source ON source.run_id = $1::uuid AND source.table_name = 'users' AND (source.payload->>'id')::bigint = account.legacy_id WHERE target.is_primary`},
		{"account_profiles", "users", "identity.account_profiles", sourceTableCountSQL("users"), `SELECT count(*) FROM identity.account_profiles target JOIN identity.accounts account ON account.id = target.account_id JOIN migration.active_source_rows source ON source.run_id = $1::uuid AND source.table_name = 'users' AND (source.payload->>'id')::bigint = account.legacy_id`},
		{"account_preferences", "users", "identity.account_preferences", sourceTableCountSQL("users"), `SELECT count(*) FROM identity.account_preferences target JOIN identity.accounts account ON account.id = target.account_id JOIN migration.active_source_rows source ON source.run_id = $1::uuid AND source.table_name = 'users' AND (source.payload->>'id')::bigint = account.legacy_id`},
		{"external_identities", "users", "identity.external_identities", `SELECT COALESCE(sum(
            (CASE WHEN NULLIF(payload->>'google_id', '') IS NULL THEN 0 ELSE 1 END) +
            (CASE WHEN NULLIF(payload->>'github_id', '') IS NULL THEN 0 ELSE 1 END) +
            (CASE WHEN NULLIF(payload->>'facebook_id', '') IS NULL THEN 0 ELSE 1 END)
        ), 0) FROM migration.active_source_rows WHERE run_id = $1::uuid AND table_name = 'users'`, `SELECT count(*) FROM identity.external_identities target JOIN identity.accounts account ON account.id = target.account_id JOIN migration.active_source_rows source ON source.run_id = $1::uuid AND source.table_name = 'users' AND (source.payload->>'id')::bigint = account.legacy_id`},
	}

	checks := make([]countCheck, 0, len(definitions)+2)
	for _, definition := range definitions {
		var expected, actual int64
		if err := tx.QueryRow(ctx, definition.expectedSQL, runID).Scan(&expected); err != nil {
			return nil, fmt.Errorf("count source for %s: %w", definition.name, err)
		}
		if err := tx.QueryRow(ctx, definition.actualSQL, runID).Scan(&actual); err != nil {
			return nil, fmt.Errorf("count target for %s: %w", definition.name, err)
		}
		checks = append(checks, countCheck{
			name: definition.name, sourceTable: definition.sourceTable, targetTable: definition.targetTable,
			expected: expected, actual: actual, passed: expected == actual, details: map[string]any{},
		})
	}

	var sourceHashes, targetHashes int64
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM migration.active_source_rows
WHERE run_id = $1::uuid AND table_name = 'users' AND NULLIF(payload->>'password', '') IS NOT NULL`, runID).Scan(&sourceHashes); err != nil {
		return nil, fmt.Errorf("count source password hashes: %w", err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*)
FROM identity.account_credentials credential
JOIN identity.accounts account ON account.id = credential.account_id
JOIN migration.active_source_rows source
  ON source.run_id = $1::uuid AND source.table_name = 'users'
 AND (source.payload->>'id')::bigint = account.legacy_id
WHERE credential.password_hash IS NOT NULL
  AND credential.password_hash = source.payload->>'password'`, runID).Scan(&targetHashes); err != nil {
		return nil, fmt.Errorf("verify password hash preservation: %w", err)
	}
	checks = append(checks, countCheck{
		name: "password_hash_preservation", sourceTable: "users", targetTable: "identity.account_credentials",
		expected: sourceHashes, actual: targetHashes, passed: sourceHashes == targetHashes,
		details: map[string]any{"comparison": "byte_exact", "secret_values_logged": false},
	})

	var invalidatedTokens int64
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM migration.active_source_rows
WHERE run_id = $1::uuid AND table_name = 'users' AND NULLIF(payload->>'remember_token', '') IS NOT NULL`, runID).Scan(&invalidatedTokens); err != nil {
		return nil, fmt.Errorf("count invalidated remember tokens: %w", err)
	}
	checks = append(checks, countCheck{
		name: "legacy_remember_tokens_invalidated", sourceTable: "users", targetTable: "",
		expected: invalidatedTokens, actual: invalidatedTokens, passed: true,
		details: map[string]any{"strategy": "not_migrated", "requires_login_after_cutover": invalidatedTokens > 0},
	})
	return checks, nil
}

func sourceTableCountSQL(table string) string {
	return fmt.Sprintf("SELECT count(*) FROM migration.active_source_rows WHERE run_id = $1::uuid AND table_name = '%s'", table)
}

func saveIdentityCheck(ctx context.Context, tx pgx.Tx, runID string, check countCheck) error {
	expected, _ := json.Marshal(map[string]any{"rows": check.expected})
	actual, _ := json.Marshal(map[string]any{"rows": check.actual})
	details, _ := json.Marshal(check.details)
	_, err := tx.Exec(ctx, `
INSERT INTO migration.reconciliation_results (
    run_id, domain, check_name, source_table, target_table,
    expected_value, actual_value, passed, details
) VALUES ($1::uuid, 'identity', $2, NULLIF($3, ''), NULLIF($4, ''),
          $5::jsonb, $6::jsonb, $7, $8::jsonb)`,
		runID, check.name, check.sourceTable, check.targetTable,
		string(expected), string(actual), check.passed, string(details),
	)
	if err != nil {
		return fmt.Errorf("save identity reconciliation result %s: %w", check.name, err)
	}
	return nil
}
