package notifications

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresRepository struct{ pool *pgxpool.Pool }

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (repository *PostgresRepository) List(ctx context.Context, query Query) (Page, error) {
	page, perPage := normalizePage(query.Page, query.PerPage)
	locale := normalizeLocale(query.Locale)
	status := strings.ToLower(strings.TrimSpace(query.Status))
	if status == "" {
		status = "all"
	}
	rows, err := repository.pool.Query(ctx, `SELECT notification.id::text,notification.category,
COALESCE(notification.title_i18n->>$2,notification.title_i18n->>'fr',notification.title_i18n->>'en','Notification'),
COALESCE(notification.body_i18n->>$2,notification.body_i18n->>'fr',notification.body_i18n->>'en',''),
COALESCE(notification.action_url,''),COALESCE(notification.resource_type,''),COALESCE(notification.resource_public_id,''),
notification.data,(receipt.read_at IS NOT NULL),notification.created_at,count(*) OVER()::int
FROM platform.notifications notification
LEFT JOIN platform.notification_receipts receipt ON receipt.notification_id=notification.id AND receipt.account_id=$1::uuid
WHERE notification.recipient_id=$1::uuid AND notification.deleted_at IS NULL
  AND (notification.expires_at IS NULL OR notification.expires_at>CURRENT_TIMESTAMP)
  AND receipt.dismissed_at IS NULL
  AND ($3='all' OR ($3='unread' AND receipt.read_at IS NULL) OR ($3='read' AND receipt.read_at IS NOT NULL))
ORDER BY (receipt.read_at IS NULL) DESC,notification.created_at DESC,notification.id DESC
LIMIT $4 OFFSET $5`, query.AccountID, locale, status, perPage, (page-1)*perPage)
	if err != nil {
		return Page{}, fmt.Errorf("list notifications: %w", err)
	}
	defer rows.Close()
	items := make([]Item, 0)
	total := 0
	for rows.Next() {
		var item Item
		var data []byte
		var rowTotal int
		if err := rows.Scan(&item.PublicID, &item.Category, &item.Title, &item.Body, &item.ActionURL, &item.Resource.Type, &item.Resource.PublicID, &data, &item.Read, &item.CreatedAt, &rowTotal); err != nil {
			return Page{}, err
		}
		item.Data = map[string]any{}
		_ = json.Unmarshal(data, &item.Data)
		total = rowTotal
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return Page{}, err
	}
	unread, err := repository.UnreadCount(ctx, query.AccountID)
	if err != nil {
		return Page{}, err
	}
	last := (total + perPage - 1) / perPage
	if last < 1 {
		last = 1
	}
	return Page{Items: items, Pagination: PageMeta{CurrentPage: page, PerPage: perPage, Total: total, LastPage: last}, Unread: unread}, nil
}

func (repository *PostgresRepository) UnreadCount(ctx context.Context, accountID string) (int, error) {
	var count int
	err := repository.pool.QueryRow(ctx, `SELECT count(*)::int FROM platform.notifications notification
LEFT JOIN platform.notification_receipts receipt ON receipt.notification_id=notification.id AND receipt.account_id=$1::uuid
WHERE notification.recipient_id=$1::uuid AND notification.deleted_at IS NULL AND (notification.expires_at IS NULL OR notification.expires_at>CURRENT_TIMESTAMP)
AND receipt.read_at IS NULL AND receipt.dismissed_at IS NULL`, accountID).Scan(&count)
	return count, err
}

func (repository *PostgresRepository) MarkRead(ctx context.Context, accountID, notificationID string) (Item, error) {
	resolvedID, err := repository.resolveIdentifier(ctx, accountID, notificationID)
	if err != nil {
		return Item{}, err
	}
	result, err := repository.pool.Exec(ctx, `INSERT INTO platform.notification_receipts(notification_id,account_id,read_at)
SELECT id,$1::uuid,CURRENT_TIMESTAMP FROM platform.notifications WHERE id=$2::uuid AND recipient_id=$1::uuid AND deleted_at IS NULL
ON CONFLICT(notification_id,account_id) DO UPDATE SET read_at=COALESCE(platform.notification_receipts.read_at,CURRENT_TIMESTAMP),updated_at=CURRENT_TIMESTAMP`, accountID, resolvedID)
	if err != nil {
		return Item{}, err
	}
	if result.RowsAffected() == 0 {
		return Item{}, ErrNotFound
	}
	return repository.find(ctx, accountID, resolvedID)
}

func (repository *PostgresRepository) MarkAllRead(ctx context.Context, accountID string) (int64, error) {
	result, err := repository.pool.Exec(ctx, `INSERT INTO platform.notification_receipts(notification_id,account_id,read_at)
SELECT notification.id,$1::uuid,CURRENT_TIMESTAMP FROM platform.notifications notification
LEFT JOIN platform.notification_receipts receipt ON receipt.notification_id=notification.id AND receipt.account_id=$1::uuid
WHERE notification.recipient_id=$1::uuid AND notification.deleted_at IS NULL AND receipt.read_at IS NULL AND receipt.dismissed_at IS NULL
ON CONFLICT(notification_id,account_id) DO UPDATE SET read_at=COALESCE(platform.notification_receipts.read_at,CURRENT_TIMESTAMP),updated_at=CURRENT_TIMESTAMP`, accountID)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected(), nil
}

func (repository *PostgresRepository) Dismiss(ctx context.Context, accountID, notificationID string) error {
	resolvedID, err := repository.resolveIdentifier(ctx, accountID, notificationID)
	if err != nil {
		return err
	}
	result, err := repository.pool.Exec(ctx, `INSERT INTO platform.notification_receipts(notification_id,account_id,read_at,dismissed_at)
SELECT id,$1::uuid,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP FROM platform.notifications WHERE id=$2::uuid AND recipient_id=$1::uuid AND deleted_at IS NULL
ON CONFLICT(notification_id,account_id) DO UPDATE SET read_at=COALESCE(platform.notification_receipts.read_at,CURRENT_TIMESTAMP),dismissed_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP`, accountID, resolvedID)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (repository *PostgresRepository) resolveIdentifier(ctx context.Context, accountID, notificationID string) (string, error) {
	const prefix = "legacy:"
	if !strings.HasPrefix(notificationID, prefix) {
		return notificationID, nil
	}

	legacyID, err := strconv.ParseInt(strings.TrimPrefix(notificationID, prefix), 10, 64)
	if err != nil || legacyID < 1 {
		return "", ErrNotFound
	}

	var publicID string
	err = repository.pool.QueryRow(ctx, `SELECT id::text FROM platform.notifications
WHERE legacy_id=$2 AND recipient_id=$1::uuid AND deleted_at IS NULL`, accountID, legacyID).Scan(&publicID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	return publicID, nil
}

func (repository *PostgresRepository) find(ctx context.Context, accountID, notificationID string) (Item, error) {
	var item Item
	var title, body, data []byte
	err := repository.pool.QueryRow(ctx, `SELECT notification.id::text,notification.category,notification.title_i18n,notification.body_i18n,COALESCE(notification.action_url,''),COALESCE(notification.resource_type,''),COALESCE(notification.resource_public_id,''),notification.data,(receipt.read_at IS NOT NULL),notification.created_at
FROM platform.notifications notification LEFT JOIN platform.notification_receipts receipt ON receipt.notification_id=notification.id AND receipt.account_id=$1::uuid
WHERE notification.id=$2::uuid AND notification.recipient_id=$1::uuid AND notification.deleted_at IS NULL`, accountID, notificationID).Scan(&item.PublicID, &item.Category, &title, &body, &item.ActionURL, &item.Resource.Type, &item.Resource.PublicID, &data, &item.Read, &item.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Item{}, ErrNotFound
	}
	if err != nil {
		return Item{}, err
	}
	var titles, bodies map[string]string
	_ = json.Unmarshal(title, &titles)
	_ = json.Unmarshal(body, &bodies)
	item.Title = firstTranslation(titles)
	item.Body = firstTranslation(bodies)
	item.Data = map[string]any{}
	_ = json.Unmarshal(data, &item.Data)
	return item, nil
}

func firstTranslation(values map[string]string) string {
	for _, key := range []string{"fr", "en"} {
		if value := strings.TrimSpace(values[key]); value != "" {
			return value
		}
	}
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
func normalizePage(page, perPage int) (int, int) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 {
		perPage = 20
	}
	if perPage > 100 {
		perPage = 100
	}
	return page, perPage
}
func normalizeLocale(value string) string {
	value = strings.ToLower(strings.TrimSpace(strings.Split(value, ",")[0]))
	if len(value) >= 2 {
		return value[:2]
	}
	return "fr"
}
