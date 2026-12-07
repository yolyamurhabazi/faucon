// Command media-enqueue décide du travail du worker médias Rust.
//
// ADR-002 : Go reste l'autorité. C'est donc Go qui décide quels médias ont
// besoin de dérivés, et le worker Rust qui calcule. Cette commande est
// idempotente : un média qui a déjà un travail courant n'en reçoit pas un
// second, et un travail terminé n'est relancé que si un dérivé manque.
package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"lms.local/platform/internal/platform/config"
)

const enqueueSQL = `
WITH wanted AS (
    SELECT media.id AS source_id, media.path AS source_path
    FROM commerce.product_media media
    WHERE media.media_type IN ('thumbnail','image')
      AND btrim(media.path) <> ''
      AND lower(media.path) ~ '\.(jpe?g|png|webp)$'
), missing AS (
    SELECT wanted.source_id, wanted.source_path
    FROM wanted
    LEFT JOIN media.derivative_jobs job
        ON job.source_kind = 'product_media' AND job.source_id = wanted.source_id
    WHERE job.id IS NULL
       OR (job.status = 'done' AND EXISTS (
             SELECT 1 FROM unnest($1::integer[]) AS width
             WHERE NOT EXISTS (
                 SELECT 1 FROM media.derivatives derivative
                 WHERE derivative.source_kind = 'product_media'
                   AND derivative.source_id = wanted.source_id
                   AND derivative.requested_width = width
                   AND derivative.format = 'webp'
             )
           ))
)
INSERT INTO media.derivative_jobs(source_kind, source_id, source_path, requested_widths)
SELECT 'product_media', source_id, source_path, $1::integer[] FROM missing
ON CONFLICT (source_kind, source_id) DO UPDATE
    SET status = 'pending',
        source_path = EXCLUDED.source_path,
        requested_widths = EXCLUDED.requested_widths,
        attempts = 0,
        claimed_at = NULL,
        claimed_by = NULL,
        finished_at = NULL,
        last_error = NULL,
        updated_at = CURRENT_TIMESTAMP
    WHERE media.derivative_jobs.status = 'done'`

func main() {
	rawWidths := flag.String("widths", "160,320,640", "comma separated target widths")
	flag.Parse()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	widths, err := parseWidths(*rawWidths)
	if err != nil {
		logger.Error("invalid target widths", "error", err, "widths", *rawWidths)
		os.Exit(2)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, config.Load().PostgresURL)
	if err != nil {
		logger.Error("open PostgreSQL", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	tag, err := pool.Exec(ctx, enqueueSQL, widths)
	if err != nil {
		logger.Error("enqueue media derivative jobs", "error", err)
		os.Exit(1)
	}

	var pending, running, done, failed int
	if err = pool.QueryRow(ctx, `SELECT
count(*) FILTER (WHERE status='pending'),
count(*) FILTER (WHERE status='running'),
count(*) FILTER (WHERE status='done'),
count(*) FILTER (WHERE status='failed')
FROM media.derivative_jobs`).Scan(&pending, &running, &done, &failed); err != nil {
		logger.Error("read media job queue", "error", err)
		os.Exit(1)
	}
	logger.Info("media derivative jobs enqueued", "queued", tag.RowsAffected(),
		"widths", widths, "pending", pending, "running", running, "done", done, "failed", failed)
}

// parseWidths normalises the requested widths exactly as the table constraint
// expects them: distinct, sorted, between 1 and 4096, at most eight of them.
func parseWidths(raw string) ([]int32, error) {
	seen := make(map[int32]bool)
	widths := make([]int32, 0, 8)
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		value, err := strconv.Atoi(part)
		if err != nil {
			return nil, err
		}
		if value < 1 || value > 4096 {
			return nil, errOutOfRange
		}
		if seen[int32(value)] {
			continue
		}
		seen[int32(value)] = true
		widths = append(widths, int32(value))
	}
	if len(widths) == 0 || len(widths) > 8 {
		return nil, errOutOfRange
	}
	sort.Slice(widths, func(i, j int) bool { return widths[i] < widths[j] })
	return widths, nil
}

var errOutOfRange = errorString("widths must be 1 to 8 distinct values between 1 and 4096")

type errorString string

func (value errorString) Error() string { return string(value) }
