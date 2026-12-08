package stream

import (
	"strings"
	"testing"

	"github.com/lcmaerz/1min-proxy/internal/openai"
)

func TestConsumeUpstreamSSE_StructuredEvents(t *testing.T) {
	payload := strings.Join([]string{
		"event: content",
		`data: {"content":"Hello"}`,
		"",
		"event: content",
		`data: {"content":" world"}`,
		"",
		"event: result",
		`data: {"resultObject":["final"]}`,
		"",
		"event: done",
		`data: {"done":true}`,
		"",
	}, "\n")

	chunks := make([]string, 0)
	err := ConsumeUpstreamSSE(
		strings.NewReader(payload),
		func(chunk string) error {
			chunks = append(chunks, chunk)
			return nil
		},
		func(_ string) {},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(chunks) != 3 {
		t.Fatalf("expected 3 chunks, got %d", len(chunks))
	}
	if chunks[0] != "Hello" || chunks[1] != " world" || chunks[2] != "final" {
		t.Fatalf("unexpected chunks: %#v", chunks)
	}
}

func TestConsumeUpstreamSSE_ErrorEvent(t *testing.T) {
	payload := strings.Join([]string{
		"event: error",
		`data: {"message":"upstream failed"}`,
		"",
	}, "\n")

	var gotError string
	err := ConsumeUpstreamSSE(
		strings.NewReader(payload),
		func(_ string) error {
			t.Fatalf("did not expect chunk callback")
			return nil
		},
		func(message string) {
			gotError = message
		},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotError != "upstream failed" {
		t.Fatalf("unexpected upstream error: %q", gotError)
	}
}

func TestWriteRoleChunk(t *testing.T) {
	var out strings.Builder
	if err := WriteRoleChunk(&out, "test-id", "gpt-4o"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	written := out.String()
	if !strings.Contains(written, `"role":"assistant"`) {
		t.Fatalf("expected role=assistant in output: %s", written)
	}
	if !strings.Contains(written, `"chat.completion.chunk"`) {
		t.Fatalf("expected chunk object type: %s", written)
	}
}

func TestWriteFinishAndDone_ToolCalls(t *testing.T) {
	var out strings.Builder
	if err := WriteFinishAndDone(&out, "test-id", "gpt-4o", "tool_calls", nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	written := out.String()
	if !strings.Contains(written, `"finish_reason":"tool_calls"`) {
		t.Fatalf("expected finish_reason=tool_calls: %s", written)
	}
	if !strings.Contains(written, "data: [DONE]") {
		t.Fatalf("expected [DONE] marker: %s", written)
	}
}

func TestWriteFinishAndDone_WithUsage(t *testing.T) {
	var out strings.Builder
	usage := &openai.UsageTotals{PromptTokens: 10, CompletionTokens: 5, TotalTokens: 15}
	if err := WriteFinishAndDone(&out, "test-id", "gpt-4o", "stop", usage); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	written := out.String()
	if !strings.Contains(written, `"finish_reason":"stop"`) {
		t.Fatalf("expected finish_reason=stop: %s", written)
	}
	if !strings.Contains(written, `"prompt_tokens":10`) {
		t.Fatalf("expected usage chunk with prompt_tokens=10: %s", written)
	}
	if !strings.Contains(written, `"completion_tokens":5`) {
		t.Fatalf("expected usage chunk with completion_tokens=5: %s", written)
	}
	if !strings.Contains(written, "data: [DONE]") {
		t.Fatalf("expected [DONE] marker: %s", written)
	}
}

func TestWriteErrorAndDone(t *testing.T) {
	var out strings.Builder
	if err := WriteErrorAndDone(&out, "boom"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	written := out.String()
	if !strings.Contains(written, `"message":"boom"`) {
		t.Fatalf("expected error message in SSE output: %s", written)
	}
	if !strings.Contains(written, "data: [DONE]") {
		t.Fatalf("expected [DONE] marker in SSE output: %s", written)
	}
}
