package avatars

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresRepositoryReturnsOnlyPublicAvatarStyle(t *testing.T) {
	databaseURL := os.Getenv("LMS_TEST_POSTGRES_URL")
	if databaseURL == "" {
		t.Skip("LMS_TEST_POSTGRES_URL is not configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	accountID := uuid.NewString()
	legacyID := time.Now().UnixMilli()
	defer func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM identity.accounts WHERE id=$1::uuid`, accountID)
	}()
	if _, err = pool.Exec(ctx, `INSERT INTO identity.accounts(id,legacy_id,display_name,status,username,email) VALUES($1::uuid,$2,'Avatar Test','active',$3,$4)`, accountID, legacyID, "avatar-test-"+accountID, accountID+"@example.test"); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO identity.account_profiles(account_id,avatar_settings) VALUES($1::uuid,'{"background":"112233","color":"fedcba","private":"must-not-leave"}'::jsonb)`, accountID); err != nil {
		t.Fatal(err)
	}
	style, err := NewPostgresRepository(pool).FindStyle(ctx, accountID)
	if err != nil || style.DisplayName != "Avatar Test" || style.Background != "112233" || style.Color != "fedcba" {
		t.Fatalf("style=%#v err=%v", style, err)
	}
	legacyStyle, err := NewPostgresRepository(pool).FindStyle(ctx, strconv.FormatInt(legacyID, 10))
	if err != nil || legacyStyle != style {
		t.Fatalf("legacy style=%#v err=%v", legacyStyle, err)
	}
}
