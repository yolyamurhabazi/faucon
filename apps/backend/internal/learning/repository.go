package learning

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (repository *PostgresRepository) List(ctx context.Context, query CatalogQuery) (CatalogPage, error) {
	query = normalizeCatalogQuery(query)
	where, arguments := buildCatalogWhere(query, []any{query.Locale})
	order := catalogOrder(query)
	offset := (query.Page - 1) * query.PerPage
	arguments = append(arguments, query.PerPage, offset)
	limitPlaceholder := "$" + strconv.Itoa(len(arguments)-1)
	offsetPlaceholder := "$" + strconv.Itoa(len(arguments))

	rows, err := repository.pool.Query(ctx, courseSelectSQL()+`
WHERE `+where+`
ORDER BY `+order+`
LIMIT `+limitPlaceholder+` OFFSET `+offsetPlaceholder, arguments...)
	if err != nil {
		return CatalogPage{}, fmt.Errorf("query course catalogue: %w", err)
	}
	defer rows.Close()

	items := make([]Course, 0, query.PerPage)
	total := 0
	for rows.Next() {
		course, rowTotal, err := scanCourse(rows)
		if err != nil {
			return CatalogPage{}, err
		}
		total = rowTotal
		items = append(items, course)
	}
	if err := rows.Err(); err != nil {
		return CatalogPage{}, fmt.Errorf("iterate course catalogue: %w", err)
	}
	lastPage := 1
	if total > 0 {
		lastPage = int(math.Ceil(float64(total) / float64(query.PerPage)))
	}
	return CatalogPage{Items: items, Page: PageMetadata{
		CurrentPage: query.Page, LastPage: lastPage, PerPage: query.PerPage, Total: total,
	}}, nil
}

func (repository *PostgresRepository) FindPublic(ctx context.Context, identifier, locale string) (Course, error) {
	locale = normalizeLocale(locale)
	row := repository.pool.QueryRow(ctx, courseSelectSQL()+`
WHERE `+publicCourseWhere()+` AND (course.id::text = $2 OR course.slug = $2)
LIMIT 1`, locale, strings.TrimSpace(identifier))
	course, _, err := scanCourse(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Course{}, ErrNotFound
	}
	if err != nil {
		return Course{}, err
	}
	chapters, err := repository.chapters(ctx, course.PublicID, locale)
	if err != nil {
		return Course{}, err
	}
	course.Chapters = chapters
	prerequisites, err := repository.coursePrerequisites(ctx, course.PublicID, locale)
	if err != nil {
		return Course{}, err
	}
	course.Prerequisites = prerequisites
	return course, nil
}

func (repository *PostgresRepository) coursePrerequisites(ctx context.Context, courseID, locale string) ([]CoursePrerequisite, error) {
	rows, err := repository.pool.Query(ctx, `
SELECT prerequisite.id::text, prerequisite.slug, COALESCE(translation.title, ''),
       relation.required, '/course/' || prerequisite.slug
FROM learning.course_prerequisites relation
JOIN learning.courses prerequisite ON prerequisite.id = relation.prerequisite_course_id
LEFT JOIN LATERAL (`+localizedCourseTranslationSQL("prerequisite.id", "$2")+`) translation ON true
WHERE relation.course_id = $1::uuid
  AND prerequisite.deleted_at IS NULL AND prerequisite.status = 'active'
ORDER BY relation.required DESC, relation.display_order, relation.id`, courseID, locale)
	if err != nil {
		return nil, fmt.Errorf("query course prerequisites: %w", err)
	}
	defer rows.Close()
	items := make([]CoursePrerequisite, 0)
	for rows.Next() {
		var item CoursePrerequisite
		if err := rows.Scan(&item.PublicID, &item.Slug, &item.Title, &item.Required, &item.CanonicalPath); err != nil {
			return nil, fmt.Errorf("scan course prerequisite: %w", err)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (repository *PostgresRepository) Categories(ctx context.Context, locale string) ([]Category, error) {
	rows, err := repository.pool.Query(ctx, `
SELECT category.id::text, category.slug, COALESCE(translation.title, ''),
       COALESCE(translation.subtitle, ''), COALESCE(category.cover_image, ''),
       count(course.id)::int
FROM learning.categories category
LEFT JOIN LATERAL (`+localizedCategoryTranslationSQL("category.id", "$1")+`) translation ON true
LEFT JOIN learning.courses course ON course.category_id = category.id AND `+publicCourseWhere()+`
WHERE category.enabled
GROUP BY category.id, translation.title, translation.subtitle
ORDER BY category.display_order, lower(COALESCE(translation.title, '')), category.id`, normalizeLocale(locale))
	if err != nil {
		return nil, fmt.Errorf("query course categories: %w", err)
	}
	defer rows.Close()
	items := make([]Category, 0)
	for rows.Next() {
		var category Category
		if err := rows.Scan(&category.PublicID, &category.Slug, &category.Title, &category.Subtitle, &category.CoverImage, &category.CourseCount); err != nil {
			return nil, fmt.Errorf("scan course category: %w", err)
		}
		items = append(items, category)
	}
	return items, rows.Err()
}

func (repository *PostgresRepository) chapters(ctx context.Context, courseID, locale string) ([]Chapter, error) {
	rows, err := repository.pool.Query(ctx, `
SELECT chapter.id::text, COALESCE(translation.title, ''), chapter.display_order,
       chapter.require_all_contents,
       COALESCE(jsonb_agg(jsonb_build_object(
           'public_id', item.id::text,
           'type', item.item_type,
           'display_order', item.display_order
       ) ORDER BY item.display_order, item.id) FILTER (WHERE item.id IS NOT NULL), '[]'::jsonb)
FROM learning.chapters chapter
LEFT JOIN LATERAL (`+localizedChapterTranslationSQL("chapter.id", "$2")+`) translation ON true
LEFT JOIN learning.chapter_items item ON item.chapter_id = chapter.id
WHERE chapter.course_id = $1::uuid AND chapter.status = 'active'
GROUP BY chapter.id, translation.title
ORDER BY chapter.display_order, chapter.id`, courseID, locale)
	if err != nil {
		return nil, fmt.Errorf("query course chapters: %w", err)
	}
	defer rows.Close()
	chapters := make([]Chapter, 0)
	for rows.Next() {
		var chapter Chapter
		var itemsJSON []byte
		if err := rows.Scan(&chapter.PublicID, &chapter.Title, &chapter.DisplayOrder, &chapter.RequireAllContent, &itemsJSON); err != nil {
			return nil, fmt.Errorf("scan course chapter: %w", err)
		}
		if err := decodeChapterItems(itemsJSON, &chapter.Items); err != nil {
			return nil, err
		}
		chapters = append(chapters, chapter)
	}
	return chapters, rows.Err()
}

func courseSelectSQL() string {
	return `
SELECT course.id::text, course.slug, course.type,
       COALESCE(translation.title, ''), COALESCE(translation.summary, ''),
       COALESCE(translation.description, ''), COALESCE(translation.seo_description, ''),
       COALESCE(course.thumbnail, ''), COALESCE(course.cover_image, ''),
       COALESCE(course.duration_minutes, 0), course.capacity, course.starts_at,
       course.price_minor, course.currency::text, course.certificate_enabled,
       course.support_enabled, course.forum_enabled, course.downloadable,
       teacher.id::text, teacher.display_name, COALESCE(teacher.username::text, ''),
       COALESCE(category.id::text, ''), COALESCE(category.slug, ''), COALESCE(category_translation.title, ''),
       COALESCE(category_translation.subtitle, ''), COALESCE(category.cover_image, ''),
       COALESCE(chapter_counts.total, 0), COALESCE(item_counts.total, 0), course.sales_count,
       course.created_at, course.updated_at, '/course/' || course.slug,
       count(*) OVER ()
FROM learning.courses course
JOIN identity.accounts teacher ON teacher.id = course.teacher_id
LEFT JOIN learning.categories category ON category.id = course.category_id
LEFT JOIN LATERAL (` + localizedCourseTranslationSQL("course.id", "$1") + `) translation ON true
LEFT JOIN LATERAL (` + localizedCategoryTranslationSQL("category.id", "$1") + `) category_translation ON category.id IS NOT NULL
LEFT JOIN LATERAL (
    SELECT count(*)::int AS total FROM learning.chapters chapter
    WHERE chapter.course_id = course.id AND chapter.status = 'active'
) chapter_counts ON true
LEFT JOIN LATERAL (
    SELECT count(*)::int AS total
    FROM learning.chapter_items item JOIN learning.chapters chapter ON chapter.id = item.chapter_id
    WHERE chapter.course_id = course.id AND chapter.status = 'active'
) item_counts ON true`
}

type rowScanner interface {
	Scan(...any) error
}

func scanCourse(row rowScanner) (Course, int, error) {
	var course Course
	var categoryID, categorySlug, categoryTitle, categorySubtitle, categoryCover string
	var total int
	if err := row.Scan(
		&course.PublicID, &course.Slug, &course.Type, &course.Title, &course.Summary,
		&course.Description, &course.SEODescription, &course.Thumbnail, &course.CoverImage,
		&course.DurationMinutes, &course.Capacity, &course.StartsAt, &course.PriceMinor,
		&course.Currency, &course.Certificate, &course.Support, &course.Forum, &course.Downloadable,
		&course.Teacher.PublicID, &course.Teacher.DisplayName, &course.Teacher.Username,
		&categoryID, &categorySlug, &categoryTitle, &categorySubtitle, &categoryCover,
		&course.Counters.Chapters, &course.Counters.Items, &course.Counters.Sales,
		&course.CreatedAt, &course.UpdatedAt, &course.CanonicalPath, &total,
	); err != nil {
		return Course{}, 0, err
	}
	if categoryID != "" {
		course.Category = &Category{PublicID: categoryID, Slug: categorySlug, Title: categoryTitle, Subtitle: categorySubtitle, CoverImage: categoryCover}
	}
	return course, total, nil
}

func publicCourseWhere() string {
	return `course.deleted_at IS NULL AND course.status = 'active'
AND NOT course.is_private AND NOT course.only_for_students`
}

func buildCatalogWhere(query CatalogQuery, arguments []any) (string, []any) {
	conditions := []string{publicCourseWhere()}
	add := func(value any, expression string) {
		arguments = append(arguments, value)
		conditions = append(conditions, fmt.Sprintf(expression, len(arguments)))
	}
	if query.Search != "" {
		pattern := "%" + escapeLike(query.Search) + "%"
		arguments = append(arguments, pattern)
		placeholder := "$" + strconv.Itoa(len(arguments))
		conditions = append(conditions, `(translation.title ILIKE `+placeholder+` ESCAPE E'\\'
OR translation.summary ILIKE `+placeholder+` ESCAPE E'\\'
OR translation.description ILIKE `+placeholder+` ESCAPE E'\\'
OR teacher.display_name ILIKE `+placeholder+` ESCAPE E'\\'
OR category_translation.title ILIKE `+placeholder+` ESCAPE E'\\')`)
	}
	if query.Category != "" {
		arguments = append(arguments, query.Category)
		placeholder := "$" + strconv.Itoa(len(arguments))
		conditions = append(conditions, `category.id IN (
WITH RECURSIVE selected_categories AS (
    SELECT selected.id
    FROM learning.categories selected
    WHERE selected.enabled AND (selected.slug = `+placeholder+` OR selected.id::text = `+placeholder+`)
    UNION ALL
    SELECT child.id
    FROM learning.categories child
    JOIN selected_categories parent ON child.parent_id = parent.id
    WHERE child.enabled
)
SELECT id FROM selected_categories
)`)
	}
	if query.Type != "" {
		add(query.Type, `course.type = $%d`)
	}
	switch query.Pricing {
	case "free":
		conditions = append(conditions, "course.price_minor = 0")
	case "paid":
		conditions = append(conditions, "course.price_minor > 0")
	}
	return strings.Join(conditions, " AND "), arguments
}

func catalogOrder(query CatalogQuery) string {
	switch query.Sort {
	case "title":
		return "lower(COALESCE(translation.title, '')) ASC, course.id ASC"
	case "price_low":
		return "course.price_minor ASC, course.created_at DESC, course.id DESC"
	case "price_high":
		return "course.price_minor DESC, course.created_at DESC, course.id DESC"
	case "oldest":
		return "course.created_at ASC, course.id ASC"
	}
	return "course.created_at DESC, course.id DESC"
}

func localizedCourseTranslationSQL(courseExpression, localePlaceholder string) string {
	return localizedTranslationSQL("learning.course_translations", "course_id", courseExpression, localePlaceholder, "title, summary, description, seo_description")
}

func localizedCategoryTranslationSQL(categoryExpression, localePlaceholder string) string {
	return localizedTranslationSQL("learning.category_translations", "category_id", categoryExpression, localePlaceholder, "title, subtitle")
}

func localizedChapterTranslationSQL(chapterExpression, localePlaceholder string) string {
	return localizedTranslationSQL("learning.chapter_translations", "chapter_id", chapterExpression, localePlaceholder, "title")
}

func localizedTranslationSQL(table, foreignKey, idExpression, localePlaceholder, columns string) string {
	return `SELECT ` + columns + ` FROM ` + table + ` value
WHERE value.` + foreignKey + ` = ` + idExpression + `
ORDER BY CASE
    WHEN value.locale = ` + localePlaceholder + ` THEN 0
    WHEN value.locale = split_part(` + localePlaceholder + `, '-', 1) THEN 1
    WHEN value.locale = 'fr' THEN 2
    WHEN value.locale = 'en' THEN 3
    ELSE 4 END, value.locale
LIMIT 1`
}

func normalizeCatalogQuery(query CatalogQuery) CatalogQuery {
	query.Locale = normalizeLocale(query.Locale)
	query.Search = strings.TrimSpace(query.Search)
	query.Category = strings.TrimSpace(query.Category)
	query.Type = strings.TrimSpace(query.Type)
	query.Pricing = strings.TrimSpace(query.Pricing)
	query.Sort = strings.TrimSpace(query.Sort)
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

func normalizeLocale(locale string) string {
	locale = strings.ToLower(strings.TrimSpace(locale))
	if locale == "" || len(locale) > 12 {
		return "fr"
	}
	return locale
}

func escapeLike(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `%`, `\%`)
	return strings.ReplaceAll(value, `_`, `\_`)
}
