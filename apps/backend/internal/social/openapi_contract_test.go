package social

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenAPIContractPublishesSocialFeed(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "api", "openapi.v3.json"))
	if err != nil {
		t.Fatal(err)
	}

	var contract struct {
		Paths      map[string]json.RawMessage `json:"paths"`
		Components struct {
			Schemas map[string]json.RawMessage `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(raw, &contract); err != nil {
		t.Fatal(err)
	}

	for _, route := range []string{
		"/api/v3/social/feed",
		"/api/v3/social/events",
		"/api/v3/social/posts",
		"/api/v3/social/posts/{post}",
		"/api/v3/social/posts/{post}/reactions",
		"/api/v3/social/comments/{comment}/reactions",
		"/api/v3/social/posts/{post}/bookmark",
		"/api/v3/social/posts/{post}/comments",
		"/api/v3/social/posts/{post}/shares",
		"/api/v3/social/media/{media}",
		"/api/v3/social/stories/{story}/media",
	} {
		if _, ok := contract.Paths[route]; !ok {
			t.Fatalf("missing social OpenAPI path %s", route)
		}
	}

	for _, schema := range []string{
		"SocialAuthor",
		"SocialMedia",
		"SocialComment",
		"SocialPost",
		"SocialStory",
		"SocialFeed",
		"SocialEvent",
		"SocialPostCreate",
		"SocialReactionInput",
		"SocialCommentInput",
		"SocialShareInput",
		"SocialAction",
	} {
		if _, ok := contract.Components.Schemas[schema]; !ok {
			t.Fatalf("missing social OpenAPI schema %s", schema)
		}
	}
}
