package tagadministration

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestTagAdministrationLifecycle(t *testing.T) {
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
	if _, err = pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES($1::uuid,$2,'QA Tag Administrator','active',true)`, actorID, "tag-admin-"+marker+"@example.test"); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO identity.account_credentials(account_id,auth_version) VALUES($1::uuid,1)`, actorID); err != nil {
		t.Fatal(err)
	}
	tagID := ""
	defer func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM content.course_tags WHERE tag_id=NULLIF($1,'')::uuid`, tagID)
		_, _ = pool.Exec(cleanup, `DELETE FROM content.tags WHERE id=NULLIF($1,'')::uuid`, tagID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.audit_events WHERE actor_public_id=$1::uuid`, actorID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.outbox_events WHERE aggregate_type='content_tag' AND aggregate_id=$1`, tagID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.idempotency_keys WHERE owner_public_id=$1::uuid`, actorID)
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.accounts WHERE id=$1::uuid`, actorID)
	}()
	repository := NewPostgresRepository(pool)
	createKey := uuid.NewString()
	title := "Tag privé " + marker
	created, err := repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: createKey, Title: title})
	if err != nil {
		t.Fatal(err)
	}
	tagID = created.Tag.PublicID
	if created.Tag.LegacyID >= 0 || created.Tag.Version != 1 || created.Tag.Title != title {
		t.Fatalf("unexpected tag: %#v", created.Tag)
	}
	replay, err := repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: createKey, Title: title})
	if err != nil || !replay.Reused || replay.Tag.PublicID != tagID {
		t.Fatalf("expected create replay: %#v %v", replay, err)
	}
	if _, err = repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: createKey, Title: "Autre tag"}); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("expected idempotency conflict: %v", err)
	}
	page, err := repository.List(ctx, Query{Search: marker, Page: 1, PerPage: 12})
	if err != nil || page.Page.Total != 1 || len(page.Items) != 1 {
		t.Fatalf("unexpected page: %#v %v", page, err)
	}
	loaded, err := repository.Find(ctx, tagID)
	if err != nil || loaded.Title != title {
		t.Fatalf("unexpected detail: %#v %v", loaded, err)
	}
	updateKey := uuid.NewString()
	updated, err := repository.Update(ctx, UpdateCommand{ActorID: actorID, TagID: tagID, IdempotencyKey: updateKey, ExpectedVersion: 1, Title: "Tag actualisé " + marker})
	if err != nil || updated.Tag.Version != 2 {
		t.Fatalf("unexpected update: %#v %v", updated, err)
	}
	updateReplay, err := repository.Update(ctx, UpdateCommand{ActorID: actorID, TagID: tagID, IdempotencyKey: updateKey, ExpectedVersion: 1, Title: "Tag actualisé " + marker})
	if err != nil || !updateReplay.Reused {
		t.Fatalf("expected update replay: %#v %v", updateReplay, err)
	}
	if _, err = repository.Update(ctx, UpdateCommand{ActorID: actorID, TagID: tagID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 1, Title: "Obsolète"}); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("expected version conflict: %v", err)
	}
	var courseID string
	if err = pool.QueryRow(ctx, `SELECT id::text FROM learning.courses ORDER BY id LIMIT 1`).Scan(&courseID); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO content.course_tags(tag_id,course_id) VALUES($1::uuid,$2::uuid)`, tagID, courseID); err != nil {
		t.Fatal(err)
	}
	used, err := repository.Find(ctx, tagID)
	if err != nil || used.UsageCount != 1 {
		t.Fatalf("usage missing: %#v %v", used, err)
	}
	if _, err = repository.Delete(ctx, DeleteCommand{ActorID: actorID, TagID: tagID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 2}); !errors.Is(err, ErrTagInUse) {
		t.Fatalf("expected usage protection: %v", err)
	}
	if _, err = pool.Exec(ctx, `DELETE FROM content.course_tags WHERE tag_id=$1::uuid AND course_id=$2::uuid`, tagID, courseID); err != nil {
		t.Fatal(err)
	}
	deleteKey := uuid.NewString()
	deleted, err := repository.Delete(ctx, DeleteCommand{ActorID: actorID, TagID: tagID, IdempotencyKey: deleteKey, ExpectedVersion: 2})
	if err != nil || deleted.TagID != tagID {
		t.Fatalf("unexpected delete: %#v %v", deleted, err)
	}
	deleteReplay, err := repository.Delete(ctx, DeleteCommand{ActorID: actorID, TagID: tagID, IdempotencyKey: deleteKey, ExpectedVersion: 2})
	if err != nil || !deleteReplay.Reused {
		t.Fatalf("expected delete replay: %#v %v", deleteReplay, err)
	}
	var audits, events, unsafe int
	if err = pool.QueryRow(ctx, `SELECT (SELECT count(*)::int FROM platform.audit_events WHERE actor_public_id=$1::uuid AND resource_type='content_tag'),(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='content_tag' AND aggregate_id=$2),(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='content_tag' AND aggregate_id=$2 AND payload::text ILIKE '%title%')`, actorID, tagID).Scan(&audits, &events, &unsafe); err != nil {
		t.Fatal(err)
	}
	if audits != 3 || events != 3 || unsafe != 0 {
		t.Fatalf("unexpected governance counts: %d/%d/%d", audits, events, unsafe)
	}
}
