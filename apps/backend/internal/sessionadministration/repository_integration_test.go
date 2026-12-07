package sessionadministration

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAdministrativeSessionLifecycle(t *testing.T) {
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
	actorID, targetID, sessionID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	marker := uuid.NewString()[:8]
	_, err = pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES($1::uuid,$2,'Session administrator','active',true),($3::uuid,$4,$5,'active',true)`, actorID, "session-admin-"+marker+"@example.test", targetID, "session-target-"+marker+"@example.test", "Session target "+marker)
	if err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO identity.account_credentials(account_id,auth_version) VALUES($1::uuid,1),($2::uuid,1)`, actorID, targetID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,created_at,last_seen_at,expires_at) VALUES($1::uuid,$2::uuid,decode(repeat(replace($3::text,'-',''),2),'hex'),decode(repeat(replace($4::text,'-',''),2),'hex'),1,CURRENT_TIMESTAMP-INTERVAL '10 minutes',CURRENT_TIMESTAMP-INTERVAL '1 minute',CURRENT_TIMESTAMP+INTERVAL '1 hour')`, sessionID, targetID, uuid.NewString(), uuid.NewString())
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.audit_events WHERE actor_public_id=$1::uuid;DELETE FROM platform.outbox_events WHERE aggregate_type='identity_session' AND aggregate_id=$2;DELETE FROM platform.idempotency_keys WHERE owner_public_id=$1::uuid;DELETE FROM identity.accounts WHERE id IN ($1::uuid,$3::uuid)`, actorID, sessionID, targetID)
	}()
	repository := NewPostgresRepository(pool)
	page, err := repository.List(ctx, Query{ActorID: actorID, Search: marker, Source: "native", Status: "active", Page: 1, PerPage: 20})
	if err != nil || len(page.Items) != 1 || page.Items[0].PublicID != sessionID || !page.Items[0].CanRevoke {
		t.Fatalf("unexpected session page: %#v %v", page, err)
	}
	key := uuid.NewString()
	receipt, err := repository.Revoke(ctx, RevokeCommand{ActorID: actorID, SessionID: sessionID, IdempotencyKey: key})
	if err != nil || receipt.Status != "revoked" || receipt.AccountID != targetID {
		t.Fatalf("unexpected revoke: %#v %v", receipt, err)
	}
	replay, err := repository.Revoke(ctx, RevokeCommand{ActorID: actorID, SessionID: sessionID, IdempotencyKey: key})
	if err != nil || !replay.Reused {
		t.Fatalf("unexpected replay: %#v %v", replay, err)
	}
	_, err = repository.Revoke(ctx, RevokeCommand{ActorID: actorID, SessionID: sessionID, IdempotencyKey: uuid.NewString()})
	if !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("expected invalid transition, got %v", err)
	}
	var audit, event, authentication int
	if err = pool.QueryRow(ctx, `SELECT (SELECT count(*)::int FROM platform.audit_events WHERE actor_public_id=$1::uuid AND resource_type='identity_session' AND resource_public_id=$2),(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='identity_session' AND aggregate_id=$2),(SELECT count(*)::int FROM identity.authentication_events WHERE account_id=$3::uuid AND session_id=$2::uuid AND reason='admin_session_revoked')`, actorID, sessionID, targetID).Scan(&audit, &event, &authentication); err != nil {
		t.Fatal(err)
	}
	if audit != 1 || event != 1 || authentication != 1 {
		t.Fatalf("unexpected journals audit=%d event=%d authentication=%d", audit, event, authentication)
	}
	var archived int
	if err = pool.QueryRow(ctx, `SELECT count(*)::int FROM archive.user_login_histories`).Scan(&archived); err != nil {
		t.Fatal(err)
	}
	if archived != 19 {
		t.Fatalf("archived legacy histories=%d", archived)
	}
}
