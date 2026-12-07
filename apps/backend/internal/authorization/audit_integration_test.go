package authorization

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestImportedAuthorizationParity(t *testing.T) {
	databaseURL := os.Getenv("LMS_TEST_POSTGRES_URL")
	if databaseURL == "" {
		t.Skip("LMS_TEST_POSTGRES_URL is not configured")
	}
	contract, err := os.Open(filepath.Join("..", "..", "api", "openapi.v3.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer contract.Close()
	policies, err := FromOpenAPI(contract)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(context.Background(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	nativeRoleID := uuid.NewString()
	if _, err := pool.Exec(context.Background(), `INSERT INTO identity.roles(id,code) VALUES($1::uuid,$2)`, nativeRoleID, "qa_native_parity_"+nativeRoleID[:8]); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(context.Background(), `DELETE FROM identity.roles WHERE id=$1::uuid`, nativeRoleID)
	if _, err := pool.Exec(context.Background(), `INSERT INTO identity.role_permissions(role_id,permission_id,allowed) SELECT $1::uuid,id,true FROM identity.permissions ORDER BY code LIMIT 1`, nativeRoleID); err != nil {
		t.Fatal(err)
	}
	report, err := Audit(context.Background(), pool, policies, time.Unix(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := report.Validate(); err != nil {
		t.Fatal(err)
	}
}
