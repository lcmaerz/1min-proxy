package transform

import (
	"encoding/json"
	"testing"

	"github.com/maerzlc/1min-proxy/internal/openai"
)

func TestFlattenMessages_TextAndImages(t *testing.T) {
	msgs := []openai.ChatMessage{
		{
			Role:    "system",
			Content: mustRaw(t, "You are helpful."),
		},
		{
			Role: "user",
			Content: mustRaw(t, []map[string]any{
				{"type": "text", "text": "Describe this image"},
				{"type": "image_url", "image_url": map[string]string{"url": "https://example.com/a.png"}},
			}),
		},
	}

	prompt, images, files, err := FlattenMessages(msgs, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if prompt == "" {
		t.Fatalf("expected prompt to be populated")
	}
	if len(images) != 1 || images[0].URL == "" {
		t.Fatalf("expected one remote image input")
	}
	if len(files) != 0 {
		t.Fatalf("expected no file attachments")
	}
}

func TestExtractToolCalls(t *testing.T) {
	raw := `{"tool_calls":[{"type":"function","function":{"name":"get_weather","arguments":{"city":"Austin"}}}]}`
	calls, ok := ExtractToolCalls(raw)
	if !ok {
		t.Fatalf("expected tool call parsing to succeed")
	}
	if len(calls) != 1 {
		t.Fatalf("expected one tool call")
	}
	if calls[0].Function.Name != "get_weather" {
		t.Fatalf("unexpected tool name: %s", calls[0].Function.Name)
	}
}

func TestFlattenMessages_CollectsFileAttachments(t *testing.T) {
	msgs := []openai.ChatMessage{
		{
			Role: "user",
			Content: mustRaw(t, []map[string]any{
				{"type": "text", "text": "use this file"},
				{"type": "input_file", "input_file": map[string]any{"file_id": "file-123"}},
			}),
		},
	}

	_, _, files, err := FlattenMessages(msgs, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(files) != 1 || files[0] != "file-123" {
		t.Fatalf("unexpected file attachments: %#v", files)
	}
}

func mustRaw(t *testing.T, value any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return raw
}
