package messaging

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenAPIContractPublishesProfessionalMessaging(t *testing.T) {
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
		"/api/v3/me/conversations",
		"/api/v3/me/conversations/unread-count",
		"/api/v3/me/conversations/recipients",
		"/api/v3/me/conversations/read-all",
		"/api/v3/me/messaging/contacts/{recipient}/conversation",
		"/api/v3/me/conversations/{conversation}",
		"/api/v3/me/conversations/{conversation}/search",
		"/api/v3/me/conversations/{conversation}/read",
		"/api/v3/me/conversations/{conversation}/preferences",
		"/api/v3/me/conversations/{conversation}/messages",
	} {
		if _, ok := contract.Paths[route]; !ok {
			t.Fatalf("missing messaging OpenAPI path %s", route)
		}
	}

	for _, schema := range []string{
		"MessagingParticipant",
		"ProfessionalMessageReference",
		"ProfessionalMessage",
		"ProfessionalConversation",
		"MessagingWorkspace",
		"MessagingRecipientPage",
		"MessagingSend",
		"MessagingSendResult",
		"ConversationPreferences",
	} {
		if _, ok := contract.Components.Schemas[schema]; !ok {
			t.Fatalf("missing messaging OpenAPI schema %s", schema)
		}
	}
}
