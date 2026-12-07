package upcoming

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresRepository struct{ pool *pgxpool.Pool }

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (repository *PostgresRepository) List(ctx context.Context, query Query) (Page, error) {
	query = normalizeQuery(query)
	where, arguments := buildWhere(query)
	order := "item.created_at DESC,item.id DESC"
	switch query.Sort {
	case "title":
		order = "translation.title,item.id"
	case "publish_soon":
		order = "item.publish_at NULLS LAST,item.created_at DESC,item.id"
	case "popular":
		order = "followers_count DESC,item.created_at DESC,item.id"
	}
	offset := (query.Page - 1) * query.PerPage
	arguments = append(arguments, query.PerPage, offset)
	rows, err := repository.pool.Query(ctx, upcomingSelect+" WHERE "+where+" ORDER BY "+order+" LIMIT $"+strconv.Itoa(len(arguments)-1)+" OFFSET $"+strconv.Itoa(len(arguments)), arguments...)
	if err != nil {
		return Page{}, fmt.Errorf("query upcoming courses: %w", err)
	}
	defer rows.Close()
	items := make([]UpcomingCourse, 0, query.PerPage)
	total := 0
	for rows.Next() {
		item, count, err := repository.scan(rows)
		if err != nil {
			return Page{}, err
		}
		total = count
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return Page{}, fmt.Errorf("iterate upcoming courses: %w", err)
	}
	return Page{Items: items, Page: pagination(query.Page, query.PerPage, total)}, nil
}

func (repository *PostgresRepository) Find(ctx context.Context, identifier, locale, viewerID string) (UpcomingCourse, error) {
	query := normalizeQuery(Query{Locale: locale, ViewerID: viewerID})
	rows, err := repository.pool.Query(ctx, upcomingSelect+` WHERE (item.id::text=$2 OR item.slug=$2)
AND item.status='active' AND item.deleted_at IS NULL
AND teacher.status='active' AND teacher.deleted_at IS NULL
AND creator.status='active' AND creator.deleted_at IS NULL
AND ($3::text='' OR NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE
    (block.blocker_id=NULLIF($3,'')::uuid AND block.blocked_id IN (item.teacher_id,item.creator_id)) OR
    (block.blocked_id=NULLIF($3,'')::uuid AND block.blocker_id IN (item.teacher_id,item.creator_id))))`, query.Locale, identifier, query.ViewerID)
	if err != nil {
		return UpcomingCourse{}, fmt.Errorf("query upcoming course: %w", err)
	}
	defer rows.Close()
	if !rows.Next() {
		return UpcomingCourse{}, ErrNotFound
	}
	item, _, err := repository.scan(rows)
	return item, err
}

const upcomingSelect = `
SELECT item.id::text,item.slug,item.type,
       COALESCE(translation.title,''),COALESCE(translation.summary,''),COALESCE(translation.description,''),COALESCE(translation.seo_description,''),
       COALESCE(item.thumbnail,''),COALESCE(item.cover_image,''),COALESCE(item.demo_video,''),COALESCE(item.demo_video_source,''),
       item.publish_at,COALESCE(item.timezone,''),item.points,item.capacity,item.price_minor,item.currency,item.duration_minutes,
       item.sections_count,item.parts_count,item.planned_progress_percent,
       item.support_enabled,item.certificate_enabled,item.quizzes_enabled,item.downloadable,item.forum_enabled,item.assignments_enabled,
       teacher.id::text,teacher.display_name,COALESCE(teacher.username::text,''),COALESCE(teacher_profile.avatar_path,''),
       creator.id::text,creator.display_name,COALESCE(creator.username::text,''),COALESCE(creator_profile.avatar_path,''),
       COALESCE(category.id::text,''),COALESCE(category.slug,''),COALESCE(category_translation.title,''),
       COALESCE(course.id::text,''),COALESCE(course.slug,''),COALESCE(course_translation.title,''),
       (SELECT count(*)::int FROM learning.upcoming_course_followers follower WHERE follower.upcoming_course_id=item.id) AS followers_count,
       item.created_at,item.updated_at,count(*) OVER()
FROM learning.upcoming_courses item
JOIN identity.accounts teacher ON teacher.id=item.teacher_id
JOIN identity.accounts creator ON creator.id=item.creator_id
LEFT JOIN identity.account_profiles teacher_profile ON teacher_profile.account_id=teacher.id
LEFT JOIN identity.account_profiles creator_profile ON creator_profile.account_id=creator.id
LEFT JOIN learning.categories category ON category.id=item.category_id
LEFT JOIN learning.courses course ON course.id=item.assigned_course_id AND course.status='active' AND course.deleted_at IS NULL
LEFT JOIN LATERAL (SELECT value.title,value.summary,value.description,value.seo_description FROM learning.upcoming_course_translations value WHERE value.upcoming_course_id=item.id ORDER BY (value.locale=$1) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true
LEFT JOIN LATERAL (SELECT value.title FROM learning.category_translations value WHERE value.category_id=category.id ORDER BY (value.locale=$1) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) category_translation ON true
LEFT JOIN LATERAL (SELECT value.title FROM learning.course_translations value WHERE value.course_id=course.id ORDER BY (value.locale=$1) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) course_translation ON true`

func (repository *PostgresRepository) scan(row pgx.Row) (UpcomingCourse, int, error) {
	var item UpcomingCourse
	var categoryID, categorySlug, categoryTitle string
	var courseID, courseSlug, courseTitle string
	var total int
	if err := row.Scan(
		&item.internalID, &item.Slug, &item.Type, &item.Title, &item.Summary, &item.Description, &item.SEODescription,
		&item.Thumbnail, &item.CoverImage, &item.DemoVideo, &item.DemoVideoSource, &item.PublishAt, &item.Timezone,
		&item.Points, &item.Capacity, &item.PriceMinor, &item.Currency, &item.DurationMinutes, &item.SectionsCount, &item.PartsCount, &item.PlannedProgress,
		&item.Features.Support, &item.Features.Certificate, &item.Features.Quizzes, &item.Features.Downloadable, &item.Features.Forum, &item.Features.Assignments,
		&item.Teacher.PublicID, &item.Teacher.DisplayName, &item.Teacher.Username, &item.Teacher.Avatar,
		&item.Creator.PublicID, &item.Creator.DisplayName, &item.Creator.Username, &item.Creator.Avatar,
		&categoryID, &categorySlug, &categoryTitle, &courseID, &courseSlug, &courseTitle,
		&item.FollowersCount, &item.CreatedAt, &item.UpdatedAt, &total,
	); err != nil {
		return UpcomingCourse{}, 0, fmt.Errorf("scan upcoming course: %w", err)
	}
	item.PublicID = item.internalID
	item.CanonicalPath = "/upcoming_courses/" + item.Slug
	if categoryID != "" {
		item.Category = &Category{PublicID: categoryID, Slug: categorySlug, Title: categoryTitle}
	}
	if courseID != "" {
		item.AssignedCourse = &AssignedCourse{PublicID: courseID, Slug: courseSlug, Title: courseTitle}
	}
	return item, total, nil
}

func buildWhere(query Query) (string, []any) {
	arguments := []any{query.Locale, query.ViewerID}
	clauses := []string{"item.status='active'", "item.deleted_at IS NULL", "teacher.status='active'", "teacher.deleted_at IS NULL", "creator.status='active'", "creator.deleted_at IS NULL", `($2::text='' OR NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE (block.blocker_id=NULLIF($2,'')::uuid AND block.blocked_id IN (item.teacher_id,item.creator_id)) OR (block.blocked_id=NULLIF($2,'')::uuid AND block.blocker_id IN (item.teacher_id,item.creator_id))))`}
	add := func(value any) string {
		arguments = append(arguments, value)
		return "$" + strconv.Itoa(len(arguments))
	}
	if query.Search != "" {
		placeholder := add("%" + escapeLike(query.Search) + "%")
		clauses = append(clauses, `(COALESCE(translation.title,'') ILIKE `+placeholder+` ESCAPE '\' OR COALESCE(translation.summary,'') ILIKE `+placeholder+` ESCAPE '\' OR COALESCE(translation.description,'') ILIKE `+placeholder+` ESCAPE '\' OR teacher.display_name ILIKE `+placeholder+` ESCAPE '\' OR creator.display_name ILIKE `+placeholder+` ESCAPE '\' OR COALESCE(category_translation.title,'') ILIKE `+placeholder+` ESCAPE '\')`)
	}
	if query.Category != "" {
		placeholder := add(query.Category)
		clauses = append(clauses, `(category.slug=`+placeholder+` OR category.id::text=`+placeholder+`)`)
	}
	if query.Type != "" {
		placeholder := add(query.Type)
		clauses = append(clauses, `item.type=`+placeholder)
	}
	return strings.Join(clauses, " AND "), arguments
}

func normalizeQuery(query Query) Query {
	query.Search = strings.TrimSpace(query.Search)
	query.Category = strings.TrimSpace(query.Category)
	query.Type = strings.ToLower(strings.TrimSpace(query.Type))
	query.Locale = normalizeLocale(query.Locale)
	query.ViewerID = strings.TrimSpace(query.ViewerID)
	switch query.Type {
	case "webinar", "course", "text_lesson":
	default:
		query.Type = ""
	}
	switch query.Sort {
	case "title", "publish_soon", "popular":
	default:
		query.Sort = "newest"
	}
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PerPage < 1 {
		query.PerPage = defaultPageSize
	}
	if query.PerPage > maximumPageSize {
		query.PerPage = maximumPageSize
	}
	return query
}

func normalizeLocale(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if index := strings.IndexAny(value, ",;"); index >= 0 {
		value = value[:index]
	}
	if index := strings.Index(value, "-"); index >= 0 {
		value = value[:index]
	}
	if value == "" {
		return "fr"
	}
	return value
}

func escapeLike(value string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(value)
}

func pagination(page, perPage, total int) PageMeta {
	last := 1
	if total > 0 {
		last = int(math.Ceil(float64(total) / float64(perPage)))
	}
	return PageMeta{CurrentPage: page, PerPage: perPage, Total: total, LastPage: last}
}
