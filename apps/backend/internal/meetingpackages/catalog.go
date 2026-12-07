package meetingpackages

import (
	"context"
	"fmt"
	"strings"
	"time"
)

func (repository *PostgresRepository) Catalog(ctx context.Context, query CatalogQuery) (CatalogPage, error) {
	query.Locale = normalizeCatalogLocale(query.Locale)
	query.Search = strings.TrimSpace(query.Search)
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PerPage < 1 || query.PerPage > 48 {
		query.PerPage = 12
	}
	sortClause := "package.created_at DESC,package.id DESC"
	switch query.Sort {
	case "title":
		sortClause = "lower(COALESCE(translation.title,package.id::text)),package.id"
	case "price_asc":
		sortClause = "effective_price ASC,package.id"
	case "price_desc":
		sortClause = "effective_price DESC,package.id DESC"
	case "popular":
		sortClause = "sales_count DESC,package.created_at DESC,package.id DESC"
	}
	rows, err := repository.pool.Query(ctx, `SELECT package.id::text,COALESCE(translation.title,package.id::text),
COALESCE(package.icon_path,''),creator.id::text,creator.display_name,COALESCE(creator.username,''),COALESCE(profile.avatar_path,''),
package.duration_quantity,package.duration_unit,package.session_count,package.session_duration_minutes,package.currency,
(COALESCE(package.price_minor,0)*(100-COALESCE(package.discount_percent,0))/100)::bigint effective_price,
COALESCE(package.price_minor,0)::bigint,COALESCE(package.discount_percent,0)::int,
(SELECT count(*)::int FROM learning.meeting_package_sales sale WHERE sale.meeting_package_id=package.id) sales_count,
package.created_at,count(*) OVER()::int
FROM learning.meeting_packages package
JOIN identity.accounts creator ON creator.id=package.creator_id
LEFT JOIN identity.account_profiles profile ON profile.account_id=creator.id
LEFT JOIN LATERAL (
  SELECT value.title FROM learning.meeting_package_translations value WHERE value.meeting_package_id=package.id
  ORDER BY (value.locale=$1) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale,value.id LIMIT 1
) translation ON true
WHERE package.enabled AND creator.status='active' AND creator.deleted_at IS NULL
  AND (NOT creator.banned OR creator.banned_from IS NOT NULL AND creator.banned_from>CURRENT_TIMESTAMP OR creator.banned_until IS NOT NULL AND creator.banned_until<=CURRENT_TIMESTAMP)
  AND ($4::text='' OR NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE
       (block.blocker_id=NULLIF($4,'')::uuid AND block.blocked_id=package.creator_id)
       OR (block.blocked_id=NULLIF($4,'')::uuid AND block.blocker_id=package.creator_id)))
  AND ($2='' OR COALESCE(translation.title,'') ILIKE '%'||$2||'%' OR creator.display_name ILIKE '%'||$2||'%'
       OR COALESCE(creator.username,'') ILIKE '%'||$2||'%' OR COALESCE(profile.bio,'') ILIKE '%'||$2||'%'
       OR COALESCE(profile.about,'') ILIKE '%'||$2||'%')
  AND ($3='' OR ($3='free' AND COALESCE(package.price_minor,0)*(100-COALESCE(package.discount_percent,0))/100=0)
       OR ($3='paid' AND COALESCE(package.price_minor,0)*(100-COALESCE(package.discount_percent,0))/100>0))
ORDER BY `+sortClause+` LIMIT $5 OFFSET $6`, query.Locale, query.Search, query.Pricing, query.ViewerID, query.PerPage, (query.Page-1)*query.PerPage)
	if err != nil {
		return CatalogPage{}, fmt.Errorf("list public meeting packages: %w", err)
	}
	defer rows.Close()
	page := CatalogPage{Items: []CatalogPackage{}, Current: query.Page, PerPage: query.PerPage}
	for rows.Next() {
		var item CatalogPackage
		var iconPath, avatarPath string
		var createdAt time.Time
		if err := rows.Scan(&item.PublicID, &item.Title, &iconPath, &item.Creator.PublicID, &item.Creator.Name,
			&item.Creator.Username, &avatarPath, &item.DurationQuantity, &item.DurationUnit, &item.SessionCount,
			&item.SessionDurationMinutes, &item.Currency, &item.PriceMinor, &item.OriginalPriceMinor,
			&item.DiscountPercent, &item.SalesCount, &createdAt, &page.Total); err != nil {
			return CatalogPage{}, fmt.Errorf("scan public meeting package: %w", err)
		}
		item.IconURL = repository.publicAssetURL(iconPath)
		item.Creator.AvatarURL = repository.publicAssetURL(avatarPath)
		if repository.publicWebURL != "" && item.Creator.Username != "" {
			item.Creator.ProfileURL = repository.publicWebURL + "/users/" + item.Creator.Username + "/profile"
		}
		item.CreatedAt = createdAt.UTC().Format(time.RFC3339Nano)
		page.Items = append(page.Items, item)
	}
	if err := rows.Err(); err != nil {
		return CatalogPage{}, err
	}
	page.Last = (page.Total + page.PerPage - 1) / page.PerPage
	if page.Last < 1 {
		page.Last = 1
	}
	return page, nil
}

func normalizeCatalogLocale(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return "fr"
	}
	return value
}
