package regions

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresRepositoryKeepsRegionHierarchyAndLegacyIdentifiers(t *testing.T) {
	databaseURL := os.Getenv("LMS_TEST_POSTGRES_URL")
	if databaseURL == "" {
		t.Skip("LMS_TEST_POSTGRES_URL is not configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	country, province, city, district := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	defer func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.regions WHERE id=ANY($1::uuid[])`, []string{district, city, province, country})
	}()
	if _, err = pool.Exec(ctx, `INSERT INTO platform.regions(id,legacy_id,region_type,title,created_at) VALUES($1::uuid,-4101,'country','Congo Test','2026-01-01T00:00:00Z')`, country); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO platform.regions(id,legacy_id,region_type,title,country_id,created_at) VALUES($1::uuid,-4102,'province','Kongo Central Test',$2::uuid,'2026-01-02T00:00:00Z')`, province, country); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO platform.regions(id,legacy_id,region_type,title,country_id,province_id,created_at) VALUES($1::uuid,-4103,'city','Matadi Test',$2::uuid,$3::uuid,'2026-01-03T00:00:00Z')`, city, country, province); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO platform.regions(id,legacy_id,region_type,title,country_id,province_id,city_id,created_at) VALUES($1::uuid,-4104,'district','Ville Basse Test',$2::uuid,$3::uuid,$4::uuid,'2026-01-04T00:00:00Z')`, district, country, province, city); err != nil {
		t.Fatal(err)
	}
	repository := NewPostgresRepository(pool)
	provinces, err := repository.Provinces(ctx, "-4101")
	if err != nil || len(provinces) != 1 || provinces[0].PublicID != province || provinces[0].CountryLegacyID == nil || *provinces[0].CountryLegacyID != -4101 {
		t.Fatalf("provinces=%#v err=%v", provinces, err)
	}
	cities, err := repository.Cities(ctx, province)
	if err != nil || len(cities) != 1 || cities[0].PublicID != city {
		t.Fatalf("cities=%#v err=%v", cities, err)
	}
	districts, err := repository.Districts(ctx, "-4103")
	if err != nil || len(districts) != 1 || districts[0].PublicID != district || districts[0].CityLegacyID == nil || *districts[0].CityLegacyID != -4103 {
		t.Fatalf("districts=%#v err=%v", districts, err)
	}
}
