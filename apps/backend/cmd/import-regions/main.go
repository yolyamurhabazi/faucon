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
	runID := flag.String("run", "", "loaded or reconciled source run UUID")
	flag.Parse()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool, err := pgxpool.New(ctx, config.Load().PostgresURL)
	if err != nil {
		logger.Error("open PostgreSQL", "error", err)
		os.Exit(1)
	}
	defer pool.Close()
	selected, err := resolveRun(ctx, pool, strings.TrimSpace(*runID))
	if err != nil {
		logger.Error("resolve migration run", "error", err)
		os.Exit(1)
	}
	if err := importRegions(ctx, pool, selected); err != nil {
		logger.Error("import regions", "run_id", selected, "error", err)
		os.Exit(1)
	}
	logger.Info("regions imported", "run_id", selected)
}

func resolveRun(ctx context.Context, pool *pgxpool.Pool, requested string) (string, error) {
	query := `SELECT run.id::text FROM migration.runs run WHERE run.status IN ('loaded','reconciled') AND EXISTS(SELECT 1 FROM migration.active_source_rows row WHERE row.run_id=run.id)`
	arguments := []any{}
	if requested != "" {
		query += ` AND run.id=$1::uuid`
		arguments = append(arguments, requested)
	}
	query += ` ORDER BY run.started_at DESC LIMIT 1`
	var id string
	if err := pool.QueryRow(ctx, query, arguments...).Scan(&id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", errors.New("no loaded or reconciled source run is available")
		}
		return "", err
	}
	return id, nil
}

func importRegions(ctx context.Context, pool *pgxpool.Pool, runID string) error {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('platform-regions-import')); SET LOCAL TIME ZONE 'UTC'`); err != nil {
		return err
	}
	steps := []struct{ regionType, query string }{
		{"country", `INSERT INTO platform.regions(id,legacy_id,region_type,title,created_at)
SELECT md5('platform-region:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,'country',payload->>'title',to_timestamp((payload->>'created_at')::double precision)
FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='regions' AND payload->>'type'='country'
ON CONFLICT(legacy_id) DO UPDATE SET title=EXCLUDED.title,created_at=EXCLUDED.created_at`},
		{"province", `INSERT INTO platform.regions(id,legacy_id,region_type,title,country_id,created_at)
SELECT md5('platform-region:'||(source.payload->>'id'))::uuid,(source.payload->>'id')::bigint,'province',source.payload->>'title',country.id,to_timestamp((source.payload->>'created_at')::double precision)
FROM migration.active_source_rows source JOIN platform.regions country ON country.legacy_id=(source.payload->>'country_id')::bigint AND country.region_type='country'
WHERE source.run_id=$1::uuid AND source.table_name='regions' AND source.payload->>'type'='province'
ON CONFLICT(legacy_id) DO UPDATE SET title=EXCLUDED.title,country_id=EXCLUDED.country_id,created_at=EXCLUDED.created_at`},
		{"city", `INSERT INTO platform.regions(id,legacy_id,region_type,title,country_id,province_id,created_at)
SELECT md5('platform-region:'||(source.payload->>'id'))::uuid,(source.payload->>'id')::bigint,'city',source.payload->>'title',country.id,province.id,to_timestamp((source.payload->>'created_at')::double precision)
FROM migration.active_source_rows source JOIN platform.regions country ON country.legacy_id=(source.payload->>'country_id')::bigint AND country.region_type='country'
JOIN platform.regions province ON province.legacy_id=(source.payload->>'province_id')::bigint AND province.region_type='province'
WHERE source.run_id=$1::uuid AND source.table_name='regions' AND source.payload->>'type'='city'
ON CONFLICT(legacy_id) DO UPDATE SET title=EXCLUDED.title,country_id=EXCLUDED.country_id,province_id=EXCLUDED.province_id,created_at=EXCLUDED.created_at`},
		{"district", `INSERT INTO platform.regions(id,legacy_id,region_type,title,country_id,province_id,city_id,created_at)
SELECT md5('platform-region:'||(source.payload->>'id'))::uuid,(source.payload->>'id')::bigint,'district',source.payload->>'title',country.id,province.id,city.id,to_timestamp((source.payload->>'created_at')::double precision)
FROM migration.active_source_rows source JOIN platform.regions country ON country.legacy_id=(source.payload->>'country_id')::bigint AND country.region_type='country'
JOIN platform.regions province ON province.legacy_id=(source.payload->>'province_id')::bigint AND province.region_type='province'
JOIN platform.regions city ON city.legacy_id=(source.payload->>'city_id')::bigint AND city.region_type='city'
WHERE source.run_id=$1::uuid AND source.table_name='regions' AND source.payload->>'type'='district'
ON CONFLICT(legacy_id) DO UPDATE SET title=EXCLUDED.title,country_id=EXCLUDED.country_id,province_id=EXCLUDED.province_id,city_id=EXCLUDED.city_id,created_at=EXCLUDED.created_at`},
	}
	for _, step := range steps {
		if _, err = tx.Exec(ctx, step.query, runID); err != nil {
			return fmt.Errorf("import %s regions: %w", step.regionType, err)
		}
	}
	for _, regionType := range []string{"district", "city", "province", "country"} {
		if _, err = tx.Exec(ctx, `DELETE FROM platform.regions target WHERE target.region_type=$2 AND target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='regions' AND (source.payload->>'id')::bigint=target.legacy_id)`, runID, regionType); err != nil {
			return fmt.Errorf("delete stale %s regions: %w", regionType, err)
		}
	}
	var sourceCount, targetCount int
	if err = tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='regions'),(SELECT count(*) FROM platform.regions WHERE legacy_id IS NOT NULL)`, runID).Scan(&sourceCount, &targetCount); err != nil {
		return err
	}
	if sourceCount != targetCount {
		return fmt.Errorf("region reconciliation mismatch: source=%d target=%d", sourceCount, targetCount)
	}
	return tx.Commit(ctx)
}
