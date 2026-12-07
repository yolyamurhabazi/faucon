package projectworkspace

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresRepositoryProjectCreationIsIdempotentAndAudited(t *testing.T) {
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

	accountID, key := uuid.NewString(), uuid.NewString()
	var projectID string
	defer func() {
		if projectID != "" {
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.outbox_events WHERE aggregate_type='professional_project' AND aggregate_id=$1`, projectID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.audit_events WHERE resource_type='professional_project' AND resource_public_id=$1`, projectID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM professional.projects WHERE id=$1::uuid`, projectID)
		}
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.idempotency_keys WHERE scope=$1 AND idempotency_key=$2`, projectCreateScope, key)
		_, _ = pool.Exec(context.Background(), `DELETE FROM identity.accounts WHERE id=$1::uuid`, accountID)
	}()
	if _, err := pool.Exec(ctx, `INSERT INTO identity.accounts(id,display_name,status,contact_verified) VALUES($1::uuid,'Project QA','active',true)`, accountID); err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool, "http://localhost:3000")
	command := CreateCommand{OwnerID: accountID, IdempotencyKey: key, Title: "Projet Impact QA", Summary: "Preuve", Description: "Détails", DemoURL: "https://demo.example.test", Visibility: "private", LookingForCollaborators: true}
	created, err := repository.Create(ctx, command)
	if err != nil || created.Reused || created.Project.PublicID == "" || created.Project.Status != "published" || created.Project.PublicURL == "" {
		t.Fatalf("created=%#v err=%v", created, err)
	}
	projectID = created.Project.PublicID
	replayed, err := repository.Create(ctx, command)
	if err != nil || !replayed.Reused || replayed.Project.PublicID != projectID {
		t.Fatalf("replayed=%#v err=%v", replayed, err)
	}
	divergent := command
	divergent.Title = "Projet divergent"
	if _, err := repository.Create(ctx, divergent); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("expected idempotency conflict, got %v", err)
	}
	page, err := repository.ListOwned(ctx, accountID, 1, 12)
	if err != nil || page.Page.Total != 1 || len(page.Projects) != 1 || page.Projects[0].PublicID != projectID || page.Projects[0].Visibility != "private" {
		t.Fatalf("page=%#v err=%v", page, err)
	}
	var outbox, audit int
	if err := pool.QueryRow(ctx, `SELECT
(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='professional_project' AND aggregate_id=$1),
(SELECT count(*) FROM platform.audit_events WHERE resource_type='professional_project' AND resource_public_id=$1)`, projectID).Scan(&outbox, &audit); err != nil {
		t.Fatal(err)
	}
	if outbox != 1 || audit != 1 {
		t.Fatalf("trace outbox=%d audit=%d", outbox, audit)
	}
}
