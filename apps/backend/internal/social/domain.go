package social

import (
	"context"
	"errors"
)

var (
	ErrPostNotFound        = errors.New("social post not found")
	ErrCommentNotFound     = errors.New("social comment not found")
	ErrMediaNotFound       = errors.New("social media not found")
	ErrBlocked             = errors.New("social interaction blocked")
	ErrCommentsDisabled    = errors.New("comments disabled")
	ErrInvalidCursor       = errors.New("invalid social cursor")
	ErrInvalidParent       = errors.New("invalid social comment parent")
	ErrIdempotencyConflict = errors.New("idempotency key already used with different content")
)

type Author struct {
	PublicID    string `json:"public_id"`
	Username    string `json:"username,omitempty"`
	DisplayName string `json:"display_name"`
	Avatar      string `json:"avatar,omitempty"`
	Portfolio   string `json:"portfolio_url,omitempty"`
}

type Media struct {
	PublicID   string `json:"public_id"`
	Type       string `json:"type"`
	MIMEType   string `json:"mime_type,omitempty"`
	Status     string `json:"status"`
	AltText    string `json:"alt_text,omitempty"`
	Caption    string `json:"caption,omitempty"`
	Original   string `json:"original_url,omitempty"`
	External   string `json:"external_url,omitempty"`
	Poster     string `json:"poster_url,omitempty"`
	HLS        string `json:"hls_url,omitempty"`
	Width      int    `json:"width,omitempty"`
	Height     int    `json:"height,omitempty"`
	Duration   int    `json:"duration_seconds,omitempty"`
	mediaPath  string
	posterPath string
	hlsPath    string
}

type Comment struct {
	PublicID       string    `json:"public_id"`
	Body           string    `json:"body"`
	GIFURL         string    `json:"gif_url,omitempty"`
	Reactions      int64     `json:"reactions_count"`
	ViewerReaction string    `json:"viewer_reaction,omitempty"`
	Owner          bool      `json:"owner"`
	Author         Author    `json:"author"`
	CreatedAt      string    `json:"created_at"`
	Replies        []Comment `json:"replies"`
	parentID       string
}

type Counts struct {
	Reactions int64 `json:"reactions"`
	Comments  int64 `json:"comments"`
	Views     int64 `json:"views"`
	Shares    int64 `json:"shares"`
}

type ViewerState struct {
	Reaction   string `json:"reaction,omitempty"`
	Bookmarked bool   `json:"bookmarked"`
	Owner      bool   `json:"owner"`
}

type Post struct {
	PublicID        string      `json:"public_id"`
	Type            string      `json:"type"`
	Body            string      `json:"body,omitempty"`
	Language        string      `json:"language"`
	Visibility      string      `json:"visibility"`
	CommentsEnabled bool        `json:"comments_enabled"`
	Lifecycle       string      `json:"lifecycle_status"`
	PublishedAt     string      `json:"published_at"`
	EditedAt        string      `json:"edited_at,omitempty"`
	URL             string      `json:"url"`
	Author          Author      `json:"author"`
	Media           []Media     `json:"media"`
	Counts          Counts      `json:"counts"`
	Viewer          ViewerState `json:"viewer"`
	Comments        []Comment   `json:"comments"`
	authorID        string
}

type Story struct {
	PublicID  string `json:"public_id"`
	Caption   string `json:"caption,omitempty"`
	MediaType string `json:"media_type"`
	MediaURL  string `json:"media_url"`
	Views     int64  `json:"views"`
	ExpiresAt string `json:"expires_at"`
	Author    Author `json:"author"`
	Owner     bool   `json:"owner"`
	mediaPath string
}

type FeedQuery struct {
	Tab      string
	Cursor   string
	Search   string
	ViewerID string
	Limit    int
}

type Feed struct {
	Tab         string  `json:"tab"`
	Posts       []Post  `json:"posts"`
	Stories     []Story `json:"stories"`
	NextCursor  string  `json:"next_cursor,omitempty"`
	HasMore     bool    `json:"has_more"`
	LastEventID int64   `json:"last_event_id"`
}

type Event struct {
	ID          int64  `json:"id"`
	Type        string `json:"type"`
	SubjectType string `json:"subject_type"`
	SubjectID   string `json:"subject_id"`
	CreatedAt   string `json:"created_at"`
}

type MediaFile struct {
	Path        string
	MIMEType    string
	Size        int64
	CachePublic bool
}

type CreatePostCommand struct {
	AuthorID        string
	Body            string
	Language        string
	Visibility      string
	CommentsEnabled bool
	IdempotencyKey  string
}

type AddCommentCommand struct {
	PostID         string
	AccountID      string
	ParentID       string
	Body           string
	IdempotencyKey string
}

type ActionResult struct {
	Active bool   `json:"active"`
	Type   string `json:"type,omitempty"`
	Count  int64  `json:"count"`
}

type ShareCommand struct {
	PostID         string
	AccountID      string
	Type           string
	Destination    string
	IdempotencyKey string
}

type Repository interface {
	Feed(context.Context, FeedQuery) (Feed, error)
	FindPost(context.Context, string, string) (Post, error)
	Events(context.Context, string, int64, int) ([]Event, int64, error)
	CreatePost(context.Context, CreatePostCommand) (Post, bool, error)
	TogglePostReaction(context.Context, string, string, string) (ActionResult, error)
	ToggleCommentReaction(context.Context, string, string, string) (ActionResult, error)
	ToggleBookmark(context.Context, string, string) (ActionResult, error)
	AddComment(context.Context, AddCommentCommand) (Comment, int64, bool, error)
	RecordShare(context.Context, ShareCommand) (ActionResult, bool, error)
	ResolveMedia(context.Context, string, string) (MediaFile, error)
	ResolveStoryMedia(context.Context, string, string) (MediaFile, error)
}
