package roleadministration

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
	query = normalizeQuery(query)
	var total int
	if err := repository.pool.QueryRow(ctx, `SELECT count(*)::int FROM identity.roles role
WHERE $1='' OR role.code::text ILIKE '%'||$1||'%' OR EXISTS(SELECT 1 FROM identity.role_translations translation WHERE translation.role_id=role.id AND translation.caption ILIKE '%'||$1||'%')`, query.Search).Scan(&total); err != nil {
		return Page{}, fmt.Errorf("count administrative roles: %w", err)
	}
	rows, err := repository.pool.Query(ctx, roleSelect+` WHERE $2='' OR role.code::text ILIKE '%'||$2||'%' OR EXISTS(SELECT 1 FROM identity.role_translations searched WHERE searched.role_id=role.id AND searched.caption ILIKE '%'||$2||'%') ORDER BY role.is_system DESC,role.created_at,role.code LIMIT $3 OFFSET $4`, query.Locale, query.Search, query.PerPage, (query.Page-1)*query.PerPage)
	if err != nil {
		return Page{}, fmt.Errorf("list administrative roles: %w", err)
	}
	defer rows.Close()
	items := make([]Role, 0, query.PerPage)
	for rows.Next() {
		item, scanErr := scanRole(rows)
		if scanErr != nil {
			return Page{}, fmt.Errorf("scan administrative role: %w", scanErr)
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

func (repository *PostgresRepository) Find(ctx context.Context, identifier, locale string) (Role, error) {
	item, err := findRole(ctx, repository.pool, identifier, locale)
	if errors.Is(err, pgx.ErrNoRows) {
		return Role{}, ErrNotFound
	}
	if err != nil {
		return Role{}, fmt.Errorf("find administrative role: %w", err)
	}
	return item, nil
}

func (repository *PostgresRepository) Permissions(ctx context.Context, audience string) ([]Permission, error) {
	rows, err := repository.pool.Query(ctx, `SELECT permission.id::text,COALESCE(permission.parent_id::text,''),permission.code::text,permission.caption,permission.audience FROM identity.permissions permission WHERE $1='' OR permission.audience=$1 ORDER BY permission.audience,permission.parent_id NULLS FIRST,permission.caption,permission.code`, audience)
	if err != nil {
		return nil, fmt.Errorf("list administrative permission catalog: %w", err)
	}
	defer rows.Close()
	items := make([]Permission, 0, 700)
	for rows.Next() {
		var item Permission
		if err := rows.Scan(&item.PublicID, &item.ParentID, &item.Code, &item.Caption, &item.Audience); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (repository *PostgresRepository) Create(ctx context.Context, command CreateCommand) (MutationReceipt, error) {
	command.PermissionIDs = canonicalIDs(command.PermissionIDs)
	hash, err := requestHash(struct {
		Code            string   `json:"code"`
		Caption         string   `json:"caption"`
		Locale          string   `json:"locale"`
		IsAdministrator bool     `json:"is_administrator"`
		PermissionIDs   []string `json:"permission_ids"`
	}{command.Code, command.Caption, command.Locale, command.IsAdministrator, command.PermissionIDs})
	if err != nil {
		return MutationReceipt{}, err
	}
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserveIdempotency(ctx, tx, "identity.role.create", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if reused {
		return commitMutationReplay(ctx, tx, stored)
	}
	if err := validatePermissions(ctx, tx, command.PermissionIDs); err != nil {
		return MutationReceipt{}, err
	}
	var identifier string
	err = tx.QueryRow(ctx, `INSERT INTO identity.roles(code,is_administrator) VALUES($1,$2) RETURNING id::text`, command.Code, command.IsAdministrator).Scan(&identifier)
	if duplicate(err) {
		return MutationReceipt{}, ErrDuplicateCode
	}
	if err != nil {
		return MutationReceipt{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO identity.role_translations(role_id,locale,caption) VALUES($1::uuid,$2,$3)`, identifier, command.Locale, command.Caption); err != nil {
		return MutationReceipt{}, err
	}
	if err := replacePermissions(ctx, tx, identifier, command.PermissionIDs); err != nil {
		return MutationReceipt{}, err
	}
	if err := recordAdministration(ctx, tx, command.ActorID, identifier, "identity.role.created", "RoleCreated", command.Code, len(command.PermissionIDs)); err != nil {
		return MutationReceipt{}, err
	}
	item, err := findRole(ctx, tx, identifier, command.Locale)
	if err != nil {
		return MutationReceipt{}, err
	}
	receipt := MutationReceipt{Role: item}
	if err := completeIdempotency(ctx, tx, "identity.role.create", command.IdempotencyKey, receipt); err != nil {
		return MutationReceipt{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return MutationReceipt{}, err
	}
	return receipt, nil
}

func (repository *PostgresRepository) Update(ctx context.Context, command UpdateCommand) (MutationReceipt, error) {
	command.PermissionIDs = canonicalIDs(command.PermissionIDs)
	hash, err := requestHash(struct {
		RoleID          string   `json:"role_id"`
		ExpectedVersion int64    `json:"expected_version"`
		Caption         string   `json:"caption"`
		Locale          string   `json:"locale"`
		IsAdministrator bool     `json:"is_administrator"`
		PermissionIDs   []string `json:"permission_ids"`
	}{command.RoleID, command.ExpectedVersion, command.Caption, command.Locale, command.IsAdministrator, command.PermissionIDs})
	if err != nil {
		return MutationReceipt{}, err
	}
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserveIdempotency(ctx, tx, "identity.role.update", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if reused {
		return commitMutationReplay(ctx, tx, stored)
	}
	var version int64
	var code string
	var system bool
	if err := tx.QueryRow(ctx, `SELECT administration_version,code::text,is_system FROM identity.roles WHERE id=$1::uuid FOR UPDATE`, command.RoleID).Scan(&version, &code, &system); errors.Is(err, pgx.ErrNoRows) {
		return MutationReceipt{}, ErrNotFound
	} else if err != nil {
		return MutationReceipt{}, err
	}
	if version != command.ExpectedVersion {
		return MutationReceipt{}, ErrVersionConflict
	}
	if system {
		return MutationReceipt{}, ErrProtectedRole
	}
	if err := validatePermissions(ctx, tx, command.PermissionIDs); err != nil {
		return MutationReceipt{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE identity.roles SET is_administrator=$2,administration_version=administration_version+1,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, command.RoleID, command.IsAdministrator); err != nil {
		return MutationReceipt{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO identity.role_translations(role_id,locale,caption) VALUES($1::uuid,$2,$3) ON CONFLICT(role_id,locale) DO UPDATE SET caption=EXCLUDED.caption`, command.RoleID, command.Locale, command.Caption); err != nil {
		return MutationReceipt{}, err
	}
	if err := replacePermissions(ctx, tx, command.RoleID, command.PermissionIDs); err != nil {
		return MutationReceipt{}, err
	}
	if err := recordAdministration(ctx, tx, command.ActorID, command.RoleID, "identity.role.updated", "RoleUpdated", code, len(command.PermissionIDs)); err != nil {
		return MutationReceipt{}, err
	}
	item, err := findRole(ctx, tx, command.RoleID, command.Locale)
	if err != nil {
		return MutationReceipt{}, err
	}
	receipt := MutationReceipt{Role: item}
	if err := completeIdempotency(ctx, tx, "identity.role.update", command.IdempotencyKey, receipt); err != nil {
		return MutationReceipt{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return MutationReceipt{}, err
	}
	return receipt, nil
}

func (repository *PostgresRepository) Delete(ctx context.Context, command DeleteCommand) (DeleteReceipt, error) {
	hash, _ := requestHash(struct {
		RoleID          string `json:"role_id"`
		ExpectedVersion int64  `json:"expected_version"`
	}{command.RoleID, command.ExpectedVersion})
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return DeleteReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserveIdempotency(ctx, tx, "identity.role.delete", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return DeleteReceipt{}, err
	}
	if reused {
		var receipt DeleteReceipt
		if err := json.Unmarshal(stored, &receipt); err != nil {
			return DeleteReceipt{}, err
		}
		receipt.Reused = true
		if err := tx.Commit(ctx); err != nil {
			return DeleteReceipt{}, err
		}
		return receipt, nil
	}
	var version int64
	var code string
	var system bool
	var accounts int
	if err := tx.QueryRow(ctx, `SELECT role.administration_version,role.code::text,role.is_system,(SELECT count(*)::int FROM identity.account_roles link WHERE link.role_id=role.id) FROM identity.roles role WHERE role.id=$1::uuid FOR UPDATE`, command.RoleID).Scan(&version, &code, &system, &accounts); errors.Is(err, pgx.ErrNoRows) {
		return DeleteReceipt{}, ErrNotFound
	} else if err != nil {
		return DeleteReceipt{}, err
	}
	if version != command.ExpectedVersion {
		return DeleteReceipt{}, ErrVersionConflict
	}
	if system {
		return DeleteReceipt{}, ErrProtectedRole
	}
	if accounts > 0 {
		return DeleteReceipt{}, ErrRoleInUse
	}
	if err := recordAdministration(ctx, tx, command.ActorID, command.RoleID, "identity.role.deleted", "RoleDeleted", code, 0); err != nil {
		return DeleteReceipt{}, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM identity.roles WHERE id=$1::uuid`, command.RoleID); err != nil {
		return DeleteReceipt{}, err
	}
	receipt := DeleteReceipt{RoleID: command.RoleID, Code: code}
	if err := completeIdempotency(ctx, tx, "identity.role.delete", command.IdempotencyKey, receipt); err != nil {
		return DeleteReceipt{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return DeleteReceipt{}, err
	}
	return receipt, nil
}

const roleSelect = `SELECT role.id::text,role.code::text,COALESCE((SELECT translation.caption FROM identity.role_translations translation WHERE translation.role_id=role.id ORDER BY (translation.locale=$1) DESC,(translation.locale='en') DESC,translation.locale LIMIT 1),role.code::text),role.is_administrator,role.is_system,role.administration_version,(SELECT count(*)::int FROM identity.account_roles link WHERE link.role_id=role.id),(SELECT count(*)::int FROM identity.role_permissions grant_row WHERE grant_row.role_id=role.id AND grant_row.allowed),COALESCE(ARRAY(SELECT permission.id::text FROM identity.role_permissions grant_row JOIN identity.permissions permission ON permission.id=grant_row.permission_id WHERE grant_row.role_id=role.id AND grant_row.allowed ORDER BY permission.code),ARRAY[]::text[]),COALESCE(ARRAY(SELECT permission.code::text FROM identity.role_permissions grant_row JOIN identity.permissions permission ON permission.id=grant_row.permission_id WHERE grant_row.role_id=role.id AND grant_row.allowed ORDER BY permission.code),ARRAY[]::text[]),role.created_at,role.updated_at FROM identity.roles role`

type rowScanner interface{ Scan(...any) error }
type queryRower interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func findRole(ctx context.Context, source queryRower, identifier, locale string) (Role, error) {
	return scanRole(source.QueryRow(ctx, roleSelect+` WHERE role.id=$2::uuid`, locale, identifier))
}

func scanRole(row rowScanner) (Role, error) {
	var item Role
	err := row.Scan(&item.PublicID, &item.Code, &item.Caption, &item.IsAdministrator, &item.IsSystem, &item.Version, &item.AccountCount, &item.PermissionCount, &item.PermissionIDs, &item.PermissionCodes, &item.CreatedAt, &item.UpdatedAt)
	return item, err
}

func normalizeQuery(query Query) Query {
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PerPage < 1 {
		query.PerPage = 12
	}
	if query.Locale == "" {
		query.Locale = "fr"
	}
	return query
}

func canonicalIDs(values []string) []string {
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

func validatePermissions(ctx context.Context, tx pgx.Tx, identifiers []string) error {
	if len(identifiers) == 0 {
		return nil
	}
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM identity.permissions WHERE id=ANY($1::uuid[])`, identifiers).Scan(&count); err != nil {
		return err
	}
	if count != len(identifiers) {
		return ErrInvalidPermissions
	}
	return nil
}

func replacePermissions(ctx context.Context, tx pgx.Tx, roleID string, identifiers []string) error {
	if _, err := tx.Exec(ctx, `DELETE FROM identity.role_permissions WHERE role_id=$1::uuid`, roleID); err != nil {
		return err
	}
	if len(identifiers) == 0 {
		return nil
	}
	_, err := tx.Exec(ctx, `INSERT INTO identity.role_permissions(role_id,permission_id,allowed) SELECT $1::uuid,permission.id,true FROM identity.permissions permission WHERE permission.id=ANY($2::uuid[])`, roleID, identifiers)
	return err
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

func commitMutationReplay(ctx context.Context, tx pgx.Tx, stored []byte) (MutationReceipt, error) {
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

func recordAdministration(ctx context.Context, tx pgx.Tx, actorID, roleID, action, eventType, code string, permissionCount int) error {
	changes, _ := json.Marshal(map[string]any{"code": code, "permission_count": permissionCount})
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes,context) VALUES($1::uuid,$2,'role',$3,$4::jsonb,'{"contains_private_data":false}'::jsonb)`, actorID, action, roleID, changes); err != nil {
		return fmt.Errorf("record role administration audit: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata) VALUES('role',$1,$2,jsonb_build_object('role_public_id',$1::text),'{"contains_private_data":false}'::jsonb)`, roleID, eventType); err != nil {
		return fmt.Errorf("record role administration event: %w", err)
	}
	return nil
}

func duplicate(err error) bool {
	var databaseError *pgconn.PgError
	return errors.As(err, &databaseError) && databaseError.Code == "23505"
}
