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
	runID := flag.String("run", "", "loaded/reconciled migration run UUID used as the community source")
	strictCounts := flag.Bool("strict-counts", true, "require exact legacy row counts")
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	pool, err := pgxpool.New(ctx, config.Load().PostgresURL)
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
	if err := importCommunity(ctx, pool, selectedRun, generatedAt, *strictCounts, logger); err != nil {
		logger.Error("import community content", "run_id", selectedRun, "error", err)
		os.Exit(1)
	}
	logger.Info("community content imported", "run_id", selectedRun, "generated_at", generatedAt)
}

func resolveRun(ctx context.Context, pool *pgxpool.Pool, requested string) (string, time.Time, error) {
	query := `SELECT run.id::text,run.generated_at FROM migration.runs run
WHERE run.status IN ('loaded','reconciled')
AND EXISTS(SELECT 1 FROM migration.active_source_rows row WHERE row.run_id=run.id)`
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

func importCommunity(ctx context.Context, pool *pgxpool.Pool, runID string, generatedAt time.Time, strict bool, logger *slog.Logger) error {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('community-content-import'))`); err != nil {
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
		logger.Info("community table imported", "source", step.source, "target", step.target, "affected", result.RowsAffected())
	}
	if err := reconcile(ctx, tx, runID, strict); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func reconcile(ctx context.Context, tx pgx.Tx, runID string, strict bool) error {
	checks := []struct {
		source      string
		target      string
		sourceWhere string
	}{
		{source: "blog_categories", target: "community.blog_categories"},
		{source: "blog_category_translations", target: "community.blog_category_translations"},
		{source: "blog", target: "community.blog_posts"},
		{source: "blog_translations", target: "community.blog_post_translations"},
		{source: "related_posts", target: "community.blog_related_posts", sourceWhere: ` AND payload->>'targetable_type'=E'App\\Models\\Blog'`},
		{source: "blog_featured_categories", target: "community.blog_featured_categories"},
		{source: "forums", target: "community.forums"},
		{source: "forum_translations", target: "community.forum_translations"},
		{source: "forum_topics", target: "community.forum_topics"},
		{source: "forum_topic_attachments", target: "community.forum_topic_attachments"},
		{source: "forum_topic_posts", target: "community.forum_topic_posts"},
		{source: "forum_topic_likes", target: "community.forum_topic_likes"},
		{source: "forum_topic_bookmarks", target: "community.forum_topic_bookmarks"},
		{source: "forum_topic_reports", target: "community.forum_topic_reports"},
		{source: "forum_featured_topics", target: "community.forum_featured_topics"},
		{source: "forum_recommended_topics", target: "community.forum_recommended_topics"},
		{source: "forum_recommended_topic_translations", target: "community.forum_recommended_topic_translations"},
		{source: "forum_recommended_topic_items", target: "community.forum_recommended_topic_items"},
		{source: "forum_topic_visits", target: "community.forum_topic_visits"},
		{source: "events", target: "community.events"},
		{source: "event_translations", target: "community.event_translations"},
		{source: "event_tickets", target: "community.event_tickets"},
		{source: "event_ticket_translations", target: "community.event_ticket_translations"},
		{source: "event_speakers", target: "community.event_speakers"},
		{source: "event_speaker_translations", target: "community.event_speaker_translations"},
		{source: "specific_locations", target: "community.event_locations", sourceWhere: ` AND payload->>'targetable_type'=E'App\\Models\\Event'`},
		{source: "event_filter_options", target: "community.event_filter_options"},
		{source: "event_reports", target: "community.event_reports"},
		{source: "event_tickets_sold", target: "community.event_ticket_sales"},
	}
	differences := make([]string, 0)
	for _, check := range checks {
		var expected, actual int
		if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name=$2`+check.sourceWhere, runID, check.source).Scan(&expected); err != nil {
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
		return fmt.Errorf("community reconciliation failed: %s", strings.Join(differences, ", "))
	}
	return nil
}

func importSteps() []importStep {
	return []importStep{
		{source: "blog_categories", target: "community.blog_categories", query: `
WITH source AS (SELECT payload,$2::timestamptz generated_at FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='blog_categories')
INSERT INTO community.blog_categories(id,legacy_id,slug,cover_image,icon,secondary_icon,secondary_icon_box_color,overlay_image,created_at,updated_at)
SELECT md5('community-blog-category:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,payload->>'slug',
       NULLIF(payload->>'cover_image',''),NULLIF(payload->>'icon',''),NULLIF(payload->>'icon2',''),
       NULLIF(payload->>'icon2_box_color',''),NULLIF(payload->>'overlay_image',''),generated_at,generated_at
FROM source ON CONFLICT(legacy_id) DO UPDATE SET slug=EXCLUDED.slug,cover_image=EXCLUDED.cover_image,
icon=EXCLUDED.icon,secondary_icon=EXCLUDED.secondary_icon,secondary_icon_box_color=EXCLUDED.secondary_icon_box_color,
overlay_image=EXCLUDED.overlay_image,updated_at=EXCLUDED.updated_at`},
		{source: "blog_category_translations", target: "community.blog_category_translations", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='blog_category_translations')
INSERT INTO community.blog_category_translations(id,legacy_id,category_id,locale,title,subtitle)
SELECT md5('community-blog-category-translation:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,category.id,
       lower(payload->>'locale'),payload->>'title',NULLIF(payload->>'subtitle','')
FROM source JOIN community.blog_categories category ON category.legacy_id=(payload->>'blog_category_id')::bigint
ON CONFLICT(legacy_id) DO UPDATE SET category_id=EXCLUDED.category_id,locale=EXCLUDED.locale,title=EXCLUDED.title,subtitle=EXCLUDED.subtitle`},
		{source: "blog", target: "community.blog_posts", query: `
WITH source AS (SELECT payload,$2::timestamptz generated_at FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='blog')
INSERT INTO community.blog_posts(id,legacy_id,category_id,author_id,slug,image,study_time_minutes,view_count,comments_enabled,status,created_at,updated_at)
SELECT md5('community-blog-post:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,category.id,author.id,
       payload->>'slug',NULLIF(payload->>'image',''),NULLIF(payload->>'study_time','')::integer,
       GREATEST(0,COALESCE(NULLIF(payload->>'visit_count','')::bigint,0)),COALESCE(NULLIF(payload->>'enable_comment','')::integer,1)<>0,
       CASE WHEN payload->>'status'='publish' THEN 'published' ELSE 'pending' END,
       COALESCE(to_timestamp(NULLIF(payload->>'created_at','')::double precision),generated_at),
       COALESCE(to_timestamp(NULLIF(payload->>'updated_at','')::double precision),to_timestamp(NULLIF(payload->>'created_at','')::double precision),generated_at)
FROM source JOIN identity.accounts author ON author.legacy_id=(payload->>'author_id')::bigint
LEFT JOIN community.blog_categories category ON category.legacy_id=NULLIF(payload->>'category_id','')::bigint
ON CONFLICT(legacy_id) DO UPDATE SET category_id=EXCLUDED.category_id,author_id=EXCLUDED.author_id,slug=EXCLUDED.slug,
image=EXCLUDED.image,study_time_minutes=EXCLUDED.study_time_minutes,view_count=EXCLUDED.view_count,
comments_enabled=EXCLUDED.comments_enabled,status=EXCLUDED.status,updated_at=EXCLUDED.updated_at,deleted_at=NULL`},
		{source: "blog_translations", target: "community.blog_post_translations", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='blog_translations')
INSERT INTO community.blog_post_translations(id,legacy_id,post_id,locale,title,subtitle,description,meta_description,content)
SELECT md5('community-blog-post-translation:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,post.id,
       lower(payload->>'locale'),payload->>'title',NULLIF(payload->>'subtitle',''),NULLIF(payload->>'description',''),
       NULLIF(payload->>'meta_description',''),COALESCE(payload->>'content','')
FROM source JOIN community.blog_posts post ON post.legacy_id=(payload->>'blog_id')::bigint
ON CONFLICT(legacy_id) DO UPDATE SET post_id=EXCLUDED.post_id,locale=EXCLUDED.locale,title=EXCLUDED.title,
subtitle=EXCLUDED.subtitle,description=EXCLUDED.description,meta_description=EXCLUDED.meta_description,content=EXCLUDED.content`},
		{source: "related_posts", target: "community.blog_related_posts", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='related_posts' AND payload->>'targetable_type'=E'App\\Models\\Blog')
INSERT INTO community.blog_related_posts(id,legacy_id,post_id,related_post_id,display_order)
SELECT md5('community-blog-related:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,post.id,related.id,COALESCE(NULLIF(payload->>'order','')::integer,0)
FROM source JOIN community.blog_posts post ON post.legacy_id=(payload->>'targetable_id')::bigint
JOIN community.blog_posts related ON related.legacy_id=(payload->>'post_id')::bigint
WHERE post.id<>related.id ON CONFLICT(legacy_id) DO UPDATE SET post_id=EXCLUDED.post_id,related_post_id=EXCLUDED.related_post_id,display_order=EXCLUDED.display_order`},
		{source: "blog_featured_categories", target: "community.blog_featured_categories", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='blog_featured_categories')
INSERT INTO community.blog_featured_categories(id,legacy_id,category_id,thumbnail,display_order)
SELECT md5('community-blog-featured-category:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,category.id,NULLIF(payload->>'thumbnail',''),(payload->>'id')::integer
FROM source JOIN community.blog_categories category ON category.legacy_id=(payload->>'category_id')::bigint
ON CONFLICT(legacy_id) DO UPDATE SET category_id=EXCLUDED.category_id,thumbnail=EXCLUDED.thumbnail,display_order=EXCLUDED.display_order`},
		{source: "forums", target: "community.forums", query: `
WITH source AS (SELECT payload,$2::timestamptz generated_at FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='forums')
INSERT INTO community.forums(id,legacy_id,slug,legacy_role_id,legacy_group_id,icon,cover,status,is_closed,display_order,created_at,updated_at)
SELECT md5('community-forum:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,payload->>'slug',
       NULLIF(payload->>'role_id','')::bigint,NULLIF(payload->>'group_id','')::bigint,NULLIF(payload->>'icon',''),NULLIF(payload->>'cover',''),
       CASE WHEN payload->>'status'='active' THEN 'active' ELSE 'disabled' END,
       COALESCE(NULLIF(payload->>'close','')::integer,0)<>0,COALESCE(NULLIF(payload->>'order','')::integer,0),generated_at,generated_at
FROM source ON CONFLICT(legacy_id) DO UPDATE SET slug=EXCLUDED.slug,legacy_role_id=EXCLUDED.legacy_role_id,
legacy_group_id=EXCLUDED.legacy_group_id,icon=EXCLUDED.icon,cover=EXCLUDED.cover,status=EXCLUDED.status,
is_closed=EXCLUDED.is_closed,display_order=EXCLUDED.display_order,updated_at=EXCLUDED.updated_at`},
		{source: "forums", target: "community.forums", query: `
UPDATE community.forums forum SET parent_id=parent.id
FROM migration.active_source_rows source
LEFT JOIN community.forums parent ON parent.legacy_id=NULLIF(source.payload->>'parent_id','')::bigint
WHERE source.run_id=$1::uuid AND source.table_name='forums' AND forum.legacy_id=(source.payload->>'id')::bigint
  AND forum.parent_id IS DISTINCT FROM parent.id`},
		{source: "forum_translations", target: "community.forum_translations", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='forum_translations')
INSERT INTO community.forum_translations(id,legacy_id,forum_id,locale,title,description)
SELECT md5('community-forum-translation:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,forum.id,
       lower(payload->>'locale'),payload->>'title',NULLIF(payload->>'description','')
FROM source JOIN community.forums forum ON forum.legacy_id=(payload->>'forum_id')::bigint
ON CONFLICT(legacy_id) DO UPDATE SET forum_id=EXCLUDED.forum_id,locale=EXCLUDED.locale,title=EXCLUDED.title,description=EXCLUDED.description`},
		{source: "forum_topics", target: "community.forum_topics", query: `
WITH source AS (SELECT payload,$2::timestamptz generated_at FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='forum_topics')
INSERT INTO community.forum_topics(id,legacy_id,creator_id,forum_id,slug,title,description,cover,is_pinned,is_closed,is_private,created_at,updated_at)
SELECT md5('community-forum-topic:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,creator.id,forum.id,payload->>'slug',
       payload->>'title',payload->>'description',NULLIF(payload->>'cover',''),
       COALESCE(NULLIF(payload->>'pin','')::integer,0)<>0,COALESCE(NULLIF(payload->>'close','')::integer,0)<>0,
       COALESCE(NULLIF(payload->>'private','')::integer,0)<>0,
       COALESCE(to_timestamp(NULLIF(payload->>'created_at','')::double precision),generated_at),generated_at
FROM source JOIN identity.accounts creator ON creator.legacy_id=(payload->>'creator_id')::bigint
JOIN community.forums forum ON forum.legacy_id=(payload->>'forum_id')::bigint
ON CONFLICT(legacy_id) DO UPDATE SET creator_id=EXCLUDED.creator_id,forum_id=EXCLUDED.forum_id,slug=EXCLUDED.slug,
title=EXCLUDED.title,description=EXCLUDED.description,cover=EXCLUDED.cover,is_pinned=EXCLUDED.is_pinned,
is_closed=EXCLUDED.is_closed,is_private=EXCLUDED.is_private,updated_at=EXCLUDED.updated_at,deleted_at=NULL`},
		{source: "forum_topic_attachments", target: "community.forum_topic_attachments", query: `
WITH source AS (SELECT payload,$2::timestamptz generated_at FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='forum_topic_attachments')
INSERT INTO community.forum_topic_attachments(id,legacy_id,topic_id,creator_id,storage_path,original_name,created_at)
SELECT md5('community-forum-topic-attachment:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,topic.id,creator.id,
       payload->>'path',regexp_replace(payload->>'path','^.*/',''),generated_at
FROM source JOIN community.forum_topics topic ON topic.legacy_id=(payload->>'topic_id')::bigint
JOIN identity.accounts creator ON creator.legacy_id=(payload->>'creator_id')::bigint
ON CONFLICT(legacy_id) DO UPDATE SET topic_id=EXCLUDED.topic_id,creator_id=EXCLUDED.creator_id,
storage_path=EXCLUDED.storage_path,original_name=EXCLUDED.original_name`},
		{source: "forum_topic_posts", target: "community.forum_topic_posts", query: `
WITH source AS (SELECT payload,$2::timestamptz generated_at FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='forum_topic_posts')
INSERT INTO community.forum_topic_posts(id,legacy_id,topic_id,author_id,body,attachment_path,is_pinned,created_at,updated_at)
SELECT md5('community-forum-post:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,topic.id,author.id,
       payload->>'description',NULLIF(payload->>'attach',''),COALESCE(NULLIF(payload->>'pin','')::integer,0)<>0,
       COALESCE(to_timestamp(NULLIF(payload->>'created_at','')::double precision),generated_at),generated_at
FROM source JOIN community.forum_topics topic ON topic.legacy_id=(payload->>'topic_id')::bigint
JOIN identity.accounts author ON author.legacy_id=(payload->>'user_id')::bigint
ON CONFLICT(legacy_id) DO UPDATE SET topic_id=EXCLUDED.topic_id,author_id=EXCLUDED.author_id,body=EXCLUDED.body,
attachment_path=EXCLUDED.attachment_path,is_pinned=EXCLUDED.is_pinned,updated_at=EXCLUDED.updated_at,deleted_at=NULL`},
		{source: "forum_topic_posts", target: "community.forum_topic_posts", query: `
UPDATE community.forum_topic_posts post SET parent_id=parent.id
FROM migration.active_source_rows source
LEFT JOIN community.forum_topic_posts parent ON parent.legacy_id=NULLIF(source.payload->>'parent_id','')::bigint
WHERE source.run_id=$1::uuid AND source.table_name='forum_topic_posts' AND post.legacy_id=(source.payload->>'id')::bigint
  AND post.parent_id IS DISTINCT FROM parent.id`},
		{source: "forum_topic_likes", target: "community.forum_topic_likes", query: `
WITH source AS (SELECT payload,$2::timestamptz generated_at FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='forum_topic_likes')
INSERT INTO community.forum_topic_likes(id,legacy_id,account_id,topic_id,post_id,created_at)
SELECT md5('community-forum-like:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,account.id,topic.id,post.id,generated_at
FROM source JOIN identity.accounts account ON account.legacy_id=(payload->>'user_id')::bigint
LEFT JOIN community.forum_topics topic ON topic.legacy_id=NULLIF(payload->>'topic_id','')::bigint
LEFT JOIN community.forum_topic_posts post ON post.legacy_id=NULLIF(payload->>'topic_post_id','')::bigint
WHERE (topic.id IS NOT NULL)::integer+(post.id IS NOT NULL)::integer=1
ON CONFLICT(legacy_id) DO UPDATE SET account_id=EXCLUDED.account_id,topic_id=EXCLUDED.topic_id,post_id=EXCLUDED.post_id`},
		{source: "forum_topic_bookmarks", target: "community.forum_topic_bookmarks", query: `
WITH source AS (SELECT payload,$2::timestamptz generated_at FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='forum_topic_bookmarks')
INSERT INTO community.forum_topic_bookmarks(id,legacy_id,account_id,topic_id,created_at)
SELECT md5('community-forum-bookmark:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,account.id,topic.id,
       COALESCE(to_timestamp(NULLIF(payload->>'created_at','')::double precision),generated_at)
FROM source JOIN identity.accounts account ON account.legacy_id=(payload->>'user_id')::bigint
JOIN community.forum_topics topic ON topic.legacy_id=(payload->>'topic_id')::bigint
ON CONFLICT(legacy_id) DO UPDATE SET account_id=EXCLUDED.account_id,topic_id=EXCLUDED.topic_id`},
		{source: "forum_topic_reports", target: "community.forum_topic_reports", query: `
WITH source AS (SELECT payload,$2::timestamptz generated_at FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='forum_topic_reports')
INSERT INTO community.forum_topic_reports(id,legacy_id,reporter_id,topic_id,post_id,message,created_at,updated_at)
SELECT md5('community-forum-report:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,account.id,topic.id,post.id,
       payload->>'message',COALESCE(to_timestamp(NULLIF(payload->>'created_at','')::double precision),generated_at),generated_at
FROM source JOIN identity.accounts account ON account.legacy_id=(payload->>'user_id')::bigint
LEFT JOIN community.forum_topics topic ON topic.legacy_id=NULLIF(payload->>'topic_id','')::bigint
LEFT JOIN community.forum_topic_posts post ON post.legacy_id=NULLIF(payload->>'topic_post_id','')::bigint
WHERE (topic.id IS NOT NULL)::integer+(post.id IS NOT NULL)::integer=1
ON CONFLICT(legacy_id) DO UPDATE SET reporter_id=EXCLUDED.reporter_id,topic_id=EXCLUDED.topic_id,
post_id=EXCLUDED.post_id,message=EXCLUDED.message,updated_at=EXCLUDED.updated_at`},
		{source: "forum_featured_topics", target: "community.forum_featured_topics", query: `
WITH source AS (SELECT payload,$2::timestamptz generated_at FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='forum_featured_topics')
INSERT INTO community.forum_featured_topics(id,legacy_id,topic_id,icon,display_order,created_at)
SELECT md5('community-forum-featured:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,topic.id,NULLIF(payload->>'icon',''),
       (payload->>'id')::integer,COALESCE(to_timestamp(NULLIF(payload->>'created_at','')::double precision),generated_at)
FROM source JOIN community.forum_topics topic ON topic.legacy_id=(payload->>'topic_id')::bigint
ON CONFLICT(legacy_id) DO UPDATE SET topic_id=EXCLUDED.topic_id,icon=EXCLUDED.icon,display_order=EXCLUDED.display_order`},
		{source: "forum_recommended_topics", target: "community.forum_recommended_topics", query: `
WITH source AS (SELECT payload,$2::timestamptz generated_at FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='forum_recommended_topics')
INSERT INTO community.forum_recommended_topics(id,legacy_id,icon,display_order,created_at)
SELECT md5('community-forum-recommendation:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,NULLIF(payload->>'icon',''),
       (payload->>'id')::integer,COALESCE(to_timestamp(NULLIF(payload->>'created_at','')::double precision),generated_at)
FROM source ON CONFLICT(legacy_id) DO UPDATE SET icon=EXCLUDED.icon,display_order=EXCLUDED.display_order`},
		{source: "forum_recommended_topic_translations", target: "community.forum_recommended_topic_translations", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='forum_recommended_topic_translations')
INSERT INTO community.forum_recommended_topic_translations(id,legacy_id,recommendation_id,locale,title,subtitle)
SELECT md5('community-forum-recommendation-translation:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,recommendation.id,
       lower(payload->>'locale'),payload->>'title',NULLIF(payload->>'subtitle','')
FROM source JOIN community.forum_recommended_topics recommendation ON recommendation.legacy_id=(payload->>'forum_recommended_topic_id')::bigint
ON CONFLICT(legacy_id) DO UPDATE SET recommendation_id=EXCLUDED.recommendation_id,locale=EXCLUDED.locale,title=EXCLUDED.title,subtitle=EXCLUDED.subtitle`},
		{source: "forum_recommended_topic_items", target: "community.forum_recommended_topic_items", query: `
WITH source AS (SELECT payload,$2::timestamptz generated_at FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='forum_recommended_topic_items')
INSERT INTO community.forum_recommended_topic_items(id,legacy_id,recommendation_id,topic_id,display_order,created_at)
SELECT md5('community-forum-recommendation-item:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,recommendation.id,topic.id,
       (payload->>'id')::integer,COALESCE(to_timestamp(NULLIF(payload->>'created_at','')::double precision),generated_at)
FROM source JOIN community.forum_recommended_topics recommendation ON recommendation.legacy_id=(payload->>'recommended_topic_id')::bigint
JOIN community.forum_topics topic ON topic.legacy_id=(payload->>'topic_id')::bigint
ON CONFLICT(legacy_id) DO UPDATE SET recommendation_id=EXCLUDED.recommendation_id,topic_id=EXCLUDED.topic_id,display_order=EXCLUDED.display_order`},
		{source: "forum_topic_visits", target: "community.forum_topic_visits", query: `
WITH source AS (SELECT payload,$2::timestamptz generated_at FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='forum_topic_visits')
INSERT INTO community.forum_topic_visits(id,legacy_id,forum_id,topic_id,account_id,anonymous_uid,created_at)
SELECT md5('community-forum-visit:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,forum.id,topic.id,account.id,
       NULLIF(payload->>'uid',''),COALESCE(to_timestamp(NULLIF(payload->>'created_at','')::double precision),generated_at)
FROM source LEFT JOIN community.forums forum ON forum.legacy_id=NULLIF(payload->>'forum_id','')::bigint
LEFT JOIN community.forum_topics topic ON topic.legacy_id=NULLIF(payload->>'topic_id','')::bigint
LEFT JOIN identity.accounts account ON account.legacy_id=NULLIF(payload->>'user_id','')::bigint
WHERE forum.id IS NOT NULL OR topic.id IS NOT NULL
ON CONFLICT(legacy_id) DO UPDATE SET forum_id=EXCLUDED.forum_id,topic_id=EXCLUDED.topic_id,account_id=EXCLUDED.account_id,
anonymous_uid=EXCLUDED.anonymous_uid`},
		{source: "forum_topics", target: "community.forum_topics", query: `
UPDATE community.forum_topics topic SET
    posts_count=(SELECT count(*)::int FROM community.forum_topic_posts post WHERE post.topic_id=topic.id AND post.deleted_at IS NULL),
    likes_count=(SELECT count(*)::int FROM community.forum_topic_likes liked WHERE liked.topic_id=topic.id),
    views_count=(SELECT count(*)::bigint FROM community.forum_topic_visits visit WHERE visit.topic_id=topic.id),
    updated_at=GREATEST(topic.updated_at,COALESCE((SELECT max(post.updated_at) FROM community.forum_topic_posts post WHERE post.topic_id=topic.id),topic.updated_at))
WHERE topic.legacy_id IS NOT NULL AND EXISTS(SELECT 1 FROM migration.runs run WHERE run.id=$1::uuid)`},
		{source: "forum_topic_posts", target: "community.forum_topic_posts", query: `
UPDATE community.forum_topic_posts post SET likes_count=(SELECT count(*)::int FROM community.forum_topic_likes liked WHERE liked.post_id=post.id)
WHERE post.legacy_id IS NOT NULL AND EXISTS(SELECT 1 FROM migration.runs run WHERE run.id=$1::uuid)`},
		{source: "events", target: "community.events", query: `
WITH source AS (SELECT payload,$2::timestamptz generated_at FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='events')
INSERT INTO community.events(id,legacy_id,creator_id,category_id,slug,event_type,status,is_private,thumbnail_path,cover_path,icon_path,
demo_video_source,demo_video_path,sales_count,capacity,purchase_limit,duration_minutes,starts_at,ends_at,sales_end_at,countdown_enabled,
countdown_reference,timezone,support_enabled,certificate_enabled,reviewer_message,created_at,updated_at)
SELECT md5('community-event:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,creator.id,category.id,payload->>'slug',
       CASE WHEN payload->>'type'='in_person' THEN 'in_person' ELSE 'online' END,
       CASE payload->>'status' WHEN 'publish' THEN 'published' WHEN 'unpublish' THEN 'unpublished'
            WHEN 'pending' THEN 'pending' WHEN 'canceled' THEN 'canceled' WHEN 'rejected' THEN 'rejected' ELSE 'draft' END,
       COALESCE(NULLIF(payload->>'private','')::integer,0)<>0,NULLIF(payload->>'thumbnail',''),NULLIF(payload->>'cover_image',''),
       NULLIF(payload->>'icon',''),NULLIF(payload->>'video_demo_source',''),NULLIF(payload->>'video_demo',''),
       GREATEST(0,COALESCE(NULLIF(payload->>'sales_count_number','')::bigint,0)),NULLIF(payload->>'capacity','')::integer,
       NULLIF(payload->>'purchase_limit_count','')::integer,NULLIF(payload->>'duration','')::integer,
       CASE WHEN COALESCE(NULLIF(payload->>'start_date','')::double precision,0)>0 THEN to_timestamp((payload->>'start_date')::double precision) END,
       CASE WHEN COALESCE(NULLIF(payload->>'end_date','')::double precision,0)>0 THEN to_timestamp((payload->>'end_date')::double precision) END,
       CASE WHEN COALESCE(NULLIF(payload->>'sales_end_date','')::double precision,0)>0 THEN to_timestamp((payload->>'sales_end_date')::double precision) END,
       COALESCE(NULLIF(payload->>'enable_countdown','')::integer,0)<>0,NULLIF(payload->>'countdown_time_reference',''),
       COALESCE(NULLIF(payload->>'timezone',''),'UTC'),COALESCE(NULLIF(payload->>'support','')::integer,0)<>0,
       COALESCE(NULLIF(payload->>'certificate','')::integer,0)<>0,NULLIF(payload->>'message_for_reviewer',''),
       COALESCE(to_timestamp(NULLIF(payload->>'created_at','')::double precision),generated_at),
       COALESCE(to_timestamp(NULLIF(payload->>'updated_at','')::double precision),to_timestamp(NULLIF(payload->>'created_at','')::double precision),generated_at)
FROM source JOIN identity.accounts creator ON creator.legacy_id=(payload->>'creator_id')::bigint
LEFT JOIN learning.categories category ON category.legacy_id=NULLIF(payload->>'category_id','')::bigint
ON CONFLICT(legacy_id) DO UPDATE SET creator_id=EXCLUDED.creator_id,category_id=EXCLUDED.category_id,slug=EXCLUDED.slug,event_type=EXCLUDED.event_type,
status=EXCLUDED.status,is_private=EXCLUDED.is_private,thumbnail_path=EXCLUDED.thumbnail_path,cover_path=EXCLUDED.cover_path,icon_path=EXCLUDED.icon_path,
demo_video_source=EXCLUDED.demo_video_source,demo_video_path=EXCLUDED.demo_video_path,sales_count=EXCLUDED.sales_count,capacity=EXCLUDED.capacity,
purchase_limit=EXCLUDED.purchase_limit,duration_minutes=EXCLUDED.duration_minutes,starts_at=EXCLUDED.starts_at,ends_at=EXCLUDED.ends_at,
sales_end_at=EXCLUDED.sales_end_at,countdown_enabled=EXCLUDED.countdown_enabled,countdown_reference=EXCLUDED.countdown_reference,
timezone=EXCLUDED.timezone,support_enabled=EXCLUDED.support_enabled,certificate_enabled=EXCLUDED.certificate_enabled,
reviewer_message=EXCLUDED.reviewer_message,updated_at=EXCLUDED.updated_at,deleted_at=NULL`},
		{source: "event_translations", target: "community.event_translations", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='event_translations')
INSERT INTO community.event_translations(id,legacy_id,event_id,locale,title,subtitle,seo_description,summary,description)
SELECT md5('community-event-translation:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,event.id,lower(payload->>'locale'),payload->>'title',
       NULLIF(payload->>'subtitle',''),NULLIF(payload->>'seo_description',''),NULLIF(payload->>'summary',''),NULLIF(payload->>'description','')
FROM source JOIN community.events event ON event.legacy_id=(payload->>'event_id')::bigint
ON CONFLICT(legacy_id) DO UPDATE SET event_id=EXCLUDED.event_id,locale=EXCLUDED.locale,title=EXCLUDED.title,subtitle=EXCLUDED.subtitle,
seo_description=EXCLUDED.seo_description,summary=EXCLUDED.summary,description=EXCLUDED.description`},
		{source: "event_tickets", target: "community.event_tickets", query: `
WITH source AS (SELECT payload,$2::timestamptz generated_at FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='event_tickets')
INSERT INTO community.event_tickets(id,legacy_id,event_id,price_minor,icon,capacity,reward_points,discount_percent,discount_starts_at,discount_ends_at,display_order,enabled,created_at,updated_at)
SELECT md5('community-event-ticket:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,event.id,
       GREATEST(0,round(COALESCE(NULLIF(payload->>'price','')::numeric,0)*100)::bigint),NULLIF(payload->>'icon',''),
       NULLIF(payload->>'capacity','')::integer,NULLIF(payload->>'point','')::integer,NULLIF(payload->>'discount','')::integer,
       CASE WHEN COALESCE(NULLIF(payload->>'discount_start_at','')::double precision,0)>0 THEN to_timestamp((payload->>'discount_start_at')::double precision) END,
       CASE WHEN COALESCE(NULLIF(payload->>'discount_end_at','')::double precision,0)>0 THEN to_timestamp((payload->>'discount_end_at')::double precision) END,
       COALESCE(NULLIF(payload->>'order','')::integer,0),COALESCE(NULLIF(payload->>'enable','')::integer,0)<>0,
       COALESCE(to_timestamp(NULLIF(payload->>'created_at','')::double precision),generated_at),generated_at
FROM source JOIN community.events event ON event.legacy_id=(payload->>'event_id')::bigint
ON CONFLICT(legacy_id) DO UPDATE SET event_id=EXCLUDED.event_id,price_minor=EXCLUDED.price_minor,icon=EXCLUDED.icon,capacity=EXCLUDED.capacity,
reward_points=EXCLUDED.reward_points,discount_percent=EXCLUDED.discount_percent,discount_starts_at=EXCLUDED.discount_starts_at,
discount_ends_at=EXCLUDED.discount_ends_at,display_order=EXCLUDED.display_order,enabled=EXCLUDED.enabled,updated_at=EXCLUDED.updated_at`},
		{source: "event_ticket_translations", target: "community.event_ticket_translations", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='event_ticket_translations')
INSERT INTO community.event_ticket_translations(id,legacy_id,ticket_id,locale,title,description,options)
SELECT md5('community-event-ticket-translation:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,ticket.id,lower(payload->>'locale'),
       payload->>'title',NULLIF(payload->>'description',''),COALESCE(NULLIF(payload->>'options',''),'[]')::jsonb
FROM source JOIN community.event_tickets ticket ON ticket.legacy_id=(payload->>'event_ticket_id')::bigint
ON CONFLICT(legacy_id) DO UPDATE SET ticket_id=EXCLUDED.ticket_id,locale=EXCLUDED.locale,title=EXCLUDED.title,
description=EXCLUDED.description,options=EXCLUDED.options`},
		{source: "event_speakers", target: "community.event_speakers", query: `
WITH source AS (SELECT payload,$2::timestamptz generated_at FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='event_speakers')
INSERT INTO community.event_speakers(id,legacy_id,event_id,image_path,external_url,display_order,enabled,created_at,updated_at)
SELECT md5('community-event-speaker:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,event.id,NULLIF(payload->>'image',''),NULLIF(payload->>'link',''),
       COALESCE(NULLIF(payload->>'order','')::integer,0),COALESCE(NULLIF(payload->>'enable','')::integer,0)<>0,
       COALESCE(to_timestamp(NULLIF(payload->>'created_at','')::double precision),generated_at),generated_at
FROM source JOIN community.events event ON event.legacy_id=(payload->>'event_id')::bigint
ON CONFLICT(legacy_id) DO UPDATE SET event_id=EXCLUDED.event_id,image_path=EXCLUDED.image_path,external_url=EXCLUDED.external_url,
display_order=EXCLUDED.display_order,enabled=EXCLUDED.enabled,updated_at=EXCLUDED.updated_at`},
		{source: "event_speaker_translations", target: "community.event_speaker_translations", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='event_speaker_translations')
INSERT INTO community.event_speaker_translations(id,legacy_id,speaker_id,locale,name,job_title,description)
SELECT md5('community-event-speaker-translation:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,speaker.id,lower(payload->>'locale'),
       payload->>'name',NULLIF(payload->>'job',''),NULLIF(payload->>'description','')
FROM source JOIN community.event_speakers speaker ON speaker.legacy_id=(payload->>'event_speaker_id')::bigint
ON CONFLICT(legacy_id) DO UPDATE SET speaker_id=EXCLUDED.speaker_id,locale=EXCLUDED.locale,name=EXCLUDED.name,
job_title=EXCLUDED.job_title,description=EXCLUDED.description`},
		{source: "specific_locations", target: "community.event_locations", query: `
WITH source AS (SELECT payload,$2::timestamptz generated_at FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='specific_locations' AND payload->>'targetable_type'=E'App\\Models\\Event')
INSERT INTO community.event_locations(id,legacy_id,event_id,legacy_country_id,legacy_province_id,legacy_city_id,legacy_district_id,geo_center,address,zip_code,created_at,updated_at)
SELECT md5('community-event-location:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,event.id,NULLIF(payload->>'country_id','')::bigint,
       NULLIF(payload->>'province_id','')::bigint,NULLIF(payload->>'city_id','')::bigint,NULLIF(payload->>'district_id','')::bigint,
       NULLIF(payload->>'geo_center',''),NULLIF(payload->>'address',''),NULLIF(payload->>'zip_code',''),generated_at,generated_at
FROM source JOIN community.events event ON event.legacy_id=(payload->>'targetable_id')::bigint
ON CONFLICT(legacy_id) DO UPDATE SET event_id=EXCLUDED.event_id,legacy_country_id=EXCLUDED.legacy_country_id,
legacy_province_id=EXCLUDED.legacy_province_id,legacy_city_id=EXCLUDED.legacy_city_id,legacy_district_id=EXCLUDED.legacy_district_id,
geo_center=EXCLUDED.geo_center,address=EXCLUDED.address,zip_code=EXCLUDED.zip_code,updated_at=EXCLUDED.updated_at`},
		{source: "event_filter_options", target: "community.event_filter_options", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='event_filter_options')
INSERT INTO community.event_filter_options(id,legacy_id,event_id,legacy_filter_option_id)
SELECT md5('community-event-filter-option:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,event.id,(payload->>'filter_option_id')::bigint
FROM source JOIN community.events event ON event.legacy_id=(payload->>'event_id')::bigint
ON CONFLICT(legacy_id) DO UPDATE SET event_id=EXCLUDED.event_id,legacy_filter_option_id=EXCLUDED.legacy_filter_option_id`},
		{source: "event_reports", target: "community.event_reports", query: `
WITH source AS (SELECT payload,$2::timestamptz generated_at FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='event_reports')
INSERT INTO community.event_reports(id,legacy_id,reporter_id,event_id,reason,message,created_at,updated_at)
SELECT md5('community-event-report:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,account.id,event.id,payload->>'reason',
       NULLIF(payload->>'message',''),COALESCE(to_timestamp(NULLIF(payload->>'created_at','')::double precision),generated_at),generated_at
FROM source JOIN identity.accounts account ON account.legacy_id=(payload->>'user_id')::bigint
JOIN community.events event ON event.legacy_id=(payload->>'event_id')::bigint
ON CONFLICT(legacy_id) DO UPDATE SET reporter_id=EXCLUDED.reporter_id,event_id=EXCLUDED.event_id,reason=EXCLUDED.reason,
message=EXCLUDED.message,updated_at=EXCLUDED.updated_at`},
		{source: "event_tickets_sold", target: "community.event_ticket_sales", query: `
WITH source AS (SELECT payload,$2::timestamptz generated_at FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='event_tickets_sold')
INSERT INTO community.event_ticket_sales(id,legacy_id,buyer_id,ticket_id,legacy_sale_id,code,paid_amount_minor,paid_at,created_at)
SELECT md5('community-event-ticket-sale:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,account.id,ticket.id,
       NULLIF(payload->>'sale_id','')::bigint,payload->>'code',GREATEST(0,round(COALESCE(NULLIF(payload->>'paid_amount','')::numeric,0)*100)::bigint),
       COALESCE(to_timestamp(NULLIF(payload->>'paid_at','')::double precision),generated_at),generated_at
FROM source JOIN identity.accounts account ON account.legacy_id=(payload->>'user_id')::bigint
JOIN community.event_tickets ticket ON ticket.legacy_id=(payload->>'event_ticket_id')::bigint
ON CONFLICT(legacy_id) DO UPDATE SET buyer_id=EXCLUDED.buyer_id,ticket_id=EXCLUDED.ticket_id,legacy_sale_id=EXCLUDED.legacy_sale_id,
code=EXCLUDED.code,paid_amount_minor=EXCLUDED.paid_amount_minor,paid_at=EXCLUDED.paid_at`},
		{source: "event_tickets_sold", target: "community.events", query: `
UPDATE community.events event SET sales_count=GREATEST(event.sales_count,(SELECT count(*)::bigint FROM community.event_ticket_sales sold JOIN community.event_tickets ticket ON ticket.id=sold.ticket_id WHERE ticket.event_id=event.id))
WHERE event.legacy_id IS NOT NULL AND EXISTS(SELECT 1 FROM migration.runs run WHERE run.id=$1::uuid)`},
		{source: "event_tickets_sold", target: "community.event_ticket_sales", query: `DELETE FROM community.event_ticket_sales target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='event_tickets_sold' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{source: "event_reports", target: "community.event_reports", query: `DELETE FROM community.event_reports target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='event_reports' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{source: "event_filter_options", target: "community.event_filter_options", query: `DELETE FROM community.event_filter_options target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='event_filter_options' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{source: "specific_locations", target: "community.event_locations", query: `DELETE FROM community.event_locations target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='specific_locations' AND source.payload->>'targetable_type'=E'App\\Models\\Event' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{source: "event_speaker_translations", target: "community.event_speaker_translations", query: `DELETE FROM community.event_speaker_translations target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='event_speaker_translations' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{source: "event_speakers", target: "community.event_speakers", query: `DELETE FROM community.event_speakers target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='event_speakers' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{source: "event_ticket_translations", target: "community.event_ticket_translations", query: `DELETE FROM community.event_ticket_translations target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='event_ticket_translations' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{source: "event_tickets", target: "community.event_tickets", query: `DELETE FROM community.event_tickets target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='event_tickets' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{source: "event_translations", target: "community.event_translations", query: `DELETE FROM community.event_translations target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='event_translations' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{source: "events", target: "community.events", query: `DELETE FROM community.events target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='events' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{source: "forum_topic_visits", target: "community.forum_topic_visits", query: `DELETE FROM community.forum_topic_visits target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='forum_topic_visits' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{source: "forum_recommended_topic_items", target: "community.forum_recommended_topic_items", query: `DELETE FROM community.forum_recommended_topic_items target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='forum_recommended_topic_items' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{source: "forum_recommended_topic_translations", target: "community.forum_recommended_topic_translations", query: `DELETE FROM community.forum_recommended_topic_translations target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='forum_recommended_topic_translations' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{source: "forum_recommended_topics", target: "community.forum_recommended_topics", query: `DELETE FROM community.forum_recommended_topics target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='forum_recommended_topics' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{source: "forum_featured_topics", target: "community.forum_featured_topics", query: `DELETE FROM community.forum_featured_topics target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='forum_featured_topics' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{source: "forum_topic_reports", target: "community.forum_topic_reports", query: `DELETE FROM community.forum_topic_reports target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='forum_topic_reports' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{source: "forum_topic_bookmarks", target: "community.forum_topic_bookmarks", query: `DELETE FROM community.forum_topic_bookmarks target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='forum_topic_bookmarks' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{source: "forum_topic_likes", target: "community.forum_topic_likes", query: `DELETE FROM community.forum_topic_likes target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='forum_topic_likes' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{source: "forum_topic_posts", target: "community.forum_topic_posts", query: `DELETE FROM community.forum_topic_posts target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='forum_topic_posts' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{source: "forum_topic_attachments", target: "community.forum_topic_attachments", query: `DELETE FROM community.forum_topic_attachments target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='forum_topic_attachments' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{source: "forum_topics", target: "community.forum_topics", query: `DELETE FROM community.forum_topics target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='forum_topics' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{source: "forum_translations", target: "community.forum_translations", query: `DELETE FROM community.forum_translations target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='forum_translations' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{source: "forums", target: "community.forums", query: `DELETE FROM community.forums target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='forums' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{source: "blog_featured_categories", target: "community.blog_featured_categories", query: `DELETE FROM community.blog_featured_categories target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='blog_featured_categories' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{source: "related_posts", target: "community.blog_related_posts", query: `DELETE FROM community.blog_related_posts target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='related_posts' AND source.payload->>'targetable_type'=E'App\\Models\\Blog' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{source: "blog_translations", target: "community.blog_post_translations", query: `DELETE FROM community.blog_post_translations target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='blog_translations' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{source: "blog", target: "community.blog_posts", query: `DELETE FROM community.blog_posts target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='blog' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{source: "blog_category_translations", target: "community.blog_category_translations", query: `DELETE FROM community.blog_category_translations target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='blog_category_translations' AND (source.payload->>'id')::bigint=target.legacy_id)`},
		{source: "blog_categories", target: "community.blog_categories", query: `DELETE FROM community.blog_categories target WHERE target.legacy_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM migration.active_source_rows source WHERE source.run_id=$1::uuid AND source.table_name='blog_categories' AND (source.payload->>'id')::bigint=target.legacy_id)`},
	}
}
