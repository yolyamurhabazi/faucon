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
	strict := flag.Bool("strict-counts", true, "fail when source and target row counts differ")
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
	counts, err := importMeetings(ctx, pool, selected, generatedAt, *strict)
	if err != nil {
		logger.Error("import instructor meetings", "run_id", selected, "error", err)
		os.Exit(1)
	}
	logger.Info("instructor meetings imported", "run_id", selected, "meetings", counts.meetings, "times", counts.times)
}

type importedCounts struct{ meetings, times int }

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
			return "", time.Time{}, errors.New("no loaded or reconciled source run is available")
		}
		return "", time.Time{}, err
	}
	return id, generatedAt, nil
}

func importMeetings(ctx context.Context, pool *pgxpool.Pool, runID string, generatedAt time.Time, strict bool) (importedCounts, error) {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return importedCounts{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('learning-instructor-meetings-import')); SET LOCAL TIME ZONE 'UTC'`); err != nil {
		return importedCounts{}, err
	}
	var currency string
	if err = tx.QueryRow(ctx, `SELECT COALESCE((SELECT upper(((payload->>'value')::jsonb->>'currency')) FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='setting_translations' AND payload->>'setting_id'='2' ORDER BY (payload->>'locale'='en') DESC LIMIT 1),'USD')`, runID).Scan(&currency); err != nil {
		return importedCounts{}, fmt.Errorf("resolve source currency: %w", err)
	}
	factor, ok := sourceCurrencyFactor(currency)
	if !ok {
		return importedCounts{}, fmt.Errorf("legacy currency %s has no reviewed minor-unit mapping", currency)
	}
	var invalid int
	if err = tx.QueryRow(ctx, `SELECT count(*)::int FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='meetings' AND (
		COALESCE(NULLIF(payload->>'amount','')::numeric,0)<0 OR COALESCE(NULLIF(payload->>'in_person_amount','')::numeric,0)<0 OR
		COALESCE(NULLIF(payload->>'online_group_amount','')::numeric,0)<0 OR COALESCE(NULLIF(payload->>'in_person_group_amount','')::numeric,0)<0 OR
		(NULLIF(payload->>'discount','') IS NOT NULL AND (payload->>'discount')::integer NOT BETWEEN 0 AND 100) OR
		(NULLIF(payload->>'online_group_min_student','') IS NOT NULL AND (payload->>'online_group_min_student')::integer<1) OR
		(NULLIF(payload->>'online_group_max_student','') IS NOT NULL AND (payload->>'online_group_max_student')::integer<1) OR
		(NULLIF(payload->>'in_person_group_min_student','') IS NOT NULL AND (payload->>'in_person_group_min_student')::integer<1) OR
		(NULLIF(payload->>'in_person_group_max_student','') IS NOT NULL AND (payload->>'in_person_group_max_student')::integer<1) OR
		(COALESCE(NULLIF(payload->>'online_group_min_student','')::integer,0)>COALESCE(NULLIF(payload->>'online_group_max_student','')::integer,2147483647)) OR
		(COALESCE(NULLIF(payload->>'in_person_group_min_student','')::integer,0)>COALESCE(NULLIF(payload->>'in_person_group_max_student','')::integer,2147483647))
	)`, runID).Scan(&invalid); err != nil {
		return importedCounts{}, fmt.Errorf("validate legacy meetings: %w", err)
	}
	if invalid != 0 {
		return importedCounts{}, fmt.Errorf("%d legacy meetings contain invalid prices, discounts or group ranges", invalid)
	}
	if _, err = tx.Exec(ctx, `
INSERT INTO learning.instructor_meetings(
	id,legacy_id,creator_id,currency,online_amount_minor,discount_percent,in_person,in_person_amount_minor,group_meeting,
	online_group_min_students,online_group_max_students,online_group_amount_minor,in_person_group_min_students,in_person_group_max_students,
	in_person_group_amount_minor,packages_enabled,disabled,created_at)
SELECT md5('learning-instructor-meeting:'||(source.payload->>'id'))::uuid,(source.payload->>'id')::bigint,account.id,$3,
	CASE WHEN NULLIF(source.payload->>'amount','') IS NULL THEN NULL ELSE round((source.payload->>'amount')::numeric*$4)::bigint END,
	NULLIF(source.payload->>'discount','')::integer,COALESCE(NULLIF(source.payload->>'in_person','')::integer,0)<>0,
	CASE WHEN NULLIF(source.payload->>'in_person_amount','') IS NULL THEN NULL ELSE round((source.payload->>'in_person_amount')::numeric*$4)::bigint END,
	COALESCE(NULLIF(source.payload->>'group_meeting','')::integer,0)<>0,NULLIF(source.payload->>'online_group_min_student','')::integer,
	NULLIF(source.payload->>'online_group_max_student','')::integer,
	CASE WHEN NULLIF(source.payload->>'online_group_amount','') IS NULL THEN NULL ELSE round((source.payload->>'online_group_amount')::numeric*$4)::bigint END,
	NULLIF(source.payload->>'in_person_group_min_student','')::integer,NULLIF(source.payload->>'in_person_group_max_student','')::integer,
	CASE WHEN NULLIF(source.payload->>'in_person_group_amount','') IS NULL THEN NULL ELSE round((source.payload->>'in_person_group_amount')::numeric*$4)::bigint END,
	COALESCE(NULLIF(source.payload->>'enable_meeting_packages','')::integer,0)<>0,COALESCE(NULLIF(source.payload->>'disabled','')::integer,0)<>0,
	COALESCE(to_timestamp(NULLIF(source.payload->>'created_at','')::double precision),$2::timestamptz)
FROM migration.active_source_rows source JOIN identity.accounts account ON account.legacy_id=(source.payload->>'creator_id')::bigint
WHERE source.run_id=$1::uuid AND source.table_name='meetings'
ON CONFLICT(legacy_id) DO UPDATE SET creator_id=EXCLUDED.creator_id,currency=EXCLUDED.currency,online_amount_minor=EXCLUDED.online_amount_minor,
	discount_percent=EXCLUDED.discount_percent,in_person=EXCLUDED.in_person,in_person_amount_minor=EXCLUDED.in_person_amount_minor,
	group_meeting=EXCLUDED.group_meeting,online_group_min_students=EXCLUDED.online_group_min_students,online_group_max_students=EXCLUDED.online_group_max_students,
	online_group_amount_minor=EXCLUDED.online_group_amount_minor,in_person_group_min_students=EXCLUDED.in_person_group_min_students,
	in_person_group_max_students=EXCLUDED.in_person_group_max_students,in_person_group_amount_minor=EXCLUDED.in_person_group_amount_minor,
	packages_enabled=EXCLUDED.packages_enabled,disabled=EXCLUDED.disabled,created_at=EXCLUDED.created_at`, runID, generatedAt, currency, factor); err != nil {
		return importedCounts{}, fmt.Errorf("import legacy meetings: %w", err)
	}
	if _, err = tx.Exec(ctx, `
INSERT INTO learning.instructor_meeting_times(id,legacy_id,meeting_id,meeting_type,day_label,time_label,starts_at,ends_at,description,created_at)
SELECT md5('learning-instructor-meeting-time:'||(source.payload->>'id'))::uuid,(source.payload->>'id')::bigint,meeting.id,
	COALESCE(NULLIF(source.payload->>'meeting_type',''),'all'),source.payload->>'day_label',source.payload->>'time',
	CASE WHEN source.payload->>'time' ~ '^\s*([01][0-9]|2[0-3]):[0-5][0-9]\s*-\s*([01][0-9]|2[0-3]):[0-5][0-9]\s*$' THEN btrim(split_part(source.payload->>'time','-',1))::time END,
	CASE WHEN source.payload->>'time' ~ '^\s*([01][0-9]|2[0-3]):[0-5][0-9]\s*-\s*([01][0-9]|2[0-3]):[0-5][0-9]\s*$' THEN btrim(split_part(source.payload->>'time','-',2))::time END,
	NULLIF(source.payload->>'description',''),COALESCE(to_timestamp(NULLIF(source.payload->>'created_at','')::double precision),$2::timestamptz)
FROM migration.active_source_rows source JOIN learning.instructor_meetings meeting ON meeting.legacy_id=(source.payload->>'meeting_id')::bigint
WHERE source.run_id=$1::uuid AND source.table_name='meeting_times'
ON CONFLICT(legacy_id) DO UPDATE SET meeting_id=EXCLUDED.meeting_id,meeting_type=EXCLUDED.meeting_type,day_label=EXCLUDED.day_label,
	time_label=EXCLUDED.time_label,starts_at=EXCLUDED.starts_at,ends_at=EXCLUDED.ends_at,description=EXCLUDED.description,created_at=EXCLUDED.created_at`, runID, generatedAt); err != nil {
		return importedCounts{}, fmt.Errorf("import legacy meeting times: %w", err)
	}
	if _, err = tx.Exec(ctx, `DELETE FROM learning.instructor_meeting_times target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='meeting_times' AND (source.payload->>'id')::bigint=target.legacy_id)`, runID); err != nil {
		return importedCounts{}, fmt.Errorf("delete stale meeting times: %w", err)
	}
	if _, err = tx.Exec(ctx, `DELETE FROM learning.instructor_meetings target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='meetings' AND (source.payload->>'id')::bigint=target.legacy_id)`, runID); err != nil {
		return importedCounts{}, fmt.Errorf("delete stale meetings: %w", err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO migration.id_map(run_id,domain,source_table,source_key,target_schema,target_table,target_id)
SELECT $1::uuid,'learning','meetings',legacy_id::text,'learning','instructor_meetings',id FROM learning.instructor_meetings WHERE legacy_id IS NOT NULL
ON CONFLICT(run_id,source_table,source_key) DO UPDATE SET target_schema=EXCLUDED.target_schema,target_table=EXCLUDED.target_table,target_id=EXCLUDED.target_id`, runID); err != nil {
		return importedCounts{}, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO migration.id_map(run_id,domain,source_table,source_key,target_schema,target_table,target_id)
SELECT $1::uuid,'learning','meeting_times',legacy_id::text,'learning','instructor_meeting_times',id FROM learning.instructor_meeting_times WHERE legacy_id IS NOT NULL
ON CONFLICT(run_id,source_table,source_key) DO UPDATE SET target_schema=EXCLUDED.target_schema,target_table=EXCLUDED.target_table,target_id=EXCLUDED.target_id`, runID); err != nil {
		return importedCounts{}, err
	}
	var sourceMeetings, targetMeetings, sourceTimes, targetTimes int
	if err = tx.QueryRow(ctx, `SELECT
		(SELECT count(*)::int FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='meetings'),
		(SELECT count(*)::int FROM learning.instructor_meetings WHERE legacy_id IS NOT NULL),
		(SELECT count(*)::int FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='meeting_times'),
		(SELECT count(*)::int FROM learning.instructor_meeting_times WHERE legacy_id IS NOT NULL)`, runID).Scan(&sourceMeetings, &targetMeetings, &sourceTimes, &targetTimes); err != nil {
		return importedCounts{}, err
	}
	for _, check := range []struct {
		name, sourceTable, targetTable string
		expected, actual               int
	}{
		{"legacy_meetings_count", "meetings", "learning.instructor_meetings", sourceMeetings, targetMeetings},
		{"legacy_meeting_times_count", "meeting_times", "learning.instructor_meeting_times", sourceTimes, targetTimes},
	} {
		if _, err = tx.Exec(ctx, `DELETE FROM migration.reconciliation_results WHERE run_id=$1::uuid AND domain='learning' AND check_name=$2`, runID, check.name); err != nil {
			return importedCounts{}, err
		}
		passed := check.expected == check.actual
		if _, err = tx.Exec(ctx, `INSERT INTO migration.reconciliation_results(run_id,domain,check_name,source_table,target_table,expected_value,actual_value,passed,details)
			VALUES($1::uuid,'learning',$2,$3,$4,jsonb_build_object('rows',$5::int),jsonb_build_object('rows',$6::int),$7,jsonb_build_object('currency',$8::text,'minor_factor',$9::bigint))`, runID, check.name, check.sourceTable, check.targetTable, check.expected, check.actual, passed, currency, factor); err != nil {
			return importedCounts{}, err
		}
		if strict && !passed {
			return importedCounts{}, fmt.Errorf("meeting reconciliation mismatch for %s: source=%d target=%d", check.sourceTable, check.expected, check.actual)
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return importedCounts{}, err
	}
	return importedCounts{meetings: targetMeetings, times: targetTimes}, nil
}

func sourceCurrencyFactor(currency string) (int64, bool) {
	if strings.EqualFold(strings.TrimSpace(currency), "USD") {
		return 100, true
	}
	return 0, false
}
