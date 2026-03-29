package transform

import (
	"errors"
	"strings"
)

var ErrUnsupportedModel = errors.New("model not supported")

func ResolveChatModel(model, defaultChatModel string) (string, error) {
	if model == "" {
		return defaultChatModel, nil
	}
	if strings.HasPrefix(model, "code-") {
		stripped := strings.TrimPrefix(model, "code-")
		if stripped == "" {
			return "", ErrUnsupportedModel
		}
		return stripped, nil
	}
	if isKnownChatModel(model) {
		return model, nil
	}
	return "", ErrUnsupportedModel
}

func ResolveImageModel(model, defaultImageModel string) (string, error) {
	if model == "" {
		return defaultImageModel, nil
	}

	lower := strings.ToLower(model)
	switch {
	case strings.HasPrefix(lower, "dall-e"):
		return defaultImageModel, nil
	case strings.HasPrefix(lower, "flux"),
		strings.Contains(lower, "midjourney"),
		strings.HasPrefix(lower, "stable-diffusion"),
		strings.HasPrefix(lower, "leonardo"),
		strings.Contains(lower, "black-forest-labs/"):
		return model, nil
	default:
		return "", ErrUnsupportedModel
	}
}

func ResolveTTSModel(model string) (string, error) {
	if model == "" {
		return "tts-1", nil
	}
	switch model {
	case "tts-1", "tts-1-hd":
		return model, nil
	default:
		return "", ErrUnsupportedModel
	}
}

func ResolveSTTModel(model string) (string, error) {
	if model == "" {
		return "whisper-1", nil
	}
	if strings.HasPrefix(model, "whisper-") {
		return model, nil
	}
	return "", ErrUnsupportedModel
}

func isKnownChatModel(model string) bool {
	knownPrefixes := []string{
		"gpt-", "o1-", "o3-", "o4-",
		"claude-",
		"gemini-",
		"llama-",
		"mistral-", "codestral-",
		"deepseek-",
		"qwen",
		"command-",
		"phi-",
		"nova-",
		"jamba-",
		"dbrx",
	}
	lower := strings.ToLower(model)
	for _, prefix := range knownPrefixes {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return strings.Contains(model, "/")
}
