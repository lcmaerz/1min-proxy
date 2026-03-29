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

	"github.com/maerzlc/1min-proxy/internal/assets"
	"github.com/maerzlc/1min-proxy/internal/config"
	"github.com/maerzlc/1min-proxy/internal/onemin"
)

func TestChatCompletionsHandler_NonStreaming(t *testing.T) {
	var captured map[string]any
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat-with-ai" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		body, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(body, &captured); err != nil {
			t.Fatalf("failed to decode request body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"aiRecord":{"uuid":"u1","model":"gpt-4o-mini","type":"CHAT_WITH_AI","status":"SUCCESS","aiRecordDetail":{"resultObject":["hello back"]}}}`))
	}))
	defer upstream.Close()

	cfg := config.Config{
		DefaultChatModel: "gpt-4o-mini",
		MaxUploadBytes:   50 * 1024 * 1024,
		RequestTimeout:   10 * time.Second,
	}
	httpClient := &http.Client{Timeout: cfg.RequestTimeout}
	client := onemin.NewClient(upstream.URL, httpClient)
	h := ChatCompletionsHandler(Dependencies{
		Config: cfg,
		OneMin: client,
		AssetUpload: &assets.Uploader{
			Client:         client,
			FetchHTTP:      httpClient,
			MaxUploadBytes: cfg.MaxUploadBytes,
		},
		HTTPClient: httpClient,
	})

	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{
		"model":"gpt-4o-mini",
		"temperature":0.3,
		"top_p":0.7,
		"max_tokens":256,
		"messages":[{"role":"user","content":"hello"}]
	}`))
	req.Header.Set("Authorization", "Bearer test-key")

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 got %d body=%s", rec.Code, rec.Body.String())
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte(`"chat.completion"`)) {
		t.Fatalf("expected chat completion response")
	}
	if captured["type"] != "UNIFY_CHAT_WITH_AI" {
		t.Fatalf("unexpected request type: %#v", captured["type"])
	}
	promptObject, ok := captured["promptObject"].(map[string]any)
	if !ok {
		t.Fatalf("promptObject missing in upstream request")
	}
	if _, ok := promptObject["conversationId"]; ok {
		t.Fatalf("did not expect conversationId by default")
	}
	if _, ok := promptObject["attachments"]; ok {
		t.Fatalf("did not expect attachments for text-only request")
	}
	settings, ok := promptObject["settings"].(map[string]any)
	if !ok {
		t.Fatalf("settings missing in upstream request")
	}
	history, ok := settings["historySettings"].(map[string]any)
	if !ok || history["isMixed"] != false {
		t.Fatalf("expected historySettings.isMixed=false, got %#v", settings["historySettings"])
	}
	web, ok := settings["webSearchSettings"].(map[string]any)
	if !ok || web["webSearch"] != false {
		t.Fatalf("expected webSearchSettings.webSearch=false, got %#v", settings["webSearchSettings"])
	}
	if promptObject["temperature"] != 0.3 {
		t.Fatalf("expected temperature=0.3, got %#v", promptObject["temperature"])
	}
	if promptObject["top_p"] != 0.7 {
		t.Fatalf("expected top_p=0.7, got %#v", promptObject["top_p"])
	}
	if promptObject["max_tokens"] != float64(256) {
		t.Fatalf("expected max_tokens=256, got %#v", promptObject["max_tokens"])
	}
}

func TestChatCompletionsHandler_Streaming(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat-with-ai" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if r.URL.Query().Get("isStreaming") != "true" {
			t.Fatalf("expected isStreaming=true query, got %s", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("event: content\ndata: {\"content\":\"hello\"}\n\n"))
		_, _ = w.Write([]byte("event: done\ndata: {}\n\n"))
	}))
	defer upstream.Close()

	cfg := config.Config{
		DefaultChatModel: "gpt-4o-mini",
		MaxUploadBytes:   50 * 1024 * 1024,
		RequestTimeout:   10 * time.Second,
	}
	httpClient := &http.Client{Timeout: cfg.RequestTimeout}
	client := onemin.NewClient(upstream.URL, httpClient)
	h := ChatCompletionsHandler(Dependencies{
		Config: cfg,
		OneMin: client,
		AssetUpload: &assets.Uploader{
			Client:         client,
			FetchHTTP:      httpClient,
			MaxUploadBytes: cfg.MaxUploadBytes,
		},
		HTTPClient: httpClient,
	})

	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{
		"model":"gpt-4o-mini",
		"stream":true,
		"messages":[{"role":"user","content":"hello"}]
	}`))
	req.Header.Set("Authorization", "Bearer test-key")

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 got %d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"chat.completion.chunk"`) {
		t.Fatalf("expected streaming chunk output")
	}
	if !strings.Contains(body, `"content":"hello"`) {
		t.Fatalf("expected streamed content in output: %s", body)
	}
	if !strings.Contains(body, "data: [DONE]") {
		t.Fatalf("expected [DONE] marker in output: %s", body)
	}
}

func TestChatCompletionsHandler_VisionAttachments(t *testing.T) {
	var captured map[string]any
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/assets":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"fileContent":{"path":"development/images/uploaded.png"}}`))
		case "/api/chat-with-ai":
			body, _ := io.ReadAll(r.Body)
			if err := json.Unmarshal(body, &captured); err != nil {
				t.Fatalf("failed to decode request body: %v", err)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"aiRecord":{"uuid":"u1","model":"gpt-4o-mini","type":"UNIFY_CHAT_WITH_AI","status":"SUCCESS","aiRecordDetail":{"resultObject":["vision ok"]}}}`))
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer upstream.Close()

	cfg := config.Config{
		DefaultChatModel: "gpt-4o-mini",
		MaxUploadBytes:   50 * 1024 * 1024,
		RequestTimeout:   10 * time.Second,
	}
	httpClient := &http.Client{Timeout: cfg.RequestTimeout}
	client := onemin.NewClient(upstream.URL, httpClient)
	h := ChatCompletionsHandler(Dependencies{
		Config: cfg,
		OneMin: client,
		AssetUpload: &assets.Uploader{
			Client:         client,
			FetchHTTP:      httpClient,
			MaxUploadBytes: cfg.MaxUploadBytes,
		},
		HTTPClient: httpClient,
	})

	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{
		"model":"gpt-4o-mini",
		"temperature":0.2,
		"messages":[
			{
				"role":"user",
				"content":[
					{"type":"text","text":"describe"},
					{"type":"image_url","image_url":{"url":"data:image/png;base64,aGVsbG8="}}
				]
			}
		]
	}`))
	req.Header.Set("Authorization", "Bearer test-key")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 got %d body=%s", rec.Code, rec.Body.String())
	}

	promptObject, ok := captured["promptObject"].(map[string]any)
	if !ok {
		t.Fatalf("promptObject missing in upstream request")
	}
	attachments, ok := promptObject["attachments"].(map[string]any)
	if !ok {
		t.Fatalf("attachments missing in upstream request")
	}
	images, ok := attachments["images"].([]any)
	if !ok || len(images) != 1 || images[0] != "development/images/uploaded.png" {
		t.Fatalf("unexpected attachments.images: %#v", attachments["images"])
	}
	if promptObject["temperature"] != 0.2 {
		t.Fatalf("expected temperature=0.2 for vision request, got %#v", promptObject["temperature"])
	}
}

func TestChatCompletionsHandler_ConversationIDHeader(t *testing.T) {
	var captured map[string]any
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat-with-ai" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		body, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(body, &captured); err != nil {
			t.Fatalf("failed to decode request body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"aiRecord":{"uuid":"u1","model":"gpt-4o-mini","type":"UNIFY_CHAT_WITH_AI","status":"SUCCESS","aiRecordDetail":{"resultObject":["ok"]}}}`))
	}))
	defer upstream.Close()

	cfg := config.Config{
		DefaultChatModel: "gpt-4o-mini",
		MaxUploadBytes:   50 * 1024 * 1024,
		RequestTimeout:   10 * time.Second,
	}
	httpClient := &http.Client{Timeout: cfg.RequestTimeout}
	client := onemin.NewClient(upstream.URL, httpClient)
	h := ChatCompletionsHandler(Dependencies{
		Config: cfg,
		OneMin: client,
		AssetUpload: &assets.Uploader{
			Client:         client,
			FetchHTTP:      httpClient,
			MaxUploadBytes: cfg.MaxUploadBytes,
		},
		HTTPClient: httpClient,
	})

	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{
		"model":"gpt-4o-mini",
		"messages":[{"role":"user","content":"hello"}]
	}`))
	req.Header.Set("Authorization", "Bearer test-key")
	req.Header.Set("X-Conversation-ID", "conv-123")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 got %d body=%s", rec.Code, rec.Body.String())
	}

	promptObject := captured["promptObject"].(map[string]any)
	if promptObject["conversationId"] != "conv-123" {
		t.Fatalf("expected promptObject.conversationId=conv-123, got %#v", promptObject["conversationId"])
	}
}

func TestChatCompletionsHandler_CreateConversation(t *testing.T) {
	var (
		conversationCalls int
		captured          map[string]any
	)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/conversations":
			conversationCalls++
			body, _ := io.ReadAll(r.Body)
			var payload map[string]any
			if err := json.Unmarshal(body, &payload); err != nil {
				t.Fatalf("failed to decode conversation body: %v", err)
			}
			if payload["type"] != "UNIFY_CHAT_WITH_AI" {
				t.Fatalf("unexpected conversation type: %#v", payload["type"])
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"conversationId":"conv-created"}`))
		case "/api/chat-with-ai":
			body, _ := io.ReadAll(r.Body)
			if err := json.Unmarshal(body, &captured); err != nil {
				t.Fatalf("failed to decode chat body: %v", err)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"aiRecord":{"uuid":"u1","model":"gpt-4o-mini","type":"UNIFY_CHAT_WITH_AI","status":"SUCCESS","aiRecordDetail":{"resultObject":["ok"]}}}`))
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer upstream.Close()

	cfg := config.Config{
		DefaultChatModel: "gpt-4o-mini",
		MaxUploadBytes:   50 * 1024 * 1024,
		RequestTimeout:   10 * time.Second,
	}
	httpClient := &http.Client{Timeout: cfg.RequestTimeout}
	client := onemin.NewClient(upstream.URL, httpClient)
	h := ChatCompletionsHandler(Dependencies{
		Config: cfg,
		OneMin: client,
		AssetUpload: &assets.Uploader{
			Client:         client,
			FetchHTTP:      httpClient,
			MaxUploadBytes: cfg.MaxUploadBytes,
		},
		HTTPClient: httpClient,
	})

	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{
		"model":"gpt-4o-mini",
		"messages":[{"role":"user","content":"hello"}]
	}`))
	req.Header.Set("Authorization", "Bearer test-key")
	req.Header.Set("X-Create-Conversation", "true")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 got %d body=%s", rec.Code, rec.Body.String())
	}
	if conversationCalls != 1 {
		t.Fatalf("expected one conversation call, got %d", conversationCalls)
	}
	if rec.Header().Get("X-Conversation-ID") != "conv-created" {
		t.Fatalf("expected X-Conversation-ID response header to be set")
	}
	promptObject := captured["promptObject"].(map[string]any)
	if promptObject["conversationId"] != "conv-created" {
		t.Fatalf("expected promptObject.conversationId=conv-created, got %#v", promptObject["conversationId"])
	}
}

func TestChatCompletionsHandler_BlocksUnsafeImageURL(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		t.Fatalf("upstream should not be called for blocked image URL")
	}))
	defer upstream.Close()

	cfg := config.Config{
		DefaultChatModel: "gpt-4o-mini",
		MaxUploadBytes:   50 * 1024 * 1024,
		RequestTimeout:   10 * time.Second,
	}
	httpClient := &http.Client{Timeout: cfg.RequestTimeout}
	client := onemin.NewClient(upstream.URL, httpClient)
	h := ChatCompletionsHandler(Dependencies{
		Config: cfg,
		OneMin: client,
		AssetUpload: &assets.Uploader{
			Client:         client,
			FetchHTTP:      httpClient,
			MaxUploadBytes: cfg.MaxUploadBytes,
		},
		HTTPClient: httpClient,
	})

	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{
		"model":"gpt-4o-mini",
		"messages":[
			{
				"role":"user",
				"content":[
					{"type":"text","text":"describe"},
					{"type":"image_url","image_url":{"url":"http://127.0.0.1:8080/private.png"}}
				]
			}
		]
	}`))
	req.Header.Set("Authorization", "Bearer test-key")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 got %d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(strings.ToLower(rec.Body.String()), "url not allowed") {
		t.Fatalf("expected URL not allowed error, got %s", rec.Body.String())
	}
}

func TestChatCompletionsHandler_FileAttachments(t *testing.T) {
	var captured map[string]any
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat-with-ai" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		body, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(body, &captured); err != nil {
			t.Fatalf("failed to decode request body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"aiRecord":{"uuid":"u1","model":"gpt-4o-mini","type":"UNIFY_CHAT_WITH_AI","status":"SUCCESS","aiRecordDetail":{"resultObject":["ok"]}}}`))
	}))
	defer upstream.Close()

	cfg := config.Config{
		DefaultChatModel: "gpt-4o-mini",
		MaxUploadBytes:   50 * 1024 * 1024,
		RequestTimeout:   10 * time.Second,
	}
	httpClient := &http.Client{Timeout: cfg.RequestTimeout}
	client := onemin.NewClient(upstream.URL, httpClient)
	h := ChatCompletionsHandler(Dependencies{
		Config: cfg,
		OneMin: client,
		AssetUpload: &assets.Uploader{
			Client:         client,
			FetchHTTP:      httpClient,
			MaxUploadBytes: cfg.MaxUploadBytes,
		},
		HTTPClient: httpClient,
	})

	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{
		"model":"gpt-4o-mini",
		"messages":[
			{
				"role":"user",
				"content":[
					{"type":"text","text":"summarize"},
					{"type":"input_file","input_file":{"file_id":"file-abc"}}
				]
			}
		]
	}`))
	req.Header.Set("Authorization", "Bearer test-key")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 got %d body=%s", rec.Code, rec.Body.String())
	}

	promptObject := captured["promptObject"].(map[string]any)
	attachments, ok := promptObject["attachments"].(map[string]any)
	if !ok {
		t.Fatalf("attachments missing in upstream request")
	}
	files, ok := attachments["files"].([]any)
	if !ok || len(files) != 1 || files[0] != "file-abc" {
		t.Fatalf("unexpected attachments.files: %#v", attachments["files"])
	}
}

func TestChatCompletionsHandler_RemoteImageAttachment(t *testing.T) {
	var captured map[string]any
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/assets":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"fileContent":{"path":"development/images/remote.png"}}`))
		case "/api/chat-with-ai":
			body, _ := io.ReadAll(r.Body)
			if err := json.Unmarshal(body, &captured); err != nil {
				t.Fatalf("failed to decode request body: %v", err)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"aiRecord":{"uuid":"u1","model":"gpt-4o-mini","type":"UNIFY_CHAT_WITH_AI","status":"SUCCESS","aiRecordDetail":{"resultObject":["ok"]}}}`))
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer upstream.Close()

	cfg := config.Config{
		DefaultChatModel: "gpt-4o-mini",
		MaxUploadBytes:   50 * 1024 * 1024,
		RequestTimeout:   10 * time.Second,
	}

	httpClient := &http.Client{
		Timeout: cfg.RequestTimeout,
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if req.URL.Hostname() == "8.8.8.8" {
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"image/png"}},
					Body:       io.NopCloser(strings.NewReader("png-bytes")),
				}, nil
			}
			return http.DefaultTransport.RoundTrip(req)
		}),
	}

	client := onemin.NewClient(upstream.URL, httpClient)
	h := ChatCompletionsHandler(Dependencies{
		Config: cfg,
		OneMin: client,
		AssetUpload: &assets.Uploader{
			Client:         client,
			FetchHTTP:      httpClient,
			MaxUploadBytes: cfg.MaxUploadBytes,
		},
		HTTPClient: httpClient,
	})

	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{
		"model":"gpt-4o-mini",
		"messages":[
			{
				"role":"user",
				"content":[
					{"type":"text","text":"describe"},
					{"type":"image_url","image_url":{"url":"https://8.8.8.8/test.png"}}
				]
			}
		]
	}`))
	req.Header.Set("Authorization", "Bearer test-key")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 got %d body=%s", rec.Code, rec.Body.String())
	}

	promptObject := captured["promptObject"].(map[string]any)
	attachments, ok := promptObject["attachments"].(map[string]any)
	if !ok {
		t.Fatalf("attachments missing in upstream request")
	}
	images, ok := attachments["images"].([]any)
	if !ok || len(images) != 1 || images[0] != "development/images/remote.png" {
		t.Fatalf("unexpected attachments.images: %#v", attachments["images"])
	}
}

func TestChatCompletionsHandler_UnknownModelRejected(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		t.Fatalf("upstream should not be called for unknown model")
	}))
	defer upstream.Close()

	cfg := config.Config{
		DefaultChatModel: "gpt-4o-mini",
		MaxUploadBytes:   50 * 1024 * 1024,
		RequestTimeout:   10 * time.Second,
	}
	httpClient := &http.Client{Timeout: cfg.RequestTimeout}
	client := onemin.NewClient(upstream.URL, httpClient)
	h := ChatCompletionsHandler(Dependencies{
		Config: cfg,
		OneMin: client,
		AssetUpload: &assets.Uploader{
			Client:         client,
			FetchHTTP:      httpClient,
			MaxUploadBytes: cfg.MaxUploadBytes,
		},
		HTTPClient: httpClient,
	})

	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{
		"model":"banana-model",
		"messages":[{"role":"user","content":"hello"}]
	}`))
	req.Header.Set("Authorization", "Bearer test-key")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 got %d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "model_not_found") {
		t.Fatalf("expected model_not_found code: %s", body)
	}
	if !strings.Contains(body, "banana-model") {
		t.Fatalf("expected model name in error: %s", body)
	}
}

func TestChatCompletionsHandler_EmptyModelUsesDefault(t *testing.T) {
	var captured map[string]any
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &captured)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"aiRecord":{"uuid":"u1","model":"gpt-4o-mini","type":"UNIFY_CHAT_WITH_AI","status":"SUCCESS","aiRecordDetail":{"resultObject":["ok"]}}}`))
	}))
	defer upstream.Close()

	cfg := config.Config{
		DefaultChatModel: "gpt-4o-mini",
		MaxUploadBytes:   50 * 1024 * 1024,
		RequestTimeout:   10 * time.Second,
	}
	httpClient := &http.Client{Timeout: cfg.RequestTimeout}
	client := onemin.NewClient(upstream.URL, httpClient)
	h := ChatCompletionsHandler(Dependencies{
		Config: cfg,
		OneMin: client,
		AssetUpload: &assets.Uploader{
			Client:         client,
			FetchHTTP:      httpClient,
			MaxUploadBytes: cfg.MaxUploadBytes,
		},
		HTTPClient: httpClient,
	})

	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{
		"messages":[{"role":"user","content":"hello"}]
	}`))
	req.Header.Set("Authorization", "Bearer test-key")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 got %d body=%s", rec.Code, rec.Body.String())
	}
	if captured["model"] != "gpt-4o-mini" {
		t.Fatalf("expected default model in upstream request, got %v", captured["model"])
	}
}
