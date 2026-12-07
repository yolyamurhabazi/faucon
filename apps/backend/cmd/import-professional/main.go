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
	runID := flag.String("run", "", "loaded/reconciled migration run UUID used as the professional source")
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
	selectedRun, err := resolveRun(ctx, pool, strings.TrimSpace(*runID))
	if err != nil {
		logger.Error("resolve migration run", "error", err)
		os.Exit(1)
	}
	if err := importProfessional(ctx, pool, selectedRun, *strictCounts, logger); err != nil {
		logger.Error("import professional profiles and skills", "run_id", selectedRun, "error", err)
		os.Exit(1)
	}
	logger.Info("professional profiles and skills imported", "run_id", selectedRun)
}

func resolveRun(ctx context.Context, pool *pgxpool.Pool, requested string) (string, error) {
	query := `SELECT run.id::text FROM migration.runs run
WHERE run.status IN ('loaded','reconciled')
AND EXISTS (SELECT 1 FROM migration.active_source_rows row WHERE row.run_id=run.id)`
	arguments := []any{}
	if requested != "" {
		query += ` AND run.id=$1::uuid`
		arguments = append(arguments, requested)
	}
	query += ` ORDER BY run.started_at DESC LIMIT 1`
	var id string
	if err := pool.QueryRow(ctx, query, arguments...).Scan(&id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", errors.New("no loaded or reconciled migration run is available")
		}
		return "", err
	}
	return id, nil
}

func importProfessional(ctx context.Context, pool *pgxpool.Pool, runID string, strict bool, logger *slog.Logger) error {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('professional-foundation-import'))`); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `SET LOCAL TIME ZONE 'UTC'`); err != nil {
		return err
	}
	for _, step := range importSteps() {
		result, err := tx.Exec(ctx, step.query, runID)
		if err != nil {
			return fmt.Errorf("import %s: %w", step.source, err)
		}
		logger.Info("professional table imported", "source", step.source, "target", step.target, "affected", result.RowsAffected())
	}
	if err := reconcile(ctx, tx, runID, strict); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func reconcile(ctx context.Context, tx pgx.Tx, runID string, strict bool) error {
	checks := []struct{ source, target string }{
		{"skill_categories", "professional.skill_categories"},
		{"skill_category_translations", "professional.skill_category_translations"},
		{"skills", "professional.skills"},
		{"skill_translations", "professional.skill_translations"},
		{"professional_profiles", "professional.profiles"},
		{"user_skills", "professional.user_skills"},
		{"skill_evidences", "professional.skill_evidences"},
		{"startups", "professional.startups"},
		{"startup_members", "professional.startup_members"},
		{"professional_projects", "professional.projects"},
		{"job_categories", "professional.job_categories"},
		{"job_category_translations", "professional.job_category_translations"},
		{"job_employment_types", "professional.job_employment_types"},
		{"job_employment_type_translations", "professional.job_employment_type_translations"},
		{"job_experience_levels", "professional.job_experience_levels"},
		{"job_experience_level_translations", "professional.job_experience_level_translations"},
		{"jobs", "professional.jobs"},
		{"job_translations", "professional.job_translations"},
		{"job_requests", "professional.job_applications"},
		{"job_pipeline_events", "professional.job_application_events"},
		{"job_interviews", "professional.job_interviews"},
		{"professional_blocks", "professional.blocks"},
		{"professional_conversations", "professional.conversations"},
		{"professional_conversation_participants", "professional.conversation_participants"},
		{"professional_messages", "professional.messages"},
		{"freelance_missions", "professional.freelance_missions"},
		{"freelance_services", "professional.freelance_services"},
		{"freelance_service_packages", "professional.freelance_service_packages"},
		{"freelance_proposals", "professional.freelance_proposals"},
		{"freelance_contracts", "professional.freelance_contracts"},
		{"freelance_milestones", "professional.freelance_milestones"},
		{"marketplace_payment_ledger", "professional.marketplace_payment_ledger"},
		{"freelance_disputes", "professional.freelance_disputes"},
		{"impact_goals", "professional.impact_goals"},
		{"impact_goal_skills", "professional.impact_goal_skills"},
		{"impact_paths", "professional.impact_paths"},
		{"impact_path_steps", "professional.impact_path_steps"},
		{"professional_outcomes", "professional.professional_outcomes"},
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
	var expectedProjectSkills, actualProjectSkills int
	if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM migration.active_source_rows
WHERE run_id=$1::uuid AND table_name='skillables' AND payload->>'skillable_type'=E'App\\Models\\ProfessionalProject'`, runID).Scan(&expectedProjectSkills); err != nil {
		return err
	}
	if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM professional.project_skills`).Scan(&actualProjectSkills); err != nil {
		return err
	}
	projectSkillMismatch := actualProjectSkills < expectedProjectSkills
	if strict {
		projectSkillMismatch = actualProjectSkills != expectedProjectSkills
	}
	if projectSkillMismatch {
		differences = append(differences, fmt.Sprintf("project_skills source=%d target=%d", expectedProjectSkills, actualProjectSkills))
	}
	var expectedJobSkills, actualJobSkills int
	if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM migration.active_source_rows
WHERE run_id=$1::uuid AND table_name='skillables' AND payload->>'skillable_type'=E'App\\Models\\Job'`, runID).Scan(&expectedJobSkills); err != nil {
		return err
	}
	if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM professional.job_skills job_skill
JOIN professional.jobs job ON job.id=job_skill.job_id WHERE job.legacy_id IS NOT NULL`).Scan(&actualJobSkills); err != nil {
		return err
	}
	jobSkillMismatch := actualJobSkills < expectedJobSkills
	if strict {
		jobSkillMismatch = actualJobSkills != expectedJobSkills
	}
	if jobSkillMismatch {
		differences = append(differences, fmt.Sprintf("job_skills source=%d target=%d", expectedJobSkills, actualJobSkills))
	}
	for _, check := range []struct{ source, kind string }{
		{"professional_connections", "professional_connection"},
		{"follows", "legacy_follow"},
	} {
		var expected, actual int
		if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name=$2`, runID, check.source).Scan(&expected); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM professional.connections WHERE source_kind=$1`, check.kind).Scan(&actual); err != nil {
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
	for _, check := range []struct {
		name      string
		sourceSQL string
		targetSQL string
	}{
		{"social_posts", `SELECT count(*)::int FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='professional_posts'`, `SELECT count(*)::int FROM professional.posts WHERE legacy_id IS NOT NULL`},
		{"social_post_media", `SELECT count(*)::int FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='professional_post_media'`, `SELECT count(*)::int FROM professional.post_media WHERE legacy_id IS NOT NULL`},
		{"social_comments", `SELECT count(*)::int FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='professional_comments' AND payload->>'commentable_type'=E'App\\Models\\ProfessionalPost'`, `SELECT count(*)::int FROM professional.comments WHERE legacy_id IS NOT NULL`},
		{"social_reactions", `SELECT count(*)::int FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='professional_reactions' AND payload->>'reactable_type' IN (E'App\\Models\\ProfessionalPost',E'App\\Models\\ProfessionalComment')`, `SELECT count(*)::int FROM professional.reactions WHERE legacy_id IS NOT NULL`},
		{"social_bookmarks", `SELECT count(*)::int FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='professional_bookmarks' AND payload->>'bookmarkable_type'=E'App\\Models\\ProfessionalPost'`, `SELECT count(*)::int FROM professional.bookmarks WHERE legacy_id IS NOT NULL`},
		{"social_shares", `SELECT count(*)::int FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='professional_post_shares'`, `SELECT count(*)::int FROM professional.post_shares WHERE legacy_id IS NOT NULL`},
		{"social_stories", `SELECT count(*)::int FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='professional_stories'`, `SELECT count(*)::int FROM professional.stories WHERE legacy_id IS NOT NULL`},
	} {
		var expected, actual int
		if err := tx.QueryRow(ctx, check.sourceSQL, runID).Scan(&expected); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, check.targetSQL).Scan(&actual); err != nil {
			return err
		}
		mismatch := actual < expected
		if strict {
			mismatch = actual != expected
		}
		if mismatch {
			differences = append(differences, fmt.Sprintf("%s source=%d target=%d", check.name, expected, actual))
		}
	}
	if len(differences) > 0 {
		sort.Strings(differences)
		return fmt.Errorf("professional reconciliation failed: %s", strings.Join(differences, ", "))
	}
	return nil
}

func importSteps() []importStep {
	return []importStep{
		{source: "skill_categories", target: "professional.skill_categories", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='skill_categories')
INSERT INTO professional.skill_categories (id,legacy_id,slug,active,created_at,updated_at)
SELECT md5('professional-skill-category:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,payload->>'slug',
       COALESCE((payload->>'active')::integer,0)<>0,
       COALESCE(NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),
       COALESCE(NULLIF(payload->>'updated_at','')::timestamptz,NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP)
FROM source
ON CONFLICT (legacy_id) DO UPDATE SET slug=EXCLUDED.slug,active=EXCLUDED.active,updated_at=EXCLUDED.updated_at`},
		{source: "skill_categories", target: "professional.skill_categories", query: `
WITH source AS (SELECT (payload->>'id')::bigint id,NULLIF(payload->>'parent_id','')::bigint parent_id FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='skill_categories')
UPDATE professional.skill_categories child SET parent_id=parent.id
FROM source LEFT JOIN professional.skill_categories parent ON parent.legacy_id=source.parent_id
WHERE child.legacy_id=source.id AND child.parent_id IS DISTINCT FROM parent.id`},
		{source: "skill_category_translations", target: "professional.skill_category_translations", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='skill_category_translations')
INSERT INTO professional.skill_category_translations (id,legacy_id,category_id,locale,title)
SELECT md5('professional-skill-category-translation:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,category.id,payload->>'locale',payload->>'title'
FROM source JOIN professional.skill_categories category ON category.legacy_id=(payload->>'skill_category_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET category_id=EXCLUDED.category_id,locale=EXCLUDED.locale,title=EXCLUDED.title`},
		{source: "skills", target: "professional.skills", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='skills')
INSERT INTO professional.skills (id,legacy_id,category_id,slug,synonyms,active,created_at,updated_at)
SELECT (payload->>'public_id')::uuid,(payload->>'id')::bigint,category.id,payload->>'slug',
       CASE WHEN jsonb_typeof(payload->'synonyms')='array' THEN payload->'synonyms' ELSE '[]'::jsonb END,
       COALESCE((payload->>'active')::integer,0)<>0,
       COALESCE(NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),
       COALESCE(NULLIF(payload->>'updated_at','')::timestamptz,NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP)
FROM source LEFT JOIN professional.skill_categories category ON category.legacy_id=NULLIF(payload->>'category_id','')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET category_id=EXCLUDED.category_id,slug=EXCLUDED.slug,synonyms=EXCLUDED.synonyms,active=EXCLUDED.active,updated_at=EXCLUDED.updated_at`},
		{source: "skill_translations", target: "professional.skill_translations", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='skill_translations')
INSERT INTO professional.skill_translations (id,legacy_id,skill_id,locale,title,description)
SELECT md5('professional-skill-translation:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,skill.id,payload->>'locale',payload->>'title',NULLIF(payload->>'description','')
FROM source JOIN professional.skills skill ON skill.legacy_id=(payload->>'skill_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET skill_id=EXCLUDED.skill_id,locale=EXCLUDED.locale,title=EXCLUDED.title,description=EXCLUDED.description`},
		{source: "professional_profiles", target: "professional.profiles", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='professional_profiles')
INSERT INTO professional.profiles (id,legacy_id,account_id,slug,professional_title,summary,availability,location,preferred_work_arrangement,preferred_currency,section_order,privacy,is_public,analytics_consent,created_at,updated_at)
SELECT (payload->>'public_id')::uuid,(payload->>'id')::bigint,account.id,payload->>'slug',NULLIF(payload->>'professional_title',''),NULLIF(payload->>'summary',''),
       COALESCE(NULLIF(payload->>'availability',''),'unavailable'),NULLIF(payload->>'location',''),NULLIF(payload->>'preferred_work_arrangement',''),upper(NULLIF(payload->>'preferred_currency','')),
       CASE WHEN jsonb_typeof(payload->'section_order')='array' THEN payload->'section_order' ELSE '[]'::jsonb END,
       CASE WHEN jsonb_typeof(payload->'privacy')='object' THEN payload->'privacy' ELSE '{}'::jsonb END,
       COALESCE((payload->>'is_public')::integer,0)<>0,COALESCE((payload->>'analytics_consent')::integer,0)<>0,
       COALESCE(NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),
       COALESCE(NULLIF(payload->>'updated_at','')::timestamptz,NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP)
FROM source JOIN identity.accounts account ON account.legacy_id=(payload->>'user_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET account_id=EXCLUDED.account_id,slug=EXCLUDED.slug,professional_title=EXCLUDED.professional_title,summary=EXCLUDED.summary,availability=EXCLUDED.availability,location=EXCLUDED.location,preferred_work_arrangement=EXCLUDED.preferred_work_arrangement,preferred_currency=EXCLUDED.preferred_currency,section_order=EXCLUDED.section_order,privacy=EXCLUDED.privacy,is_public=EXCLUDED.is_public,analytics_consent=EXCLUDED.analytics_consent,updated_at=EXCLUDED.updated_at`},
		{source: "user_skills", target: "professional.user_skills", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='user_skills')
INSERT INTO professional.user_skills (id,legacy_id,account_id,skill_id,level,progress,status,is_visible,created_at,updated_at)
SELECT md5('professional-user-skill:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,account.id,skill.id,
       COALESCE((payload->>'level')::smallint,1),COALESCE((payload->>'progress')::smallint,0),COALESCE(NULLIF(payload->>'status',''),'declared'),COALESCE((payload->>'is_visible')::integer,0)<>0,
       COALESCE(NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),COALESCE(NULLIF(payload->>'updated_at','')::timestamptz,NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP)
FROM source JOIN identity.accounts account ON account.legacy_id=(payload->>'user_id')::bigint JOIN professional.skills skill ON skill.legacy_id=(payload->>'skill_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET account_id=EXCLUDED.account_id,skill_id=EXCLUDED.skill_id,level=EXCLUDED.level,progress=EXCLUDED.progress,status=EXCLUDED.status,is_visible=EXCLUDED.is_visible,updated_at=EXCLUDED.updated_at`},
		{source: "skill_evidences", target: "professional.skill_evidences", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='skill_evidences')
INSERT INTO professional.skill_evidences (id,legacy_id,account_id,skill_id,evidence_type,source_type,source_legacy_id,issuer_account_id,level,score,metadata,verified_at,created_at)
SELECT (payload->>'public_id')::uuid,(payload->>'id')::bigint,account.id,skill.id,COALESCE(NULLIF(payload->>'evidence_type',''),'declaration'),NULLIF(payload->>'source_type',''),NULLIF(payload->>'source_id','')::bigint,issuer.id,
       COALESCE((payload->>'level')::smallint,1),NULLIF(payload->>'score','')::smallint,
       CASE WHEN jsonb_typeof(payload->'metadata')='object' THEN payload->'metadata' ELSE '{}'::jsonb END,
       NULLIF(payload->>'verified_at','')::timestamptz,COALESCE(NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP)
FROM source JOIN identity.accounts account ON account.legacy_id=(payload->>'user_id')::bigint JOIN professional.skills skill ON skill.legacy_id=(payload->>'skill_id')::bigint
LEFT JOIN identity.accounts issuer ON issuer.legacy_id=NULLIF(payload->>'issuer_id','')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET account_id=EXCLUDED.account_id,skill_id=EXCLUDED.skill_id,evidence_type=EXCLUDED.evidence_type,source_type=EXCLUDED.source_type,source_legacy_id=EXCLUDED.source_legacy_id,issuer_account_id=EXCLUDED.issuer_account_id,level=EXCLUDED.level,score=EXCLUDED.score,metadata=EXCLUDED.metadata,verified_at=EXCLUDED.verified_at,created_at=EXCLUDED.created_at`},
		{source: "startups", target: "professional.startups", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='startups')
INSERT INTO professional.startups (id,legacy_id,owner_id,slug,name,tagline,pitch,sector,stage,country,website,logo_path,cover_path,pitch_deck_path,pitch_visibility,traction,status,created_at,updated_at,deleted_at)
SELECT (payload->>'public_id')::uuid,(payload->>'id')::bigint,account.id,payload->>'slug',payload->>'name',NULLIF(payload->>'tagline',''),NULLIF(payload->>'pitch',''),NULLIF(payload->>'sector',''),
       COALESCE(NULLIF(payload->>'stage',''),'idea'),upper(NULLIF(payload->>'country','')),NULLIF(payload->>'website',''),NULLIF(payload->>'logo',''),NULLIF(payload->>'cover_image',''),NULLIF(payload->>'pitch_deck',''),
       COALESCE(NULLIF(payload->>'pitch_visibility',''),'private'),COALESCE(NULLIF(payload->>'traction','')::jsonb,'{}'::jsonb),COALESCE(NULLIF(payload->>'status',''),'draft'),
       COALESCE(NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),COALESCE(NULLIF(payload->>'updated_at','')::timestamptz,NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),NULLIF(payload->>'deleted_at','')::timestamptz
FROM source JOIN identity.accounts account ON account.legacy_id=(payload->>'owner_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET owner_id=EXCLUDED.owner_id,slug=EXCLUDED.slug,name=EXCLUDED.name,tagline=EXCLUDED.tagline,pitch=EXCLUDED.pitch,sector=EXCLUDED.sector,stage=EXCLUDED.stage,country=EXCLUDED.country,website=EXCLUDED.website,logo_path=EXCLUDED.logo_path,cover_path=EXCLUDED.cover_path,pitch_deck_path=EXCLUDED.pitch_deck_path,pitch_visibility=EXCLUDED.pitch_visibility,traction=EXCLUDED.traction,status=EXCLUDED.status,updated_at=EXCLUDED.updated_at,deleted_at=EXCLUDED.deleted_at`},
		{source: "startup_members", target: "professional.startup_members", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='startup_members')
INSERT INTO professional.startup_members (id,legacy_id,startup_id,account_id,role,title,status,created_at,updated_at)
SELECT md5('professional-startup-member:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,startup.id,account.id,COALESCE(NULLIF(payload->>'role',''),'member'),NULLIF(payload->>'title',''),COALESCE(NULLIF(payload->>'status',''),'invited'),
       COALESCE(NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),COALESCE(NULLIF(payload->>'updated_at','')::timestamptz,NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP)
FROM source JOIN professional.startups startup ON startup.legacy_id=(payload->>'startup_id')::bigint JOIN identity.accounts account ON account.legacy_id=(payload->>'user_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET startup_id=EXCLUDED.startup_id,account_id=EXCLUDED.account_id,role=EXCLUDED.role,title=EXCLUDED.title,status=EXCLUDED.status,updated_at=EXCLUDED.updated_at`},
		{source: "professional_projects", target: "professional.projects", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='professional_projects')
INSERT INTO professional.projects (id,legacy_id,owner_id,startup_id,legacy_projectable_type,legacy_projectable_id,slug,title,summary,description,cover_path,demo_url,repository_url,visibility,status,looking_for_collaborators,created_at,updated_at,deleted_at)
SELECT (payload->>'public_id')::uuid,(payload->>'id')::bigint,account.id,startup.id,NULLIF(payload->>'projectable_type',''),NULLIF(payload->>'projectable_id','')::bigint,payload->>'slug',payload->>'title',NULLIF(payload->>'summary',''),NULLIF(payload->>'description',''),NULLIF(payload->>'cover_image',''),NULLIF(payload->>'demo_url',''),NULLIF(payload->>'repository_url',''),
       COALESCE(NULLIF(payload->>'visibility',''),'public'),COALESCE(NULLIF(payload->>'status',''),'draft'),COALESCE((payload->>'looking_for_collaborators')::integer,0)<>0,
       COALESCE(NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),COALESCE(NULLIF(payload->>'updated_at','')::timestamptz,NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),NULLIF(payload->>'deleted_at','')::timestamptz
FROM source JOIN identity.accounts account ON account.legacy_id=(payload->>'owner_id')::bigint
LEFT JOIN professional.startups startup ON payload->>'projectable_type'=E'App\\Models\\Startup' AND startup.legacy_id=NULLIF(payload->>'projectable_id','')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET owner_id=EXCLUDED.owner_id,startup_id=EXCLUDED.startup_id,legacy_projectable_type=EXCLUDED.legacy_projectable_type,legacy_projectable_id=EXCLUDED.legacy_projectable_id,slug=EXCLUDED.slug,title=EXCLUDED.title,summary=EXCLUDED.summary,description=EXCLUDED.description,cover_path=EXCLUDED.cover_path,demo_url=EXCLUDED.demo_url,repository_url=EXCLUDED.repository_url,visibility=EXCLUDED.visibility,status=EXCLUDED.status,looking_for_collaborators=EXCLUDED.looking_for_collaborators,updated_at=EXCLUDED.updated_at,deleted_at=EXCLUDED.deleted_at`},
		{source: "skillables", target: "professional.project_skills", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='skillables' AND payload->>'skillable_type'=E'App\\Models\\ProfessionalProject')
INSERT INTO professional.project_skills (project_id,skill_id,importance,target_level,weight)
SELECT project.id,skill.id,COALESCE(NULLIF(payload->>'importance',''),'related'),COALESCE((payload->>'target_level')::smallint,1),COALESCE((payload->>'weight')::smallint,1)
FROM source JOIN professional.projects project ON project.legacy_id=(payload->>'skillable_id')::bigint JOIN professional.skills skill ON skill.legacy_id=(payload->>'skill_id')::bigint
ON CONFLICT (project_id,skill_id) DO UPDATE SET importance=EXCLUDED.importance,target_level=EXCLUDED.target_level,weight=EXCLUDED.weight`},
		{source: "job_categories", target: "professional.job_categories", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='job_categories')
INSERT INTO professional.job_categories (id,legacy_id,icon_path,display_order,active)
SELECT md5('professional-job-category:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,NULLIF(payload->>'icon',''),COALESCE((payload->>'order')::integer,0),COALESCE((payload->>'enable')::integer,0)<>0
FROM source
ON CONFLICT (legacy_id) DO UPDATE SET icon_path=EXCLUDED.icon_path,display_order=EXCLUDED.display_order,active=EXCLUDED.active`},
		{source: "job_categories", target: "professional.job_categories", query: `
WITH source AS (SELECT (payload->>'id')::bigint id,NULLIF(payload->>'parent_id','')::bigint parent_id FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='job_categories')
UPDATE professional.job_categories child SET parent_id=parent.id
FROM source LEFT JOIN professional.job_categories parent ON parent.legacy_id=source.parent_id
WHERE child.legacy_id=source.id AND child.parent_id IS DISTINCT FROM parent.id`},
		{source: "job_category_translations", target: "professional.job_category_translations", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='job_category_translations')
INSERT INTO professional.job_category_translations (id,legacy_id,category_id,locale,title,subtitle)
SELECT md5('professional-job-category-translation:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,category.id,payload->>'locale',payload->>'title',NULLIF(payload->>'subtitle','')
FROM source JOIN professional.job_categories category ON category.legacy_id=(payload->>'job_category_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET category_id=EXCLUDED.category_id,locale=EXCLUDED.locale,title=EXCLUDED.title,subtitle=EXCLUDED.subtitle`},
		{source: "job_employment_types", target: "professional.job_employment_types", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='job_employment_types')
INSERT INTO professional.job_employment_types (id,legacy_id,icon_path,active)
SELECT md5('professional-job-employment-type:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,NULLIF(payload->>'icon',''),COALESCE((payload->>'enable')::integer,0)<>0 FROM source
ON CONFLICT (legacy_id) DO UPDATE SET icon_path=EXCLUDED.icon_path,active=EXCLUDED.active`},
		{source: "job_employment_type_translations", target: "professional.job_employment_type_translations", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='job_employment_type_translations')
INSERT INTO professional.job_employment_type_translations (id,legacy_id,employment_type_id,locale,title)
SELECT md5('professional-job-employment-type-translation:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,employment.id,payload->>'locale',payload->>'title'
FROM source JOIN professional.job_employment_types employment ON employment.legacy_id=(payload->>'job_employment_type_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET employment_type_id=EXCLUDED.employment_type_id,locale=EXCLUDED.locale,title=EXCLUDED.title`},
		{source: "job_experience_levels", target: "professional.job_experience_levels", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='job_experience_levels')
INSERT INTO professional.job_experience_levels (id,legacy_id,icon_path,active)
SELECT md5('professional-job-experience-level:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,NULLIF(payload->>'icon',''),COALESCE((payload->>'enable')::integer,0)<>0 FROM source
ON CONFLICT (legacy_id) DO UPDATE SET icon_path=EXCLUDED.icon_path,active=EXCLUDED.active`},
		{source: "job_experience_level_translations", target: "professional.job_experience_level_translations", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='job_experience_level_translations')
INSERT INTO professional.job_experience_level_translations (id,legacy_id,experience_level_id,locale,title)
SELECT md5('professional-job-experience-level-translation:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,experience.id,payload->>'locale',payload->>'title'
FROM source JOIN professional.job_experience_levels experience ON experience.legacy_id=(payload->>'job_experience_level_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET experience_level_id=EXCLUDED.experience_level_id,locale=EXCLUDED.locale,title=EXCLUDED.title`},
		{source: "jobs", target: "professional.jobs", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='jobs')
INSERT INTO professional.jobs (id,legacy_id,creator_id,startup_id,category_id,employment_type_id,experience_level_id,slug,thumbnail_path,cover_path,icon_path,video_source,video_path,company_size,hiring_count,hiring_end_at,is_private,work_arrangement,payment_type,fixed_salary_minor,min_salary_minor,max_salary_minor,currency,payment_period,status,created_at,updated_at)
SELECT md5('professional-job:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,account.id,startup.id,category.id,employment.id,experience.id,payload->>'slug',NULLIF(payload->>'thumbnail',''),NULLIF(payload->>'cover_image',''),NULLIF(payload->>'icon',''),NULLIF(payload->>'video_demo_source',''),NULLIF(payload->>'video_demo',''),
       NULLIF(payload->>'company_size','')::integer,NULLIF(payload->>'hiring_count','')::integer,to_timestamp(NULLIF(payload->>'hiring_end_date','')::double precision),COALESCE((payload->>'private')::integer,0)<>0,
       COALESCE(NULLIF(payload->>'work_arrangement',''),'on_site'),COALESCE(NULLIF(payload->>'payment_type',''),'negotiable'),
       CASE WHEN NULLIF(payload->>'fixed_salary','') IS NULL THEN NULL ELSE round((payload->>'fixed_salary')::numeric*100)::bigint END,
       CASE WHEN NULLIF(payload->>'min_salary','') IS NULL THEN NULL ELSE round((payload->>'min_salary')::numeric*100)::bigint END,
       CASE WHEN NULLIF(payload->>'max_salary','') IS NULL THEN NULL ELSE round((payload->>'max_salary')::numeric*100)::bigint END,
       upper(NULLIF(payload->>'currency','')),COALESCE(NULLIF(payload->>'payment_period',''),'month'),
       CASE COALESCE(NULLIF(payload->>'status',''),'draft') WHEN 'publish' THEN 'published' WHEN 'unpublish' THEN 'unpublished' WHEN 'canceled' THEN 'cancelled' ELSE COALESCE(NULLIF(payload->>'status',''),'draft') END,
       COALESCE(to_timestamp(NULLIF(payload->>'created_at','')::double precision),CURRENT_TIMESTAMP),COALESCE(to_timestamp(NULLIF(payload->>'updated_at','')::double precision),to_timestamp(NULLIF(payload->>'created_at','')::double precision),CURRENT_TIMESTAMP)
FROM source JOIN identity.accounts account ON account.legacy_id=(payload->>'creator_id')::bigint
LEFT JOIN professional.startups startup ON startup.legacy_id=NULLIF(payload->>'startup_id','')::bigint
LEFT JOIN professional.job_categories category ON category.legacy_id=NULLIF(payload->>'category_id','')::bigint
LEFT JOIN professional.job_employment_types employment ON employment.legacy_id=NULLIF(payload->>'employment_type_id','')::bigint
LEFT JOIN professional.job_experience_levels experience ON experience.legacy_id=NULLIF(payload->>'experience_level_id','')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET creator_id=EXCLUDED.creator_id,startup_id=EXCLUDED.startup_id,category_id=EXCLUDED.category_id,employment_type_id=EXCLUDED.employment_type_id,experience_level_id=EXCLUDED.experience_level_id,slug=EXCLUDED.slug,thumbnail_path=EXCLUDED.thumbnail_path,cover_path=EXCLUDED.cover_path,icon_path=EXCLUDED.icon_path,video_source=EXCLUDED.video_source,video_path=EXCLUDED.video_path,company_size=EXCLUDED.company_size,hiring_count=EXCLUDED.hiring_count,hiring_end_at=EXCLUDED.hiring_end_at,is_private=EXCLUDED.is_private,work_arrangement=EXCLUDED.work_arrangement,payment_type=EXCLUDED.payment_type,fixed_salary_minor=EXCLUDED.fixed_salary_minor,min_salary_minor=EXCLUDED.min_salary_minor,max_salary_minor=EXCLUDED.max_salary_minor,currency=EXCLUDED.currency,payment_period=EXCLUDED.payment_period,status=EXCLUDED.status,updated_at=EXCLUDED.updated_at`},
		{source: "job_translations", target: "professional.job_translations", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='job_translations')
INSERT INTO professional.job_translations (id,legacy_id,job_id,locale,title,summary,description,important_notes,seo_description)
SELECT md5('professional-job-translation:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,job.id,payload->>'locale',payload->>'title',NULLIF(payload->>'summary',''),NULLIF(payload->>'description',''),NULLIF(payload->>'important_notes',''),NULLIF(payload->>'seo_description','')
FROM source JOIN professional.jobs job ON job.legacy_id=(payload->>'job_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET job_id=EXCLUDED.job_id,locale=EXCLUDED.locale,title=EXCLUDED.title,summary=EXCLUDED.summary,description=EXCLUDED.description,important_notes=EXCLUDED.important_notes,seo_description=EXCLUDED.seo_description`},
		{source: "skillables", target: "professional.job_skills", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='skillables' AND payload->>'skillable_type'=E'App\\Models\\Job')
INSERT INTO professional.job_skills (job_id,skill_id,importance,target_level,weight)
SELECT job.id,skill.id,COALESCE(NULLIF(payload->>'importance',''),'related'),COALESCE((payload->>'target_level')::smallint,1),COALESCE((payload->>'weight')::smallint,1)
FROM source JOIN professional.jobs job ON job.legacy_id=(payload->>'skillable_id')::bigint JOIN professional.skills skill ON skill.legacy_id=(payload->>'skill_id')::bigint
ON CONFLICT (job_id,skill_id) DO UPDATE SET importance=EXCLUDED.importance,target_level=EXCLUDED.target_level,weight=EXCLUDED.weight`},
		{source: "job_requests", target: "professional.job_applications", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='job_requests')
INSERT INTO professional.job_applications (id,legacy_id,job_id,applicant_id,resume_legacy_id,cover_letter,status,private_notes,submitted_at,created_at,updated_at)
SELECT md5('professional-job-application:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,job.id,applicant.id,
       NULLIF(payload->>'user_resume_id','')::bigint,NULLIF(payload->>'description',''),
       CASE COALESCE(NULLIF(payload->>'pipeline_status',''),'')
           WHEN 'received' THEN 'received' WHEN 'shortlisted' THEN 'shortlisted' WHEN 'interview' THEN 'interview'
           WHEN 'offer' THEN 'offer' WHEN 'accepted' THEN 'accepted' WHEN 'rejected' THEN 'rejected' WHEN 'withdrawn' THEN 'withdrawn'
           ELSE CASE COALESCE(NULLIF(payload->>'status',''),'pending') WHEN 'approved' THEN 'shortlisted' WHEN 'rejected' THEN 'rejected' ELSE 'received' END
       END,
       NULLIF(payload->>'private_notes',''),COALESCE(to_timestamp(NULLIF(payload->>'created_at','')::double precision),CURRENT_TIMESTAMP),
       COALESCE(to_timestamp(NULLIF(payload->>'created_at','')::double precision),CURRENT_TIMESTAMP),
       COALESCE(NULLIF(payload->>'updated_at','')::timestamptz,to_timestamp(NULLIF(payload->>'created_at','')::double precision),CURRENT_TIMESTAMP)
FROM source JOIN professional.jobs job ON job.legacy_id=(payload->>'job_id')::bigint
JOIN identity.accounts applicant ON applicant.legacy_id=(payload->>'user_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET job_id=EXCLUDED.job_id,applicant_id=EXCLUDED.applicant_id,resume_legacy_id=EXCLUDED.resume_legacy_id,cover_letter=EXCLUDED.cover_letter,status=EXCLUDED.status,private_notes=EXCLUDED.private_notes,submitted_at=EXCLUDED.submitted_at,updated_at=EXCLUDED.updated_at`},
		{source: "job_pipeline_events", target: "professional.job_application_events", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='job_pipeline_events')
INSERT INTO professional.job_application_events (id,legacy_id,application_id,actor_id,from_status,to_status,note,created_at)
SELECT md5('professional-job-application-event:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,application.id,actor.id,
       NULLIF(payload->>'from_status',''),payload->>'to_status',NULLIF(payload->>'note',''),COALESCE(NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP)
FROM source JOIN professional.job_applications application ON application.legacy_id=(payload->>'job_request_id')::bigint
LEFT JOIN identity.accounts actor ON actor.legacy_id=NULLIF(payload->>'actor_id','')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET application_id=EXCLUDED.application_id,actor_id=EXCLUDED.actor_id,from_status=EXCLUDED.from_status,to_status=EXCLUDED.to_status,note=EXCLUDED.note,created_at=EXCLUDED.created_at`},
		{source: "job_interviews", target: "professional.job_interviews", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='job_interviews')
INSERT INTO professional.job_interviews (id,legacy_id,application_id,created_by,scheduled_at,duration_minutes,mode,location,meeting_url,candidate_note,private_note,status,notes,created_at,updated_at)
SELECT (payload->>'public_id')::uuid,(payload->>'id')::bigint,application.id,creator.id,(payload->>'scheduled_at')::timestamptz,
       NULLIF(payload->>'duration','')::integer,COALESCE(NULLIF(payload->>'mode',''),'video'),
       CASE WHEN payload->>'mode'='video' THEN NULL ELSE NULLIF(payload->>'location_or_link','') END,
       CASE WHEN payload->>'mode'='video' THEN NULLIF(payload->>'location_or_link','') ELSE NULL END,
       NULLIF(payload->>'candidate_note',''),NULLIF(payload->>'private_note',''),
       CASE COALESCE(NULLIF(payload->>'status',''),'scheduled') WHEN 'canceled' THEN 'cancelled' ELSE COALESCE(NULLIF(payload->>'status',''),'scheduled') END,
       NULLIF(payload->>'candidate_note',''),COALESCE(NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),
       COALESCE(NULLIF(payload->>'updated_at','')::timestamptz,NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP)
FROM source JOIN professional.job_applications application ON application.legacy_id=(payload->>'job_request_id')::bigint
LEFT JOIN identity.accounts creator ON creator.legacy_id=NULLIF(payload->>'created_by','')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET application_id=EXCLUDED.application_id,created_by=EXCLUDED.created_by,scheduled_at=EXCLUDED.scheduled_at,duration_minutes=EXCLUDED.duration_minutes,mode=EXCLUDED.mode,location=EXCLUDED.location,meeting_url=EXCLUDED.meeting_url,candidate_note=EXCLUDED.candidate_note,private_note=EXCLUDED.private_note,status=EXCLUDED.status,notes=EXCLUDED.notes,updated_at=EXCLUDED.updated_at`},
		{source: "professional_connections", target: "professional.connections", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='professional_connections')
INSERT INTO professional.connections (id,legacy_id,source_kind,source_legacy_id,requester_id,addressee_id,status,created_at,updated_at)
SELECT md5('professional-connection:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,'professional_connection',(payload->>'id')::bigint,
       requester.id,addressee.id,COALESCE(NULLIF(payload->>'status',''),'pending'),
       COALESCE(NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),
       COALESCE(NULLIF(payload->>'updated_at','')::timestamptz,NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP)
FROM source JOIN identity.accounts requester ON requester.legacy_id=(payload->>'requester_id')::bigint
JOIN identity.accounts addressee ON addressee.legacy_id=(payload->>'addressee_id')::bigint
ON CONFLICT (source_kind,source_legacy_id) DO UPDATE SET requester_id=EXCLUDED.requester_id,addressee_id=EXCLUDED.addressee_id,status=EXCLUDED.status,updated_at=EXCLUDED.updated_at`},
		{source: "follows", target: "professional.connections", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='follows')
INSERT INTO professional.connections (id,source_kind,source_legacy_id,requester_id,addressee_id,status,created_at,updated_at)
SELECT md5('legacy-follow:'||(payload->>'id'))::uuid,'legacy_follow',(payload->>'id')::bigint,
       requester.id,addressee.id,
       CASE COALESCE(NULLIF(payload->>'status',''),'pending') WHEN 'accept' THEN 'accepted' WHEN 'accepted' THEN 'accepted' WHEN 'reject' THEN 'declined' WHEN 'rejected' THEN 'declined' ELSE 'pending' END,
       CURRENT_TIMESTAMP,CURRENT_TIMESTAMP
FROM source JOIN identity.accounts requester ON requester.legacy_id=(payload->>'follower')::bigint
JOIN identity.accounts addressee ON addressee.legacy_id=(payload->>'user_id')::bigint
ON CONFLICT (source_kind,source_legacy_id) DO UPDATE SET requester_id=EXCLUDED.requester_id,addressee_id=EXCLUDED.addressee_id,status=EXCLUDED.status,updated_at=EXCLUDED.updated_at`},
		{source: "professional_blocks", target: "professional.blocks", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='professional_blocks')
INSERT INTO professional.blocks (id,legacy_id,blocker_id,blocked_id,reason,created_at,updated_at)
SELECT md5('professional-block:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,blocker.id,blocked.id,NULLIF(payload->>'reason',''),
       COALESCE(NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),
       COALESCE(NULLIF(payload->>'updated_at','')::timestamptz,NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP)
FROM source JOIN identity.accounts blocker ON blocker.legacy_id=(payload->>'blocker_id')::bigint
JOIN identity.accounts blocked ON blocked.legacy_id=(payload->>'blocked_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET blocker_id=EXCLUDED.blocker_id,blocked_id=EXCLUDED.blocked_id,reason=EXCLUDED.reason,updated_at=EXCLUDED.updated_at`},
		{source: "professional_conversations", target: "professional.conversations", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='professional_conversations')
INSERT INTO professional.conversations (id,legacy_id,type,context_type,context_legacy_id,title,created_by,created_at,updated_at,deleted_at)
SELECT (payload->>'public_id')::uuid,(payload->>'id')::bigint,COALESCE(NULLIF(payload->>'type',''),'direct'),NULLIF(payload->>'context_type',''),NULLIF(payload->>'context_id','')::bigint,
       NULLIF(payload->>'title',''),creator.id,COALESCE(NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),
       COALESCE(NULLIF(payload->>'updated_at','')::timestamptz,NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),NULLIF(payload->>'deleted_at','')::timestamptz
FROM source JOIN identity.accounts creator ON creator.legacy_id=(payload->>'created_by')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET type=EXCLUDED.type,context_type=EXCLUDED.context_type,context_legacy_id=EXCLUDED.context_legacy_id,title=EXCLUDED.title,created_by=EXCLUDED.created_by,updated_at=EXCLUDED.updated_at,deleted_at=EXCLUDED.deleted_at`},
		{source: "professional_conversation_participants", target: "professional.conversation_participants", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='professional_conversation_participants')
INSERT INTO professional.conversation_participants (id,legacy_id,conversation_id,account_id,role,last_read_at,muted_until,archived_at,joined_at)
SELECT md5('professional-conversation-participant:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,conversation.id,account.id,
       COALESCE(NULLIF(payload->>'role',''),'member'),NULLIF(payload->>'last_read_at','')::timestamptz,NULLIF(payload->>'muted_until','')::timestamptz,
       NULLIF(payload->>'archived_at','')::timestamptz,COALESCE(NULLIF(payload->>'joined_at','')::timestamptz,CURRENT_TIMESTAMP)
FROM source JOIN professional.conversations conversation ON conversation.legacy_id=(payload->>'conversation_id')::bigint
JOIN identity.accounts account ON account.legacy_id=(payload->>'user_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET conversation_id=EXCLUDED.conversation_id,account_id=EXCLUDED.account_id,role=EXCLUDED.role,last_read_at=EXCLUDED.last_read_at,muted_until=EXCLUDED.muted_until,archived_at=EXCLUDED.archived_at,joined_at=EXCLUDED.joined_at`},
		{source: "professional_messages", target: "professional.messages", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='professional_messages')
INSERT INTO professional.messages (id,legacy_id,conversation_id,sender_id,type,body,metadata,created_at,updated_at,deleted_at)
SELECT (payload->>'public_id')::uuid,(payload->>'id')::bigint,conversation.id,sender.id,COALESCE(NULLIF(payload->>'type',''),'text'),COALESCE(payload->>'body',''),
       CASE WHEN jsonb_typeof(payload->'metadata')='object' THEN payload->'metadata' ELSE '{}'::jsonb END,
       COALESCE(NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),
       COALESCE(NULLIF(payload->>'updated_at','')::timestamptz,NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),NULLIF(payload->>'deleted_at','')::timestamptz
FROM source JOIN professional.conversations conversation ON conversation.legacy_id=(payload->>'conversation_id')::bigint
LEFT JOIN identity.accounts sender ON sender.legacy_id=NULLIF(payload->>'sender_id','')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET conversation_id=EXCLUDED.conversation_id,sender_id=EXCLUDED.sender_id,type=EXCLUDED.type,body=EXCLUDED.body,metadata=EXCLUDED.metadata,updated_at=EXCLUDED.updated_at,deleted_at=EXCLUDED.deleted_at`},
		{source: "professional_messages", target: "professional.messages", query: `
WITH source AS (SELECT (payload->>'id')::bigint id,NULLIF(payload->>'reply_to_id','')::bigint reply_to_id FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='professional_messages')
UPDATE professional.messages message SET reply_to_id=reply.id
FROM source LEFT JOIN professional.messages reply ON reply.legacy_id=source.reply_to_id
WHERE message.legacy_id=source.id AND message.reply_to_id IS DISTINCT FROM reply.id`},
		{source: "freelance_missions", target: "professional.freelance_missions", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='freelance_missions')
INSERT INTO professional.freelance_missions (id,legacy_id,client_id,slug,title,description,budget_min_minor,budget_max_minor,currency,budget_type,deadline,visibility,status,created_at,updated_at,deleted_at)
SELECT (payload->>'public_id')::uuid,(payload->>'id')::bigint,client.id,payload->>'slug',payload->>'title',payload->>'description',
       NULLIF(payload->>'budget_min_minor','')::bigint,NULLIF(payload->>'budget_max_minor','')::bigint,
       upper(COALESCE(NULLIF(payload->>'currency',''),'USD')),COALESCE(NULLIF(payload->>'budget_type',''),'fixed'),
       NULLIF(payload->>'deadline','')::date,COALESCE(NULLIF(payload->>'visibility',''),'public'),COALESCE(NULLIF(payload->>'status',''),'draft'),
       COALESCE(NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),
       COALESCE(NULLIF(payload->>'updated_at','')::timestamptz,NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),NULLIF(payload->>'deleted_at','')::timestamptz
FROM source JOIN identity.accounts client ON client.legacy_id=(payload->>'client_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET client_id=EXCLUDED.client_id,slug=EXCLUDED.slug,title=EXCLUDED.title,description=EXCLUDED.description,
budget_min_minor=EXCLUDED.budget_min_minor,budget_max_minor=EXCLUDED.budget_max_minor,currency=EXCLUDED.currency,budget_type=EXCLUDED.budget_type,
deadline=EXCLUDED.deadline,visibility=EXCLUDED.visibility,status=EXCLUDED.status,updated_at=EXCLUDED.updated_at,deleted_at=EXCLUDED.deleted_at`},
		{source: "freelance_services", target: "professional.freelance_services", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='freelance_services')
INSERT INTO professional.freelance_services (id,legacy_id,freelancer_id,slug,title,description,cover_path,status,created_at,updated_at,deleted_at)
SELECT (payload->>'public_id')::uuid,(payload->>'id')::bigint,freelancer.id,payload->>'slug',payload->>'title',payload->>'description',
       NULLIF(payload->>'cover_image',''),COALESCE(NULLIF(payload->>'status',''),'draft'),
       COALESCE(NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),
       COALESCE(NULLIF(payload->>'updated_at','')::timestamptz,NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),NULLIF(payload->>'deleted_at','')::timestamptz
FROM source JOIN identity.accounts freelancer ON freelancer.legacy_id=(payload->>'freelancer_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET freelancer_id=EXCLUDED.freelancer_id,slug=EXCLUDED.slug,title=EXCLUDED.title,description=EXCLUDED.description,
cover_path=EXCLUDED.cover_path,status=EXCLUDED.status,updated_at=EXCLUDED.updated_at,deleted_at=EXCLUDED.deleted_at`},
		{source: "freelance_service_packages", target: "professional.freelance_service_packages", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='freelance_service_packages')
INSERT INTO professional.freelance_service_packages (id,legacy_id,service_id,tier,title,description,price_minor,currency,delivery_days,revisions,deliverables,created_at,updated_at)
SELECT md5('freelance-service-package:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,service.id,payload->>'tier',payload->>'title',
       NULLIF(payload->>'description',''),(payload->>'price_minor')::bigint,upper(COALESCE(NULLIF(payload->>'currency',''),'USD')),
       (payload->>'delivery_days')::integer,COALESCE((payload->>'revisions')::integer,0),
       CASE WHEN jsonb_typeof(payload->'deliverables')='array' THEN payload->'deliverables'
            WHEN NULLIF(payload->>'deliverables','') IS NOT NULL THEN (payload->>'deliverables')::jsonb ELSE '[]'::jsonb END,
       COALESCE(NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),
       COALESCE(NULLIF(payload->>'updated_at','')::timestamptz,NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP)
FROM source JOIN professional.freelance_services service ON service.legacy_id=(payload->>'service_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET service_id=EXCLUDED.service_id,tier=EXCLUDED.tier,title=EXCLUDED.title,description=EXCLUDED.description,
price_minor=EXCLUDED.price_minor,currency=EXCLUDED.currency,delivery_days=EXCLUDED.delivery_days,revisions=EXCLUDED.revisions,
deliverables=EXCLUDED.deliverables,updated_at=EXCLUDED.updated_at`},
		{source: "freelance_proposals", target: "professional.freelance_proposals", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='freelance_proposals')
INSERT INTO professional.freelance_proposals (id,legacy_id,mission_id,freelancer_id,amount_minor,currency,delivery_days,cover_letter,status,created_at,updated_at)
SELECT (payload->>'public_id')::uuid,(payload->>'id')::bigint,mission.id,freelancer.id,(payload->>'amount_minor')::bigint,
       upper(payload->>'currency'),(payload->>'delivery_days')::integer,payload->>'cover_letter',COALESCE(NULLIF(payload->>'status',''),'submitted'),
       COALESCE(NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),
       COALESCE(NULLIF(payload->>'updated_at','')::timestamptz,NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP)
FROM source JOIN professional.freelance_missions mission ON mission.legacy_id=(payload->>'mission_id')::bigint
JOIN identity.accounts freelancer ON freelancer.legacy_id=(payload->>'freelancer_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET mission_id=EXCLUDED.mission_id,freelancer_id=EXCLUDED.freelancer_id,amount_minor=EXCLUDED.amount_minor,
currency=EXCLUDED.currency,delivery_days=EXCLUDED.delivery_days,cover_letter=EXCLUDED.cover_letter,status=EXCLUDED.status,updated_at=EXCLUDED.updated_at`},
		{source: "freelance_contracts", target: "professional.freelance_contracts", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='freelance_contracts')
INSERT INTO professional.freelance_contracts (id,legacy_id,client_id,freelancer_id,mission_id,service_id,version,terms,total_minor,commission_minor,currency,status,client_accepted_at,freelancer_accepted_at,created_at,updated_at,deleted_at)
SELECT (payload->>'public_id')::uuid,(payload->>'id')::bigint,client.id,freelancer.id,mission.id,service.id,
       COALESCE((payload->>'version')::integer,1),payload->>'terms',(payload->>'total_minor')::bigint,COALESCE((payload->>'commission_minor')::bigint,0),
       upper(payload->>'currency'),COALESCE(NULLIF(payload->>'status',''),'draft'),NULLIF(payload->>'client_accepted_at','')::timestamptz,
       NULLIF(payload->>'freelancer_accepted_at','')::timestamptz,COALESCE(NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),
       COALESCE(NULLIF(payload->>'updated_at','')::timestamptz,NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),NULLIF(payload->>'deleted_at','')::timestamptz
FROM source JOIN identity.accounts client ON client.legacy_id=(payload->>'client_id')::bigint
JOIN identity.accounts freelancer ON freelancer.legacy_id=(payload->>'freelancer_id')::bigint
LEFT JOIN professional.freelance_missions mission ON mission.legacy_id=NULLIF(payload->>'mission_id','')::bigint
LEFT JOIN professional.freelance_services service ON service.legacy_id=NULLIF(payload->>'service_id','')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET client_id=EXCLUDED.client_id,freelancer_id=EXCLUDED.freelancer_id,mission_id=EXCLUDED.mission_id,
service_id=EXCLUDED.service_id,version=EXCLUDED.version,terms=EXCLUDED.terms,total_minor=EXCLUDED.total_minor,commission_minor=EXCLUDED.commission_minor,
currency=EXCLUDED.currency,status=EXCLUDED.status,client_accepted_at=EXCLUDED.client_accepted_at,freelancer_accepted_at=EXCLUDED.freelancer_accepted_at,
updated_at=EXCLUDED.updated_at,deleted_at=EXCLUDED.deleted_at`},
		{source: "freelance_milestones", target: "professional.freelance_milestones", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='freelance_milestones')
INSERT INTO professional.freelance_milestones (id,legacy_id,contract_id,title,description,amount_minor,due_date,status,submitted_at,approved_at,created_at,updated_at)
SELECT COALESCE(NULLIF(payload->>'public_id','')::uuid,md5('freelance-milestone:'||(payload->>'id'))::uuid),(payload->>'id')::bigint,
       contract.id,payload->>'title',NULLIF(payload->>'description',''),(payload->>'amount_minor')::bigint,NULLIF(payload->>'due_date','')::date,
       COALESCE(NULLIF(payload->>'status',''),'pending'),NULLIF(payload->>'submitted_at','')::timestamptz,NULLIF(payload->>'approved_at','')::timestamptz,
       COALESCE(NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),
       COALESCE(NULLIF(payload->>'updated_at','')::timestamptz,NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP)
FROM source JOIN professional.freelance_contracts contract ON contract.legacy_id=(payload->>'contract_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET contract_id=EXCLUDED.contract_id,title=EXCLUDED.title,description=EXCLUDED.description,
amount_minor=EXCLUDED.amount_minor,due_date=EXCLUDED.due_date,status=EXCLUDED.status,submitted_at=EXCLUDED.submitted_at,
approved_at=EXCLUDED.approved_at,updated_at=EXCLUDED.updated_at`},
		{source: "marketplace_payment_ledger", target: "professional.marketplace_payment_ledger", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='marketplace_payment_ledger')
INSERT INTO professional.marketplace_payment_ledger (id,legacy_id,contract_id,milestone_id,provider,provider_reference,idempotency_key,operation,amount_minor,currency,status,metadata,created_at,updated_at)
SELECT (payload->>'public_id')::uuid,(payload->>'id')::bigint,contract.id,milestone.id,NULLIF(payload->>'provider',''),NULLIF(payload->>'provider_reference',''),
       payload->>'idempotency_key',payload->>'operation',(payload->>'amount_minor')::bigint,upper(payload->>'currency'),COALESCE(NULLIF(payload->>'status',''),'pending'),
       CASE WHEN jsonb_typeof(payload->'metadata')='object' THEN payload->'metadata' ELSE '{}'::jsonb END,
       COALESCE(NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),
       COALESCE(NULLIF(payload->>'updated_at','')::timestamptz,NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP)
FROM source JOIN professional.freelance_contracts contract ON contract.legacy_id=(payload->>'contract_id')::bigint
LEFT JOIN professional.freelance_milestones milestone ON milestone.legacy_id=NULLIF(payload->>'milestone_id','')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET contract_id=EXCLUDED.contract_id,milestone_id=EXCLUDED.milestone_id,provider=EXCLUDED.provider,
provider_reference=EXCLUDED.provider_reference,idempotency_key=EXCLUDED.idempotency_key,operation=EXCLUDED.operation,amount_minor=EXCLUDED.amount_minor,
currency=EXCLUDED.currency,status=EXCLUDED.status,metadata=EXCLUDED.metadata,updated_at=EXCLUDED.updated_at`},
		{source: "freelance_disputes", target: "professional.freelance_disputes", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='freelance_disputes')
INSERT INTO professional.freelance_disputes (id,legacy_id,contract_id,milestone_id,opened_by,moderator_id,reason,resolution,status,created_at,updated_at)
SELECT (payload->>'public_id')::uuid,(payload->>'id')::bigint,contract.id,milestone.id,opener.id,moderator.id,payload->>'reason',
       NULLIF(payload->>'resolution',''),COALESCE(NULLIF(payload->>'status',''),'open'),
       COALESCE(NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),
       COALESCE(NULLIF(payload->>'updated_at','')::timestamptz,NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP)
FROM source JOIN professional.freelance_contracts contract ON contract.legacy_id=(payload->>'contract_id')::bigint
JOIN identity.accounts opener ON opener.legacy_id=(payload->>'opened_by')::bigint
LEFT JOIN professional.freelance_milestones milestone ON milestone.legacy_id=NULLIF(payload->>'milestone_id','')::bigint
LEFT JOIN identity.accounts moderator ON moderator.legacy_id=NULLIF(payload->>'moderator_id','')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET contract_id=EXCLUDED.contract_id,milestone_id=EXCLUDED.milestone_id,opened_by=EXCLUDED.opened_by,
moderator_id=EXCLUDED.moderator_id,reason=EXCLUDED.reason,resolution=EXCLUDED.resolution,status=EXCLUDED.status,updated_at=EXCLUDED.updated_at`},
		{source: "professional_posts", target: "professional.posts", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='professional_posts')
INSERT INTO professional.posts (
    id,legacy_id,author_id,publisher_kind,publisher_id,body,post_type,visibility,metadata,status,language,lifecycle_status,
    comments_enabled,media_status,published_at,scheduled_at,edited_at,last_activity_at,reactions_count,comments_count,views_count,
    shares_count,created_at,updated_at,deleted_at
)
SELECT (payload->>'public_id')::uuid,(payload->>'id')::bigint,author.id,
       CASE payload->>'publisher_type' WHEN E'App\\Models\\Startup' THEN 'startup' WHEN E'App\\Models\\ProfessionalProject' THEN 'project' ELSE NULL END,
       COALESCE(startup.id,project.id),NULLIF(payload->>'body',''),COALESCE(NULLIF(payload->>'post_type',''),'post'),
       COALESCE(NULLIF(payload->>'visibility',''),'public'),
       CASE WHEN jsonb_typeof(payload->'metadata')='object' THEN payload->'metadata' ELSE '{}'::jsonb END,
       COALESCE(NULLIF(payload->>'status',''),'published'),COALESCE(NULLIF(payload->>'language',''),'fr'),
       COALESCE(NULLIF(payload->>'lifecycle_status',''),'published'),COALESCE((payload->>'comments_enabled')::integer,1)<>0,
       COALESCE(NULLIF(payload->>'media_status',''),'none'),NULLIF(payload->>'published_at','')::timestamptz,
       NULLIF(payload->>'scheduled_at','')::timestamptz,NULLIF(payload->>'edited_at','')::timestamptz,
       NULLIF(payload->>'last_activity_at','')::timestamptz,COALESCE((payload->>'reactions_count')::bigint,0),
       COALESCE((payload->>'comments_count')::bigint,0),COALESCE((payload->>'views_count')::bigint,0),
       COALESCE((payload->>'shares_count')::bigint,0),COALESCE(NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),
       COALESCE(NULLIF(payload->>'updated_at','')::timestamptz,NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),
       NULLIF(payload->>'deleted_at','')::timestamptz
FROM source
JOIN identity.accounts author ON author.legacy_id=(payload->>'author_id')::bigint
LEFT JOIN professional.startups startup ON payload->>'publisher_type'=E'App\\Models\\Startup' AND startup.legacy_id=NULLIF(payload->>'publisher_id','')::bigint
LEFT JOIN professional.projects project ON payload->>'publisher_type'=E'App\\Models\\ProfessionalProject' AND project.legacy_id=NULLIF(payload->>'publisher_id','')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET author_id=EXCLUDED.author_id,publisher_kind=EXCLUDED.publisher_kind,publisher_id=EXCLUDED.publisher_id,
body=EXCLUDED.body,post_type=EXCLUDED.post_type,visibility=EXCLUDED.visibility,metadata=EXCLUDED.metadata,status=EXCLUDED.status,
language=EXCLUDED.language,lifecycle_status=EXCLUDED.lifecycle_status,comments_enabled=EXCLUDED.comments_enabled,media_status=EXCLUDED.media_status,
published_at=EXCLUDED.published_at,scheduled_at=EXCLUDED.scheduled_at,edited_at=EXCLUDED.edited_at,last_activity_at=EXCLUDED.last_activity_at,
reactions_count=EXCLUDED.reactions_count,comments_count=EXCLUDED.comments_count,views_count=EXCLUDED.views_count,shares_count=EXCLUDED.shares_count,
updated_at=EXCLUDED.updated_at,deleted_at=EXCLUDED.deleted_at`},
		{source: "professional_posts", target: "professional.posts", query: `
WITH source AS (
    SELECT (payload->>'id')::bigint id,NULLIF(payload->>'repost_of_id','')::bigint repost_of_id
    FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='professional_posts'
)
UPDATE professional.posts post SET repost_of_id=original.id
FROM source LEFT JOIN professional.posts original ON original.legacy_id=source.repost_of_id
WHERE post.legacy_id=source.id AND post.repost_of_id IS DISTINCT FROM original.id`},
		{source: "professional_post_media", target: "professional.post_media", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='professional_post_media')
INSERT INTO professional.post_media (
    id,legacy_id,post_id,type,disk,path,external_url,title,display_order,original_name,mime_type,checksum,size_bytes,duration_seconds,
    width,height,orientation,poster_path,hls_path,variants,alt_text,caption,subtitles_path,status,processing_error,created_at,updated_at
)
SELECT (payload->>'public_id')::uuid,(payload->>'id')::bigint,post.id,payload->>'type',COALESCE(NULLIF(payload->>'disk',''),'social'),
       NULLIF(payload->>'path',''),CASE WHEN NULLIF(payload->>'path','') IS NULL THEN NULLIF(payload->>'url','') ELSE NULL END,
       NULLIF(payload->>'title',''),COALESCE((payload->>'order')::integer,0),NULLIF(payload->>'original_name',''),NULLIF(payload->>'mime_type',''),
       NULLIF(payload->>'checksum',''),COALESCE((payload->>'size_bytes')::bigint,0),NULLIF(payload->>'duration_seconds','')::integer,
       NULLIF(payload->>'width','')::integer,NULLIF(payload->>'height','')::integer,NULLIF(payload->>'orientation',''),
       NULLIF(payload->>'poster_path',''),NULLIF(payload->>'hls_path',''),
       CASE WHEN jsonb_typeof(payload->'variants')='object' THEN payload->'variants' ELSE '{}'::jsonb END,
       NULLIF(payload->>'alt_text',''),NULLIF(payload->>'caption',''),NULLIF(payload->>'subtitles_path',''),
       COALESCE(NULLIF(payload->>'status',''),'ready'),NULLIF(payload->>'processing_error',''),
       COALESCE(NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),
       COALESCE(NULLIF(payload->>'updated_at','')::timestamptz,NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP)
FROM source JOIN professional.posts post ON post.legacy_id=(payload->>'post_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET post_id=EXCLUDED.post_id,type=EXCLUDED.type,disk=EXCLUDED.disk,path=EXCLUDED.path,
external_url=EXCLUDED.external_url,title=EXCLUDED.title,display_order=EXCLUDED.display_order,original_name=EXCLUDED.original_name,
mime_type=EXCLUDED.mime_type,checksum=EXCLUDED.checksum,size_bytes=EXCLUDED.size_bytes,duration_seconds=EXCLUDED.duration_seconds,
width=EXCLUDED.width,height=EXCLUDED.height,orientation=EXCLUDED.orientation,poster_path=EXCLUDED.poster_path,hls_path=EXCLUDED.hls_path,
variants=EXCLUDED.variants,alt_text=EXCLUDED.alt_text,caption=EXCLUDED.caption,subtitles_path=EXCLUDED.subtitles_path,
status=EXCLUDED.status,processing_error=EXCLUDED.processing_error,updated_at=EXCLUDED.updated_at`},
		{source: "professional_comments", target: "professional.comments", query: `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id=$1::uuid AND table_name='professional_comments' AND payload->>'commentable_type'=E'App\\Models\\ProfessionalPost'
)
INSERT INTO professional.comments (id,legacy_id,post_id,account_id,body,gif_url,status,created_at,updated_at,deleted_at)
SELECT (payload->>'public_id')::uuid,(payload->>'id')::bigint,post.id,account.id,COALESCE(payload->>'body',''),NULLIF(payload->>'gif_url',''),
       COALESCE(NULLIF(payload->>'status',''),'published'),COALESCE(NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),
       COALESCE(NULLIF(payload->>'updated_at','')::timestamptz,NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),NULLIF(payload->>'deleted_at','')::timestamptz
FROM source JOIN professional.posts post ON post.legacy_id=(payload->>'commentable_id')::bigint
JOIN identity.accounts account ON account.legacy_id=(payload->>'user_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET post_id=EXCLUDED.post_id,account_id=EXCLUDED.account_id,body=EXCLUDED.body,gif_url=EXCLUDED.gif_url,
status=EXCLUDED.status,updated_at=EXCLUDED.updated_at,deleted_at=EXCLUDED.deleted_at`},
		{source: "professional_comments", target: "professional.comments", query: `
WITH source AS (
    SELECT (payload->>'id')::bigint id,NULLIF(payload->>'parent_id','')::bigint parent_id
    FROM migration.active_source_rows
    WHERE run_id=$1::uuid AND table_name='professional_comments' AND payload->>'commentable_type'=E'App\\Models\\ProfessionalPost'
)
UPDATE professional.comments comment SET parent_id=parent.id
FROM source LEFT JOIN professional.comments parent ON parent.legacy_id=source.parent_id
WHERE comment.legacy_id=source.id AND comment.parent_id IS DISTINCT FROM parent.id`},
		{source: "professional_reactions", target: "professional.reactions", query: `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id=$1::uuid AND table_name='professional_reactions' AND payload->>'reactable_type'=E'App\\Models\\ProfessionalPost'
)
INSERT INTO professional.reactions (id,legacy_id,account_id,post_id,type,created_at,updated_at)
SELECT md5('professional-reaction:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,account.id,post.id,
       COALESCE(NULLIF(payload->>'type',''),'like'),COALESCE(NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),
       COALESCE(NULLIF(payload->>'updated_at','')::timestamptz,NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP)
FROM source JOIN identity.accounts account ON account.legacy_id=(payload->>'user_id')::bigint
JOIN professional.posts post ON post.legacy_id=(payload->>'reactable_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET account_id=EXCLUDED.account_id,post_id=EXCLUDED.post_id,comment_id=NULL,type=EXCLUDED.type,updated_at=EXCLUDED.updated_at`},
		{source: "professional_reactions", target: "professional.reactions", query: `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id=$1::uuid AND table_name='professional_reactions' AND payload->>'reactable_type'=E'App\\Models\\ProfessionalComment'
)
INSERT INTO professional.reactions (id,legacy_id,account_id,comment_id,type,created_at,updated_at)
SELECT md5('professional-reaction:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,account.id,comment.id,
       COALESCE(NULLIF(payload->>'type',''),'like'),COALESCE(NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),
       COALESCE(NULLIF(payload->>'updated_at','')::timestamptz,NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP)
FROM source JOIN identity.accounts account ON account.legacy_id=(payload->>'user_id')::bigint
JOIN professional.comments comment ON comment.legacy_id=(payload->>'reactable_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET account_id=EXCLUDED.account_id,post_id=NULL,comment_id=EXCLUDED.comment_id,type=EXCLUDED.type,updated_at=EXCLUDED.updated_at`},
		{source: "professional_bookmarks", target: "professional.bookmarks", query: `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id=$1::uuid AND table_name='professional_bookmarks' AND payload->>'bookmarkable_type'=E'App\\Models\\ProfessionalPost'
)
INSERT INTO professional.bookmarks (id,legacy_id,account_id,post_id,created_at)
SELECT md5('professional-bookmark:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,account.id,post.id,
       COALESCE(NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP)
FROM source JOIN identity.accounts account ON account.legacy_id=(payload->>'user_id')::bigint
JOIN professional.posts post ON post.legacy_id=(payload->>'bookmarkable_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET account_id=EXCLUDED.account_id,post_id=EXCLUDED.post_id`},
		{source: "professional_post_shares", target: "professional.post_shares", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='professional_post_shares')
INSERT INTO professional.post_shares (id,legacy_id,post_id,account_id,type,destination,created_at,updated_at)
SELECT md5('professional-post-share:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,post.id,account.id,
       COALESCE(NULLIF(payload->>'type',''),'share'),NULLIF(payload->>'destination',''),
       COALESCE(NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),
       COALESCE(NULLIF(payload->>'updated_at','')::timestamptz,NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP)
FROM source JOIN professional.posts post ON post.legacy_id=(payload->>'post_id')::bigint
JOIN identity.accounts account ON account.legacy_id=(payload->>'user_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET post_id=EXCLUDED.post_id,account_id=EXCLUDED.account_id,type=EXCLUDED.type,destination=EXCLUDED.destination,updated_at=EXCLUDED.updated_at`},
		{source: "professional_stories", target: "professional.stories", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='professional_stories')
INSERT INTO professional.stories (id,legacy_id,author_id,caption,media_type,disk,path,mime_type,size_bytes,visibility,status,views_count,expires_at,created_at,updated_at,deleted_at)
SELECT (payload->>'public_id')::uuid,(payload->>'id')::bigint,account.id,NULLIF(payload->>'caption',''),payload->>'media_type',
       COALESCE(NULLIF(payload->>'disk',''),'social'),payload->>'path',payload->>'mime_type',COALESCE((payload->>'size_bytes')::bigint,0),
       COALESCE(NULLIF(payload->>'visibility',''),'public'),COALESCE(NULLIF(payload->>'status',''),'published'),
       COALESCE((payload->>'views_count')::bigint,0),(payload->>'expires_at')::timestamptz,
       COALESCE(NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),
       COALESCE(NULLIF(payload->>'updated_at','')::timestamptz,NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),NULLIF(payload->>'deleted_at','')::timestamptz
FROM source JOIN identity.accounts account ON account.legacy_id=(payload->>'author_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET author_id=EXCLUDED.author_id,caption=EXCLUDED.caption,media_type=EXCLUDED.media_type,disk=EXCLUDED.disk,
path=EXCLUDED.path,mime_type=EXCLUDED.mime_type,size_bytes=EXCLUDED.size_bytes,visibility=EXCLUDED.visibility,status=EXCLUDED.status,
views_count=EXCLUDED.views_count,expires_at=EXCLUDED.expires_at,updated_at=EXCLUDED.updated_at,deleted_at=EXCLUDED.deleted_at`},
		{source: "impact_goals", target: "professional.impact_goals", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='impact_goals')
INSERT INTO professional.impact_goals (
    id,legacy_id,account_id,goal_type,title,description,target_role,target_country,work_arrangement,preferred_language,strategy,
    weekly_hours,budget_minor,currency,target_date,status,progress,constraints,insights_enabled,achieved_at,created_at,updated_at
)
SELECT (payload->>'public_id')::uuid,(payload->>'id')::bigint,account.id,payload->>'goal_type',payload->>'title',
       NULLIF(payload->>'description',''),NULLIF(payload->>'target_role',''),upper(NULLIF(payload->>'target_country','')),
       COALESCE(NULLIF(payload->>'work_arrangement',''),'any'),COALESCE(NULLIF(payload->>'preferred_language',''),'fr'),
       COALESCE(NULLIF(payload->>'strategy',''),'fastest'),COALESCE((payload->>'weekly_hours')::smallint,5),
       NULLIF(payload->>'budget_minor','')::bigint,upper(COALESCE(NULLIF(payload->>'currency',''),'USD')),
       NULLIF(payload->>'target_date','')::date,COALESCE(NULLIF(payload->>'status',''),'active'),
       COALESCE((payload->>'progress')::smallint,0),
       CASE WHEN jsonb_typeof(payload->'constraints')='object' THEN payload->'constraints'
            WHEN NULLIF(payload->>'constraints','') IS NOT NULL THEN (payload->>'constraints')::jsonb ELSE '{}'::jsonb END,
       COALESCE((payload->>'insights_enabled')::integer,1)<>0,NULLIF(payload->>'achieved_at','')::timestamptz,
       COALESCE(NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),
       COALESCE(NULLIF(payload->>'updated_at','')::timestamptz,NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP)
FROM source JOIN identity.accounts account ON account.legacy_id=(payload->>'user_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET account_id=EXCLUDED.account_id,goal_type=EXCLUDED.goal_type,title=EXCLUDED.title,
description=EXCLUDED.description,target_role=EXCLUDED.target_role,target_country=EXCLUDED.target_country,
work_arrangement=EXCLUDED.work_arrangement,preferred_language=EXCLUDED.preferred_language,strategy=EXCLUDED.strategy,
weekly_hours=EXCLUDED.weekly_hours,budget_minor=EXCLUDED.budget_minor,currency=EXCLUDED.currency,target_date=EXCLUDED.target_date,
status=EXCLUDED.status,progress=EXCLUDED.progress,constraints=EXCLUDED.constraints,insights_enabled=EXCLUDED.insights_enabled,
achieved_at=EXCLUDED.achieved_at,updated_at=EXCLUDED.updated_at`},
		{source: "impact_goal_skills", target: "professional.impact_goal_skills", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='impact_goal_skills')
INSERT INTO professional.impact_goal_skills(id,legacy_id,goal_id,skill_id,importance,target_level,source,created_at,updated_at)
SELECT md5('professional-impact-goal-skill:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,goal.id,skill.id,
       COALESCE(NULLIF(payload->>'importance',''),'required'),COALESCE((payload->>'target_level')::smallint,2),
       COALESCE(NULLIF(payload->>'source',''),'manual'),COALESCE(NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),
       COALESCE(NULLIF(payload->>'updated_at','')::timestamptz,NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP)
FROM source JOIN professional.impact_goals goal ON goal.legacy_id=(payload->>'goal_id')::bigint
JOIN professional.skills skill ON skill.legacy_id=(payload->>'skill_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET goal_id=EXCLUDED.goal_id,skill_id=EXCLUDED.skill_id,importance=EXCLUDED.importance,
target_level=EXCLUDED.target_level,source=EXCLUDED.source,updated_at=EXCLUDED.updated_at`},
		{source: "impact_paths", target: "professional.impact_paths", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='impact_paths')
INSERT INTO professional.impact_paths(id,legacy_id,goal_id,strategy,version,status,summary,estimated_hours,estimated_cost_minor,currency,explanation,generated_at,created_at,updated_at)
SELECT (payload->>'public_id')::uuid,(payload->>'id')::bigint,goal.id,payload->>'strategy',COALESCE((payload->>'version')::integer,1),
       COALESCE(NULLIF(payload->>'status',''),'active'),NULLIF(payload->>'summary',''),COALESCE((payload->>'estimated_hours')::integer,0),
       COALESCE((payload->>'estimated_cost_minor')::bigint,0),upper(COALESCE(NULLIF(payload->>'currency',''),'USD')),
       CASE WHEN jsonb_typeof(payload->'explanation')='object' THEN payload->'explanation'
            WHEN NULLIF(payload->>'explanation','') IS NOT NULL THEN (payload->>'explanation')::jsonb ELSE '{}'::jsonb END,
       COALESCE(NULLIF(payload->>'generated_at','')::timestamptz,CURRENT_TIMESTAMP),
       COALESCE(NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),
       COALESCE(NULLIF(payload->>'updated_at','')::timestamptz,NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP)
FROM source JOIN professional.impact_goals goal ON goal.legacy_id=(payload->>'goal_id')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET goal_id=EXCLUDED.goal_id,strategy=EXCLUDED.strategy,version=EXCLUDED.version,status=EXCLUDED.status,
summary=EXCLUDED.summary,estimated_hours=EXCLUDED.estimated_hours,estimated_cost_minor=EXCLUDED.estimated_cost_minor,
currency=EXCLUDED.currency,explanation=EXCLUDED.explanation,generated_at=EXCLUDED.generated_at,updated_at=EXCLUDED.updated_at`},
		{source: "impact_path_steps", target: "professional.impact_path_steps", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='impact_path_steps')
INSERT INTO professional.impact_path_steps(id,legacy_id,path_id,position,step_type,related_type,related_legacy_id,title,description,status,is_required,
estimated_hours,estimated_cost_minor,due_at,completion_evidence_id,metadata,completed_at,created_at,updated_at)
SELECT (payload->>'public_id')::uuid,(payload->>'id')::bigint,path.id,(payload->>'position')::integer,payload->>'step_type',
       NULLIF(payload->>'related_type',''),NULLIF(payload->>'related_id','')::bigint,payload->>'title',NULLIF(payload->>'description',''),
       COALESCE(NULLIF(payload->>'status',''),'pending'),COALESCE((payload->>'is_required')::integer,1)<>0,
       COALESCE((payload->>'estimated_hours')::integer,0),COALESCE((payload->>'estimated_cost_minor')::bigint,0),NULLIF(payload->>'due_at','')::date,
       evidence.id,CASE WHEN jsonb_typeof(payload->'metadata')='object' THEN payload->'metadata'
            WHEN NULLIF(payload->>'metadata','') IS NOT NULL THEN (payload->>'metadata')::jsonb ELSE '{}'::jsonb END,
       NULLIF(payload->>'completed_at','')::timestamptz,COALESCE(NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),
       COALESCE(NULLIF(payload->>'updated_at','')::timestamptz,NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP)
FROM source JOIN professional.impact_paths path ON path.legacy_id=(payload->>'path_id')::bigint
LEFT JOIN professional.skill_evidences evidence ON evidence.legacy_id=NULLIF(payload->>'completion_evidence_id','')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET path_id=EXCLUDED.path_id,position=EXCLUDED.position,step_type=EXCLUDED.step_type,
related_type=EXCLUDED.related_type,related_legacy_id=EXCLUDED.related_legacy_id,title=EXCLUDED.title,description=EXCLUDED.description,
status=EXCLUDED.status,is_required=EXCLUDED.is_required,estimated_hours=EXCLUDED.estimated_hours,
estimated_cost_minor=EXCLUDED.estimated_cost_minor,due_at=EXCLUDED.due_at,completion_evidence_id=EXCLUDED.completion_evidence_id,
metadata=EXCLUDED.metadata,completed_at=EXCLUDED.completed_at,updated_at=EXCLUDED.updated_at`},
		{source: "professional_outcomes", target: "professional.professional_outcomes", query: `
WITH source AS (SELECT payload FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='professional_outcomes')
INSERT INTO professional.professional_outcomes(id,legacy_id,account_id,goal_id,outcome_type,title,description,source_type,source_legacy_id,
verification_status,verifier_id,occurred_at,verified_at,metadata,created_at,updated_at)
SELECT (payload->>'public_id')::uuid,(payload->>'id')::bigint,account.id,goal.id,payload->>'outcome_type',payload->>'title',
       NULLIF(payload->>'description',''),NULLIF(payload->>'source_type',''),NULLIF(payload->>'source_id','')::bigint,
       COALESCE(NULLIF(payload->>'verification_status',''),'declared'),verifier.id,(payload->>'occurred_at')::date,
       NULLIF(payload->>'verified_at','')::timestamptz,
       CASE WHEN jsonb_typeof(payload->'metadata')='object' THEN payload->'metadata'
            WHEN NULLIF(payload->>'metadata','') IS NOT NULL THEN (payload->>'metadata')::jsonb ELSE '{}'::jsonb END,
       COALESCE(NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP),
       COALESCE(NULLIF(payload->>'updated_at','')::timestamptz,NULLIF(payload->>'created_at','')::timestamptz,CURRENT_TIMESTAMP)
FROM source JOIN identity.accounts account ON account.legacy_id=(payload->>'user_id')::bigint
LEFT JOIN professional.impact_goals goal ON goal.legacy_id=NULLIF(payload->>'goal_id','')::bigint
LEFT JOIN identity.accounts verifier ON verifier.legacy_id=NULLIF(payload->>'verifier_id','')::bigint
ON CONFLICT (legacy_id) DO UPDATE SET account_id=EXCLUDED.account_id,goal_id=EXCLUDED.goal_id,outcome_type=EXCLUDED.outcome_type,
title=EXCLUDED.title,description=EXCLUDED.description,source_type=EXCLUDED.source_type,source_legacy_id=EXCLUDED.source_legacy_id,
verification_status=EXCLUDED.verification_status,verifier_id=EXCLUDED.verifier_id,occurred_at=EXCLUDED.occurred_at,
verified_at=EXCLUDED.verified_at,metadata=EXCLUDED.metadata,updated_at=EXCLUDED.updated_at`},
		{source: "professional_reactions", target: "professional.comments", query: `
WITH ignored_run AS (SELECT $1::uuid)
UPDATE professional.comments comment SET reactions_count=value.total
FROM (SELECT comment_id,count(*)::bigint total FROM professional.reactions WHERE comment_id IS NOT NULL GROUP BY comment_id) value
WHERE comment.id=value.comment_id AND comment.reactions_count IS DISTINCT FROM value.total
  AND EXISTS (SELECT 1 FROM ignored_run)`},
	}
}
