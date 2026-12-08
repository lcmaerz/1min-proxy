package catalog

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/lcmaerz/1min-proxy/internal/onemin"
)

func TestModelCatalog_List(t *testing.T) {
	calls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		feature := r.URL.Query().Get("feature")
		var models []onemin.ModelEntry
		switch feature {
		case "UNIFY_CHAT_WITH_AI":
			models = []onemin.ModelEntry{
				{ModelID: "gpt-4o-mini", Name: "GPT-4o Mini", Provider: "openai", Features: []string{"UNIFY_CHAT_WITH_AI"}},
				{ModelID: "claude-3-sonnet", Name: "Claude 3 Sonnet", Provider: "anthropic", Features: []string{"UNIFY_CHAT_WITH_AI"}},
			}
		case "IMAGE_GENERATOR":
			models = []onemin.ModelEntry{
				{ModelID: "flux-schnell", Name: "FLUX Schnell", Provider: "bfl", Status: "ACTIVE", Features: []string{"IMAGE_GENERATOR"}},
				{ModelID: "flux-schnell-old", Name: "FLUX Schnell (old)", Provider: "bfl", Status: "DISABLED", Features: []string{"IMAGE_GENERATOR"}},
			}
		}
		resp := onemin.ModelsListResponse{Models: models, Total: len(models)}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer upstream.Close()

	client := onemin.NewClient(upstream.URL, &http.Client{Timeout: 5 * time.Second})
	cat := New(client, 1*time.Hour, nil)

	models := cat.List(context.Background())
	if len(models) != 3 {
		t.Fatalf("expected 3 models, got %d", len(models))
	}

	ids := make(map[string]bool)
	for _, m := range models {
		ids[m.ID] = true
	}
	for _, want := range []string{"gpt-4o-mini", "claude-3-sonnet", "flux-schnell"} {
		if !ids[want] {
			t.Errorf("expected model %q in catalog", want)
		}
	}
	if ids["flux-schnell-old"] {
		t.Error("expected DISABLED model to be excluded from catalog")
	}

	firstCalls := calls
	_ = cat.List(context.Background())
	if calls != firstCalls {
		t.Fatalf("expected cached result, but upstream was called again")
	}
}

func TestModelCatalog_Exists(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		resp := onemin.ModelsListResponse{
			Models: []onemin.ModelEntry{
				{ModelID: "gpt-4o", Name: "GPT-4o", Provider: "openai"},
			},
			Total: 1,
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer upstream.Close()

	client := onemin.NewClient(upstream.URL, &http.Client{Timeout: 5 * time.Second})
	cat := New(client, 1*time.Hour, nil)

	if !cat.Exists(context.Background(), "gpt-4o") {
		t.Fatal("expected gpt-4o to exist")
	}
	if cat.Exists(context.Background(), "banana") {
		t.Fatal("expected banana to not exist")
	}
}

func TestModelCatalog_DegradesToLastGood(t *testing.T) {
	failNext := false
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if failNext {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		resp := onemin.ModelsListResponse{
			Models: []onemin.ModelEntry{
				{ModelID: "gpt-4o", Name: "GPT-4o", Provider: "openai"},
			},
			Total: 1,
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer upstream.Close()

	client := onemin.NewClient(upstream.URL, &http.Client{Timeout: 5 * time.Second})
	cat := New(client, 1*time.Millisecond, nil)

	models := cat.List(context.Background())
	if len(models) != 1 {
		t.Fatalf("expected 1 model, got %d", len(models))
	}

	time.Sleep(5 * time.Millisecond)
	failNext = true

	models = cat.List(context.Background())
	if len(models) != 1 {
		t.Fatalf("expected degraded-to-cached 1 model, got %d", len(models))
	}
}

func TestModelCatalog_AllowedModels(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		resp := onemin.ModelsListResponse{
			Models: []onemin.ModelEntry{
				{ModelID: "gpt-4o-mini", Name: "GPT-4o Mini", Provider: "openai"},
				{ModelID: "claude-3-sonnet", Name: "Claude 3 Sonnet", Provider: "anthropic"},
				{ModelID: "gemini-pro", Name: "Gemini Pro", Provider: "google"},
			},
			Total: 3,
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer upstream.Close()

	client := onemin.NewClient(upstream.URL, &http.Client{Timeout: 5 * time.Second})
	cat := New(client, 1*time.Hour, []string{"gpt-4o-mini", "gemini-pro"})

	models := cat.List(context.Background())
	if len(models) != 2 {
		t.Fatalf("expected 2 models with allowlist, got %d", len(models))
	}
	ids := make(map[string]bool)
	for _, m := range models {
		ids[m.ID] = true
	}
	if !ids["gpt-4o-mini"] || !ids["gemini-pro"] {
		t.Errorf("expected gpt-4o-mini and gemini-pro, got %v", ids)
	}
	if ids["claude-3-sonnet"] {
		t.Error("claude-3-sonnet should be filtered out by allowlist")
	}

	if !cat.Exists(context.Background(), "gpt-4o-mini") {
		t.Error("gpt-4o-mini should exist with allowlist")
	}
	if cat.Exists(context.Background(), "claude-3-sonnet") {
		t.Error("claude-3-sonnet should not exist with allowlist")
	}
}

func TestModelCatalog_EmptyAllowlistReturnsAll(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		resp := onemin.ModelsListResponse{
			Models: []onemin.ModelEntry{
				{ModelID: "gpt-4o-mini", Name: "GPT-4o Mini", Provider: "openai"},
				{ModelID: "claude-3-sonnet", Name: "Claude 3 Sonnet", Provider: "anthropic"},
			},
			Total: 2,
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer upstream.Close()

	client := onemin.NewClient(upstream.URL, &http.Client{Timeout: 5 * time.Second})

	for _, allowlist := range [][]string{nil, {}, {""}} {
		cat := New(client, 1*time.Millisecond, allowlist)
		models := cat.List(context.Background())
		if len(models) < 2 {
			t.Errorf("with allowlist=%v: expected all models, got %d", allowlist, len(models))
		}
	}
}

func TestModelCatalog_Deduplication(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		resp := onemin.ModelsListResponse{
			Models: []onemin.ModelEntry{
				{ModelID: "gpt-4o", Name: "GPT-4o", Provider: "openai"},
			},
			Total: 1,
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer upstream.Close()

	client := onemin.NewClient(upstream.URL, &http.Client{Timeout: 5 * time.Second})
	cat := New(client, 1*time.Hour, nil)

	models := cat.List(context.Background())
	count := 0
	for _, m := range models {
		if m.ID == "gpt-4o" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("expected gpt-4o once, got %d", count)
	}
}
