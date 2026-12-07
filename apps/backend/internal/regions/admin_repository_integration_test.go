package regions

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestRegionAdministrationLifecycle(t *testing.T) {
	databaseURL := os.Getenv("LMS_TEST_POSTGRES_URL")
	if databaseURL == "" {
		t.Skip("LMS_TEST_POSTGRES_URL is not configured")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	actorID, marker := uuid.NewString(), uuid.NewString()[:8]
	ids := make([]string, 0, 5)
	if _, err = pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES($1::uuid,$2,'QA Region Administrator','active',true)`, actorID, "region-admin-"+marker+"@example.test"); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO identity.account_credentials(account_id,auth_version) VALUES($1::uuid,1)`, actorID); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.regions WHERE id=ANY($1::uuid[])`, reversed(ids))
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.audit_events WHERE actor_public_id=$1::uuid AND resource_type='region'`, actorID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.outbox_events WHERE aggregate_type='region' AND aggregate_id=ANY($1::text[])`, ids)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.idempotency_keys WHERE owner_public_id=$1::uuid`, actorID)
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.accounts WHERE id=$1::uuid`, actorID)
	}()

	repository := NewPostgresRepository(pool)
	create := func(input AdminRegionInput) AdminMutationReceipt {
		receipt, createErr := repository.CreateAdmin(ctx, AdminCreateCommand{ActorID: actorID, IdempotencyKey: uuid.NewString(), Input: input})
		if createErr != nil {
			t.Fatal(createErr)
		}
		ids = append(ids, receipt.Region.PublicID)
		return receipt
	}

	countryInput := AdminRegionInput{Type: "country", Title: "Congo " + marker, Latitude: -4.0383, Longitude: 21.7587}
	createKey := uuid.NewString()
	country, err := repository.CreateAdmin(ctx, AdminCreateCommand{ActorID: actorID, IdempotencyKey: createKey, Input: countryInput})
	if err != nil {
		t.Fatal(err)
	}
	ids = append(ids, country.Region.PublicID)
	if country.Region.Version != 1 || country.Region.Type != "country" || country.Region.Latitude == nil {
		t.Fatalf("unexpected country: %#v", country.Region)
	}
	replay, err := repository.CreateAdmin(ctx, AdminCreateCommand{ActorID: actorID, IdempotencyKey: createKey, Input: countryInput})
	if err != nil || !replay.Reused || replay.Region.PublicID != country.Region.PublicID {
		t.Fatalf("expected exact create replay: %#v %v", replay, err)
	}
	if _, err = repository.CreateAdmin(ctx, AdminCreateCommand{ActorID: actorID, IdempotencyKey: createKey, Input: AdminRegionInput{Type: "country", Title: "Other", Latitude: 0, Longitude: 0}}); !errors.Is(err, ErrAdminIdempotencyConflict) {
		t.Fatalf("expected idempotency conflict, got %v", err)
	}

	province := create(AdminRegionInput{Type: "province", Title: "Kongo Central " + marker, CountryID: country.Region.PublicID, Latitude: -5.9023, Longitude: 14.7659})
	city := create(AdminRegionInput{Type: "city", Title: "Matadi " + marker, CountryID: country.Region.PublicID, ProvinceID: province.Region.PublicID, Latitude: -5.817, Longitude: 13.45})
	district := create(AdminRegionInput{Type: "district", Title: "Ville Basse " + marker, CountryID: country.Region.PublicID, ProvinceID: province.Region.PublicID, CityID: city.Region.PublicID, Latitude: -5.82, Longitude: 13.46})
	secondCountry := create(AdminRegionInput{Type: "country", Title: "Angola " + marker, Latitude: -11.2, Longitude: 17.87})

	if _, err = repository.CreateAdmin(ctx, AdminCreateCommand{ActorID: actorID, IdempotencyKey: uuid.NewString(), Input: AdminRegionInput{Type: "city", Title: "Hierarchy error", CountryID: secondCountry.Region.PublicID, ProvinceID: province.Region.PublicID, Latitude: 0, Longitude: 0}}); !errors.Is(err, ErrAdminInvalidHierarchy) {
		t.Fatalf("expected hierarchy rejection, got %v", err)
	}
	page, err := repository.ListAdmin(ctx, AdminQuery{Type: "city", Search: marker, Page: 1, PerPage: 20})
	if err != nil || len(page.Items) != 1 || page.Items[0].PublicID != city.Region.PublicID || page.Items[0].CountryTitle != country.Region.Title {
		t.Fatalf("unexpected city page: %#v %v", page, err)
	}
	loaded, err := repository.FindAdmin(ctx, district.Region.PublicID)
	if err != nil || loaded.CityID != city.Region.PublicID || loaded.ProvinceID != province.Region.PublicID {
		t.Fatalf("unexpected district detail: %#v %v", loaded, err)
	}

	updatedInput := AdminRegionInput{Type: "district", Title: "Ville Haute " + marker, CountryID: country.Region.PublicID, ProvinceID: province.Region.PublicID, CityID: city.Region.PublicID, Latitude: -5.81, Longitude: 13.47}
	updateKey := uuid.NewString()
	updated, err := repository.UpdateAdmin(ctx, AdminUpdateCommand{ActorID: actorID, RegionID: district.Region.PublicID, IdempotencyKey: updateKey, ExpectedVersion: 1, Input: updatedInput})
	if err != nil || updated.Region.Version != 2 || updated.Region.Title != updatedInput.Title {
		t.Fatalf("unexpected update: %#v %v", updated, err)
	}
	updateReplay, err := repository.UpdateAdmin(ctx, AdminUpdateCommand{ActorID: actorID, RegionID: district.Region.PublicID, IdempotencyKey: updateKey, ExpectedVersion: 1, Input: updatedInput})
	if err != nil || !updateReplay.Reused || updateReplay.Region.Version != 2 {
		t.Fatalf("expected update replay: %#v %v", updateReplay, err)
	}
	if _, err = repository.UpdateAdmin(ctx, AdminUpdateCommand{ActorID: actorID, RegionID: district.Region.PublicID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 1, Input: updatedInput}); !errors.Is(err, ErrAdminVersionConflict) {
		t.Fatalf("expected stale version rejection, got %v", err)
	}
	if _, err = repository.DeleteAdmin(ctx, AdminDeleteCommand{ActorID: actorID, RegionID: country.Region.PublicID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 1}); !errors.Is(err, ErrAdminRegionInUse) {
		t.Fatalf("expected dependent country protection, got %v", err)
	}

	deleteKey := uuid.NewString()
	deleted, err := repository.DeleteAdmin(ctx, AdminDeleteCommand{ActorID: actorID, RegionID: district.Region.PublicID, IdempotencyKey: deleteKey, ExpectedVersion: 2})
	if err != nil || deleted.RegionID != district.Region.PublicID {
		t.Fatalf("unexpected deletion: %#v %v", deleted, err)
	}
	deleteReplay, err := repository.DeleteAdmin(ctx, AdminDeleteCommand{ActorID: actorID, RegionID: district.Region.PublicID, IdempotencyKey: deleteKey, ExpectedVersion: 2})
	if err != nil || !deleteReplay.Reused || deleteReplay.RegionID != district.Region.PublicID {
		t.Fatalf("expected deletion replay: %#v %v", deleteReplay, err)
	}

	var audits, events, unsafe int
	if err = pool.QueryRow(ctx, `SELECT
(SELECT count(*)::int FROM platform.audit_events WHERE actor_public_id=$1::uuid AND resource_type='region'),
(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='region' AND aggregate_id=ANY($2::text[])),
(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='region' AND aggregate_id=ANY($2::text[]) AND (payload::text ILIKE '%title%' OR payload::text ILIKE '%latitude%' OR payload::text ILIKE '%longitude%'))`, actorID, ids).Scan(&audits, &events, &unsafe); err != nil {
		t.Fatal(err)
	}
	if audits != 7 || events != 7 || unsafe != 0 {
		t.Fatalf("unexpected governance counts: %d/%d/%d", audits, events, unsafe)
	}
}

func reversed(values []string) []string {
	result := make([]string, len(values))
	for index := range values {
		result[len(values)-1-index] = values[index]
	}
	return result
}
