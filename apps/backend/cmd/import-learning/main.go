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

type importStep struct {
	source string
	target string
	query  string
}

func main() {
	runID := flag.String("run", "", "loaded/reconciled migration run UUID used as the learning source")
	strictCounts := flag.Bool("strict-counts", true, "require exact legacy row counts")
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg := config.Load()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	pool, err := pgxpool.New(ctx, cfg.PostgresURL)
	if err != nil {
		logger.Error("open PostgreSQL pool", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	selectedRun, generatedAt, err := resolveRun(ctx, pool, strings.TrimSpace(*runID))
	if err != nil {
		logger.Error("resolve migration run", "error", err)
		os.Exit(1)
	}
	if err := importLearning(ctx, pool, selectedRun, generatedAt, *strictCounts, logger); err != nil {
		logger.Error("import learning catalogue", "run_id", selectedRun, "error", err)
		os.Exit(1)
	}
	logger.Info("learning catalogue imported", "run_id", selectedRun, "generated_at", generatedAt)
}

func resolveRun(ctx context.Context, pool *pgxpool.Pool, requested string) (string, time.Time, error) {
	query := `SELECT run.id::text, run.generated_at
FROM migration.runs run
WHERE run.status IN ('loaded', 'reconciled')
  AND EXISTS (SELECT 1 FROM migration.active_source_rows row WHERE row.run_id = run.id)`
	arguments := []any{}
	if requested != "" {
		query += ` AND run.id = $1::uuid`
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

func importLearning(ctx context.Context, pool *pgxpool.Pool, runID string, generatedAt time.Time, strict bool, logger *slog.Logger) error {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('learning-catalog-import'))`); err != nil {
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
		logger.Info("learning table imported", "source", step.source, "target", step.target, "affected", result.RowsAffected())
	}
	if err := reconcile(ctx, tx, runID, strict); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func reconcile(ctx context.Context, tx pgx.Tx, runID string, strict bool) error {
	checks := []struct{ source, target string }{
		{"categories", "learning.categories"},
		{"category_translations", "learning.category_translations"},
		{"webinars", "learning.courses"},
		{"webinar_translations", "learning.course_translations"},
		{"webinar_chapters", "learning.chapters"},
		{"webinar_chapter_translations", "learning.chapter_translations"},
		{"webinar_chapter_items", "learning.chapter_items"},
		{"prerequisites", "learning.course_prerequisites"},
		{"bundles", "learning.bundles"},
		{"bundle_translations", "learning.bundle_translations"},
		{"bundle_webinars", "learning.bundle_courses"},
		{"upcoming_courses", "learning.upcoming_courses"},
		{"upcoming_course_translations", "learning.upcoming_course_translations"},
		{"upcoming_course_followers", "learning.upcoming_course_followers"},
	}
	differences := make([]string, 0)
	for _, check := range checks {
		var expected, actual int
		if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM migration.active_source_rows WHERE run_id = $1::uuid AND table_name = $2`, runID, check.source).Scan(&expected); err != nil {
			return err
		}
		// MySQL auto-increment identifiers are strictly positive. Negative legacy
		// identifiers are reserved for deterministic local proof fixtures and must
		// not make a source reconciliation fail.
		if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM `+check.target+` WHERE legacy_id IS NOT NULL AND legacy_id > 0`).Scan(&actual); err != nil {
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
		return fmt.Errorf("learning reconciliation failed: %s", strings.Join(differences, ", "))
	}
	return nil
}

func importSteps() []importStep {
	return []importStep{
		{source: "categories", target: "learning.categories", query: `
WITH source AS (
    SELECT row.payload, $2::timestamptz AS generated_at
    FROM migration.active_source_rows row
    WHERE row.run_id = $1::uuid AND row.table_name = 'categories'
)
INSERT INTO learning.categories (
    id, legacy_id, slug, enabled, display_order, icon, secondary_icon,
    cover_image, overlay_image, created_at, updated_at
)
SELECT md5('learning-category:' || (payload->>'id'))::uuid,
       (payload->>'id')::bigint, payload->>'slug', COALESCE((payload->>'enable')::integer, 0) <> 0,
       COALESCE((payload->>'order')::integer, 0), NULLIF(payload->>'icon', ''), NULLIF(payload->>'icon2', ''),
       NULLIF(payload->>'cover_image', ''), NULLIF(payload->>'overlay_image', ''), generated_at, generated_at
FROM source
ON CONFLICT (legacy_id) DO UPDATE SET
    slug = EXCLUDED.slug, enabled = EXCLUDED.enabled, display_order = EXCLUDED.display_order,
    icon = EXCLUDED.icon, secondary_icon = EXCLUDED.secondary_icon,
    cover_image = EXCLUDED.cover_image, overlay_image = EXCLUDED.overlay_image,
    updated_at = EXCLUDED.updated_at`},
		{source: "categories", target: "learning.categories", query: `
WITH source AS (
    SELECT (payload->>'id')::bigint AS id, NULLIF(payload->>'parent_id', '')::bigint AS parent_id
    FROM migration.active_source_rows
    WHERE run_id = $1::uuid AND table_name = 'categories'
)
UPDATE learning.categories child
SET parent_id = parent.id
FROM source LEFT JOIN learning.categories parent ON parent.legacy_id = source.parent_id
WHERE child.legacy_id = source.id AND child.parent_id IS DISTINCT FROM parent.id`},
		{source: "category_translations", target: "learning.category_translations", query: `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id = $1::uuid AND table_name = 'category_translations'
)
INSERT INTO learning.category_translations (
    id, legacy_id, category_id, locale, title, subtitle, seo_title, seo_content
)
SELECT md5('learning-category-translation:' || (payload->>'id'))::uuid,
       (payload->>'id')::bigint, category.id, payload->>'locale', payload->>'title',
       NULLIF(payload->>'subtitle', ''), NULLIF(payload->>'bottom_seo_title', ''),
       NULLIF(payload->>'bottom_seo_content', '')
FROM source JOIN learning.categories category ON category.legacy_id = (payload->>'category_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET
    category_id = EXCLUDED.category_id, locale = EXCLUDED.locale, title = EXCLUDED.title,
    subtitle = EXCLUDED.subtitle, seo_title = EXCLUDED.seo_title, seo_content = EXCLUDED.seo_content`},
		{source: "webinars", target: "learning.courses", query: `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id = $1::uuid AND table_name = 'webinars'
)
INSERT INTO learning.courses (
    id, legacy_id, creator_id, teacher_id, category_id, slug, type, status,
    is_private, only_for_students, support_enabled, forum_enabled, certificate_enabled,
    downloadable, waitlist_enabled, capacity, duration_minutes, access_days, timezone,
    starts_at, price_minor, organization_price_minor, currency, thumbnail, cover_image,
    demo_video, demo_video_source, sales_count, created_at, updated_at, deleted_at
)
SELECT md5('learning-course:' || (payload->>'id'))::uuid, (payload->>'id')::bigint,
       creator.id, teacher.id, category.id, payload->>'slug', COALESCE(NULLIF(payload->>'type', ''), 'course'),
       COALESCE(NULLIF(payload->>'status', ''), 'pending'), COALESCE((payload->>'private')::integer, 0) <> 0,
       COALESCE((payload->>'only_for_students')::integer, 0) <> 0,
       COALESCE((payload->>'support')::integer, 0) <> 0, COALESCE((payload->>'forum')::integer, 0) <> 0,
       COALESCE((payload->>'certificate')::integer, 0) <> 0, COALESCE((payload->>'downloadable')::integer, 0) <> 0,
       COALESCE((payload->>'enable_waitlist')::integer, 0) <> 0,
       NULLIF(payload->>'capacity', '')::integer, NULLIF(payload->>'duration', '')::integer,
       NULLIF(payload->>'access_days', '')::integer, COALESCE(NULLIF(payload->>'timezone', ''), 'UTC'),
       CASE WHEN NULLIF(payload->>'start_date', '') IS NULL THEN NULL ELSE to_timestamp((payload->>'start_date')::double precision) END,
       GREATEST(0, round(COALESCE(NULLIF(payload->>'price', '')::numeric, 0) * 100)::bigint),
       CASE WHEN NULLIF(payload->>'organization_price', '') IS NULL THEN NULL ELSE GREATEST(0, round((payload->>'organization_price')::numeric * 100)::bigint) END,
       'USD', NULLIF(payload->>'thumbnail', ''), NULLIF(payload->>'image_cover', ''),
       NULLIF(payload->>'video_demo', ''), NULLIF(payload->>'video_demo_source', ''),
       GREATEST(0, COALESCE(NULLIF(payload->>'sales_count_number', '')::bigint, 0)),
       COALESCE(to_timestamp(NULLIF(payload->>'created_at', '')::double precision), $2::timestamptz),
       COALESCE(to_timestamp(NULLIF(payload->>'updated_at', '')::double precision), to_timestamp(NULLIF(payload->>'created_at', '')::double precision), $2::timestamptz),
       CASE WHEN NULLIF(payload->>'deleted_at', '') IS NULL THEN NULL ELSE to_timestamp((payload->>'deleted_at')::double precision) END
FROM source
JOIN identity.accounts creator ON creator.legacy_id = (payload->>'creator_id')::bigint
JOIN identity.accounts teacher ON teacher.legacy_id = (payload->>'teacher_id')::bigint
LEFT JOIN learning.categories category ON category.legacy_id = NULLIF(payload->>'category_id', '')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET
    creator_id = EXCLUDED.creator_id, teacher_id = EXCLUDED.teacher_id, category_id = EXCLUDED.category_id,
    slug = EXCLUDED.slug, type = EXCLUDED.type, status = EXCLUDED.status, is_private = EXCLUDED.is_private,
    only_for_students = EXCLUDED.only_for_students, support_enabled = EXCLUDED.support_enabled,
    forum_enabled = EXCLUDED.forum_enabled, certificate_enabled = EXCLUDED.certificate_enabled,
    downloadable = EXCLUDED.downloadable, waitlist_enabled = EXCLUDED.waitlist_enabled,
    capacity = EXCLUDED.capacity, duration_minutes = EXCLUDED.duration_minutes,
    access_days = EXCLUDED.access_days, timezone = EXCLUDED.timezone, starts_at = EXCLUDED.starts_at,
    price_minor = EXCLUDED.price_minor, organization_price_minor = EXCLUDED.organization_price_minor,
    currency = EXCLUDED.currency, thumbnail = EXCLUDED.thumbnail, cover_image = EXCLUDED.cover_image,
    demo_video = EXCLUDED.demo_video, demo_video_source = EXCLUDED.demo_video_source,
    sales_count = EXCLUDED.sales_count, updated_at = EXCLUDED.updated_at, deleted_at = EXCLUDED.deleted_at`},
		{source: "webinar_translations", target: "learning.course_translations", query: `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id = $1::uuid AND table_name = 'webinar_translations'
)
INSERT INTO learning.course_translations (
    id, legacy_id, course_id, locale, title, summary, description, seo_description
)
SELECT md5('learning-course-translation:' || (payload->>'id'))::uuid,
       (payload->>'id')::bigint, course.id, payload->>'locale', payload->>'title',
       NULLIF(payload->>'summary', ''), NULLIF(payload->>'description', ''),
       NULLIF(payload->>'seo_description', '')
FROM source JOIN learning.courses course ON course.legacy_id = (payload->>'webinar_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET
    course_id = EXCLUDED.course_id, locale = EXCLUDED.locale, title = EXCLUDED.title,
    summary = EXCLUDED.summary, description = EXCLUDED.description,
    seo_description = EXCLUDED.seo_description`},
		{source: "webinar_chapters", target: "learning.chapters", query: `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id = $1::uuid AND table_name = 'webinar_chapters'
)
INSERT INTO learning.chapters (
    id, legacy_id, course_id, author_id, status, display_order,
    require_all_contents, created_at, updated_at
)
SELECT md5('learning-chapter:' || (payload->>'id'))::uuid,
       (payload->>'id')::bigint, course.id, author.id,
       COALESCE(NULLIF(payload->>'status', ''), 'active'), COALESCE((payload->>'order')::integer, 0),
       COALESCE((payload->>'check_all_contents_pass')::integer, 0) <> 0,
       COALESCE(to_timestamp(NULLIF(payload->>'created_at', '')::double precision), $2::timestamptz), $2::timestamptz
FROM source
JOIN learning.courses course ON course.legacy_id = (payload->>'webinar_id')::bigint
JOIN identity.accounts author ON author.legacy_id = (payload->>'user_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET
    course_id = EXCLUDED.course_id, author_id = EXCLUDED.author_id, status = EXCLUDED.status,
    display_order = EXCLUDED.display_order, require_all_contents = EXCLUDED.require_all_contents,
    updated_at = EXCLUDED.updated_at`},
		{source: "webinar_chapter_translations", target: "learning.chapter_translations", query: `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id = $1::uuid AND table_name = 'webinar_chapter_translations'
)
INSERT INTO learning.chapter_translations (id, legacy_id, chapter_id, locale, title)
SELECT md5('learning-chapter-translation:' || (payload->>'id'))::uuid,
       (payload->>'id')::bigint, chapter.id, payload->>'locale', payload->>'title'
FROM source JOIN learning.chapters chapter ON chapter.legacy_id = (payload->>'webinar_chapter_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET
    chapter_id = EXCLUDED.chapter_id, locale = EXCLUDED.locale, title = EXCLUDED.title`},
		{source: "webinar_chapter_items", target: "learning.chapter_items", query: `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id = $1::uuid AND table_name = 'webinar_chapter_items'
)
INSERT INTO learning.chapter_items (
    id, legacy_id, chapter_id, author_id, item_type, item_legacy_id,
    display_order, created_at
)
SELECT md5('learning-chapter-item:' || (payload->>'id'))::uuid,
       (payload->>'id')::bigint, chapter.id, author.id, payload->>'type',
       (payload->>'item_id')::bigint, COALESCE((payload->>'order')::integer, 0),
       COALESCE(to_timestamp(NULLIF(payload->>'created_at', '')::double precision), $2::timestamptz)
FROM source
JOIN learning.chapters chapter ON chapter.legacy_id = (payload->>'chapter_id')::bigint
JOIN identity.accounts author ON author.legacy_id = (payload->>'user_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET
    chapter_id = EXCLUDED.chapter_id, author_id = EXCLUDED.author_id,
    item_type = EXCLUDED.item_type, item_legacy_id = EXCLUDED.item_legacy_id,
    display_order = EXCLUDED.display_order`},
		{source: "prerequisites", target: "learning.course_prerequisites", query: `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id = $1::uuid AND table_name = 'prerequisites'
      AND NULLIF(payload->>'webinar_id', '') IS NOT NULL
)
INSERT INTO learning.course_prerequisites (
    id, legacy_id, course_id, prerequisite_course_id, required,
    display_order, created_at, updated_at
)
SELECT md5('learning-course-prerequisite:' || (payload->>'id'))::uuid,
       (payload->>'id')::bigint, course.id, prerequisite.id,
       COALESCE((payload->>'required')::integer, 0) <> 0,
       COALESCE(NULLIF(payload->>'order', '')::integer, 0),
       COALESCE(to_timestamp(NULLIF(payload->>'created_at', '')::double precision), $2::timestamptz),
       COALESCE(to_timestamp(NULLIF(payload->>'updated_at', '')::double precision),
                to_timestamp(NULLIF(payload->>'created_at', '')::double precision), $2::timestamptz)
FROM source
JOIN learning.courses course ON course.legacy_id = (payload->>'webinar_id')::bigint
JOIN learning.courses prerequisite ON prerequisite.legacy_id = (payload->>'prerequisite_id')::bigint
WHERE course.id <> prerequisite.id
ON CONFLICT (legacy_id) DO UPDATE SET
    course_id = EXCLUDED.course_id, prerequisite_course_id = EXCLUDED.prerequisite_course_id,
    required = EXCLUDED.required, display_order = EXCLUDED.display_order,
    updated_at = EXCLUDED.updated_at`},
		{source: "bundles", target: "learning.bundles", query: `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id = $1::uuid AND table_name = 'bundles'
)
INSERT INTO learning.bundles (
    id,legacy_id,creator_id,teacher_id,category_id,slug,status,is_private,only_for_students,
    subscription_enabled,certificate_enabled,price_minor,currency,access_days,points,
    thumbnail,cover_image,demo_video,demo_video_source,created_at,updated_at
)
SELECT md5('learning-bundle:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,
       creator.id,teacher.id,category.id,payload->>'slug',COALESCE(NULLIF(payload->>'status',''),'pending'),
       COALESCE(NULLIF(payload->>'private','')::integer,0)<>0,
       COALESCE(NULLIF(payload->>'only_for_students','')::integer,0)<>0,
       COALESCE(NULLIF(payload->>'subscribe','')::integer,0)<>0,
       COALESCE(NULLIF(payload->>'certificate','')::integer,0)<>0,
       GREATEST(0,round(COALESCE(NULLIF(payload->>'price','')::numeric,0)*100)::bigint),'USD',
       NULLIF(payload->>'access_days','')::integer,GREATEST(0,COALESCE(NULLIF(payload->>'points','')::integer,0)),
       NULLIF(payload->>'thumbnail',''),NULLIF(payload->>'image_cover',''),NULLIF(payload->>'video_demo',''),NULLIF(payload->>'video_demo_source',''),
       COALESCE(to_timestamp(NULLIF(payload->>'created_at','')::double precision),$2::timestamptz),
       COALESCE(to_timestamp(NULLIF(payload->>'updated_at','')::double precision),to_timestamp(NULLIF(payload->>'created_at','')::double precision),$2::timestamptz)
FROM source
JOIN identity.accounts creator ON creator.legacy_id=(payload->>'creator_id')::bigint
JOIN identity.accounts teacher ON teacher.legacy_id=(payload->>'teacher_id')::bigint
LEFT JOIN learning.categories category ON category.legacy_id=NULLIF(payload->>'category_id','')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET
    creator_id=EXCLUDED.creator_id,teacher_id=EXCLUDED.teacher_id,category_id=EXCLUDED.category_id,slug=EXCLUDED.slug,
    status=EXCLUDED.status,is_private=EXCLUDED.is_private,only_for_students=EXCLUDED.only_for_students,
    subscription_enabled=EXCLUDED.subscription_enabled,certificate_enabled=EXCLUDED.certificate_enabled,
    price_minor=EXCLUDED.price_minor,currency=EXCLUDED.currency,access_days=EXCLUDED.access_days,points=EXCLUDED.points,
    thumbnail=EXCLUDED.thumbnail,cover_image=EXCLUDED.cover_image,demo_video=EXCLUDED.demo_video,
    demo_video_source=EXCLUDED.demo_video_source,updated_at=EXCLUDED.updated_at,deleted_at=NULL`},
		{source: "bundle_translations", target: "learning.bundle_translations", query: `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id=$1::uuid AND table_name='bundle_translations'
)
INSERT INTO learning.bundle_translations(id,legacy_id,bundle_id,locale,title,summary,description,seo_description)
SELECT md5('learning-bundle-translation:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,bundle.id,
       payload->>'locale',payload->>'title',NULLIF(payload->>'summary',''),NULLIF(payload->>'description',''),NULLIF(payload->>'seo_description','')
FROM source JOIN learning.bundles bundle ON bundle.legacy_id=(payload->>'bundle_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET bundle_id=EXCLUDED.bundle_id,locale=EXCLUDED.locale,title=EXCLUDED.title,
    summary=EXCLUDED.summary,description=EXCLUDED.description,seo_description=EXCLUDED.seo_description`},
		{source: "bundle_webinars", target: "learning.bundle_courses", query: `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id=$1::uuid AND table_name='bundle_webinars'
)
INSERT INTO learning.bundle_courses(id,legacy_id,bundle_id,course_id,creator_id,display_order)
SELECT md5('learning-bundle-course:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,bundle.id,course.id,creator.id,
       COALESCE(NULLIF(payload->>'order','')::integer,0)
FROM source
JOIN learning.bundles bundle ON bundle.legacy_id=(payload->>'bundle_id')::bigint
JOIN learning.courses course ON course.legacy_id=(payload->>'webinar_id')::bigint
JOIN identity.accounts creator ON creator.legacy_id=(payload->>'creator_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET bundle_id=EXCLUDED.bundle_id,course_id=EXCLUDED.course_id,
    creator_id=EXCLUDED.creator_id,display_order=EXCLUDED.display_order`},
		{source: "upcoming_courses", target: "learning.upcoming_courses", query: `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id=$1::uuid AND table_name='upcoming_courses'
)
INSERT INTO learning.upcoming_courses(
    id,legacy_id,creator_id,teacher_id,category_id,assigned_course_id,slug,type,status,
    thumbnail,cover_image,demo_video,demo_video_source,publish_at,timezone,points,capacity,
    price_minor,currency,duration_minutes,sections_count,parts_count,planned_progress_percent,
    support_enabled,certificate_enabled,quizzes_enabled,downloadable,forum_enabled,assignments_enabled,
    created_at,updated_at
)
SELECT md5('learning-upcoming-course:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,
       creator.id,teacher.id,category.id,assigned.id,payload->>'slug',
       CASE WHEN payload->>'type' IN ('webinar','course','text_lesson') THEN payload->>'type' ELSE 'course' END,
       CASE WHEN payload->>'status' IN ('active','pending','is_draft','inactive') THEN payload->>'status' ELSE 'pending' END,
       NULLIF(payload->>'thumbnail',''),NULLIF(payload->>'image_cover',''),NULLIF(payload->>'video_demo',''),
       CASE WHEN payload->>'video_demo_source' IN ('upload','youtube','vimeo','external_link','google_drive','iframe','s3','secure_host') THEN payload->>'video_demo_source' END,
       to_timestamp(NULLIF(payload->>'publish_date','')::double precision),NULLIF(payload->>'timezone',''),
       GREATEST(0,COALESCE(NULLIF(payload->>'points','')::integer,0)),
       GREATEST(0,NULLIF(payload->>'capacity','')::integer),
       GREATEST(0,round(COALESCE(NULLIF(payload->>'price','')::numeric,0)*100)::bigint),'USD',
       GREATEST(0,NULLIF(payload->>'duration','')::integer),GREATEST(0,NULLIF(payload->>'sections','')::integer),
       GREATEST(0,NULLIF(payload->>'parts','')::integer),
       LEAST(100,GREATEST(0,NULLIF(payload->>'course_progress','')::numeric)),
       lower(COALESCE(NULLIF(payload->>'support',''),'0')) IN ('1','true','on','yes'),
       lower(COALESCE(NULLIF(payload->>'certificate',''),'0')) IN ('1','true','on','yes'),
       lower(COALESCE(NULLIF(payload->>'include_quizzes',''),'0')) IN ('1','true','on','yes'),
       lower(COALESCE(NULLIF(payload->>'downloadable',''),'0')) IN ('1','true','on','yes'),
       lower(COALESCE(NULLIF(payload->>'forum',''),'0')) IN ('1','true','on','yes'),
       lower(COALESCE(NULLIF(payload->>'assignments',''),'0')) IN ('1','true','on','yes'),
       COALESCE(to_timestamp(NULLIF(payload->>'created_at','')::double precision),$2::timestamptz),
       COALESCE(to_timestamp(NULLIF(payload->>'created_at','')::double precision),$2::timestamptz)
FROM source
JOIN identity.accounts creator ON creator.legacy_id=(payload->>'creator_id')::bigint
JOIN identity.accounts teacher ON teacher.legacy_id=(payload->>'teacher_id')::bigint
LEFT JOIN learning.categories category ON category.legacy_id=NULLIF(payload->>'category_id','')::bigint
LEFT JOIN learning.courses assigned ON assigned.legacy_id=NULLIF(payload->>'webinar_id','')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET
    creator_id=EXCLUDED.creator_id,teacher_id=EXCLUDED.teacher_id,category_id=EXCLUDED.category_id,
    assigned_course_id=EXCLUDED.assigned_course_id,slug=EXCLUDED.slug,type=EXCLUDED.type,status=EXCLUDED.status,
    thumbnail=EXCLUDED.thumbnail,cover_image=EXCLUDED.cover_image,demo_video=EXCLUDED.demo_video,
    demo_video_source=EXCLUDED.demo_video_source,publish_at=EXCLUDED.publish_at,timezone=EXCLUDED.timezone,
    points=EXCLUDED.points,capacity=EXCLUDED.capacity,price_minor=EXCLUDED.price_minor,currency=EXCLUDED.currency,
    duration_minutes=EXCLUDED.duration_minutes,sections_count=EXCLUDED.sections_count,parts_count=EXCLUDED.parts_count,
    planned_progress_percent=EXCLUDED.planned_progress_percent,support_enabled=EXCLUDED.support_enabled,
    certificate_enabled=EXCLUDED.certificate_enabled,quizzes_enabled=EXCLUDED.quizzes_enabled,
    downloadable=EXCLUDED.downloadable,forum_enabled=EXCLUDED.forum_enabled,assignments_enabled=EXCLUDED.assignments_enabled,
    updated_at=EXCLUDED.updated_at,deleted_at=NULL`},
		{source: "upcoming_course_translations", target: "learning.upcoming_course_translations", query: `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id=$1::uuid AND table_name='upcoming_course_translations'
)
INSERT INTO learning.upcoming_course_translations(id,legacy_id,upcoming_course_id,locale,title,summary,description,seo_description)
SELECT md5('learning-upcoming-course-translation:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,item.id,
       payload->>'locale',payload->>'title',NULLIF(payload->>'summary',''),NULLIF(payload->>'description',''),NULLIF(payload->>'seo_description','')
FROM source JOIN learning.upcoming_courses item ON item.legacy_id=(payload->>'upcoming_course_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET upcoming_course_id=EXCLUDED.upcoming_course_id,locale=EXCLUDED.locale,
    title=EXCLUDED.title,summary=EXCLUDED.summary,description=EXCLUDED.description,seo_description=EXCLUDED.seo_description`},
		{source: "upcoming_course_followers", target: "learning.upcoming_course_followers", query: `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id=$1::uuid AND table_name='upcoming_course_followers'
)
INSERT INTO learning.upcoming_course_followers(id,legacy_id,upcoming_course_id,account_id,created_at)
SELECT md5('learning-upcoming-course-follower:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,item.id,account.id,
       COALESCE(to_timestamp(NULLIF(payload->>'created_at','')::double precision),$2::timestamptz)
FROM source
JOIN learning.upcoming_courses item ON item.legacy_id=(payload->>'upcoming_course_id')::bigint
JOIN identity.accounts account ON account.legacy_id=(payload->>'user_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET upcoming_course_id=EXCLUDED.upcoming_course_id,account_id=EXCLUDED.account_id,created_at=EXCLUDED.created_at`},
		{source: "upcoming_course_followers", target: "learning.upcoming_course_followers", query: `
DELETE FROM learning.upcoming_course_followers target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(
    SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='upcoming_course_followers' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{source: "upcoming_course_translations", target: "learning.upcoming_course_translations", query: `
DELETE FROM learning.upcoming_course_translations target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(
    SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='upcoming_course_translations' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{source: "upcoming_courses", target: "learning.upcoming_courses", query: `
DELETE FROM learning.upcoming_courses target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(
    SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='upcoming_courses' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{source: "bundle_webinars", target: "learning.bundle_courses", query: `
DELETE FROM learning.bundle_courses target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(
    SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='bundle_webinars' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{source: "bundle_translations", target: "learning.bundle_translations", query: `
DELETE FROM learning.bundle_translations target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(
    SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='bundle_translations' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{source: "bundles", target: "learning.bundles", query: `
DELETE FROM learning.bundles target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(
    SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='bundles' AND (source.payload->>'id')::bigint=target.legacy_id)`},
	}
}
