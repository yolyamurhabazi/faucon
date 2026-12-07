package community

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
	order := "post.created_at DESC,post.id DESC"
	switch query.Sort {
	case "title":
		order = "translation.title,post.id"
	case "popular":
		order = "post.view_count DESC,post.created_at DESC,post.id DESC"
	}
	offset := (query.Page - 1) * query.PerPage
	arguments = append(arguments, query.PerPage, offset)
	rows, err := repository.pool.Query(ctx, postSelect+" WHERE "+where+" ORDER BY "+order+" LIMIT $"+strconv.Itoa(len(arguments)-1)+" OFFSET $"+strconv.Itoa(len(arguments)), arguments...)
	if err != nil {
		return Page{}, fmt.Errorf("query blog posts: %w", err)
	}
	defer rows.Close()
	items := make([]Post, 0, query.PerPage)
	total := 0
	for rows.Next() {
		item, count, err := repository.scanPost(rows)
		if err != nil {
			return Page{}, err
		}
		total = count
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return Page{}, fmt.Errorf("iterate blog posts: %w", err)
	}
	return Page{Items: items, Page: pagination(query.Page, query.PerPage, total)}, nil
}

func (repository *PostgresRepository) Find(ctx context.Context, identifier, locale, viewerID string) (Post, error) {
	locale = normalizeLocale(locale)
	rows, err := repository.pool.Query(ctx, postSelect+` WHERE (post.id::text=$2 OR post.slug=$2)
AND post.status='published' AND post.deleted_at IS NULL
AND author.status='active' AND author.deleted_at IS NULL
AND (NOT author.banned OR author.banned_from IS NOT NULL AND author.banned_from>CURRENT_TIMESTAMP OR author.banned_until IS NOT NULL AND author.banned_until<=CURRENT_TIMESTAMP)
AND ($3::text='' OR NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE
    (block.blocker_id=NULLIF($3,'')::uuid AND block.blocked_id=post.author_id) OR
    (block.blocked_id=NULLIF($3,'')::uuid AND block.blocker_id=post.author_id)))`, locale, identifier, strings.TrimSpace(viewerID))
	if err != nil {
		return Post{}, fmt.Errorf("query blog post: %w", err)
	}
	defer rows.Close()
	if !rows.Next() {
		return Post{}, ErrNotFound
	}
	post, _, err := repository.scanPost(rows)
	if err != nil {
		return Post{}, err
	}
	post.Related, err = repository.related(ctx, post.internalID, locale, viewerID)
	if err != nil {
		return Post{}, err
	}
	return post, nil
}

func (repository *PostgresRepository) Categories(ctx context.Context, locale, viewerID string) ([]Category, error) {
	rows, err := repository.pool.Query(ctx, `
SELECT category.id::text,category.slug,COALESCE(translation.title,''),COALESCE(translation.subtitle,''),
       COALESCE(category.cover_image,''),COALESCE(featured.thumbnail,''),featured.id IS NOT NULL,
       count(post.id)::int
FROM community.blog_categories category
LEFT JOIN LATERAL(SELECT value.title,value.subtitle FROM community.blog_category_translations value WHERE value.category_id=category.id
    ORDER BY (value.locale=$1) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true
LEFT JOIN community.blog_featured_categories featured ON featured.category_id=category.id
LEFT JOIN community.blog_posts post ON post.category_id=category.id AND post.status='published' AND post.deleted_at IS NULL
    AND EXISTS(SELECT 1 FROM identity.accounts author WHERE author.id=post.author_id AND author.status='active' AND author.deleted_at IS NULL
      AND (NOT author.banned OR author.banned_from IS NOT NULL AND author.banned_from>CURRENT_TIMESTAMP OR author.banned_until IS NOT NULL AND author.banned_until<=CURRENT_TIMESTAMP)
      AND ($2::text='' OR NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE
        (block.blocker_id=NULLIF($2,'')::uuid AND block.blocked_id=author.id) OR
        (block.blocked_id=NULLIF($2,'')::uuid AND block.blocker_id=author.id))))
GROUP BY category.id,translation.title,translation.subtitle,featured.id,featured.thumbnail,featured.display_order
ORDER BY (featured.id IS NOT NULL) DESC,featured.display_order,translation.title,category.id`, normalizeLocale(locale), strings.TrimSpace(viewerID))
	if err != nil {
		return nil, fmt.Errorf("query blog categories: %w", err)
	}
	defer rows.Close()
	items := []Category{}
	for rows.Next() {
		var item Category
		if err := rows.Scan(&item.PublicID, &item.Slug, &item.Title, &item.Subtitle, &item.Cover, &item.Thumbnail, &item.Featured, &item.Posts); err != nil {
			return nil, fmt.Errorf("scan blog category: %w", err)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

const postSelect = `
SELECT post.id::text,post.slug,COALESCE(translation.title,''),COALESCE(translation.subtitle,''),
       COALESCE(translation.description,''),COALESCE(translation.meta_description,''),COALESCE(translation.content,''),
       COALESCE(post.image,''),post.comments_enabled,post.view_count,COALESCE(post.study_time_minutes,0),0::int,
       author.id::text,COALESCE(author.username::text,''),author.display_name,COALESCE(author_profile.avatar_path,''),COALESCE(author_profile.headline,''),
       COALESCE(category.id::text,''),COALESCE(category.slug,''),COALESCE(category_translation.title,''),COALESCE(category_translation.subtitle,''),COALESCE(category.cover_image,''),
       post.created_at,post.updated_at,count(*) OVER()
FROM community.blog_posts post
JOIN identity.accounts author ON author.id=post.author_id
LEFT JOIN identity.account_profiles author_profile ON author_profile.account_id=author.id
LEFT JOIN community.blog_categories category ON category.id=post.category_id
LEFT JOIN LATERAL(SELECT value.title,value.subtitle,value.description,value.meta_description,value.content FROM community.blog_post_translations value
    WHERE value.post_id=post.id ORDER BY (value.locale=$1) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) translation ON true
LEFT JOIN LATERAL(SELECT value.title,value.subtitle FROM community.blog_category_translations value
    WHERE value.category_id=category.id ORDER BY (value.locale=$1) DESC,(value.locale='fr') DESC,(value.locale='en') DESC,value.locale LIMIT 1) category_translation ON true`

func (repository *PostgresRepository) scanPost(row pgx.Row) (Post, int, error) {
	var post Post
	var categoryID, categorySlug, categoryTitle, categorySubtitle, categoryCover string
	var total int
	if err := row.Scan(&post.internalID, &post.Slug, &post.Title, &post.Subtitle, &post.Description, &post.MetaDescription,
		&post.Content, &post.Image, &post.CommentsEnabled, &post.Metrics.Views, &post.Metrics.ReadingTime, &post.Metrics.Comments,
		&post.Author.PublicID, &post.Author.Username, &post.Author.DisplayName, &post.Author.Avatar, &post.Author.Headline,
		&categoryID, &categorySlug, &categoryTitle, &categorySubtitle, &categoryCover,
		&post.CreatedAt, &post.UpdatedAt, &total); err != nil {
		return Post{}, 0, fmt.Errorf("scan blog post: %w", err)
	}
	post.PublicID = post.internalID
	post.CanonicalPath = "/blog/" + post.Slug
	post.Related = []Post{}
	if categoryID != "" {
		post.Category = &Category{PublicID: categoryID, Slug: categorySlug, Title: categoryTitle, Subtitle: categorySubtitle, Cover: categoryCover}
	}
	return post, total, nil
}

func (repository *PostgresRepository) related(ctx context.Context, postID, locale, viewerID string) ([]Post, error) {
	rows, err := repository.pool.Query(ctx, postSelect+` JOIN community.blog_related_posts relation ON relation.related_post_id=post.id
WHERE relation.post_id=$2::uuid AND post.status='published' AND post.deleted_at IS NULL
AND author.status='active' AND author.deleted_at IS NULL
AND (NOT author.banned OR author.banned_from IS NOT NULL AND author.banned_from>CURRENT_TIMESTAMP OR author.banned_until IS NOT NULL AND author.banned_until<=CURRENT_TIMESTAMP)
AND ($3::text='' OR NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE
    (block.blocker_id=NULLIF($3,'')::uuid AND block.blocked_id=post.author_id) OR
    (block.blocked_id=NULLIF($3,'')::uuid AND block.blocker_id=post.author_id)))
ORDER BY relation.display_order,relation.id LIMIT 6`, normalizeLocale(locale), postID, strings.TrimSpace(viewerID))
	if err != nil {
		return nil, fmt.Errorf("query related blog posts: %w", err)
	}
	defer rows.Close()
	items := []Post{}
	for rows.Next() {
		item, _, err := repository.scanPost(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func buildWhere(query Query) (string, []any) {
	arguments := []any{query.Locale, query.ViewerID}
	clauses := []string{"post.status='published'", "post.deleted_at IS NULL", "author.status='active'", "author.deleted_at IS NULL", `(NOT author.banned OR author.banned_from IS NOT NULL AND author.banned_from>CURRENT_TIMESTAMP OR author.banned_until IS NOT NULL AND author.banned_until<=CURRENT_TIMESTAMP)`, `($2::text='' OR NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE (block.blocker_id=NULLIF($2,'')::uuid AND block.blocked_id=post.author_id) OR (block.blocked_id=NULLIF($2,'')::uuid AND block.blocker_id=post.author_id)))`}
	add := func(value any) string {
		arguments = append(arguments, value)
		return "$" + strconv.Itoa(len(arguments))
	}
	if query.Search != "" {
		placeholder := add("%" + escapeLike(query.Search) + "%")
		clauses = append(clauses, `(COALESCE(translation.title,'') ILIKE `+placeholder+` ESCAPE '\' OR COALESCE(translation.subtitle,'') ILIKE `+placeholder+` ESCAPE '\' OR COALESCE(translation.description,'') ILIKE `+placeholder+` ESCAPE '\' OR COALESCE(translation.content,'') ILIKE `+placeholder+` ESCAPE '\' OR author.display_name ILIKE `+placeholder+` ESCAPE '\' OR COALESCE(category_translation.title,'') ILIKE `+placeholder+` ESCAPE '\')`)
	}
	if query.Category != "" {
		placeholder := add(query.Category)
		clauses = append(clauses, `(category.slug=`+placeholder+` OR category.id::text=`+placeholder+`)`)
	}
	if query.Author != "" {
		placeholder := add(query.Author)
		clauses = append(clauses, `(author.username::text=`+placeholder+` OR author.id::text=`+placeholder+`)`)
	}
	return strings.Join(clauses, " AND "), arguments
}

func normalizeQuery(query Query) Query {
	query.Search = strings.TrimSpace(query.Search)
	query.Category = strings.TrimSpace(query.Category)
	query.Author = strings.TrimSpace(query.Author)
	query.Locale = normalizeLocale(query.Locale)
	query.ViewerID = strings.TrimSpace(query.ViewerID)
	switch query.Sort {
	case "title", "popular":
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
