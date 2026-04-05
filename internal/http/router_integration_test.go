package proxyhttp

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/maerzlc/1min-proxy/internal/assets"
	"github.com/maerzlc/1min-proxy/internal/catalog"
	"github.com/maerzlc/1min-proxy/internal/config"
	"github.com/maerzlc/1min-proxy/internal/handlers"
	"github.com/maerzlc/1min-proxy/internal/onemin"
	"github.com/maerzlc/1min-proxy/internal/openai"
)

func newRouterWithUpstream(t *testing.T, upstream *httptest.Server) http.Handler {
	t.Helper()
	cfg := config.Config{
		DefaultChatModel:  "gpt-4o-mini",
		DefaultImageModel: "black-forest-labs/flux-schnell",
		MaxUploadBytes:    50 * 1024 * 1024,
		RequestTimeout:    10 * time.Second,
		CORSOrigin:        "*",
		LogLevel:          "error",
		UpstreamBaseURL:   upstream.URL,
	}
	httpClient := &http.Client{Timeout: cfg.RequestTimeout}
	client := onemin.NewClient(upstream.URL, httpClient)
	deps := handlers.Dependencies{
		Config: cfg,
		OneMin: client,
		AssetUpload: &assets.Uploader{
			Client:         client,
			FetchHTTP:      httpClient,
			MaxUploadBytes: cfg.MaxUploadBytes,
		},
		HTTPClient:   httpClient,
		ModelCatalog: catalog.New(client, 1*time.Hour, nil),
	}
	return NewRouter(deps)
}

func TestRouter_ModelsEndpoint(t *testing.T) {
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

	router := newRouterWithUpstream(t, upstream)
	req := httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 got %d", rec.Code)
	}

	var resp openai.ModelsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Object != "list" {
		t.Errorf("expected list, got %q", resp.Object)
	}
	if len(resp.Data) == 0 {
		t.Error("expected non-empty models list")
	}
}

func TestRouter_ChatCompletions(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/models":
			resp := onemin.ModelsListResponse{Models: nil, Total: 0}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(resp)
		case "/api/chat-with-ai":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"aiRecord":{"uuid":"u1","model":"gpt-4o-mini","type":"UNIFY_CHAT_WITH_AI","status":"SUCCESS","aiRecordDetail":{"resultObject":["Hello!"]}}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstream.Close()

	router := newRouterWithUpstream(t, upstream)
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{
		"model":"gpt-4o-mini",
		"messages":[{"role":"user","content":"hi"}]
	}`))
	req.Header.Set("Authorization", "Bearer test-key")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 got %d body=%s", rec.Code, rec.Body.String())
	}

	var resp openai.ChatCompletionResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Object != "chat.completion" {
		t.Errorf("expected chat.completion, got %q", resp.Object)
	}
}

func TestRouter_CORSPreflight(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {}))
	defer upstream.Close()

	router := newRouterWithUpstream(t, upstream)
	req := httptest.NewRequest(http.MethodOptions, "/v1/chat/completions", nil)
	req.Header.Set("Origin", "https://example.com")
	req.Header.Set("Access-Control-Request-Method", "POST")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", rec.Code)
	}
	acao := rec.Header().Get("Access-Control-Allow-Origin")
	if acao != "*" {
		t.Errorf("expected CORS origin *, got %q", acao)
	}
	acah := rec.Header().Get("Access-Control-Allow-Headers")
	if !strings.Contains(acah, "Authorization") {
		t.Errorf("CORS should allow Authorization header, got %q", acah)
	}
	if !strings.Contains(acah, "User-Agent") {
		t.Errorf("CORS should allow User-Agent header for browser preflight, got %q", acah)
	}
}

func TestRouter_AuthRejection(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		t.Fatal("upstream should not be called")
	}))
	defer upstream.Close()

	router := newRouterWithUpstream(t, upstream)
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{
		"model":"gpt-4o-mini",
		"messages":[{"role":"user","content":"hi"}]
	}`))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	var env openai.ErrorEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if env.Error.Type != "authentication_error" {
		t.Errorf("expected authentication_error, got %q", env.Error.Type)
	}
}

func TestRouter_UnknownModelRejection(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		t.Fatal("upstream should not be called")
	}))
	defer upstream.Close()

	router := newRouterWithUpstream(t, upstream)
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{
		"model":"banana-model",
		"messages":[{"role":"user","content":"hi"}]
	}`))
	req.Header.Set("Authorization", "Bearer test-key")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d body=%s", rec.Code, rec.Body.String())
	}
	var env openai.ErrorEnvelope
	_ = json.Unmarshal(rec.Body.Bytes(), &env)
	if env.Error.Code != "model_not_found" {
		t.Errorf("expected model_not_found, got %q", env.Error.Code)
	}
}

func TestRouter_UnknownImageModelRejection(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		t.Fatal("upstream should not be called")
	}))
	defer upstream.Close()

	router := newRouterWithUpstream(t, upstream)
	req := httptest.NewRequest(http.MethodPost, "/v1/images/generations", bytes.NewBufferString(`{
		"model":"not-an-image-model",
		"prompt":"test"
	}`))
	req.Header.Set("Authorization", "Bearer test-key")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestRouter_HealthzAndReadyz(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()

	router := newRouterWithUpstream(t, upstream)

	for _, path := range []string{"/healthz", "/readyz"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("%s: expected 200, got %d", path, rec.Code)
		}
	}
}
