package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"lms.local/platform/internal/platform/config"
)

type manifest struct {
	SchemaVersion  int             `json:"schema_version"`
	Source         string          `json:"source"`
	Database       string          `json:"database"`
	GeneratedAt    time.Time       `json:"generated_at"`
	CatalogSHA256  string          `json:"catalog_sha256"`
	BatchSize      int             `json:"batch_size"`
	DomainFilter   *string         `json:"domain_filter"`
	SourcePosition *sourcePosition `json:"source_position"`
	Anonymization  json.RawMessage `json:"anonymization"`
	TableCount     int             `json:"table_count"`
	RowCount       int64           `json:"row_count"`
	Tables         []manifestTable `json:"tables"`
}

type sourcePosition struct {
	Type            string  `json:"type"`
	File            string  `json:"file"`
	Position        uint32  `json:"position"`
	ExecutedGTIDSet *string `json:"executed_gtid_set"`
}

type manifestTable struct {
	Table        string          `json:"table"`
	Domain       string          `json:"domain"`
	Disposition  string          `json:"disposition"`
	TargetSchema string          `json:"target_schema"`
	KeyStrategy  string          `json:"key_strategy"`
	Rows         int64           `json:"rows"`
	OrderBy      []string        `json:"order_by"`
	Batches      []manifestBatch `json:"batches"`
}

type manifestBatch struct {
	File   string `json:"file"`
	Rows   int    `json:"rows"`
	SHA256 string `json:"sha256"`
}

func main() {
	exportDirectory := flag.String("export", "", "directory containing the verified MySQL batch export")
	flag.Parse()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if strings.TrimSpace(*exportDirectory) == "" {
		logger.Error("batch export directory is required")
		os.Exit(2)
	}

	root, err := filepath.Abs(*exportDirectory)
	if err != nil {
		logger.Error("resolve batch export directory", "error", err)
		os.Exit(1)
	}
	manifestPath := filepath.Join(root, "manifest.json")
	contents, err := os.ReadFile(manifestPath)
	if err != nil {
		logger.Error("read batch manifest", "error", err)
		os.Exit(1)
	}
	var source manifest
	if err := json.Unmarshal(contents, &source); err != nil {
		logger.Error("decode batch manifest", "error", err)
		os.Exit(1)
	}
	if err := validateManifest(source); err != nil {
		logger.Error("validate batch manifest", "error", err)
		os.Exit(1)
	}
	manifestHash := sha256.Sum256(contents)
	manifestSHA := hex.EncodeToString(manifestHash[:])

	cfg := config.Load()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	pool, err := pgxpool.New(ctx, cfg.PostgresURL)
	if err != nil {
		logger.Error("open PostgreSQL pool", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	runID, err := beginRun(ctx, pool, source, manifestSHA)
	if err != nil {
		logger.Error("begin migration staging run", "error", err)
		os.Exit(1)
	}
	if err := loadManifest(ctx, pool, root, runID, source, logger); err != nil {
		markRunFailed(context.Background(), pool, runID)
		logger.Error("load MySQL batches", "run_id", runID, "error", err)
		os.Exit(1)
	}
	logger.Info("MySQL batch export loaded",
		"run_id", runID,
		"manifest_sha256", manifestSHA,
		"tables", source.TableCount,
		"rows", source.RowCount,
	)
}

func validateManifest(source manifest) error {
	validRaw := (source.SchemaVersion == 1 || source.SchemaVersion == 2) && source.Source == "laravel-mysql"
	validSanitized := source.SchemaVersion == 3 && source.Source == "laravel-mysql-sanitized"
	if !validRaw && !validSanitized {
		return errors.New("unsupported manifest source or schema version")
	}
	if source.SchemaVersion == 2 {
		if source.SourcePosition == nil || source.SourcePosition.Type != "mysql-binlog" ||
			strings.TrimSpace(source.SourcePosition.File) == "" || source.SourcePosition.Position < 4 {
			return errors.New("version 2 manifest requires a valid MySQL binary log position")
		}
	}
	if source.SchemaVersion == 3 {
		if source.SourcePosition != nil || len(source.Anonymization) == 0 || string(source.Anonymization) == "null" {
			return errors.New("version 3 sanitized manifest requires anonymization metadata and cannot contain a live binlog position")
		}
	}
	if source.TableCount != len(source.Tables) || source.TableCount < 1 {
		return errors.New("manifest table count is inconsistent")
	}
	var rows int64
	seen := make(map[string]bool, len(source.Tables))
	for _, table := range source.Tables {
		if table.Table == "" || seen[table.Table] || table.Rows < 0 {
			return fmt.Errorf("invalid or duplicate table %q", table.Table)
		}
		seen[table.Table] = true
		rows += table.Rows
		var batchRows int64
		for _, batch := range table.Batches {
			if batch.Rows < 1 || len(batch.SHA256) != 64 || strings.TrimSpace(batch.File) == "" {
				return fmt.Errorf("invalid batch metadata for %s", table.Table)
			}
			batchRows += int64(batch.Rows)
		}
		if batchRows != table.Rows {
			return fmt.Errorf("batch row total for %s is %d, expected %d", table.Table, batchRows, table.Rows)
		}
	}
	if rows != source.RowCount {
		return fmt.Errorf("manifest row total is %d, expected %d", rows, source.RowCount)
	}
	return nil
}

func beginRun(ctx context.Context, pool *pgxpool.Pool, source manifest, manifestSHA string) (string, error) {
	metadata, _ := json.Marshal(map[string]any{
		"batch_size":      source.BatchSize,
		"domain_filter":   source.DomainFilter,
		"schema_version":  source.SchemaVersion,
		"source_position": source.SourcePosition,
		"anonymization":   source.Anonymization,
	})
	var runID string
	err := pool.QueryRow(ctx, `
INSERT INTO migration.runs (
    source, source_database, manifest_sha256, catalog_sha256, generated_at,
    status, expected_tables, expected_rows, metadata, updated_at
) VALUES ($1, $2, $3, $4, $5, 'loading', $6, $7, $8::jsonb, CURRENT_TIMESTAMP)
ON CONFLICT (manifest_sha256) DO UPDATE SET
    status = 'loading', expected_tables = EXCLUDED.expected_tables,
    expected_rows = EXCLUDED.expected_rows, metadata = EXCLUDED.metadata,
    completed_at = NULL, updated_at = CURRENT_TIMESTAMP
RETURNING id::text`, source.Source, source.Database, manifestSHA, source.CatalogSHA256,
		source.GeneratedAt, source.TableCount, source.RowCount, string(metadata)).Scan(&runID)
	if err != nil {
		return "", fmt.Errorf("upsert migration run: %w", err)
	}
	return runID, nil
}

func loadManifest(ctx context.Context, pool *pgxpool.Pool, root, runID string, source manifest, logger *slog.Logger) error {
	for _, table := range source.Tables {
		if _, err := pool.Exec(ctx, `
INSERT INTO migration.source_tables (
    run_id, table_name, domain, disposition, target_schema, key_strategy,
    expected_rows, loaded_rows, status, error_message, loaded_at
) VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, 0, 'loading', NULL, NULL)
ON CONFLICT (run_id, table_name) DO UPDATE SET
    domain = EXCLUDED.domain, disposition = EXCLUDED.disposition,
    target_schema = EXCLUDED.target_schema, key_strategy = EXCLUDED.key_strategy,
    expected_rows = EXCLUDED.expected_rows, status = 'loading',
    error_message = NULL`, runID, table.Table, table.Domain, table.Disposition,
			table.TargetSchema, table.KeyStrategy, table.Rows); err != nil {
			return fmt.Errorf("upsert source table %s: %w", table.Table, err)
		}

		for index, batch := range table.Batches {
			loaded, err := loadBatch(ctx, pool, root, runID, table.Table, index+1, batch)
			if err != nil {
				_, _ = pool.Exec(context.Background(), `UPDATE migration.source_tables
SET status = 'failed', error_message = $3 WHERE run_id = $1::uuid AND table_name = $2`, runID, table.Table, err.Error())
				return err
			}
			logger.Info("source batch ready", "table", table.Table, "batch", index+1, "rows", batch.Rows, "reused", !loaded)
		}

		var loadedRows int64
		if err := pool.QueryRow(ctx, `
SELECT count(*) FROM migration.source_rows WHERE run_id = $1::uuid AND table_name = $2`, runID, table.Table).Scan(&loadedRows); err != nil {
			return fmt.Errorf("count loaded source table %s: %w", table.Table, err)
		}
		if loadedRows != table.Rows {
			return fmt.Errorf("source table %s loaded %d rows, expected %d", table.Table, loadedRows, table.Rows)
		}
		if _, err := pool.Exec(ctx, `
UPDATE migration.source_tables
SET loaded_rows = $3, status = 'loaded', loaded_at = CURRENT_TIMESTAMP, error_message = NULL
WHERE run_id = $1::uuid AND table_name = $2`, runID, table.Table, loadedRows); err != nil {
			return fmt.Errorf("complete source table %s: %w", table.Table, err)
		}
	}

	var loadedTables int
	var loadedRows int64
	if err := pool.QueryRow(ctx, `
SELECT count(*) FILTER (WHERE status = 'loaded'), COALESCE(sum(loaded_rows), 0)
FROM migration.source_tables WHERE run_id = $1::uuid`, runID).Scan(&loadedTables, &loadedRows); err != nil {
		return fmt.Errorf("reconcile migration staging run: %w", err)
	}
	if loadedTables != source.TableCount || loadedRows != source.RowCount {
		return fmt.Errorf("staging reconciliation mismatch: tables %d/%d rows %d/%d", loadedTables, source.TableCount, loadedRows, source.RowCount)
	}
	_, err := pool.Exec(ctx, `
UPDATE migration.runs
SET status = 'loaded', loaded_tables = $2, loaded_rows = $3,
    completed_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP
WHERE id = $1::uuid`, runID, loadedTables, loadedRows)
	if err != nil {
		return fmt.Errorf("complete migration staging run: %w", err)
	}
	return nil
}

func loadBatch(ctx context.Context, pool *pgxpool.Pool, root, runID, tableName string, batchNumber int, batch manifestBatch) (bool, error) {
	path, err := safeBatchPath(root, batch.File)
	if err != nil {
		return false, fmt.Errorf("resolve %s batch %d: %w", tableName, batchNumber, err)
	}
	checksum, err := fileSHA256(path)
	if err != nil {
		return false, fmt.Errorf("hash %s batch %d: %w", tableName, batchNumber, err)
	}
	if checksum != strings.ToLower(batch.SHA256) {
		return false, fmt.Errorf("checksum mismatch for %s batch %d", tableName, batchNumber)
	}

	var existingChecksum, existingStatus string
	var existingRows int
	err = pool.QueryRow(ctx, `
SELECT checksum_sha256, status, loaded_rows
FROM migration.source_batches
WHERE run_id = $1::uuid AND table_name = $2 AND batch_number = $3`, runID, tableName, batchNumber).
		Scan(&existingChecksum, &existingStatus, &existingRows)
	if err == nil && existingChecksum == checksum && existingStatus == "loaded" && existingRows == batch.Rows {
		var rowCount int
		if countErr := pool.QueryRow(ctx, `
SELECT count(*) FROM migration.source_rows
WHERE run_id = $1::uuid AND table_name = $2 AND batch_number = $3`, runID, tableName, batchNumber).Scan(&rowCount); countErr == nil && rowCount == batch.Rows {
			return false, nil
		}
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return false, fmt.Errorf("inspect existing batch: %w", err)
	}

	rows, err := readBatch(path, runID, tableName, batchNumber, batch.Rows)
	if err != nil {
		return false, fmt.Errorf("read %s batch %d: %w", tableName, batchNumber, err)
	}
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return false, fmt.Errorf("begin batch transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx, `
INSERT INTO migration.source_batches (
    run_id, table_name, batch_number, relative_path, checksum_sha256,
    expected_rows, loaded_rows, status, error_message, loaded_at
) VALUES ($1::uuid, $2, $3, $4, $5, $6, 0, 'loading', NULL, NULL)
ON CONFLICT (run_id, table_name, batch_number) DO UPDATE SET
    relative_path = EXCLUDED.relative_path, checksum_sha256 = EXCLUDED.checksum_sha256,
    expected_rows = EXCLUDED.expected_rows, loaded_rows = 0,
    status = 'loading', error_message = NULL, loaded_at = NULL`,
		runID, tableName, batchNumber, batch.File, checksum, batch.Rows); err != nil {
		return false, fmt.Errorf("upsert source batch: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM migration.source_rows
WHERE run_id = $1::uuid AND table_name = $2 AND batch_number = $3`, runID, tableName, batchNumber); err != nil {
		return false, fmt.Errorf("clear source batch rows: %w", err)
	}
	count, err := tx.CopyFrom(ctx, pgx.Identifier{"migration", "source_rows"},
		[]string{"run_id", "table_name", "batch_number", "row_number", "payload", "payload_sha256"},
		pgx.CopyFromRows(rows))
	if err != nil {
		return false, fmt.Errorf("copy source batch rows: %w", err)
	}
	if count != int64(batch.Rows) {
		return false, fmt.Errorf("copied %d rows, expected %d", count, batch.Rows)
	}
	if _, err := tx.Exec(ctx, `
UPDATE migration.source_batches
SET loaded_rows = $4, status = 'loaded', loaded_at = CURRENT_TIMESTAMP
WHERE run_id = $1::uuid AND table_name = $2 AND batch_number = $3`, runID, tableName, batchNumber, batch.Rows); err != nil {
		return false, fmt.Errorf("complete source batch: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit source batch: %w", err)
	}
	return true, nil
}

func readBatch(path, runID, tableName string, batchNumber, expectedRows int) ([][]any, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 64*1024*1024)
	rows := make([][]any, 0, expectedRows)
	for scanner.Scan() {
		raw := append([]byte(nil), scanner.Bytes()...)
		var payload map[string]any
		if err := json.Unmarshal(raw, &payload); err != nil {
			return nil, fmt.Errorf("row %d is not valid JSON: %w", len(rows)+1, err)
		}
		normalized, err := json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("normalize row %d: %w", len(rows)+1, err)
		}
		hash := sha256.Sum256(raw)
		rows = append(rows, []any{runID, tableName, batchNumber, len(rows) + 1, normalized, hex.EncodeToString(hash[:])})
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if len(rows) != expectedRows {
		return nil, fmt.Errorf("batch contains %d rows, expected %d", len(rows), expectedRows)
	}
	return rows, nil
}

func safeBatchPath(root, relative string) (string, error) {
	if filepath.IsAbs(relative) {
		return "", errors.New("absolute batch paths are forbidden")
	}
	path := filepath.Join(root, filepath.FromSlash(relative))
	resolved, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(root, resolved)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errors.New("batch path escapes export root")
	}
	return resolved, nil
}

func fileSHA256(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func markRunFailed(ctx context.Context, pool *pgxpool.Pool, runID string) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, _ = pool.Exec(ctx, `UPDATE migration.runs
SET status = 'failed', updated_at = CURRENT_TIMESTAMP WHERE id = $1::uuid`, runID)
}
