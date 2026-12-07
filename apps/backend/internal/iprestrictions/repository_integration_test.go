package iprestrictions

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestIPRestrictionLifecycle(t *testing.T) {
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
	if _, err = pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES($1::uuid,$2,$3,'active',true)`, actorID, "ip-admin-"+marker+"@example.test", "IP administrator "+marker); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.outbox_events WHERE aggregate_type='ip_restriction' AND aggregate_id IN (SELECT resource_public_id FROM platform.audit_events WHERE actor_public_id=$1::uuid AND resource_type='ip_restriction')`, actorID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.audit_events WHERE actor_public_id=$1::uuid`, actorID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.idempotency_keys WHERE owner_public_id=$1::uuid`, actorID)
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.ip_restrictions WHERE created_by=$1::uuid`, actorID)
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.accounts WHERE id=$1::uuid`, actorID)
	}()

	repository := NewPostgresRepository(pool)
	createKey := uuid.NewString()
	created, err := repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: createKey, Type: "ip_range", Value: "203.0.113.0/24", Reason: "Automated security test " + marker, Active: true})
	if err != nil || !created.Rule.Active || created.Rule.Version != 1 {
		t.Fatalf("unexpected create: %#v %v", created, err)
	}
	replay, err := repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: createKey, Type: "ip_range", Value: "203.0.113.0/24", Reason: "Automated security test " + marker, Active: true})
	if err != nil || !replay.Reused || replay.Rule.PublicID != created.Rule.PublicID {
		t.Fatalf("unexpected replay: %#v %v", replay, err)
	}
	page, err := repository.List(ctx, Query{Search: marker, Type: "ip_range", Status: "active", Page: 1, PerPage: 12})
	if err != nil || len(page.Items) != 1 {
		t.Fatalf("unexpected list: %#v %v", page, err)
	}
	if _, err = repository.Update(ctx, UpdateCommand{ActorID: actorID, RuleID: created.Rule.PublicID, IdempotencyKey: uuid.NewString(), Type: "ip_range", Value: "203.0.113.0/24", Reason: "Changed", Active: false, ExpectedVersion: 99}); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("expected version conflict, got %v", err)
	}
	updated, err := repository.Update(ctx, UpdateCommand{ActorID: actorID, RuleID: created.Rule.PublicID, IdempotencyKey: uuid.NewString(), Type: "ip_range", Value: "203.0.113.0/24", Reason: "Updated security test " + marker, Active: false, ExpectedVersion: 1})
	if err != nil || updated.Rule.Active || updated.Rule.Version != 2 {
		t.Fatalf("unexpected update: %#v %v", updated, err)
	}
	active, err := repository.Active(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range active {
		if rule.PublicID == created.Rule.PublicID {
			t.Fatal("inactive rule leaked into active matcher")
		}
	}
	deleted, err := repository.Delete(ctx, DeleteCommand{ActorID: actorID, RuleID: created.Rule.PublicID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 2})
	if err != nil || deleted.RuleID != created.Rule.PublicID {
		t.Fatalf("unexpected delete: %#v %v", deleted, err)
	}
	var audits, events, privateAudits, leakedEvents int
	if err = pool.QueryRow(ctx, `SELECT
		(SELECT count(*)::int FROM platform.audit_events WHERE actor_public_id=$1::uuid AND resource_type='ip_restriction'),
		(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='ip_restriction' AND aggregate_id=$2),
		(SELECT count(*)::int FROM platform.audit_events WHERE actor_public_id=$1::uuid AND resource_type='ip_restriction' AND context->>'contains_private_data'='true'),
		(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='ip_restriction' AND aggregate_id=$2 AND payload::text ILIKE '%203.0.113%')`, actorID, created.Rule.PublicID).Scan(&audits, &events, &privateAudits, &leakedEvents); err != nil {
		t.Fatal(err)
	}
	if audits != 3 || events != 3 || privateAudits != 3 || leakedEvents != 0 {
		t.Fatalf("unexpected audit/outbox privacy state audits=%d events=%d private=%d leaked=%d", audits, events, privateAudits, leakedEvents)
	}
}
