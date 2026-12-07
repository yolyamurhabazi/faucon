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
	"os/signal"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	platformcdc "lms.local/platform/internal/platform/cdc"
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

type deltaEvent struct {
	ID             string
	TransactionID  string
	TableName      string
	Operation      string
	SourcePosition string
	SourceKey      []byte
	Payload        []byte
	EventSHA256    string
	CapturedAt     time.Time
	EventIndex     int
}

func main() {
	runID := flag.String("run", "", "reconciled migration run UUID; defaults to latest")
	catalogPath := flag.String("catalog", "", "path to data-catalog.mysql.json")
	maxTransactions := flag.Int("max-transactions", 0, "maximum transactions to apply; zero applies the full backlog")
	pollInterval := flag.Duration("poll-interval", 0, "continuously drain the backlog at this interval; zero runs once")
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
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pool, err := pgxpool.New(ctx, cfg.PostgresURL)
	if err != nil {
		logger.Error("open PostgreSQL pool", "error", err)
		os.Exit(1)
	}
	defer pool.Close()
	selectedRun, err := selectRun(ctx, pool, strings.TrimSpace(*runID))
	if err != nil {
		logger.Error("select migration run", "error", err)
		os.Exit(1)
	}
	heartbeats := platformcdc.NewHeartbeatStore(pool)
	heartbeatName := platformcdc.WorkerName("apply")
	if err := heartbeats.Start(ctx, heartbeatName, "apply", selectedRun, map[string]any{"mode": "backlog"}); err != nil {
		logger.Error("start CDC apply heartbeat", "error", err)
		os.Exit(1)
	}
	pulseContext, stopPulse := context.WithCancel(ctx)
	go heartbeats.Pulse(pulseContext, heartbeatName, 10*time.Second, map[string]any{"mode": "backlog"})

	totalEvents, totalTransactions := 0, 0
	for {
		iterationContext, cancel := context.WithTimeout(ctx, 10*time.Minute)
		applied, transactions, applyErr := applyBacklog(iterationContext, pool, selectedRun, keys, max(0, *maxTransactions), logger)
		cancel()
		if applyErr != nil && !errors.Is(applyErr, context.Canceled) {
			stopPulse()
			finishContext, finishCancel := context.WithTimeout(context.Background(), 5*time.Second)
			_ = heartbeats.Finish(finishContext, heartbeatName, "failed", map[string]any{"reason": "apply_failed"})
			finishCancel()
			logger.Error("apply MySQL deltas", "run_id", selectedRun, "error", applyErr)
			os.Exit(1)
		}
		totalEvents += applied
		totalTransactions += transactions
		beatContext, beatCancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = heartbeats.Beat(beatContext, heartbeatName, true, map[string]any{
			"mode": "backlog", "events": totalEvents, "transactions": totalTransactions,
		})
		beatCancel()
		if *pollInterval <= 0 || ctx.Err() != nil {
			break
		}
		timer := time.NewTimer(*pollInterval)
		select {
		case <-ctx.Done():
			timer.Stop()
		case <-timer.C:
		}
	}
	stopPulse()
	finishContext, finishCancel := context.WithTimeout(context.Background(), 5*time.Second)
	reason := "backlog_drained"
	if ctx.Err() != nil {
		reason = "clean_shutdown"
	}
	_ = heartbeats.Finish(finishContext, heartbeatName, "stopped", map[string]any{"reason": reason})
	finishCancel()
	logger.Info("MySQL delta backlog applied", "run_id", selectedRun,
		"events", totalEvents, "transactions", totalTransactions, "continuous", *pollInterval > 0)
}

func readCatalogKeys(path string) (map[string][]string, error) {
	contents, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var catalog dataCatalog
	if err := json.Unmarshal(contents, &catalog); err != nil {
		return nil, fmt.Errorf("decode data catalog: %w", err)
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

func selectRun(ctx context.Context, pool *pgxpool.Pool, requested string) (string, error) {
	query := `SELECT id::text FROM migration.runs WHERE status = 'reconciled'`
	args := []any{}
	if requested != "" {
		query += " AND id = $1::uuid"
		args = append(args, requested)
	}
	query += " ORDER BY started_at DESC LIMIT 1"
	var runID string
	err := pool.QueryRow(ctx, query, args...).Scan(&runID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errors.New("no reconciled migration run found")
	}
	if err != nil {
		return "", err
	}
	return runID, nil
}

func applyBacklog(ctx context.Context, pool *pgxpool.Pool, runID string, keys map[string][]string, limit int, logger *slog.Logger) (int, int, error) {
	applied := 0
	transactions := 0
	for limit == 0 || transactions < limit {
		transactionID, err := nextTransaction(ctx, pool, runID)
		if errors.Is(err, pgx.ErrNoRows) {
			break
		}
		if err != nil {
			return applied, transactions, fmt.Errorf("select next delta transaction: %w", err)
		}
		count, firstEventID, err := applyTransaction(ctx, pool, runID, transactionID, keys)
		if err != nil {
			recordFailure(context.Background(), pool, runID, firstEventID, transactionID, "apply_failed", err)
			return applied, transactions, fmt.Errorf("apply transaction %s: %w", transactionID, err)
		}
		applied += count
		transactions++
		logger.Info("delta transaction applied", "transaction_id", transactionID, "events", count)
	}
	if err := saveBacklogReconciliation(ctx, pool, runID); err != nil {
		return applied, transactions, err
	}
	return applied, transactions, nil
}

func nextTransaction(ctx context.Context, pool *pgxpool.Pool, runID string) (string, error) {
	var transactionID string
	err := pool.QueryRow(ctx, `
SELECT transaction_id
FROM migration.delta_events
WHERE run_id = $1::uuid AND applied_at IS NULL AND transaction_id IS NOT NULL
GROUP BY transaction_id
ORDER BY min(captured_at), min(source_file), min(source_log_position), min(event_index)
LIMIT 1`, runID).Scan(&transactionID)
	return transactionID, err
}

func applyTransaction(ctx context.Context, pool *pgxpool.Pool, runID, transactionID string, keys map[string][]string) (int, string, error) {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return 0, "", err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	rows, err := tx.Query(ctx, `
SELECT id::text, transaction_id, table_name, operation, source_position,
       source_key, payload, event_sha256, captured_at, event_index
FROM migration.delta_events
WHERE run_id = $1::uuid AND transaction_id = $2 AND applied_at IS NULL
ORDER BY source_file, source_log_position, event_index, id
FOR UPDATE`, runID, transactionID)
	if err != nil {
		return 0, "", err
	}
	events := make([]deltaEvent, 0)
	for rows.Next() {
		var event deltaEvent
		if err := rows.Scan(&event.ID, &event.TransactionID, &event.TableName, &event.Operation,
			&event.SourcePosition, &event.SourceKey, &event.Payload, &event.EventSHA256,
			&event.CapturedAt, &event.EventIndex); err != nil {
			rows.Close()
			return 0, "", err
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, "", err
	}
	rows.Close()
	if len(events) == 0 {
		return 0, "", errors.New("delta transaction disappeared before locking")
	}
	firstEventID := events[0].ID
	for _, event := range events {
		keyColumns, exists := keys[event.TableName]
		if !exists {
			return 0, firstEventID, fmt.Errorf("table %s is absent from the migration catalog", event.TableName)
		}
		if err := applyEvent(ctx, tx, runID, event, keyColumns); err != nil {
			return 0, firstEventID, err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE migration.delta_events SET applied_at = CURRENT_TIMESTAMP
WHERE run_id = $1::uuid AND transaction_id = $2 AND applied_at IS NULL`, runID, transactionID); err != nil {
		return 0, firstEventID, err
	}
	if _, err := tx.Exec(ctx, `UPDATE migration.delta_apply_failures SET resolved_at = CURRENT_TIMESTAMP
WHERE run_id = $1::uuid AND transaction_id = $2 AND resolved_at IS NULL`, runID, transactionID); err != nil {
		return 0, firstEventID, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, firstEventID, err
	}
	return len(events), firstEventID, nil
}

func applyEvent(ctx context.Context, tx pgx.Tx, runID string, event deltaEvent, keyColumns []string) error {
	var sourceKey map[string]any
	if err := json.Unmarshal(event.SourceKey, &sourceKey); err != nil {
		return fmt.Errorf("decode source key for event %s: %w", event.ID, err)
	}
	oldHash, err := keyHash(sourceKey)
	if err != nil {
		return err
	}
	switch event.Operation {
	case "insert":
		var payload map[string]any
		if err := json.Unmarshal(event.Payload, &payload); err != nil {
			return fmt.Errorf("decode insert payload for event %s: %w", event.ID, err)
		}
		return upsertCurrentRow(ctx, tx, runID, event, sourceKey, oldHash, payload)
	case "delete":
		result, err := tx.Exec(ctx, `UPDATE migration.current_rows
SET source_position = $4, source_event_sha256 = $5, changed_at = $6,
    deleted_at = $6, updated_at = CURRENT_TIMESTAMP
WHERE run_id = $1::uuid AND table_name = $2 AND source_key_sha256 = $3 AND deleted_at IS NULL`,
			runID, event.TableName, oldHash, event.SourcePosition, event.EventSHA256, event.CapturedAt)
		if err != nil {
			return err
		}
		if result.RowsAffected() != 1 {
			return fmt.Errorf("delete event %s did not match one active current row", event.ID)
		}
		return nil
	case "update":
		var envelope struct {
			After map[string]any `json:"after"`
		}
		if err := json.Unmarshal(event.Payload, &envelope); err != nil || envelope.After == nil {
			return fmt.Errorf("decode update payload for event %s: %w", event.ID, err)
		}
		newKey, err := buildSourceKey(keyColumns, envelope.After)
		if err != nil {
			return fmt.Errorf("build updated source key for event %s: %w", event.ID, err)
		}
		newHash, err := keyHash(newKey)
		if err != nil {
			return err
		}
		if newHash != oldHash {
			result, err := tx.Exec(ctx, `UPDATE migration.current_rows
SET deleted_at = $4, source_position = $5, source_event_sha256 = $6,
    changed_at = $4, updated_at = CURRENT_TIMESTAMP
WHERE run_id = $1::uuid AND table_name = $2 AND source_key_sha256 = $3 AND deleted_at IS NULL`,
				runID, event.TableName, oldHash, event.CapturedAt, event.SourcePosition, event.EventSHA256)
			if err != nil {
				return err
			}
			if result.RowsAffected() != 1 {
				return fmt.Errorf("key-changing update event %s did not match one active row", event.ID)
			}
			return upsertCurrentRow(ctx, tx, runID, event, newKey, newHash, envelope.After)
		}
		payloadBytes, _ := json.Marshal(envelope.After)
		result, err := tx.Exec(ctx, `UPDATE migration.current_rows
SET source_key = $4::jsonb, payload = $5::jsonb, source_position = $6,
    source_event_sha256 = $7, changed_at = $8, deleted_at = NULL,
    updated_at = CURRENT_TIMESTAMP
WHERE run_id = $1::uuid AND table_name = $2 AND source_key_sha256 = $3 AND deleted_at IS NULL`,
			runID, event.TableName, oldHash, string(event.SourceKey), string(payloadBytes),
			event.SourcePosition, event.EventSHA256, event.CapturedAt)
		if err != nil {
			return err
		}
		if result.RowsAffected() != 1 {
			return fmt.Errorf("update event %s did not match one active current row", event.ID)
		}
		return nil
	default:
		return fmt.Errorf("unsupported delta operation %q", event.Operation)
	}
}

func upsertCurrentRow(ctx context.Context, tx pgx.Tx, runID string, event deltaEvent,
	sourceKey map[string]any, hash string, payload map[string]any) error {
	keyBytes, _ := json.Marshal(sourceKey)
	payloadBytes, _ := json.Marshal(payload)
	_, err := tx.Exec(ctx, `
INSERT INTO migration.current_rows (
    run_id, table_name, source_key_sha256, source_key, payload,
    source_position, source_event_sha256, changed_at, deleted_at, updated_at
) VALUES ($1::uuid, $2, $3, $4::jsonb, $5::jsonb, $6, $7, $8, NULL, CURRENT_TIMESTAMP)
ON CONFLICT (run_id, table_name, source_key_sha256) DO UPDATE SET
    source_key = EXCLUDED.source_key,
    payload = EXCLUDED.payload,
    source_position = EXCLUDED.source_position,
    source_event_sha256 = EXCLUDED.source_event_sha256,
    changed_at = EXCLUDED.changed_at,
    deleted_at = NULL,
    updated_at = CURRENT_TIMESTAMP`,
		runID, event.TableName, hash, string(keyBytes), string(payloadBytes),
		event.SourcePosition, event.EventSHA256, event.CapturedAt)
	return err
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

func keyHash(key map[string]any) (string, error) {
	encoded, err := json.Marshal(key)
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256(encoded)
	return hex.EncodeToString(hash[:]), nil
}

func recordFailure(ctx context.Context, pool *pgxpool.Pool, runID, eventID, transactionID, code string, failure error) {
	timeout, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	message := failure.Error()
	if len(message) > 1000 {
		message = message[:1000]
	}
	_, _ = pool.Exec(timeout, `
INSERT INTO migration.delta_apply_failures (
    run_id, delta_event_id, transaction_id, error_code, error_message
) VALUES ($1::uuid, NULLIF($2, '')::uuid, $3, $4, $5)
ON CONFLICT (run_id, delta_event_id) DO UPDATE SET
    transaction_id = EXCLUDED.transaction_id,
    error_code = EXCLUDED.error_code,
    error_message = EXCLUDED.error_message,
    attempts = migration.delta_apply_failures.attempts + 1,
    last_failed_at = CURRENT_TIMESTAMP,
    resolved_at = NULL`, runID, eventID, transactionID, code, message)
}

func saveBacklogReconciliation(ctx context.Context, pool *pgxpool.Pool, runID string) error {
	var unapplied, failures int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM migration.delta_events
WHERE run_id = $1::uuid AND applied_at IS NULL`, runID).Scan(&unapplied); err != nil {
		return err
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM migration.delta_apply_failures
WHERE run_id = $1::uuid AND resolved_at IS NULL`, runID).Scan(&failures); err != nil {
		return err
	}
	expected, _ := json.Marshal(map[string]any{"unapplied": int64(0), "failures": int64(0)})
	actual, _ := json.Marshal(map[string]any{"unapplied": unapplied, "failures": failures})
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx, `DELETE FROM migration.reconciliation_results
WHERE run_id = $1::uuid AND domain = 'migration' AND check_name = 'delta_apply_backlog'`, runID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO migration.reconciliation_results (
    run_id, domain, check_name, expected_value, actual_value, passed, details
) VALUES ($1::uuid, 'migration', 'delta_apply_backlog', $2::jsonb, $3::jsonb, $4, '{}'::jsonb)`,
		runID, string(expected), string(actual), unapplied == 0 && failures == 0); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func sortedStrings(values map[string][]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
