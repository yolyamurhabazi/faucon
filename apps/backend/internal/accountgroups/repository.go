package accountgroups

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
		query.PerPage = 12
	}
	var total int
	if err := repository.pool.QueryRow(ctx, `SELECT count(*)::int FROM identity.account_groups WHERE ($1='' OR name ILIKE '%'||$1||'%') AND ($2='' OR status=$2)`, query.Search, query.Status).Scan(&total); err != nil {
		return Page{}, fmt.Errorf("count account groups: %w", err)
	}
	rows, err := repository.pool.Query(ctx, groupSelect+` WHERE ($1='' OR group_row.name ILIKE '%'||$1||'%') AND ($2='' OR group_row.status=$2) ORDER BY group_row.created_at DESC,group_row.id DESC LIMIT $3 OFFSET $4`, query.Search, query.Status, query.PerPage, (query.Page-1)*query.PerPage)
	if err != nil {
		return Page{}, fmt.Errorf("list account groups: %w", err)
	}
	defer rows.Close()
	items := make([]Group, 0, query.PerPage)
	for rows.Next() {
		item, scanErr := scanGroup(rows)
		if scanErr != nil {
			return Page{}, scanErr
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

func (repository *PostgresRepository) Find(ctx context.Context, identifier string) (Group, error) {
	item, err := scanGroup(repository.pool.QueryRow(ctx, groupSelect+` WHERE group_row.id=$1::uuid`, identifier))
	if errors.Is(err, pgx.ErrNoRows) {
		return Group{}, ErrNotFound
	}
	if err != nil {
		return Group{}, fmt.Errorf("find account group: %w", err)
	}
	return item, nil
}

func (repository *PostgresRepository) MemberOptions(ctx context.Context, search string, limit int) ([]Member, error) {
	if limit < 1 || limit > 50 {
		limit = 20
	}
	rows, err := repository.pool.Query(ctx, `SELECT account.id::text,account.display_name,COALESCE(account.email::text,'') FROM identity.accounts account WHERE account.deleted_at IS NULL AND account.status<>'inactive' AND ($1='' OR account.display_name ILIKE '%'||$1||'%' OR COALESCE(account.email::text,'') ILIKE '%'||$1||'%' OR COALESCE(account.username::text,'') ILIKE '%'||$1||'%') ORDER BY account.display_name,account.id LIMIT $2`, search, limit)
	if err != nil {
		return nil, fmt.Errorf("list account group member options: %w", err)
	}
	defer rows.Close()
	items := make([]Member, 0, limit)
	for rows.Next() {
		var item Member
		if err := rows.Scan(&item.PublicID, &item.DisplayName, &item.Email); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (repository *PostgresRepository) Create(ctx context.Context, command CreateCommand) (MutationReceipt, error) {
	command.MemberIDs = canonicalIDs(command.MemberIDs)
	command.Commissions = canonicalCommissions(command.Commissions)
	hash, err := requestHash(struct {
		Name, Status    string
		DiscountPercent *float64
		MemberIDs       []string
		Commissions     []Commission
	}{command.Name, command.Status, command.DiscountPercent, command.MemberIDs, command.Commissions})
	if err != nil {
		return MutationReceipt{}, err
	}
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserveIdempotency(ctx, tx, "identity.account_group.create", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if reused {
		return commitMutationReplay(ctx, tx, stored)
	}
	if err := validateMembers(ctx, tx, command.MemberIDs); err != nil {
		return MutationReceipt{}, err
	}
	var identifier string
	if err := tx.QueryRow(ctx, `INSERT INTO identity.account_groups(creator_account_id,name,discount_percent,status) VALUES($1::uuid,$2,$3,$4) RETURNING id::text`, command.ActorID, command.Name, command.DiscountPercent, command.Status).Scan(&identifier); err != nil {
		return MutationReceipt{}, err
	}
	if err := replaceMembers(ctx, tx, identifier, command.MemberIDs); err != nil {
		return MutationReceipt{}, err
	}
	if err := replaceCommissions(ctx, tx, identifier, command.Commissions); err != nil {
		return MutationReceipt{}, err
	}
	if err := recordAdministration(ctx, tx, command.ActorID, identifier, "identity.account_group.created", "AccountGroupCreated", command.Status, len(command.MemberIDs), command.Commissions); err != nil {
		return MutationReceipt{}, err
	}
	item, err := scanGroup(tx.QueryRow(ctx, groupSelect+` WHERE group_row.id=$1::uuid`, identifier))
	if err != nil {
		return MutationReceipt{}, err
	}
	receipt := MutationReceipt{Group: item}
	if err := completeIdempotency(ctx, tx, "identity.account_group.create", command.IdempotencyKey, receipt); err != nil {
		return MutationReceipt{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return MutationReceipt{}, err
	}
	return receipt, nil
}

func (repository *PostgresRepository) Update(ctx context.Context, command UpdateCommand) (MutationReceipt, error) {
	command.MemberIDs = canonicalIDs(command.MemberIDs)
	command.Commissions = canonicalCommissions(command.Commissions)
	hash, err := requestHash(struct {
		GroupID         string
		ExpectedVersion int64
		Name, Status    string
		DiscountPercent *float64
		MemberIDs       []string
		Commissions     []Commission
	}{command.GroupID, command.ExpectedVersion, command.Name, command.Status, command.DiscountPercent, command.MemberIDs, command.Commissions})
	if err != nil {
		return MutationReceipt{}, err
	}
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserveIdempotency(ctx, tx, "identity.account_group.update", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if reused {
		return commitMutationReplay(ctx, tx, stored)
	}
	var version int64
	if err := tx.QueryRow(ctx, `SELECT administration_version FROM identity.account_groups WHERE id=$1::uuid FOR UPDATE`, command.GroupID).Scan(&version); errors.Is(err, pgx.ErrNoRows) {
		return MutationReceipt{}, ErrNotFound
	} else if err != nil {
		return MutationReceipt{}, err
	}
	if version != command.ExpectedVersion {
		return MutationReceipt{}, ErrVersionConflict
	}
	if err := validateMembers(ctx, tx, command.MemberIDs); err != nil {
		return MutationReceipt{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE identity.account_groups SET name=$2,discount_percent=$3,status=$4,administration_version=administration_version+1,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, command.GroupID, command.Name, command.DiscountPercent, command.Status); err != nil {
		return MutationReceipt{}, err
	}
	if err := replaceMembers(ctx, tx, command.GroupID, command.MemberIDs); err != nil {
		return MutationReceipt{}, err
	}
	if err := replaceCommissions(ctx, tx, command.GroupID, command.Commissions); err != nil {
		return MutationReceipt{}, err
	}
	if err := recordAdministration(ctx, tx, command.ActorID, command.GroupID, "identity.account_group.updated", "AccountGroupUpdated", command.Status, len(command.MemberIDs), command.Commissions); err != nil {
		return MutationReceipt{}, err
	}
	item, err := scanGroup(tx.QueryRow(ctx, groupSelect+` WHERE group_row.id=$1::uuid`, command.GroupID))
	if err != nil {
		return MutationReceipt{}, err
	}
	receipt := MutationReceipt{Group: item}
	if err := completeIdempotency(ctx, tx, "identity.account_group.update", command.IdempotencyKey, receipt); err != nil {
		return MutationReceipt{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return MutationReceipt{}, err
	}
	return receipt, nil
}

func (repository *PostgresRepository) UpdateQuotas(ctx context.Context, command QuotaCommand) (MutationReceipt, error) {
	hash, err := requestHash(struct {
		GroupID         string
		ExpectedVersion int64
		Quotas          Quotas
	}{command.GroupID, command.ExpectedVersion, command.Quotas})
	if err != nil {
		return MutationReceipt{}, err
	}
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserveIdempotency(ctx, tx, "identity.account_group.quotas", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if reused {
		return commitMutationReplay(ctx, tx, stored)
	}
	var version int64
	if err := tx.QueryRow(ctx, `SELECT administration_version FROM identity.account_groups WHERE id=$1::uuid FOR UPDATE`, command.GroupID).Scan(&version); errors.Is(err, pgx.ErrNoRows) {
		return MutationReceipt{}, ErrNotFound
	} else if err != nil {
		return MutationReceipt{}, err
	}
	if version != command.ExpectedVersion {
		return MutationReceipt{}, ErrVersionConflict
	}
	q := command.Quotas
	if _, err := tx.Exec(ctx, `INSERT INTO identity.account_group_quotas(group_id,instructors_count,students_count,courses_capacity,courses_count,meeting_count,product_count,events_count,meeting_packages_count,jobs_count,status) VALUES($1::uuid,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) ON CONFLICT(group_id) DO UPDATE SET instructors_count=EXCLUDED.instructors_count,students_count=EXCLUDED.students_count,courses_capacity=EXCLUDED.courses_capacity,courses_count=EXCLUDED.courses_count,meeting_count=EXCLUDED.meeting_count,product_count=EXCLUDED.product_count,events_count=EXCLUDED.events_count,meeting_packages_count=EXCLUDED.meeting_packages_count,jobs_count=EXCLUDED.jobs_count,status=EXCLUDED.status,updated_at=CURRENT_TIMESTAMP`, command.GroupID, q.InstructorsCount, q.StudentsCount, q.CoursesCapacity, q.CoursesCount, q.MeetingCount, q.ProductCount, q.EventsCount, q.MeetingPackagesCount, q.JobsCount, q.Status); err != nil {
		return MutationReceipt{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE identity.account_groups SET administration_version=administration_version+1,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, command.GroupID); err != nil {
		return MutationReceipt{}, err
	}
	if err := recordAdministration(ctx, tx, command.ActorID, command.GroupID, "identity.account_group.quotas_updated", "AccountGroupQuotasUpdated", q.Status, 0, nil); err != nil {
		return MutationReceipt{}, err
	}
	item, err := scanGroup(tx.QueryRow(ctx, groupSelect+` WHERE group_row.id=$1::uuid`, command.GroupID))
	if err != nil {
		return MutationReceipt{}, err
	}
	receipt := MutationReceipt{Group: item}
	if err := completeIdempotency(ctx, tx, "identity.account_group.quotas", command.IdempotencyKey, receipt); err != nil {
		return MutationReceipt{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return MutationReceipt{}, err
	}
	return receipt, nil
}

func (repository *PostgresRepository) Delete(ctx context.Context, command DeleteCommand) (DeleteReceipt, error) {
	hash, _ := requestHash(struct {
		GroupID         string
		ExpectedVersion int64
	}{command.GroupID, command.ExpectedVersion})
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return DeleteReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserveIdempotency(ctx, tx, "identity.account_group.delete", command.IdempotencyKey, hash, command.ActorID)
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
	if err := tx.QueryRow(ctx, `SELECT administration_version FROM identity.account_groups WHERE id=$1::uuid FOR UPDATE`, command.GroupID).Scan(&version); errors.Is(err, pgx.ErrNoRows) {
		return DeleteReceipt{}, ErrNotFound
	} else if err != nil {
		return DeleteReceipt{}, err
	}
	if version != command.ExpectedVersion {
		return DeleteReceipt{}, ErrVersionConflict
	}
	if err := recordAdministration(ctx, tx, command.ActorID, command.GroupID, "identity.account_group.deleted", "AccountGroupDeleted", "deleted", 0, nil); err != nil {
		return DeleteReceipt{}, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM identity.account_groups WHERE id=$1::uuid`, command.GroupID); err != nil {
		return DeleteReceipt{}, err
	}
	receipt := DeleteReceipt{GroupID: command.GroupID}
	if err := completeIdempotency(ctx, tx, "identity.account_group.delete", command.IdempotencyKey, receipt); err != nil {
		return DeleteReceipt{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return DeleteReceipt{}, err
	}
	return receipt, nil
}

const groupSelect = `SELECT group_row.id::text,group_row.name,group_row.status,group_row.discount_percent::float8,group_row.administration_version,
(SELECT count(*)::int FROM identity.account_group_members member_link WHERE member_link.group_id=group_row.id),
COALESCE((SELECT jsonb_agg(jsonb_build_object('public_id',account.id::text,'display_name',account.display_name,'email',COALESCE(account.email::text,'')) ORDER BY account.display_name,account.id) FROM identity.account_group_members member_link JOIN identity.accounts account ON account.id=member_link.account_id WHERE member_link.group_id=group_row.id),'[]'::jsonb),
COALESCE((SELECT jsonb_agg(jsonb_build_object('source',commission.source,'type',commission.commission_type,'value',commission.value::text) ORDER BY commission.source) FROM identity.account_group_commissions commission WHERE commission.group_id=group_row.id),'[]'::jsonb),
quota.instructors_count,quota.students_count,quota.courses_capacity,quota.courses_count,quota.meeting_count,quota.product_count,quota.events_count,quota.meeting_packages_count,quota.jobs_count,COALESCE(quota.status,'disabled'),group_row.created_at,group_row.updated_at
FROM identity.account_groups group_row LEFT JOIN identity.account_group_quotas quota ON quota.group_id=group_row.id`

type rowScanner interface{ Scan(...any) error }

func scanGroup(row rowScanner) (Group, error) {
	var item Group
	var members, commissions []byte
	err := row.Scan(&item.PublicID, &item.Name, &item.Status, &item.DiscountPercent, &item.Version, &item.MemberCount, &members, &commissions, &item.Quotas.InstructorsCount, &item.Quotas.StudentsCount, &item.Quotas.CoursesCapacity, &item.Quotas.CoursesCount, &item.Quotas.MeetingCount, &item.Quotas.ProductCount, &item.Quotas.EventsCount, &item.Quotas.MeetingPackagesCount, &item.Quotas.JobsCount, &item.Quotas.Status, &item.CreatedAt, &item.UpdatedAt)
	if err != nil {
		return Group{}, err
	}
	if err = json.Unmarshal(members, &item.Members); err != nil {
		return Group{}, err
	}
	if err = json.Unmarshal(commissions, &item.Commissions); err != nil {
		return Group{}, err
	}
	return item, nil
}

func canonicalIDs(values []string) []string {
	seen := map[string]struct{}{}
	result := make([]string, 0, len(values))
	for _, value := range values {
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}
func canonicalCommissions(values []Commission) []Commission {
	result := append([]Commission(nil), values...)
	sort.Slice(result, func(i, j int) bool { return result[i].Source < result[j].Source })
	return result
}
func validateMembers(ctx context.Context, tx pgx.Tx, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM identity.accounts WHERE id=ANY($1::uuid[]) AND deleted_at IS NULL`, ids).Scan(&count); err != nil {
		return err
	}
	if count != len(ids) {
		return ErrInvalidMembers
	}
	return nil
}
func replaceMembers(ctx context.Context, tx pgx.Tx, groupID string, ids []string) error {
	if _, err := tx.Exec(ctx, `DELETE FROM identity.account_group_members WHERE group_id=$1::uuid`, groupID); err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	_, err := tx.Exec(ctx, `INSERT INTO identity.account_group_members(group_id,account_id) SELECT $1::uuid,account.id FROM identity.accounts account WHERE account.id=ANY($2::uuid[])`, groupID, ids)
	return err
}
func replaceCommissions(ctx context.Context, tx pgx.Tx, groupID string, items []Commission) error {
	if _, err := tx.Exec(ctx, `DELETE FROM identity.account_group_commissions WHERE group_id=$1::uuid`, groupID); err != nil {
		return err
	}
	for _, item := range items {
		if _, err := tx.Exec(ctx, `INSERT INTO identity.account_group_commissions(group_id,source,commission_type,value) VALUES($1::uuid,$2,$3,$4::numeric)`, groupID, item.Source, item.Type, item.Value); err != nil {
			return err
		}
	}
	return nil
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
func recordAdministration(ctx context.Context, tx pgx.Tx, actorID, groupID, action, eventType, status string, memberCount int, commissions []Commission) error {
	sources := make([]string, 0, len(commissions))
	for _, item := range commissions {
		sources = append(sources, item.Source)
	}
	changes, _ := json.Marshal(map[string]any{"status": status, "member_count": memberCount, "commission_sources": sources})
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes,context) VALUES($1::uuid,$2,'account_group',$3,$4::jsonb,'{"contains_private_data":false}'::jsonb)`, actorID, action, groupID, changes); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata) VALUES('account_group',$1,$2,jsonb_build_object('group_public_id',$1::text),'{"contains_private_data":false}'::jsonb)`, groupID, eventType); err != nil {
		return err
	}
	return nil
}
