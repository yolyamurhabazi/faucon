package contact

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresRepository struct{ pool *pgxpool.Pool }

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (repository *PostgresRepository) Settings(ctx context.Context) (Settings, error) {
	var value Settings
	err := repository.pool.QueryRow(ctx, `
SELECT phone_numbers,email_addresses,COALESCE(address,''),latitude::float8,longitude::float8,map_zoom,
       COALESCE(additional_title,''),COALESCE(additional_body,''),COALESCE(additional_image,'')
FROM platform.contact_settings WHERE singleton=true`).Scan(
		&value.PhoneNumbers, &value.EmailAddresses, &value.Address, &value.Latitude, &value.Longitude,
		&value.MapZoom, &value.AdditionalTitle, &value.AdditionalBody, &value.AdditionalImage,
	)
	if err != nil {
		return Settings{}, fmt.Errorf("load contact settings: %w", err)
	}
	return value, nil
}

func (repository *PostgresRepository) Submit(ctx context.Context, accountID, requestID, requestHash string, input Submission) (Receipt, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return Receipt{}, fmt.Errorf("begin contact submission: %w", err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	var receipt Receipt
	err = tx.QueryRow(ctx, `
INSERT INTO platform.contact_messages(account_id,request_id,request_hash,name,email,phone,subject,message)
VALUES(NULLIF($1,'')::uuid,$2::uuid,$3,$4,$5,$6,$7,$8)
ON CONFLICT(request_id) DO NOTHING
RETURNING id::text,status,submitted_at`, accountID, requestID, requestHash,
		input.Name, input.Email, input.Phone, input.Subject, input.Message,
	).Scan(&receipt.PublicID, &receipt.Status, &receipt.SubmittedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		var existingHash string
		if err = tx.QueryRow(ctx, `SELECT id::text,status,submitted_at,request_hash FROM platform.contact_messages WHERE request_id=$1::uuid`, requestID).
			Scan(&receipt.PublicID, &receipt.Status, &receipt.SubmittedAt, &existingHash); err != nil {
			return Receipt{}, fmt.Errorf("load replayed contact submission: %w", err)
		}
		if existingHash != requestHash {
			return Receipt{}, ErrIdempotencyConflict
		}
		receipt.Reused = true
		if err = tx.Commit(ctx); err != nil {
			return Receipt{}, fmt.Errorf("commit replayed contact submission: %w", err)
		}
		return receipt, nil
	}
	if err != nil {
		return Receipt{}, fmt.Errorf("insert contact submission: %w", err)
	}

	if _, err = tx.Exec(ctx, `
INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata)
VALUES('contact_message',$1,'ContactMessageSubmitted',
       jsonb_build_object('contact_message_public_id',$1::text),
       '{"contains_private_data":false}'::jsonb)`, receipt.PublicID); err != nil {
		return Receipt{}, fmt.Errorf("record contact submission event: %w", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return Receipt{}, fmt.Errorf("commit contact submission: %w", err)
	}
	return receipt, nil
}
