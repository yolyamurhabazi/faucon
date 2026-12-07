package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"lms.local/platform/internal/platform/config"
)

type dataCatalog struct {
	Tables []catalogTable `json:"tables"`
}

type catalogTable struct {
	Table       string         `json:"table"`
	Disposition string         `json:"disposition"`
	Indexes     []catalogIndex `json:"indexes"`
}

type catalogIndex struct {
	Name    string   `json:"name"`
	Unique  bool     `json:"unique"`
	Columns []string `json:"columns"`
}

type runSummary struct {
	ID             string
	ManifestSHA256 string
	GeneratedAt    time.Time
	ExpectedRows   int64
}

func main() {
	runID := flag.String("run", "", "reconciled migration run UUID; defaults to latest")
	catalogPath := flag.String("catalog", "", "path to data-catalog.mysql.json")
	flag.Parse()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if strings.TrimSpace(*catalogPath) == "" {
		logger.Error("data catalog path is required")
		os.Exit(2)
	}
	keys, err := readCatalogKeys(*catalogPath)
	if err != nil {
		logger.Error("read data catalog", "error", err)
		os.Exit(1)
	}

	cfg := config.Load()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	pool, err := pgxpool.New(ctx, cfg.PostgresURL)
	if err != nil {
		logger.Error("open PostgreSQL pool", "error", err)
		os.Exit(1)
	}
	defer pool.Close()
	run, err := selectRun(ctx, pool, strings.TrimSpace(*runID))
	if err != nil {
		logger.Error("select migration run", "error", err)
		os.Exit(1)
	}

	inserted, err := materialize(ctx, pool, run, keys, logger)
	if err != nil {
		logger.Error("materialize current source state", "run_id", run.ID, "error", err)
		os.Exit(1)
	}
	logger.Info("current source state materialized",
		"run_id", run.ID,
		"inserted", inserted,
		"expected_rows", run.ExpectedRows,
		"tables", len(keys),
	)
}

func readCatalogKeys(path string) (map[string][]string, error) {
	contents, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var catalog dataCatalog
	if err := json.Unmarshal(contents, &catalog); err != nil {
		return nil, fmt.Errorf("decode catalog: %w", err)
	}
	keys := make(map[string][]string)
	for _, table := range catalog.Tables {
		if table.Disposition == "rebuild" {
			continue
		}
		key := stableKeyColumns(table.Indexes)
		if len(key) == 0 {
			return nil, fmt.Errorf("table %s has no stable key", table.Table)
		}
		keys[table.Table] = key
	}
	if len(keys) == 0 {
		return nil, errors.New("catalog contains no materializable tables")
	}
	return keys, nil
}

func stableKeyColumns(indexes []catalogIndex) []string {
	for _, index := range indexes {
		if index.Name == "PRIMARY" && len(index.Columns) > 0 {
			return append([]string(nil), index.Columns...)
		}
	}
	for _, index := range indexes {
		if index.Unique && len(index.Columns) > 0 {
			return append([]string(nil), index.Columns...)
		}
	}
	return nil
}

func selectRun(ctx context.Context, pool *pgxpool.Pool, requested string) (runSummary, error) {
	query := `SELECT id::text, manifest_sha256, generated_at, expected_rows
FROM migration.runs WHERE status = 'reconciled'`
	args := []any{}
	if requested != "" {
		query += " AND id = $1::uuid"
		args = append(args, requested)
	}
	query += " ORDER BY started_at DESC LIMIT 1"
	var run runSummary
	err := pool.QueryRow(ctx, query, args...).Scan(&run.ID, &run.ManifestSHA256, &run.GeneratedAt, &run.ExpectedRows)
	if errors.Is(err, pgx.ErrNoRows) {
		return runSummary{}, errors.New("no reconciled migration run found")
	}
	if err != nil {
		return runSummary{}, err
	}
	return run, nil
}

func materialize(ctx context.Context, pool *pgxpool.Pool, run runSummary, keys map[string][]string, logger *slog.Logger) (int64, error) {
	tables := make([]string, 0, len(keys))
	for table := range keys {
		tables = append(tables, table)
	}
	sort.Strings(tables)
	inserted := int64(0)
	for _, table := range tables {
		rows, err := pool.Query(ctx, `SELECT payload FROM migration.source_rows
WHERE run_id = $1::uuid AND table_name = $2 ORDER BY batch_number, row_number`, run.ID, table)
		if err != nil {
			return inserted, fmt.Errorf("read snapshot rows for %s: %w", table, err)
		}
		loadRows := make([][]any, 0)
		for rows.Next() {
			var payloadBytes []byte
			if err := rows.Scan(&payloadBytes); err != nil {
				rows.Close()
				return inserted, fmt.Errorf("scan snapshot row for %s: %w", table, err)
			}
			var payload map[string]any
			if err := json.Unmarshal(payloadBytes, &payload); err != nil {
				rows.Close()
				return inserted, fmt.Errorf("decode snapshot row for %s: %w", table, err)
			}
			sourceKey, err := buildSourceKey(keys[table], payload)
			if err != nil {
				rows.Close()
				return inserted, fmt.Errorf("build source key for %s: %w", table, err)
			}
			keyBytes, _ := json.Marshal(sourceKey)
			keyHash := sha256.Sum256(keyBytes)
			loadRows = append(loadRows, []any{
				run.ID, table, hex.EncodeToString(keyHash[:]), keyBytes, payloadBytes,
				"snapshot:" + run.ManifestSHA256, run.GeneratedAt,
			})
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return inserted, fmt.Errorf("iterate snapshot rows for %s: %w", table, err)
		}
		rows.Close()
		if len(loadRows) == 0 {
			continue
		}
		count, err := loadTable(ctx, pool, loadRows)
		if err != nil {
			return inserted, fmt.Errorf("materialize table %s: %w", table, err)
		}
		inserted += count
		logger.Info("source table materialized", "table", table, "snapshot_rows", len(loadRows), "inserted", count)
	}

	var snapshotRows, activeRows int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM migration.source_rows WHERE run_id = $1::uuid`, run.ID).Scan(&snapshotRows); err != nil {
		return inserted, err
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM migration.current_rows
WHERE run_id = $1::uuid AND deleted_at IS NULL`, run.ID).Scan(&activeRows); err != nil {
		return inserted, err
	}
	if snapshotRows != run.ExpectedRows || activeRows != snapshotRows {
		return inserted, fmt.Errorf("materialization reconciliation mismatch: expected=%d snapshot=%d current=%d", run.ExpectedRows, snapshotRows, activeRows)
	}
	if err := saveReconciliation(ctx, pool, run.ID, snapshotRows, activeRows); err != nil {
		return inserted, err
	}
	return inserted, nil
}

func loadTable(ctx context.Context, pool *pgxpool.Pool, rows [][]any) (int64, error) {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE current_rows_load (
    run_id uuid, table_name text, source_key_sha256 char(64), source_key jsonb,
    payload jsonb, source_position text, changed_at timestamptz
) ON COMMIT DROP`); err != nil {
		return 0, err
	}
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"current_rows_load"},
		[]string{"run_id", "table_name", "source_key_sha256", "source_key", "payload", "source_position", "changed_at"},
		pgx.CopyFromRows(rows)); err != nil {
		return 0, err
	}
	result, err := tx.Exec(ctx, `
INSERT INTO migration.current_rows (
    run_id, table_name, source_key_sha256, source_key, payload,
    source_position, changed_at
)
SELECT run_id, table_name, source_key_sha256, source_key, payload,
       source_position, changed_at
FROM current_rows_load
ON CONFLICT (run_id, table_name, source_key_sha256) DO NOTHING`)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return result.RowsAffected(), nil
}

func buildSourceKey(columns []string, payload map[string]any) (map[string]any, error) {
	key := make(map[string]any, len(columns))
	for _, column := range columns {
		value, exists := payload[column]
		if !exists {
			return nil, fmt.Errorf("key column %s is missing", column)
		}
		key[column] = value
	}
	return key, nil
}

func saveReconciliation(ctx context.Context, pool *pgxpool.Pool, runID string, expected, actual int64) error {
	expectedJSON, _ := json.Marshal(map[string]any{"rows": expected})
	actualJSON, _ := json.Marshal(map[string]any{"rows": actual})
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx, `DELETE FROM migration.reconciliation_results
WHERE run_id = $1::uuid AND domain = 'migration' AND check_name = 'materialized_current_rows'`, runID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO migration.reconciliation_results (
    run_id, domain, check_name, expected_value, actual_value, passed, details
) VALUES ($1::uuid, 'migration', 'materialized_current_rows', $2::jsonb, $3::jsonb, $4, '{}'::jsonb)`,
		runID, string(expectedJSON), string(actualJSON), expected == actual); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
