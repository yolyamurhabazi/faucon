package main

import (
	"context"
	"encoding/json"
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

type migrationRun struct {
	ID             string
	Status         string
	ExpectedTables int
	ExpectedRows   int64
	LoadedTables   int
	LoadedRows     int64
}

type reconciliationCheck struct {
	Domain      string
	Name        string
	SourceTable string
	TargetTable string
	Expected    map[string]any
	Actual      map[string]any
	Details     map[string]any
	Passed      bool
}

type sourceTableCount struct {
	TableName   string
	Status      string
	Expected    int64
	Loaded      int64
	Physical    int64
	BatchRows   int64
	BatchCount  int64
	FailedBatch int64
}

var researchTargetTables = map[string]string{
	"research_affiliations":         "affiliations",
	"research_contributors":         "contributors",
	"research_editorial_decisions":  "editorial_decisions",
	"research_files":                "files",
	"research_identifiers":          "identifiers",
	"research_keywords":             "keywords",
	"research_metric_aggregates":    "metric_aggregates",
	"research_metric_events":        "metric_events",
	"research_record_subjects":      "record_subjects",
	"research_record_translations":  "record_translations",
	"research_recordables":          "recordables",
	"research_records":              "records",
	"research_references":           "bibliographic_references",
	"research_relations":            "relations",
	"research_saved_searches":       "saved_searches",
	"research_skill":                "record_skills",
	"research_subject_translations": "subject_translations",
	"research_subjects":             "subjects",
	"research_versions":             "versions",
}

func main() {
	runID := flag.String("run", "", "migration run UUID; defaults to the latest loaded run")
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg := config.Load()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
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
	checks, err := reconcile(ctx, pool, run)
	if err != nil {
		logger.Error("reconcile migration run", "run_id", run.ID, "error", err)
		os.Exit(1)
	}

	failed := 0
	for _, check := range checks {
		if !check.Passed {
			failed++
			logger.Error("reconciliation check failed",
				"domain", check.Domain,
				"check", check.Name,
				"source_table", check.SourceTable,
				"target_table", check.TargetTable,
			)
		}
	}
	logger.Info("migration reconciliation completed",
		"run_id", run.ID,
		"checks", len(checks),
		"passed", len(checks)-failed,
		"failed", failed,
	)
	if failed > 0 {
		os.Exit(1)
	}
}

func selectRun(ctx context.Context, pool *pgxpool.Pool, requested string) (migrationRun, error) {
	var run migrationRun
	query := `
SELECT id::text, status, expected_tables, expected_rows, loaded_tables, loaded_rows
FROM migration.runs
WHERE status IN ('loaded', 'reconciling', 'reconciled')`
	args := []any{}
	if requested != "" {
		query += " AND id = $1::uuid"
		args = append(args, requested)
	}
	query += " ORDER BY started_at DESC LIMIT 1"
	err := pool.QueryRow(ctx, query, args...).Scan(
		&run.ID, &run.Status, &run.ExpectedTables, &run.ExpectedRows, &run.LoadedTables, &run.LoadedRows,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return migrationRun{}, errors.New("no loaded migration run found")
	}
	if err != nil {
		return migrationRun{}, fmt.Errorf("query migration run: %w", err)
	}
	return run, nil
}

func reconcile(ctx context.Context, pool *pgxpool.Pool, run migrationRun) ([]reconciliationCheck, error) {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return nil, fmt.Errorf("begin reconciliation: %w", err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	if _, err := tx.Exec(ctx, `UPDATE migration.runs
SET status = 'reconciling', updated_at = CURRENT_TIMESTAMP WHERE id = $1::uuid`, run.ID); err != nil {
		return nil, fmt.Errorf("mark run reconciling: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM migration.reconciliation_results
WHERE run_id = $1::uuid AND domain IN ('migration', 'research')`, run.ID); err != nil {
		return nil, fmt.Errorf("clear previous reconciliation results: %w", err)
	}

	checks, err := stagingChecks(ctx, tx, run)
	if err != nil {
		return nil, err
	}
	researchChecks, err := transformedResearchChecks(ctx, tx, run.ID)
	if err != nil {
		return nil, err
	}
	checks = append(checks, researchChecks...)

	allPassed := true
	for _, check := range checks {
		if err := saveCheck(ctx, tx, run.ID, check); err != nil {
			return nil, err
		}
		allPassed = allPassed && check.Passed
	}
	status := "loaded"
	if allPassed {
		status = "reconciled"
	}
	if _, err := tx.Exec(ctx, `UPDATE migration.runs
SET status = $2, updated_at = CURRENT_TIMESTAMP WHERE id = $1::uuid`, run.ID, status); err != nil {
		return nil, fmt.Errorf("complete reconciliation: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit reconciliation: %w", err)
	}
	return checks, nil
}

func stagingChecks(ctx context.Context, tx pgx.Tx, run migrationRun) ([]reconciliationCheck, error) {
	checks := make([]reconciliationCheck, 0, run.ExpectedTables+6)
	var actualTables int
	var loadedTables int
	var tableRows int64
	if err := tx.QueryRow(ctx, `
SELECT count(*), count(*) FILTER (WHERE status = 'loaded'), COALESCE(sum(loaded_rows), 0)
FROM migration.source_tables WHERE run_id = $1::uuid`, run.ID).
		Scan(&actualTables, &loadedTables, &tableRows); err != nil {
		return nil, fmt.Errorf("count staged tables: %w", err)
	}
	checks = append(checks, newCountCheck("migration", "run_totals", "", "",
		map[string]any{"tables": run.ExpectedTables, "rows": run.ExpectedRows},
		map[string]any{"tables": actualTables, "loaded_tables": loadedTables, "rows": tableRows},
		actualTables == run.ExpectedTables && loadedTables == run.ExpectedTables && tableRows == run.ExpectedRows,
	))

	var batchCount, failedBatches int64
	var batchExpected, batchLoaded, physicalRows int64
	if err := tx.QueryRow(ctx, `
SELECT count(*),
       COALESCE(sum(expected_rows), 0),
       COALESCE(sum(loaded_rows), 0),
       count(*) FILTER (WHERE status <> 'loaded'),
       (SELECT count(*) FROM migration.source_rows WHERE run_id = $1::uuid)
FROM migration.source_batches WHERE run_id = $1::uuid`, run.ID).
		Scan(&batchCount, &batchExpected, &batchLoaded, &failedBatches, &physicalRows); err != nil {
		return nil, fmt.Errorf("count staged batches: %w", err)
	}
	checks = append(checks, newCountCheck("migration", "batch_totals", "", "",
		map[string]any{"rows": run.ExpectedRows, "failed_batches": int64(0)},
		map[string]any{"batches": batchCount, "expected_rows": batchExpected, "loaded_rows": batchLoaded, "physical_rows": physicalRows, "failed_batches": failedBatches},
		batchExpected == run.ExpectedRows && batchLoaded == run.ExpectedRows && physicalRows == run.ExpectedRows && failedBatches == 0,
	))

	var unresolvedQuarantine int64
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM migration.quarantine_rows
WHERE run_id = $1::uuid AND resolved_at IS NULL`, run.ID).Scan(&unresolvedQuarantine); err != nil {
		return nil, fmt.Errorf("count quarantine rows: %w", err)
	}
	checks = append(checks, newCountCheck("migration", "unresolved_quarantine", "", "",
		map[string]any{"rows": int64(0)}, map[string]any{"rows": unresolvedQuarantine}, unresolvedQuarantine == 0,
	))

	rows, err := tx.Query(ctx, `
SELECT st.table_name, st.status, st.expected_rows, st.loaded_rows,
       count(sr.row_number) AS physical_rows,
       COALESCE(batch_totals.loaded_rows, 0) AS batch_rows,
       COALESCE(batch_totals.batch_count, 0) AS batch_count,
       COALESCE(batch_totals.failed_batches, 0) AS failed_batches
FROM migration.source_tables st
LEFT JOIN migration.source_rows sr
  ON sr.run_id = st.run_id AND sr.table_name = st.table_name
LEFT JOIN LATERAL (
    SELECT COALESCE(sum(sb.loaded_rows), 0) AS loaded_rows,
           count(*) AS batch_count,
           count(*) FILTER (WHERE sb.status <> 'loaded') AS failed_batches
    FROM migration.source_batches sb
    WHERE sb.run_id = st.run_id AND sb.table_name = st.table_name
) batch_totals ON true
WHERE st.run_id = $1::uuid
GROUP BY st.table_name, st.status, st.expected_rows, st.loaded_rows,
         batch_totals.loaded_rows, batch_totals.batch_count, batch_totals.failed_batches
ORDER BY st.table_name`, run.ID)
	if err != nil {
		return nil, fmt.Errorf("query per-table reconciliation: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var table sourceTableCount
		if err := rows.Scan(&table.TableName, &table.Status, &table.Expected, &table.Loaded,
			&table.Physical, &table.BatchRows, &table.BatchCount, &table.FailedBatch); err != nil {
			return nil, fmt.Errorf("scan per-table reconciliation: %w", err)
		}
		passed := table.Status == "loaded" && table.Expected == table.Loaded &&
			table.Expected == table.Physical && table.Expected == table.BatchRows && table.FailedBatch == 0
		checks = append(checks, newCountCheck("migration", "source_table_rows", table.TableName, "",
			map[string]any{"rows": table.Expected, "status": "loaded"},
			map[string]any{"loaded_rows": table.Loaded, "physical_rows": table.Physical, "batch_rows": table.BatchRows, "batches": table.BatchCount, "failed_batches": table.FailedBatch, "status": table.Status},
			passed,
		))
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate per-table reconciliation: %w", err)
	}
	return checks, nil
}

func transformedResearchChecks(ctx context.Context, tx pgx.Tx, runID string) ([]reconciliationCheck, error) {
	checks := make([]reconciliationCheck, 0, len(researchTargetTables)+4)
	for sourceTable, targetTable := range researchTargetTables {
		var expected int64
		err := tx.QueryRow(ctx, `SELECT expected_rows FROM migration.source_tables
WHERE run_id = $1::uuid AND table_name = $2`, runID, sourceTable).Scan(&expected)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read %s expected rows: %w", sourceTable, err)
		}
		identifier := pgx.Identifier{"research", targetTable}.Sanitize()
		var actual int64
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM "+identifier+" WHERE legacy_id IS NOT NULL").Scan(&actual); err != nil {
			return nil, fmt.Errorf("count transformed research table %s: %w", targetTable, err)
		}
		checks = append(checks, newCountCheck("research", "transformed_table_rows", sourceTable, "research."+targetTable,
			map[string]any{"rows": expected}, map[string]any{"rows": actual}, expected == actual,
		))
	}

	social := []struct {
		sourceTable string
		typeColumn  string
		targetTable string
	}{
		{"professional_comments", "commentable_type", "comments"},
		{"professional_reactions", "reactable_type", "reactions"},
		{"professional_bookmarks", "bookmarkable_type", "bookmarks"},
		{"professional_reports", "reportable_type", "reports"},
	}
	for _, item := range social {
		var sourceExists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (
SELECT 1 FROM migration.source_tables WHERE run_id = $1::uuid AND table_name = $2
)`, runID, item.sourceTable).Scan(&sourceExists); err != nil {
			return nil, fmt.Errorf("inspect social source table %s: %w", item.sourceTable, err)
		}
		if !sourceExists {
			continue
		}
		var expected int64
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM migration.source_rows
WHERE run_id = $1::uuid AND table_name = $2 AND payload->>$3 = 'App\Models\ResearchRecord'`,
			runID, item.sourceTable, item.typeColumn).Scan(&expected); err != nil {
			return nil, fmt.Errorf("count research social rows in %s: %w", item.sourceTable, err)
		}
		identifier := pgx.Identifier{"research", item.targetTable}.Sanitize()
		var actual int64
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM "+identifier+" WHERE legacy_id IS NOT NULL").Scan(&actual); err != nil {
			return nil, fmt.Errorf("count transformed research table %s: %w", item.targetTable, err)
		}
		checks = append(checks, newCountCheck("research", "transformed_social_rows", item.sourceTable, "research."+item.targetTable,
			map[string]any{"rows": expected}, map[string]any{"rows": actual}, expected == actual,
		))
	}
	return checks, nil
}

func newCountCheck(domain, name, sourceTable, targetTable string, expected, actual map[string]any, passed bool) reconciliationCheck {
	return reconciliationCheck{
		Domain: domain, Name: name, SourceTable: sourceTable, TargetTable: targetTable,
		Expected: expected, Actual: actual, Details: map[string]any{}, Passed: passed,
	}
}

func saveCheck(ctx context.Context, tx pgx.Tx, runID string, check reconciliationCheck) error {
	expected, err := json.Marshal(check.Expected)
	if err != nil {
		return fmt.Errorf("encode expected result for %s: %w", check.Name, err)
	}
	actual, err := json.Marshal(check.Actual)
	if err != nil {
		return fmt.Errorf("encode actual result for %s: %w", check.Name, err)
	}
	details, err := json.Marshal(check.Details)
	if err != nil {
		return fmt.Errorf("encode reconciliation details for %s: %w", check.Name, err)
	}
	_, err = tx.Exec(ctx, `
INSERT INTO migration.reconciliation_results (
    run_id, domain, check_name, source_table, target_table,
    expected_value, actual_value, passed, details
) VALUES ($1::uuid, $2, $3, NULLIF($4, ''), NULLIF($5, ''), $6::jsonb, $7::jsonb, $8, $9::jsonb)`,
		runID, check.Domain, check.Name, check.SourceTable, check.TargetTable,
		string(expected), string(actual), check.Passed, string(details),
	)
	if err != nil {
		return fmt.Errorf("save reconciliation result %s/%s: %w", check.Domain, check.Name, err)
	}
	return nil
}
