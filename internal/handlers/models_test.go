package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/lcmaerz/1min-proxy/internal/catalog"
	"github.com/lcmaerz/1min-proxy/internal/config"
	"github.com/lcmaerz/1min-proxy/internal/onemin"
	"github.com/lcmaerz/1min-proxy/internal/openai"
)

func TestModelRetrieveHandler_Found(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		resp := onemin.ModelsListResponse{
			Models: []onemin.ModelEntry{
				{ModelID: "gpt-4o-mini", Name: "GPT-4o Mini", Provider: "openai"},
			},
			Total: 1,
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer upstream.Close()

	client := onemin.NewClient(upstream.URL, &http.Client{Timeout: 5 * time.Second})
	cat := catalog.New(client, 1*time.Hour, nil)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/models/{model}", ModelRetrieveHandler(Dependencies{
		Config:       config.Config{},
		ModelCatalog: cat,
	}))

	req := httptest.NewRequest(http.MethodGet, "/v1/models/gpt-4o-mini", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}
	var model openai.Model
	if err := json.Unmarshal(rec.Body.Bytes(), &model); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if model.ID != "gpt-4o-mini" {
		t.Errorf("expected gpt-4o-mini, got %q", model.ID)
	}
	if model.Object != "model" {
		t.Errorf("expected object=model, got %q", model.Object)
	}
}

func TestModelRetrieveHandler_NotFound(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		resp := onemin.ModelsListResponse{Models: nil, Total: 0}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer upstream.Close()

	client := onemin.NewClient(upstream.URL, &http.Client{Timeout: 5 * time.Second})
	cat := catalog.New(client, 1*time.Hour, nil)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/models/{model}", ModelRetrieveHandler(Dependencies{
		Config:       config.Config{},
		ModelCatalog: cat,
	}))

	req := httptest.NewRequest(http.MethodGet, "/v1/models/nonexistent", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

func TestModelsHandler_Dynamic(t *testing.T) {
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
	cat := catalog.New(client, 1*time.Hour, nil)

	h := ModelsHandler(Dependencies{
		Config:       config.Config{},
		ModelCatalog: cat,
	})

	req := httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 got %d body=%s", rec.Code, rec.Body.String())
	}

	var resp openai.ModelsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if resp.Object != "list" {
		t.Fatalf("expected object=list, got %q", resp.Object)
	}
	if len(resp.Data) < 2 {
		t.Fatalf("expected at least 2 models, got %d", len(resp.Data))
	}

	ids := make(map[string]bool)
	for _, m := range resp.Data {
		ids[m.ID] = true
		if m.Object != "model" {
			t.Errorf("model %q: expected object=model, got %q", m.ID, m.Object)
		}
	}
	if !ids["gpt-4o-mini"] || !ids["claude-3-sonnet"] {
		t.Fatalf("expected gpt-4o-mini and claude-3-sonnet in response, got %v", ids)
	}
}
