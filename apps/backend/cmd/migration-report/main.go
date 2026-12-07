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
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"lms.local/platform/internal/platform/config"
)

type runReport struct {
	SchemaVersion  int                    `json:"schema_version"`
	GeneratedAt    time.Time              `json:"generated_at"`
	Run            runSummary             `json:"run"`
	Staging        stagingSummary         `json:"staging"`
	Reconciliation []reconciliationDomain `json:"reconciliation"`
	Target         targetSummary          `json:"target"`
	Assertions     []reportAssertion      `json:"assertions"`
}

type runSummary struct {
	ID             string          `json:"id"`
	Status         string          `json:"status"`
	Source         string          `json:"source"`
	SourceDatabase string          `json:"source_database"`
	ManifestSHA256 string          `json:"manifest_sha256"`
	CatalogSHA256  string          `json:"catalog_sha256"`
	GeneratedAt    time.Time       `json:"snapshot_generated_at"`
	StartedAt      time.Time       `json:"load_started_at"`
	CompletedAt    *time.Time      `json:"load_completed_at"`
	Metadata       json.RawMessage `json:"metadata"`
}

type stagingSummary struct {
	ExpectedTables         int    `json:"expected_tables"`
	LoadedTables           int    `json:"loaded_tables"`
	ExpectedRows           int64  `json:"expected_rows"`
	LoadedRows             int64  `json:"loaded_rows"`
	BatchCount             int64  `json:"batch_count"`
	LoadedBatches          int64  `json:"loaded_batches"`
	PhysicalRows           int64  `json:"physical_rows"`
	FailedTables           int64  `json:"failed_tables"`
	FailedBatches          int64  `json:"failed_batches"`
	UnresolvedRows         int64  `json:"unresolved_quarantine_rows"`
	MaterializedRows       int64  `json:"materialized_current_rows"`
	CapturedDeltas         int64  `json:"captured_delta_events"`
	AppliedDeltas          int64  `json:"applied_delta_events"`
	UnappliedDeltas        int64  `json:"unapplied_delta_events"`
	OpenDeltaFailures      int64  `json:"open_delta_apply_failures"`
	UnreviewedSchemaEvents int64  `json:"unreviewed_schema_events"`
	CheckpointFile         string `json:"checkpoint_file,omitempty"`
	CheckpointPosition     int64  `json:"checkpoint_position,omitempty"`
}

type reconciliationDomain struct {
	Domain string `json:"domain"`
	Checks int64  `json:"checks"`
	Passed int64  `json:"passed"`
	Failed int64  `json:"failed"`
}

type targetSummary struct {
	Accounts         int64 `json:"accounts"`
	Roles            int64 `json:"roles"`
	Permissions      int64 `json:"permissions"`
	RolePermissions  int64 `json:"role_permissions"`
	ResearchRecords  int64 `json:"research_records"`
	ResearchSubjects int64 `json:"research_subjects"`
}

type reportAssertion struct {
	Name   string         `json:"name"`
	Passed bool           `json:"passed"`
	Actual map[string]any `json:"actual"`
}

func main() {
	runID := flag.String("run", "", "migration run UUID; defaults to latest reconciled run")
	output := flag.String("output", "", "path for the JSON report")
	flag.Parse()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if strings.TrimSpace(*output) == "" {
		logger.Error("report output path is required")
		os.Exit(2)
	}

	cfg := config.Load()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, cfg.PostgresURL)
	if err != nil {
		logger.Error("open PostgreSQL pool", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	report, err := buildReport(ctx, pool, strings.TrimSpace(*runID))
	if err != nil {
		logger.Error("build migration report", "error", err)
		os.Exit(1)
	}
	if err := validateReport(report); err != nil {
		logger.Error("migration report failed validation", "run_id", report.Run.ID, "error", err)
		os.Exit(1)
	}
	path, checksum, err := writeReport(*output, report)
	if err != nil {
		logger.Error("write migration report", "error", err)
		os.Exit(1)
	}
	logger.Info("migration report written",
		"run_id", report.Run.ID,
		"output", path,
		"sha256", checksum,
		"assertions", len(report.Assertions),
	)
}

func buildReport(ctx context.Context, pool *pgxpool.Pool, requested string) (runReport, error) {
	report := runReport{SchemaVersion: 2, GeneratedAt: time.Now().UTC()}
	query := `
SELECT id::text, status, source, source_database, manifest_sha256, catalog_sha256,
       generated_at, started_at, completed_at, metadata,
       expected_tables, loaded_tables, expected_rows, loaded_rows
FROM migration.runs WHERE status = 'reconciled'`
	args := []any{}
	if requested != "" {
		query += " AND id = $1::uuid"
		args = append(args, requested)
	}
	query += " ORDER BY started_at DESC LIMIT 1"
	err := pool.QueryRow(ctx, query, args...).Scan(
		&report.Run.ID, &report.Run.Status, &report.Run.Source, &report.Run.SourceDatabase,
		&report.Run.ManifestSHA256, &report.Run.CatalogSHA256, &report.Run.GeneratedAt,
		&report.Run.StartedAt, &report.Run.CompletedAt, &report.Run.Metadata,
		&report.Staging.ExpectedTables, &report.Staging.LoadedTables,
		&report.Staging.ExpectedRows, &report.Staging.LoadedRows,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return runReport{}, errors.New("no reconciled migration run found")
	}
	if err != nil {
		return runReport{}, fmt.Errorf("query run summary: %w", err)
	}

	if err := pool.QueryRow(ctx, `
SELECT count(*), count(*) FILTER (WHERE status = 'loaded'),
       COALESCE(sum(loaded_rows), 0),
       count(*) FILTER (WHERE status <> 'loaded')
FROM migration.source_batches WHERE run_id = $1::uuid`, report.Run.ID).Scan(
		&report.Staging.BatchCount, &report.Staging.LoadedBatches,
		&report.Staging.PhysicalRows, &report.Staging.FailedBatches,
	); err != nil {
		return runReport{}, fmt.Errorf("query batch summary: %w", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM migration.source_tables
WHERE run_id = $1::uuid AND status <> 'loaded'`, report.Run.ID).Scan(&report.Staging.FailedTables); err != nil {
		return runReport{}, fmt.Errorf("query failed table count: %w", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM migration.quarantine_rows
WHERE run_id = $1::uuid AND resolved_at IS NULL`, report.Run.ID).Scan(&report.Staging.UnresolvedRows); err != nil {
		return runReport{}, fmt.Errorf("query quarantine count: %w", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM migration.current_rows
WHERE run_id = $1::uuid AND deleted_at IS NULL`, report.Run.ID).Scan(&report.Staging.MaterializedRows); err != nil {
		return runReport{}, fmt.Errorf("query materialized current row count: %w", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE applied_at IS NOT NULL),
       count(*) FILTER (WHERE applied_at IS NULL)
FROM migration.delta_events WHERE run_id = $1::uuid`, report.Run.ID).Scan(
		&report.Staging.CapturedDeltas, &report.Staging.AppliedDeltas, &report.Staging.UnappliedDeltas,
	); err != nil {
		return runReport{}, fmt.Errorf("query unapplied delta count: %w", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM migration.delta_apply_failures
WHERE run_id = $1::uuid AND resolved_at IS NULL`, report.Run.ID).Scan(&report.Staging.OpenDeltaFailures); err != nil {
		return runReport{}, fmt.Errorf("query open delta failure count: %w", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM migration.delta_schema_events
WHERE run_id = $1::uuid AND reviewed_at IS NULL`, report.Run.ID).Scan(&report.Staging.UnreviewedSchemaEvents); err != nil {
		return runReport{}, fmt.Errorf("query unreviewed schema event count: %w", err)
	}
	checkpointErr := pool.QueryRow(ctx, `SELECT source_file, source_position FROM migration.delta_checkpoints
WHERE run_id = $1::uuid AND stream_name = 'mysql-primary'`, report.Run.ID).Scan(
		&report.Staging.CheckpointFile, &report.Staging.CheckpointPosition,
	)
	if checkpointErr != nil && !errors.Is(checkpointErr, pgx.ErrNoRows) {
		return runReport{}, fmt.Errorf("query delta checkpoint: %w", checkpointErr)
	}

	rows, err := pool.Query(ctx, `
SELECT domain, count(*), count(*) FILTER (WHERE passed), count(*) FILTER (WHERE NOT passed)
FROM migration.reconciliation_results
WHERE run_id = $1::uuid
GROUP BY domain ORDER BY domain`, report.Run.ID)
	if err != nil {
		return runReport{}, fmt.Errorf("query reconciliation summary: %w", err)
	}
	for rows.Next() {
		var domain reconciliationDomain
		if err := rows.Scan(&domain.Domain, &domain.Checks, &domain.Passed, &domain.Failed); err != nil {
			rows.Close()
			return runReport{}, fmt.Errorf("scan reconciliation summary: %w", err)
		}
		report.Reconciliation = append(report.Reconciliation, domain)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return runReport{}, fmt.Errorf("iterate reconciliation summary: %w", err)
	}
	rows.Close()

	if err := pool.QueryRow(ctx, `SELECT
    (SELECT count(*) FROM identity.accounts WHERE legacy_id IS NOT NULL),
    (SELECT count(*) FROM identity.roles),
    (SELECT count(*) FROM identity.permissions),
    (SELECT count(*) FROM identity.role_permissions),
    (SELECT count(*) FROM research.records WHERE legacy_id IS NOT NULL),
    (SELECT count(*) FROM research.subjects WHERE legacy_id IS NOT NULL)`).Scan(
		&report.Target.Accounts, &report.Target.Roles, &report.Target.Permissions,
		&report.Target.RolePermissions, &report.Target.ResearchRecords, &report.Target.ResearchSubjects,
	); err != nil {
		return runReport{}, fmt.Errorf("query target summary: %w", err)
	}

	failedChecks := int64(0)
	for _, domain := range report.Reconciliation {
		failedChecks += domain.Failed
	}
	report.Assertions = []reportAssertion{
		{
			Name:   "staging_tables_match",
			Passed: report.Staging.ExpectedTables == report.Staging.LoadedTables && report.Staging.FailedTables == 0,
			Actual: map[string]any{"expected": report.Staging.ExpectedTables, "loaded": report.Staging.LoadedTables, "failed": report.Staging.FailedTables},
		},
		{
			Name:   "staging_rows_match",
			Passed: report.Staging.ExpectedRows == report.Staging.LoadedRows && report.Staging.LoadedRows == report.Staging.PhysicalRows,
			Actual: map[string]any{"expected": report.Staging.ExpectedRows, "loaded": report.Staging.LoadedRows, "physical": report.Staging.PhysicalRows},
		},
		{
			Name:   "all_batches_loaded",
			Passed: report.Staging.BatchCount == report.Staging.LoadedBatches && report.Staging.FailedBatches == 0,
			Actual: map[string]any{"total": report.Staging.BatchCount, "loaded": report.Staging.LoadedBatches, "failed": report.Staging.FailedBatches},
		},
		{
			Name:   "no_unresolved_quarantine",
			Passed: report.Staging.UnresolvedRows == 0,
			Actual: map[string]any{"rows": report.Staging.UnresolvedRows},
		},
		{
			Name:   "all_reconciliation_checks_passed",
			Passed: len(report.Reconciliation) > 0 && failedChecks == 0,
			Actual: map[string]any{"domains": len(report.Reconciliation), "failed": failedChecks},
		},
		{
			Name:   "no_unreviewed_schema_drift",
			Passed: report.Staging.UnreviewedSchemaEvents == 0,
			Actual: map[string]any{"events": report.Staging.UnreviewedSchemaEvents},
		},
		{
			Name:   "current_state_materialized",
			Passed: report.Staging.MaterializedRows == report.Staging.ExpectedRows,
			Actual: map[string]any{"expected": report.Staging.ExpectedRows, "active": report.Staging.MaterializedRows},
		},
		{
			Name: "delta_backlog_applied",
			Passed: report.Staging.CapturedDeltas == report.Staging.AppliedDeltas &&
				report.Staging.UnappliedDeltas == 0 && report.Staging.OpenDeltaFailures == 0,
			Actual: map[string]any{
				"captured":      report.Staging.CapturedDeltas,
				"applied":       report.Staging.AppliedDeltas,
				"unapplied":     report.Staging.UnappliedDeltas,
				"open_failures": report.Staging.OpenDeltaFailures,
			},
		},
	}
	return report, nil
}

func validateReport(report runReport) error {
	if report.Run.Status != "reconciled" {
		return fmt.Errorf("run status is %q", report.Run.Status)
	}
	for _, assertion := range report.Assertions {
		if !assertion.Passed {
			return fmt.Errorf("assertion %s failed", assertion.Name)
		}
	}
	return nil
}

func writeReport(output string, report runReport) (string, string, error) {
	path, err := filepath.Abs(output)
	if err != nil {
		return "", "", fmt.Errorf("resolve output path: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return "", "", fmt.Errorf("create report directory: %w", err)
	}
	contents, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return "", "", fmt.Errorf("encode report: %w", err)
	}
	contents = append(contents, '\n')
	temporary, err := os.CreateTemp(filepath.Dir(path), ".migration-report-*.tmp")
	if err != nil {
		return "", "", fmt.Errorf("create temporary report: %w", err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(0o640); err != nil {
		temporary.Close()
		return "", "", fmt.Errorf("set report permissions: %w", err)
	}
	if _, err := temporary.Write(contents); err != nil {
		temporary.Close()
		return "", "", fmt.Errorf("write report: %w", err)
	}
	if err := temporary.Sync(); err != nil {
		temporary.Close()
		return "", "", fmt.Errorf("sync report: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return "", "", fmt.Errorf("close report: %w", err)
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return "", "", fmt.Errorf("publish report: %w", err)
	}
	hash := sha256.Sum256(contents)
	checksum := hex.EncodeToString(hash[:])
	if err := os.WriteFile(path+".sha256", []byte(checksum+"  "+filepath.Base(path)+"\n"), 0o640); err != nil {
		return "", "", fmt.Errorf("write report checksum: %w", err)
	}
	return path, checksum, nil
}
