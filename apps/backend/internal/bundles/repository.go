package bundles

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
	order := "bundle.updated_at DESC,bundle.id DESC"
	switch query.Sort {
	case "title":
		order = "translation.title,bundle.id"
	case "price_asc":
		order = "bundle.price_minor,bundle.updated_at DESC,bundle.id"
	case "price_desc":
		order = "bundle.price_minor DESC,bundle.updated_at DESC,bundle.id"
	}
	offset := (query.Page - 1) * query.PerPage
	arguments = append(arguments, query.PerPage, offset)
	rows, err := repository.pool.Query(ctx, bundleSelect+" WHERE "+where+" ORDER BY "+order+" LIMIT $"+strconv.Itoa(len(arguments)-1)+" OFFSET $"+strconv.Itoa(len(arguments)), arguments...)
	if err != nil {
		return Page{}, fmt.Errorf("query bundles: %w", err)
	}
	defer rows.Close()
	items := make([]Bundle, 0, query.PerPage)
	total := 0
	for rows.Next() {
		item, count, err := repository.scanBundle(rows)
		if err != nil {
			return Page{}, err
		}
		total = count
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return Page{}, fmt.Errorf("iterate bundles: %w", err)
	}
	return Page{Items: items, Page: pagination(query.Page, query.PerPage, total)}, nil
}

func (repository *PostgresRepository) Find(ctx context.Context, identifier, locale, viewerID string) (Bundle, error) {
	query := normalizeQuery(Query{Locale: locale, ViewerID: viewerID})
	rows, err := repository.pool.Query(ctx, bundleSelect+` WHERE (bundle.id::text=$2 OR bundle.slug=$2)
AND bundle.status='active' AND NOT bundle.is_private AND NOT bundle.only_for_students AND bundle.deleted_at IS NULL
AND teacher.status='active' AND teacher.deleted_at IS NULL
AND ($3::text='' OR NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE
    (block.blocker_id=NULLIF($3,'')::uuid AND block.blocked_id=bundle.teacher_id) OR
    (block.blocked_id=NULLIF($3,'')::uuid AND block.blocker_id=bundle.teacher_id)))`, query.Locale, identifier, query.ViewerID)
	if err != nil {
		return Bundle{}, fmt.Errorf("query bundle: %w", err)
	}
	defer rows.Close()
	if !rows.Next() {
		return Bundle{}, ErrNotFound
	}
	bundle, _, err := repository.scanBundle(rows)
	if err != nil {
		return Bundle{}, err
	}
	bundle.Courses, err = repository.listCourses(ctx, bundle.internalID, query.Locale)
	if err != nil {
		return Bundle{}, err
	}
	return bundle, nil
}

const bundleSelect = `
SELECT bundle.id::text,bundle.slug,COALESCE(translation.title,''),COALESCE(translation.summary,''),
       COALESCE(translation.description,''),COALESCE(translation.seo_description,''),COALESCE(bundle.thumbnail,''),
       COALESCE(bundle.cover_image,''),COALESCE(bundle.demo_video,''),COALESCE(bundle.demo_video_source,''),
       bundle.price_minor,bundle.currency,bundle.certificate_enabled,bundle.subscription_enabled,bundle.access_days,bundle.points,
       teacher.id::text,teacher.display_name,COALESCE(teacher.username::text,''),COALESCE(teacher_profile.avatar_path,''),
       COALESCE(category.id::text,''),COALESCE(category.slug,''),COALESCE(category_translation.title,''),
       (SELECT count(*)::int FROM learning.bundle_courses value JOIN learning.courses course ON course.id=value.course_id WHERE value.bundle_id=bundle.id AND course.status='active' AND course.deleted_at IS NULL AND NOT course.is_private AND NOT course.only_for_students),
       (SELECT COALESCE(sum(course.duration_minutes),0)::int FROM learning.bundle_courses value JOIN learning.courses course ON course.id=value.course_id WHERE value.bundle_id=bundle.id AND course.status='active' AND course.deleted_at IS NULL AND NOT course.is_private AND NOT course.only_for_students),
       (SELECT COALESCE(sum(course.price_minor),0)::bigint FROM learning.bundle_courses value JOIN learning.courses course ON course.id=value.course_id WHERE value.bundle_id=bundle.id AND course.status='active' AND course.deleted_at IS NULL AND NOT course.is_private AND NOT course.only_for_students),
       bundle.created_at,bundle.updated_at,count(*) OVER()
FROM learning.bundles bundle
JOIN identity.accounts teacher ON teacher.id=bundle.teacher_id
LEFT JOIN identity.account_profiles teacher_profile ON teacher_profile.account_id=teacher.id
LEFT JOIN learning.categories category ON category.id=bundle.category_id
LEFT JOIN LATERAL (SELECT value.title,value.summary,value.description,value.seo_description FROM learning.bundle_translations value WHERE value.bundle_id=bundle.id ORDER BY (value.locale=$1) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true
LEFT JOIN LATERAL (SELECT value.title FROM learning.category_translations value WHERE value.category_id=category.id ORDER BY (value.locale=$1) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) category_translation ON true`

func (repository *PostgresRepository) scanBundle(row pgx.Row) (Bundle, int, error) {
	var bundle Bundle
	var categoryID, categorySlug, categoryTitle string
	var total int
	if err := row.Scan(&bundle.internalID, &bundle.Slug, &bundle.Title, &bundle.Summary, &bundle.Description, &bundle.SEODescription,
		&bundle.Thumbnail, &bundle.CoverImage, &bundle.DemoVideo, &bundle.DemoVideoSource,
		&bundle.PriceMinor, &bundle.Currency, &bundle.Certificate, &bundle.Subscription, &bundle.AccessDays, &bundle.Points,
		&bundle.Teacher.PublicID, &bundle.Teacher.DisplayName, &bundle.Teacher.Username, &bundle.Teacher.Avatar,
		&categoryID, &categorySlug, &categoryTitle, &bundle.Metrics.Courses, &bundle.Metrics.DurationMinutes,
		&bundle.CoursesPriceMinor, &bundle.CreatedAt, &bundle.UpdatedAt, &total); err != nil {
		return Bundle{}, 0, fmt.Errorf("scan bundle: %w", err)
	}
	bundle.PublicID = bundle.internalID
	bundle.CanonicalPath = "/bundles/" + bundle.Slug
	bundle.Courses = []Course{}
	if categoryID != "" {
		bundle.Category = &Category{PublicID: categoryID, Slug: categorySlug, Title: categoryTitle}
	}
	return bundle, total, nil
}

func (repository *PostgresRepository) listCourses(ctx context.Context, bundleID, locale string) ([]Course, error) {
	rows, err := repository.pool.Query(ctx, `
SELECT course.id::text,course.slug,COALESCE(translation.title,''),COALESCE(translation.summary,''),COALESCE(course.thumbnail,''),
       course.duration_minutes,course.price_minor,course.currency,value.display_order
FROM learning.bundle_courses value JOIN learning.courses course ON course.id=value.course_id
LEFT JOIN LATERAL (SELECT item.title,item.summary FROM learning.course_translations item WHERE item.course_id=course.id ORDER BY (item.locale=$2) DESC,(item.locale='fr') DESC,(item.locale='en') DESC,item.locale LIMIT 1) translation ON true
WHERE value.bundle_id=$1::uuid AND course.status='active' AND course.deleted_at IS NULL AND NOT course.is_private AND NOT course.only_for_students
ORDER BY value.display_order,value.id`, bundleID, normalizeLocale(locale))
	if err != nil {
		return nil, fmt.Errorf("query bundle courses: %w", err)
	}
	defer rows.Close()
	items := []Course{}
	for rows.Next() {
		var item Course
		if err := rows.Scan(&item.PublicID, &item.Slug, &item.Title, &item.Summary, &item.Thumbnail, &item.DurationMinutes, &item.PriceMinor, &item.Currency, &item.DisplayOrder); err != nil {
			return nil, fmt.Errorf("scan bundle course: %w", err)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func buildWhere(query Query) (string, []any) {
	arguments := []any{query.Locale, query.ViewerID}
	clauses := []string{"bundle.status='active'", "NOT bundle.is_private", "NOT bundle.only_for_students", "bundle.deleted_at IS NULL", "teacher.status='active'", "teacher.deleted_at IS NULL", `($2::text='' OR NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE (block.blocker_id=NULLIF($2,'')::uuid AND block.blocked_id=bundle.teacher_id) OR (block.blocked_id=NULLIF($2,'')::uuid AND block.blocker_id=bundle.teacher_id)))`}
	add := func(value any) string {
		arguments = append(arguments, value)
		return "$" + strconv.Itoa(len(arguments))
	}
	if query.Search != "" {
		placeholder := add("%" + escapeLike(query.Search) + "%")
		clauses = append(clauses, `(COALESCE(translation.title,'') ILIKE `+placeholder+` ESCAPE '\' OR COALESCE(translation.summary,'') ILIKE `+placeholder+` ESCAPE '\' OR COALESCE(translation.description,'') ILIKE `+placeholder+` ESCAPE '\' OR teacher.display_name ILIKE `+placeholder+` ESCAPE '\' OR EXISTS(SELECT 1 FROM learning.bundle_courses value JOIN learning.courses course ON course.id=value.course_id JOIN learning.course_translations course_translation ON course_translation.course_id=course.id WHERE value.bundle_id=bundle.id AND course_translation.title ILIKE `+placeholder+` ESCAPE '\'))`)
	}
	if query.Category != "" {
		placeholder := add(query.Category)
		clauses = append(clauses, `(category.slug=`+placeholder+` OR category.id::text=`+placeholder+`)`)
	}
	switch query.Pricing {
	case "free":
		clauses = append(clauses, "bundle.price_minor=0")
	case "paid":
		clauses = append(clauses, "bundle.price_minor>0")
	}
	if query.Certificate {
		clauses = append(clauses, "bundle.certificate_enabled")
	}
	return strings.Join(clauses, " AND "), arguments
}

func normalizeQuery(query Query) Query {
	query.Search = strings.TrimSpace(query.Search)
	query.Category = strings.TrimSpace(query.Category)
	query.Pricing = strings.ToLower(strings.TrimSpace(query.Pricing))
	query.Locale = normalizeLocale(query.Locale)
	query.ViewerID = strings.TrimSpace(query.ViewerID)
	switch query.Sort {
	case "title", "price_asc", "price_desc":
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
	value = strings.ToLower(strings.TrimSpace(strings.Split(value, ",")[0]))
	if index := strings.IndexAny(value, "-_"); index > 0 {
		value = value[:index]
	}
	if len(value) < 2 || len(value) > 12 {
		return "fr"
	}
	return value
}

func escapeLike(value string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(value)
}

func pagination(page, perPage, total int) PageMeta {
	lastPage := 1
	if total > 0 {
		lastPage = int(math.Ceil(float64(total) / float64(perPage)))
	}
	return PageMeta{CurrentPage: page, PerPage: perPage, Total: total, LastPage: lastPage}
}
