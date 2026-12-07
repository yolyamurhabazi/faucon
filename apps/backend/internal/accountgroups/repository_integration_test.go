package accountgroups

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAccountGroupLifecycle(t *testing.T) {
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
	actorID, firstID, secondID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	marker := uuid.NewString()[:8]
	groupID := ""
	_, err = pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES($1::uuid,$2,$3,'active',true),($4::uuid,$5,$6,'active',true),($7::uuid,$8,$9,'active',true)`, actorID, "group-admin-"+marker+"@example.test", "Group admin "+marker, firstID, "group-first-"+marker+"@example.test", "First member "+marker, secondID, "group-second-"+marker+"@example.test", "Second member "+marker)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.audit_events WHERE actor_public_id=$1::uuid`, actorID)
		if groupID != "" {
			_, _ = pool.Exec(cleanup, `DELETE FROM platform.outbox_events WHERE aggregate_type='account_group' AND aggregate_id=$1`, groupID)
		}
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.idempotency_keys WHERE owner_public_id=$1::uuid`, actorID)
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.account_groups WHERE creator_account_id=$1::uuid`, actorID)
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.accounts WHERE id=ANY($1::uuid[])`, []string{actorID, firstID, secondID})
	}()

	repository := NewPostgresRepository(pool)
	options, err := repository.MemberOptions(ctx, marker, 20)
	if err != nil || len(options) != 3 {
		t.Fatalf("unexpected member options: %#v %v", options, err)
	}
	discount := 12.5
	createKey := uuid.NewString()
	create := CreateCommand{ActorID: actorID, IdempotencyKey: createKey, Name: "Group " + marker, Status: "active", DiscountPercent: &discount, MemberIDs: []string{firstID}, Commissions: []Commission{{Source: "courses", Type: "percent", Value: "8.500"}}}
	created, err := repository.Create(ctx, create)
	if err != nil {
		t.Fatal(err)
	}
	groupID = created.Group.PublicID
	if created.Group.Version != 1 || created.Group.MemberCount != 1 || len(created.Group.Commissions) != 1 || created.Group.Commissions[0].Value != "8.500" {
		t.Fatalf("unexpected created group: %#v", created.Group)
	}
	replayed, err := repository.Create(ctx, create)
	if err != nil || !replayed.Reused || replayed.Group.PublicID != groupID {
		t.Fatalf("expected exact create replay: %#v %v", replayed, err)
	}
	page, err := repository.List(ctx, Query{Search: marker, Status: "active", Page: 1, PerPage: 12})
	if err != nil || len(page.Items) != 1 || page.Items[0].PublicID != groupID {
		t.Fatalf("unexpected list: %#v %v", page, err)
	}
	invalid := UpdateCommand{ActorID: actorID, GroupID: groupID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 1, Name: "Group " + marker, Status: "active", MemberIDs: []string{uuid.NewString()}}
	if _, err := repository.Update(ctx, invalid); !errors.Is(err, ErrInvalidMembers) {
		t.Fatalf("expected invalid member error, got %v", err)
	}
	update := UpdateCommand{ActorID: actorID, GroupID: groupID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 1, Name: "Updated " + marker, Status: "inactive", MemberIDs: []string{firstID, secondID}, Commissions: []Commission{{Source: "events", Type: "fixed_amount", Value: "15.000"}}}
	updated, err := repository.Update(ctx, update)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Group.Version != 2 || updated.Group.MemberCount != 2 || updated.Group.Name != "Updated "+marker {
		t.Fatalf("unexpected update: %#v", updated.Group)
	}
	zero := 0
	quota := QuotaCommand{ActorID: actorID, GroupID: groupID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 2, Quotas: Quotas{StudentsCount: &zero, JobsCount: &zero, Status: "active"}}
	quotaReceipt, err := repository.UpdateQuotas(ctx, quota)
	if err != nil {
		t.Fatal(err)
	}
	if quotaReceipt.Group.Version != 3 || quotaReceipt.Group.Quotas.Status != "active" || quotaReceipt.Group.Quotas.StudentsCount == nil || *quotaReceipt.Group.Quotas.StudentsCount != 0 {
		t.Fatalf("unexpected quotas: %#v", quotaReceipt.Group)
	}
	stale := update
	stale.IdempotencyKey = uuid.NewString()
	if _, err := repository.Update(ctx, stale); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("expected stale version error, got %v", err)
	}
	deleteKey := uuid.NewString()
	deleted, err := repository.Delete(ctx, DeleteCommand{ActorID: actorID, GroupID: groupID, IdempotencyKey: deleteKey, ExpectedVersion: 3})
	if err != nil || deleted.GroupID != groupID {
		t.Fatalf("unexpected delete: %#v %v", deleted, err)
	}
	deleteReplay, err := repository.Delete(ctx, DeleteCommand{ActorID: actorID, GroupID: groupID, IdempotencyKey: deleteKey, ExpectedVersion: 3})
	if err != nil || !deleteReplay.Reused {
		t.Fatalf("expected delete replay: %#v %v", deleteReplay, err)
	}
	var audits, events int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*)::int FROM platform.audit_events WHERE actor_public_id=$1::uuid AND resource_type='account_group'),(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='account_group' AND aggregate_id=$2)`, actorID, groupID).Scan(&audits, &events); err != nil {
		t.Fatal(err)
	}
	if audits != 4 || events != 4 {
		t.Fatalf("unexpected journal counts: %d %d", audits, events)
	}
}
