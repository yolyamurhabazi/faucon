package identity

import (
	"context"
	"crypto/sha256"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestSessionSecurityRepositoryListsAndRevokesOnlyOwnedSessions(t *testing.T) {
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
	repository := NewPostgresRepository(pool)
	ownerID, outsiderID := uuid.NewString(), uuid.NewString()
	currentID, otherID, outsiderSessionID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	cleanup := func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.audit_events WHERE actor_public_id IN ($1::uuid,$2::uuid)`, ownerID, outsiderID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM identity.authentication_events WHERE account_id IN ($1::uuid,$2::uuid)`, ownerID, outsiderID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM identity.accounts WHERE id IN ($1::uuid,$2::uuid)`, ownerID, outsiderID)
	}
	cleanup()
	defer cleanup()
	for id, name := range map[string]string{ownerID: "Session owner", outsiderID: "Session outsider"} {
		if _, err := pool.Exec(ctx, `INSERT INTO identity.accounts(id,display_name,status) VALUES($1::uuid,$2,'active')`, id, name); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	insertSession := func(id, accountID, marker string, seen time.Time) {
		token := sha256.Sum256([]byte("token-" + marker))
		csrf := sha256.Sum256([]byte("csrf-" + marker))
		if _, err := pool.Exec(ctx, `INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,created_at,last_seen_at,expires_at) VALUES($1::uuid,$2::uuid,$3,$4,1,$5,$6,$7)`, id, accountID, token[:], csrf[:], now.Add(-time.Hour), seen, now.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	insertSession(currentID, ownerID, currentID, now.Add(-time.Minute))
	insertSession(otherID, ownerID, otherID, now.Add(-time.Minute*2))
	insertSession(outsiderSessionID, outsiderID, outsiderSessionID, now.Add(-time.Minute*3))

	items, err := repository.ListActiveSessions(ctx, ownerID, currentID)
	if err != nil || len(items) != 2 || !items[0].Current || items[0].PublicID != currentID {
		t.Fatalf("unexpected active sessions: items=%+v err=%v", items, err)
	}
	fingerprint := sha256.Sum256([]byte("fingerprint"))
	if err := repository.RevokeManagedSession(ctx, ownerID, outsiderSessionID, fingerprint[:], fingerprint[:]); !errors.Is(err, ErrNotFound) {
		t.Fatalf("foreign session must remain hidden: %v", err)
	}
	if err := repository.RevokeManagedSession(ctx, ownerID, otherID, fingerprint[:], fingerprint[:]); err != nil {
		t.Fatal(err)
	}
	items, err = repository.ListActiveSessions(ctx, ownerID, currentID)
	if err != nil || len(items) != 1 || items[0].PublicID != currentID {
		t.Fatalf("unexpected sessions after revoke: items=%+v err=%v", items, err)
	}
	if err := repository.RevokeManagedSession(ctx, ownerID, otherID, fingerprint[:], fingerprint[:]); !errors.Is(err, ErrNotFound) {
		t.Fatalf("replay must not create a second event: %v", err)
	}
	var revoked, outsiderActive, events, audits int
	if err := pool.QueryRow(ctx, `SELECT
(SELECT count(*) FROM identity.sessions WHERE id=$1::uuid AND revoked_at IS NOT NULL),
(SELECT count(*) FROM identity.sessions WHERE id=$2::uuid AND revoked_at IS NULL),
(SELECT count(*) FROM identity.authentication_events WHERE account_id=$3::uuid AND reason='session_revoked'),
(SELECT count(*) FROM platform.audit_events WHERE actor_public_id=$3::uuid AND action='identity.session.revoke')`, otherID, outsiderSessionID, ownerID).Scan(&revoked, &outsiderActive, &events, &audits); err != nil {
		t.Fatal(err)
	}
	if revoked != 1 || outsiderActive != 1 || events != 1 || audits != 1 {
		t.Fatalf("unexpected session security proof revoked=%d outsider=%d events=%d audits=%d", revoked, outsiderActive, events, audits)
	}
}
