package badgeadministration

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
	query = normalizeQuery(query)
	var total int
	if err := repository.pool.QueryRow(ctx, `SELECT count(*)::int FROM identity.badge_definitions badge
WHERE ($1='' OR badge.badge_type=$1) AND ($2='' OR badge.badge_type ILIKE '%'||$2||'%' OR EXISTS(
  SELECT 1 FROM identity.badge_definition_translations translation
  WHERE translation.badge_id=badge.id AND (translation.title ILIKE '%'||$2||'%' OR translation.description ILIKE '%'||$2||'%')
))`, query.Type, query.Search).Scan(&total); err != nil {
		return Page{}, fmt.Errorf("count badge definitions: %w", err)
	}
	rows, err := repository.pool.Query(ctx, badgeSelect+` WHERE ($2='' OR badge.badge_type=$2) AND ($3='' OR badge.badge_type ILIKE '%'||$3||'%' OR EXISTS(
  SELECT 1 FROM identity.badge_definition_translations searched
  WHERE searched.badge_id=badge.id AND (searched.title ILIKE '%'||$3||'%' OR searched.description ILIKE '%'||$3||'%')
)) ORDER BY badge.badge_type,badge.condition_from,badge.created_at LIMIT $4 OFFSET $5`, query.Locale, query.Type, query.Search, query.PerPage, (query.Page-1)*query.PerPage)
	if err != nil {
		return Page{}, fmt.Errorf("list badge definitions: %w", err)
	}
	defer rows.Close()
	items := make([]Badge, 0, query.PerPage)
	for rows.Next() {
		item, scanErr := scanBadge(rows)
		if scanErr != nil {
			return Page{}, fmt.Errorf("scan badge definition: %w", scanErr)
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

func (repository *PostgresRepository) Find(ctx context.Context, identifier, locale string) (Badge, error) {
	item, err := findBadge(ctx, repository.pool, identifier, locale)
	if errors.Is(err, pgx.ErrNoRows) {
		return Badge{}, ErrNotFound
	}
	if err != nil {
		return Badge{}, fmt.Errorf("find badge definition: %w", err)
	}
	return item, nil
}

func (repository *PostgresRepository) Create(ctx context.Context, command CreateCommand) (MutationReceipt, error) {
	hash, err := requestHash(struct {
		Type, Title, Description, ImagePath, Locale string
		ConditionFrom, ConditionTo                  int64
		RewardScore                                 *int
	}{command.Type, command.Title, command.Description, command.ImagePath, command.Locale, command.ConditionFrom, command.ConditionTo, command.RewardScore})
	if err != nil {
		return MutationReceipt{}, err
	}
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserveIdempotency(ctx, tx, "identity.badge.create", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if reused {
		return commitMutationReplay(ctx, tx, stored)
	}
	var identifier string
	err = tx.QueryRow(ctx, `INSERT INTO identity.badge_definitions(badge_type,image_path,condition_from,condition_to,reward_score)
VALUES($1,$2,$3,$4,$5) RETURNING id::text`, command.Type, command.ImagePath, command.ConditionFrom, command.ConditionTo, command.RewardScore).Scan(&identifier)
	if duplicate(err) {
		return MutationReceipt{}, ErrDuplicateThreshold
	}
	if err != nil {
		return MutationReceipt{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO identity.badge_definition_translations(badge_id,locale,title,description) VALUES($1::uuid,$2,$3,$4)`, identifier, command.Locale, command.Title, command.Description); err != nil {
		return MutationReceipt{}, err
	}
	if err := recordAdministration(ctx, tx, command.ActorID, identifier, "identity.badge.created", "BadgeDefinitionCreated", command.Type, command.ConditionFrom, command.ConditionTo); err != nil {
		return MutationReceipt{}, err
	}
	item, err := findBadge(ctx, tx, identifier, command.Locale)
	if err != nil {
		return MutationReceipt{}, err
	}
	receipt := MutationReceipt{Badge: item}
	if err := completeIdempotency(ctx, tx, "identity.badge.create", command.IdempotencyKey, receipt); err != nil {
		return MutationReceipt{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return MutationReceipt{}, err
	}
	return receipt, nil
}

func (repository *PostgresRepository) Update(ctx context.Context, command UpdateCommand) (MutationReceipt, error) {
	hash, err := requestHash(struct {
		BadgeID                               string
		ExpectedVersion                       int64
		Title, Description, ImagePath, Locale string
		ConditionFrom, ConditionTo            int64
		RewardScore                           *int
	}{command.BadgeID, command.ExpectedVersion, command.Title, command.Description, command.ImagePath, command.Locale, command.ConditionFrom, command.ConditionTo, command.RewardScore})
	if err != nil {
		return MutationReceipt{}, err
	}
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return MutationReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserveIdempotency(ctx, tx, "identity.badge.update", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return MutationReceipt{}, err
	}
	if reused {
		return commitMutationReplay(ctx, tx, stored)
	}
	var version int64
	var badgeType string
	if err := tx.QueryRow(ctx, `SELECT administration_version,badge_type FROM identity.badge_definitions WHERE id=$1::uuid FOR UPDATE`, command.BadgeID).Scan(&version, &badgeType); errors.Is(err, pgx.ErrNoRows) {
		return MutationReceipt{}, ErrNotFound
	} else if err != nil {
		return MutationReceipt{}, err
	}
	if version != command.ExpectedVersion {
		return MutationReceipt{}, ErrVersionConflict
	}
	_, err = tx.Exec(ctx, `UPDATE identity.badge_definitions SET image_path=$2,condition_from=$3,condition_to=$4,reward_score=$5,administration_version=administration_version+1,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, command.BadgeID, command.ImagePath, command.ConditionFrom, command.ConditionTo, command.RewardScore)
	if duplicate(err) {
		return MutationReceipt{}, ErrDuplicateThreshold
	}
	if err != nil {
		return MutationReceipt{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO identity.badge_definition_translations(badge_id,locale,title,description) VALUES($1::uuid,$2,$3,$4) ON CONFLICT(badge_id,locale) DO UPDATE SET title=EXCLUDED.title,description=EXCLUDED.description`, command.BadgeID, command.Locale, command.Title, command.Description); err != nil {
		return MutationReceipt{}, err
	}
	if err := recordAdministration(ctx, tx, command.ActorID, command.BadgeID, "identity.badge.updated", "BadgeDefinitionUpdated", badgeType, command.ConditionFrom, command.ConditionTo); err != nil {
		return MutationReceipt{}, err
	}
	item, err := findBadge(ctx, tx, command.BadgeID, command.Locale)
	if err != nil {
		return MutationReceipt{}, err
	}
	receipt := MutationReceipt{Badge: item}
	if err := completeIdempotency(ctx, tx, "identity.badge.update", command.IdempotencyKey, receipt); err != nil {
		return MutationReceipt{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return MutationReceipt{}, err
	}
	return receipt, nil
}

func (repository *PostgresRepository) Delete(ctx context.Context, command DeleteCommand) (DeleteReceipt, error) {
	hash, _ := requestHash(struct {
		BadgeID         string
		ExpectedVersion int64
	}{command.BadgeID, command.ExpectedVersion})
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return DeleteReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserveIdempotency(ctx, tx, "identity.badge.delete", command.IdempotencyKey, hash, command.ActorID)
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
	var badgeType string
	var awards int
	if err := tx.QueryRow(ctx, `SELECT badge.administration_version,badge.badge_type,(SELECT count(*)::int FROM identity.account_badges award WHERE award.badge_id=badge.id) FROM identity.badge_definitions badge WHERE badge.id=$1::uuid FOR UPDATE`, command.BadgeID).Scan(&version, &badgeType, &awards); errors.Is(err, pgx.ErrNoRows) {
		return DeleteReceipt{}, ErrNotFound
	} else if err != nil {
		return DeleteReceipt{}, err
	}
	if version != command.ExpectedVersion {
		return DeleteReceipt{}, ErrVersionConflict
	}
	if awards > 0 {
		return DeleteReceipt{}, ErrBadgeInUse
	}
	if err := recordAdministration(ctx, tx, command.ActorID, command.BadgeID, "identity.badge.deleted", "BadgeDefinitionDeleted", badgeType, 0, 0); err != nil {
		return DeleteReceipt{}, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM identity.badge_definitions WHERE id=$1::uuid`, command.BadgeID); err != nil {
		return DeleteReceipt{}, err
	}
	receipt := DeleteReceipt{BadgeID: command.BadgeID, Type: badgeType}
	if err := completeIdempotency(ctx, tx, "identity.badge.delete", command.IdempotencyKey, receipt); err != nil {
		return DeleteReceipt{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return DeleteReceipt{}, err
	}
	return receipt, nil
}

func (repository *PostgresRepository) ListAccountBadges(ctx context.Context, accountID, locale string) (AccountBadges, error) {
	var exists bool
	if err := repository.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM identity.accounts WHERE id=$1::uuid AND deleted_at IS NULL)`, accountID).Scan(&exists); err != nil {
		return AccountBadges{}, err
	}
	if !exists {
		return AccountBadges{}, ErrAccountNotFound
	}
	rows, err := repository.pool.Query(ctx, `SELECT award.id::text,award.account_id::text,award.source_type,award.awarded_at,`+badgeSelectColumns+`
FROM identity.account_badges award JOIN identity.badge_definitions badge ON badge.id=award.badge_id
LEFT JOIN LATERAL (SELECT candidate.locale,candidate.title,candidate.description FROM identity.badge_definition_translations candidate WHERE candidate.badge_id=badge.id ORDER BY (candidate.locale=$2) DESC,(candidate.locale='fr') DESC,(candidate.locale='en') DESC,candidate.locale LIMIT 1) translation ON true
WHERE award.account_id=$1::uuid ORDER BY award.awarded_at DESC,award.id`, accountID, locale)
	if err != nil {
		return AccountBadges{}, fmt.Errorf("list account badge awards: %w", err)
	}
	defer rows.Close()
	awards := make([]Award, 0, 16)
	for rows.Next() {
		var award Award
		if err := scanAward(rows, &award); err != nil {
			return AccountBadges{}, err
		}
		awards = append(awards, award)
	}
	if err := rows.Err(); err != nil {
		return AccountBadges{}, err
	}
	availableRows, err := repository.pool.Query(ctx, badgeSelect+` WHERE NOT EXISTS(SELECT 1 FROM identity.account_badges award WHERE award.account_id=$2::uuid AND award.badge_id=badge.id) ORDER BY badge.badge_type,badge.condition_from LIMIT 500`, locale, accountID)
	if err != nil {
		return AccountBadges{}, fmt.Errorf("list available badge definitions: %w", err)
	}
	defer availableRows.Close()
	available := make([]Badge, 0, 32)
	for availableRows.Next() {
		item, scanErr := scanBadge(availableRows)
		if scanErr != nil {
			return AccountBadges{}, scanErr
		}
		available = append(available, item)
	}
	if err := availableRows.Err(); err != nil {
		return AccountBadges{}, err
	}
	return AccountBadges{Awards: awards, Available: available}, nil
}

func (repository *PostgresRepository) Award(ctx context.Context, command AwardCommand) (AwardReceipt, error) {
	hash, _ := requestHash(struct{ AccountID, BadgeID string }{command.AccountID, command.BadgeID})
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return AwardReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserveIdempotency(ctx, tx, "identity.account_badge.award", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return AwardReceipt{}, err
	}
	if reused {
		var receipt AwardReceipt
		if err := json.Unmarshal(stored, &receipt); err != nil {
			return AwardReceipt{}, err
		}
		receipt.Reused = true
		if err := tx.Commit(ctx); err != nil {
			return AwardReceipt{}, err
		}
		return receipt, nil
	}
	var lockedAccountID string
	if err := tx.QueryRow(ctx, `SELECT id::text FROM identity.accounts WHERE id=$1::uuid AND deleted_at IS NULL FOR KEY SHARE`, command.AccountID).Scan(&lockedAccountID); errors.Is(err, pgx.ErrNoRows) {
		return AwardReceipt{}, ErrAccountNotFound
	} else if err != nil {
		return AwardReceipt{}, err
	}
	badge, err := findBadge(ctx, tx, command.BadgeID, "fr")
	if errors.Is(err, pgx.ErrNoRows) {
		return AwardReceipt{}, ErrNotFound
	}
	if err != nil {
		return AwardReceipt{}, err
	}
	var already bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM identity.account_badges WHERE account_id=$1::uuid AND badge_id=$2::uuid)`, command.AccountID, command.BadgeID).Scan(&already); err != nil {
		return AwardReceipt{}, err
	}
	if already {
		return AwardReceipt{}, ErrAlreadyAwarded
	}
	var awardID string
	var awardedAt time.Time
	if err := tx.QueryRow(ctx, `INSERT INTO identity.account_badges(account_id,badge_id,source_type,source_public_id,awarded_by) VALUES($1::uuid,$2::uuid,'manual',$3::uuid,$4::uuid) RETURNING id::text,awarded_at`, command.AccountID, command.BadgeID, command.IdempotencyKey, command.ActorID).Scan(&awardID, &awardedAt); duplicate(err) {
		return AwardReceipt{}, ErrAlreadyAwarded
	} else if err != nil {
		return AwardReceipt{}, err
	}
	if err := createAwardNotification(ctx, tx, command.AccountID, command.ActorID, command.BadgeID, badge.Title); err != nil {
		return AwardReceipt{}, err
	}
	if err := recordAwardAdministration(ctx, tx, command.ActorID, awardID, command.AccountID, command.BadgeID, badge.Type, "identity.account_badge.awarded", "AccountBadgeAwarded"); err != nil {
		return AwardReceipt{}, err
	}
	receipt := AwardReceipt{Award: Award{PublicID: awardID, AccountID: command.AccountID, Badge: badge, Source: "manual", AwardedAt: awardedAt}}
	if err := completeIdempotency(ctx, tx, "identity.account_badge.award", command.IdempotencyKey, receipt); err != nil {
		return AwardReceipt{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return AwardReceipt{}, err
	}
	return receipt, nil
}

func (repository *PostgresRepository) RevokeAward(ctx context.Context, command RevokeAwardCommand) (RevokeAwardReceipt, error) {
	hash, _ := requestHash(struct{ AccountID, AwardID string }{command.AccountID, command.AwardID})
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return RevokeAwardReceipt{}, err
	}
	defer tx.Rollback(context.Background())
	reused, stored, err := reserveIdempotency(ctx, tx, "identity.account_badge.revoke", command.IdempotencyKey, hash, command.ActorID)
	if err != nil {
		return RevokeAwardReceipt{}, err
	}
	if reused {
		var receipt RevokeAwardReceipt
		if err := json.Unmarshal(stored, &receipt); err != nil {
			return RevokeAwardReceipt{}, err
		}
		receipt.Reused = true
		if err := tx.Commit(ctx); err != nil {
			return RevokeAwardReceipt{}, err
		}
		return receipt, nil
	}
	var badgeID, badgeType string
	if err := tx.QueryRow(ctx, `SELECT award.badge_id::text,badge.badge_type FROM identity.account_badges award JOIN identity.badge_definitions badge ON badge.id=award.badge_id WHERE award.id=$1::uuid AND award.account_id=$2::uuid FOR UPDATE`, command.AwardID, command.AccountID).Scan(&badgeID, &badgeType); errors.Is(err, pgx.ErrNoRows) {
		return RevokeAwardReceipt{}, ErrAwardNotFound
	} else if err != nil {
		return RevokeAwardReceipt{}, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM identity.account_badges WHERE id=$1::uuid`, command.AwardID); err != nil {
		return RevokeAwardReceipt{}, err
	}
	if err := recordAwardAdministration(ctx, tx, command.ActorID, command.AwardID, command.AccountID, badgeID, badgeType, "identity.account_badge.revoked", "AccountBadgeRevoked"); err != nil {
		return RevokeAwardReceipt{}, err
	}
	receipt := RevokeAwardReceipt{AwardID: command.AwardID, AccountID: command.AccountID}
	if err := completeIdempotency(ctx, tx, "identity.account_badge.revoke", command.IdempotencyKey, receipt); err != nil {
		return RevokeAwardReceipt{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return RevokeAwardReceipt{}, err
	}
	return receipt, nil
}

const badgeSelect = `SELECT badge.id::text,badge.badge_type,COALESCE(translation.title,''),COALESCE(translation.description,''),badge.image_path,badge.condition_from,badge.condition_to,badge.reward_score,badge.administration_version,(SELECT count(*)::int FROM identity.account_badges award WHERE award.badge_id=badge.id),COALESCE(translation.locale,''),badge.created_at,badge.updated_at
FROM identity.badge_definitions badge LEFT JOIN LATERAL (
 SELECT candidate.locale,candidate.title,candidate.description FROM identity.badge_definition_translations candidate
 WHERE candidate.badge_id=badge.id ORDER BY (candidate.locale=$1) DESC,(candidate.locale='fr') DESC,(candidate.locale='en') DESC,candidate.locale LIMIT 1
) translation ON true`

const badgeSelectColumns = `badge.id::text,badge.badge_type,COALESCE(translation.title,''),COALESCE(translation.description,''),badge.image_path,badge.condition_from,badge.condition_to,badge.reward_score,badge.administration_version,(SELECT count(*)::int FROM identity.account_badges counted WHERE counted.badge_id=badge.id),COALESCE(translation.locale,''),badge.created_at,badge.updated_at`

type rowScanner interface{ Scan(...any) error }
type queryRower interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func findBadge(ctx context.Context, source queryRower, identifier, locale string) (Badge, error) {
	return scanBadge(source.QueryRow(ctx, badgeSelect+` WHERE badge.id=$2::uuid`, locale, identifier))
}
func scanBadge(row rowScanner) (Badge, error) {
	var item Badge
	err := row.Scan(&item.PublicID, &item.Type, &item.Title, &item.Description, &item.ImagePath, &item.ConditionFrom, &item.ConditionTo, &item.RewardScore, &item.Version, &item.AwardCount, &item.TranslationFor, &item.CreatedAt, &item.UpdatedAt)
	return item, err
}
func scanAward(row rowScanner, award *Award) error {
	return row.Scan(&award.PublicID, &award.AccountID, &award.Source, &award.AwardedAt, &award.Badge.PublicID, &award.Badge.Type, &award.Badge.Title, &award.Badge.Description, &award.Badge.ImagePath, &award.Badge.ConditionFrom, &award.Badge.ConditionTo, &award.Badge.RewardScore, &award.Badge.Version, &award.Badge.AwardCount, &award.Badge.TranslationFor, &award.Badge.CreatedAt, &award.Badge.UpdatedAt)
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

func recordAdministration(ctx context.Context, tx pgx.Tx, actorID, badgeID, action, eventType, badgeType string, from, to int64) error {
	changes, _ := json.Marshal(map[string]any{"type": badgeType, "condition_from": from, "condition_to": to})
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes,context) VALUES($1::uuid,$2,'badge_definition',$3,$4::jsonb,'{"contains_private_data":false}'::jsonb)`, actorID, action, badgeID, changes); err != nil {
		return fmt.Errorf("record badge administration audit: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata) VALUES('badge_definition',$1,$2,jsonb_build_object('badge_public_id',$1::text),'{"contains_private_data":false}'::jsonb)`, badgeID, eventType); err != nil {
		return fmt.Errorf("record badge administration event: %w", err)
	}
	return nil
}
func createAwardNotification(ctx context.Context, tx pgx.Tx, accountID, actorID, badgeID, title string) error {
	titleJSON, _ := json.Marshal(map[string]string{"fr": "Nouveau badge attribué", "en": "New badge awarded"})
	bodyJSON, _ := json.Marshal(map[string]string{"fr": "Le badge « " + title + " » a été ajouté à votre profil.", "en": "A new badge was added to your profile."})
	_, err := tx.Exec(ctx, `INSERT INTO platform.notifications(recipient_id,sender_id,sender_type,category,template_code,title_i18n,body_i18n,action_url,resource_type,resource_public_id,data) VALUES($1::uuid,$2::uuid,'administrator','account','account.badge_awarded',$3::jsonb,$4::jsonb,'/panel/certificates/my-achievements','badge_definition',$5::uuid,'{}'::jsonb)`, accountID, actorID, titleJSON, bodyJSON, badgeID)
	return err
}
func recordAwardAdministration(ctx context.Context, tx pgx.Tx, actorID, awardID, accountID, badgeID, badgeType, action, eventType string) error {
	changes, _ := json.Marshal(map[string]string{"account_public_id": accountID, "badge_public_id": badgeID, "type": badgeType})
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes,context) VALUES($1::uuid,$2,'account_badge',$3,$4::jsonb,'{"contains_private_data":false}'::jsonb)`, actorID, action, awardID, changes); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata) VALUES('account_badge',$1,$2,jsonb_build_object('award_public_id',$1::text,'account_public_id',$3::text,'badge_public_id',$4::text),'{"contains_private_data":false}'::jsonb)`, awardID, eventType, accountID, badgeID)
	return err
}
func duplicate(err error) bool {
	var databaseError *pgconn.PgError
	return errors.As(err, &databaseError) && databaseError.Code == "23505"
}
