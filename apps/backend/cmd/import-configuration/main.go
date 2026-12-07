package main

import (
	"context"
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

type importStep struct{ source, target, query string }

func main() {
	runID := flag.String("run", "", "loaded/reconciled migration run UUID used as configuration source")
	strict := flag.Bool("strict-counts", true, "require exact source and target row counts")
	flag.Parse()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	pool, err := pgxpool.New(ctx, config.Load().PostgresURL)
	if err != nil {
		logger.Error("open PostgreSQL", "error", err)
		os.Exit(1)
	}
	defer pool.Close()
	selected, generatedAt, err := resolveRun(ctx, pool, strings.TrimSpace(*runID))
	if err != nil {
		logger.Error("resolve migration run", "error", err)
		os.Exit(1)
	}
	if err := importConfiguration(ctx, pool, selected, generatedAt, *strict, logger); err != nil {
		logger.Error("import configuration", "run_id", selected, "error", err)
		os.Exit(1)
	}
	logger.Info("configuration imported", "run_id", selected, "generated_at", generatedAt)
}

func resolveRun(ctx context.Context, pool *pgxpool.Pool, requested string) (string, time.Time, error) {
	query := `SELECT run.id::text,run.generated_at FROM migration.runs run WHERE run.status IN ('loaded','reconciled') AND EXISTS(SELECT 1 FROM migration.active_source_rows row WHERE row.run_id=run.id)`
	arguments := []any{}
	if requested != "" {
		query += ` AND run.id=$1::uuid`
		arguments = append(arguments, requested)
	}
	query += ` ORDER BY run.started_at DESC LIMIT 1`
	var id string
	var generatedAt time.Time
	if err := pool.QueryRow(ctx, query, arguments...).Scan(&id, &generatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", time.Time{}, errors.New("no loaded or reconciled migration run is available")
		}
		return "", time.Time{}, err
	}
	return id, generatedAt, nil
}

func importConfiguration(ctx context.Context, pool *pgxpool.Pool, runID string, generatedAt time.Time, strict bool, logger *slog.Logger) error {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return err
	}
	defer tx.Rollback(context.Background())
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('configuration-import'))`); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `SET LOCAL TIME ZONE 'UTC'`); err != nil {
		return err
	}
	for _, step := range importSteps() {
		arguments := []any{}
		if strings.Contains(step.query, "$1") {
			arguments = append(arguments, runID)
		}
		if strings.Contains(step.query, "$2") {
			arguments = append(arguments, generatedAt)
		}
		result, err := tx.Exec(ctx, step.query, arguments...)
		if err != nil {
			return fmt.Errorf("import %s: %w", step.source, err)
		}
		logger.Info("configuration table imported", "source", step.source, "target", step.target, "affected", result.RowsAffected())
	}
	if err := reconcile(ctx, tx, runID, strict); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func importSteps() []importStep {
	return []importStep{
		{"settings", "configuration.settings", `WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='settings') INSERT INTO configuration.settings(id,legacy_id,name,page,updated_at) SELECT md5('configuration-setting:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,payload->>'name',payload->>'page',COALESCE(to_timestamp(NULLIF(payload->>'updated_at','')::double precision),$2::timestamptz) FROM source ON CONFLICT(legacy_id) DO UPDATE SET name=EXCLUDED.name,page=EXCLUDED.page,updated_at=EXCLUDED.updated_at`},
		{"setting_translations", "configuration.setting_translations", `WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='setting_translations') INSERT INTO configuration.setting_translations(id,legacy_id,setting_id,locale,value) SELECT md5('configuration-setting-translation:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,setting.id,lower(payload->>'locale'),COALESCE(NULLIF(payload->>'value','')::jsonb,'{}'::jsonb) FROM source JOIN configuration.settings setting ON setting.legacy_id=(payload->>'setting_id')::bigint ON CONFLICT(legacy_id) DO UPDATE SET setting_id=EXCLUDED.setting_id,locale=EXCLUDED.locale,value=EXCLUDED.value`},
		{"theme_colors_fonts", "configuration.theme_assets", `WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='theme_colors_fonts') INSERT INTO configuration.theme_assets(id,legacy_id,asset_type,title,content,created_at) SELECT md5('configuration-theme-asset:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,payload->>'type',payload->>'title',COALESCE(NULLIF(payload->>'content','')::jsonb,'{}'::jsonb),COALESCE(to_timestamp(NULLIF(payload->>'created_at','')::double precision),$2::timestamptz) FROM source ON CONFLICT(legacy_id) DO UPDATE SET asset_type=EXCLUDED.asset_type,title=EXCLUDED.title,content=EXCLUDED.content`},
		{"theme_headers_footers", "configuration.theme_shells", `WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='theme_headers_footers') INSERT INTO configuration.theme_shells(id,legacy_id,shell_type,component_name,created_at) SELECT md5('configuration-theme-shell:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,payload->>'type',payload->>'component_name',COALESCE(to_timestamp(NULLIF(payload->>'created_at','')::double precision),$2::timestamptz) FROM source ON CONFLICT(legacy_id) DO UPDATE SET shell_type=EXCLUDED.shell_type,component_name=EXCLUDED.component_name`},
		{"theme_header_footer_translations", "configuration.theme_shell_translations", `WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='theme_header_footer_translations') INSERT INTO configuration.theme_shell_translations(id,legacy_id,theme_shell_id,locale,title,content) SELECT md5('configuration-theme-shell-translation:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,shell.id,lower(payload->>'locale'),payload->>'title',COALESCE(NULLIF(payload->>'content','')::jsonb,'{}'::jsonb) FROM source JOIN configuration.theme_shells shell ON shell.legacy_id=(payload->>'theme_header_footer_id')::bigint ON CONFLICT(legacy_id) DO UPDATE SET theme_shell_id=EXCLUDED.theme_shell_id,locale=EXCLUDED.locale,title=EXCLUDED.title,content=EXCLUDED.content`},
		{"theme default preparation", "configuration.themes", `UPDATE configuration.themes SET is_default=false WHERE is_default`},
		{"themes", "configuration.themes", `WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='themes') INSERT INTO configuration.themes(id,legacy_id,title,enabled,is_default,default_color_mode,font_asset_id,color_asset_id,header_id,footer_id,home_landing_id,preview_image,contents,created_at) SELECT md5('configuration-theme:'||(source.payload->>'id'))::uuid,(source.payload->>'id')::bigint,source.payload->>'title',COALESCE(NULLIF(source.payload->>'enable','')::integer,0)<>0,COALESCE(NULLIF(source.payload->>'is_default','')::integer,0)<>0,CASE WHEN source.payload->>'default_color_mode'='dark' THEN 'dark' ELSE 'light' END,font.id,color.id,header.id,footer.id,landing.id,NULLIF(source.payload->>'preview_image',''),NULLIF(source.payload->>'contents','')::jsonb,COALESCE(to_timestamp(NULLIF(source.payload->>'created_at','')::double precision),$2::timestamptz) FROM source LEFT JOIN configuration.theme_assets font ON font.legacy_id=NULLIF(source.payload->>'font_id','')::bigint LEFT JOIN configuration.theme_assets color ON color.legacy_id=NULLIF(source.payload->>'color_id','')::bigint LEFT JOIN configuration.theme_shells header ON header.legacy_id=NULLIF(source.payload->>'header_id','')::bigint LEFT JOIN configuration.theme_shells footer ON footer.legacy_id=NULLIF(source.payload->>'footer_id','')::bigint LEFT JOIN content.landings landing ON landing.legacy_id=NULLIF(source.payload->>'home_landing_id','')::bigint ON CONFLICT(legacy_id) DO UPDATE SET title=EXCLUDED.title,enabled=EXCLUDED.enabled,is_default=EXCLUDED.is_default,default_color_mode=EXCLUDED.default_color_mode,font_asset_id=EXCLUDED.font_asset_id,color_asset_id=EXCLUDED.color_asset_id,header_id=EXCLUDED.header_id,footer_id=EXCLUDED.footer_id,home_landing_id=EXCLUDED.home_landing_id,preview_image=EXCLUDED.preview_image,contents=EXCLUDED.contents`},
		{"stale themes", "configuration.themes", `DELETE FROM configuration.themes target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='themes' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{"stale theme shell translations", "configuration.theme_shell_translations", `DELETE FROM configuration.theme_shell_translations target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='theme_header_footer_translations' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{"stale theme shells", "configuration.theme_shells", `DELETE FROM configuration.theme_shells target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='theme_headers_footers' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{"stale theme assets", "configuration.theme_assets", `DELETE FROM configuration.theme_assets target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='theme_colors_fonts' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{"stale setting translations", "configuration.setting_translations", `DELETE FROM configuration.setting_translations target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='setting_translations' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{"stale settings", "configuration.settings", `DELETE FROM configuration.settings target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='settings' AND (source.payload->>'id')::bigint=target.legacy_id)`},
	}
}

func reconcile(ctx context.Context, tx pgx.Tx, runID string, strict bool) error {
	checks := []struct{ source, target string }{
		{"settings", "configuration.settings"}, {"setting_translations", "configuration.setting_translations"},
		{"theme_colors_fonts", "configuration.theme_assets"}, {"theme_headers_footers", "configuration.theme_shells"},
		{"theme_header_footer_translations", "configuration.theme_shell_translations"}, {"themes", "configuration.themes"},
	}
	differences := []string{}
	for _, check := range checks {
		var expected, actual int
		if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name=$2`, runID, check.source).Scan(&expected); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM `+check.target+` WHERE legacy_id IS NOT NULL`).Scan(&actual); err != nil {
			return err
		}
		mismatch := actual < expected
		if strict {
			mismatch = actual != expected
		}
		if mismatch {
			differences = append(differences, fmt.Sprintf("%s source=%d target=%d", check.source, expected, actual))
		}
	}
	if len(differences) > 0 {
		sort.Strings(differences)
		return fmt.Errorf("configuration reconciliation failed: %s", strings.Join(differences, ", "))
	}
	return nil
}
