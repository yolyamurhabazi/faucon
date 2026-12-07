package forums

import (
	"context"
	"errors"
	"time"
)

var (
	ErrForumNotFound       = errors.New("forum not found")
	ErrTopicNotFound       = errors.New("forum topic not found")
	ErrPostNotFound        = errors.New("forum post not found")
	ErrForumClosed         = errors.New("forum is closed")
	ErrTopicClosed         = errors.New("forum topic is closed")
	ErrBlocked             = errors.New("forum interaction blocked")
	ErrInvalidParent       = errors.New("invalid forum post parent")
	ErrIdempotencyConflict = errors.New("forum idempotency conflict")
)

type PageMeta struct {
	CurrentPage int `json:"current_page"`
	PerPage     int `json:"per_page"`
	Total       int `json:"total"`
	LastPage    int `json:"last_page"`
}

type Author struct {
	PublicID    string `json:"public_id"`
	Username    string `json:"username,omitempty"`
	DisplayName string `json:"display_name"`
	Avatar      string `json:"avatar,omitempty"`
}

type ForumMetrics struct {
	Topics int `json:"topics"`
	Posts  int `json:"posts"`
}

type Forum struct {
	PublicID    string       `json:"public_id"`
	Slug        string       `json:"slug"`
	Title       string       `json:"title"`
	Description string       `json:"description,omitempty"`
	Icon        string       `json:"icon,omitempty"`
	Cover       string       `json:"cover,omitempty"`
	Closed      bool         `json:"closed"`
	Metrics     ForumMetrics `json:"metrics"`
	Subforums   []Forum      `json:"subforums"`
	Canonical   string       `json:"canonical_path"`
	internalID  string
}

type TopicMetrics struct {
	Posts        int   `json:"posts"`
	Likes        int   `json:"likes"`
	Views        int64 `json:"views"`
	Participants int   `json:"participants"`
}

type ViewerState struct {
	Liked      bool `json:"liked"`
	Bookmarked bool `json:"bookmarked"`
	Owner      bool `json:"owner"`
}

type Topic struct {
	PublicID    string       `json:"public_id"`
	Slug        string       `json:"slug"`
	Title       string       `json:"title"`
	Description string       `json:"description"`
	Cover       string       `json:"cover,omitempty"`
	Pinned      bool         `json:"pinned"`
	Closed      bool         `json:"closed"`
	Author      Author       `json:"author"`
	Forum       Forum        `json:"forum"`
	Metrics     TopicMetrics `json:"metrics"`
	Viewer      ViewerState  `json:"viewer"`
	CreatedAt   time.Time    `json:"created_at"`
	UpdatedAt   time.Time    `json:"updated_at"`
	Canonical   string       `json:"canonical_path"`
	internalID  string
}

type Post struct {
	PublicID   string      `json:"public_id"`
	ParentID   string      `json:"parent_public_id,omitempty"`
	Body       string      `json:"body"`
	Pinned     bool        `json:"pinned"`
	Likes      int         `json:"likes"`
	Attachment bool        `json:"has_attachment"`
	Author     Author      `json:"author"`
	Viewer     ViewerState `json:"viewer"`
	CreatedAt  time.Time   `json:"created_at"`
	UpdatedAt  time.Time   `json:"updated_at"`
}

type Home struct {
	Forums   []Forum `json:"forums"`
	Featured []Topic `json:"featured_topics"`
	Stats    struct {
		Forums int `json:"forums"`
		Topics int `json:"topics"`
		Posts  int `json:"posts"`
	} `json:"stats"`
}

type TopicPage struct {
	Items []Topic
	Page  PageMeta
}

type TopicDetail struct {
	Topic Topic    `json:"topic"`
	Posts []Post   `json:"posts"`
	Page  PageMeta `json:"pagination"`
}

type TopicQuery struct {
	Search   string
	Forum    string
	Sort     string
	Locale   string
	ViewerID string
	Page     int
	PerPage  int
}

type CreateTopicCommand struct {
	ForumID        string
	CreatorID      string
	Title          string
	Description    string
	IdempotencyKey string
}

type AddPostCommand struct {
	ForumID        string
	TopicID        string
	AuthorID       string
	ParentID       string
	Body           string
	IdempotencyKey string
}

type ActionResult struct {
	Active bool  `json:"active"`
	Count  int64 `json:"count,omitempty"`
}

type Repository interface {
	Home(context.Context, string, string) (Home, error)
	ListTopics(context.Context, TopicQuery) (TopicPage, error)
	FindTopic(context.Context, string, string, string, string, int, int) (TopicDetail, error)
	CreateTopic(context.Context, CreateTopicCommand) (Topic, bool, error)
	AddPost(context.Context, AddPostCommand) (Post, int, bool, error)
	ToggleTopicLike(context.Context, string, string) (ActionResult, error)
	ToggleTopicBookmark(context.Context, string, string) (ActionResult, error)
	TogglePostLike(context.Context, string, string) (ActionResult, error)
}
