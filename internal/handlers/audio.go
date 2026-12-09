package handlers

import (
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/lcmaerz/1min-proxy/internal/auth"
	apierrors "github.com/lcmaerz/1min-proxy/internal/errors"
	"github.com/lcmaerz/1min-proxy/internal/onemin"
	"github.com/lcmaerz/1min-proxy/internal/openai"
	"github.com/lcmaerz/1min-proxy/internal/safenet"
	"github.com/lcmaerz/1min-proxy/internal/transform"
)

func AudioSpeechHandler(deps Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		apiKey, err := auth.ExtractAPIKey(r)
		if err != nil {
			apierrors.WriteAuthError(w)
			return
		}

		var request openai.AudioSpeechRequest
		if err := json.NewDecoder(io.LimitReader(r.Body, 2*1024*1024)).Decode(&request); err != nil {
			apierrors.WriteBadRequest(w, "Invalid JSON body")
			return
		}
		if strings.TrimSpace(request.Input) == "" {
			apierrors.WriteBadRequest(w, "input is required")
			return
		}
		if strings.TrimSpace(request.Voice) == "" {
			request.Voice = "alloy"
		}
		if request.ResponseFormat == "" {
			request.ResponseFormat = "mp3"
		}

		model, err := transform.ResolveTTSModel(request.Model)
		if err != nil {
			apierrors.WriteModelNotFound(w, request.Model, "text-to-speech")
			return
		}

		featureReq := onemin.FeatureRequest{
			Type:           "TEXT_TO_SPEECH",
			Model:          model,
			ConversationID: "TEXT_TO_SPEECH",
			PromptObject: onemin.PromptObject{
				Text:        request.Input,
				Voice:       request.Voice,
				ResponseFmt: request.ResponseFormat,
				Speed:       request.Speed,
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

		audioURL := strings.TrimSpace(resp.AIRecord.TemporaryURL)
		if audioURL == "" {
			paths := extractResultPaths(resp.AIRecord.AIRecordDetail.ResultObject)
			if len(paths) == 0 {
				apierrors.Write(w, http.StatusBadGateway, "Upstream TTS response missing audio URL", "api_error", "")
				return
			}
			audioURL, err = toAssetURL(paths[0])
			if err != nil {
				apierrors.WriteBadRequest(w, err.Error())
				return
			}
		}

		if err := safenet.ValidateURLWithAllowedHosts(audioURL, []string{"1min.ai", "amazonaws.com"}); err != nil {
			apierrors.WriteBadRequest(w, "URL not allowed")
			return
		}

		proxyReq, err := http.NewRequestWithContext(r.Context(), http.MethodGet, audioURL, nil)
		if err != nil {
			apierrors.Write(w, http.StatusBadGateway, "Failed to request upstream audio asset", "api_error", "")
			return
		}
		audioResp, err := deps.HTTPClient.Do(proxyReq)
		if err != nil {
			apierrors.Write(w, http.StatusBadGateway, "Failed to download generated audio", "api_error", "")
			return
		}
		defer audioResp.Body.Close()

		if audioResp.StatusCode >= 400 {
			apierrors.Write(w, http.StatusBadGateway, "Generated audio is not available", "api_error", "")
			return
		}

		w.Header().Set("Content-Type", contentTypeForAudioFormat(request.ResponseFormat))
		w.WriteHeader(http.StatusOK)
		_, _ = io.Copy(w, audioResp.Body)
	}
}

func AudioTranscriptionsHandler(deps Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		apiKey, err := auth.ExtractAPIKey(r)
		if err != nil {
			apierrors.WriteAuthError(w)
			return
		}

		if err := r.ParseMultipartForm(deps.Config.MaxUploadBytes); err != nil {
			apierrors.WriteBadRequest(w, "Invalid multipart request")
			return
		}

		file, header, err := r.FormFile("file")
		if err != nil {
			apierrors.WriteBadRequest(w, "file is required")
			return
		}
		defer file.Close()

		fileBytes, contentType, err := readAudioPart(file, header, deps.Config.MaxUploadBytes)
		if err != nil {
			apierrors.WriteBadRequest(w, err.Error())
			return
		}

		uploadedPath, uploadStatus, uploadBody, err := deps.AssetUpload.UploadBytes(r.Context(), apiKey, header.Filename, contentType, fileBytes)
		if err != nil {
			apierrors.Write(w, http.StatusBadGateway, "Failed to upload transcription audio", "api_error", "")
			return
		}
		if uploadStatus >= 400 {
			apierrors.WriteUpstreamMapped(w, uploadStatus, uploadBody)
			return
		}

		model, err := transform.ResolveSTTModel(r.FormValue("model"))
		if err != nil {
			apierrors.WriteModelNotFound(w, r.FormValue("model"), "speech-to-text")
			return
		}
		responseFormat := strings.TrimSpace(r.FormValue("response_format"))
		if responseFormat == "" {
			responseFormat = "text"
		}
		language := strings.TrimSpace(r.FormValue("language"))
		prompt := r.FormValue("prompt")
		var temperature *float64
		if raw := strings.TrimSpace(r.FormValue("temperature")); raw != "" {
			parsed, err := strconv.ParseFloat(raw, 64)
			if err != nil {
				apierrors.WriteBadRequest(w, "temperature must be a number")
				return
			}
			temperature = &parsed
		}

		featureReq := onemin.FeatureRequest{
			Type:  "SPEECH_TO_TEXT",
			Model: model,
			Async: true,
			PromptObject: onemin.PromptObject{
				AudioURL:    uploadedPath,
				ResponseFmt: responseFormat,
				Language:    language,
				Prompt:      prompt,
				Temperature: temperature,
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

		record, err := waitForFeatureResult(r.Context(), deps, apiKey, resp.AIRecord, deps.Config.STTAsyncTimeout)
		if err != nil {
			writeResultError(w, err)
			return
		}

		text := extractResultText(record.AIRecordDetail.ResultObject)
		if text == "" {
			apierrors.Write(w, http.StatusBadGateway, "Transcription response is missing text", "api_error", "")
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(openai.AudioTranscriptionResponse{Text: text})
	}
}

func readAudioPart(file multipart.File, header *multipart.FileHeader, maxBytes int64) ([]byte, string, error) {
	limited := io.LimitReader(file, maxBytes+1)
	fileBytes, err := io.ReadAll(limited)
	if err != nil {
		return nil, "", fmt.Errorf("failed to read uploaded audio")
	}
	if int64(len(fileBytes)) > maxBytes {
		return nil, "", fmt.Errorf("file too large. Max 50MB")
	}

	contentType := header.Header.Get("Content-Type")
	if contentType == "" {
		contentType = inferAudioContentType(header.Filename)
	}
	if !isAllowedAudioType(contentType) {
		return nil, "", fmt.Errorf("unsupported audio type: %s", contentType)
	}
	return fileBytes, contentType, nil
}

func isAllowedAudioType(contentType string) bool {
	allowed := []string{"audio/mpeg", "audio/wav", "audio/mp4", "audio/webm", "audio/x-wav", "audio/wave"}
	for _, t := range allowed {
		if strings.EqualFold(contentType, t) {
			return true
		}
	}
	return false
}

func inferAudioContentType(filename string) string {
	switch strings.ToLower(filepath.Ext(filename)) {
	case ".mp3":
		return "audio/mpeg"
	case ".wav":
		return "audio/wav"
	case ".m4a", ".mp4":
		return "audio/mp4"
	case ".webm":
		return "audio/webm"
	default:
		return "application/octet-stream"
	}
}

func contentTypeForAudioFormat(format string) string {
	switch strings.ToLower(format) {
	case "wav":
		return "audio/wav"
	case "aac":
		return "audio/aac"
	case "flac":
		return "audio/flac"
	case "opus":
		return "audio/opus"
	case "pcm":
		return "audio/L16"
	default:
		return "audio/mpeg"
	}
}
