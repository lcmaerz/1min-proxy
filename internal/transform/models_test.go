package transform

import "testing"

func TestResolveChatModel(t *testing.T) {
	tests := []struct {
		name      string
		model     string
		wantModel string
		wantErr   bool
	}{
		{"known chat gpt", "gpt-4o-mini", "gpt-4o-mini", false},
		{"known chat claude", "claude-3-opus", "claude-3-opus", false},
		{"known chat deepseek", "deepseek-v3", "deepseek-v3", false},
		{"known chat qwen", "qwen-turbo", "qwen-turbo", false},
		{"known o-series", "o3-mini", "o3-mini", false},
		{"slash model", "meta-llama/llama-3", "meta-llama/llama-3", false},
		{"code prefix", "code-gpt-4o", "gpt-4o", false},
		{"code prefix empty", "code-", "", true},
		{"empty uses default", "", "gpt-4o-mini", false},
		{"unknown rejects", "foo-model", "", true},
		{"unknown rejects banana", "banana", "", true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ResolveChatModel(tc.model, "gpt-4o-mini")
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for model=%q, got %q", tc.model, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for model=%q: %v", tc.model, err)
			}
			if got != tc.wantModel {
				t.Fatalf("model=%q: want %q got %q", tc.model, tc.wantModel, got)
			}
		})
	}
}

func TestResolveImageModel(t *testing.T) {
	_, err := ResolveImageModel("dall-e-3", "black-forest-labs/flux-schnell")
	if err != nil {
		t.Fatalf("expected mapped model, got error: %v", err)
	}

	got, err := ResolveImageModel("", "black-forest-labs/flux-schnell")
	if err != nil || got != "black-forest-labs/flux-schnell" {
		t.Fatalf("expected default for empty model, got %q err=%v", got, err)
	}

	_, err = ResolveImageModel("not-image", "black-forest-labs/flux-schnell")
	if err == nil {
		t.Fatalf("expected unsupported model error")
	}
}

func TestResolveTTSModel(t *testing.T) {
	got, err := ResolveTTSModel("")
	if err != nil || got != "tts-1" {
		t.Fatalf("empty should default to tts-1, got %q err=%v", got, err)
	}
	got, err = ResolveTTSModel("tts-1-hd")
	if err != nil || got != "tts-1-hd" {
		t.Fatalf("tts-1-hd should be accepted, got %q err=%v", got, err)
	}
	_, err = ResolveTTSModel("unknown-tts")
	if err == nil {
		t.Fatal("expected error for unknown TTS model")
	}
}

func TestResolveSTTModel(t *testing.T) {
	got, err := ResolveSTTModel("")
	if err != nil || got != "whisper-1" {
		t.Fatalf("empty should default to whisper-1, got %q err=%v", got, err)
	}
	got, err = ResolveSTTModel("whisper-large")
	if err != nil || got != "whisper-large" {
		t.Fatalf("whisper-large should be accepted, got %q err=%v", got, err)
	}
	_, err = ResolveSTTModel("unknown-stt")
	if err == nil {
		t.Fatal("expected error for unknown STT model")
	}
}

func TestIsKnownChatModel(t *testing.T) {
	known := []string{
		"gpt-4o", "o1-preview", "o3-mini", "o4-mini",
		"claude-3-sonnet", "gemini-1.5-pro", "llama-3-70b",
		"mistral-large", "codestral-latest", "deepseek-chat",
		"qwen-turbo", "Qwen/Qwen3-32B", "command-r-plus",
		"phi-3-mini", "nova-micro", "jamba-instruct",
		"dbrx-instruct", "meta-llama/llama-3",
	}
	for _, m := range known {
		if !isKnownChatModel(m) {
			t.Errorf("expected %q to be known", m)
		}
	}

	unknown := []string{"banana", "foo-bar", "random"}
	for _, m := range unknown {
		if isKnownChatModel(m) {
			t.Errorf("expected %q to be unknown", m)
		}
	}
}
