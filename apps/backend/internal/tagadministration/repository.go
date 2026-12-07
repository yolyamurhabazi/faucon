package tagadministration

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresRepository struct{ pool *pgxpool.Pool }

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

const tagSelect = `SELECT tag.id::text,tag.legacy_id,tag.title,tag.administration_version,
((SELECT count(*) FROM content.course_tags value WHERE value.tag_id=tag.id)+(SELECT count(*) FROM content.bundle_tags value WHERE value.tag_id=tag.id)+(SELECT count(*) FROM content.upcoming_course_tags value WHERE value.tag_id=tag.id)+(SELECT count(*) FROM content.event_tags value WHERE value.tag_id=tag.id)+(SELECT count(*) FROM content.job_tags value WHERE value.tag_id=tag.id))::int,
tag.created_at,tag.updated_at FROM content.tags tag`

func (repository *PostgresRepository) List(ctx context.Context, query Query) (Page, error) {
	query = normalizeQuery(query)
	var total int
	if err := repository.pool.QueryRow(ctx, `SELECT count(*)::int FROM content.tags WHERE ($1='' OR title ILIKE '%'||$1||'%')`, query.Search).Scan(&total); err != nil {
		return Page{}, err
	}
	rows, err := repository.pool.Query(ctx, tagSelect+` WHERE ($1='' OR tag.title ILIKE '%'||$1||'%') ORDER BY lower(tag.title),tag.created_at DESC LIMIT $2 OFFSET $3`, query.Search, query.PerPage, (query.Page-1)*query.PerPage)
	if err != nil {
		return Page{}, err
	}
	defer rows.Close()
	items := make([]Tag, 0, query.PerPage)
	for rows.Next() {
		item, scanErr := scanTag(rows)
		if scanErr != nil {
			return Page{}, scanErr
		}
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		return Page{}, err
	}
	last := int(math.Ceil(float64(total) / float64(query.PerPage)))
	if last < 1 {
		last = 1
	}
	return Page{Items: items, Page: PageMetadata{CurrentPage: query.Page, LastPage: last, PerPage: query.PerPage, Total: total}}, nil
}

func (repository *PostgresRepository) Find(ctx context.Context, identifier string) (Tag, error) {
	item, err := scanTag(repository.pool.QueryRow(ctx, tagSelect+` WHERE tag.id::text=$1 OR tag.legacy_id::text=$1`, identifier))
	if errors.Is(err, pgx.ErrNoRows) {
		return Tag{}, ErrNotFound
	}
	return item, err
}

func (repository *PostgresRepository) Create(ctx context.Context, command CreateCommand) (MutationReceipt, error) {
	command.Title = strings.TrimSpace(command.Title)
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, "content.tag.create", command.IdempotencyKey, tagHash(command.Title), command.ActorID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if reused {
		return replayMutation(ctx, tx, stored)
	}
	var id string
	if err = tx.QueryRow(ctx, `INSERT INTO content.tags(title,created_by) VALUES($1,$2::uuid) RETURNING id::text`, command.Title, command.ActorID).Scan(&id); err != nil {
		return MutationReceipt{}, err
	}
	if err = recordTag(ctx, tx, command.ActorID, id, "content.tag.created", "TagCreated", 0); err != nil {
		return MutationReceipt{}, err
	}
	item, err := scanTag(tx.QueryRow(ctx, tagSelect+` WHERE tag.id=$1::uuid`, id))
	if err != nil {
		return MutationReceipt{}, err
	}
	receipt := MutationReceipt{Tag: item}
	if err = complete(ctx, tx, "content.tag.create", command.IdempotencyKey, receipt); err != nil {
		return MutationReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return MutationReceipt{}, err
	}
	return receipt, nil
}

func (repository *PostgresRepository) Update(ctx context.Context, command UpdateCommand) (MutationReceipt, error) {
	command.Title = strings.TrimSpace(command.Title)
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, "content.tag.update", command.IdempotencyKey, tagHash(command.TagID, command.ExpectedVersion, command.Title), command.ActorID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if reused {
		return replayMutation(ctx, tx, stored)
	}
	var id string
	var version int64
	if err = tx.QueryRow(ctx, `SELECT id::text,administration_version FROM content.tags WHERE id::text=$1 OR legacy_id::text=$1 FOR UPDATE`, command.TagID).Scan(&id, &version); errors.Is(err, pgx.ErrNoRows) {
		return MutationReceipt{}, ErrNotFound
	} else if err != nil {
		return MutationReceipt{}, err
	}
	if version != command.ExpectedVersion {
		return MutationReceipt{}, ErrVersionConflict
	}
	if _, err = tx.Exec(ctx, `UPDATE content.tags SET title=$2,administration_version=administration_version+1,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, id, command.Title); err != nil {
		return MutationReceipt{}, err
	}
	usage, err := tagUsage(ctx, tx, id)
	if err != nil {
		return MutationReceipt{}, err
	}
	if err = recordTag(ctx, tx, command.ActorID, id, "content.tag.updated", "TagUpdated", usage); err != nil {
		return MutationReceipt{}, err
	}
	item, err := scanTag(tx.QueryRow(ctx, tagSelect+` WHERE tag.id=$1::uuid`, id))
	if err != nil {
		return MutationReceipt{}, err
	}
	receipt := MutationReceipt{Tag: item}
	if err = complete(ctx, tx, "content.tag.update", command.IdempotencyKey, receipt); err != nil {
		return MutationReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return MutationReceipt{}, err
	}
	return receipt, nil
}

func (repository *PostgresRepository) Delete(ctx context.Context, command DeleteCommand) (DeleteReceipt, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return DeleteReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, "content.tag.delete", command.IdempotencyKey, tagHash(command.TagID, command.ExpectedVersion), command.ActorID)
	if err != nil {
		return DeleteReceipt{}, err
	}
	if reused {
		var receipt DeleteReceipt
		if err = json.Unmarshal(stored, &receipt); err != nil {
			return receipt, err
		}
		receipt.Reused = true
		if err = tx.Commit(ctx); err != nil {
			return receipt, err
		}
		return receipt, nil
	}
	var id string
	var version int64
	if err = tx.QueryRow(ctx, `SELECT id::text,administration_version FROM content.tags WHERE id::text=$1 OR legacy_id::text=$1 FOR UPDATE`, command.TagID).Scan(&id, &version); errors.Is(err, pgx.ErrNoRows) {
		return DeleteReceipt{}, ErrNotFound
	} else if err != nil {
		return DeleteReceipt{}, err
	}
	if version != command.ExpectedVersion {
		return DeleteReceipt{}, ErrVersionConflict
	}
	usage, err := tagUsage(ctx, tx, id)
	if err != nil {
		return DeleteReceipt{}, err
	}
	if usage > 0 {
		return DeleteReceipt{}, ErrTagInUse
	}
	if err = recordTag(ctx, tx, command.ActorID, id, "content.tag.deleted", "TagDeleted", usage); err != nil {
		return DeleteReceipt{}, err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM content.tags WHERE id=$1::uuid`, id); tagForeignKeyViolation(err) {
		return DeleteReceipt{}, ErrTagInUse
	} else if err != nil {
		return DeleteReceipt{}, err
	}
	receipt := DeleteReceipt{TagID: id}
	if err = complete(ctx, tx, "content.tag.delete", command.IdempotencyKey, receipt); err != nil {
		return DeleteReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return DeleteReceipt{}, err
	}
	return receipt, nil
}

type rowScanner interface{ Scan(...any) error }

func scanTag(row rowScanner) (Tag, error) {
	var item Tag
	err := row.Scan(&item.PublicID, &item.LegacyID, &item.Title, &item.Version, &item.UsageCount, &item.CreatedAt, &item.UpdatedAt)
	return item, err
}
func normalizeQuery(query Query) Query {
	query.Search = strings.TrimSpace(query.Search)
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PerPage < 1 || query.PerPage > 100 {
		query.PerPage = 12
	}
	return query
}
func tagUsage(ctx context.Context, tx pgx.Tx, id string) (int, error) {
	var count int
	err := tx.QueryRow(ctx, `SELECT ((SELECT count(*) FROM content.course_tags WHERE tag_id=$1::uuid)+(SELECT count(*) FROM content.bundle_tags WHERE tag_id=$1::uuid)+(SELECT count(*) FROM content.upcoming_course_tags WHERE tag_id=$1::uuid)+(SELECT count(*) FROM content.event_tags WHERE tag_id=$1::uuid)+(SELECT count(*) FROM content.job_tags WHERE tag_id=$1::uuid))::int`, id).Scan(&count)
	return count, err
}
func tagHash(values ...any) string {
	encoded, _ := json.Marshal(values)
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}
func tagForeignKeyViolation(err error) bool {
	var databaseError *pgconn.PgError
	return errors.As(err, &databaseError) && databaseError.Code == "23503"
}
func reserve(ctx context.Context, tx pgx.Tx, scope, key, hash, actorID string) (bool, []byte, error) {
	result, err := tx.Exec(ctx, `INSERT INTO platform.idempotency_keys(scope,idempotency_key,request_hash,owner_public_id,expires_at) VALUES($1,$2,$3,$4::uuid,CURRENT_TIMESTAMP+INTERVAL '24 hours') ON CONFLICT DO NOTHING`, scope, key, hash, actorID)
	if err != nil {
		return false, nil, err
	}
	if result.RowsAffected() == 1 {
		return false, nil, nil
	}
	var storedHash, owner string
	var completed *time.Time
	var response []byte
	if err = tx.QueryRow(ctx, `SELECT request_hash,COALESCE(owner_public_id::text,''),completed_at,response_body FROM platform.idempotency_keys WHERE scope=$1 AND idempotency_key=$2 FOR UPDATE`, scope, key).Scan(&storedHash, &owner, &completed, &response); err != nil {
		return false, nil, err
	}
	if storedHash != hash || owner != actorID || completed == nil {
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
		return receipt, err
	}
	receipt.Reused = true
	if err := tx.Commit(ctx); err != nil {
		return receipt, err
	}
	return receipt, nil
}
func recordTag(ctx context.Context, tx pgx.Tx, actorID, tagID, action, event string, usage int) error {
	changes, _ := json.Marshal(map[string]any{"usage_count": usage})
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes,context) VALUES($1::uuid,$2,'content_tag',$3,$4::jsonb,'{"contains_private_data":false}'::jsonb)`, actorID, action, tagID, changes); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata) VALUES('content_tag',$1,$2,jsonb_build_object('tag_public_id',$1::text,'usage_count',$3::int),'{"contains_private_data":false}'::jsonb)`, tagID, event, usage)
	return err
}
