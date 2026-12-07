package landings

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

func (repository *PostgresRepository) Find(ctx context.Context, slug, locale string) (Landing, error) {
	var landing Landing
	err := repository.pool.QueryRow(ctx, `SELECT landing.id::text,landing.slug,COALESCE(value.title,landing.slug),COALESCE(landing.preview_image,''),landing.created_at,landing.updated_at
FROM content.landings landing
LEFT JOIN LATERAL(SELECT translation.title FROM content.landing_translations translation WHERE translation.landing_id=landing.id ORDER BY (translation.locale=$2) DESC,(translation.locale='fr') DESC,(translation.locale='en') DESC,translation.locale LIMIT 1) value ON true
WHERE landing.slug=$1 AND landing.enabled`, slug, normalizeLocale(locale)).Scan(&landing.PublicID, &landing.Slug, &landing.Title, &landing.PreviewImage, &landing.CreatedAt, &landing.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Landing{}, ErrNotFound
	}
	if err != nil {
		return Landing{}, fmt.Errorf("query landing: %w", err)
	}
	rows, err := repository.pool.Query(ctx, `SELECT component.id::text,component.component_key,component.category,component.position,COALESCE(component.preview_image,''),COALESCE(value.content,'{}'::jsonb)
FROM content.landing_components component
LEFT JOIN LATERAL(SELECT translation.content FROM content.landing_component_translations translation WHERE translation.landing_component_id=component.id ORDER BY (translation.locale=$2) DESC,(translation.locale='fr') DESC,(translation.locale='en') DESC,translation.locale LIMIT 1) value ON true
WHERE component.landing_id=$1::uuid AND component.enabled ORDER BY component.position,component.id`, landing.PublicID, normalizeLocale(locale))
	if err != nil {
		return Landing{}, fmt.Errorf("query landing components: %w", err)
	}
	defer rows.Close()
	landing.Components = []Component{}
	for rows.Next() {
		var item Component
		var raw []byte
		if err := rows.Scan(&item.PublicID, &item.Key, &item.Category, &item.Position, &item.PreviewImage, &raw); err != nil {
			return Landing{}, fmt.Errorf("scan landing component: %w", err)
		}
		item.Content = map[string]any{}
		if err := json.Unmarshal(raw, &item.Content); err != nil {
			return Landing{}, fmt.Errorf("decode landing component: %w", err)
		}
		if err := repository.enrich(ctx, &item); err != nil {
			return Landing{}, err
		}
		landing.Components = append(landing.Components, item)
	}
	if err := rows.Err(); err != nil {
		return Landing{}, fmt.Errorf("iterate landing components: %w", err)
	}
	landing.CanonicalPath = "/landings/" + landing.Slug
	return landing, nil
}

func (repository *PostgresRepository) enrich(ctx context.Context, component *Component) error {
	switch component.Key {
	case "statistics":
		values, _ := component.Content["statistics"].([]any)
		for _, value := range values {
			statistic, ok := value.(map[string]any)
			if !ok {
				continue
			}
			resolved, err := repository.resolveStatistic(ctx, statistic)
			if err != nil {
				return err
			}
			statistic["resolved_value"] = resolved
		}
	case "instructors":
		values, _ := component.Content["specific_instructors"].([]any)
		ids := []int64{}
		for _, value := range values {
			entry, ok := value.(map[string]any)
			if !ok {
				continue
			}
			if id, ok := integer(entry["instructor_id"]); ok {
				ids = append(ids, id)
			}
		}
		people, err := repository.people(ctx, ids)
		if err != nil {
			return err
		}
		component.People = people
	}
	return nil
}

func (repository *PostgresRepository) people(ctx context.Context, legacyIDs []int64) ([]Person, error) {
	people := []Person{}
	for _, legacyID := range legacyIDs {
		var person Person
		err := repository.pool.QueryRow(ctx, `SELECT account.id::text,account.display_name,COALESCE(account.username::text,''),COALESCE(profile.avatar_path,''),COALESCE(profile.headline,'')
FROM identity.accounts account
JOIN identity.account_roles account_role ON account_role.account_id=account.id
JOIN identity.roles role ON role.id=account_role.role_id AND role.code='teacher'
LEFT JOIN identity.account_profiles profile ON profile.account_id=account.id
WHERE account.legacy_id=$1 AND account.status='active' AND account.deleted_at IS NULL LIMIT 1`, legacyID).Scan(&person.PublicID, &person.DisplayName, &person.Username, &person.Avatar, &person.Headline)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("query landing instructor: %w", err)
		}
		people = append(people, person)
	}
	return people, nil
}

func (repository *PostgresRepository) resolveStatistic(ctx context.Context, statistic map[string]any) (any, error) {
	dataType := stringValue(statistic["data_type"])
	if dataType == "manual" {
		return statistic["manual_data"], nil
	}
	if dataType != "real" && dataType != "semi_real" {
		return 0, nil
	}
	queries := map[string]string{
		"number_of_instructors":      `SELECT count(DISTINCT account.id)::bigint FROM identity.accounts account JOIN identity.account_roles membership ON membership.account_id=account.id JOIN identity.roles role ON role.id=membership.role_id WHERE role.code='teacher' AND account.status='active' AND account.deleted_at IS NULL`,
		"number_of_students":         `SELECT count(DISTINCT account.id)::bigint FROM identity.accounts account JOIN identity.account_roles membership ON membership.account_id=account.id JOIN identity.roles role ON role.id=membership.role_id WHERE role.code='user' AND account.status='active' AND account.deleted_at IS NULL`,
		"number_of_organizations":    `SELECT count(DISTINCT account.id)::bigint FROM identity.accounts account JOIN identity.account_roles membership ON membership.account_id=account.id JOIN identity.roles role ON role.id=membership.role_id WHERE role.code='organization' AND account.status='active' AND account.deleted_at IS NULL`,
		"number_of_all_users":        `SELECT count(DISTINCT account.id)::bigint FROM identity.accounts account WHERE account.status='active' AND account.deleted_at IS NULL AND NOT EXISTS(SELECT 1 FROM identity.account_roles membership JOIN identity.roles role ON role.id=membership.role_id WHERE membership.account_id=account.id AND role.is_administrator)`,
		"number_of_video_courses":    `SELECT count(*)::bigint FROM learning.courses WHERE status='active' AND type='course' AND deleted_at IS NULL`,
		"number_of_live_courses":     `SELECT count(*)::bigint FROM learning.courses WHERE status='active' AND type='webinar' AND deleted_at IS NULL`,
		"number_of_text_courses":     `SELECT count(*)::bigint FROM learning.courses WHERE status='active' AND type='text_lesson' AND deleted_at IS NULL`,
		"number_of_courses":          `SELECT count(*)::bigint FROM learning.courses WHERE status='active' AND deleted_at IS NULL`,
		"number_of_bundles":          `SELECT count(*)::bigint FROM learning.bundles WHERE status='active' AND deleted_at IS NULL`,
		"number_of_store_products":   `SELECT count(*)::bigint FROM commerce.products WHERE status='active' AND deleted_at IS NULL`,
		"number_of_upcoming_courses": `SELECT count(*)::bigint FROM learning.upcoming_courses WHERE status='active' AND deleted_at IS NULL`,
		"number_of_sales":            `SELECT count(*)::bigint FROM commerce.sales WHERE status='active'`,
		"sales_amount":               `SELECT COALESCE(sum(total_minor),0)::bigint FROM commerce.sales WHERE status='active'`,
	}
	query, exists := queries[stringValue(statistic["data_source"])]
	if !exists {
		return 0, nil
	}
	var value int64
	if err := repository.pool.QueryRow(ctx, query).Scan(&value); err != nil {
		return nil, fmt.Errorf("resolve landing statistic: %w", err)
	}
	if dataType == "semi_real" {
		if start, ok := integer(statistic["start_from"]); ok {
			value += start
		}
	}
	return value, nil
}

func normalizeLocale(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if index := strings.IndexAny(value, ",;"); index >= 0 {
		value = value[:index]
	}
	if index := strings.Index(value, "-"); index >= 0 {
		value = value[:index]
	}
	if value == "" || len(value) > 16 {
		return "fr"
	}
	return value
}

func stringValue(value any) string { return strings.TrimSpace(fmt.Sprint(value)) }

func integer(value any) (int64, bool) {
	switch typed := value.(type) {
	case float64:
		return int64(typed), typed == float64(int64(typed))
	case int64:
		return typed, true
	case json.Number:
		parsed, err := typed.Int64()
		return parsed, err == nil
	default:
		parsed, err := strconv.ParseInt(strings.TrimSpace(fmt.Sprint(value)), 10, 64)
		return parsed, err == nil
	}
}
