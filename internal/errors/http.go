package apierrors

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/lcmaerz/1min-proxy/internal/onemin"
	"github.com/lcmaerz/1min-proxy/internal/openai"
)

func Write(w http.ResponseWriter, status int, message, kind, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(openai.ErrorEnvelope{
		Error: openai.APIError{
			Message: message,
			Type:    kind,
			Code:    code,
		},
	})
}

func WriteModelNotFound(w http.ResponseWriter, model, feature string) {
	msg := fmt.Sprintf(
		"The model `%s` does not exist or you do not have access to it. "+
			"Use GET /v1/models to list available models.",
		model,
	)
	if feature != "" {
		msg = fmt.Sprintf(
			"The model `%s` does not exist or you do not have access to it. "+
				"This endpoint requires a %s-compatible model. "+
				"Use GET /v1/models to list available models.",
			model, feature,
		)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusNotFound)
	_ = json.NewEncoder(w).Encode(openai.ErrorEnvelope{
		Error: openai.APIError{
			Message: msg,
			Type:    "invalid_request_error",
			Param:   "model",
			Code:    "model_not_found",
		},
	})
}

func WriteAuthError(w http.ResponseWriter) {
	Write(w, http.StatusUnauthorized, "Invalid API key", "authentication_error", "")
}

func WriteBadRequest(w http.ResponseWriter, message string) {
	Write(w, http.StatusBadRequest, message, "invalid_request_error", "")
}

func WriteInternal(w http.ResponseWriter) {
	Write(w, http.StatusInternalServerError, "Internal server error", "api_error", "")
}

func WriteUpstreamMapped(w http.ResponseWriter, status int, rawBody []byte) {
	message := extractUpstreamMessage(rawBody)
	switch status {
	case http.StatusBadRequest:
		Write(w, http.StatusBadRequest, fallback(message, "Invalid request"), "invalid_request_error", "")
	case http.StatusUnprocessableEntity:
		Write(w, http.StatusBadRequest, fallback(message, "Invalid request"), "invalid_request_error", "")
	case http.StatusConflict:
		Write(w, http.StatusBadRequest, fallback(message, "Invalid request"), "invalid_request_error", "")
	case http.StatusUnauthorized:
		Write(w, http.StatusUnauthorized, "Invalid API key", "authentication_error", "")
	case http.StatusRequestEntityTooLarge:
		Write(w, http.StatusBadRequest, "File too large. Max 50MB.", "invalid_request_error", "")
	case http.StatusTooManyRequests:
		Write(w, http.StatusTooManyRequests, fallback(message, "Rate limit exceeded"), "rate_limit_error", "")
	default:
		if status >= 500 {
			Write(w, http.StatusBadGateway, "Upstream error", "api_error", "")
			return
		}
		Write(w, status, fallback(message, "Upstream request failed"), "api_error", "")
	}
}

func fallback(value, fallback string) string {
	if value != "" {
		return value
	}
	return fallback
}

func extractUpstreamMessage(rawBody []byte) string {
	if len(rawBody) == 0 {
		return ""
	}
	var structured onemin.UpstreamError
	if err := json.Unmarshal(rawBody, &structured); err == nil {
		if structured.Error.Message != "" {
			return structured.Error.Message
		}
	}

	var generic map[string]any
	if err := json.Unmarshal(rawBody, &generic); err != nil {
		return ""
	}
	if errValue, ok := generic["error"]; ok {
		switch typed := errValue.(type) {
		case string:
			return typed
		case map[string]any:
			if msg, ok := typed["message"].(string); ok {
				return msg
			}
		}
	}
	if msg, ok := generic["message"].(string); ok {
		return msg
	}
	return ""
}
