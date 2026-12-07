package configuration

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAdministrativeConfigurationUpdateIsVersionedAuditedAndIdempotent(t *testing.T) {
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
	var actorID string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM identity.accounts WHERE deleted_at IS NULL ORDER BY created_at,id LIMIT 1`).Scan(&actorID); err != nil {
		t.Skipf("the test database has no account fixture: %v", err)
	}
	repository := NewPostgresRepository(pool)
	original, err := repository.Admin(ctx, "fr")
	if err != nil {
		t.Fatal(err)
	}
	first := commandFromAdmin(original, actorID, uuid.NewString())
	first.Brand.Name = "FAUCON TECH QA"
	updated, err := repository.Update(ctx, first, "fr")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		current, loadErr := repository.Admin(context.Background(), "fr")
		if loadErr != nil {
			t.Errorf("load configuration for restoration: %v", loadErr)
			return
		}
		restore := commandFromAdmin(original, actorID, uuid.NewString())
		restore.ExpectedVersion = current.Version
		if _, restoreErr := repository.Update(context.Background(), restore, "fr"); restoreErr != nil {
			t.Errorf("restore imported configuration: %v", restoreErr)
		}
	}()
	if updated.Version != original.Version+1 || updated.Configuration.Brand.Name != "FAUCON TECH QA" || updated.Reused {
		t.Fatalf("unexpected update receipt: %#v", updated)
	}
	replayed, err := repository.Update(ctx, first, "fr")
	if err != nil || !replayed.Reused || replayed.Version != updated.Version {
		t.Fatalf("idempotent replay=%#v err=%v", replayed, err)
	}
	stale := commandFromAdmin(updated, actorID, uuid.NewString())
	stale.ExpectedVersion = original.Version
	if _, err := repository.Update(ctx, stale, "fr"); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("stale update error=%v", err)
	}
	var audits, events int
	if err := pool.QueryRow(ctx, `SELECT
 (SELECT count(*)::int FROM platform.audit_events WHERE actor_public_id=$1::uuid AND action='configuration.public.updated' AND resource_public_id='singleton'),
 (SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='public_configuration' AND aggregate_id='singleton' AND event_type='PublicConfigurationUpdated')`, actorID).Scan(&audits, &events); err != nil {
		t.Fatal(err)
	}
	if audits < 1 || events < 1 {
		t.Fatalf("audit=%d outbox=%d", audits, events)
	}
}

func commandFromAdmin(source AdminConfiguration, actorID, key string) UpdateCommand {
	configuration := source.Configuration
	return UpdateCommand{
		ActorID: actorID, IdempotencyKey: key, ExpectedVersion: source.Version,
		Brand: configuration.Brand, DefaultColorMode: configuration.Theme.DefaultColorMode,
		LightColors: configuration.Theme.LightColors, DarkColors: configuration.Theme.DarkColors,
		Navigation: configuration.Navigation, Footer: configuration.Footer, Features: configuration.Features,
		HomeLandingSlug: configuration.HomeLandingSlug,
	}
}
