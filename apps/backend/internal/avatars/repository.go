package avatars

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("avatar account not found")

type AccountStyle struct {
	DisplayName string
	Background  string
	Color       string
}

type Repository interface {
	FindStyle(context.Context, string) (AccountStyle, error)
}

type PostgresRepository struct{ pool *pgxpool.Pool }

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (repository *PostgresRepository) FindStyle(ctx context.Context, identifier string) (AccountStyle, error) {
	var style AccountStyle
	err := repository.pool.QueryRow(ctx, `
SELECT account.display_name,
       COALESCE(profile.avatar_settings->>'background',''),
       COALESCE(profile.avatar_settings->>'color','')
FROM identity.accounts account
LEFT JOIN identity.account_profiles profile ON profile.account_id=account.id
WHERE account.deleted_at IS NULL AND (account.id::text=$1 OR account.legacy_id::text=$1)
LIMIT 1`, identifier).Scan(&style.DisplayName, &style.Background, &style.Color)
	if errors.Is(err, pgx.ErrNoRows) {
		return AccountStyle{}, ErrNotFound
	}
	if err != nil {
		return AccountStyle{}, fmt.Errorf("query avatar style: %w", err)
	}
	return style, nil
}
