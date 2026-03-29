package handlers

import (
	"net/http"

	apierrors "github.com/maerzlc/1min-proxy/internal/errors"
)

func NotSupportedHandler(endpoint string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		apierrors.Write(
			w,
			http.StatusNotFound,
			endpoint+" is not supported by this proxy. Supported endpoints: /v1/chat/completions, /v1/images/generations, /v1/audio/speech, /v1/audio/transcriptions, /v1/models.",
			"invalid_request_error",
			"endpoint_not_found",
		)
	}
}
