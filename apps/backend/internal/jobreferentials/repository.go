package jobreferentials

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
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresRepository struct{ pool *pgxpool.Pool }

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

// entrySelectSQL prend le marqueur de la langue en paramètre : une requête qui
// déclare un paramètre sans l'utiliser ne peut pas être préparée.
func entrySelectSQL(kind Kind, locale string) string {
	return `SELECT entry.id::text,entry.legacy_id,entry.icon_path,entry.active,
COALESCE(translation.title,''),
(SELECT count(*)::int FROM professional.jobs job
 WHERE job.` + kind.jobColumn + `=entry.id AND job.deleted_at IS NULL),
entry.administration_version,entry.created_at,entry.updated_at
FROM ` + kind.table + ` entry
LEFT JOIN LATERAL (SELECT title FROM ` + kind.translations + ` value
 WHERE value.` + kind.foreignKey + `=entry.id
 ORDER BY (value.locale=` + locale + `::text) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale
 LIMIT 1) translation ON true`
}

func searchFilter(kind Kind) string {
	return ` WHERE ($1::text='' OR EXISTS(SELECT 1 FROM ` + kind.translations + ` value
 WHERE value.` + kind.foreignKey + `=entry.id AND value.title ILIKE '%'||$1::text||'%'))`
}

func (repository *PostgresRepository) List(ctx context.Context, kind Kind, query Query) (Page, error) {
	query = normalizeQuery(query)
	var total int
	if err := repository.pool.QueryRow(ctx,
		`SELECT count(*)::int FROM `+kind.table+` entry`+searchFilter(kind), query.Search).Scan(&total); err != nil {
		return Page{}, err
	}
	// Le tri suit le titre de la langue demandée : la source paginait sans
	// aucun ordre explicite, donc deux pages pouvaient cacher une entrée.
	rows, err := repository.pool.Query(ctx, entrySelectSQL(kind, "$2")+searchFilter(kind)+
		` ORDER BY COALESCE(translation.title,'') COLLATE "C",entry.id LIMIT $3 OFFSET $4`,
		query.Search, query.Locale, query.PerPage, (query.Page-1)*query.PerPage)
	if err != nil {
		return Page{}, err
	}
	defer rows.Close()
	items := make([]Entry, 0, query.PerPage)
	for rows.Next() {
		item, scanErr := scanEntry(rows)
		if scanErr != nil {
			return Page{}, scanErr
		}
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		return Page{}, err
	}
	summary, err := repository.summary(ctx, kind)
	if err != nil {
		return Page{}, err
	}
	lastPage := int(math.Ceil(float64(total) / float64(query.PerPage)))
	if lastPage < 1 {
		lastPage = 1
	}
	return Page{Items: items, Summary: summary,
		Page: PageMetadata{CurrentPage: query.Page, LastPage: lastPage, PerPage: query.PerPage, Total: total}}, nil
}

func (repository *PostgresRepository) summary(ctx context.Context, kind Kind) (Summary, error) {
	var summary Summary
	err := repository.pool.QueryRow(ctx, `SELECT count(*)::int,
count(*) FILTER (WHERE entry.active)::int,
count(*) FILTER (WHERE NOT entry.active)::int,
count(*) FILTER (WHERE NOT EXISTS(SELECT 1 FROM professional.jobs job
  WHERE job.`+kind.jobColumn+`=entry.id AND job.deleted_at IS NULL))::int
FROM `+kind.table+` entry`).Scan(&summary.Total, &summary.Active, &summary.Inactive, &summary.Unused)
	return summary, err
}

func (repository *PostgresRepository) Find(ctx context.Context, kind Kind, identifier, locale string) (Entry, error) {
	item, err := scanEntry(repository.pool.QueryRow(ctx,
		entrySelectSQL(kind, "$1")+` WHERE entry.id::text=$2 OR entry.legacy_id::text=$2`,
		normalizeLocale(locale), identifier))
	if errors.Is(err, pgx.ErrNoRows) {
		return Entry{}, ErrNotFound
	}
	if err != nil {
		return Entry{}, err
	}
	if err = repository.loadTranslations(ctx, kind, &item); err != nil {
		return Entry{}, err
	}
	return item, nil
}

// loadTranslations rend toutes les langues : l'écran d'édition les montre, et
// la source n'en chargeait qu'une, ce qui faisait perdre les autres au premier
// enregistrement.
func (repository *PostgresRepository) loadTranslations(ctx context.Context, kind Kind, item *Entry) error {
	rows, err := repository.pool.Query(ctx, `SELECT locale,title FROM `+kind.translations+`
WHERE `+kind.foreignKey+`=$1::uuid ORDER BY locale`, item.PublicID)
	if err != nil {
		return err
	}
	defer rows.Close()
	item.Translations = nil
	for rows.Next() {
		var translation Translation
		if err = rows.Scan(&translation.Locale, &translation.Title); err != nil {
			return err
		}
		item.Translations = append(item.Translations, translation)
	}
	return rows.Err()
}

func (repository *PostgresRepository) Create(ctx context.Context, kind Kind, command CreateCommand) (MutationReceipt, error) {
	if err := validate(command.Input); err != nil {
		return MutationReceipt{}, err
	}
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, kind.scope+".create", command.IdempotencyKey,
		entryHash(kind.Slug, command.Input), command.ActorID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if reused {
		return replayMutation(ctx, tx, stored)
	}
	var id string
	if err = tx.QueryRow(ctx, `INSERT INTO `+kind.table+`(icon_path,active,created_by)
VALUES(btrim($1),$2,$3::uuid) RETURNING id::text`,
		command.Input.IconPath, command.Input.Active, command.ActorID).Scan(&id); err != nil {
		return MutationReceipt{}, translate(kind, err)
	}
	if err = writeTranslation(ctx, tx, kind, id, command.Input.Locale, command.Input.Title); err != nil {
		return MutationReceipt{}, translate(kind, err)
	}
	if err = record(ctx, tx, kind, command.ActorID, id, kind.scope+".created", kind.event+"Created",
		map[string]any{"active": command.Input.Active}); err != nil {
		return MutationReceipt{}, err
	}
	return finish(ctx, tx, repository, kind, kind.scope+".create", command.IdempotencyKey, id, command.Input.Locale)
}

func (repository *PostgresRepository) Update(ctx context.Context, kind Kind, command UpdateCommand) (MutationReceipt, error) {
	if err := validate(command.Input); err != nil {
		return MutationReceipt{}, err
	}
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, kind.scope+".update", command.IdempotencyKey,
		entryHash(kind.Slug, command.EntryID, command.ExpectedVersion, command.Input), command.ActorID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if reused {
		return replayMutation(ctx, tx, stored)
	}
	id, current, err := lockEntry(ctx, tx, kind, command.EntryID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if current != command.ExpectedVersion {
		return MutationReceipt{}, ErrVersionConflict
	}
	if _, err = tx.Exec(ctx, `UPDATE `+kind.table+` SET icon_path=btrim($2),active=$3,
administration_version=administration_version+1,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`,
		id, command.Input.IconPath, command.Input.Active); err != nil {
		return MutationReceipt{}, translate(kind, err)
	}
	if err = writeTranslation(ctx, tx, kind, id, command.Input.Locale, command.Input.Title); err != nil {
		return MutationReceipt{}, translate(kind, err)
	}
	if err = record(ctx, tx, kind, command.ActorID, id, kind.scope+".updated", kind.event+"Updated",
		map[string]any{"active": command.Input.Active, "locale": normalizeLocale(command.Input.Locale)}); err != nil {
		return MutationReceipt{}, err
	}
	return finish(ctx, tx, repository, kind, kind.scope+".update", command.IdempotencyKey, id, command.Input.Locale)
}

// Delete refuse une entrée que des offres portent. La source supprimait sans
// rien demander, et la clé étrangère `ON DELETE SET NULL` vidait le champ de
// chaque offre concernée sans que personne n'en sache rien.
func (repository *PostgresRepository) Delete(ctx context.Context, kind Kind, command DeleteCommand) (DeleteReceipt, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return DeleteReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserve(ctx, tx, kind.scope+".delete", command.IdempotencyKey,
		entryHash(kind.Slug, command.EntryID, command.ExpectedVersion), command.ActorID)
	if err != nil {
		return DeleteReceipt{}, err
	}
	if reused {
		var receipt DeleteReceipt
		if err = json.Unmarshal(stored, &receipt); err != nil {
			return DeleteReceipt{}, err
		}
		receipt.Reused = true
		return receipt, tx.Commit(ctx)
	}
	id, current, err := lockEntry(ctx, tx, kind, command.EntryID)
	if err != nil {
		return DeleteReceipt{}, err
	}
	if current != command.ExpectedVersion {
		return DeleteReceipt{}, ErrVersionConflict
	}
	var jobs int
	if err = tx.QueryRow(ctx, `SELECT count(*)::int FROM professional.jobs job
WHERE job.`+kind.jobColumn+`=$1::uuid AND job.deleted_at IS NULL`, id).Scan(&jobs); err != nil {
		return DeleteReceipt{}, err
	}
	if jobs > 0 {
		return DeleteReceipt{}, ErrEntryInUse
	}
	if _, err = tx.Exec(ctx, `DELETE FROM `+kind.table+` WHERE id=$1::uuid`, id); err != nil {
		return DeleteReceipt{}, translate(kind, err)
	}
	if err = record(ctx, tx, kind, command.ActorID, id, kind.scope+".deleted", kind.event+"Deleted",
		map[string]any{}); err != nil {
		return DeleteReceipt{}, err
	}
	receipt := DeleteReceipt{EntryID: id}
	if err = complete(ctx, tx, kind.scope+".delete", command.IdempotencyKey, receipt); err != nil {
		return DeleteReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return DeleteReceipt{}, err
	}
	return receipt, nil
}

func finish(ctx context.Context, tx pgx.Tx, repository *PostgresRepository, kind Kind, scope, key, id, locale string) (MutationReceipt, error) {
	item, err := scanEntry(tx.QueryRow(ctx, entrySelectSQL(kind, "$1")+` WHERE entry.id=$2::uuid`,
		normalizeLocale(locale), id))
	if err != nil {
		return MutationReceipt{}, err
	}
	receipt := MutationReceipt{Entry: item}
	if err = complete(ctx, tx, scope, key, receipt); err != nil {
		return MutationReceipt{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return MutationReceipt{}, err
	}
	if err = repository.loadTranslations(ctx, kind, &receipt.Entry); err != nil {
		return MutationReceipt{}, err
	}
	return receipt, nil
}

func lockEntry(ctx context.Context, tx pgx.Tx, kind Kind, identifier string) (string, int64, error) {
	var id string
	var version int64
	err := tx.QueryRow(ctx, `SELECT id::text,administration_version FROM `+kind.table+`
WHERE id::text=$1 OR legacy_id::text=$1 FOR UPDATE`, identifier).Scan(&id, &version)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", 0, ErrNotFound
	}
	return id, version, err
}

func writeTranslation(ctx context.Context, tx pgx.Tx, kind Kind, id, locale, title string) error {
	_, err := tx.Exec(ctx, `INSERT INTO `+kind.translations+`(`+kind.foreignKey+`,locale,title)
VALUES($1::uuid,$2,btrim($3)) ON CONFLICT(`+kind.foreignKey+`,locale) DO UPDATE SET title=EXCLUDED.title`,
		id, normalizeLocale(locale), title)
	return err
}

// record journalise sans donnée personnelle : le titre d'une entrée ne
// traverse ni l'audit ni l'outbox.
func record(ctx context.Context, tx pgx.Tx, kind Kind, actorID, entryID, action, event string, changes map[string]any) error {
	encoded, _ := json.Marshal(changes)
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes,context)
VALUES($1::uuid,$2,$3,$4,$5::jsonb,'{"contains_private_data":false}'::jsonb)`,
		actorID, action, kind.resource, entryID, encoded); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata)
VALUES($1,$2,$3,jsonb_build_object('entry_public_id',$2::text)||$4::jsonb,'{"contains_private_data":false}'::jsonb)`,
		kind.resource, entryID, event, encoded)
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

// validate tient ce que la source validait — un titre d'au plus 255
// caractères et une icône — et ajoute le minimum de trois caractères que
// l'écran des catégories exige déjà.
func validate(input Input) error {
	title := strings.TrimSpace(input.Title)
	if len([]rune(title)) < 3 || len([]rune(title)) > 255 {
		return ErrInvalidInput
	}
	if strings.TrimSpace(input.IconPath) == "" || len([]rune(input.IconPath)) > 255 {
		return ErrInvalidInput
	}
	return nil
}

func translate(kind Kind, err error) error {
	var pgErr interface {
		SQLState() string
		Error() string
	}
	if errors.As(err, &pgErr) {
		switch pgErr.SQLState() {
		case "23505":
			if strings.Contains(pgErr.Error(), kind.titleUnique) {
				return ErrDuplicateTitle
			}
			return ErrInvalidInput
		case "23514", "23502":
			return ErrInvalidInput
		case "23503":
			return ErrNotFound
		}
	}
	return err
}

type rowScanner interface{ Scan(...any) error }

func scanEntry(row rowScanner) (Entry, error) {
	var item Entry
	if err := row.Scan(&item.PublicID, &item.LegacyID, &item.IconPath, &item.Active, &item.Title,
		&item.JobCount, &item.Version, &item.CreatedAt, &item.UpdatedAt); err != nil {
		return Entry{}, err
	}
	return item, nil
}

func normalizeQuery(query Query) Query {
	query.Search = strings.TrimSpace(query.Search)
	query.Locale = normalizeLocale(query.Locale)
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PerPage < 1 || query.PerPage > 100 {
		query.PerPage = 10
	}
	return query
}

func normalizeLocale(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return "fr"
	}
	return value
}

func entryHash(values ...any) string {
	encoded, _ := json.Marshal(values)
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

func reserve(ctx context.Context, tx pgx.Tx, scope, key, hash, actorID string) (bool, []byte, error) {
	result, err := tx.Exec(ctx, `INSERT INTO platform.idempotency_keys(scope,idempotency_key,request_hash,owner_public_id,expires_at)
VALUES($1,$2,$3,$4::uuid,CURRENT_TIMESTAMP+INTERVAL '24 hours') ON CONFLICT DO NOTHING`, scope, key, hash, actorID)
	if err != nil {
		return false, nil, err
	}
	if result.RowsAffected() == 1 {
		return false, nil, nil
	}
	var storedHash, owner string
	var completed *time.Time
	var response []byte
	if err = tx.QueryRow(ctx, `SELECT request_hash,COALESCE(owner_public_id::text,''),completed_at,response_body
FROM platform.idempotency_keys WHERE scope=$1 AND idempotency_key=$2 FOR UPDATE`, scope, key).
		Scan(&storedHash, &owner, &completed, &response); err != nil {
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
	_, err = tx.Exec(ctx, `UPDATE platform.idempotency_keys SET response_status=200,response_body=$3::jsonb,
completed_at=CURRENT_TIMESTAMP WHERE scope=$1 AND idempotency_key=$2`, scope, key, encoded)
	return err
}
