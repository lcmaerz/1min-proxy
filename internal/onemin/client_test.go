package onemin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestClientChatWithAI_UsesChatEndpoint(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat-with-ai" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("isStreaming"); got != "" {
			t.Fatalf("did not expect isStreaming query, got %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"aiRecord":{"uuid":"u1","model":"gpt-4o-mini","type":"UNIFY_CHAT_WITH_AI","status":"SUCCESS","aiRecordDetail":{"resultObject":["ok"]}}}`))
	}))
	defer server.Close()

	client := NewClient(server.URL, &http.Client{Timeout: 5 * time.Second})
	_, status, _, err := client.ChatWithAI(context.Background(), "k", ChatRequest{
		Type:  "UNIFY_CHAT_WITH_AI",
		Model: "gpt-4o-mini",
		PromptObject: ChatPromptObject{
			Prompt: "hello",
		},
	}, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if status != http.StatusOK {
		t.Fatalf("expected 200, got %d", status)
	}
}

func TestClientChatWithAIStream_UsesStreamingQuery(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat-with-ai" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("isStreaming"); got != "true" {
			t.Fatalf("expected isStreaming=true, got %q", got)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("event: done\ndata: {}\n\n"))
	}))
	defer server.Close()

	client := NewClient(server.URL, &http.Client{Timeout: 5 * time.Second})
	resp, err := client.ChatWithAIStream(context.Background(), "k", ChatRequest{
		Type:  "UNIFY_CHAT_WITH_AI",
		Model: "gpt-4o-mini",
		PromptObject: ChatPromptObject{
			Prompt: "hello",
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
}

func TestClientCreateConversation_ParsesNestedConversationID(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/conversations" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"conversation":{"uuid":"conv-123"}}`))
	}))
	defer server.Close()

	client := NewClient(server.URL, &http.Client{Timeout: 5 * time.Second})
	id, status, _, err := client.CreateConversation(context.Background(), "k", "gpt-4o-mini")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if status != http.StatusOK {
		t.Fatalf("expected 200, got %d", status)
	}
	if id != "conv-123" {
		t.Fatalf("unexpected conversation id: %s", id)
	}
}
