package relationships

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresRepositoryManagesOwnedProfessionalRelationships(t *testing.T) {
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
	owner, target, outsider := uuid.NewString(), uuid.NewString(), uuid.NewString()
	ownerProfile, targetProfile, outsiderProfile := uuid.NewString(), uuid.NewString(), uuid.NewString()
	cleanup := func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.idempotency_keys WHERE owner_public_id=ANY($1::uuid[])`, []string{owner, target, outsider})
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.audit_events WHERE actor_public_id=ANY($1::uuid[])`, []string{owner, target, outsider})
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.outbox_events WHERE aggregate_type='professional_relationship' AND payload->>'actor_public_id'=ANY($1::text[])`, []string{owner, target, outsider})
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.notifications WHERE recipient_id=ANY($1::uuid[])`, []string{owner, target, outsider})
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.connections WHERE requester_id=ANY($1::uuid[]) OR addressee_id=ANY($1::uuid[])`, []string{owner, target, outsider})
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.blocks WHERE blocker_id=ANY($1::uuid[]) OR blocked_id=ANY($1::uuid[])`, []string{owner, target, outsider})
		_, _ = pool.Exec(context.Background(), `DELETE FROM professional.profiles WHERE id=ANY($1::uuid[])`, []string{ownerProfile, targetProfile, outsiderProfile})
		_, _ = pool.Exec(context.Background(), `DELETE FROM identity.accounts WHERE id=ANY($1::uuid[])`, []string{owner, target, outsider})
	}
	cleanup()
	defer cleanup()
	if _, err = pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,username,status,contact_verified) VALUES
($1::uuid,'network-owner@example.test','Network Owner','network-owner','active',true),
($2::uuid,'network-target@example.test','Network Target','network-target','active',true),
($3::uuid,'network-outsider@example.test','Network Outsider','network-outsider','active',true)`, owner, target, outsider); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO professional.profiles(id,account_id,slug,professional_title,is_public) VALUES
($1::uuid,$2::uuid,'network-owner','Owner',true),($3::uuid,$4::uuid,'network-target','Target',true),($5::uuid,$6::uuid,'network-outsider','Outsider',true)`, ownerProfile, owner, targetProfile, target, outsiderProfile, outsider); err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool)
	initial, err := repository.Load(ctx, owner)
	if err != nil || len(initial.Suggestions) != 2 {
		t.Fatalf("initial=%#v err=%v", initial, err)
	}
	requestKey := uuid.NewString()
	requested, err := repository.Request(ctx, owner, target, requestKey)
	if err != nil || !requested.Created || requested.Status != "pending" {
		t.Fatalf("requested=%#v err=%v", requested, err)
	}
	replayed, err := repository.Request(ctx, owner, target, requestKey)
	if err != nil || !replayed.Reused || replayed.PublicID != requested.PublicID {
		t.Fatalf("replayed=%#v err=%v", replayed, err)
	}
	if _, err = repository.Request(ctx, owner, outsider, requestKey); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("divergent=%v", err)
	}
	if _, err = repository.Request(ctx, owner, owner, uuid.NewString()); !errors.Is(err, ErrSelf) {
		t.Fatalf("self=%v", err)
	}
	if _, err = repository.Respond(ctx, outsider, requested.PublicID, "accept", uuid.NewString()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("foreign response=%v", err)
	}
	accepted, err := repository.Respond(ctx, target, requested.PublicID, "accept", uuid.NewString())
	if err != nil || accepted.Status != "accepted" {
		t.Fatalf("accepted=%#v err=%v", accepted, err)
	}
	followed, err := repository.ToggleFollow(ctx, owner, target, uuid.NewString())
	if err != nil || !followed.Active {
		t.Fatalf("followed=%#v err=%v", followed, err)
	}
	workspace, err := repository.Load(ctx, owner)
	if err != nil || workspace.Counts.Connections != 1 || workspace.Counts.Following != 1 {
		t.Fatalf("workspace=%#v err=%v", workspace, err)
	}
	unfollowed, err := repository.ToggleFollow(ctx, owner, target, uuid.NewString())
	if err != nil || unfollowed.Active {
		t.Fatalf("unfollowed=%#v err=%v", unfollowed, err)
	}
	blocked, err := repository.Block(ctx, owner, target, "qa private reason", uuid.NewString())
	if err != nil || !blocked.Active {
		t.Fatalf("blocked=%#v err=%v", blocked, err)
	}
	if _, err = repository.Request(ctx, target, owner, uuid.NewString()); !errors.Is(err, ErrBlocked) {
		t.Fatalf("bilateral block=%v", err)
	}
	workspace, err = repository.Load(ctx, owner)
	if err != nil || workspace.Counts.Blocked != 1 || workspace.Counts.Connections != 0 {
		t.Fatalf("blocked workspace=%#v err=%v", workspace, err)
	}
	if _, err = repository.Unblock(ctx, owner, target, uuid.NewString()); err != nil {
		t.Fatal(err)
	}
	second, err := repository.Request(ctx, owner, target, uuid.NewString())
	if err != nil || second.Status != "pending" {
		t.Fatalf("second=%#v err=%v", second, err)
	}
	if _, err = repository.Respond(ctx, target, second.PublicID, "accept", uuid.NewString()); err != nil {
		t.Fatal(err)
	}
	if _, err = repository.Disconnect(ctx, owner, second.PublicID, uuid.NewString()); err != nil {
		t.Fatal(err)
	}
	workspace, err = repository.Load(ctx, owner)
	if err != nil || workspace.Counts.Connections != 0 || workspace.Counts.Incoming != 0 || workspace.Counts.Outgoing != 0 {
		t.Fatalf("final=%#v err=%v", workspace, err)
	}
	var audits, outbox, notifications int
	if err = pool.QueryRow(ctx, `SELECT
 (SELECT count(*) FROM platform.audit_events WHERE actor_public_id=ANY($1::uuid[]) AND resource_type='professional_relationship')::int,
 (SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='professional_relationship' AND payload->>'actor_public_id'=ANY($1::text[]))::int,
 (SELECT count(*) FROM platform.notifications WHERE recipient_id=ANY($1::uuid[]))::int`, []string{owner, target, outsider}).Scan(&audits, &outbox, &notifications); err != nil {
		t.Fatal(err)
	}
	if audits != 9 || outbox != 9 || notifications != 4 {
		t.Fatalf("audit=%d outbox=%d notifications=%d", audits, outbox, notifications)
	}
}
