package forums

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const topicSelect = `SELECT topic.id::text,topic.slug,topic.title,topic.description,COALESCE(topic.cover,''),topic.is_pinned,topic.is_closed,
       author.id::text,COALESCE(author.username,''),author.display_name,COALESCE(author_profile.avatar_path,''),
       forum.id::text,forum.slug,COALESCE(forum_translation.title,forum.slug),COALESCE(forum_translation.description,''),
       COALESCE(forum.icon,''),COALESCE(forum.cover,''),forum.is_closed,
       metrics.posts,topic.likes_count,topic.views_count,metrics.participants,
       EXISTS(SELECT 1 FROM community.forum_topic_likes liked WHERE liked.topic_id=topic.id AND liked.account_id=NULLIF($1::text,'')::uuid),
       EXISTS(SELECT 1 FROM community.forum_topic_bookmarks bookmark WHERE bookmark.topic_id=topic.id AND bookmark.account_id=NULLIF($1::text,'')::uuid),
       COALESCE(topic.creator_id=NULLIF($1::text,'')::uuid,false),topic.created_at,topic.updated_at,count(*) OVER ()
FROM community.forum_topics topic
JOIN community.forums forum ON forum.id=topic.forum_id
JOIN identity.accounts author ON author.id=topic.creator_id AND author.status='active' AND author.deleted_at IS NULL AND (NOT author.banned OR author.banned_from IS NOT NULL AND author.banned_from>CURRENT_TIMESTAMP OR author.banned_until IS NOT NULL AND author.banned_until<=CURRENT_TIMESTAMP)
LEFT JOIN identity.account_profiles author_profile ON author_profile.account_id=author.id
LEFT JOIN LATERAL (
    SELECT translation.title,translation.description FROM community.forum_translations translation
    WHERE translation.forum_id=forum.id ORDER BY (translation.locale=$2) DESC,(translation.locale='fr') DESC,translation.locale LIMIT 1
) forum_translation ON true
LEFT JOIN LATERAL (
    SELECT count(*)::int posts,count(DISTINCT post.author_id)::int participants
    FROM community.forum_topic_posts post
    JOIN identity.accounts post_author ON post_author.id=post.author_id AND post_author.status='active' AND post_author.deleted_at IS NULL AND (NOT post_author.banned OR post_author.banned_from IS NOT NULL AND post_author.banned_from>CURRENT_TIMESTAMP OR post_author.banned_until IS NOT NULL AND post_author.banned_until<=CURRENT_TIMESTAMP)
    WHERE post.topic_id=topic.id AND post.deleted_at IS NULL
      AND ($1::text='' OR NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE
           (block.blocker_id=NULLIF($1::text,'')::uuid AND block.blocked_id=post.author_id) OR
           (block.blocked_id=NULLIF($1::text,'')::uuid AND block.blocker_id=post.author_id)))
) metrics ON true`

type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (repository *PostgresRepository) Home(ctx context.Context, locale, viewerID string) (Home, error) {
	locale = normalizeLocale(locale)
	rows, err := repository.pool.Query(ctx, `SELECT forum.id::text,forum.slug,COALESCE(translation.title,forum.slug),COALESCE(translation.description,''),
       COALESCE(forum.icon,''),COALESCE(forum.cover,''),forum.is_closed,COALESCE(forum.parent_id::text,''),
       metrics.topics,metrics.posts
FROM community.forums forum
LEFT JOIN LATERAL (
    SELECT localized.title,localized.description FROM community.forum_translations localized
    WHERE localized.forum_id=forum.id ORDER BY (localized.locale=$1) DESC,(localized.locale='fr') DESC,localized.locale LIMIT 1
) translation ON true
LEFT JOIN LATERAL (
    SELECT count(DISTINCT topic.id)::int topics,count(post.id)::int posts
    FROM community.forum_topics topic
    JOIN identity.accounts creator ON creator.id=topic.creator_id AND creator.status='active' AND creator.deleted_at IS NULL AND (NOT creator.banned OR creator.banned_from IS NOT NULL AND creator.banned_from>CURRENT_TIMESTAMP OR creator.banned_until IS NOT NULL AND creator.banned_until<=CURRENT_TIMESTAMP)
    LEFT JOIN community.forum_topic_posts post ON post.topic_id=topic.id AND post.deleted_at IS NULL
    WHERE topic.forum_id=forum.id AND topic.deleted_at IS NULL AND (NOT topic.is_private OR topic.creator_id=NULLIF($2::text,'')::uuid)
      AND ($2::text='' OR NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE
           (block.blocker_id=NULLIF($2::text,'')::uuid AND block.blocked_id=topic.creator_id) OR
           (block.blocked_id=NULLIF($2::text,'')::uuid AND block.blocker_id=topic.creator_id)))
) metrics ON true
WHERE `+forumVisibility("forum", "$2")+`
ORDER BY forum.display_order,forum.slug`, locale, viewerID)
	if err != nil {
		return Home{}, fmt.Errorf("query forums: %w", err)
	}
	defer rows.Close()
	all := make([]Forum, 0)
	parents := make([]string, 0)
	for rows.Next() {
		var forum Forum
		var parent string
		if err := rows.Scan(&forum.PublicID, &forum.Slug, &forum.Title, &forum.Description, &forum.Icon, &forum.Cover,
			&forum.Closed, &parent, &forum.Metrics.Topics, &forum.Metrics.Posts); err != nil {
			return Home{}, fmt.Errorf("scan forum: %w", err)
		}
		forum.internalID, forum.Canonical, forum.Subforums = forum.PublicID, "/forums/"+forum.Slug+"/topics", []Forum{}
		all, parents = append(all, forum), append(parents, parent)
	}
	if err := rows.Err(); err != nil {
		return Home{}, fmt.Errorf("iterate forums: %w", err)
	}
	top := make([]Forum, 0)
	children := make(map[string][]Forum)
	for index, forum := range all {
		if parents[index] == "" {
			top = append(top, forum)
		} else {
			children[parents[index]] = append(children[parents[index]], forum)
		}
	}
	for index := range top {
		top[index].Subforums = children[top[index].PublicID]
		if top[index].Subforums == nil {
			top[index].Subforums = []Forum{}
		}
	}
	featured, err := repository.featuredTopics(ctx, locale, viewerID)
	if err != nil {
		return Home{}, err
	}
	var home Home
	home.Forums, home.Featured = top, featured
	for _, forum := range all {
		if len(children[forum.PublicID]) == 0 {
			home.Stats.Forums++
		}
		home.Stats.Topics += forum.Metrics.Topics
		home.Stats.Posts += forum.Metrics.Posts
	}
	return home, nil
}

func (repository *PostgresRepository) featuredTopics(ctx context.Context, locale, viewerID string) ([]Topic, error) {
	rows, err := repository.pool.Query(ctx, topicSelect+`
JOIN community.forum_featured_topics featured ON featured.topic_id=topic.id
WHERE `+topicVisibility("topic", "forum", "$1")+`
ORDER BY featured.display_order,featured.created_at DESC LIMIT 6`, viewerID, locale)
	if err != nil {
		return nil, fmt.Errorf("query featured forum topics: %w", err)
	}
	items, _, err := scanTopics(rows, viewerID)
	return items, err
}

func (repository *PostgresRepository) ListTopics(ctx context.Context, query TopicQuery) (TopicPage, error) {
	query.Locale = normalizeLocale(query.Locale)
	query.Page, query.PerPage = bounded(query.Page, 1, 100000, 1), bounded(query.PerPage, 1, 48, 12)
	arguments := []any{query.ViewerID, query.Locale}
	where := []string{topicVisibility("topic", "forum", "$1")}
	if query.Forum != "" {
		arguments = append(arguments, strings.TrimSpace(query.Forum))
		where = append(where, fmt.Sprintf(`(forum.id::text=$%d OR forum.slug=$%d)`, len(arguments), len(arguments)))
	}
	if query.Search != "" {
		arguments = append(arguments, "%"+escapeLike(strings.TrimSpace(query.Search))+"%")
		index := len(arguments)
		where = append(where, fmt.Sprintf(`(topic.title ILIKE $%d ESCAPE '\' OR topic.description ILIKE $%d ESCAPE '\' OR author.display_name ILIKE $%d ESCAPE '\' OR COALESCE(forum_translation.title,'') ILIKE $%d ESCAPE '\')`, index, index, index, index))
	}
	order := `topic.is_pinned DESC,topic.created_at DESC,topic.id DESC`
	switch query.Sort {
	case "popular":
		order = `topic.is_pinned DESC,(topic.likes_count+topic.views_count+metrics.posts) DESC,topic.created_at DESC,topic.id DESC`
	case "oldest":
		order = `topic.is_pinned DESC,topic.created_at,topic.id`
	}
	arguments = append(arguments, query.PerPage, (query.Page-1)*query.PerPage)
	rows, err := repository.pool.Query(ctx, topicSelect+` WHERE `+strings.Join(where, " AND ")+` ORDER BY `+order+
		fmt.Sprintf(` LIMIT $%d OFFSET $%d`, len(arguments)-1, len(arguments)), arguments...)
	if err != nil {
		return TopicPage{}, fmt.Errorf("query forum topics: %w", err)
	}
	items, total, err := scanTopics(rows, query.ViewerID)
	if err != nil {
		return TopicPage{}, err
	}
	return TopicPage{Items: items, Page: pageMeta(query.Page, query.PerPage, total)}, nil
}

func (repository *PostgresRepository) FindTopic(ctx context.Context, forumIdentifier, topicIdentifier, locale, viewerID string, page, perPage int) (TopicDetail, error) {
	locale, page, perPage = normalizeLocale(locale), bounded(page, 1, 100000, 1), bounded(perPage, 1, 50, 20)
	rows, err := repository.pool.Query(ctx, topicSelect+` WHERE `+topicVisibility("topic", "forum", "$1")+`
  AND (forum.id::text=$3 OR forum.slug=$3) AND (topic.id::text=$4 OR topic.slug=$4) LIMIT 1`, viewerID, locale, forumIdentifier, topicIdentifier)
	if err != nil {
		return TopicDetail{}, fmt.Errorf("query forum topic: %w", err)
	}
	items, _, err := scanTopics(rows, viewerID)
	if err != nil {
		return TopicDetail{}, err
	}
	if len(items) == 0 {
		return TopicDetail{}, ErrTopicNotFound
	}
	topic := items[0]
	postRows, err := repository.pool.Query(ctx, `SELECT post.id::text,COALESCE(post.parent_id::text,''),post.body,post.is_pinned,post.likes_count,
       post.attachment_path IS NOT NULL,author.id::text,COALESCE(author.username,''),author.display_name,
       COALESCE(profile.avatar_path,''),
       EXISTS(SELECT 1 FROM community.forum_topic_likes liked WHERE liked.post_id=post.id AND liked.account_id=NULLIF($2::text,'')::uuid),
       COALESCE(post.author_id=NULLIF($2::text,'')::uuid,false),post.created_at,post.updated_at,count(*) OVER ()
FROM community.forum_topic_posts post
JOIN identity.accounts author ON author.id=post.author_id AND author.status='active' AND author.deleted_at IS NULL AND (NOT author.banned OR author.banned_from IS NOT NULL AND author.banned_from>CURRENT_TIMESTAMP OR author.banned_until IS NOT NULL AND author.banned_until<=CURRENT_TIMESTAMP)
LEFT JOIN identity.account_profiles profile ON profile.account_id=author.id
WHERE post.topic_id=$1::uuid AND post.deleted_at IS NULL
  AND ($2::text='' OR NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE
       (block.blocker_id=NULLIF($2::text,'')::uuid AND block.blocked_id=post.author_id) OR
       (block.blocked_id=NULLIF($2::text,'')::uuid AND block.blocker_id=post.author_id)))
ORDER BY post.is_pinned DESC,post.created_at,post.id LIMIT $3 OFFSET $4`, topic.PublicID, viewerID, perPage, (page-1)*perPage)
	if err != nil {
		return TopicDetail{}, fmt.Errorf("query forum posts: %w", err)
	}
	defer postRows.Close()
	posts := make([]Post, 0)
	total := 0
	for postRows.Next() {
		var post Post
		if err := postRows.Scan(&post.PublicID, &post.ParentID, &post.Body, &post.Pinned, &post.Likes, &post.Attachment,
			&post.Author.PublicID, &post.Author.Username, &post.Author.DisplayName, &post.Author.Avatar,
			&post.Viewer.Liked, &post.Viewer.Owner, &post.CreatedAt, &post.UpdatedAt, &total); err != nil {
			return TopicDetail{}, fmt.Errorf("scan forum post: %w", err)
		}
		posts = append(posts, post)
	}
	if err := postRows.Err(); err != nil {
		return TopicDetail{}, fmt.Errorf("iterate forum posts: %w", err)
	}
	return TopicDetail{Topic: topic, Posts: posts, Page: pageMeta(page, perPage, total)}, nil
}

func (repository *PostgresRepository) CreateTopic(ctx context.Context, command CreateTopicCommand) (Topic, bool, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return Topic{}, false, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	var forumID, forumSlug string
	var closed bool
	err = tx.QueryRow(ctx, `SELECT forum.id::text,forum.slug,forum.is_closed FROM community.forums forum
WHERE (forum.id::text=$1 OR forum.slug=$1) AND `+forumVisibility("forum", "$2")+` FOR UPDATE`, command.ForumID, command.CreatorID).Scan(&forumID, &forumSlug, &closed)
	if errors.Is(err, pgx.ErrNoRows) {
		return Topic{}, false, ErrForumNotFound
	}
	if err != nil {
		return Topic{}, false, err
	}
	if closed {
		return Topic{}, false, ErrForumClosed
	}
	var existingID, existingTitle, existingDescription string
	err = tx.QueryRow(ctx, `SELECT id::text,title,description FROM community.forum_topics WHERE creator_id=$1::uuid AND idempotency_key=$2::uuid AND deleted_at IS NULL`, command.CreatorID, command.IdempotencyKey).Scan(&existingID, &existingTitle, &existingDescription)
	if err == nil {
		if existingTitle != command.Title || existingDescription != command.Description {
			return Topic{}, false, ErrIdempotencyConflict
		}
		if err := tx.Commit(ctx); err != nil {
			return Topic{}, false, err
		}
		detail, err := repository.FindTopic(ctx, forumSlug, existingID, "fr", command.CreatorID, 1, 1)
		return detail.Topic, true, err
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Topic{}, false, err
	}
	id := uuid.NewString()
	slug := makeSlug(command.Title, id)
	if _, err := tx.Exec(ctx, `INSERT INTO community.forum_topics(id,creator_id,forum_id,slug,title,description,idempotency_key) VALUES($1::uuid,$2::uuid,$3::uuid,$4,$5,$6,$7::uuid)`, id, command.CreatorID, forumID, slug, command.Title, command.Description, command.IdempotencyKey); err != nil {
		return Topic{}, false, fmt.Errorf("insert forum topic: %w", err)
	}
	if err := recordChange(ctx, tx, command.CreatorID, "forum.topic.created", "forum_topic", id, map[string]any{"forum_id": forumID}); err != nil {
		return Topic{}, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Topic{}, false, err
	}
	detail, err := repository.FindTopic(ctx, forumSlug, slug, "fr", command.CreatorID, 1, 1)
	return detail.Topic, false, err
}

func (repository *PostgresRepository) AddPost(ctx context.Context, command AddPostCommand) (Post, int, bool, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return Post{}, 0, false, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	var topicID string
	var topicClosed, forumClosed bool
	err = tx.QueryRow(ctx, `SELECT topic.id::text,topic.is_closed,forum.is_closed FROM community.forum_topics topic
JOIN community.forums forum ON forum.id=topic.forum_id
JOIN identity.accounts creator ON creator.id=topic.creator_id AND creator.status='active' AND creator.deleted_at IS NULL AND (NOT creator.banned OR creator.banned_from IS NOT NULL AND creator.banned_from>CURRENT_TIMESTAMP OR creator.banned_until IS NOT NULL AND creator.banned_until<=CURRENT_TIMESTAMP)
WHERE (forum.id::text=$1 OR forum.slug=$1) AND (topic.id::text=$2 OR topic.slug=$2)
  AND `+topicVisibility("topic", "forum", "$3")+` FOR UPDATE OF topic,forum`, command.ForumID, command.TopicID, command.AuthorID).Scan(&topicID, &topicClosed, &forumClosed)
	if errors.Is(err, pgx.ErrNoRows) {
		return Post{}, 0, false, ErrTopicNotFound
	}
	if err != nil {
		return Post{}, 0, false, err
	}
	if topicClosed || forumClosed {
		return Post{}, 0, false, ErrTopicClosed
	}
	if command.ParentID != "" {
		var parentTopic string
		if err := tx.QueryRow(ctx, `SELECT topic_id::text FROM community.forum_topic_posts WHERE id=$1::uuid AND deleted_at IS NULL`, command.ParentID).Scan(&parentTopic); errors.Is(err, pgx.ErrNoRows) || parentTopic != topicID {
			return Post{}, 0, false, ErrInvalidParent
		} else if err != nil {
			return Post{}, 0, false, err
		}
	}
	var existing Post
	err = tx.QueryRow(ctx, `SELECT id::text,COALESCE(parent_id::text,''),body FROM community.forum_topic_posts WHERE author_id=$1::uuid AND idempotency_key=$2::uuid AND deleted_at IS NULL`, command.AuthorID, command.IdempotencyKey).Scan(&existing.PublicID, &existing.ParentID, &existing.Body)
	if err == nil {
		if existing.Body != command.Body || existing.ParentID != command.ParentID {
			return Post{}, 0, false, ErrIdempotencyConflict
		}
		var count int
		if err := tx.QueryRow(ctx, `SELECT posts_count FROM community.forum_topics WHERE id=$1::uuid`, topicID).Scan(&count); err != nil {
			return Post{}, 0, false, err
		}
		if err := tx.Commit(ctx); err != nil {
			return Post{}, 0, false, err
		}
		post, err := repository.findPost(ctx, existing.PublicID, command.AuthorID)
		return post, count, true, err
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Post{}, 0, false, err
	}
	id := uuid.NewString()
	if _, err := tx.Exec(ctx, `INSERT INTO community.forum_topic_posts(id,topic_id,author_id,parent_id,body,idempotency_key) VALUES($1::uuid,$2::uuid,$3::uuid,NULLIF($4,'')::uuid,$5,$6::uuid)`, id, topicID, command.AuthorID, command.ParentID, command.Body, command.IdempotencyKey); err != nil {
		return Post{}, 0, false, fmt.Errorf("insert forum post: %w", err)
	}
	var count int
	if err := tx.QueryRow(ctx, `UPDATE community.forum_topics SET posts_count=posts_count+1,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid RETURNING posts_count`, topicID).Scan(&count); err != nil {
		return Post{}, 0, false, err
	}
	if err := recordChange(ctx, tx, command.AuthorID, "forum.post.created", "forum_post", id, map[string]any{"topic_id": topicID}); err != nil {
		return Post{}, 0, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Post{}, 0, false, err
	}
	post, err := repository.findPost(ctx, id, command.AuthorID)
	return post, count, false, err
}

func (repository *PostgresRepository) ToggleTopicLike(ctx context.Context, topicID, accountID string) (ActionResult, error) {
	return repository.toggleLike(ctx, "topic", topicID, accountID)
}

func (repository *PostgresRepository) TogglePostLike(ctx context.Context, postID, accountID string) (ActionResult, error) {
	return repository.toggleLike(ctx, "post", postID, accountID)
}

func (repository *PostgresRepository) toggleLike(ctx context.Context, kind, identifier, accountID string) (ActionResult, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return ActionResult{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	var resourceID, ownerID string
	if kind == "topic" {
		err = tx.QueryRow(ctx, `SELECT topic.id::text,topic.creator_id::text FROM community.forum_topics topic JOIN community.forums forum ON forum.id=topic.forum_id WHERE topic.id=$1::uuid AND `+topicVisibility("topic", "forum", "$2")+` FOR UPDATE`, identifier, accountID).Scan(&resourceID, &ownerID)
	} else {
		err = tx.QueryRow(ctx, `SELECT post.id::text,post.author_id::text FROM community.forum_topic_posts post
JOIN community.forum_topics topic ON topic.id=post.topic_id JOIN community.forums forum ON forum.id=topic.forum_id
WHERE post.id=$1::uuid AND post.deleted_at IS NULL AND `+topicVisibility("topic", "forum", "$2")+` FOR UPDATE OF post`, identifier, accountID).Scan(&resourceID, &ownerID)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		if kind == "topic" {
			return ActionResult{}, ErrTopicNotFound
		}
		return ActionResult{}, ErrPostNotFound
	}
	if err != nil {
		return ActionResult{}, err
	}
	if blocked, err := isBlocked(ctx, tx, accountID, ownerID); err != nil {
		return ActionResult{}, err
	} else if blocked {
		return ActionResult{}, ErrBlocked
	}
	column := "topic_id"
	if kind == "post" {
		column = "post_id"
	}
	result, err := tx.Exec(ctx, `DELETE FROM community.forum_topic_likes WHERE account_id=$1::uuid AND `+column+`=$2::uuid`, accountID, resourceID)
	if err != nil {
		return ActionResult{}, err
	}
	active := result.RowsAffected() == 0
	if active {
		if _, err := tx.Exec(ctx, `INSERT INTO community.forum_topic_likes(account_id,`+column+`) VALUES($1::uuid,$2::uuid)`, accountID, resourceID); err != nil {
			return ActionResult{}, err
		}
	}
	var count int64
	table := "community.forum_topics"
	if kind == "post" {
		table = "community.forum_topic_posts"
	}
	if err := tx.QueryRow(ctx, `UPDATE `+table+` SET likes_count=(SELECT count(*) FROM community.forum_topic_likes WHERE `+column+`=$1::uuid) WHERE id=$1::uuid RETURNING likes_count`, resourceID).Scan(&count); err != nil {
		return ActionResult{}, err
	}
	if err := recordOutbox(ctx, tx, "forum_"+kind, resourceID, "ForumLikeChanged", map[string]any{"active": active, "account_id": accountID}); err != nil {
		return ActionResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ActionResult{}, err
	}
	return ActionResult{Active: active, Count: count}, nil
}

func (repository *PostgresRepository) ToggleTopicBookmark(ctx context.Context, identifier, accountID string) (ActionResult, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return ActionResult{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	var topicID, ownerID string
	err = tx.QueryRow(ctx, `SELECT topic.id::text,topic.creator_id::text FROM community.forum_topics topic JOIN community.forums forum ON forum.id=topic.forum_id WHERE topic.id=$1::uuid AND `+topicVisibility("topic", "forum", "$2")+` FOR UPDATE`, identifier, accountID).Scan(&topicID, &ownerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ActionResult{}, ErrTopicNotFound
	}
	if err != nil {
		return ActionResult{}, err
	}
	if blocked, err := isBlocked(ctx, tx, accountID, ownerID); err != nil {
		return ActionResult{}, err
	} else if blocked {
		return ActionResult{}, ErrBlocked
	}
	result, err := tx.Exec(ctx, `DELETE FROM community.forum_topic_bookmarks WHERE account_id=$1::uuid AND topic_id=$2::uuid`, accountID, topicID)
	if err != nil {
		return ActionResult{}, err
	}
	active := result.RowsAffected() == 0
	if active {
		if _, err := tx.Exec(ctx, `INSERT INTO community.forum_topic_bookmarks(account_id,topic_id) VALUES($1::uuid,$2::uuid)`, accountID, topicID); err != nil {
			return ActionResult{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return ActionResult{}, err
	}
	return ActionResult{Active: active}, nil
}

func (repository *PostgresRepository) findPost(ctx context.Context, identifier, viewerID string) (Post, error) {
	var post Post
	err := repository.pool.QueryRow(ctx, `SELECT post.id::text,COALESCE(post.parent_id::text,''),post.body,post.is_pinned,post.likes_count,
       post.attachment_path IS NOT NULL,author.id::text,COALESCE(author.username,''),author.display_name,COALESCE(profile.avatar_path,''),
       EXISTS(SELECT 1 FROM community.forum_topic_likes liked WHERE liked.post_id=post.id AND liked.account_id=NULLIF($2::text,'')::uuid),
       COALESCE(post.author_id=NULLIF($2::text,'')::uuid,false),post.created_at,post.updated_at
FROM community.forum_topic_posts post JOIN identity.accounts author ON author.id=post.author_id AND author.status='active' AND author.deleted_at IS NULL AND (NOT author.banned OR author.banned_from IS NOT NULL AND author.banned_from>CURRENT_TIMESTAMP OR author.banned_until IS NOT NULL AND author.banned_until<=CURRENT_TIMESTAMP)
LEFT JOIN identity.account_profiles profile ON profile.account_id=author.id
WHERE post.id=$1::uuid AND post.deleted_at IS NULL`, identifier, viewerID).Scan(&post.PublicID, &post.ParentID, &post.Body, &post.Pinned, &post.Likes,
		&post.Attachment, &post.Author.PublicID, &post.Author.Username, &post.Author.DisplayName, &post.Author.Avatar,
		&post.Viewer.Liked, &post.Viewer.Owner, &post.CreatedAt, &post.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Post{}, ErrPostNotFound
	}
	return post, err
}

func scanTopics(rows pgx.Rows, viewerID string) ([]Topic, int, error) {
	defer rows.Close()
	items, total := make([]Topic, 0), 0
	for rows.Next() {
		var topic Topic
		if err := rows.Scan(&topic.PublicID, &topic.Slug, &topic.Title, &topic.Description, &topic.Cover, &topic.Pinned, &topic.Closed,
			&topic.Author.PublicID, &topic.Author.Username, &topic.Author.DisplayName, &topic.Author.Avatar,
			&topic.Forum.PublicID, &topic.Forum.Slug, &topic.Forum.Title, &topic.Forum.Description, &topic.Forum.Icon, &topic.Forum.Cover, &topic.Forum.Closed,
			&topic.Metrics.Posts, &topic.Metrics.Likes, &topic.Metrics.Views, &topic.Metrics.Participants,
			&topic.Viewer.Liked, &topic.Viewer.Bookmarked, &topic.Viewer.Owner, &topic.CreatedAt, &topic.UpdatedAt, &total); err != nil {
			return nil, 0, fmt.Errorf("scan forum topic: %w", err)
		}
		topic.internalID, topic.Canonical = topic.PublicID, "/forums/"+topic.Forum.Slug+"/topics/"+topic.Slug+"/posts"
		topic.Forum.internalID, topic.Forum.Canonical, topic.Forum.Subforums = topic.Forum.PublicID, "/forums/"+topic.Forum.Slug+"/topics", []Forum{}
		items = append(items, topic)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate forum topics: %w", err)
	}
	return items, total, nil
}

func forumVisibility(alias, viewer string) string {
	return alias + `.status='active' AND ` + alias + `.legacy_group_id IS NULL AND (` + alias + `.legacy_role_id IS NULL OR (` + viewer + `::text<>'' AND EXISTS(
SELECT 1 FROM identity.account_roles account_role JOIN identity.roles role ON role.id=account_role.role_id
WHERE account_role.account_id=NULLIF(` + viewer + `::text,'')::uuid AND role.legacy_id=` + alias + `.legacy_role_id)))`
}

func topicVisibility(topic, forum, viewer string) string {
	return forumVisibility(forum, viewer) + ` AND ` + topic + `.deleted_at IS NULL AND (NOT ` + topic + `.is_private OR ` + topic + `.creator_id=NULLIF(` + viewer + `::text,'')::uuid)
AND (` + viewer + `::text='' OR NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE
(block.blocker_id=NULLIF(` + viewer + `::text,'')::uuid AND block.blocked_id=` + topic + `.creator_id) OR
(block.blocked_id=NULLIF(` + viewer + `::text,'')::uuid AND block.blocker_id=` + topic + `.creator_id)))`
}

func isBlocked(ctx context.Context, tx pgx.Tx, left, right string) (bool, error) {
	var blocked bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM professional.blocks WHERE (blocker_id=$1::uuid AND blocked_id=$2::uuid) OR (blocker_id=$2::uuid AND blocked_id=$1::uuid))`, left, right).Scan(&blocked)
	return blocked, err
}

func recordChange(ctx context.Context, tx pgx.Tx, actorID, eventType, resourceType, resourceID string, context map[string]any) error {
	if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes,context) VALUES($1::uuid,$2,$3,$4,'{"created":true}'::jsonb,$5::jsonb)`, actorID, eventType, resourceType, resourceID, context); err != nil {
		return fmt.Errorf("insert forum audit: %w", err)
	}
	return recordOutbox(ctx, tx, resourceType, resourceID, eventType, map[string]any{"actor_id": actorID})
}

func recordOutbox(ctx context.Context, tx pgx.Tx, aggregateType, aggregateID, eventType string, payload map[string]any) error {
	_, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload) VALUES($1,$2,$3,$4::jsonb)`, aggregateType, aggregateID, eventType, payload)
	if err != nil {
		return fmt.Errorf("insert forum outbox event: %w", err)
	}
	return nil
}

var slugSeparators = regexp.MustCompile(`-+`)

func makeSlug(title, id string) string {
	var builder strings.Builder
	for _, value := range strings.ToLower(title) {
		switch {
		case value >= 'a' && value <= 'z', value >= '0' && value <= '9':
			builder.WriteRune(value)
		case unicode.IsSpace(value) || value == '-' || value == '_':
			builder.WriteByte('-')
		}
	}
	base := strings.Trim(slugSeparators.ReplaceAllString(builder.String(), "-"), "-")
	if base == "" {
		base = "discussion"
	}
	if len(base) > 100 {
		base = strings.Trim(base[:100], "-")
	}
	return base + "-" + strings.ReplaceAll(id[:8], "-", "")
}

func normalizeLocale(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if index := strings.IndexAny(value, "-_,;"); index > 0 {
		value = value[:index]
	}
	if len(value) < 2 || len(value) > 16 {
		return "fr"
	}
	return value
}

func bounded(value, minimum, maximum, fallback int) int {
	if value < minimum {
		return fallback
	}
	if value > maximum {
		return maximum
	}
	return value
}

func pageMeta(page, perPage, total int) PageMeta {
	last := 0
	if total > 0 {
		last = (total + perPage - 1) / perPage
	}
	return PageMeta{CurrentPage: page, PerPage: perPage, Total: total, LastPage: last}
}

func escapeLike(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `%`, `\%`)
	return strings.ReplaceAll(value, `_`, `\_`)
}
