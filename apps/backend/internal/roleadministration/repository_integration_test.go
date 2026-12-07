package roleadministration

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAdministrativeRoleLifecycle(t *testing.T) {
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
	actorID := uuid.NewString()
	marker := uuid.NewString()[:8]
	code := "qa_role_" + marker
	createdRoleID := ""
	if _, err := pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES($1::uuid,$2,'QA Role Administrator','active',true)`, actorID, "role-admin-"+marker+"@example.test"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO identity.account_credentials(account_id,auth_version) VALUES($1::uuid,1)`, actorID); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.audit_events WHERE actor_public_id=$1::uuid`, actorID)
		if createdRoleID != "" {
			_, _ = pool.Exec(cleanup, `DELETE FROM platform.outbox_events WHERE aggregate_type='role' AND aggregate_id=$1`, createdRoleID)
		}
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.idempotency_keys WHERE owner_public_id=$1::uuid`, actorID)
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.roles WHERE code=$1`, code)
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.accounts WHERE id=$1::uuid`, actorID)
	}()

	var firstPermission, secondPermission string
	if err := pool.QueryRow(ctx, `SELECT min(id::text),max(id::text) FROM identity.permissions`).Scan(&firstPermission, &secondPermission); err != nil {
		t.Fatal(err)
	}
	repository := NewPostgresRepository(pool)
	permissions, err := repository.Permissions(ctx, "admin")
	if err != nil || len(permissions) == 0 {
		t.Fatalf("unexpected permission catalog: %d, %v", len(permissions), err)
	}
	createKey := uuid.NewString()
	created, err := repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: createKey, Code: code, Caption: "Rôle QA " + marker, Locale: "fr", PermissionIDs: []string{firstPermission, secondPermission}})
	if err != nil {
		t.Fatal(err)
	}
	if created.Role.Code != code || created.Role.Version != 1 || created.Role.PermissionCount != 2 || created.Role.IsSystem {
		t.Fatalf("unexpected created role: %#v", created.Role)
	}
	createdRoleID = created.Role.PublicID
	replayedCreate, err := repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: createKey, Code: code, Caption: "Rôle QA " + marker, Locale: "fr", PermissionIDs: []string{secondPermission, firstPermission}})
	if err != nil || !replayedCreate.Reused || replayedCreate.Role.PublicID != created.Role.PublicID {
		t.Fatalf("expected exact create replay: %#v, %v", replayedCreate, err)
	}
	page, err := repository.List(ctx, Query{Search: marker, Locale: "fr", Page: 1, PerPage: 12})
	if err != nil || len(page.Items) != 1 || page.Items[0].Caption != "Rôle QA "+marker {
		t.Fatalf("unexpected role list: %#v, %v", page, err)
	}
	updateKey := uuid.NewString()
	updated, err := repository.Update(ctx, UpdateCommand{ActorID: actorID, RoleID: created.Role.PublicID, IdempotencyKey: updateKey, ExpectedVersion: 1, Caption: "Rôle QA modifié", Locale: "fr", IsAdministrator: true, PermissionIDs: []string{firstPermission}})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Role.Version != 2 || updated.Role.Caption != "Rôle QA modifié" || !updated.Role.IsAdministrator || updated.Role.PermissionCount != 1 {
		t.Fatalf("unexpected updated role: %#v", updated.Role)
	}
	replayedUpdate, err := repository.Update(ctx, UpdateCommand{ActorID: actorID, RoleID: created.Role.PublicID, IdempotencyKey: updateKey, ExpectedVersion: 1, Caption: "Rôle QA modifié", Locale: "fr", IsAdministrator: true, PermissionIDs: []string{firstPermission}})
	if err != nil || !replayedUpdate.Reused || replayedUpdate.Role.Version != 2 {
		t.Fatalf("expected exact update replay: %#v, %v", replayedUpdate, err)
	}
	_, err = repository.Update(ctx, UpdateCommand{ActorID: actorID, RoleID: created.Role.PublicID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 1, Caption: "Périmé", Locale: "fr", PermissionIDs: []string{firstPermission}})
	if !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("expected version conflict, got %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES($1::uuid,$2::uuid,true)`, actorID, created.Role.PublicID); err != nil {
		t.Fatal(err)
	}
	_, err = repository.Delete(ctx, DeleteCommand{ActorID: actorID, RoleID: created.Role.PublicID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 2})
	if !errors.Is(err, ErrRoleInUse) {
		t.Fatalf("expected role in use, got %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM identity.account_roles WHERE account_id=$1::uuid AND role_id=$2::uuid`, actorID, created.Role.PublicID); err != nil {
		t.Fatal(err)
	}
	deleteKey := uuid.NewString()
	deleted, err := repository.Delete(ctx, DeleteCommand{ActorID: actorID, RoleID: created.Role.PublicID, IdempotencyKey: deleteKey, ExpectedVersion: 2})
	if err != nil || deleted.Code != code {
		t.Fatalf("unexpected role deletion: %#v, %v", deleted, err)
	}
	replayedDelete, err := repository.Delete(ctx, DeleteCommand{ActorID: actorID, RoleID: created.Role.PublicID, IdempotencyKey: deleteKey, ExpectedVersion: 2})
	if err != nil || !replayedDelete.Reused || replayedDelete.RoleID != created.Role.PublicID {
		t.Fatalf("expected exact delete replay: %#v, %v", replayedDelete, err)
	}
	var audits, events int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*)::int FROM platform.audit_events WHERE actor_public_id=$1::uuid AND resource_type='role'),(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='role' AND aggregate_id=$2)`, actorID, created.Role.PublicID).Scan(&audits, &events); err != nil {
		t.Fatal(err)
	}
	if audits != 3 || events != 3 {
		t.Fatalf("unexpected journal counts: audits=%d events=%d", audits, events)
	}
}
