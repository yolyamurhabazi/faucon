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
	runID := flag.String("run", "", "loaded/reconciled migration run UUID used as the content source")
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
	if err := importContent(ctx, pool, selected, generatedAt, *strict, logger); err != nil {
		logger.Error("import content", "run_id", selected, "error", err)
		os.Exit(1)
	}
	logger.Info("content imported", "run_id", selected, "generated_at", generatedAt)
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

func importContent(ctx context.Context, pool *pgxpool.Pool, runID string, generatedAt time.Time, strict bool, logger *slog.Logger) error {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return err
	}
	defer tx.Rollback(context.Background())
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('content-import'))`); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `SET LOCAL TIME ZONE 'UTC'`); err != nil {
		return err
	}
	for _, step := range importSteps() {
		arguments := []any{runID}
		if strings.Contains(step.query, "$2") {
			arguments = append(arguments, generatedAt)
		}
		result, err := tx.Exec(ctx, step.query, arguments...)
		if err != nil {
			return fmt.Errorf("import %s: %w", step.source, err)
		}
		logger.Info("content table imported", "source", step.source, "target", step.target, "affected", result.RowsAffected())
	}
	if err := reconcile(ctx, tx, runID, strict); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func importSteps() []importStep {
	return []importStep{
		{"pages", "content.pages", `WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='pages')
INSERT INTO content.pages(id,legacy_id,path,internal_name,icon,cover_image,header_icon,indexable,status,created_at,updated_at)
SELECT md5('content-page:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,
       CASE WHEN left(payload->>'link',1)='/' THEN payload->>'link' ELSE '/'||(payload->>'link') END,
       payload->>'name',NULLIF(payload->>'icon',''),NULLIF(payload->>'cover',''),NULLIF(payload->>'header_icon',''),
       COALESCE(NULLIF(payload->>'robot','')::integer,0)<>0,CASE WHEN payload->>'status'='publish' THEN 'published' ELSE 'draft' END,
       COALESCE(to_timestamp(NULLIF(payload->>'created_at','')::double precision),$2::timestamptz),$2::timestamptz
FROM source ON CONFLICT(legacy_id) DO UPDATE SET path=EXCLUDED.path,internal_name=EXCLUDED.internal_name,icon=EXCLUDED.icon,
cover_image=EXCLUDED.cover_image,header_icon=EXCLUDED.header_icon,indexable=EXCLUDED.indexable,status=EXCLUDED.status,updated_at=EXCLUDED.updated_at`},
		{"page_translations", "content.page_translations", `WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='page_translations')
INSERT INTO content.page_translations(id,legacy_id,page_id,locale,title,subtitle,seo_description,content_html)
SELECT md5('content-page-translation:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,page.id,lower(payload->>'locale'),payload->>'title',
       NULLIF(payload->>'subtitle',''),NULLIF(payload->>'seo_description',''),COALESCE(payload->>'content','')
FROM source JOIN content.pages page ON page.legacy_id=(payload->>'page_id')::bigint
ON CONFLICT(legacy_id) DO UPDATE SET page_id=EXCLUDED.page_id,locale=EXCLUDED.locale,title=EXCLUDED.title,subtitle=EXCLUDED.subtitle,
seo_description=EXCLUDED.seo_description,content_html=EXCLUDED.content_html`},
		{"landings", "content.landings", `WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='landings')
INSERT INTO content.landings(id,legacy_id,slug,enabled,preview_image,created_at,updated_at)
SELECT md5('content-landing:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,payload->>'url',
       COALESCE(NULLIF(payload->>'enable','')::integer,0)<>0,NULLIF(payload->>'preview_img',''),
       COALESCE(to_timestamp(NULLIF(payload->>'created_at','')::double precision),$2::timestamptz),$2::timestamptz
FROM source ON CONFLICT(legacy_id) DO UPDATE SET slug=EXCLUDED.slug,enabled=EXCLUDED.enabled,preview_image=EXCLUDED.preview_image,updated_at=EXCLUDED.updated_at`},
		{"landing_translations", "content.landing_translations", `WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='landing_translations')
INSERT INTO content.landing_translations(id,legacy_id,landing_id,locale,title)
SELECT md5('content-landing-translation:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,landing.id,lower(payload->>'locale'),payload->>'title'
FROM source JOIN content.landings landing ON landing.legacy_id=(payload->>'landing_id')::bigint
ON CONFLICT(legacy_id) DO UPDATE SET landing_id=EXCLUDED.landing_id,locale=EXCLUDED.locale,title=EXCLUDED.title`},
		{"landing_components", "content.landing_components", `WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='landing_components'),
builders AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='landing_builder_components')
INSERT INTO content.landing_components(id,legacy_id,landing_id,component_key,category,enabled,position,preview_image,created_at,updated_at)
SELECT md5('content-landing-component:'||(source.payload->>'id'))::uuid,(source.payload->>'id')::bigint,landing.id,
       builder.payload->>'name',builder.payload->>'category',COALESCE(NULLIF(source.payload->>'enable','')::integer,0)<>0,
       COALESCE(NULLIF(source.payload->>'order','')::integer,0),NULLIF(source.payload->>'preview',''),$2::timestamptz,$2::timestamptz
FROM source JOIN content.landings landing ON landing.legacy_id=(source.payload->>'landing_id')::bigint
JOIN builders builder ON (builder.payload->>'id')::bigint=(source.payload->>'component_id')::bigint
ON CONFLICT(legacy_id) DO UPDATE SET landing_id=EXCLUDED.landing_id,component_key=EXCLUDED.component_key,category=EXCLUDED.category,
enabled=EXCLUDED.enabled,position=EXCLUDED.position,preview_image=EXCLUDED.preview_image,updated_at=EXCLUDED.updated_at`},
		{"landing_component_translations", "content.landing_component_translations", `WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='landing_component_translations')
INSERT INTO content.landing_component_translations(id,legacy_id,landing_component_id,locale,content)
SELECT md5('content-landing-component-translation:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,component.id,
       lower(payload->>'locale'),COALESCE(NULLIF(payload->>'content','')::jsonb,'{}'::jsonb)
FROM source JOIN content.landing_components component ON component.legacy_id=(payload->>'landing_component_id')::bigint
ON CONFLICT(legacy_id) DO UPDATE SET landing_component_id=EXCLUDED.landing_component_id,locale=EXCLUDED.locale,content=EXCLUDED.content`},
		{"stale landing component translations", "content.landing_component_translations", `DELETE FROM content.landing_component_translations target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='landing_component_translations' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{"stale landing components", "content.landing_components", `DELETE FROM content.landing_components target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='landing_components' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{"stale landing translations", "content.landing_translations", `DELETE FROM content.landing_translations target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='landing_translations' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{"stale landings", "content.landings", `DELETE FROM content.landings target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='landings' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{"stale page translations", "content.page_translations", `DELETE FROM content.page_translations target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='page_translations' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{"stale pages", "content.pages", `DELETE FROM content.pages target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='pages' AND (source.payload->>'id')::bigint=target.legacy_id)`},
	}
}

func reconcile(ctx context.Context, tx pgx.Tx, runID string, strict bool) error {
	checks := []struct{ source, target string }{
		{"pages", "content.pages"}, {"page_translations", "content.page_translations"}, {"landings", "content.landings"},
		{"landing_translations", "content.landing_translations"}, {"landing_components", "content.landing_components"},
		{"landing_component_translations", "content.landing_component_translations"},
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
		return fmt.Errorf("content reconciliation failed: %s", strings.Join(differences, ", "))
	}
	return nil
}
