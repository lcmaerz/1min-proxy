package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/lcmaerz/1min-proxy/internal/assets"
	"github.com/lcmaerz/1min-proxy/internal/config"
	"github.com/lcmaerz/1min-proxy/internal/onemin"
)

type chatUpstreamState struct {
	native     int
	compat     int
	compatBody map[string]any
	authHeader string
}

func newChatUpstream(t *testing.T, state *chatUpstreamState) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/openai/v1/chat/completions":
			state.compat++
			state.authHeader = r.Header.Get("Authorization")
			body := map[string]any{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			state.compatBody = body
			if body["stream"] == true {
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = fmt.Fprint(w, "data: {\"id\":\"chatcmpl-x\",\"object\":\"chat.completion.chunk\",\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\"}}]}\n\n")
				_, _ = fmt.Fprint(w, "data: {\"id\":\"chatcmpl-x\",\"object\":\"chat.completion.chunk\",\"choices\":[{\"index\":0,\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"call_1\",\"type\":\"function\",\"function\":{\"name\":\"get_weather\",\"arguments\":\"{\\\"city\\\":\\\"Paris\\\"}\"}}]}}]}\n\n")
				_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"chatcmpl-compat","object":"chat.completion","created":1,"model":"gpt-4o-mini","choices":[{"index":0,"message":{"role":"assistant","content":null,"tool_calls":[{"id":"call_1","type":"function","function":{"name":"get_weather","arguments":"{\"city\":\"Paris\"}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15}}`))
		case "/api/chat-with-ai":
			state.native++
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"aiRecord":{"uuid":"u1","model":"gpt-4o-mini","type":"UNIFY_CHAT_WITH_AI","status":"SUCCESS","aiRecordDetail":{"resultObject":["native reply"]}}}`))
		case "/api/assets":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"asset":{"key":"images/uploaded.png"},"fileContent":{"path":"images/uploaded.png","type":"image/png"}}`))
		default:
			t.Errorf("unexpected upstream path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
}

func newChatTestHandler(upstreamURL, backend string) http.Handler {
	cfg := config.Config{
		DefaultChatModel: "gpt-4o-mini",
		ChatBackend:      backend,
		MaxUploadBytes:   2 * 1024 * 1024,
		RequestTimeout:   10 * time.Second,
	}
	httpClient := &http.Client{Timeout: cfg.RequestTimeout}
	client := onemin.NewClient(upstreamURL, httpClient)
	return ChatCompletionsHandler(Dependencies{
		Config: cfg,
		OneMin: client,
		AssetUpload: &assets.Uploader{
			Client:         client,
			FetchHTTP:      httpClient,
			MaxUploadBytes: cfg.MaxUploadBytes,
		},
		HTTPClient: httpClient,
	})
}

func runChatRequest(t *testing.T, h http.Handler, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(body))
	req.Header.Set("Authorization", "Bearer test-key")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

const toolsJSON = `"tools":[{"type":"function","function":{"name":"get_weather","description":"Get weather","parameters":{"type":"object","properties":{"city":{"type":"string"}},"required":["city"]}}}],"tool_choice":"auto"`

func TestChatCompletions_ToolsRouteToCompat(t *testing.T) {
	state := &chatUpstreamState{}
	upstream := newChatUpstream(t, state)
	defer upstream.Close()

	rec := runChatRequest(t, newChatTestHandler(upstream.URL, ""),
		`{"model":"gpt-4o-mini","messages":[{"role":"user","content":"Weather in Paris?"}],`+toolsJSON+`}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 got %d body=%s", rec.Code, rec.Body.String())
	}
	if state.compat != 1 || state.native != 0 {
		t.Fatalf("expected compat only, got compat=%d native=%d", state.compat, state.native)
	}
	if state.authHeader != "Bearer test-key" {
		t.Fatalf("expected Bearer auth to upstream, got %q", state.authHeader)
	}
	if state.compatBody["model"] != "gpt-4o-mini" {
		t.Fatalf("expected model rewritten in compat body, got %v", state.compatBody["model"])
	}
	if !strings.Contains(rec.Body.String(), `"tool_calls"`) {
		t.Fatalf("expected tool_calls passthrough, body=%s", rec.Body.String())
	}
}

func TestChatCompletions_NoToolsUsesNative(t *testing.T) {
	state := &chatUpstreamState{}
	upstream := newChatUpstream(t, state)
	defer upstream.Close()

	rec := runChatRequest(t, newChatTestHandler(upstream.URL, ""),
		`{"model":"gpt-4o-mini","messages":[{"role":"user","content":"hello"}]}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 got %d body=%s", rec.Code, rec.Body.String())
	}
	if state.native != 1 || state.compat != 0 {
		t.Fatalf("expected native only, got compat=%d native=%d", state.compat, state.native)
	}
	if !strings.Contains(rec.Body.String(), "native reply") {
		t.Fatalf("expected native response, body=%s", rec.Body.String())
	}
}

func TestChatCompletions_NativeBackendForcesNative(t *testing.T) {
	state := &chatUpstreamState{}
	upstream := newChatUpstream(t, state)
	defer upstream.Close()

	rec := runChatRequest(t, newChatTestHandler(upstream.URL, "native"),
		`{"model":"gpt-4o-mini","messages":[{"role":"user","content":"Weather?"}],`+toolsJSON+`}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 got %d body=%s", rec.Code, rec.Body.String())
	}
	if state.native != 1 || state.compat != 0 {
		t.Fatalf("expected native only with CHAT_BACKEND=native, got compat=%d native=%d", state.compat, state.native)
	}
}

func TestChatCompletions_ToolsWithImageStayNative(t *testing.T) {
	state := &chatUpstreamState{}
	upstream := newChatUpstream(t, state)
	defer upstream.Close()

	body := `{"model":"gpt-4o-mini","messages":[{"role":"user","content":[` +
		`{"type":"text","text":"What is this?"},` +
		`{"type":"image_url","image_url":{"url":"data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="}}]` +
		`}],` + toolsJSON + `}`

	rec := runChatRequest(t, newChatTestHandler(upstream.URL, ""), body)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 got %d body=%s", rec.Code, rec.Body.String())
	}
	if state.native != 1 || state.compat != 0 {
		t.Fatalf("expected native only with attachments, got compat=%d native=%d", state.compat, state.native)
	}
}

func TestChatCompletions_CompatStreamPassthrough(t *testing.T) {
	state := &chatUpstreamState{}
	upstream := newChatUpstream(t, state)
	defer upstream.Close()

	rec := runChatRequest(t, newChatTestHandler(upstream.URL, ""),
		`{"model":"gpt-4o-mini","stream":true,"messages":[{"role":"user","content":"Weather?"}],`+toolsJSON+`}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 got %d body=%s", rec.Code, rec.Body.String())
	}
	if state.compat != 1 || state.native != 0 {
		t.Fatalf("expected compat stream, got compat=%d native=%d", state.compat, state.native)
	}
	got := rec.Body.String()
	if !strings.Contains(got, "data: ") || !strings.Contains(got, `"tool_calls"`) || !strings.Contains(got, "[DONE]") {
		t.Fatalf("expected SSE passthrough with tool_calls and DONE, body=%s", got)
	}
}
