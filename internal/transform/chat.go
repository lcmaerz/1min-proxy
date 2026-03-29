package transform

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/maerzlc/1min-proxy/internal/openai"
)

type ImageInput struct {
	DataURL string
	URL     string
}

func FlattenMessages(messages []openai.ChatMessage, tools []openai.ToolDef) (string, []ImageInput, []string, error) {
	var b strings.Builder
	images := make([]ImageInput, 0)
	files := make([]string, 0)

	if len(tools) > 0 {
		injection, err := buildToolInjection(tools)
		if err != nil {
			return "", nil, nil, err
		}
		b.WriteString("[System]\n")
		b.WriteString(injection)
		b.WriteString("\n\n")
	}

	for _, message := range messages {
		role := normalizeRole(message.Role)
		text, foundImages, foundFiles, err := parseContent(message.Content)
		if err != nil {
			return "", nil, nil, err
		}
		images = append(images, foundImages...)
		files = append(files, foundFiles...)
		if strings.TrimSpace(text) == "" {
			continue
		}
		b.WriteString("[")
		b.WriteString(role)
		b.WriteString("]\n")
		b.WriteString(text)
		b.WriteString("\n\n")
	}

	result := strings.TrimSpace(b.String())
	if result == "" {
		return "", images, files, fmt.Errorf("messages did not contain text content")
	}
	return result, images, files, nil
}

func parseContent(content json.RawMessage) (string, []ImageInput, []string, error) {
	if len(content) == 0 || string(content) == "null" {
		return "", nil, nil, nil
	}

	var asString string
	if err := json.Unmarshal(content, &asString); err == nil {
		return asString, nil, nil, nil
	}

	var parts []map[string]json.RawMessage
	if err := json.Unmarshal(content, &parts); err != nil {
		return "", nil, nil, fmt.Errorf("parse message content: %w", err)
	}

	var b strings.Builder
	images := make([]ImageInput, 0)
	files := make([]string, 0)
	for _, part := range parts {
		var partType string
		_ = json.Unmarshal(part["type"], &partType)
		switch partType {
		case "text":
			var text string
			_ = json.Unmarshal(part["text"], &text)
			if text != "" {
				if b.Len() > 0 {
					b.WriteString("\n")
				}
				b.WriteString(text)
			}
		case "image_url":
			var imageURLPayload struct {
				URL string `json:"url"`
			}
			_ = json.Unmarshal(part["image_url"], &imageURLPayload)
			if imageURLPayload.URL != "" {
				if strings.HasPrefix(imageURLPayload.URL, "data:image/") {
					images = append(images, ImageInput{DataURL: imageURLPayload.URL})
				} else {
					images = append(images, ImageInput{URL: imageURLPayload.URL})
				}
			}
		case "file", "input_file":
			value := parseFilePart(part)
			if value != "" {
				files = append(files, value)
			}
		}
	}

	return b.String(), images, files, nil
}

func parseFilePart(part map[string]json.RawMessage) string {
	type fileDescriptor struct {
		FileID string `json:"file_id"`
		ID     string `json:"id"`
		URL    string `json:"url"`
		Path   string `json:"path"`
	}

	candidates := []json.RawMessage{
		part["file"],
		part["input_file"],
	}
	if raw, ok := part["file_id"]; ok {
		candidates = append(candidates, raw)
	}

	for _, raw := range candidates {
		if len(raw) == 0 {
			continue
		}
		var asString string
		if err := json.Unmarshal(raw, &asString); err == nil && strings.TrimSpace(asString) != "" {
			return strings.TrimSpace(asString)
		}
		var descriptor fileDescriptor
		if err := json.Unmarshal(raw, &descriptor); err != nil {
			continue
		}
		for _, value := range []string{descriptor.FileID, descriptor.ID, descriptor.Path, descriptor.URL} {
			if strings.TrimSpace(value) != "" {
				return strings.TrimSpace(value)
			}
		}
	}
	return ""
}

func buildToolInjection(tools []openai.ToolDef) (string, error) {
	serialized, err := json.Marshal(tools)
	if err != nil {
		return "", fmt.Errorf("marshal tools for injection: %w", err)
	}
	return strings.TrimSpace(`You have access to the following tools. If you need to call a tool,
respond ONLY with a JSON object matching this exact schema, with no
other text before or after it:
{"tool_calls": [{"type": "function", "function": {"name": "<name>", "arguments": <args_json>}}]}

Available tools:
` + string(serialized)), nil
}

func normalizeRole(role string) string {
	switch strings.ToLower(role) {
	case "system":
		return "System"
	case "assistant":
		return "Assistant"
	case "tool":
		return "Tool Result"
	default:
		return "User"
	}
}

func ExtractToolCalls(raw string) ([]openai.ToolCall, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, false
	}

	var direct struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal([]byte(raw), &direct); err == nil && direct.Name != "" {
		return []openai.ToolCall{
			{
				ID:   "call_1",
				Type: "function",
				Function: openai.ToolCallFunction{
					Name:      direct.Name,
					Arguments: string(bytes.TrimSpace(direct.Arguments)),
				},
			},
		}, true
	}

	var wrapped struct {
		ToolCalls []struct {
			Type     string `json:"type"`
			Function struct {
				Name      string          `json:"name"`
				Arguments json.RawMessage `json:"arguments"`
			} `json:"function"`
		} `json:"tool_calls"`
	}
	if err := json.Unmarshal([]byte(raw), &wrapped); err != nil || len(wrapped.ToolCalls) == 0 {
		return nil, false
	}

	result := make([]openai.ToolCall, 0, len(wrapped.ToolCalls))
	for i, item := range wrapped.ToolCalls {
		if item.Function.Name == "" {
			continue
		}
		index := i
		toolType := item.Type
		if toolType == "" {
			toolType = "function"
		}
		result = append(result, openai.ToolCall{
			ID:    fmt.Sprintf("call_%d", i+1),
			Type:  toolType,
			Index: &index,
			Function: openai.ToolCallFunction{
				Name:      item.Function.Name,
				Arguments: string(bytes.TrimSpace(item.Function.Arguments)),
			},
		})
	}
	return result, len(result) > 0
}

func DecodeDataURL(dataURL string) ([]byte, string, error) {
	parts := strings.SplitN(dataURL, ",", 2)
	if len(parts) != 2 {
		return nil, "", fmt.Errorf("invalid data URL")
	}
	meta := parts[0]
	payload := parts[1]

	mimeType := "application/octet-stream"
	if strings.HasPrefix(meta, "data:") {
		trim := strings.TrimPrefix(meta, "data:")
		semi := strings.Split(trim, ";")
		if len(semi) > 0 && semi[0] != "" {
			mimeType = semi[0]
		}
	}

	decoded, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return nil, "", fmt.Errorf("decode data URL base64: %w", err)
	}
	return decoded, mimeType, nil
}
