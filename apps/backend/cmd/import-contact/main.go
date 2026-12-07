package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"lms.local/platform/internal/platform/config"
)

func main() {
	runID := flag.String("run", "", "loaded/reconciled migration run UUID used as the contact source")
	strict := flag.Bool("strict-counts", true, "require exact legacy contact row counts")
	flag.Parse()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	pool, err := pgxpool.New(ctx, config.Load().PostgresURL)
	if err != nil {
		logger.Error("open PostgreSQL pool", "error", err)
		os.Exit(1)
	}
	defer pool.Close()
	selected, err := resolveRun(ctx, pool, strings.TrimSpace(*runID))
	if err != nil {
		logger.Error("resolve migration run", "error", err)
		os.Exit(1)
	}
	count, err := importContacts(ctx, pool, selected, *strict)
	if err != nil {
		logger.Error("import contacts", "run_id", selected, "error", err)
		os.Exit(1)
	}
	logger.Info("contacts imported", "run_id", selected, "messages", count)
}

func resolveRun(ctx context.Context, pool *pgxpool.Pool, requested string) (string, error) {
	query := `SELECT run.id::text FROM migration.runs run WHERE run.status IN ('loaded','reconciled')
AND EXISTS(SELECT 1 FROM migration.active_source_rows row WHERE row.run_id=run.id)`
	arguments := []any{}
	if requested != "" {
		query += ` AND run.id=$1::uuid`
		arguments = append(arguments, requested)
	}
	query += ` ORDER BY run.started_at DESC LIMIT 1`
	var id string
	if err := pool.QueryRow(ctx, query, arguments...).Scan(&id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", errors.New("no loaded or reconciled migration run is available")
		}
		return "", err
	}
	return id, nil
}

func importContacts(ctx context.Context, pool *pgxpool.Pool, runID string, strict bool) (int, error) {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('platform-contact-import')); SET LOCAL TIME ZONE 'UTC'`); err != nil {
		return 0, err
	}
	if _, err = tx.Exec(ctx, `
WITH source AS (
  SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='contacts'
)
INSERT INTO platform.contact_messages(
  id,legacy_id,account_id,request_id,request_hash,name,email,phone,subject,message,status,reply,submitted_at,replied_at,updated_at
)
SELECT md5('platform-contact:'||(payload->>'id'))::uuid,
       (payload->>'id')::bigint,NULL,md5('platform-contact-request:'||(payload->>'id'))::uuid,
       md5(jsonb_build_object('name',payload->>'name','email',payload->>'email','phone',payload->>'phone','subject',payload->>'subject','message',payload->>'message')::text)
       || md5('contact:'||jsonb_build_object('name',payload->>'name','email',payload->>'email','phone',payload->>'phone','subject',payload->>'subject','message',payload->>'message')::text),
       left(CASE WHEN char_length(btrim(COALESCE(payload->>'name','')))>=2 THEN btrim(payload->>'name') ELSE 'Contact #'||(payload->>'id') END,120),
       left(lower(COALESCE(NULLIF(btrim(payload->>'email'),''),'legacy-contact-'||(payload->>'id')||'@invalid.local')),254),
       left(CASE WHEN char_length(btrim(COALESCE(payload->>'phone','')))>=5 THEN btrim(payload->>'phone') ELSE '00000' END,40),
       left(CASE WHEN char_length(btrim(COALESCE(payload->>'subject','')))>=3 THEN btrim(payload->>'subject') ELSE 'Message de contact' END,200),
       left(CASE WHEN char_length(btrim(COALESCE(payload->>'message','')))>=10 THEN btrim(payload->>'message') ELSE 'Message historique incomplet.' END,10000),
       CASE WHEN payload->>'status'='replied' AND char_length(btrim(COALESCE(payload->>'reply',''))) > 0 THEN 'replied' ELSE 'pending' END,
       NULLIF(payload->>'reply',''),
       COALESCE(to_timestamp(NULLIF(payload->>'created_at','')::double precision),CURRENT_TIMESTAMP),
       CASE WHEN payload->>'status'='replied' AND char_length(btrim(COALESCE(payload->>'reply',''))) > 0 THEN COALESCE(to_timestamp(NULLIF(payload->>'created_at','')::double precision),CURRENT_TIMESTAMP) END,
       COALESCE(to_timestamp(NULLIF(payload->>'created_at','')::double precision),CURRENT_TIMESTAMP)
FROM source
ON CONFLICT(legacy_id) DO UPDATE SET
  request_hash=EXCLUDED.request_hash,name=EXCLUDED.name,email=EXCLUDED.email,phone=EXCLUDED.phone,
  subject=EXCLUDED.subject,message=EXCLUDED.message,status=EXCLUDED.status,reply=EXCLUDED.reply,
  submitted_at=EXCLUDED.submitted_at,replied_at=EXCLUDED.replied_at,updated_at=EXCLUDED.updated_at`, runID); err != nil {
		return 0, fmt.Errorf("import contact messages: %w", err)
	}
	if _, err = tx.Exec(ctx, `DELETE FROM platform.contact_messages target WHERE target.legacy_id IS NOT NULL AND target.legacy_id>0 AND NOT EXISTS(
SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='contacts' AND (source.payload->>'id')::bigint=target.legacy_id)`, runID); err != nil {
		return 0, fmt.Errorf("reconcile removed contact messages: %w", err)
	}
	var expected, actual int
	if err = tx.QueryRow(ctx, `SELECT count(*)::int FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='contacts'`, runID).Scan(&expected); err != nil {
		return 0, err
	}
	if err = tx.QueryRow(ctx, `SELECT count(*)::int FROM platform.contact_messages WHERE legacy_id IS NOT NULL AND legacy_id>0`).Scan(&actual); err != nil {
		return 0, err
	}
	if (strict && actual != expected) || (!strict && actual < expected) {
		return 0, fmt.Errorf("contact reconciliation failed: source=%d target=%d", expected, actual)
	}
	if err = tx.Commit(ctx); err != nil {
		return 0, err
	}
	return actual, nil
}
