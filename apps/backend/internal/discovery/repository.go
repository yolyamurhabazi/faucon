package discovery

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresRepository struct{ pool *pgxpool.Pool }

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (repository *PostgresRepository) Search(ctx context.Context, query Query) (Page, error) {
	query = normalizeQuery(query)
	if query.Search == "" {
		return Page{Query: "", Groups: []Group{}}, nil
	}
	exact := query.Search
	prefix := escapeLike(query.Search) + "%"
	contains := "%" + escapeLike(query.Search) + "%"
	rows, err := repository.pool.Query(ctx, globalSearchSQL,
		query.Locale, exact, prefix, contains, query.ViewerID, query.Type, query.PerType)
	if err != nil {
		return Page{}, fmt.Errorf("query global discovery search: %w", err)
	}
	defer rows.Close()

	page := Page{Query: query.Search, Groups: []Group{}}
	indexes := map[string]int{}
	for rows.Next() {
		var item Result
		var groupCount int
		if err := rows.Scan(&item.Type, &item.PublicID, &item.Title, &item.Summary,
			&item.CanonicalURL, &item.Image, &item.Meta, &item.UpdatedAt, &item.Score, &groupCount); err != nil {
			return Page{}, fmt.Errorf("scan global discovery search: %w", err)
		}
		index, exists := indexes[item.Type]
		if !exists {
			index = len(page.Groups)
			indexes[item.Type] = index
			page.Groups = append(page.Groups, Group{Type: item.Type, Count: groupCount, Items: []Result{}})
			page.Total += groupCount
		}
		page.Groups[index].Items = append(page.Groups[index].Items, item)
	}
	if err := rows.Err(); err != nil {
		return Page{}, fmt.Errorf("iterate global discovery search: %w", err)
	}
	return page, nil
}

func normalizeQuery(query Query) Query {
	query.Search = strings.TrimSpace(query.Search)
	query.Type = strings.ToLower(strings.TrimSpace(query.Type))
	query.Locale = normalizeLocale(query.Locale)
	query.ViewerID = strings.TrimSpace(query.ViewerID)
	if query.PerType < 1 {
		query.PerType = defaultPerType
	}
	if query.PerType > maximumPerType {
		query.PerType = maximumPerType
	}
	return query
}

func normalizeLocale(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" || len(value) > 12 {
		return "fr"
	}
	return value
}

func escapeLike(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `%`, `\%`)
	return strings.ReplaceAll(value, `_`, `\_`)
}

const globalSearchSQL = `
WITH candidates AS (
    SELECT 'courses'::text kind, course.id::text public_id,
           COALESCE(translation.title,'') title, COALESCE(translation.summary,'') summary,
           '/course/'||course.slug canonical_url, COALESCE(course.thumbnail,'') image,
           teacher.display_name meta, course.updated_at,
           CASE WHEN lower(COALESCE(translation.title,''))=lower($2) THEN 100
                WHEN COALESCE(translation.title,'') ILIKE $3 ESCAPE E'\\' THEN 80
                WHEN COALESCE(translation.title,'') ILIKE $4 ESCAPE E'\\' THEN 60 ELSE 30 END score
    FROM learning.courses course
    JOIN identity.accounts teacher ON teacher.id=course.teacher_id AND teacher.status='active' AND teacher.deleted_at IS NULL
    LEFT JOIN LATERAL (SELECT value.title,value.summary,value.description FROM learning.course_translations value WHERE value.course_id=course.id ORDER BY (value.locale=$1) DESC,(value.locale=split_part($1,'-',1)) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true
    LEFT JOIN learning.categories category ON category.id=course.category_id
    LEFT JOIN LATERAL (SELECT value.title FROM learning.category_translations value WHERE value.category_id=category.id ORDER BY (value.locale=$1) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) category_translation ON true
    WHERE course.deleted_at IS NULL AND course.status='active' AND NOT course.is_private AND NOT course.only_for_students
      AND (COALESCE(translation.title,'') ILIKE $4 ESCAPE E'\\' OR COALESCE(translation.summary,'') ILIKE $4 ESCAPE E'\\' OR COALESCE(translation.description,'') ILIKE $4 ESCAPE E'\\' OR teacher.display_name ILIKE $4 ESCAPE E'\\' OR COALESCE(category_translation.title,'') ILIKE $4 ESCAPE E'\\')
      AND ($5::text='' OR NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE (block.blocker_id=NULLIF($5,'')::uuid AND block.blocked_id=course.teacher_id) OR (block.blocked_id=NULLIF($5,'')::uuid AND block.blocker_id=course.teacher_id)))

    UNION ALL
    SELECT 'bundles', bundle.id::text, COALESCE(translation.title,''), COALESCE(translation.summary,''),
           '/bundles/'||bundle.slug, COALESCE(bundle.thumbnail,bundle.cover_image,''), teacher.display_name, bundle.updated_at,
           CASE WHEN lower(COALESCE(translation.title,''))=lower($2) THEN 100
                WHEN COALESCE(translation.title,'') ILIKE $3 ESCAPE E'\\' THEN 80
                WHEN COALESCE(translation.title,'') ILIKE $4 ESCAPE E'\\' THEN 60 ELSE 30 END
    FROM learning.bundles bundle
    JOIN identity.accounts teacher ON teacher.id=bundle.teacher_id AND teacher.status='active' AND teacher.deleted_at IS NULL
    LEFT JOIN LATERAL (SELECT value.title,value.summary,value.description FROM learning.bundle_translations value WHERE value.bundle_id=bundle.id ORDER BY (value.locale=$1) DESC,(value.locale=split_part($1,'-',1)) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true
    LEFT JOIN learning.categories category ON category.id=bundle.category_id
    LEFT JOIN LATERAL (SELECT value.title FROM learning.category_translations value WHERE value.category_id=category.id ORDER BY (value.locale=$1) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) category_translation ON true
    WHERE bundle.deleted_at IS NULL AND bundle.status='active' AND NOT bundle.is_private AND NOT bundle.only_for_students
      AND (COALESCE(translation.title,'') ILIKE $4 ESCAPE E'\\' OR COALESCE(translation.summary,'') ILIKE $4 ESCAPE E'\\' OR COALESCE(translation.description,'') ILIKE $4 ESCAPE E'\\' OR teacher.display_name ILIKE $4 ESCAPE E'\\' OR COALESCE(category_translation.title,'') ILIKE $4 ESCAPE E'\\' OR EXISTS(SELECT 1 FROM learning.bundle_courses link JOIN learning.courses included ON included.id=link.course_id JOIN learning.course_translations included_translation ON included_translation.course_id=included.id WHERE link.bundle_id=bundle.id AND included_translation.title ILIKE $4 ESCAPE E'\\'))
      AND ($5::text='' OR NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE (block.blocker_id=NULLIF($5,'')::uuid AND block.blocked_id=bundle.teacher_id) OR (block.blocked_id=NULLIF($5,'')::uuid AND block.blocker_id=bundle.teacher_id)))

    UNION ALL
    SELECT 'blog', post.id::text, COALESCE(translation.title,''), COALESCE(translation.description,translation.subtitle,''),
           '/blog/'||post.slug, COALESCE(post.image,''), author.display_name, post.updated_at,
           CASE WHEN lower(COALESCE(translation.title,''))=lower($2) THEN 100
                WHEN COALESCE(translation.title,'') ILIKE $3 ESCAPE E'\\' THEN 80
                WHEN COALESCE(translation.title,'') ILIKE $4 ESCAPE E'\\' THEN 60 ELSE 30 END
    FROM community.blog_posts post
    JOIN identity.accounts author ON author.id=post.author_id AND author.status='active' AND author.deleted_at IS NULL
      AND (NOT author.banned OR author.banned_from IS NOT NULL AND author.banned_from>CURRENT_TIMESTAMP OR author.banned_until IS NOT NULL AND author.banned_until<=CURRENT_TIMESTAMP)
    LEFT JOIN LATERAL (SELECT value.title,value.subtitle,value.description,value.content FROM community.blog_post_translations value WHERE value.post_id=post.id ORDER BY (value.locale=$1) DESC,(value.locale=split_part($1,'-',1)) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true
    LEFT JOIN community.blog_categories category ON category.id=post.category_id
    LEFT JOIN LATERAL (SELECT value.title FROM community.blog_category_translations value WHERE value.category_id=category.id ORDER BY (value.locale=$1) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) category_translation ON true
    WHERE post.status='published' AND post.deleted_at IS NULL
      AND (COALESCE(translation.title,'') ILIKE $4 ESCAPE E'\\' OR COALESCE(translation.subtitle,'') ILIKE $4 ESCAPE E'\\' OR COALESCE(translation.description,'') ILIKE $4 ESCAPE E'\\' OR COALESCE(translation.content,'') ILIKE $4 ESCAPE E'\\' OR author.display_name ILIKE $4 ESCAPE E'\\' OR COALESCE(category_translation.title,'') ILIKE $4 ESCAPE E'\\')
      AND ($5::text='' OR NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE (block.blocker_id=NULLIF($5,'')::uuid AND block.blocked_id=post.author_id) OR (block.blocked_id=NULLIF($5,'')::uuid AND block.blocker_id=post.author_id)))

    UNION ALL
    SELECT 'forums', topic.id::text, topic.title, COALESCE(topic.description,''),
           '/forums/'||forum.slug||'/topics/'||topic.slug||'/posts', COALESCE(topic.cover,''),
           COALESCE(forum_translation.title,author.display_name), topic.updated_at,
           CASE WHEN lower(topic.title)=lower($2) THEN 100
                WHEN topic.title ILIKE $3 ESCAPE E'\\' THEN 80
                WHEN topic.title ILIKE $4 ESCAPE E'\\' THEN 60 ELSE 30 END
    FROM community.forum_topics topic
    JOIN community.forums forum ON forum.id=topic.forum_id AND forum.status='active'
      AND forum.legacy_group_id IS NULL AND forum.legacy_role_id IS NULL
    JOIN identity.accounts author ON author.id=topic.creator_id AND author.status='active' AND author.deleted_at IS NULL
      AND (NOT author.banned OR author.banned_from IS NOT NULL AND author.banned_from>CURRENT_TIMESTAMP OR author.banned_until IS NOT NULL AND author.banned_until<=CURRENT_TIMESTAMP)
    LEFT JOIN LATERAL (SELECT value.title,value.description FROM community.forum_translations value WHERE value.forum_id=forum.id ORDER BY (value.locale=$1) DESC,(value.locale=split_part($1,'-',1)) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) forum_translation ON true
    WHERE topic.deleted_at IS NULL AND NOT topic.is_private
      AND (topic.title ILIKE $4 ESCAPE E'\\' OR COALESCE(topic.description,'') ILIKE $4 ESCAPE E'\\' OR author.display_name ILIKE $4 ESCAPE E'\\' OR COALESCE(forum_translation.title,'') ILIKE $4 ESCAPE E'\\' OR COALESCE(forum_translation.description,'') ILIKE $4 ESCAPE E'\\')
      AND ($5::text='' OR NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE (block.blocker_id=NULLIF($5,'')::uuid AND block.blocked_id=topic.creator_id) OR (block.blocked_id=NULLIF($5,'')::uuid AND block.blocker_id=topic.creator_id)))

    UNION ALL
    SELECT 'events', event.id::text, COALESCE(translation.title,''), COALESCE(translation.summary,translation.subtitle,''),
           '/events/'||event.slug, COALESCE(event.thumbnail_path,event.cover_path,''), creator.display_name, event.updated_at,
           CASE WHEN lower(COALESCE(translation.title,''))=lower($2) THEN 100
                WHEN COALESCE(translation.title,'') ILIKE $3 ESCAPE E'\\' THEN 80
                WHEN COALESCE(translation.title,'') ILIKE $4 ESCAPE E'\\' THEN 60 ELSE 30 END
    FROM community.events event
    JOIN identity.accounts creator ON creator.id=event.creator_id AND creator.status='active' AND creator.deleted_at IS NULL
      AND (NOT creator.banned OR creator.banned_from IS NOT NULL AND creator.banned_from>CURRENT_TIMESTAMP OR creator.banned_until IS NOT NULL AND creator.banned_until<=CURRENT_TIMESTAMP)
    LEFT JOIN LATERAL (SELECT value.title,value.subtitle,value.summary,value.description FROM community.event_translations value WHERE value.event_id=event.id ORDER BY (value.locale=$1) DESC,(value.locale=split_part($1,'-',1)) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true
    LEFT JOIN learning.categories category ON category.id=event.category_id
    LEFT JOIN LATERAL (SELECT value.title FROM learning.category_translations value WHERE value.category_id=category.id ORDER BY (value.locale=$1) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) category_translation ON true
    WHERE event.status='published' AND NOT event.is_private AND event.deleted_at IS NULL
      AND (COALESCE(translation.title,'') ILIKE $4 ESCAPE E'\\' OR COALESCE(translation.subtitle,'') ILIKE $4 ESCAPE E'\\' OR COALESCE(translation.summary,'') ILIKE $4 ESCAPE E'\\' OR COALESCE(translation.description,'') ILIKE $4 ESCAPE E'\\' OR creator.display_name ILIKE $4 ESCAPE E'\\' OR COALESCE(category_translation.title,'') ILIKE $4 ESCAPE E'\\' OR EXISTS(SELECT 1 FROM community.event_speakers speaker JOIN community.event_speaker_translations speaker_translation ON speaker_translation.speaker_id=speaker.id WHERE speaker.event_id=event.id AND speaker.enabled AND (speaker_translation.name ILIKE $4 ESCAPE E'\\' OR COALESCE(speaker_translation.job_title,'') ILIKE $4 ESCAPE E'\\')))
      AND ($5::text='' OR NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE (block.blocker_id=NULLIF($5,'')::uuid AND block.blocked_id=event.creator_id) OR (block.blocked_id=NULLIF($5,'')::uuid AND block.blocker_id=event.creator_id)))

    UNION ALL
    SELECT 'research', record.id::text, COALESCE(translation.title,''), COALESCE(translation.abstract,''),
           '/research/'||record.id::text||'/'||record.slug, ''::text,
           COALESCE(record.institution,record.journal_title,owner.display_name), COALESCE(record.updated_at,record.published_at),
           CASE WHEN lower(COALESCE(translation.title,''))=lower($2) THEN 100 WHEN COALESCE(translation.title,'') ILIKE $3 ESCAPE E'\\' THEN 80 WHEN COALESCE(translation.title,'') ILIKE $4 ESCAPE E'\\' THEN 60 ELSE 30 END
    FROM research.records record
    JOIN identity.accounts owner ON owner.id=record.owner_id AND owner.status='active' AND owner.deleted_at IS NULL
    LEFT JOIN LATERAL (SELECT value.title,value.abstract,value.description,value.methodology,value.results FROM research.record_translations value WHERE value.record_id=record.id ORDER BY (value.locale=$1) DESC,(value.locale=split_part($1,'-',1)) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true
    WHERE record.deleted_at IS NULL AND record.status IN ('published','withdrawn','retracted') AND record.published_at IS NOT NULL
      AND (COALESCE(translation.title,'') ILIKE $4 ESCAPE E'\\' OR COALESCE(translation.abstract,'') ILIKE $4 ESCAPE E'\\' OR COALESCE(translation.description,'') ILIKE $4 ESCAPE E'\\' OR COALESCE(translation.methodology,'') ILIKE $4 ESCAPE E'\\' OR COALESCE(translation.results,'') ILIKE $4 ESCAPE E'\\' OR owner.display_name ILIKE $4 ESCAPE E'\\' OR COALESCE(record.institution,'') ILIKE $4 ESCAPE E'\\' OR EXISTS(SELECT 1 FROM research.keywords keyword WHERE keyword.record_id=record.id AND keyword.keyword ILIKE $4 ESCAPE E'\\'))
      AND ($5::text='' OR NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE (block.blocker_id=NULLIF($5,'')::uuid AND block.blocked_id=record.owner_id) OR (block.blocked_id=NULLIF($5,'')::uuid AND block.blocker_id=record.owner_id)))

    UNION ALL
    SELECT 'jobs', job.id::text, COALESCE(translation.title,''), COALESCE(translation.summary,''),
           '/jobs/'||job.slug, COALESCE(job.thumbnail_path,''), COALESCE(startup.name,creator.display_name), job.updated_at,
           CASE WHEN lower(COALESCE(translation.title,''))=lower($2) THEN 100 WHEN COALESCE(translation.title,'') ILIKE $3 ESCAPE E'\\' THEN 80 WHEN COALESCE(translation.title,'') ILIKE $4 ESCAPE E'\\' THEN 60 ELSE 30 END
    FROM professional.jobs job
    JOIN identity.accounts creator ON creator.id=job.creator_id AND creator.status='active' AND creator.deleted_at IS NULL
    LEFT JOIN professional.startups startup ON startup.id=job.startup_id AND startup.status='published' AND startup.deleted_at IS NULL
    LEFT JOIN LATERAL (SELECT value.title,value.summary,value.description FROM professional.job_translations value WHERE value.job_id=job.id ORDER BY (value.locale=$1) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true
    WHERE job.status='published' AND NOT job.is_private AND job.deleted_at IS NULL
      AND (COALESCE(translation.title,'') ILIKE $4 ESCAPE E'\\' OR COALESCE(translation.summary,'') ILIKE $4 ESCAPE E'\\' OR COALESCE(translation.description,'') ILIKE $4 ESCAPE E'\\' OR creator.display_name ILIKE $4 ESCAPE E'\\' OR COALESCE(startup.name,'') ILIKE $4 ESCAPE E'\\')
      AND ($5::text='' OR NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE (block.blocker_id=NULLIF($5,'')::uuid AND block.blocked_id=job.creator_id) OR (block.blocked_id=NULLIF($5,'')::uuid AND block.blocker_id=job.creator_id)))

    UNION ALL
    SELECT 'profiles', profile.id::text, account.display_name, COALESCE(profile.summary,''),
           '/portfolio/'||profile.slug, COALESCE(account_profile.avatar_path,''), COALESCE(profile.professional_title,profile.location,''), profile.updated_at,
           CASE WHEN lower(account.display_name)=lower($2) THEN 100 WHEN account.display_name ILIKE $3 ESCAPE E'\\' THEN 80 WHEN account.display_name ILIKE $4 ESCAPE E'\\' THEN 60 ELSE 30 END
    FROM professional.profiles profile
    JOIN identity.accounts account ON account.id=profile.account_id AND account.status='active' AND account.deleted_at IS NULL
    LEFT JOIN identity.account_profiles account_profile ON account_profile.account_id=account.id
    WHERE profile.is_public AND profile.deleted_at IS NULL
      AND (account.display_name ILIKE $4 ESCAPE E'\\' OR COALESCE(profile.professional_title,'') ILIKE $4 ESCAPE E'\\' OR COALESCE(profile.summary,'') ILIKE $4 ESCAPE E'\\' OR COALESCE(profile.location,'') ILIKE $4 ESCAPE E'\\' OR EXISTS(SELECT 1 FROM professional.user_skills value JOIN professional.skills skill ON skill.id=value.skill_id LEFT JOIN professional.skill_translations skill_translation ON skill_translation.skill_id=skill.id WHERE value.account_id=profile.account_id AND value.is_visible AND (skill.slug ILIKE $4 ESCAPE E'\\' OR COALESCE(skill_translation.title,'') ILIKE $4 ESCAPE E'\\' OR skill.synonyms::text ILIKE $4 ESCAPE E'\\')))
      AND ($5::text='' OR NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE (block.blocker_id=NULLIF($5,'')::uuid AND block.blocked_id=profile.account_id) OR (block.blocked_id=NULLIF($5,'')::uuid AND block.blocker_id=profile.account_id)))

    UNION ALL
    SELECT 'instructors', account.id::text, account.display_name, COALESCE(account_profile.headline,account_profile.bio,''),
           '/users/'||account.username::text||'/profile', COALESCE(account_profile.avatar_path,''), 'Formateur', account.updated_at,
           CASE WHEN lower(account.display_name)=lower($2) THEN 100 WHEN account.display_name ILIKE $3 ESCAPE E'\\' THEN 80 WHEN account.display_name ILIKE $4 ESCAPE E'\\' THEN 60 ELSE 30 END
    FROM identity.accounts account
    JOIN identity.account_roles assignment ON assignment.account_id=account.id AND assignment.is_primary
    JOIN identity.roles role ON role.id=assignment.role_id AND role.code='teacher'
    LEFT JOIN identity.account_profiles account_profile ON account_profile.account_id=account.id
    WHERE account.status='active' AND account.deleted_at IS NULL AND (NOT account.banned OR account.banned_from IS NOT NULL AND account.banned_from>CURRENT_TIMESTAMP OR account.banned_until IS NOT NULL AND account.banned_until<=CURRENT_TIMESTAMP)
      AND (account.display_name ILIKE $4 ESCAPE E'\\' OR account.username::text ILIKE $4 ESCAPE E'\\' OR COALESCE(account_profile.bio,'') ILIKE $4 ESCAPE E'\\' OR COALESCE(account_profile.headline,'') ILIKE $4 ESCAPE E'\\' OR COALESCE(account_profile.about,'') ILIKE $4 ESCAPE E'\\' OR EXISTS(SELECT 1 FROM learning.courses course JOIN learning.course_translations value ON value.course_id=course.id WHERE course.teacher_id=account.id AND course.status='active' AND course.deleted_at IS NULL AND (value.title ILIKE $4 ESCAPE E'\\' OR value.summary ILIKE $4 ESCAPE E'\\')))
      AND ($5::text='' OR NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE (block.blocker_id=NULLIF($5,'')::uuid AND block.blocked_id=account.id) OR (block.blocked_id=NULLIF($5,'')::uuid AND block.blocker_id=account.id)))

    UNION ALL
    SELECT 'organizations', account.id::text, account.display_name, COALESCE(account_profile.headline,account_profile.bio,''),
           '/users/'||account.username::text||'/profile', COALESCE(account_profile.avatar_path,''), 'Organisation', account.updated_at,
           CASE WHEN lower(account.display_name)=lower($2) THEN 100 WHEN account.display_name ILIKE $3 ESCAPE E'\\' THEN 80 WHEN account.display_name ILIKE $4 ESCAPE E'\\' THEN 60 ELSE 30 END
    FROM identity.accounts account
    JOIN identity.account_roles assignment ON assignment.account_id=account.id AND assignment.is_primary
    JOIN identity.roles role ON role.id=assignment.role_id AND role.code='organization'
    LEFT JOIN identity.account_profiles account_profile ON account_profile.account_id=account.id
    WHERE account.status='active' AND account.deleted_at IS NULL AND (NOT account.banned OR account.banned_from IS NOT NULL AND account.banned_from>CURRENT_TIMESTAMP OR account.banned_until IS NOT NULL AND account.banned_until<=CURRENT_TIMESTAMP)
      AND (account.display_name ILIKE $4 ESCAPE E'\\' OR account.username::text ILIKE $4 ESCAPE E'\\' OR COALESCE(account_profile.bio,'') ILIKE $4 ESCAPE E'\\' OR COALESCE(account_profile.headline,'') ILIKE $4 ESCAPE E'\\' OR COALESCE(account_profile.about,'') ILIKE $4 ESCAPE E'\\')
      AND ($5::text='' OR NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE (block.blocker_id=NULLIF($5,'')::uuid AND block.blocked_id=account.id) OR (block.blocked_id=NULLIF($5,'')::uuid AND block.blocker_id=account.id)))

    UNION ALL
    SELECT 'projects', project.id::text, project.title, COALESCE(project.summary,''),
           '/projects/'||project.slug, COALESCE(project.cover_path,''), owner.display_name, project.updated_at,
           CASE WHEN lower(project.title)=lower($2) THEN 100 WHEN project.title ILIKE $3 ESCAPE E'\\' THEN 80 WHEN project.title ILIKE $4 ESCAPE E'\\' THEN 60 ELSE 30 END
    FROM professional.projects project
    JOIN identity.accounts owner ON owner.id=project.owner_id AND owner.status='active' AND owner.deleted_at IS NULL
    WHERE project.status='published' AND project.visibility='public' AND project.deleted_at IS NULL
      AND (project.title ILIKE $4 ESCAPE E'\\' OR COALESCE(project.summary,'') ILIKE $4 ESCAPE E'\\' OR COALESCE(project.description,'') ILIKE $4 ESCAPE E'\\' OR owner.display_name ILIKE $4 ESCAPE E'\\')
      AND ($5::text='' OR NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE (block.blocker_id=NULLIF($5,'')::uuid AND block.blocked_id=project.owner_id) OR (block.blocked_id=NULLIF($5,'')::uuid AND block.blocker_id=project.owner_id)))

    UNION ALL
    SELECT 'startups', startup.id::text, startup.name, COALESCE(startup.tagline,startup.pitch,''),
           '/startups/'||startup.slug, COALESCE(startup.logo_path,''), COALESCE(startup.sector,startup.stage), startup.updated_at,
           CASE WHEN lower(startup.name)=lower($2) THEN 100 WHEN startup.name ILIKE $3 ESCAPE E'\\' THEN 80 WHEN startup.name ILIKE $4 ESCAPE E'\\' THEN 60 ELSE 30 END
    FROM professional.startups startup
    JOIN identity.accounts owner ON owner.id=startup.owner_id AND owner.status='active' AND owner.deleted_at IS NULL
    WHERE startup.status='published' AND startup.deleted_at IS NULL
      AND (startup.name ILIKE $4 ESCAPE E'\\' OR COALESCE(startup.tagline,'') ILIKE $4 ESCAPE E'\\' OR COALESCE(startup.pitch,'') ILIKE $4 ESCAPE E'\\' OR COALESCE(startup.sector,'') ILIKE $4 ESCAPE E'\\' OR owner.display_name ILIKE $4 ESCAPE E'\\')
      AND ($5::text='' OR NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE (block.blocker_id=NULLIF($5,'')::uuid AND block.blocked_id=startup.owner_id) OR (block.blocked_id=NULLIF($5,'')::uuid AND block.blocker_id=startup.owner_id)))

    UNION ALL
    SELECT 'products', product.id::text, COALESCE(translation.title,''), COALESCE(translation.summary,''),
           '/products/'||product.slug, COALESCE(thumbnail.path,''), seller.display_name, product.updated_at,
           CASE WHEN lower(COALESCE(translation.title,''))=lower($2) THEN 100 WHEN COALESCE(translation.title,'') ILIKE $3 ESCAPE E'\\' THEN 80 WHEN COALESCE(translation.title,'') ILIKE $4 ESCAPE E'\\' THEN 60 ELSE 30 END
    FROM commerce.products product
    JOIN identity.accounts seller ON seller.id=product.creator_account_id AND seller.status='active' AND seller.deleted_at IS NULL
    LEFT JOIN LATERAL (SELECT value.title,value.summary,value.description FROM commerce.product_translations value WHERE value.product_id=product.id ORDER BY (value.locale=$1) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true
    LEFT JOIN LATERAL (SELECT media.path FROM commerce.product_media media WHERE media.product_id=product.id AND media.media_type='thumbnail' ORDER BY media.display_order,media.id LIMIT 1) thumbnail ON true
    WHERE product.deleted_at IS NULL AND product.status='active' AND product.published_at IS NOT NULL AND product.ordering_enabled
      AND (COALESCE(translation.title,'') ILIKE $4 ESCAPE E'\\' OR COALESCE(translation.summary,'') ILIKE $4 ESCAPE E'\\' OR COALESCE(translation.description,'') ILIKE $4 ESCAPE E'\\' OR seller.display_name ILIKE $4 ESCAPE E'\\')
      AND ($5::text='' OR NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE (block.blocker_id=NULLIF($5,'')::uuid AND block.blocked_id=product.creator_account_id) OR (block.blocked_id=NULLIF($5,'')::uuid AND block.blocker_id=product.creator_account_id)))
), ranked AS (
    SELECT candidates.*, count(*) OVER(PARTITION BY kind)::int group_count,
           row_number() OVER(PARTITION BY kind ORDER BY score DESC,updated_at DESC,public_id) row_number
    FROM candidates WHERE ($6::text='' OR kind=$6)
)
SELECT kind,public_id,title,summary,canonical_url,image,meta,updated_at,score,group_count
FROM ranked WHERE row_number<=$7
ORDER BY CASE kind WHEN 'courses' THEN 1 WHEN 'bundles' THEN 2 WHEN 'blog' THEN 3 WHEN 'forums' THEN 4 WHEN 'events' THEN 5 WHEN 'research' THEN 6 WHEN 'jobs' THEN 7 WHEN 'profiles' THEN 8 WHEN 'instructors' THEN 9 WHEN 'organizations' THEN 10 WHEN 'projects' THEN 11 WHEN 'startups' THEN 12 WHEN 'products' THEN 13 ELSE 14 END,
         score DESC,updated_at DESC,public_id`
