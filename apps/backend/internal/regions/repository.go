package regions

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresRepository struct{ pool *pgxpool.Pool }

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (repository *PostgresRepository) Countries(ctx context.Context) ([]Region, error) {
	return repository.list(ctx, "country", "", "")
}

func (repository *PostgresRepository) Provinces(ctx context.Context, country string) ([]Region, error) {
	return repository.list(ctx, "province", "country", country)
}

func (repository *PostgresRepository) Cities(ctx context.Context, province string) ([]Region, error) {
	return repository.list(ctx, "city", "province", province)
}

func (repository *PostgresRepository) Districts(ctx context.Context, city string) ([]Region, error) {
	return repository.list(ctx, "district", "city", city)
}

func (repository *PostgresRepository) list(ctx context.Context, regionType, parentType, identifier string) ([]Region, error) {
	parentJoin, parentWhere := "", ""
	arguments := []any{regionType}
	if parentType != "" {
		parentJoin = " JOIN platform.regions parent ON parent.id=region." + parentType + "_id"
		parentWhere = " AND (parent.id::text=$2 OR parent.legacy_id::text=$2)"
		arguments = append(arguments, identifier)
	}
	rows, err := repository.pool.Query(ctx, `
SELECT region.id::text,region.legacy_id,region.region_type,region.title,
       COALESCE(country.id::text,''),country.legacy_id,
       COALESCE(province.id::text,''),province.legacy_id,
       COALESCE(city.id::text,''),city.legacy_id,
       COALESCE(region.geo_center::text,''),region.created_at
FROM platform.regions region`+parentJoin+`
LEFT JOIN platform.regions country ON country.id=region.country_id
LEFT JOIN platform.regions province ON province.id=region.province_id
LEFT JOIN platform.regions city ON city.id=region.city_id
WHERE region.region_type=$1`+parentWhere+`
ORDER BY region.created_at DESC,region.id DESC`, arguments...)
	if err != nil {
		return nil, fmt.Errorf("query %s regions: %w", regionType, err)
	}
	defer rows.Close()
	items := []Region{}
	for rows.Next() {
		var item Region
		var createdAt time.Time
		if err := rows.Scan(&item.PublicID, &item.LegacyID, &item.Type, &item.Title, &item.CountryID, &item.CountryLegacyID, &item.ProvinceID, &item.ProvinceLegacyID, &item.CityID, &item.CityLegacyID, &item.GeoCenter, &createdAt); err != nil {
			return nil, fmt.Errorf("scan %s region: %w", regionType, err)
		}
		item.CreatedAt = createdAt.UTC().Format(time.RFC3339)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate %s regions: %w", regionType, err)
	}
	return items, nil
}
