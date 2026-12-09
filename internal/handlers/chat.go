package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/lcmaerz/1min-proxy/internal/auth"
	apierrors "github.com/lcmaerz/1min-proxy/internal/errors"
	"github.com/lcmaerz/1min-proxy/internal/onemin"
	"github.com/lcmaerz/1min-proxy/internal/openai"
	"github.com/lcmaerz/1min-proxy/internal/stream"
	"github.com/lcmaerz/1min-proxy/internal/tokens"
	"github.com/lcmaerz/1min-proxy/internal/transform"
	"github.com/lcmaerz/1min-proxy/internal/util"
)

func ChatCompletionsHandler(deps Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		apiKey, err := auth.ExtractAPIKey(r)
		if err != nil {
			apierrors.WriteAuthError(w)
			return
		}

		rawBody, err := io.ReadAll(io.LimitReader(r.Body, deps.Config.MaxUploadBytes))
		if err != nil {
			apierrors.WriteBadRequest(w, "Invalid JSON body")
			return
		}
		var request openai.ChatCompletionRequest
		if err := json.Unmarshal(rawBody, &request); err != nil {
			apierrors.WriteBadRequest(w, "Invalid JSON body")
			return
		}
		if len(request.Messages) == 0 {
			apierrors.WriteBadRequest(w, "messages is required")
			return
		}

		prompt, images, files, err := transform.FlattenMessages(request.Messages, request.Tools)
		if err != nil {
			apierrors.WriteBadRequest(w, err.Error())
			return
		}
		if len(images) > 10 {
			apierrors.WriteBadRequest(w, "Vision requests support at most 10 images")
			return
		}

		resolvedModel, err := transform.ResolveChatModel(request.Model, deps.Config.DefaultChatModel)
		if err != nil {
			apierrors.WriteModelNotFound(w, request.Model, "chat")
			return
		}

		hasAttachments := len(images) > 0 || len(files) > 0
		if useCompatBackend(deps.Config.ChatBackend, request, hasAttachments, r.Header) {
			handleCompatChat(w, r, deps, apiKey, rawBody, resolvedModel, request.Stream)
			return
		}

		imagePaths := make([]string, 0, len(images))
		if len(images) > 0 {
			imagePaths, err = deps.AssetUpload.ResolveImages(r.Context(), apiKey, images)
			if err != nil {
				if strings.Contains(strings.ToLower(err.Error()), "url not allowed") {
					apierrors.WriteBadRequest(w, "URL not allowed")
				} else {
					apierrors.WriteBadRequest(w, "Failed to process image inputs")
				}
				return
			}
		}

		conversationID := strings.TrimSpace(r.Header.Get("X-Conversation-ID"))
		if wantsConversationCreation(r.Header.Get("X-Create-Conversation")) && conversationID == "" {
			createdConversationID, status, raw, err := deps.OneMin.CreateConversation(r.Context(), apiKey, resolvedModel)
			if err != nil {
				apierrors.Write(w, http.StatusBadGateway, "Failed to create conversation", "api_error", "")
				return
			}
			if status >= 400 {
				apierrors.WriteUpstreamMapped(w, status, raw)
				return
			}
			conversationID = createdConversationID
			w.Header().Set("X-Conversation-ID", conversationID)
		}

		chatReq := onemin.ChatRequest{
			Type:  "UNIFY_CHAT_WITH_AI",
			Model: resolvedModel,
			PromptObject: onemin.ChatPromptObject{
				Prompt:         prompt,
				ConversationID: conversationID,
				Settings:       defaultChatSettings(),
				Attachments:    buildChatAttachments(imagePaths, files),
				Temperature:    request.Temperature,
				TopP:           request.TopP,
				MaxTokens:      request.MaxTokens,
			},
		}

		if request.Stream {
			handleChatStream(w, r, deps, apiKey, request, chatReq)
			return
		}
		handleChatNonStream(w, r.Context(), deps, apiKey, request, chatReq)
	}
}

func handleChatNonStream(w http.ResponseWriter, ctx context.Context, deps Dependencies, apiKey string, request openai.ChatCompletionRequest, chatReq onemin.ChatRequest) {
	upstreamResp, status, raw, err := deps.OneMin.ChatWithAI(ctx, apiKey, chatReq, false)
	if err != nil {
		apierrors.Write(w, http.StatusBadGateway, "Failed upstream request", "api_error", "")
		return
	}
	if status >= 400 {
		apierrors.WriteUpstreamMapped(w, status, raw)
		return
	}

	content := extractResultText(upstreamResp.AIRecord.AIRecordDetail.ResultObject)
	if content == "" {
		apierrors.Write(w, http.StatusBadGateway, "Upstream response missing content", "api_error", "")
		return
	}

	promptTokens := tokens.Count(chatReq.PromptObject.Prompt)
	completionTokens := tokens.Count(content)

	var (
		choice openai.Choice
		stop   = "stop"
	)
	if len(request.Tools) > 0 {
		if toolCalls, ok := transform.ExtractToolCalls(content); ok {
			reason := "tool_calls"
			choice = openai.Choice{
				Index: 0,
				Message: &openai.AssistantMessage{
					Role:      "assistant",
					ToolCalls: toolCalls,
				},
				FinishReason: &reason,
			}
		}
	}
	if choice.Message == nil {
		choice = openai.Choice{
			Index: 0,
			Message: &openai.AssistantMessage{
				Role:    "assistant",
				Content: content,
			},
			FinishReason: &stop,
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(openai.ChatCompletionResponse{
		ID:      "chatcmpl-" + util.NewUUIDv4(),
		Object:  "chat.completion",
		Created: time.Now().Unix(),
		Model:   requestedModel(request.Model, chatReq.Model),
		Choices: []openai.Choice{choice},
		Usage: &openai.UsageTotals{
			PromptTokens:     promptTokens,
			CompletionTokens: completionTokens,
			TotalTokens:      promptTokens + completionTokens,
		},
	})
}

func handleChatStream(w http.ResponseWriter, r *http.Request, deps Dependencies, apiKey string, request openai.ChatCompletionRequest, chatReq onemin.ChatRequest) {
	upstream, err := deps.OneMin.ChatWithAIStream(r.Context(), apiKey, chatReq)
	if err != nil {
		apierrors.Write(w, http.StatusBadGateway, "Failed upstream stream request", "api_error", "")
		return
	}
	defer upstream.Body.Close()

	if upstream.StatusCode >= 400 {
		body, _ := io.ReadAll(upstream.Body)
		apierrors.WriteUpstreamMapped(w, upstream.StatusCode, body)
		return
	}

	stream.SetSSEHeaders(w)
	flusher, ok := w.(http.Flusher)
	if !ok {
		apierrors.Write(w, http.StatusInternalServerError, "Streaming is not supported", "api_error", "")
		return
	}

	streamID := "chatcmpl-" + util.NewUUIDv4()
	model := requestedModel(request.Model, chatReq.Model)
	includeUsage := request.StreamOptions != nil && request.StreamOptions.IncludeUsage
	promptTokens := tokens.Count(chatReq.PromptObject.Prompt)

	_ = stream.WriteRoleChunk(w, streamID, model)
	flusher.Flush()

	buildUsage := func(completionText string) *openai.UsageTotals {
		if !includeUsage {
			return nil
		}
		ct := tokens.Count(completionText)
		return &openai.UsageTotals{
			PromptTokens:     promptTokens,
			CompletionTokens: ct,
			TotalTokens:      promptTokens + ct,
		}
	}

	shouldDetectTools := len(request.Tools) > 0
	if !shouldDetectTools {
		var (
			contentBuf      strings.Builder
			upstreamMessage string
		)
		err = stream.ConsumeUpstreamSSE(
			upstream.Body,
			func(chunk string) error {
				contentBuf.WriteString(chunk)
				if err := stream.WriteContentChunk(w, streamID, model, chunk); err != nil {
					return err
				}
				flusher.Flush()
				return nil
			},
			func(message string) {
				upstreamMessage = strings.TrimSpace(message)
			},
		)
		if err != nil && !errors.Is(err, context.Canceled) {
			_ = stream.WriteErrorAndDone(w, "Upstream stream failed")
			flusher.Flush()
			return
		}
		if upstreamMessage != "" {
			_ = stream.WriteErrorAndDone(w, upstreamMessage)
			flusher.Flush()
			return
		}
		_ = stream.WriteFinishAndDone(w, streamID, model, "stop", buildUsage(contentBuf.String()))
		flusher.Flush()
		return
	}

	var (
		allChunks       bytes.Buffer
		upstreamMessage string
	)
	err = stream.ConsumeUpstreamSSE(
		upstream.Body,
		func(chunk string) error {
			allChunks.WriteString(chunk)
			return nil
		},
		func(message string) {
			upstreamMessage = strings.TrimSpace(message)
		},
	)
	if err != nil && !errors.Is(err, context.Canceled) {
		_ = stream.WriteErrorAndDone(w, "Upstream stream failed")
		flusher.Flush()
		return
	}
	if upstreamMessage != "" {
		_ = stream.WriteErrorAndDone(w, upstreamMessage)
		flusher.Flush()
		return
	}
	full := strings.TrimSpace(allChunks.String())

	if toolCalls, ok := transform.ExtractToolCalls(full); ok {
		_ = stream.WriteToolChunk(w, streamID, model, toolCalls)
		flusher.Flush()
		_ = stream.WriteFinishAndDone(w, streamID, model, "tool_calls", buildUsage(full))
		flusher.Flush()
	} else {
		if full != "" {
			_ = stream.WriteContentChunk(w, streamID, model, full)
			flusher.Flush()
		}
		_ = stream.WriteFinishAndDone(w, streamID, model, "stop", buildUsage(full))
		flusher.Flush()
	}
}

func defaultChatSettings() *onemin.ChatSettings {
	return &onemin.ChatSettings{
		WebSearchSettings: onemin.ChatWebSearchSettings{
			WebSearch: false,
		},
		HistorySettings: onemin.ChatHistorySettings{
			IsMixed: false,
		},
		WithMemories: false,
	}
}

func buildChatAttachments(imagePaths, files []string) *onemin.ChatAttachments {
	cleanImages := compactNonEmpty(imagePaths)
	cleanFiles := compactNonEmpty(files)
	if len(cleanImages) == 0 && len(cleanFiles) == 0 {
		return nil
	}
	return &onemin.ChatAttachments{
		Images: cleanImages,
		Files:  cleanFiles,
	}
}

func compactNonEmpty(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	result := make([]string, 0, len(values))
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed == "" {
			continue
		}
		result = append(result, trimmed)
	}
	if len(result) == 0 {
		return nil
	}
	return result
}

func wantsConversationCreation(headerValue string) bool {
	switch strings.ToLower(strings.TrimSpace(headerValue)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func extractResultText(result any) string {
	switch typed := result.(type) {
	case string:
		return typed
	case []any:
		if len(typed) == 0 {
			return ""
		}
		first, ok := typed[0].(string)
		if ok {
			return first
		}
		return ""
	default:
		return ""
	}
}

func requestedModel(requestModel, fallback string) string {
	if strings.TrimSpace(requestModel) != "" {
		return requestModel
	}
	return fallback
}
