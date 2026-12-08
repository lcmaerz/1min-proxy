package handlers

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/lcmaerz/1min-proxy/internal/assets"
	"github.com/lcmaerz/1min-proxy/internal/catalog"
	"github.com/lcmaerz/1min-proxy/internal/config"
	"github.com/lcmaerz/1min-proxy/internal/onemin"
	"github.com/lcmaerz/1min-proxy/internal/openai"
)

func newTestDeps(t *testing.T, upstream *httptest.Server) Dependencies {
	t.Helper()
	cfg := config.Config{
		DefaultChatModel:  "gpt-4o-mini",
		DefaultImageModel: "black-forest-labs/flux-schnell",
		MaxUploadBytes:    50 * 1024 * 1024,
		RequestTimeout:    10 * time.Second,
	}
	httpClient := &http.Client{Timeout: cfg.RequestTimeout}
	client := onemin.NewClient(upstream.URL, httpClient)
	return Dependencies{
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
}

func TestGolden_NonStreamingChatJSON(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"aiRecord":{"uuid":"u1","model":"gpt-4o-mini","type":"UNIFY_CHAT_WITH_AI","status":"SUCCESS","aiRecordDetail":{"resultObject":["Hello!"]}}}`))
	}))
	defer upstream.Close()

	h := ChatCompletionsHandler(newTestDeps(t, upstream))

	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{
		"model":"gpt-4o-mini",
		"messages":[{"role":"user","content":"hi"}]
	}`))
	req.Header.Set("Authorization", "Bearer test-key")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 got %d body=%s", rec.Code, rec.Body.String())
	}

	var resp openai.ChatCompletionResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode: %v", err)
	}

	if !strings.HasPrefix(resp.ID, "chatcmpl-") {
		t.Errorf("id should start with chatcmpl-, got %q", resp.ID)
	}
	if resp.Object != "chat.completion" {
		t.Errorf("object should be chat.completion, got %q", resp.Object)
	}
	if resp.Created == 0 {
		t.Error("created should be non-zero")
	}
	if resp.Model != "gpt-4o-mini" {
		t.Errorf("model should be gpt-4o-mini, got %q", resp.Model)
	}
	if len(resp.Choices) != 1 {
		t.Fatalf("expected 1 choice, got %d", len(resp.Choices))
	}
	c := resp.Choices[0]
	if c.Index != 0 {
		t.Errorf("choice index should be 0, got %d", c.Index)
	}
	if c.Message == nil {
		t.Fatal("choice.message should be present")
	}
	if c.Message.Role != "assistant" {
		t.Errorf("message.role should be assistant, got %q", c.Message.Role)
	}
	if c.Message.Content == "" {
		t.Error("message.content should be non-empty")
	}
	if c.FinishReason == nil || *c.FinishReason != "stop" {
		t.Errorf("finish_reason should be stop, got %v", c.FinishReason)
	}
	if resp.Usage == nil {
		t.Fatal("usage should be present")
	}
	if resp.Usage.PromptTokens <= 0 {
		t.Errorf("prompt_tokens should be positive, got %d", resp.Usage.PromptTokens)
	}
	if resp.Usage.CompletionTokens <= 0 {
		t.Errorf("completion_tokens should be positive, got %d", resp.Usage.CompletionTokens)
	}
	if resp.Usage.TotalTokens != resp.Usage.PromptTokens+resp.Usage.CompletionTokens {
		t.Errorf("total_tokens should be sum of prompt+completion, got %d", resp.Usage.TotalTokens)
	}
}

func TestGolden_StreamingSSESequence(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("event: content\ndata: {\"content\":\"Hello\"}\n\n"))
		_, _ = w.Write([]byte("event: content\ndata: {\"content\":\" world\"}\n\n"))
		_, _ = w.Write([]byte("event: done\ndata: {}\n\n"))
	}))
	defer upstream.Close()

	h := ChatCompletionsHandler(newTestDeps(t, upstream))

	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{
		"model":"gpt-4o-mini","stream":true,
		"messages":[{"role":"user","content":"hi"}]
	}`))
	req.Header.Set("Authorization", "Bearer test-key")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 got %d body=%s", rec.Code, rec.Body.String())
	}

	body := rec.Body.String()
	lines := strings.Split(body, "\n")

	chunks := make([]openai.ChatCompletionResponse, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "data: ") || line == "data: [DONE]" {
			continue
		}
		jsonData := strings.TrimPrefix(line, "data: ")
		var chunk openai.ChatCompletionResponse
		if err := json.Unmarshal([]byte(jsonData), &chunk); err != nil {
			t.Fatalf("failed to decode chunk: %v\nraw: %s", err, jsonData)
		}
		chunks = append(chunks, chunk)
	}

	if len(chunks) < 3 {
		t.Fatalf("expected at least 3 chunks (role + content + stop), got %d\nbody:\n%s", len(chunks), body)
	}

	roleChunk := chunks[0]
	if len(roleChunk.Choices) != 1 || roleChunk.Choices[0].Delta == nil {
		t.Fatalf("first chunk should have role delta")
	}
	if roleChunk.Choices[0].Delta.Role != "assistant" {
		t.Errorf("first chunk role should be assistant, got %q", roleChunk.Choices[0].Delta.Role)
	}

	for _, chunk := range chunks {
		if chunk.Object != "chat.completion.chunk" {
			t.Errorf("all chunks should be chat.completion.chunk, got %q", chunk.Object)
		}
		if !strings.HasPrefix(chunk.ID, "chatcmpl-") {
			t.Errorf("chunk id should start with chatcmpl-, got %q", chunk.ID)
		}
	}

	lastChunk := chunks[len(chunks)-1]
	if lastChunk.Choices[0].FinishReason == nil || *lastChunk.Choices[0].FinishReason != "stop" {
		t.Errorf("last chunk should have finish_reason=stop")
	}

	if !strings.Contains(body, "data: [DONE]") {
		t.Error("stream should end with data: [DONE]")
	}
}

func TestGolden_ModelNotFoundError(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		t.Fatal("upstream should not be called")
	}))
	defer upstream.Close()

	h := ChatCompletionsHandler(newTestDeps(t, upstream))

	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{
		"model":"not-a-real-model",
		"messages":[{"role":"user","content":"hi"}]
	}`))
	req.Header.Set("Authorization", "Bearer test-key")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 got %d", rec.Code)
	}

	var env openai.ErrorEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("failed to decode error: %v", err)
	}
	if env.Error.Type != "invalid_request_error" {
		t.Errorf("error.type should be invalid_request_error, got %q", env.Error.Type)
	}
	if env.Error.Code != "model_not_found" {
		t.Errorf("error.code should be model_not_found, got %q", env.Error.Code)
	}
	if env.Error.Param != "model" {
		t.Errorf("error.param should be model, got %q", env.Error.Param)
	}
	if !strings.Contains(env.Error.Message, "not-a-real-model") {
		t.Errorf("error.message should contain model name: %q", env.Error.Message)
	}
}

func TestGolden_AuthError(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		t.Fatal("upstream should not be called")
	}))
	defer upstream.Close()

	h := ChatCompletionsHandler(newTestDeps(t, upstream))

	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{
		"model":"gpt-4o-mini",
		"messages":[{"role":"user","content":"hi"}]
	}`))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 got %d", rec.Code)
	}

	var env openai.ErrorEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("failed to decode: %v", err)
	}
	if env.Error.Type != "authentication_error" {
		t.Errorf("expected authentication_error, got %q", env.Error.Type)
	}
}

func TestGolden_ModelsListShape(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		resp := onemin.ModelsListResponse{
			Models: []onemin.ModelEntry{
				{ModelID: "gpt-4o-mini", Name: "GPT-4o Mini", Provider: "openai"},
				{ModelID: "claude-3-sonnet", Name: "Claude 3", Provider: "anthropic"},
			},
			Total: 2,
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer upstream.Close()

	h := ModelsHandler(newTestDeps(t, upstream))
	req := httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var resp openai.ModelsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode: %v", err)
	}
	if resp.Object != "list" {
		t.Errorf("object should be list, got %q", resp.Object)
	}
	for _, m := range resp.Data {
		if m.Object != "model" {
			t.Errorf("model.object should be model, got %q", m.Object)
		}
		if m.ID == "" {
			t.Error("model.id should be non-empty")
		}
		if m.OwnedBy == "" {
			t.Error("model.owned_by should be non-empty")
		}
		if m.Created == 0 {
			t.Error("model.created should be non-zero")
		}
	}
}

func TestGolden_StreamingWithUsage(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("event: content\ndata: {\"content\":\"test\"}\n\n"))
		_, _ = w.Write([]byte("event: done\ndata: {}\n\n"))
	}))
	defer upstream.Close()

	h := ChatCompletionsHandler(newTestDeps(t, upstream))
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{
		"model":"gpt-4o-mini","stream":true,
		"stream_options":{"include_usage":true},
		"messages":[{"role":"user","content":"hi"}]
	}`))
	req.Header.Set("Authorization", "Bearer test-key")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	body := rec.Body.String()
	if !strings.Contains(body, `"prompt_tokens"`) {
		t.Errorf("expected usage chunk when include_usage is true:\n%s", body)
	}
}

func TestGolden_ExtraFieldsAccepted(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var payload map[string]any
		_ = json.Unmarshal(body, &payload)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"aiRecord":{"uuid":"u1","model":"gpt-4o-mini","type":"UNIFY_CHAT_WITH_AI","status":"SUCCESS","aiRecordDetail":{"resultObject":["ok"]}}}`))
	}))
	defer upstream.Close()

	h := ChatCompletionsHandler(newTestDeps(t, upstream))
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{
		"model":"gpt-4o-mini",
		"messages":[{"role":"user","content":"hi"}],
		"temperature":0.7,
		"frequency_penalty":0.5,
		"presence_penalty":0.3,
		"seed":42,
		"user":"test-user",
		"stop":["\n"],
		"n":1,
		"response_format":{"type":"json_object"},
		"logprobs":true,
		"top_logprobs":5
	}`))
	req.Header.Set("Authorization", "Bearer test-key")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 (extra fields should not cause errors), got %d body=%s", rec.Code, rec.Body.String())
	}
}
