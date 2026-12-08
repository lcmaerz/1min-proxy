package handlers

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/lcmaerz/1min-proxy/internal/auth"
	apierrors "github.com/lcmaerz/1min-proxy/internal/errors"
	"github.com/lcmaerz/1min-proxy/internal/onemin"
	"github.com/lcmaerz/1min-proxy/internal/openai"
	"github.com/lcmaerz/1min-proxy/internal/safenet"
	"github.com/lcmaerz/1min-proxy/internal/transform"
)

func ImagesGenerationsHandler(deps Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		apiKey, err := auth.ExtractAPIKey(r)
		if err != nil {
			apierrors.WriteAuthError(w)
			return
		}

		var request openai.ImageGenerationRequest
		if err := json.NewDecoder(io.LimitReader(r.Body, 2*1024*1024)).Decode(&request); err != nil {
			apierrors.WriteBadRequest(w, "Invalid JSON body")
			return
		}
		if strings.TrimSpace(request.Prompt) == "" {
			apierrors.WriteBadRequest(w, "prompt is required")
			return
		}

		resolvedModel, err := transform.ResolveImageModel(request.Model, deps.Config.DefaultImageModel)
		if err != nil {
			apierrors.WriteModelNotFound(w, request.Model, "image generation")
			return
		}

		width, height := parseImageSize(request.Size)
		if request.N <= 0 {
			request.N = 1
		}

		featureReq := onemin.FeatureRequest{
			Type:  "IMAGE_GENERATOR",
			Model: resolvedModel,
			Async: true,
			PromptObject: onemin.PromptObject{
				Prompt:       request.Prompt,
				N:            request.N,
				AspectWidth:  width,
				AspectHeight: height,
			},
		}

		resp, status, raw, err := deps.OneMin.Features(r.Context(), apiKey, featureReq, false)
		if err != nil {
			apierrors.Write(w, http.StatusBadGateway, "Failed upstream request", "api_error", "")
			return
		}
		if status >= 400 {
			apierrors.WriteUpstreamMapped(w, status, raw)
			return
		}

		record := resp.AIRecord
		deadline := time.Now().Add(imageAsyncTimeout(deps.Config.ImageAsyncTimeout))
		for {
			if len(extractResultPaths(record.AIRecordDetail.ResultObject)) > 0 ||
				strings.EqualFold(record.Status, "SUCCESS") {
				break
			}
			if strings.EqualFold(record.Status, "FAILURE") {
				apierrors.Write(w, http.StatusBadGateway, "Image generation failed upstream", "api_error", "")
				return
			}
			if time.Now().After(deadline) {
				apierrors.Write(w, http.StatusGatewayTimeout, "Image generation timed out", "api_error", "")
				return
			}
			if strings.TrimSpace(record.UUID) == "" {
				apierrors.Write(w, http.StatusBadGateway, "Upstream response missing result id", "api_error", "")
				return
			}
			select {
			case <-r.Context().Done():
				return
			case <-time.After(imagePollInterval):
			}
			var result onemin.FeatureResponse
			result, status, raw, err = deps.OneMin.Result(r.Context(), apiKey, record.UUID)
			if err != nil {
				apierrors.Write(w, http.StatusBadGateway, "Failed upstream request", "api_error", "")
				return
			}
			if status >= 400 {
				apierrors.WriteUpstreamMapped(w, status, raw)
				return
			}
			record = result.AIRecord
		}

		paths := extractResultPaths(record.AIRecordDetail.ResultObject)
		data := make([]openai.ImageData, 0, len(paths))
		for _, p := range paths {
			assetURL, err := toAssetURL(p)
			if err != nil {
				apierrors.WriteBadRequest(w, err.Error())
				return
			}
			data = append(data, openai.ImageData{URL: assetURL})
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(openai.ImageGenerationResponse{
			Created: time.Now().Unix(),
			Data:    data,
		})
	}
}

const imagePollInterval = 1 * time.Second

func imageAsyncTimeout(configured time.Duration) time.Duration {
	if configured > 0 {
		return configured
	}
	return 5 * time.Minute
}

func parseImageSize(size string) (int, int) {
	if size == "" {
		return 1024, 1024
	}
	parts := strings.Split(size, "x")
	if len(parts) != 2 {
		return 1024, 1024
	}
	width, err := strconv.Atoi(parts[0])
	if err != nil || width <= 0 {
		width = 1024
	}
	height, err := strconv.Atoi(parts[1])
	if err != nil || height <= 0 {
		height = 1024
	}
	return width, height
}

func extractResultPaths(result any) []string {
	switch typed := result.(type) {
	case []any:
		paths := make([]string, 0, len(typed))
		for _, item := range typed {
			if s, ok := item.(string); ok && s != "" {
				paths = append(paths, s)
			}
		}
		return paths
	case string:
		if typed == "" {
			return nil
		}
		return []string{typed}
	default:
		return nil
	}
}

func toAssetURL(assetPath string) (string, error) {
	trimmed := strings.TrimSpace(assetPath)
	if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
		if err := safenet.ValidateURLWithAllowedHosts(trimmed, []string{"1min.ai", "amazonaws.com"}); err != nil {
			return "", fmt.Errorf("URL not allowed")
		}
		return trimmed, nil
	}
	trimmed = strings.TrimPrefix(trimmed, "/")
	return "https://api.1min.ai/" + trimmed, nil
}
