package accountdeletion

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAccountDeletionLifecycle(t *testing.T) {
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
	actorID, targetID, targetSessionID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	marker := uuid.NewString()[:8]
	batch := &pgx.Batch{}
	batch.Queue(`INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES
		($1::uuid,$2,'Deletion administrator','active',true),
		($3::uuid,$4,$5,'active',true)`, actorID, "deletion-admin-"+marker+"@example.test", targetID, "deletion-target-"+marker+"@example.test", "Deletion target "+marker)
	batch.Queue(`INSERT INTO identity.account_credentials(account_id,auth_version) VALUES($1::uuid,1),($2::uuid,1)`, actorID, targetID)
	batch.Queue(`INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at)
		VALUES($1::uuid,$2::uuid,decode(repeat(replace($3::text,'-',''),2),'hex'),decode(repeat(replace($4::text,'-',''),2),'hex'),1,CURRENT_TIMESTAMP+INTERVAL '1 hour')`, targetSessionID, targetID, uuid.NewString(), uuid.NewString())
	results := pool.SendBatch(ctx, batch)
	for range 3 {
		if _, err = results.Exec(); err != nil {
			_ = results.Close()
			t.Fatal(err)
		}
	}
	if err = results.Close(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.audit_events WHERE actor_public_id IN ($1::uuid,$2::uuid)`, actorID, targetID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.outbox_events WHERE aggregate_type='account_deletion_request' AND aggregate_id IN (SELECT id::text FROM identity.account_deletion_requests WHERE account_id IN ($1::uuid,$2::uuid))`, actorID, targetID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ($1::uuid,$2::uuid)`, actorID, targetID)
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.account_deletion_requests WHERE account_id IN ($1::uuid,$2::uuid)`, actorID, targetID)
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.accounts WHERE id IN ($1::uuid,$2::uuid)`, actorID, targetID)
	}()

	repository := NewPostgresRepository(pool)
	if item, findErr := repository.FindByAccount(ctx, targetID); findErr != nil || item != nil {
		t.Fatalf("expected no initial request, got %#v %v", item, findErr)
	}
	submitKey := uuid.NewString()
	submitted, err := repository.Submit(ctx, SubmitCommand{AccountID: targetID, IdempotencyKey: submitKey})
	if err != nil || submitted.Request.Status != "pending" || submitted.Request.Version != 1 {
		t.Fatalf("unexpected submission: %#v %v", submitted, err)
	}
	replay, err := repository.Submit(ctx, SubmitCommand{AccountID: targetID, IdempotencyKey: submitKey})
	if err != nil || !replay.Reused || replay.Request.PublicID != submitted.Request.PublicID {
		t.Fatalf("unexpected submission replay: %#v %v", replay, err)
	}
	page, err := repository.List(ctx, Query{Search: marker, Status: "pending", Page: 1, PerPage: 12})
	if err != nil || len(page.Items) != 1 || page.Items[0].AccountID != targetID {
		t.Fatalf("unexpected administration list: %#v %v", page, err)
	}
	_, err = repository.Cancel(ctx, CancelCommand{AccountID: targetID, RequestID: submitted.Request.PublicID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 99})
	if !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("expected version conflict, got %v", err)
	}
	canceled, err := repository.Cancel(ctx, CancelCommand{AccountID: targetID, RequestID: submitted.Request.PublicID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 1})
	if err != nil || canceled.Request.Status != "canceled" || canceled.Request.Version != 2 {
		t.Fatalf("unexpected cancellation: %#v %v", canceled, err)
	}
	resubmitted, err := repository.Submit(ctx, SubmitCommand{AccountID: targetID, IdempotencyKey: uuid.NewString()})
	if err != nil || resubmitted.Request.Status != "pending" || resubmitted.Request.Version != 3 {
		t.Fatalf("unexpected resubmission: %#v %v", resubmitted, err)
	}
	rejected, err := repository.Decide(ctx, DecideCommand{ActorID: actorID, RequestID: submitted.Request.PublicID, IdempotencyKey: uuid.NewString(), Decision: "reject", Reason: "Identité à confirmer", ExpectedVersion: 3})
	if err != nil || rejected.Request.Status != "rejected" || rejected.Request.Version != 4 {
		t.Fatalf("unexpected rejection: %#v %v", rejected, err)
	}
	resubmitted, err = repository.Submit(ctx, SubmitCommand{AccountID: targetID, IdempotencyKey: uuid.NewString()})
	if err != nil || resubmitted.Request.Version != 5 {
		t.Fatalf("unexpected second resubmission: %#v %v", resubmitted, err)
	}
	approveKey := uuid.NewString()
	approved, err := repository.Decide(ctx, DecideCommand{ActorID: actorID, RequestID: submitted.Request.PublicID, IdempotencyKey: approveKey, Decision: "approve", Reason: "Demande confirmée", ExpectedVersion: 5})
	if err != nil || approved.Request.Status != "approved" || approved.Request.Version != 6 || approved.RevokedSessions != 1 {
		t.Fatalf("unexpected approval: %#v %v", approved, err)
	}
	approvedReplay, err := repository.Decide(ctx, DecideCommand{ActorID: actorID, RequestID: submitted.Request.PublicID, IdempotencyKey: approveKey, Decision: "approve", Reason: "Demande confirmée", ExpectedVersion: 5})
	if err != nil || !approvedReplay.Reused || approvedReplay.RevokedSessions != 1 {
		t.Fatalf("unexpected approval replay: %#v %v", approvedReplay, err)
	}
	var status string
	var access bool
	var deleted, revoked bool
	var authVersion, audits, events int
	if err = pool.QueryRow(ctx, `SELECT
		(SELECT status FROM identity.accounts WHERE id=$1::uuid),
		(SELECT access_content FROM identity.accounts WHERE id=$1::uuid),
		(SELECT deleted_at IS NOT NULL FROM identity.accounts WHERE id=$1::uuid),
		(SELECT revoked_at IS NOT NULL FROM identity.sessions WHERE id=$2::uuid),
		(SELECT auth_version FROM identity.account_credentials WHERE account_id=$1::uuid),
		(SELECT count(*)::int FROM platform.audit_events WHERE resource_type='account_deletion_request' AND resource_public_id=$3),
		(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='account_deletion_request' AND aggregate_id=$3)`, targetID, targetSessionID, submitted.Request.PublicID).Scan(&status, &access, &deleted, &revoked, &authVersion, &audits, &events); err != nil {
		t.Fatal(err)
	}
	if status != "inactive" || access || !deleted || !revoked || authVersion != 2 || audits != 6 || events != 6 {
		t.Fatalf("unexpected approved state status=%s access=%t deleted=%t revoked=%t auth=%d audits=%d events=%d", status, access, deleted, revoked, authVersion, audits, events)
	}

	selfRequest, err := repository.Submit(ctx, SubmitCommand{AccountID: actorID, IdempotencyKey: uuid.NewString()})
	if err != nil {
		t.Fatal(err)
	}
	_, err = repository.Decide(ctx, DecideCommand{ActorID: actorID, RequestID: selfRequest.Request.PublicID, IdempotencyKey: uuid.NewString(), Decision: "approve", ExpectedVersion: selfRequest.Request.Version})
	if !errors.Is(err, ErrSelfApproval) {
		t.Fatalf("expected self approval protection, got %v", err)
	}
}

func TestLastActiveAdministratorCannotBeDeleted(t *testing.T) {
	if err := validateAdministratorDeletion(true, 1); !errors.Is(err, ErrLastAdministrator) {
		t.Fatalf("expected last-administrator protection, got %v", err)
	}
	if err := validateAdministratorDeletion(true, 2); err != nil {
		t.Fatalf("expected deletion to remain possible with another administrator, got %v", err)
	}
	if err := validateAdministratorDeletion(false, 0); err != nil {
		t.Fatalf("non-administrator deletion must not depend on administrator count, got %v", err)
	}
}
