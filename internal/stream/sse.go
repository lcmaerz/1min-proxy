package stream

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/lcmaerz/1min-proxy/internal/openai"
)

func SetSSEHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
}

var errUpstreamDone = errors.New("upstream stream done")

func ConsumeUpstreamSSE(body io.Reader, onChunk func(string) error, onError func(string)) error {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 0, 64*1024), 2*1024*1024)
	currentEvent := ""
	dataLines := make([]string, 0, 1)

	processEvent := func() error {
		if len(dataLines) == 0 {
			return nil
		}
		data := strings.TrimSpace(strings.Join(dataLines, "\n"))
		dataLines = dataLines[:0]
		if data == "" {
			return nil
		}
		event := strings.ToLower(strings.TrimSpace(currentEvent))

		switch event {
		case "content":
			content := contentFromPayload(data)
			if content == "" {
				return nil
			}
			return onChunk(content)
		case "result":
			content := resultFromPayload(data)
			if content == "" {
				return nil
			}
			return onChunk(content)
		case "error":
			if onError != nil {
				onError(errorMessageFromPayload(data))
			}
			return errUpstreamDone
		case "done":
			return errUpstreamDone
		default:
			return consumeRawChunk(data, onChunk)
		}
	}

	for scanner.Scan() {
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, ":") || strings.HasPrefix(trimmed, "id:") {
			continue
		}
		if strings.HasPrefix(trimmed, "event:") {
			currentEvent = strings.TrimSpace(strings.TrimPrefix(trimmed, "event:"))
			continue
		}
		if strings.HasPrefix(trimmed, "data:") {
			dataLines = append(dataLines, strings.TrimSpace(strings.TrimPrefix(trimmed, "data:")))
			continue
		}
		if trimmed == "" {
			if err := processEvent(); err != nil {
				if errors.Is(err, errUpstreamDone) {
					return nil
				}
				return err
			}
			currentEvent = ""
			continue
		}

		// Legacy providers sometimes emit raw chunks without SSE prefixes.
		dataLines = append(dataLines, trimmed)
	}
	if err := processEvent(); err != nil {
		if errors.Is(err, errUpstreamDone) {
			return nil
		}
		return err
	}
	return scanner.Err()
}

func WriteRoleChunk(w io.Writer, id, model string) error {
	now := time.Now().Unix()
	payload := openai.ChatCompletionResponse{
		ID:      id,
		Object:  "chat.completion.chunk",
		Created: now,
		Model:   model,
		Choices: []openai.Choice{
			{
				Index:        0,
				Delta:        &openai.AssistantDelta{Role: "assistant"},
				FinishReason: nil,
			},
		},
	}
	return writeDataEvent(w, payload)
}

func WriteContentChunk(w io.Writer, id, model, content string) error {
	now := time.Now().Unix()
	payload := openai.ChatCompletionResponse{
		ID:      id,
		Object:  "chat.completion.chunk",
		Created: now,
		Model:   model,
		Choices: []openai.Choice{
			{
				Index:        0,
				Delta:        &openai.AssistantDelta{Content: content},
				FinishReason: nil,
			},
		},
	}
	return writeDataEvent(w, payload)
}

func WriteToolChunk(w io.Writer, id, model string, calls []openai.ToolCall) error {
	now := time.Now().Unix()
	payload := openai.ChatCompletionResponse{
		ID:      id,
		Object:  "chat.completion.chunk",
		Created: now,
		Model:   model,
		Choices: []openai.Choice{
			{
				Index:        0,
				Delta:        &openai.AssistantDelta{ToolCalls: calls},
				FinishReason: nil,
			},
		},
	}
	return writeDataEvent(w, payload)
}

func WriteFinishAndDone(w io.Writer, id, model, reason string, usage *openai.UsageTotals) error {
	now := time.Now().Unix()
	payload := openai.ChatCompletionResponse{
		ID:      id,
		Object:  "chat.completion.chunk",
		Created: now,
		Model:   model,
		Choices: []openai.Choice{
			{
				Index:        0,
				Delta:        &openai.AssistantDelta{},
				FinishReason: &reason,
			},
		},
	}
	if err := writeDataEvent(w, payload); err != nil {
		return err
	}
	if usage != nil {
		usagePayload := openai.ChatCompletionResponse{
			ID:      id,
			Object:  "chat.completion.chunk",
			Created: now,
			Model:   model,
			Choices: []openai.Choice{},
			Usage:   usage,
		}
		if err := writeDataEvent(w, usagePayload); err != nil {
			return err
		}
	}
	_, err := fmt.Fprint(w, "data: [DONE]\n\n")
	return err
}

func WriteStopAndDone(w io.Writer, id, model string) error {
	return WriteFinishAndDone(w, id, model, "stop", nil)
}

func WriteErrorAndDone(w io.Writer, message string) error {
	payload := openai.ErrorEnvelope{
		Error: openai.APIError{
			Message: fallbackErrorMessage(message),
			Type:    "api_error",
		},
	}
	if err := writeDataEvent(w, payload); err != nil {
		return err
	}
	_, err := fmt.Fprint(w, "data: [DONE]\n\n")
	return err
}

func writeDataEvent(w io.Writer, payload any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "data: %s\n\n", raw)
	return err
}

func consumeRawChunk(raw string, onChunk func(string) error) error {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.EqualFold(raw, "[DONE]") {
		return nil
	}
	return onChunk(raw)
}

func contentFromPayload(raw string) string {
	var payload struct {
		Content string `json:"content"`
	}
	if err := json.Unmarshal([]byte(raw), &payload); err == nil {
		return payload.Content
	}
	return strings.TrimSpace(raw)
}

func resultFromPayload(raw string) string {
	var payload map[string]any
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return ""
	}
	if content, ok := payload["resultObject"]; ok {
		return extractResultText(content)
	}
	if aiRecord, ok := payload["aiRecord"].(map[string]any); ok {
		if detail, ok := aiRecord["aiRecordDetail"].(map[string]any); ok {
			if content, ok := detail["resultObject"]; ok {
				return extractResultText(content)
			}
		}
		if content, ok := aiRecord["resultObject"]; ok {
			return extractResultText(content)
		}
	}
	return ""
}

func errorMessageFromPayload(raw string) string {
	var payload map[string]any
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return strings.TrimSpace(raw)
	}
	if message, ok := payload["message"].(string); ok && strings.TrimSpace(message) != "" {
		return strings.TrimSpace(message)
	}
	if nested, ok := payload["error"].(map[string]any); ok {
		if message, ok := nested["message"].(string); ok && strings.TrimSpace(message) != "" {
			return strings.TrimSpace(message)
		}
	}
	return strings.TrimSpace(raw)
}

func fallbackErrorMessage(message string) string {
	trimmed := strings.TrimSpace(message)
	if trimmed == "" {
		return "Upstream stream failed"
	}
	return trimmed
}

func extractResultText(result any) string {
	switch typed := result.(type) {
	case string:
		return strings.TrimSpace(typed)
	case []any:
		parts := make([]string, 0, len(typed))
		for _, item := range typed {
			if value, ok := item.(string); ok && strings.TrimSpace(value) != "" {
				parts = append(parts, strings.TrimSpace(value))
			}
		}
		return strings.TrimSpace(strings.Join(parts, "\n"))
	default:
		return ""
	}
}
