package proxyhttp

import (
	"net/http"

	"github.com/lcmaerz/1min-proxy/internal/handlers"
)

func NewRouter(deps handlers.Dependencies) http.Handler {
	healthMux := http.NewServeMux()
	healthMux.HandleFunc("GET /healthz", handlers.HealthzHandler())
	healthMux.HandleFunc("GET /readyz", handlers.ReadyzHandler(deps))

	apiMux := http.NewServeMux()
	apiMux.HandleFunc("GET /v1/models", handlers.ModelsHandler(deps))
	apiMux.HandleFunc("GET /v1/models/{model}", handlers.ModelRetrieveHandler(deps))
	apiMux.HandleFunc("POST /v1/chat/completions", handlers.ChatCompletionsHandler(deps))
	apiMux.HandleFunc("POST /v1/images/generations", handlers.ImagesGenerationsHandler(deps))
	apiMux.HandleFunc("POST /v1/audio/speech", handlers.AudioSpeechHandler(deps))
	apiMux.HandleFunc("POST /v1/audio/transcriptions", handlers.AudioTranscriptionsHandler(deps))

	apiMux.HandleFunc("POST /v1/completions", handlers.NotSupportedHandler("POST /v1/completions"))
	apiMux.HandleFunc("POST /v1/embeddings", handlers.NotSupportedHandler("POST /v1/embeddings"))

	apiHandler := CORS(deps.Config.CORSOrigin, RequestLogger(deps.Config.LogLevel, apiMux))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
			healthMux.ServeHTTP(w, r)
			return
		}
		apiHandler.ServeHTTP(w, r)
	})
}
