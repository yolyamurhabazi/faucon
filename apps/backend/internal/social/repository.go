package social

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const postSelect = `SELECT post.id::text,post.author_id::text,post.post_type,COALESCE(post.body,''),post.language,post.visibility,
       post.comments_enabled,post.lifecycle_status,COALESCE(post.published_at,post.created_at),post.edited_at,
       account.id::text,COALESCE(account.username,''),account.display_name,COALESCE(account_profile.avatar_path,''),COALESCE(profile.slug,''),
       post.reactions_count,post.comments_count,post.views_count,post.shares_count,
       COALESCE(viewer_reaction.type,''),viewer_bookmark.active,
       count(*) OVER ()
FROM professional.posts post
JOIN identity.accounts account ON account.id=post.author_id AND account.status='active' AND account.deleted_at IS NULL
LEFT JOIN identity.account_profiles account_profile ON account_profile.account_id=account.id
LEFT JOIN professional.profiles profile ON profile.account_id=account.id AND profile.deleted_at IS NULL AND profile.is_public
LEFT JOIN LATERAL (
    SELECT reaction.type FROM professional.reactions reaction
    WHERE reaction.post_id=post.id AND reaction.account_id=NULLIF($1::text,'')::uuid LIMIT 1
) viewer_reaction ON true
LEFT JOIN LATERAL (
    SELECT EXISTS(SELECT 1 FROM professional.bookmarks bookmark WHERE bookmark.post_id=post.id AND bookmark.account_id=NULLIF($1::text,'')::uuid) active
) viewer_bookmark ON true`

type PostgresRepository struct {
	pool         *pgxpool.Pool
	publicWebURL string
	socialRoot   string
}

type socialCursor struct {
	PublishedAt time.Time `json:"published_at"`
	ID          string    `json:"id"`
}

func NewPostgresRepository(pool *pgxpool.Pool, publicWebURL, socialRoot string) *PostgresRepository {
	root, _ := filepath.Abs(strings.TrimSpace(socialRoot))
	return &PostgresRepository{pool: pool, publicWebURL: strings.TrimRight(publicWebURL, "/"), socialRoot: filepath.Clean(root)}
}

func (repository *PostgresRepository) Feed(ctx context.Context, query FeedQuery) (Feed, error) {
	query.Tab = normalizeTab(query.Tab)
	query.Limit = bounded(query.Limit, 1, 30, 12)
	arguments := []any{query.ViewerID}
	where := []string{repository.visibilityClause("post", "$1")}
	if query.Tab == "videos" {
		where = append(where, `EXISTS(SELECT 1 FROM professional.post_media media WHERE media.post_id=post.id AND media.type='video' AND media.status='ready')`)
	}
	if query.Tab == "following" {
		where = append(where, `$1::text<>'' AND EXISTS(SELECT 1 FROM professional.connections connection WHERE connection.status='accepted' AND connection.requester_id=NULLIF($1::text,'')::uuid AND connection.addressee_id=post.author_id)`)
	}
	if query.Tab == "drafts" {
		where = []string{`$1::text<>'' AND post.author_id=NULLIF($1::text,'')::uuid AND post.deleted_at IS NULL AND post.lifecycle_status='draft'`}
	}
	if query.Search != "" {
		arguments = append(arguments, "%"+escapeLike(strings.TrimSpace(query.Search))+"%")
		where = append(where, fmt.Sprintf(`post.body ILIKE $%d ESCAPE '\'`, len(arguments)))
	}
	if query.Cursor != "" {
		cursor, err := decodeCursor(query.Cursor)
		if err != nil {
			return Feed{}, err
		}
		arguments = append(arguments, cursor.PublishedAt, cursor.ID)
		where = append(where, fmt.Sprintf(`(COALESCE(post.published_at,post.created_at),post.id)<($%d::timestamptz,$%d::uuid)`, len(arguments)-1, len(arguments)))
	}
	arguments = append(arguments, query.Limit+1)
	rows, err := repository.pool.Query(ctx, postSelect+` WHERE `+strings.Join(where, " AND ")+`
ORDER BY COALESCE(post.published_at,post.created_at) DESC,post.id DESC LIMIT $`+fmt.Sprint(len(arguments)), arguments...)
	if err != nil {
		return Feed{}, fmt.Errorf("query social feed: %w", err)
	}
	posts, times, err := repository.scanPosts(rows, query.ViewerID)
	if err != nil {
		return Feed{}, err
	}
	hasMore := len(posts) > query.Limit
	if hasMore {
		posts, times = posts[:query.Limit], times[:query.Limit]
	}
	if err := repository.hydratePosts(ctx, posts, query.ViewerID); err != nil {
		return Feed{}, err
	}
	next := ""
	if hasMore && len(posts) > 0 {
		next = encodeCursor(times[len(times)-1], posts[len(posts)-1].PublicID)
	}
	stories, err := repository.stories(ctx, query.ViewerID)
	if err != nil {
		return Feed{}, err
	}
	var lastEvent int64
	if err := repository.pool.QueryRow(ctx, `SELECT COALESCE(max(id),0) FROM professional.social_events`).Scan(&lastEvent); err != nil {
		return Feed{}, fmt.Errorf("query social event cursor: %w", err)
	}
	return Feed{Tab: query.Tab, Posts: posts, Stories: stories, NextCursor: next, HasMore: hasMore, LastEventID: lastEvent}, nil
}

func (repository *PostgresRepository) FindPost(ctx context.Context, identifier, viewerID string) (Post, error) {
	rows, err := repository.pool.Query(ctx, postSelect+` WHERE `+repository.visibilityClause("post", "$1")+` AND post.id=$2::uuid LIMIT 1`, viewerID, identifier)
	if err != nil {
		return Post{}, fmt.Errorf("query social post: %w", err)
	}
	posts, _, err := repository.scanPosts(rows, viewerID)
	if err != nil {
		return Post{}, err
	}
	if len(posts) == 0 {
		return Post{}, ErrPostNotFound
	}
	if err := repository.hydratePosts(ctx, posts, viewerID); err != nil {
		return Post{}, err
	}
	return posts[0], nil
}

func (repository *PostgresRepository) scanPosts(rows pgx.Rows, viewerID string) ([]Post, []time.Time, error) {
	defer rows.Close()
	posts := make([]Post, 0)
	times := make([]time.Time, 0)
	for rows.Next() {
		var post Post
		var author Author
		var published time.Time
		var edited *time.Time
		var total int
		if err := rows.Scan(&post.PublicID, &post.authorID, &post.Type, &post.Body, &post.Language, &post.Visibility,
			&post.CommentsEnabled, &post.Lifecycle, &published, &edited,
			&author.PublicID, &author.Username, &author.DisplayName, &author.Avatar, &author.Portfolio,
			&post.Counts.Reactions, &post.Counts.Comments, &post.Counts.Views, &post.Counts.Shares,
			&post.Viewer.Reaction, &post.Viewer.Bookmarked, &total); err != nil {
			return nil, nil, fmt.Errorf("scan social post: %w", err)
		}
		post.PublishedAt = published.UTC().Format(time.RFC3339Nano)
		if edited != nil {
			post.EditedAt = edited.UTC().Format(time.RFC3339Nano)
		}
		post.URL = repository.publicWebURL + "/network/posts/" + post.PublicID
		if author.Portfolio != "" {
			author.Portfolio = repository.publicWebURL + "/portfolio/" + author.Portfolio
		}
		post.Author = author
		post.Viewer.Owner = viewerID != "" && post.authorID == viewerID
		post.Media, post.Comments = []Media{}, []Comment{}
		posts, times = append(posts, post), append(times, published)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("iterate social posts: %w", err)
	}
	return posts, times, nil
}

func (repository *PostgresRepository) hydratePosts(ctx context.Context, posts []Post, viewerID string) error {
	if len(posts) == 0 {
		return nil
	}
	ids := make([]string, len(posts))
	byID := make(map[string]int, len(posts))
	for index := range posts {
		ids[index], byID[posts[index].PublicID] = posts[index].PublicID, index
	}
	rows, err := repository.pool.Query(ctx, `SELECT media.post_id::text,media.id::text,media.type,COALESCE(media.mime_type,''),media.status,
       COALESCE(media.alt_text,''),COALESCE(media.caption,''),COALESCE(media.external_url,''),COALESCE(media.path,''),
       COALESCE(media.poster_path,''),COALESCE(media.hls_path,''),COALESCE(media.width,0),COALESCE(media.height,0),COALESCE(media.duration_seconds,0)
FROM professional.post_media media WHERE media.post_id=ANY($1::uuid[]) ORDER BY media.post_id,media.display_order,media.id`, ids)
	if err != nil {
		return fmt.Errorf("query social media: %w", err)
	}
	for rows.Next() {
		var postID string
		var media Media
		if err := rows.Scan(&postID, &media.PublicID, &media.Type, &media.MIMEType, &media.Status, &media.AltText, &media.Caption,
			&media.External, &media.mediaPath, &media.posterPath, &media.hlsPath, &media.Width, &media.Height, &media.Duration); err != nil {
			rows.Close()
			return fmt.Errorf("scan social media: %w", err)
		}
		if media.mediaPath != "" {
			media.Original = "/api/v3/social/media/" + media.PublicID
		}
		if index, ok := byID[postID]; ok {
			posts[index].Media = append(posts[index].Media, media)
		}
	}
	rows.Close()
	return repository.hydrateComments(ctx, posts, byID, viewerID)
}

func (repository *PostgresRepository) hydrateComments(ctx context.Context, posts []Post, byPost map[string]int, viewerID string) error {
	ids := make([]string, len(posts))
	for index := range posts {
		ids[index] = posts[index].PublicID
	}
	rows, err := repository.pool.Query(ctx, `SELECT comment.post_id::text,comment.id::text,COALESCE(comment.parent_id::text,''),comment.body,COALESCE(comment.gif_url,''),
       comment.reactions_count,COALESCE(viewer_reaction.type,''),COALESCE(comment.account_id=NULLIF($2::text,'')::uuid,false),
       account.id::text,COALESCE(account.username,''),account.display_name,COALESCE(account_profile.avatar_path,''),COALESCE(profile.slug,''),comment.created_at
FROM professional.comments comment
JOIN identity.accounts account ON account.id=comment.account_id AND account.status='active' AND account.deleted_at IS NULL
LEFT JOIN identity.account_profiles account_profile ON account_profile.account_id=account.id
LEFT JOIN professional.profiles profile ON profile.account_id=account.id AND profile.deleted_at IS NULL AND profile.is_public
LEFT JOIN LATERAL (SELECT reaction.type FROM professional.reactions reaction WHERE reaction.comment_id=comment.id AND reaction.account_id=NULLIF($2::text,'')::uuid LIMIT 1) viewer_reaction ON true
WHERE comment.post_id=ANY($1::uuid[]) AND comment.deleted_at IS NULL AND comment.status='published'
  AND ($2::text='' OR NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE (block.blocker_id=NULLIF($2::text,'')::uuid AND block.blocked_id=comment.account_id) OR (block.blocked_id=NULLIF($2::text,'')::uuid AND block.blocker_id=comment.account_id)))
ORDER BY comment.post_id,comment.created_at,comment.id`, ids, viewerID)
	if err != nil {
		return fmt.Errorf("query social comments: %w", err)
	}
	comments := map[string]Comment{}
	postIDs := map[string]string{}
	order := make([]string, 0)
	for rows.Next() {
		var postID string
		var comment Comment
		var created time.Time
		if err := rows.Scan(&postID, &comment.PublicID, &comment.parentID, &comment.Body, &comment.GIFURL, &comment.Reactions,
			&comment.ViewerReaction, &comment.Owner, &comment.Author.PublicID, &comment.Author.Username, &comment.Author.DisplayName,
			&comment.Author.Avatar, &comment.Author.Portfolio, &created); err != nil {
			rows.Close()
			return fmt.Errorf("scan social comment: %w", err)
		}
		if comment.Author.Portfolio != "" {
			comment.Author.Portfolio = repository.publicWebURL + "/portfolio/" + comment.Author.Portfolio
		}
		comment.CreatedAt, comment.Replies = created.UTC().Format(time.RFC3339Nano), []Comment{}
		comments[comment.PublicID], postIDs[comment.PublicID] = comment, postID
		order = append(order, comment.PublicID)
	}
	rows.Close()
	for _, id := range order {
		comment := comments[id]
		if comment.parentID == "" {
			continue
		}
		parent, ok := comments[comment.parentID]
		if !ok {
			continue
		}
		parent.Replies = append(parent.Replies, comment)
		comments[parent.PublicID] = parent
	}
	for _, id := range order {
		comment := comments[id]
		if comment.parentID != "" {
			continue
		}
		if index, ok := byPost[postIDs[id]]; ok {
			posts[index].Comments = append(posts[index].Comments, comment)
		}
	}
	return nil
}

func (repository *PostgresRepository) stories(ctx context.Context, viewerID string) ([]Story, error) {
	rows, err := repository.pool.Query(ctx, `SELECT story.id::text,COALESCE(story.caption,''),story.media_type,story.path,story.views_count,story.expires_at,
       account.id::text,COALESCE(account.username,''),account.display_name,COALESCE(account_profile.avatar_path,''),COALESCE(profile.slug,''),COALESCE(story.author_id=NULLIF($1::text,'')::uuid,false)
FROM professional.stories story
JOIN identity.accounts account ON account.id=story.author_id AND account.status='active' AND account.deleted_at IS NULL
LEFT JOIN identity.account_profiles account_profile ON account_profile.account_id=account.id
LEFT JOIN professional.profiles profile ON profile.account_id=account.id AND profile.deleted_at IS NULL AND profile.is_public
WHERE story.deleted_at IS NULL AND story.status='published' AND story.visibility='public' AND story.expires_at>CURRENT_TIMESTAMP
  AND ($1::text='' OR NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE (block.blocker_id=NULLIF($1::text,'')::uuid AND block.blocked_id=story.author_id) OR (block.blocked_id=NULLIF($1::text,'')::uuid AND block.blocker_id=story.author_id)))
ORDER BY story.created_at DESC,story.id DESC LIMIT 24`, viewerID)
	if err != nil {
		return nil, fmt.Errorf("query social stories: %w", err)
	}
	defer rows.Close()
	stories := make([]Story, 0)
	for rows.Next() {
		var story Story
		var expires time.Time
		if err := rows.Scan(&story.PublicID, &story.Caption, &story.MediaType, &story.mediaPath, &story.Views, &expires,
			&story.Author.PublicID, &story.Author.Username, &story.Author.DisplayName, &story.Author.Avatar, &story.Author.Portfolio, &story.Owner); err != nil {
			return nil, fmt.Errorf("scan social story: %w", err)
		}
		story.ExpiresAt = expires.UTC().Format(time.RFC3339Nano)
		story.MediaURL = "/api/v3/social/stories/" + story.PublicID + "/media"
		if story.Author.Portfolio != "" {
			story.Author.Portfolio = repository.publicWebURL + "/portfolio/" + story.Author.Portfolio
		}
		stories = append(stories, story)
	}
	return stories, rows.Err()
}

func (repository *PostgresRepository) Events(ctx context.Context, viewerID string, after int64, limit int) ([]Event, int64, error) {
	limit = bounded(limit, 1, 100, 50)
	rows, err := repository.pool.Query(ctx, `SELECT id,event_type,subject_type,subject_id::text,created_at
FROM professional.social_events WHERE id>$1 AND visibility='public' ORDER BY id LIMIT $2`, after, limit)
	if err != nil {
		return nil, after, fmt.Errorf("query social events: %w", err)
	}
	defer rows.Close()
	events, last := make([]Event, 0), after
	for rows.Next() {
		var event Event
		var created time.Time
		if err := rows.Scan(&event.ID, &event.Type, &event.SubjectType, &event.SubjectID, &created); err != nil {
			return nil, after, err
		}
		event.CreatedAt = created.UTC().Format(time.RFC3339Nano)
		last = event.ID
		events = append(events, event)
	}
	return events, last, rows.Err()
}

func (repository *PostgresRepository) CreatePost(ctx context.Context, command CreatePostCommand) (Post, bool, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return Post{}, false, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	var postID string
	err = tx.QueryRow(ctx, `INSERT INTO professional.posts(author_id,body,post_type,visibility,status,language,lifecycle_status,comments_enabled,media_status,published_at,last_activity_at,idempotency_key)
VALUES($1::uuid,$2,'post',$3,'published',$4,'published',$5,'none',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,$6::uuid)
ON CONFLICT (author_id,idempotency_key) WHERE idempotency_key IS NOT NULL AND deleted_at IS NULL DO NOTHING RETURNING id::text`,
		command.AuthorID, command.Body, command.Visibility, command.Language, command.CommentsEnabled, command.IdempotencyKey).Scan(&postID)
	reused := false
	if errors.Is(err, pgx.ErrNoRows) {
		reused = true
		var body, visibility, language string
		var comments bool
		if err := tx.QueryRow(ctx, `SELECT id::text,COALESCE(body,''),visibility,language,comments_enabled FROM professional.posts WHERE author_id=$1::uuid AND idempotency_key=$2::uuid AND deleted_at IS NULL`, command.AuthorID, command.IdempotencyKey).Scan(&postID, &body, &visibility, &language, &comments); err != nil {
			return Post{}, false, err
		}
		if body != command.Body || visibility != command.Visibility || language != command.Language || comments != command.CommentsEnabled {
			return Post{}, false, ErrIdempotencyConflict
		}
	} else if err != nil {
		return Post{}, false, fmt.Errorf("create social post: %w", err)
	}
	if !reused {
		if err := recordEvent(ctx, tx, command.AuthorID, "PostPublished", "post", postID, command.Visibility, "professional.post.created", map[string]any{"created": true}); err != nil {
			return Post{}, false, fmt.Errorf("record social post event: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Post{}, false, err
	}
	post, err := repository.FindPost(ctx, postID, command.AuthorID)
	if err != nil {
		return Post{}, false, fmt.Errorf("reload social post: %w", err)
	}
	return post, reused, nil
}

func (repository *PostgresRepository) TogglePostReaction(ctx context.Context, postID, accountID, reactionType string) (ActionResult, error) {
	return repository.toggleReaction(ctx, "post", postID, accountID, reactionType)
}

func (repository *PostgresRepository) ToggleCommentReaction(ctx context.Context, commentID, accountID, reactionType string) (ActionResult, error) {
	return repository.toggleReaction(ctx, "comment", commentID, accountID, reactionType)
}

func (repository *PostgresRepository) toggleReaction(ctx context.Context, kind, targetID, accountID, reactionType string) (ActionResult, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return ActionResult{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	postID := targetID
	if kind == "comment" {
		if err := tx.QueryRow(ctx, `SELECT post_id::text FROM professional.comments WHERE id=$1::uuid AND deleted_at IS NULL AND status='published'`, targetID).Scan(&postID); errors.Is(err, pgx.ErrNoRows) {
			return ActionResult{}, ErrCommentNotFound
		} else if err != nil {
			return ActionResult{}, err
		}
	}
	if err := repository.ensureInteraction(ctx, tx, postID, accountID, false); err != nil {
		return ActionResult{}, err
	}
	column := "post_id"
	countTable, countColumn := "professional.posts", "reactions_count"
	if kind == "comment" {
		column, countTable = "comment_id", "professional.comments"
	}
	var existingID, existingType string
	err = tx.QueryRow(ctx, `SELECT id::text,type FROM professional.reactions WHERE account_id=$1::uuid AND `+column+`=$2::uuid FOR UPDATE`, accountID, targetID).Scan(&existingID, &existingType)
	active, delta := true, int64(0)
	if errors.Is(err, pgx.ErrNoRows) {
		_, err = tx.Exec(ctx, `INSERT INTO professional.reactions(account_id,`+column+`,type) VALUES($1::uuid,$2::uuid,$3)`, accountID, targetID, reactionType)
		delta = 1
	} else if err != nil {
		return ActionResult{}, err
	} else if existingType == reactionType {
		_, err = tx.Exec(ctx, `DELETE FROM professional.reactions WHERE id=$1::uuid`, existingID)
		active, delta = false, -1
	} else {
		_, err = tx.Exec(ctx, `UPDATE professional.reactions SET type=$2,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, existingID, reactionType)
	}
	if err != nil {
		return ActionResult{}, fmt.Errorf("mutate social reaction: %w", err)
	}
	if delta != 0 {
		if _, err := tx.Exec(ctx, `UPDATE `+countTable+` SET `+countColumn+`=GREATEST(0,`+countColumn+`+$2),updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, targetID, delta); err != nil {
			return ActionResult{}, err
		}
	}
	var count int64
	if err := tx.QueryRow(ctx, `SELECT `+countColumn+` FROM `+countTable+` WHERE id=$1::uuid`, targetID).Scan(&count); err != nil {
		return ActionResult{}, err
	}
	if err := recordEvent(ctx, tx, accountID, "ReactionChanged", kind, targetID, "public", "professional.reaction.changed", map[string]any{"active": active, "reaction": reactionType}); err != nil {
		return ActionResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ActionResult{}, err
	}
	return ActionResult{Active: active, Type: reactionType, Count: count}, nil
}

func (repository *PostgresRepository) ToggleBookmark(ctx context.Context, postID, accountID string) (ActionResult, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return ActionResult{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if err := repository.ensureInteraction(ctx, tx, postID, accountID, false); err != nil {
		return ActionResult{}, err
	}
	var id string
	err = tx.QueryRow(ctx, `SELECT id::text FROM professional.bookmarks WHERE account_id=$1::uuid AND post_id=$2::uuid FOR UPDATE`, accountID, postID).Scan(&id)
	active := true
	if errors.Is(err, pgx.ErrNoRows) {
		_, err = tx.Exec(ctx, `INSERT INTO professional.bookmarks(account_id,post_id) VALUES($1::uuid,$2::uuid)`, accountID, postID)
	} else if err == nil {
		active = false
		_, err = tx.Exec(ctx, `DELETE FROM professional.bookmarks WHERE id=$1::uuid`, id)
	}
	if err != nil {
		return ActionResult{}, err
	}
	if err := recordAudit(ctx, tx, accountID, "professional.bookmark.changed", "professional_post", postID, map[string]any{"active": active}); err != nil {
		return ActionResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ActionResult{}, err
	}
	return ActionResult{Active: active}, nil
}

func (repository *PostgresRepository) AddComment(ctx context.Context, command AddCommentCommand) (Comment, int64, bool, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return Comment{}, 0, false, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if err := repository.ensureInteraction(ctx, tx, command.PostID, command.AccountID, true); err != nil {
		return Comment{}, 0, false, err
	}
	if command.ParentID != "" {
		var parentParent string
		err := tx.QueryRow(ctx, `SELECT COALESCE(parent_id::text,'') FROM professional.comments WHERE id=$1::uuid AND post_id=$2::uuid AND deleted_at IS NULL AND status='published'`, command.ParentID, command.PostID).Scan(&parentParent)
		if errors.Is(err, pgx.ErrNoRows) || parentParent != "" {
			return Comment{}, 0, false, ErrInvalidParent
		}
		if err != nil {
			return Comment{}, 0, false, err
		}
	}
	var commentID string
	err = tx.QueryRow(ctx, `INSERT INTO professional.comments(post_id,account_id,parent_id,body,status,idempotency_key)
VALUES($1::uuid,$2::uuid,NULLIF($3,'')::uuid,$4,'published',$5::uuid)
ON CONFLICT (account_id,idempotency_key) WHERE idempotency_key IS NOT NULL AND deleted_at IS NULL DO NOTHING RETURNING id::text`,
		command.PostID, command.AccountID, command.ParentID, command.Body, command.IdempotencyKey).Scan(&commentID)
	reused := false
	if errors.Is(err, pgx.ErrNoRows) {
		reused = true
		var postID, parentID, body string
		if err := tx.QueryRow(ctx, `SELECT id::text,post_id::text,COALESCE(parent_id::text,''),body FROM professional.comments WHERE account_id=$1::uuid AND idempotency_key=$2::uuid AND deleted_at IS NULL`, command.AccountID, command.IdempotencyKey).Scan(&commentID, &postID, &parentID, &body); err != nil {
			return Comment{}, 0, false, err
		}
		if postID != command.PostID || parentID != command.ParentID || body != command.Body {
			return Comment{}, 0, false, ErrIdempotencyConflict
		}
	} else if err != nil {
		return Comment{}, 0, false, err
	}
	if !reused {
		if _, err := tx.Exec(ctx, `UPDATE professional.posts SET comments_count=comments_count+1,last_activity_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, command.PostID); err != nil {
			return Comment{}, 0, false, err
		}
		if err := recordEvent(ctx, tx, command.AccountID, "CommentCreated", "comment", commentID, "public", "professional.comment.created", map[string]any{"post_public_id": command.PostID}); err != nil {
			return Comment{}, 0, false, err
		}
	}
	var count int64
	if err := tx.QueryRow(ctx, `SELECT comments_count FROM professional.posts WHERE id=$1::uuid`, command.PostID).Scan(&count); err != nil {
		return Comment{}, 0, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Comment{}, 0, false, err
	}
	comment, err := repository.loadComment(ctx, commentID, command.AccountID)
	return comment, count, reused, err
}

func (repository *PostgresRepository) RecordShare(ctx context.Context, command ShareCommand) (ActionResult, bool, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return ActionResult{}, false, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if err := repository.ensureInteraction(ctx, tx, command.PostID, command.AccountID, false); err != nil {
		return ActionResult{}, false, err
	}
	var shareID string
	err = tx.QueryRow(ctx, `INSERT INTO professional.post_shares(post_id,account_id,type,destination,idempotency_key)
VALUES($1::uuid,$2::uuid,$3,NULLIF($4,''),$5::uuid)
ON CONFLICT (account_id,idempotency_key) WHERE idempotency_key IS NOT NULL DO NOTHING RETURNING id::text`,
		command.PostID, command.AccountID, command.Type, command.Destination, command.IdempotencyKey).Scan(&shareID)
	reused := false
	if errors.Is(err, pgx.ErrNoRows) {
		reused = true
		var postID, shareType, destination string
		if err := tx.QueryRow(ctx, `SELECT id::text,post_id::text,type,COALESCE(destination,'') FROM professional.post_shares WHERE account_id=$1::uuid AND idempotency_key=$2::uuid`, command.AccountID, command.IdempotencyKey).Scan(&shareID, &postID, &shareType, &destination); err != nil {
			return ActionResult{}, false, err
		}
		if postID != command.PostID || shareType != command.Type || destination != command.Destination {
			return ActionResult{}, false, ErrIdempotencyConflict
		}
	} else if err != nil {
		return ActionResult{}, false, err
	}
	if !reused {
		if _, err := tx.Exec(ctx, `UPDATE professional.posts SET shares_count=shares_count+1,last_activity_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, command.PostID); err != nil {
			return ActionResult{}, false, err
		}
		if err := recordEvent(ctx, tx, command.AccountID, "PostShared", "post", command.PostID, "public", "professional.post.shared", map[string]any{"share_type": command.Type, "destination": command.Destination}); err != nil {
			return ActionResult{}, false, err
		}
	}
	var count int64
	if err := tx.QueryRow(ctx, `SELECT shares_count FROM professional.posts WHERE id=$1::uuid`, command.PostID).Scan(&count); err != nil {
		return ActionResult{}, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ActionResult{}, false, err
	}
	return ActionResult{Active: true, Type: command.Type, Count: count}, reused, nil
}

func (repository *PostgresRepository) loadComment(ctx context.Context, commentID, viewerID string) (Comment, error) {
	var comment Comment
	var created time.Time
	err := repository.pool.QueryRow(ctx, `SELECT comment.id::text,comment.body,COALESCE(comment.gif_url,''),comment.reactions_count,COALESCE(reaction.type,''),comment.account_id=$2::uuid,
       account.id::text,COALESCE(account.username,''),account.display_name,COALESCE(account_profile.avatar_path,''),COALESCE(profile.slug,''),comment.created_at
FROM professional.comments comment JOIN identity.accounts account ON account.id=comment.account_id
LEFT JOIN identity.account_profiles account_profile ON account_profile.account_id=account.id
LEFT JOIN professional.profiles profile ON profile.account_id=account.id AND profile.deleted_at IS NULL AND profile.is_public
LEFT JOIN professional.reactions reaction ON reaction.comment_id=comment.id AND reaction.account_id=$2::uuid
WHERE comment.id=$1::uuid AND comment.deleted_at IS NULL`, commentID, viewerID).Scan(&comment.PublicID, &comment.Body, &comment.GIFURL, &comment.Reactions,
		&comment.ViewerReaction, &comment.Owner, &comment.Author.PublicID, &comment.Author.Username, &comment.Author.DisplayName,
		&comment.Author.Avatar, &comment.Author.Portfolio, &created)
	if errors.Is(err, pgx.ErrNoRows) {
		return Comment{}, ErrCommentNotFound
	}
	if err != nil {
		return Comment{}, err
	}
	comment.CreatedAt, comment.Replies = created.UTC().Format(time.RFC3339Nano), []Comment{}
	if comment.Author.Portfolio != "" {
		comment.Author.Portfolio = repository.publicWebURL + "/portfolio/" + comment.Author.Portfolio
	}
	return comment, nil
}

func (repository *PostgresRepository) ensureInteraction(ctx context.Context, tx pgx.Tx, postID, accountID string, comments bool) error {
	var authorID string
	var commentsEnabled bool
	err := tx.QueryRow(ctx, `SELECT post.author_id::text,post.comments_enabled
FROM professional.posts post JOIN identity.accounts account ON account.id=post.author_id AND account.status='active' AND account.deleted_at IS NULL
WHERE post.id=$1::uuid AND `+repository.visibilityClause("post", "$2")+` FOR UPDATE OF post`, postID, accountID).Scan(&authorID, &commentsEnabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrPostNotFound
	}
	if err != nil {
		return err
	}
	if comments && !commentsEnabled {
		return ErrCommentsDisabled
	}
	return nil
}

func (repository *PostgresRepository) ResolveMedia(ctx context.Context, mediaID, viewerID string) (MediaFile, error) {
	var relative, mimeType string
	var size int64
	err := repository.pool.QueryRow(ctx, `SELECT media.path,COALESCE(media.mime_type,'application/octet-stream'),media.size_bytes
FROM professional.post_media media JOIN professional.posts post ON post.id=media.post_id
JOIN identity.accounts account ON account.id=post.author_id AND account.status='active' AND account.deleted_at IS NULL
WHERE media.id=$1::uuid AND media.path IS NOT NULL AND media.status='ready' AND `+repository.visibilityClause("post", "$2"), mediaID, viewerID).Scan(&relative, &mimeType, &size)
	if errors.Is(err, pgx.ErrNoRows) {
		return MediaFile{}, ErrMediaNotFound
	}
	if err != nil {
		return MediaFile{}, err
	}
	path, err := repository.safePath(relative)
	if err != nil {
		return MediaFile{}, ErrMediaNotFound
	}
	return MediaFile{Path: path, MIMEType: mimeType, Size: size, CachePublic: viewerID == ""}, nil
}

func (repository *PostgresRepository) ResolveStoryMedia(ctx context.Context, storyID, viewerID string) (MediaFile, error) {
	var relative, mimeType string
	var size int64
	err := repository.pool.QueryRow(ctx, `SELECT story.path,story.mime_type,story.size_bytes FROM professional.stories story
JOIN identity.accounts account ON account.id=story.author_id AND account.status='active' AND account.deleted_at IS NULL
WHERE story.id=$1::uuid AND story.deleted_at IS NULL AND story.status='published' AND story.expires_at>CURRENT_TIMESTAMP
  AND (story.visibility='public' OR story.author_id=NULLIF($2::text,'')::uuid)
  AND ($2::text='' OR NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE (block.blocker_id=NULLIF($2::text,'')::uuid AND block.blocked_id=story.author_id) OR (block.blocked_id=NULLIF($2::text,'')::uuid AND block.blocker_id=story.author_id)))`, storyID, viewerID).Scan(&relative, &mimeType, &size)
	if errors.Is(err, pgx.ErrNoRows) {
		return MediaFile{}, ErrMediaNotFound
	}
	if err != nil {
		return MediaFile{}, err
	}
	path, err := repository.safePath(relative)
	if err != nil {
		return MediaFile{}, ErrMediaNotFound
	}
	return MediaFile{Path: path, MIMEType: mimeType, Size: size, CachePublic: viewerID == ""}, nil
}

func (repository *PostgresRepository) safePath(relative string) (string, error) {
	if repository.socialRoot == "" || filepath.IsAbs(relative) {
		return "", ErrMediaNotFound
	}
	joined, err := filepath.Abs(filepath.Join(repository.socialRoot, filepath.FromSlash(relative)))
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(repository.socialRoot, joined)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", ErrMediaNotFound
	}
	stat, err := os.Stat(joined)
	if err != nil || !stat.Mode().IsRegular() {
		return "", ErrMediaNotFound
	}
	return joined, nil
}

func (repository *PostgresRepository) visibilityClause(alias, viewerPlaceholder string) string {
	viewerText := viewerPlaceholder + "::text"
	viewerUUID := "NULLIF(" + viewerText + ",'')::uuid"
	return alias + `.deleted_at IS NULL AND ` + alias + `.status='published' AND ` + alias + `.lifecycle_status='published' AND ` + alias + `.published_at<=CURRENT_TIMESTAMP
AND (` + alias + `.visibility='public' OR (` + viewerText + `<>'' AND (` + alias + `.author_id=` + viewerUUID + ` OR (` + alias + `.visibility='connections' AND EXISTS(
    SELECT 1 FROM professional.connections connection WHERE connection.status='accepted'
    AND ((connection.requester_id=` + viewerUUID + ` AND connection.addressee_id=` + alias + `.author_id)
      OR (connection.addressee_id=` + viewerUUID + ` AND connection.requester_id=` + alias + `.author_id))
))))) AND (` + viewerText + `='' OR NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE
    (block.blocker_id=` + viewerUUID + ` AND block.blocked_id=` + alias + `.author_id)
 OR (block.blocked_id=` + viewerUUID + ` AND block.blocker_id=` + alias + `.author_id)))`
}

func recordEvent(ctx context.Context, tx pgx.Tx, actorID, eventType, subjectType, subjectID, visibility, auditAction string, changes map[string]any) error {
	encoded, err := json.Marshal(changes)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO professional.social_events(event_type,actor_id,subject_type,subject_id,visibility,payload)
VALUES($1::varchar,$2::uuid,$3::varchar,$4::uuid,$5::varchar,$6::jsonb)`, eventType, actorID, subjectType, subjectID, visibility, encoded); err != nil {
		return fmt.Errorf("insert social event: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata)
VALUES('professional_social',$1::text,$2::text,jsonb_build_object('subject_type',$3::text,'subject_public_id',$1::text),'{"contains_private_data":false}'::jsonb)`, subjectID, eventType, subjectType); err != nil {
		return fmt.Errorf("insert social outbox event: %w", err)
	}
	return recordAudit(ctx, tx, actorID, auditAction, "professional_"+subjectType, subjectID, changes)
}

func recordAudit(ctx context.Context, tx pgx.Tx, actorID, action, resourceType, resourceID string, changes map[string]any) error {
	encoded, err := json.Marshal(changes)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_public_id,action,resource_type,resource_public_id,changes)
VALUES($1::uuid,$2::text,$3::text,$4::text,$5::jsonb)`, actorID, action, resourceType, resourceID, encoded)
	return err
}

func normalizeTab(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "following", "latest", "videos", "drafts":
		return strings.ToLower(strings.TrimSpace(value))
	default:
		return "for_you"
	}
}

func encodeCursor(published time.Time, id string) string {
	payload, _ := json.Marshal(socialCursor{PublishedAt: published.UTC(), ID: id})
	return base64.RawURLEncoding.EncodeToString(payload)
}

func decodeCursor(value string) (socialCursor, error) {
	payload, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return socialCursor{}, ErrInvalidCursor
	}
	var cursor socialCursor
	if err := json.Unmarshal(payload, &cursor); err != nil || cursor.PublishedAt.IsZero() || cursor.ID == "" {
		return socialCursor{}, ErrInvalidCursor
	}
	return cursor, nil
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

func escapeLike(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `%`, `\%`)
	return strings.ReplaceAll(value, `_`, `\_`)
}
