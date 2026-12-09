package handlers

import (
	"bufio"
	"encoding/json"
	"io"
	"net/http"

	apierrors "github.com/lcmaerz/1min-proxy/internal/errors"
	"github.com/lcmaerz/1min-proxy/internal/openai"
	"github.com/lcmaerz/1min-proxy/internal/stream"
)

// useCompatBackend decides whether a chat request goes through 1min.ai's
// OpenAI-compatible endpoint (/openai/v1) instead of the native chat API.
// The compat endpoint is text-only and stateless, so requests with
// attachments or conversation headers stay on the native path.
func useCompatBackend(mode string, request openai.ChatCompletionRequest, hasAttachments bool, h http.Header) bool {
	switch mode {
	case "native":
		return false
	case "openai":
		return !hasAttachments
	}
	if len(request.Tools) == 0 || hasAttachments {
		return false
	}
	if wantsConversationCreation(h.Get("X-Create-Conversation")) {
		return false
	}
	return h.Get("X-Conversation-ID") == ""
}

func handleCompatChat(w http.ResponseWriter, r *http.Request, deps Dependencies, apiKey string, rawBody []byte, resolvedModel string, stream bool) {
	body, err := rewriteChatModel(rawBody, resolvedModel)
	if err != nil {
		apierrors.WriteBadRequest(w, "Invalid JSON body")
		return
	}

	if stream {
		upstream, err := deps.OneMin.OpenAIChatStream(r.Context(), apiKey, body)
		if err != nil {
			apierrors.Write(w, http.StatusBadGateway, "Failed upstream stream request", "api_error", "")
			return
		}
		defer upstream.Body.Close()
		if upstream.StatusCode >= 400 {
			raw, _ := io.ReadAll(upstream.Body)
			apierrors.WriteUpstreamMapped(w, upstream.StatusCode, raw)
			return
		}
		relayUpstreamSSE(w, upstream.Body)
		return
	}

	status, respBody, err := deps.OneMin.OpenAIChat(r.Context(), apiKey, body)
	if err != nil {
		apierrors.Write(w, http.StatusBadGateway, "Failed upstream request", "api_error", "")
		return
	}
	if status >= 400 {
		apierrors.WriteUpstreamMapped(w, status, respBody)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(respBody)
}

func rewriteChatModel(rawBody []byte, model string) ([]byte, error) {
	var payload map[string]any
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		return nil, err
	}
	payload["model"] = model
	return json.Marshal(payload)
}

func relayUpstreamSSE(w http.ResponseWriter, body io.Reader) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		apierrors.Write(w, http.StatusInternalServerError, "Streaming is not supported", "api_error", "")
		return
	}
	stream.SetSSEHeaders(w)
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		if _, err := w.Write(append(scanner.Bytes(), '\n')); err != nil {
			return
		}
		flusher.Flush()
	}
}
