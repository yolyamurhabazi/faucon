package meetingpackages

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	platformdatabase "lms.local/platform/internal/platform/database"
)

const (
	createScope = "learning.meeting_package.create"
	updateScope = "learning.meeting_package.update"
	deleteScope = "learning.meeting_package.delete"
)

type PostgresRepository struct {
	pool         *pgxpool.Pool
	publicWebURL string
	accessSecret string
}

type mutationMarker struct {
	resourceID string
	reused     bool
}

type queryer interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

func NewPostgresRepository(pool *pgxpool.Pool, publicWebURL, accessSecret string) *PostgresRepository {
	return &PostgresRepository{pool: pool, publicWebURL: strings.TrimRight(strings.TrimSpace(publicWebURL), "/"), accessSecret: accessSecret}
}

func (repository *PostgresRepository) List(ctx context.Context, actorID, locale string) (Workspace, error) {
	return repository.loadWorkspace(ctx, repository.pool, actorID, locale)
}

func (repository *PostgresRepository) ListSales(ctx context.Context, query SalesQuery) (SalesWorkspace, error) {
	workspace := SalesWorkspace{View: query.View, Items: make([]PackageSale, 0)}
	ownerCondition, counterpartCondition := "package.creator_id=$1::uuid", "sale.learner_id"
	if query.View == PurchasedView {
		ownerCondition, counterpartCondition = "sale.learner_id=$1::uuid", "package.creator_id"
	}
	statusExpression := `(CASE WHEN sale.expires_at<=CURRENT_TIMESTAMP OR NOT EXISTS(
SELECT 1 FROM learning.meeting_package_sessions pending WHERE pending.meeting_package_sale_id=sale.id AND pending.status<>'finished')
THEN 'finished' ELSE 'open' END)`
	sortClause := "sale.paid_at DESC,sale.id DESC"
	switch query.Sort {
	case "paid_amount_asc":
		sortClause = "sale.paid_amount_minor ASC NULLS FIRST,sale.id"
	case "paid_amount_desc":
		sortClause = "sale.paid_amount_minor DESC NULLS LAST,sale.id DESC"
	case "purchase_date_asc":
		sortClause = "sale.paid_at ASC,sale.id"
	case "expiry_date_asc":
		sortClause = "sale.expires_at ASC,sale.id"
	case "expiry_date_desc":
		sortClause = "sale.expires_at DESC,sale.id DESC"
	}
	fromValue, toValue := nullableTime(query.From), nullableTime(query.To)
	baseWhere := ownerCondition + ` AND ($3='' OR translation.title ILIKE '%'||$3||'%' OR counterpart.display_name ILIKE '%'||$3||'%')
AND (NULLIF($4,'')::uuid IS NULL OR package.id=NULLIF($4,'')::uuid) AND ($5='' OR ` + statusExpression + `=$5)
AND ($6::timestamptz IS NULL OR sale.paid_at >= $6::timestamptz) AND ($7::timestamptz IS NULL OR sale.paid_at < $7::timestamptz+INTERVAL '1 day')`
	rows, err := repository.pool.Query(ctx, `SELECT sale.id::text,package.id::text,COALESCE(translation.title,''),counterpart.id::text,
counterpart.display_name,COALESCE(counterpart_profile.avatar_path,''),COALESCE(counterpart.username,''),
session_counts.total,session_counts.finished,session_counts.scheduled,session_counts.unscheduled,sale.session_duration_minutes,
sale.currency,sale.paid_amount_minor,sale.paid_at,sale.expires_at,`+statusExpression+`,count(*) OVER()::int
FROM learning.meeting_package_sales sale JOIN learning.meeting_packages package ON package.id=sale.meeting_package_id
JOIN identity.accounts counterpart ON counterpart.id=`+counterpartCondition+`
LEFT JOIN identity.account_profiles counterpart_profile ON counterpart_profile.account_id=counterpart.id
LEFT JOIN LATERAL (SELECT value.title FROM learning.meeting_package_translations value WHERE value.meeting_package_id=package.id
ORDER BY (value.locale=$2) DESC,(value.locale='en') DESC,(value.locale='fr') DESC,value.locale LIMIT 1) translation ON true
LEFT JOIN LATERAL (SELECT count(session.id)::int total,count(session.id) FILTER(WHERE session.status='finished')::int finished,
count(session.id) FILTER(WHERE session.status<>'finished' AND session.scheduled_at IS NOT NULL)::int scheduled,
count(session.id) FILTER(WHERE session.status<>'finished' AND session.scheduled_at IS NULL)::int unscheduled
FROM learning.meeting_package_sessions session WHERE session.meeting_package_sale_id=sale.id) session_counts ON true
WHERE `+baseWhere+` ORDER BY `+sortClause+` LIMIT $8 OFFSET $9`, query.AccountID, query.Locale, query.Search,
		query.PackageID, query.Status, fromValue, toValue, query.PerPage, (query.Page-1)*query.PerPage)
	if err != nil {
		return SalesWorkspace{}, fmt.Errorf("list meeting package sales: %w", err)
	}
	defer rows.Close()
	total := 0
	for rows.Next() {
		var item PackageSale
		var avatarPath, username string
		var paidAt, expiresAt time.Time
		if err := rows.Scan(&item.PublicID, &item.PackagePublicID, &item.PackageTitle, &item.Counterpart.PublicID,
			&item.Counterpart.Name, &avatarPath, &username, &item.SessionCount, &item.FinishedSessions, &item.ScheduledSessions,
			&item.UnscheduledSessions, &item.SessionDurationMinutes, &item.Currency, &item.PaidAmountMinor, &paidAt, &expiresAt,
			&item.Status, &total); err != nil {
			return SalesWorkspace{}, fmt.Errorf("scan meeting package sale: %w", err)
		}
		item.Counterpart.AvatarURL = repository.publicAssetURL(avatarPath)
		if repository.publicWebURL != "" && username != "" {
			item.Counterpart.ProfileURL = repository.publicWebURL + "/users/" + username + "/profile"
		}
		item.PaidAt, item.ExpiresAt = paidAt.UTC().Format(time.RFC3339Nano), expiresAt.UTC().Format(time.RFC3339Nano)
		item.SessionsURL = "/panel/meetings/" + query.View + "-packages/" + item.PublicID + "/sessions"
		workspace.Items = append(workspace.Items, item)
	}
	if err := rows.Err(); err != nil {
		return SalesWorkspace{}, err
	}
	workspace.Page = SalesPage{Current: query.Page, PerPage: query.PerPage, Total: total, Last: (total + query.PerPage - 1) / query.PerPage}
	if workspace.Page.Last == 0 {
		workspace.Page.Last = 1
	}
	if err := repository.pool.QueryRow(ctx, `SELECT count(*)::int,
count(*) FILTER(WHERE `+statusExpression+`='open')::int,count(*) FILTER(WHERE `+statusExpression+`='finished')::int,
COALESCE(sum(COALESCE(sale.paid_amount_minor,0)),0)::bigint,
CASE WHEN count(*)=0 THEN '' WHEN count(DISTINCT sale.currency)=1 THEN min(sale.currency) ELSE 'MIX' END,
COALESCE(sum(sale.session_duration_minutes*(SELECT count(*) FROM learning.meeting_package_sessions session WHERE session.meeting_package_sale_id=sale.id)),0)::int
FROM learning.meeting_package_sales sale JOIN learning.meeting_packages package ON package.id=sale.meeting_package_id
WHERE `+ownerCondition, query.AccountID).Scan(&workspace.Summary.Total, &workspace.Summary.Open, &workspace.Summary.Finished,
		&workspace.Summary.PaidTotalMinor, &workspace.Summary.Currency, &workspace.Summary.TotalDurationMinutes); err != nil {
		return SalesWorkspace{}, fmt.Errorf("summarize meeting package sales: %w", err)
	}
	return workspace, nil
}

func nullableTime(value *time.Time) any {
	if value == nil {
		return nil
	}
	return *value
}

func (repository *PostgresRepository) publicAssetURL(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		return path
	}
	if repository.publicWebURL == "" {
		return ""
	}
	return repository.publicWebURL + "/" + strings.TrimLeft(path, "/")
}

func (repository *PostgresRepository) Create(ctx context.Context, command UpsertCommand) (MutationResult, error) {
	return repository.upsert(ctx, createScope, "created", "MeetingPackageCreated", command, true)
}

func (repository *PostgresRepository) Update(ctx context.Context, command UpsertCommand) (MutationResult, error) {
	return repository.upsert(ctx, updateScope, "updated", "MeetingPackageUpdated", command, false)
}

func (repository *PostgresRepository) upsert(ctx context.Context, scope, action, eventType string, command UpsertCommand, create bool) (MutationResult, error) {
	hash, err := hashCommand(command)
	if err != nil {
		return MutationResult{}, err
	}
	marker, err := platformdatabase.RetrySerializable(ctx, func() (mutationMarker, error) {
		tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
		if err != nil {
			return mutationMarker{}, err
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		reused, resourceID, err := reserveIdempotency(ctx, tx, scope, command.IdempotencyKey, hash, command.ActorID)
		if err != nil {
			return mutationMarker{}, err
		}
		if reused {
			if err := tx.Commit(ctx); err != nil {
				return mutationMarker{}, err
			}
			return mutationMarker{resourceID: resourceID, reused: true}, nil
		}
		if create {
			command.PackageID = uuid.NewString()
		}

		if create {
			_, err = tx.Exec(ctx, `INSERT INTO learning.meeting_packages(
id,creator_id,icon_path,duration_quantity,duration_unit,session_count,session_duration_minutes,currency,
price_minor,discount_percent,enabled,created_at,updated_at)
VALUES($1::uuid,$2::uuid,NULLIF($3,''),$4,$5,$6,$7,$8,$9,$10,$11,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`,
				command.PackageID, command.ActorID, command.IconPath, command.DurationQuantity, command.DurationUnit,
				command.SessionCount, command.SessionDurationMinutes, command.Currency, command.PriceMinor, command.DiscountPercent, command.Enabled)
		} else {
			result, updateErr := tx.Exec(ctx, `UPDATE learning.meeting_packages SET icon_path=NULLIF($3,''),duration_quantity=$4,
duration_unit=$5,session_count=$6,session_duration_minutes=$7,currency=$8,price_minor=$9,discount_percent=$10,
enabled=$11,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid AND creator_id=$2::uuid`, command.PackageID, command.ActorID,
				command.IconPath, command.DurationQuantity, command.DurationUnit, command.SessionCount, command.SessionDurationMinutes,
				command.Currency, command.PriceMinor, command.DiscountPercent, command.Enabled)
			err = updateErr
			if err == nil && result.RowsAffected() == 0 {
				return mutationMarker{}, ErrNotFound
			}
		}
		if err != nil {
			return mutationMarker{}, fmt.Errorf("persist meeting package: %w", err)
		}
		_, err = tx.Exec(ctx, `INSERT INTO learning.meeting_package_translations(id,meeting_package_id,locale,title)
VALUES($1::uuid,$2::uuid,$3,$4) ON CONFLICT(meeting_package_id,locale) DO UPDATE SET title=EXCLUDED.title`,
			uuid.NewString(), command.PackageID, command.Locale, command.Title)
		if err != nil {
			return mutationMarker{}, fmt.Errorf("persist meeting package translation: %w", err)
		}
		if err := recordChange(ctx, tx, command.ActorID, command.PackageID, "learning.meeting_package."+action, eventType); err != nil {
			return mutationMarker{}, err
		}
		if err := completeIdempotency(ctx, tx, scope, command.IdempotencyKey, command.PackageID); err != nil {
			return mutationMarker{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return mutationMarker{}, err
		}
		return mutationMarker{resourceID: command.PackageID}, nil
	})
	if err != nil {
		return MutationResult{}, err
	}
	item, err := repository.loadOne(ctx, marker.resourceID, command.ActorID, command.Locale)
	if err != nil {
		return MutationResult{}, err
	}
	return MutationResult{Package: &item, Reused: marker.reused}, nil
}

func (repository *PostgresRepository) Delete(ctx context.Context, command DeleteCommand) (MutationResult, error) {
	hash, err := hashCommand(command)
	if err != nil {
		return MutationResult{}, err
	}
	marker, err := platformdatabase.RetrySerializable(ctx, func() (mutationMarker, error) {
		tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
		if err != nil {
			return mutationMarker{}, err
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		reused, resourceID, err := reserveIdempotency(ctx, tx, deleteScope, command.IdempotencyKey, hash, command.ActorID)
		if err != nil {
			return mutationMarker{}, err
		}
		if reused {
			if err := tx.Commit(ctx); err != nil {
				return mutationMarker{}, err
			}
			return mutationMarker{resourceID: resourceID, reused: true}, nil
		}
		result, err := tx.Exec(ctx, `DELETE FROM learning.meeting_packages WHERE id=$1::uuid AND creator_id=$2::uuid`, command.PackageID, command.ActorID)
		if err != nil {
			var postgresError *pgconn.PgError
			if errors.As(err, &postgresError) && (postgresError.Code == "23503" || postgresError.Code == "23001") {
				return mutationMarker{}, ErrAlreadySold
			}
			return mutationMarker{}, err
		}
		if result.RowsAffected() == 0 {
			return mutationMarker{}, ErrNotFound
		}
		if err := recordChange(ctx, tx, command.ActorID, command.PackageID, "learning.meeting_package.deleted", "MeetingPackageDeleted"); err != nil {
			return mutationMarker{}, err
		}
		if err := completeIdempotency(ctx, tx, deleteScope, command.IdempotencyKey, command.PackageID); err != nil {
			return mutationMarker{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return mutationMarker{}, err
		}
		return mutationMarker{resourceID: command.PackageID}, nil
	})
	if err != nil {
		return MutationResult{}, err
	}
	return MutationResult{Deleted: true, Reused: marker.reused}, nil
}

func (repository *PostgresRepository) loadWorkspace(ctx context.Context, database queryer, actorID, locale string) (Workspace, error) {
	workspace := Workspace{Items: make([]Package, 0)}
	rows, err := database.Query(ctx, packageSelect+` WHERE package.creator_id=$1::uuid ORDER BY package.created_at DESC,package.id DESC`, actorID, locale)
	if err != nil {
		return Workspace{}, fmt.Errorf("list meeting packages: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		item, err := repository.scanPackage(rows)
		if err != nil {
			return Workspace{}, err
		}
		workspace.Items = append(workspace.Items, item)
		workspace.Summary.Total++
		workspace.Summary.TotalSales += item.SalesCount
		workspace.Summary.TotalSessions += item.SessionCount
		if item.Enabled {
			workspace.Summary.Enabled++
		}
	}
	return workspace, rows.Err()
}

func (repository *PostgresRepository) loadOne(ctx context.Context, packageID, actorID, locale string) (Package, error) {
	selectOne := strings.ReplaceAll(packageSelect, "$2", "$3")
	item, err := repository.scanPackage(repository.pool.QueryRow(ctx, selectOne+` WHERE package.id=$1::uuid AND package.creator_id=$2::uuid`, packageID, actorID, locale))
	if errors.Is(err, pgx.ErrNoRows) {
		return Package{}, ErrNotFound
	}
	return item, err
}

const packageSelect = `SELECT package.id::text,COALESCE(translation.title,''),COALESCE(translation.locale,$2),COALESCE(package.icon_path,''),
package.duration_quantity,package.duration_unit,package.session_count,package.session_duration_minutes,package.currency,
package.price_minor,package.discount_percent,CASE WHEN package.price_minor IS NULL THEN NULL
ELSE package.price_minor-(package.price_minor*COALESCE(package.discount_percent,0)/100) END,package.enabled,
(SELECT count(*)::int FROM learning.meeting_package_sales sale WHERE sale.meeting_package_id=package.id),package.created_at,package.updated_at
FROM learning.meeting_packages package
LEFT JOIN LATERAL (SELECT value.title,value.locale FROM learning.meeting_package_translations value WHERE value.meeting_package_id=package.id
ORDER BY (value.locale=$2) DESC,(value.locale='en') DESC,(value.locale='fr') DESC,value.locale LIMIT 1) translation ON true`

type rowScanner interface{ Scan(...any) error }

func (repository *PostgresRepository) scanPackage(row rowScanner) (Package, error) {
	var item Package
	var iconPath string
	var createdAt, updatedAt time.Time
	err := row.Scan(&item.PublicID, &item.Title, &item.Locale, &iconPath, &item.DurationQuantity, &item.DurationUnit,
		&item.SessionCount, &item.SessionDurationMinutes, &item.Currency, &item.PriceMinor, &item.DiscountPercent,
		&item.DiscountedPriceMinor, &item.Enabled, &item.SalesCount, &createdAt, &updatedAt)
	if err != nil {
		return Package{}, err
	}
	item.CreatedAt, item.UpdatedAt = createdAt.UTC().Format(time.RFC3339Nano), updatedAt.UTC().Format(time.RFC3339Nano)
	if iconPath != "" {
		if strings.HasPrefix(iconPath, "http://") || strings.HasPrefix(iconPath, "https://") {
			item.IconURL = iconPath
		} else if repository.publicWebURL != "" {
			item.IconURL = repository.publicWebURL + "/" + strings.TrimLeft(iconPath, "/")
		}
	}
	return item, nil
}

func hashCommand(value any) (string, error) {
	payload, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(payload)
	return hex.EncodeToString(digest[:]), nil
}

func reserveIdempotency(ctx context.Context, tx pgx.Tx, scope, key, hash, actorID string) (bool, string, error) {
	result, err := tx.Exec(ctx, `INSERT INTO platform.idempotency_keys(scope,idempotency_key,request_hash,owner_public_id,expires_at)
VALUES($1,$2,$3,$4::uuid,CURRENT_TIMESTAMP+INTERVAL '24 hours') ON CONFLICT DO NOTHING`, scope, key, hash, actorID)
	if err != nil {
		return false, "", err
	}
	if result.RowsAffected() == 1 {
		return false, "", nil
	}
	var storedHash, ownerID string
	var completedAt *time.Time
	var responseBody []byte
	if err := tx.QueryRow(ctx, `SELECT request_hash,COALESCE(owner_public_id::text,''),completed_at,COALESCE(response_body,'{}'::jsonb)
FROM platform.idempotency_keys WHERE scope=$1 AND idempotency_key=$2 FOR UPDATE`, scope, key).Scan(&storedHash, &ownerID, &completedAt, &responseBody); err != nil {
		return false, "", err
	}
	if storedHash != hash || ownerID != actorID || completedAt == nil {
		return false, "", ErrIdempotencyConflict
	}
	var response struct {
		ResourceID string `json:"resource_public_id"`
	}
	if err := json.Unmarshal(responseBody, &response); err != nil || response.ResourceID == "" {
		return false, "", ErrIdempotencyConflict
	}
	return true, response.ResourceID, nil
}

func completeIdempotency(ctx context.Context, tx pgx.Tx, scope, key, resourceID string) error {
	body, _ := json.Marshal(map[string]string{"resource_public_id": resourceID})
	_, err := tx.Exec(ctx, `UPDATE platform.idempotency_keys SET response_status=200,response_body=$3::jsonb,completed_at=CURRENT_TIMESTAMP
WHERE scope=$1 AND idempotency_key=$2`, scope, key, body)
	return err
}

func recordChange(ctx context.Context, tx pgx.Tx, actorID, resourceID, action, eventType string) error {
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes)
VALUES($1::uuid,$2,'meeting_package',$3,'{}'::jsonb)`, actorID, action, resourceID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata)
VALUES('meeting_package',$1::text,$2::text,jsonb_build_object('resource_public_id',$1::text,'actor_public_id',$3::text),'{"contains_private_data":false}'::jsonb)`, resourceID, eventType, actorID)
	return err
}
