package configuration

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestImportedPublicConfigurationIsProjectedWithoutPrivateSettings(t *testing.T) {
	databaseURL := os.Getenv("LMS_TEST_POSTGRES_URL")
	if databaseURL == "" {
		t.Skip("LMS_TEST_POSTGRES_URL is not configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var imported bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM configuration.themes WHERE legacy_id IS NOT NULL AND enabled)`).Scan(&imported); err != nil {
		t.Fatal(err)
	}
	if !imported {
		t.Skip("the test database has no imported theme fixture")
	}
	configuration, err := NewPostgresRepository(pool).Public(ctx, "fr")
	if err != nil {
		t.Fatal(err)
	}
	if configuration.Brand.Name != "FAUCON TECH" || configuration.HomeLandingSlug != "faucon-tech-home" || configuration.Theme.LightColors["primary"] != "#0170FF" {
		t.Fatalf("unexpected imported configuration: %#v", configuration)
	}
	raw, err := json.Marshal(configuration)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"api_key", "lms-professional-v2-local", "admin@example.com"} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("private setting leaked: %s", secret)
		}
	}
}
