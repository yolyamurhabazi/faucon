package iprestrictions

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
		query.PerPage = 12
	}
	predicate := ` WHERE ($1='' OR restriction.value ILIKE '%'||$1||'%' OR restriction.reason ILIKE '%'||$1||'%') AND ($2='' OR restriction.type=$2) AND ($3='' OR ($3='active' AND restriction.active) OR ($3='inactive' AND NOT restriction.active))`
	var total int
	if err := repository.pool.QueryRow(ctx, `SELECT count(*)::int FROM identity.ip_restrictions restriction`+predicate, query.Search, query.Type, query.Status).Scan(&total); err != nil {
		return Page{}, fmt.Errorf("count IP restrictions: %w", err)
	}
	rows, err := repository.pool.Query(ctx, ruleSelect+predicate+` ORDER BY restriction.active DESC,restriction.created_at DESC,restriction.id DESC LIMIT $4 OFFSET $5`, query.Search, query.Type, query.Status, query.PerPage, (query.Page-1)*query.PerPage)
	if err != nil {
		return Page{}, fmt.Errorf("list IP restrictions: %w", err)
	}
	defer rows.Close()
	items := make([]Rule, 0, query.PerPage)
	for rows.Next() {
		item, scanErr := scanRule(rows)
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

func (repository *PostgresRepository) Active(ctx context.Context) ([]Rule, error) {
	rows, err := repository.pool.Query(ctx, ruleSelect+` WHERE restriction.active ORDER BY restriction.created_at,restriction.id`)
	if err != nil {
		return nil, fmt.Errorf("load active IP restrictions: %w", err)
	}
	defer rows.Close()
	items := make([]Rule, 0, 16)
	for rows.Next() {
		item, scanErr := scanRule(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (repository *PostgresRepository) Create(ctx context.Context, command CreateCommand) (MutationReceipt, error) {
	hash, _ := hashCommand(command.Type, command.Value, command.Reason, command.Active)
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, "identity.ip_restriction.create", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if reused {
		return replayMutation(ctx, tx, stored)
	}
	var id string
	err = tx.QueryRow(ctx, `INSERT INTO identity.ip_restrictions(type,value,exact_ip,ip_network,country_code,reason,active,created_by) VALUES($1::varchar,$2::varchar,CASE WHEN $1::varchar='full_ip' THEN $2::inet END,CASE WHEN $1::varchar='ip_range' THEN $2::cidr END,CASE WHEN $1::varchar='country' THEN $2::char(2) END,$3,$4,$5::uuid) RETURNING id::text`, command.Type, command.Value, command.Reason, command.Active, command.ActorID).Scan(&id)
	if duplicate(err) {
		return MutationReceipt{}, ErrDuplicate
	}
	if err != nil {
		return MutationReceipt{}, err
	}
	if err = record(ctx, tx, command.ActorID, id, "identity.ip_restriction.created", "IPRestrictionCreated", command.Type, command.Value, command.Active); err != nil {
		return MutationReceipt{}, err
	}
	item, err := scanRule(tx.QueryRow(ctx, ruleSelect+` WHERE restriction.id=$1::uuid`, id))
	if err != nil {
		return MutationReceipt{}, err
	}
	receipt := MutationReceipt{Rule: item}
	if err = complete(ctx, tx, "identity.ip_restriction.create", command.IdempotencyKey, receipt); err != nil {
		return MutationReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return MutationReceipt{}, err
	}
	return receipt, nil
}

func (repository *PostgresRepository) Update(ctx context.Context, command UpdateCommand) (MutationReceipt, error) {
	hash, _ := hashCommand(command.RuleID, command.ExpectedVersion, command.Type, command.Value, command.Reason, command.Active)
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, "identity.ip_restriction.update", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if reused {
		return replayMutation(ctx, tx, stored)
	}
	var version int64
	if err = tx.QueryRow(ctx, `SELECT administration_version FROM identity.ip_restrictions WHERE id=$1::uuid FOR UPDATE`, command.RuleID).Scan(&version); errors.Is(err, pgx.ErrNoRows) {
		return MutationReceipt{}, ErrNotFound
	} else if err != nil {
		return MutationReceipt{}, err
	}
	if version != command.ExpectedVersion {
		return MutationReceipt{}, ErrVersionConflict
	}
	_, err = tx.Exec(ctx, `UPDATE identity.ip_restrictions SET type=$2::varchar,value=$3::varchar,exact_ip=CASE WHEN $2::varchar='full_ip' THEN $3::inet END,ip_network=CASE WHEN $2::varchar='ip_range' THEN $3::cidr END,country_code=CASE WHEN $2::varchar='country' THEN $3::char(2) END,reason=$4,active=$5,administration_version=administration_version+1,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, command.RuleID, command.Type, command.Value, command.Reason, command.Active)
	if duplicate(err) {
		return MutationReceipt{}, ErrDuplicate
	}
	if err != nil {
		return MutationReceipt{}, err
	}
	if err = record(ctx, tx, command.ActorID, command.RuleID, "identity.ip_restriction.updated", "IPRestrictionUpdated", command.Type, command.Value, command.Active); err != nil {
		return MutationReceipt{}, err
	}
	item, err := scanRule(tx.QueryRow(ctx, ruleSelect+` WHERE restriction.id=$1::uuid`, command.RuleID))
	if err != nil {
		return MutationReceipt{}, err
	}
	receipt := MutationReceipt{Rule: item}
	if err = complete(ctx, tx, "identity.ip_restriction.update", command.IdempotencyKey, receipt); err != nil {
		return MutationReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return MutationReceipt{}, err
	}
	return receipt, nil
}

func (repository *PostgresRepository) Delete(ctx context.Context, command DeleteCommand) (DeleteReceipt, error) {
	hash, _ := hashCommand(command.RuleID, command.ExpectedVersion)
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return DeleteReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, "identity.ip_restriction.delete", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return DeleteReceipt{}, err
	}
	if reused {
		var receipt DeleteReceipt
		if err = json.Unmarshal(stored, &receipt); err != nil {
			return DeleteReceipt{}, err
		}
		receipt.Reused = true
		if err = tx.Commit(ctx); err != nil {
			return DeleteReceipt{}, err
		}
		return receipt, nil
	}
	var version int64
	var kind, value string
	var active bool
	if err = tx.QueryRow(ctx, `SELECT administration_version,type,value,active FROM identity.ip_restrictions WHERE id=$1::uuid FOR UPDATE`, command.RuleID).Scan(&version, &kind, &value, &active); errors.Is(err, pgx.ErrNoRows) {
		return DeleteReceipt{}, ErrNotFound
	} else if err != nil {
		return DeleteReceipt{}, err
	}
	if version != command.ExpectedVersion {
		return DeleteReceipt{}, ErrVersionConflict
	}
	if err = record(ctx, tx, command.ActorID, command.RuleID, "identity.ip_restriction.deleted", "IPRestrictionDeleted", kind, value, active); err != nil {
		return DeleteReceipt{}, err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM identity.ip_restrictions WHERE id=$1::uuid`, command.RuleID); err != nil {
		return DeleteReceipt{}, err
	}
	receipt := DeleteReceipt{RuleID: command.RuleID}
	if err = complete(ctx, tx, "identity.ip_restriction.delete", command.IdempotencyKey, receipt); err != nil {
		return DeleteReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return DeleteReceipt{}, err
	}
	return receipt, nil
}

const ruleSelect = `SELECT restriction.id::text,restriction.type,restriction.value,restriction.reason,restriction.active,restriction.administration_version,restriction.created_at,restriction.updated_at FROM identity.ip_restrictions restriction`

type scanner interface{ Scan(...any) error }

func scanRule(row scanner) (Rule, error) {
	var item Rule
	err := row.Scan(&item.PublicID, &item.Type, &item.Value, &item.Reason, &item.Active, &item.Version, &item.CreatedAt, &item.UpdatedAt)
	return item, err
}
func duplicate(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
func hashCommand(values ...any) (string, error) {
	encoded, err := json.Marshal(values)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(encoded)
	return hex.EncodeToString(digest[:]), nil
}
func reserve(ctx context.Context, tx pgx.Tx, scope, key, hash, owner string) (bool, []byte, error) {
	result, err := tx.Exec(ctx, `INSERT INTO platform.idempotency_keys(scope,idempotency_key,request_hash,owner_public_id,expires_at) VALUES($1,$2,$3,$4::uuid,CURRENT_TIMESTAMP+INTERVAL '24 hours') ON CONFLICT DO NOTHING`, scope, key, hash, owner)
	if err != nil {
		return false, nil, err
	}
	if result.RowsAffected() == 1 {
		return false, nil, nil
	}
	var storedHash, storedOwner string
	var done *time.Time
	var response []byte
	if err = tx.QueryRow(ctx, `SELECT request_hash,COALESCE(owner_public_id::text,''),completed_at,response_body FROM platform.idempotency_keys WHERE scope=$1 AND idempotency_key=$2 FOR UPDATE`, scope, key).Scan(&storedHash, &storedOwner, &done, &response); err != nil {
		return false, nil, err
	}
	if storedHash != hash || storedOwner != owner || done == nil {
		return false, nil, ErrIdempotencyConflict
	}
	return true, response, nil
}
func complete(ctx context.Context, tx pgx.Tx, scope, key string, value any) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE platform.idempotency_keys SET response_status=200,response_body=$3::jsonb,completed_at=CURRENT_TIMESTAMP WHERE scope=$1 AND idempotency_key=$2`, scope, key, encoded)
	return err
}
func replayMutation(ctx context.Context, tx pgx.Tx, stored []byte) (MutationReceipt, error) {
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
func record(ctx context.Context, tx pgx.Tx, actor, id, action, eventType, kind, value string, active bool) error {
	changes, _ := json.Marshal(map[string]any{"type": kind, "value": value, "active": active})
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes,context) VALUES($1::uuid,$2,'ip_restriction',$3,$4::jsonb,'{"contains_private_data":true}'::jsonb)`, actor, action, id, changes); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata) VALUES('ip_restriction',$1,$2,jsonb_build_object('restriction_public_id',$1::text),'{"contains_private_data":false}'::jsonb)`, id, eventType)
	return err
}
