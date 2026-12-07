package accountadministration

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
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
	arguments := []any{query.Search, query.Status, query.Role, query.Verification, query.Access, query.Suspension}
	var total int
	if err := repository.pool.QueryRow(ctx, `SELECT count(*)::int FROM identity.accounts account
WHERE account.deleted_at IS NULL
  AND ($1='' OR account.display_name ILIKE '%'||$1||'%' OR COALESCE(account.email::text,'') ILIKE '%'||$1||'%' OR COALESCE(account.username::text,'') ILIKE '%'||$1||'%' OR COALESCE(account.mobile,'') ILIKE '%'||$1||'%')
  AND ($2='' OR account.status=$2)
  AND ($3='' OR EXISTS(SELECT 1 FROM identity.account_roles link JOIN identity.roles role ON role.id=link.role_id WHERE link.account_id=account.id AND role.code::text=$3))
  AND ($4='' OR ($4='verified' AND account.contact_verified) OR ($4='unverified' AND NOT account.contact_verified))
  AND ($5='' OR ($5='allowed' AND account.access_content) OR ($5='blocked' AND NOT account.access_content))
  AND ($6='' OR ($6='none' AND NOT account.banned) OR ($6='scheduled' AND account.banned AND account.banned_from IS NOT NULL AND account.banned_from>CURRENT_TIMESTAMP) OR ($6='active' AND account.banned AND (account.banned_from IS NULL OR account.banned_from<=CURRENT_TIMESTAMP) AND (account.banned_until IS NULL OR account.banned_until>CURRENT_TIMESTAMP)) OR ($6='expired' AND account.banned AND account.banned_until IS NOT NULL AND account.banned_until<=CURRENT_TIMESTAMP))`, arguments...).Scan(&total); err != nil {
		return Page{}, fmt.Errorf("count administrative accounts: %w", err)
	}
	rows, err := repository.pool.Query(ctx, accountSelect+`
WHERE account.deleted_at IS NULL
  AND ($1='' OR account.display_name ILIKE '%'||$1||'%' OR COALESCE(account.email::text,'') ILIKE '%'||$1||'%' OR COALESCE(account.username::text,'') ILIKE '%'||$1||'%' OR COALESCE(account.mobile,'') ILIKE '%'||$1||'%')
  AND ($2='' OR account.status=$2)
  AND ($3='' OR EXISTS(SELECT 1 FROM identity.account_roles requested_link JOIN identity.roles requested_role ON requested_role.id=requested_link.role_id WHERE requested_link.account_id=account.id AND requested_role.code::text=$3))
  AND ($4='' OR ($4='verified' AND account.contact_verified) OR ($4='unverified' AND NOT account.contact_verified))
  AND ($5='' OR ($5='allowed' AND account.access_content) OR ($5='blocked' AND NOT account.access_content))
  AND ($6='' OR ($6='none' AND NOT account.banned) OR ($6='scheduled' AND account.banned AND account.banned_from IS NOT NULL AND account.banned_from>CURRENT_TIMESTAMP) OR ($6='active' AND account.banned AND (account.banned_from IS NULL OR account.banned_from<=CURRENT_TIMESTAMP) AND (account.banned_until IS NULL OR account.banned_until>CURRENT_TIMESTAMP)) OR ($6='expired' AND account.banned AND account.banned_until IS NOT NULL AND account.banned_until<=CURRENT_TIMESTAMP))
ORDER BY account.created_at DESC,account.id DESC LIMIT $7 OFFSET $8`, append(arguments, query.PerPage, (query.Page-1)*query.PerPage)...)
	if err != nil {
		return Page{}, fmt.Errorf("list administrative accounts: %w", err)
	}
	defer rows.Close()
	items := make([]Account, 0, query.PerPage)
	for rows.Next() {
		item, scanErr := scanAccount(rows)
		if scanErr != nil {
			return Page{}, fmt.Errorf("scan administrative account: %w", scanErr)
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

func (repository *PostgresRepository) Export(ctx context.Context, query Query) ([]ExportAccount, error) {
	rows, err := repository.pool.Query(ctx, `SELECT account.id::text,account.legacy_id,account.display_name,
COALESCE(account.email::text,''),COALESCE(account.mobile,''),account.status,
COALESCE(ARRAY(SELECT role.code::text FROM identity.account_roles link JOIN identity.roles role ON role.id=link.role_id WHERE link.account_id=account.id ORDER BY link.is_primary DESC,role.code::text),ARRAY[]::text[]),
COALESCE((SELECT group_row.name FROM identity.account_group_members member_link JOIN identity.account_groups group_row ON group_row.id=member_link.group_id WHERE member_link.account_id=account.id LIMIT 1),''),
account.contact_verified,account.access_content,account.banned,account.created_at,account.updated_at
FROM identity.accounts account
WHERE account.deleted_at IS NULL
  AND ($1='' OR account.display_name ILIKE '%'||$1||'%' OR COALESCE(account.email::text,'') ILIKE '%'||$1||'%' OR COALESCE(account.username::text,'') ILIKE '%'||$1||'%' OR COALESCE(account.mobile,'') ILIKE '%'||$1||'%')
  AND ($2='' OR account.status=$2)
  AND ($3='' OR EXISTS(SELECT 1 FROM identity.account_roles requested_link JOIN identity.roles requested_role ON requested_role.id=requested_link.role_id WHERE requested_link.account_id=account.id AND requested_role.code::text=$3))
  AND ($4='' OR ($4='verified' AND account.contact_verified) OR ($4='unverified' AND NOT account.contact_verified))
  AND ($5='' OR ($5='allowed' AND account.access_content) OR ($5='blocked' AND NOT account.access_content))
  AND ($6='' OR ($6='none' AND NOT account.banned) OR ($6='scheduled' AND account.banned AND account.banned_from IS NOT NULL AND account.banned_from>CURRENT_TIMESTAMP) OR ($6='active' AND account.banned AND (account.banned_from IS NULL OR account.banned_from<=CURRENT_TIMESTAMP) AND (account.banned_until IS NULL OR account.banned_until>CURRENT_TIMESTAMP)) OR ($6='expired' AND account.banned AND account.banned_until IS NOT NULL AND account.banned_until<=CURRENT_TIMESTAMP))
ORDER BY account.created_at DESC,account.id DESC LIMIT 100001`, query.Search, query.Status, query.Role, query.Verification, query.Access, query.Suspension)
	if err != nil {
		return nil, fmt.Errorf("export administrative accounts: %w", err)
	}
	defer rows.Close()
	items := make([]ExportAccount, 0, 256)
	for rows.Next() {
		if len(items) >= 100000 {
			return nil, ErrExportTooLarge
		}
		var item ExportAccount
		if err := rows.Scan(&item.PublicID, &item.LegacyID, &item.DisplayName, &item.Email, &item.Mobile, &item.Status, &item.Roles, &item.GroupName, &item.ContactVerified, &item.AccessContent, &item.Banned, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func (repository *PostgresRepository) Find(ctx context.Context, identifier string) (Account, error) {
	item, err := scanAccount(repository.pool.QueryRow(ctx, accountSelect+` WHERE account.id=$1::uuid AND account.deleted_at IS NULL`, identifier))
	if errors.Is(err, pgx.ErrNoRows) {
		return Account{}, ErrNotFound
	}
	if err != nil {
		return Account{}, fmt.Errorf("find administrative account: %w", err)
	}
	return item, nil
}

func (repository *PostgresRepository) FindLegacy(ctx context.Context, legacyID int64) (Account, error) {
	item, err := scanAccount(repository.pool.QueryRow(ctx, accountSelect+` WHERE account.legacy_id=$1 AND account.deleted_at IS NULL`, legacyID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Account{}, ErrNotFound
	}
	if err != nil {
		return Account{}, fmt.Errorf("find legacy administrative account: %w", err)
	}
	return item, nil
}

func (repository *PostgresRepository) RoleOptions(ctx context.Context, locale string) ([]RoleOption, error) {
	if locale == "" {
		locale = "fr"
	}
	rows, err := repository.pool.Query(ctx, `SELECT role.id::text,role.code::text,
COALESCE((SELECT translation.caption FROM identity.role_translations translation WHERE translation.role_id=role.id ORDER BY (translation.locale=$1) DESC,(translation.locale='en') DESC,translation.locale LIMIT 1),role.code::text),
role.is_system,role.is_administrator FROM identity.roles role ORDER BY role.is_system DESC,role.is_administrator DESC,role.code`, locale)
	if err != nil {
		return nil, fmt.Errorf("list assignable account roles: %w", err)
	}
	defer rows.Close()
	items := make([]RoleOption, 0, 16)
	for rows.Next() {
		var item RoleOption
		if err := rows.Scan(&item.PublicID, &item.Code, &item.Caption, &item.IsSystem, &item.IsAdministrator); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (repository *PostgresRepository) GroupOptions(ctx context.Context) ([]GroupOption, error) {
	rows, err := repository.pool.Query(ctx, `SELECT id::text,name FROM identity.account_groups WHERE status='active' ORDER BY lower(name),id`)
	if err != nil {
		return nil, fmt.Errorf("list account provisioning groups: %w", err)
	}
	defer rows.Close()
	items := make([]GroupOption, 0, 16)
	for rows.Next() {
		var item GroupOption
		if err := rows.Scan(&item.PublicID, &item.Name); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (repository *PostgresRepository) Create(ctx context.Context, command CreateCommand) (MutationReceipt, error) {
	command.RoleIDs = canonicalRoleIDs(command.RoleIDs)
	hash, err := requestHash(struct {
		DisplayName         string   `json:"display_name"`
		Username            string   `json:"username,omitempty"`
		Email               string   `json:"email,omitempty"`
		Mobile              string   `json:"mobile,omitempty"`
		PasswordFingerprint string   `json:"password_fingerprint"`
		Status              string   `json:"status"`
		ContactVerified     bool     `json:"contact_verified"`
		AccessContent       bool     `json:"access_content"`
		RoleIDs             []string `json:"role_ids"`
		PrimaryRoleID       string   `json:"primary_role_id"`
		GroupID             string   `json:"group_id,omitempty"`
		Locale              string   `json:"locale"`
		Timezone            string   `json:"timezone"`
	}{command.DisplayName, command.Username, command.Email, command.Mobile, command.PasswordFingerprint, command.Status, command.ContactVerified, command.AccessContent, command.RoleIDs, command.PrimaryRoleID, command.GroupID, command.Locale, command.Timezone})
	if err != nil {
		return MutationReceipt{}, err
	}
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, storedResponse, err := reserveIdempotency(ctx, tx, "identity.account.create", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if reused {
		var receipt MutationReceipt
		if err := json.Unmarshal(storedResponse, &receipt); err != nil {
			return MutationReceipt{}, fmt.Errorf("decode account creation replay: %w", err)
		}
		receipt.Reused = true
		if err := tx.Commit(ctx); err != nil {
			return MutationReceipt{}, err
		}
		return receipt, nil
	}
	if len(command.RoleIDs) == 0 || len(command.RoleIDs) > 32 || command.PrimaryRoleID == "" || !containsRoleID(command.RoleIDs, command.PrimaryRoleID) {
		return MutationReceipt{}, ErrInvalidRoles
	}
	rows, err := tx.Query(ctx, `SELECT id::text,code::text FROM identity.roles WHERE id=ANY($1::uuid[]) ORDER BY id::text`, command.RoleIDs)
	if err != nil {
		return MutationReceipt{}, ErrInvalidRoles
	}
	validatedRoleIDs := make([]string, 0, len(command.RoleIDs))
	roleCodes := make([]string, 0, len(command.RoleIDs))
	for rows.Next() {
		var identifier, code string
		if err := rows.Scan(&identifier, &code); err != nil {
			rows.Close()
			return MutationReceipt{}, err
		}
		validatedRoleIDs = append(validatedRoleIDs, identifier)
		roleCodes = append(roleCodes, code)
	}
	rowsErr := rows.Err()
	rows.Close()
	if rowsErr != nil || len(validatedRoleIDs) != len(command.RoleIDs) {
		return MutationReceipt{}, ErrInvalidRoles
	}
	if command.GroupID != "" {
		var groupExists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM identity.account_groups WHERE id=$1::uuid AND status='active')`, command.GroupID).Scan(&groupExists); err != nil {
			return MutationReceipt{}, err
		}
		if !groupExists {
			return MutationReceipt{}, ErrInvalidGroup
		}
	}
	var accountID string
	err = tx.QueryRow(ctx, `INSERT INTO identity.accounts(display_name,status,username,email,mobile,contact_verified,access_content)
VALUES($1,$2,NULLIF($3,''),NULLIF($4,''),NULLIF($5,''),$6,$7) RETURNING id::text`, command.DisplayName, command.Status, command.Username, command.Email, command.Mobile, command.ContactVerified, command.AccessContent).Scan(&accountID)
	if err != nil {
		return MutationReceipt{}, accountCreationError(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO identity.account_credentials(account_id,password_hash,password_algorithm,auth_version,password_changed_at,updated_at)
VALUES($1::uuid,$2,'bcrypt',1,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, accountID, command.PasswordHash); err != nil {
		return MutationReceipt{}, fmt.Errorf("create administrative account credentials: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO identity.account_roles(account_id,role_id,is_primary)
SELECT $1::uuid,role.id,role.id=$3::uuid FROM identity.roles role WHERE role.id=ANY($2::uuid[])`, accountID, command.RoleIDs, command.PrimaryRoleID); err != nil {
		return MutationReceipt{}, fmt.Errorf("assign administrative account roles: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO identity.account_profiles(account_id) VALUES($1::uuid)`, accountID); err != nil {
		return MutationReceipt{}, fmt.Errorf("create administrative account profile: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO identity.account_preferences(account_id,locale,timezone) VALUES($1::uuid,NULLIF($2,''),NULLIF($3,''))`, accountID, command.Locale, command.Timezone); err != nil {
		return MutationReceipt{}, fmt.Errorf("create administrative account preferences: %w", err)
	}
	if command.GroupID != "" {
		if _, err := tx.Exec(ctx, `INSERT INTO identity.account_group_members(group_id,account_id) VALUES($1::uuid,$2::uuid)`, command.GroupID, accountID); err != nil {
			return MutationReceipt{}, fmt.Errorf("assign administrative account group: %w", err)
		}
	}
	changes, _ := json.Marshal(map[string]any{"created": true, "status": command.Status, "contact_verified": command.ContactVerified, "access_content": command.AccessContent, "role_codes": roleCodes, "group_public_id": command.GroupID})
	if err := recordAdministration(ctx, tx, command.ActorID, accountID, "identity.account.created", "AccountAdministrationCreated", changes); err != nil {
		return MutationReceipt{}, err
	}
	item, err := scanAccount(tx.QueryRow(ctx, accountSelect+` WHERE account.id=$1::uuid AND account.deleted_at IS NULL`, accountID))
	if err != nil {
		return MutationReceipt{}, fmt.Errorf("load created administrative account: %w", err)
	}
	receipt := MutationReceipt{Account: item}
	if err := completeIdempotency(ctx, tx, "identity.account.create", command.IdempotencyKey, receipt); err != nil {
		return MutationReceipt{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return MutationReceipt{}, accountCreationError(err)
	}
	return receipt, nil
}

func (repository *PostgresRepository) Update(ctx context.Context, command UpdateCommand) (MutationReceipt, error) {
	command.RoleIDs = canonicalRoleIDs(command.RoleIDs)
	hash, err := requestHash(struct {
		AccountID       string   `json:"account_id"`
		ExpectedVersion int64    `json:"expected_version"`
		Status          string   `json:"status"`
		ContactVerified bool     `json:"contact_verified"`
		AccessContent   bool     `json:"access_content"`
		ChangeRoles     bool     `json:"change_roles"`
		RoleIDs         []string `json:"role_ids,omitempty"`
		PrimaryRoleID   string   `json:"primary_role_id,omitempty"`
	}{command.AccountID, command.ExpectedVersion, command.Status, command.ContactVerified, command.AccessContent, command.ChangeRoles, command.RoleIDs, command.PrimaryRoleID})
	if err != nil {
		return MutationReceipt{}, err
	}
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, storedResponse, err := reserveIdempotency(ctx, tx, "identity.account.update", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if reused {
		var receipt MutationReceipt
		if err := json.Unmarshal(storedResponse, &receipt); err != nil {
			return MutationReceipt{}, fmt.Errorf("decode account update replay: %w", err)
		}
		receipt.Reused = true
		if err := tx.Commit(ctx); err != nil {
			return MutationReceipt{}, err
		}
		return receipt, nil
	}
	var version int64
	var status string
	var verified, access bool
	if err := tx.QueryRow(ctx, `SELECT administration_version,status,contact_verified,access_content FROM identity.accounts WHERE id=$1::uuid AND deleted_at IS NULL FOR UPDATE`, command.AccountID).Scan(&version, &status, &verified, &access); errors.Is(err, pgx.ErrNoRows) {
		return MutationReceipt{}, ErrNotFound
	} else if err != nil {
		return MutationReceipt{}, err
	}
	if version != command.ExpectedVersion {
		return MutationReceipt{}, ErrVersionConflict
	}
	if verified && !command.ContactVerified {
		return MutationReceipt{}, ErrInvalidTransition
	}
	locking := command.Status != "active" || !command.AccessContent
	if command.ActorID == command.AccountID && locking {
		return MutationReceipt{}, ErrSelfLockout
	}
	if locking {
		var administrator bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM identity.account_roles link JOIN identity.roles role ON role.id=link.role_id WHERE link.account_id=$1::uuid AND role.code='admin')`, command.AccountID).Scan(&administrator); err != nil {
			return MutationReceipt{}, err
		}
		if administrator {
			var alternatives int
			if err := tx.QueryRow(ctx, `SELECT count(DISTINCT account.id)::int FROM identity.accounts account JOIN identity.account_roles link ON link.account_id=account.id JOIN identity.roles role ON role.id=link.role_id WHERE role.code='admin' AND account.id<>$1::uuid AND account.deleted_at IS NULL AND account.status='active' AND account.access_content`, command.AccountID).Scan(&alternatives); err != nil {
				return MutationReceipt{}, err
			}
			if alternatives == 0 {
				return MutationReceipt{}, ErrLastAdministrator
			}
		}
	}
	rolesChanged := false
	roleCodes := []string{}
	if command.ChangeRoles {
		if len(command.RoleIDs) == 0 || len(command.RoleIDs) > 32 || command.PrimaryRoleID == "" || !containsRoleID(command.RoleIDs, command.PrimaryRoleID) {
			return MutationReceipt{}, ErrInvalidRoles
		}
		rows, roleErr := tx.Query(ctx, `SELECT id::text,code::text FROM identity.roles WHERE id=ANY($1::uuid[]) ORDER BY id::text`, command.RoleIDs)
		if roleErr != nil {
			return MutationReceipt{}, ErrInvalidRoles
		}
		validatedIDs := make([]string, 0, len(command.RoleIDs))
		for rows.Next() {
			var identifier, code string
			if roleErr = rows.Scan(&identifier, &code); roleErr != nil {
				rows.Close()
				return MutationReceipt{}, roleErr
			}
			validatedIDs = append(validatedIDs, identifier)
			roleCodes = append(roleCodes, code)
		}
		roleErr = rows.Err()
		rows.Close()
		if roleErr != nil || len(validatedIDs) != len(command.RoleIDs) {
			return MutationReceipt{}, ErrInvalidRoles
		}
		sort.Strings(validatedIDs)
		currentIDs := make([]string, 0, 8)
		if roleErr := tx.QueryRow(ctx, `SELECT COALESCE(array_agg(role_id::text ORDER BY role_id::text),ARRAY[]::text[]) FROM identity.account_roles WHERE account_id=$1::uuid`, command.AccountID).Scan(&currentIDs); roleErr != nil {
			return MutationReceipt{}, roleErr
		}
		rolesChanged = !sameRoleIDs(currentIDs, validatedIDs)
		var currentlySystemAdmin, futureSystemAdmin bool
		if roleErr := tx.QueryRow(ctx, `SELECT
EXISTS(SELECT 1 FROM identity.account_roles link JOIN identity.roles role ON role.id=link.role_id WHERE link.account_id=$1::uuid AND role.code='admin'),
EXISTS(SELECT 1 FROM identity.roles role WHERE role.id=ANY($2::uuid[]) AND role.code='admin')`, command.AccountID, command.RoleIDs).Scan(&currentlySystemAdmin, &futureSystemAdmin); roleErr != nil {
			return MutationReceipt{}, roleErr
		}
		if currentlySystemAdmin && !futureSystemAdmin {
			var alternatives int
			if roleErr := tx.QueryRow(ctx, `SELECT count(DISTINCT account.id)::int FROM identity.accounts account JOIN identity.account_roles link ON link.account_id=account.id JOIN identity.roles role ON role.id=link.role_id WHERE role.code='admin' AND account.id<>$1::uuid AND account.deleted_at IS NULL AND account.status='active' AND account.access_content`, command.AccountID).Scan(&alternatives); roleErr != nil {
				return MutationReceipt{}, roleErr
			}
			if alternatives == 0 {
				return MutationReceipt{}, ErrLastAdministrator
			}
		}
		if command.ActorID == command.AccountID {
			var keepsPermission bool
			if roleErr := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM identity.role_permissions grant_row JOIN identity.permissions permission ON permission.id=grant_row.permission_id WHERE grant_row.role_id=ANY($1::uuid[]) AND grant_row.allowed AND permission.code='admin_users_edit')`, command.RoleIDs).Scan(&keepsPermission); roleErr != nil {
				return MutationReceipt{}, roleErr
			}
			if !keepsPermission {
				return MutationReceipt{}, ErrSelfLockout
			}
		}
	}
	newVersion := version + 1
	if _, err := tx.Exec(ctx, `UPDATE identity.accounts SET status=$2,contact_verified=$3,access_content=$4,administration_version=$5,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, command.AccountID, command.Status, command.ContactVerified, command.AccessContent, newVersion); err != nil {
		return MutationReceipt{}, err
	}
	if command.ChangeRoles {
		if _, err := tx.Exec(ctx, `DELETE FROM identity.account_roles WHERE account_id=$1::uuid`, command.AccountID); err != nil {
			return MutationReceipt{}, err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO identity.account_roles(account_id,role_id,is_primary) SELECT $1::uuid,role.id,role.id=$3::uuid FROM identity.roles role WHERE role.id=ANY($2::uuid[])`, command.AccountID, command.RoleIDs, command.PrimaryRoleID); err != nil {
			return MutationReceipt{}, err
		}
	}
	invalidateAuthentication := (status == "active" && command.Status != "active") || (access && !command.AccessContent) || rolesChanged
	if invalidateAuthentication {
		if _, err := tx.Exec(ctx, `UPDATE identity.account_credentials SET auth_version=auth_version+1,updated_at=CURRENT_TIMESTAMP WHERE account_id=$1::uuid`, command.AccountID); err != nil {
			return MutationReceipt{}, err
		}
	}
	changes := map[string]any{"status": map[string]string{"from": status, "to": command.Status}, "contact_verified": map[string]bool{"from": verified, "to": command.ContactVerified}, "access_content": map[string]bool{"from": access, "to": command.AccessContent}, "version": newVersion}
	if command.ChangeRoles {
		changes["roles"] = map[string]any{"codes": roleCodes, "primary_role_id": command.PrimaryRoleID, "sessions_invalidated": rolesChanged}
	}
	encodedChanges, _ := json.Marshal(changes)
	if err := recordAdministration(ctx, tx, command.ActorID, command.AccountID, "identity.account.updated", "AccountAdministrationUpdated", encodedChanges); err != nil {
		return MutationReceipt{}, err
	}
	item, err := scanAccount(tx.QueryRow(ctx, accountSelect+` WHERE account.id=$1::uuid AND account.deleted_at IS NULL`, command.AccountID))
	if err != nil {
		return MutationReceipt{}, fmt.Errorf("load updated administrative account: %w", err)
	}
	receipt := MutationReceipt{Account: item}
	if err := completeIdempotency(ctx, tx, "identity.account.update", command.IdempotencyKey, receipt); err != nil {
		return MutationReceipt{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return MutationReceipt{}, err
	}
	return receipt, nil
}

func (repository *PostgresRepository) UpdateIdentity(ctx context.Context, command UpdateIdentityCommand) (MutationReceipt, error) {
	hash, err := requestHash(struct {
		AccountID       string `json:"account_id"`
		ExpectedVersion int64  `json:"expected_version"`
		DisplayName     string `json:"display_name"`
		Username        string `json:"username,omitempty"`
		Email           string `json:"email,omitempty"`
		Mobile          string `json:"mobile,omitempty"`
		Locale          string `json:"locale"`
		Timezone        string `json:"timezone"`
		Currency        string `json:"currency,omitempty"`
		GroupID         string `json:"group_id,omitempty"`
	}{command.AccountID, command.ExpectedVersion, command.DisplayName, command.Username, command.Email, command.Mobile, command.Locale, command.Timezone, command.Currency, command.GroupID})
	if err != nil {
		return MutationReceipt{}, err
	}
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, storedResponse, err := reserveIdempotency(ctx, tx, "identity.account.profile.update", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if reused {
		var receipt MutationReceipt
		if err := json.Unmarshal(storedResponse, &receipt); err != nil {
			return MutationReceipt{}, fmt.Errorf("decode account identity update replay: %w", err)
		}
		receipt.Reused = true
		if err := tx.Commit(ctx); err != nil {
			return MutationReceipt{}, err
		}
		return receipt, nil
	}
	var version int64
	var currentDisplayName, currentUsername, currentEmail, currentMobile, currentGroupID string
	if err := tx.QueryRow(ctx, `SELECT account.administration_version,account.display_name,COALESCE(account.username::text,''),COALESCE(account.email::text,''),COALESCE(account.mobile,''),COALESCE((SELECT member.group_id::text FROM identity.account_group_members member WHERE member.account_id=account.id LIMIT 1),'') FROM identity.accounts account WHERE account.id=$1::uuid AND account.deleted_at IS NULL FOR UPDATE`, command.AccountID).Scan(&version, &currentDisplayName, &currentUsername, &currentEmail, &currentMobile, &currentGroupID); errors.Is(err, pgx.ErrNoRows) {
		return MutationReceipt{}, ErrNotFound
	} else if err != nil {
		return MutationReceipt{}, err
	}
	if version != command.ExpectedVersion {
		return MutationReceipt{}, ErrVersionConflict
	}
	if command.GroupID != "" {
		var groupExists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM identity.account_groups WHERE id=$1::uuid AND status='active')`, command.GroupID).Scan(&groupExists); err != nil {
			return MutationReceipt{}, err
		}
		if !groupExists {
			return MutationReceipt{}, ErrInvalidGroup
		}
	}
	contactChanged := currentEmail != command.Email || currentMobile != command.Mobile
	identityChanged := currentUsername != command.Username || contactChanged
	newVersion := version + 1
	_, err = tx.Exec(ctx, `UPDATE identity.accounts SET display_name=$2,username=NULLIF($3,''),email=NULLIF($4,''),mobile=NULLIF($5,''),contact_verified=CASE WHEN COALESCE(email::text,'')<>$4 OR COALESCE(mobile,'')<>$5 THEN false ELSE contact_verified END,administration_version=$6,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, command.AccountID, command.DisplayName, command.Username, command.Email, command.Mobile, newVersion)
	if err != nil {
		if isAccountContactConflict(err) {
			return MutationReceipt{}, ErrContactConflict
		}
		return MutationReceipt{}, fmt.Errorf("update administrative account identity: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO identity.account_preferences(account_id,locale,timezone,currency) VALUES($1::uuid,NULLIF($2,''),NULLIF($3,''),NULLIF($4,'')) ON CONFLICT(account_id) DO UPDATE SET locale=EXCLUDED.locale,timezone=EXCLUDED.timezone,currency=EXCLUDED.currency,updated_at=CURRENT_TIMESTAMP`, command.AccountID, command.Locale, command.Timezone, command.Currency); err != nil {
		return MutationReceipt{}, err
	}
	groupChanged := currentGroupID != command.GroupID
	if groupChanged {
		if _, err := tx.Exec(ctx, `DELETE FROM identity.account_group_members WHERE account_id=$1::uuid`, command.AccountID); err != nil {
			return MutationReceipt{}, err
		}
		if command.GroupID != "" {
			if _, err := tx.Exec(ctx, `INSERT INTO identity.account_group_members(group_id,account_id) VALUES($1::uuid,$2::uuid)`, command.GroupID, command.AccountID); err != nil {
				return MutationReceipt{}, err
			}
		}
	}
	if identityChanged {
		if _, err := tx.Exec(ctx, `UPDATE identity.account_credentials SET auth_version=auth_version+1,updated_at=CURRENT_TIMESTAMP WHERE account_id=$1::uuid`, command.AccountID); err != nil {
			return MutationReceipt{}, err
		}
	}
	changes, _ := json.Marshal(map[string]any{
		"display_name_changed": currentDisplayName != command.DisplayName,
		"identity_changed":     identityChanged,
		"preferences_changed":  true,
		"group_changed":        groupChanged,
		"sessions_invalidated": identityChanged,
		"version":              newVersion,
	})
	if err := recordAdministration(ctx, tx, command.ActorID, command.AccountID, "identity.account.profile.updated", "AccountAdministrationProfileUpdated", changes); err != nil {
		return MutationReceipt{}, err
	}
	item, err := scanAccount(tx.QueryRow(ctx, accountSelect+` WHERE account.id=$1::uuid AND account.deleted_at IS NULL`, command.AccountID))
	if err != nil {
		return MutationReceipt{}, fmt.Errorf("load updated administrative account identity: %w", err)
	}
	receipt := MutationReceipt{Account: item}
	if err := completeIdempotency(ctx, tx, "identity.account.profile.update", command.IdempotencyKey, receipt); err != nil {
		return MutationReceipt{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return MutationReceipt{}, err
	}
	return receipt, nil
}

func (repository *PostgresRepository) UpdateSuspension(ctx context.Context, command UpdateSuspensionCommand) (MutationReceipt, error) {
	startsAt, endsAt := "", ""
	if command.BannedFrom != nil {
		startsAt = command.BannedFrom.UTC().Format(time.RFC3339)
	}
	if command.BannedUntil != nil {
		endsAt = command.BannedUntil.UTC().Format(time.RFC3339)
	}
	hash, err := requestHash(struct {
		AccountID       string `json:"account_id"`
		ExpectedVersion int64  `json:"expected_version"`
		Banned          bool   `json:"banned"`
		BannedFrom      string `json:"banned_from,omitempty"`
		BannedUntil     string `json:"banned_until,omitempty"`
	}{command.AccountID, command.ExpectedVersion, command.Banned, startsAt, endsAt})
	if err != nil {
		return MutationReceipt{}, err
	}
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, storedResponse, err := reserveIdempotency(ctx, tx, "identity.account.suspension.update", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if reused {
		var receipt MutationReceipt
		if err := json.Unmarshal(storedResponse, &receipt); err != nil {
			return MutationReceipt{}, fmt.Errorf("decode account suspension replay: %w", err)
		}
		receipt.Reused = true
		if err := tx.Commit(ctx); err != nil {
			return MutationReceipt{}, err
		}
		return receipt, nil
	}
	var version int64
	var currentBanned bool
	var currentFrom, currentUntil *time.Time
	if err := tx.QueryRow(ctx, `SELECT administration_version,banned,banned_from,banned_until FROM identity.accounts WHERE id=$1::uuid AND deleted_at IS NULL FOR UPDATE`, command.AccountID).Scan(&version, &currentBanned, &currentFrom, &currentUntil); errors.Is(err, pgx.ErrNoRows) {
		return MutationReceipt{}, ErrNotFound
	} else if err != nil {
		return MutationReceipt{}, err
	}
	if version != command.ExpectedVersion {
		return MutationReceipt{}, ErrVersionConflict
	}
	if command.Banned && command.ActorID == command.AccountID {
		return MutationReceipt{}, ErrSelfLockout
	}
	if command.Banned {
		var administrator bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM identity.account_roles link JOIN identity.roles role ON role.id=link.role_id WHERE link.account_id=$1::uuid AND role.code='admin')`, command.AccountID).Scan(&administrator); err != nil {
			return MutationReceipt{}, err
		}
		if administrator {
			var alternatives int
			if err := tx.QueryRow(ctx, `SELECT count(DISTINCT account.id)::int FROM identity.accounts account JOIN identity.account_roles link ON link.account_id=account.id JOIN identity.roles role ON role.id=link.role_id WHERE role.code='admin' AND account.id<>$1::uuid AND account.deleted_at IS NULL AND account.status='active' AND account.access_content AND (NOT account.banned OR account.banned_from>CURRENT_TIMESTAMP OR account.banned_until IS NOT NULL AND account.banned_until<=CURRENT_TIMESTAMP)`, command.AccountID).Scan(&alternatives); err != nil {
				return MutationReceipt{}, err
			}
			if alternatives == 0 {
				return MutationReceipt{}, ErrLastAdministrator
			}
		}
	}
	changed := currentBanned != command.Banned || !sameOptionalTime(currentFrom, command.BannedFrom) || !sameOptionalTime(currentUntil, command.BannedUntil)
	newVersion := version + 1
	if _, err := tx.Exec(ctx, `UPDATE identity.accounts SET banned=$2,banned_from=$3,banned_until=$4,administration_version=$5,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, command.AccountID, command.Banned, command.BannedFrom, command.BannedUntil, newVersion); err != nil {
		return MutationReceipt{}, fmt.Errorf("update administrative account suspension: %w", err)
	}
	var revokedSessions int64
	if changed {
		result, revokeErr := tx.Exec(ctx, `UPDATE identity.sessions SET revoked_at=CURRENT_TIMESTAMP WHERE account_id=$1::uuid AND revoked_at IS NULL AND expires_at>CURRENT_TIMESTAMP`, command.AccountID)
		if revokeErr != nil {
			return MutationReceipt{}, revokeErr
		}
		revokedSessions = result.RowsAffected()
		if _, err := tx.Exec(ctx, `UPDATE identity.account_credentials SET auth_version=auth_version+1,updated_at=CURRENT_TIMESTAMP WHERE account_id=$1::uuid`, command.AccountID); err != nil {
			return MutationReceipt{}, err
		}
	}
	changes, _ := json.Marshal(map[string]any{
		"banned":               map[string]bool{"from": currentBanned, "to": command.Banned},
		"starts_at":            startsAt,
		"ends_at":              endsAt,
		"sessions_invalidated": changed,
		"revoked_sessions":     revokedSessions,
		"version":              newVersion,
	})
	if err := recordAdministration(ctx, tx, command.ActorID, command.AccountID, "identity.account.suspension.updated", "AccountAdministrationSuspensionUpdated", changes); err != nil {
		return MutationReceipt{}, err
	}
	item, err := scanAccount(tx.QueryRow(ctx, accountSelect+` WHERE account.id=$1::uuid AND account.deleted_at IS NULL`, command.AccountID))
	if err != nil {
		return MutationReceipt{}, fmt.Errorf("load updated administrative account suspension: %w", err)
	}
	receipt := MutationReceipt{Account: item}
	if err := completeIdempotency(ctx, tx, "identity.account.suspension.update", command.IdempotencyKey, receipt); err != nil {
		return MutationReceipt{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return MutationReceipt{}, err
	}
	return receipt, nil
}

func (repository *PostgresRepository) RevokeSessions(ctx context.Context, command RevokeSessionsCommand) (RevokeSessionsReceipt, error) {
	if command.ActorID == command.AccountID {
		return RevokeSessionsReceipt{}, ErrSelfLockout
	}
	hash, _ := requestHash(struct {
		AccountID string `json:"account_id"`
	}{command.AccountID})
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return RevokeSessionsReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, storedResponse, err := reserveIdempotency(ctx, tx, "identity.account.sessions.revoke", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return RevokeSessionsReceipt{}, err
	}
	if reused {
		var receipt RevokeSessionsReceipt
		if err := json.Unmarshal(storedResponse, &receipt); err != nil {
			return RevokeSessionsReceipt{}, fmt.Errorf("decode session revocation replay: %w", err)
		}
		receipt.Reused = true
		if err := tx.Commit(ctx); err != nil {
			return RevokeSessionsReceipt{}, err
		}
		return receipt, nil
	}
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM identity.accounts WHERE id=$1::uuid AND deleted_at IS NULL)`, command.AccountID).Scan(&exists); err != nil {
		return RevokeSessionsReceipt{}, err
	}
	if !exists {
		return RevokeSessionsReceipt{}, ErrNotFound
	}
	result, err := tx.Exec(ctx, `UPDATE identity.sessions SET revoked_at=CURRENT_TIMESTAMP WHERE account_id=$1::uuid AND revoked_at IS NULL AND expires_at>CURRENT_TIMESTAMP`, command.AccountID)
	if err != nil {
		return RevokeSessionsReceipt{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE identity.account_credentials SET auth_version=auth_version+1,updated_at=CURRENT_TIMESTAMP WHERE account_id=$1::uuid`, command.AccountID); err != nil {
		return RevokeSessionsReceipt{}, err
	}
	count := result.RowsAffected()
	changes, _ := json.Marshal(map[string]any{"revoked_sessions": count})
	if err := recordAdministration(ctx, tx, command.ActorID, command.AccountID, "identity.account.sessions_revoked", "AccountSessionsRevoked", changes); err != nil {
		return RevokeSessionsReceipt{}, err
	}
	receipt := RevokeSessionsReceipt{AccountID: command.AccountID, RevokedSessions: count}
	if err := completeIdempotency(ctx, tx, "identity.account.sessions.revoke", command.IdempotencyKey, receipt); err != nil {
		return RevokeSessionsReceipt{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return RevokeSessionsReceipt{}, err
	}
	return receipt, nil
}

const accountSelect = `SELECT account.id::text,account.legacy_id,account.display_name,COALESCE(account.username::text,''),COALESCE(account.email::text,''),COALESCE(account.mobile,''),COALESCE(profile.avatar_path,''),COALESCE(profile.headline,''),account.status,
COALESCE(ARRAY(SELECT role.code::text FROM identity.account_roles link JOIN identity.roles role ON role.id=link.role_id WHERE link.account_id=account.id ORDER BY link.is_primary DESC,role.code::text),ARRAY[]::text[]),
COALESCE(ARRAY(SELECT role.id::text FROM identity.account_roles link JOIN identity.roles role ON role.id=link.role_id WHERE link.account_id=account.id ORDER BY link.is_primary DESC,role.code::text),ARRAY[]::text[]),
COALESCE((SELECT link.role_id::text FROM identity.account_roles link WHERE link.account_id=account.id AND link.is_primary ORDER BY link.assigned_at LIMIT 1),''),
account.contact_verified,account.access_content,account.banned,account.banned_from,account.banned_until,account.login_count,account.administration_version,
COALESCE(preference.locale,''),COALESCE(preference.timezone,''),COALESCE(preference.currency,''),
COALESCE((SELECT member.group_id::text FROM identity.account_group_members member WHERE member.account_id=account.id LIMIT 1),''),
COALESCE((SELECT group_row.name FROM identity.account_group_members member JOIN identity.account_groups group_row ON group_row.id=member.group_id WHERE member.account_id=account.id LIMIT 1),''),
(SELECT count(*)::int FROM identity.sessions session WHERE session.account_id=account.id AND session.revoked_at IS NULL AND session.expires_at>CURRENT_TIMESTAMP),
account.created_at,account.updated_at,(SELECT max(session.last_seen_at) FROM identity.sessions session WHERE session.account_id=account.id)` +
	` FROM identity.accounts account LEFT JOIN identity.account_profiles profile ON profile.account_id=account.id LEFT JOIN identity.account_preferences preference ON preference.account_id=account.id`

type rowScanner interface{ Scan(...any) error }

func scanAccount(row rowScanner) (Account, error) {
	var item Account
	err := row.Scan(&item.PublicID, &item.LegacyID, &item.DisplayName, &item.Username, &item.Email, &item.Mobile, &item.AvatarPath, &item.Headline, &item.Status, &item.Roles, &item.RoleIDs, &item.PrimaryRoleID, &item.ContactVerified, &item.AccessContent, &item.Banned, &item.BannedFrom, &item.BannedUntil, &item.LoginCount, &item.AdministrationVersion, &item.Locale, &item.Timezone, &item.Currency, &item.GroupID, &item.GroupName, &item.ActiveSessions, &item.CreatedAt, &item.UpdatedAt, &item.LastSeenAt)
	return item, err
}

func sameOptionalTime(left, right *time.Time) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return left.UTC().Equal(right.UTC())
}

func canonicalRoleIDs(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func containsRoleID(values []string, expected string) bool {
	for _, value := range values {
		if value == expected {
			return true
		}
	}
	return false
}

func sameRoleIDs(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func requestHash(value any) (string, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(encoded)
	return hex.EncodeToString(digest[:]), nil
}

func accountCreationError(err error) error {
	var postgresError *pgconn.PgError
	if errors.As(err, &postgresError) && isAccountContactConstraint(postgresError.ConstraintName) {
		return ErrContactConflict
	}
	return fmt.Errorf("create administrative account: %w", err)
}

func isAccountContactConflict(err error) bool {
	var postgresError *pgconn.PgError
	return errors.As(err, &postgresError) && isAccountContactConstraint(postgresError.ConstraintName)
}

func isAccountContactConstraint(name string) bool {
	switch name {
	case "accounts_email_unique_idx", "accounts_mobile_unique_idx", "accounts_username_unique_idx":
		return true
	default:
		return false
	}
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

func recordAdministration(ctx context.Context, tx pgx.Tx, actorID, accountID, action, eventType string, changes []byte) error {
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes,context) VALUES($1::uuid,$2,'account',$3,$4::jsonb,'{"contains_private_data":false}'::jsonb)`, actorID, action, accountID, changes); err != nil {
		return fmt.Errorf("record account administration audit: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata) VALUES('account',$1,$2,jsonb_build_object('account_public_id',$1::text),'{"contains_private_data":false}'::jsonb)`, accountID, eventType); err != nil {
		return fmt.Errorf("record account administration event: %w", err)
	}
	return nil
}
