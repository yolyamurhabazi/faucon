package productbadgeadministration

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestProductBadgeAdministrationLifecycle(t *testing.T) {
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

	actorID, courseID, marker := uuid.NewString(), uuid.NewString(), uuid.NewString()[:8]
	badgeID, contentID := "", ""
	legacy := -int64(uuid.New().ID()) - 10_000_000
	if _, err := pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES($1::uuid,$2,$3,'active',true)`, actorID, "product-badge-admin-"+marker+"@example.test", "QA Product Badge Administrator"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO identity.account_credentials(account_id,auth_version) VALUES($1::uuid,1)`, actorID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.courses(id,legacy_id,creator_id,teacher_id,slug,type,status,currency,created_at,updated_at) VALUES($1::uuid,$2,$3::uuid,$3::uuid,$4,'course','active','USD',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, courseID, legacy, actorID, "qa-product-badge-"+marker); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.course_translations(course_id,legacy_id,locale,title) VALUES($1::uuid,$2,'fr',$3)`, courseID, legacy-1, "Cours badge "+marker); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM commerce.product_badge_contents WHERE badge_id=$1::uuid`, badgeID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.audit_events WHERE actor_public_id=$1::uuid AND resource_type IN ('product_badge','product_badge_content')`, actorID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.outbox_events WHERE (aggregate_type='product_badge' AND aggregate_id=$1) OR (aggregate_type='product_badge_content' AND payload->>'product_badge_public_id'=$1)`, badgeID)
		if badgeID != "" {
			_, _ = pool.Exec(cleanup, `DELETE FROM commerce.product_badges WHERE id=$1::uuid`, badgeID)
		}
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.idempotency_keys WHERE owner_public_id=$1::uuid`, actorID)
		_, _ = pool.Exec(cleanup, `DELETE FROM learning.courses WHERE id=$1::uuid`, courseID)
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.accounts WHERE id=$1::uuid`, actorID)
	}()

	repository := NewPostgresRepository(pool)
	input := BadgeInput{Title: "Nouveau " + marker, Icon: "award", Color: "#FFFFFF", Background: "#1F6BFF", Enabled: true, Locale: "fr"}
	createKey := uuid.NewString()
	created, err := repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: createKey, Input: input})
	if err != nil {
		t.Fatal(err)
	}
	badgeID = created.Badge.PublicID
	if created.Badge.Version != 1 || !created.Badge.Enabled || !created.Badge.Active || created.Badge.Title != input.Title {
		t.Fatalf("unexpected product badge: %#v", created.Badge)
	}
	createReplay, err := repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: createKey, Input: input})
	if err != nil || !createReplay.Reused || createReplay.Badge.PublicID != badgeID {
		t.Fatalf("expected exact create replay: %#v %v", createReplay, err)
	}

	page, err := repository.List(ctx, Query{Search: marker, Locale: "fr", Page: 1, PerPage: 12})
	if err != nil || len(page.Items) != 1 || page.Items[0].PublicID != badgeID {
		t.Fatalf("unexpected list: %#v %v", page, err)
	}
	options, err := repository.Options(ctx, "course", marker, "fr")
	if err != nil || len(options) != 1 || options[0].PublicID != courseID {
		t.Fatalf("unexpected content options: %#v %v", options, err)
	}

	contentKey := uuid.NewString()
	content, err := repository.AddContent(ctx, ContentCommand{ActorID: actorID, BadgeID: badgeID, IdempotencyKey: contentKey, Type: "course", TargetID: courseID})
	if err != nil {
		t.Fatal(err)
	}
	contentID = content.Content.PublicID
	if content.Content.Title != "Cours badge "+marker || content.Content.Type != "course" {
		t.Fatalf("unexpected content: %#v", content.Content)
	}
	contentReplay, err := repository.AddContent(ctx, ContentCommand{ActorID: actorID, BadgeID: badgeID, IdempotencyKey: contentKey, Type: "course", TargetID: courseID})
	if err != nil || !contentReplay.Reused || contentReplay.Content.PublicID != contentID {
		t.Fatalf("expected exact content replay: %#v %v", contentReplay, err)
	}
	if _, err := repository.AddContent(ctx, ContentCommand{ActorID: actorID, BadgeID: badgeID, IdempotencyKey: uuid.NewString(), Type: "course", TargetID: courseID}); !errors.Is(err, ErrDuplicateContent) {
		t.Fatalf("expected duplicate content rejection, got %v", err)
	}
	loaded, err := repository.Find(ctx, badgeID, "fr")
	if err != nil || loaded.ContentCount != 1 || len(loaded.Contents) != 1 || loaded.Contents[0].PublicID != contentID {
		t.Fatalf("unexpected loaded badge: %#v %v", loaded, err)
	}

	updatedInput := input
	updatedInput.Title = "Sélection " + marker
	updatedInput.Background = "#111827"
	updateKey := uuid.NewString()
	updated, err := repository.Update(ctx, UpdateCommand{ActorID: actorID, BadgeID: badgeID, IdempotencyKey: updateKey, ExpectedVersion: 1, Input: updatedInput})
	if err != nil || updated.Badge.Version != 2 || updated.Badge.Title != updatedInput.Title {
		t.Fatalf("unexpected update: %#v %v", updated, err)
	}
	if _, err := repository.Update(ctx, UpdateCommand{ActorID: actorID, BadgeID: badgeID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 1, Input: updatedInput}); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("expected version conflict, got %v", err)
	}

	revokeKey := uuid.NewString()
	revoked, err := repository.DeleteContent(ctx, DeleteContentCommand{ActorID: actorID, BadgeID: badgeID, ContentID: contentID, IdempotencyKey: revokeKey})
	if err != nil || revoked.ContentID != contentID {
		t.Fatalf("unexpected content removal: %#v %v", revoked, err)
	}
	revokeReplay, err := repository.DeleteContent(ctx, DeleteContentCommand{ActorID: actorID, BadgeID: badgeID, ContentID: contentID, IdempotencyKey: revokeKey})
	if err != nil || !revokeReplay.Reused || revokeReplay.ContentID != contentID {
		t.Fatalf("expected exact removal replay: %#v %v", revokeReplay, err)
	}

	deleteKey := uuid.NewString()
	deleted, err := repository.Delete(ctx, DeleteCommand{ActorID: actorID, BadgeID: badgeID, IdempotencyKey: deleteKey, ExpectedVersion: 2})
	if err != nil || deleted.BadgeID != badgeID {
		t.Fatalf("unexpected deletion: %#v %v", deleted, err)
	}
	deleteReplay, err := repository.Delete(ctx, DeleteCommand{ActorID: actorID, BadgeID: badgeID, IdempotencyKey: deleteKey, ExpectedVersion: 2})
	if err != nil || !deleteReplay.Reused || deleteReplay.BadgeID != badgeID {
		t.Fatalf("expected exact delete replay: %#v %v", deleteReplay, err)
	}

	var badgeAudits, badgeEvents, contentAudits, contentEvents, unsafeEvents int
	query := fmt.Sprintf(`SELECT
(SELECT count(*)::int FROM platform.audit_events WHERE actor_public_id=$1::uuid AND resource_type='product_badge'),
(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='product_badge' AND aggregate_id=$2),
(SELECT count(*)::int FROM platform.audit_events WHERE actor_public_id=$1::uuid AND resource_type='product_badge_content'),
(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='product_badge_content' AND payload->>'product_badge_public_id'=$2),
(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type IN ('product_badge','product_badge_content') AND ((aggregate_id=$2) OR payload->>'product_badge_public_id'=$2) AND (payload::text ILIKE '%%title%%' OR payload::text ILIKE '%%icon%%' OR payload::text ILIKE '%%color%%'))`)
	if err := pool.QueryRow(ctx, query, actorID, badgeID).Scan(&badgeAudits, &badgeEvents, &contentAudits, &contentEvents, &unsafeEvents); err != nil {
		t.Fatal(err)
	}
	if badgeAudits != 3 || badgeEvents != 3 || contentAudits != 2 || contentEvents != 2 || unsafeEvents != 0 {
		t.Fatalf("unexpected governance counts: %d/%d/%d/%d/%d", badgeAudits, badgeEvents, contentAudits, contentEvents, unsafeEvents)
	}
}
