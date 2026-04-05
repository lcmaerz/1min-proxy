package proxyhttp

import (
	"log"
	"net/http"
	"strings"
	"time"
)

func CORS(origin string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Conversation-ID, X-Create-Conversation, User-Agent")
		w.Header().Set("Access-Control-Expose-Headers", "X-Conversation-ID")
		w.Header().Set("Access-Control-Max-Age", "86400")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func RequestLogger(logLevel string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		writer := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(writer, r)

		switch normalizeLogLevel(logLevel) {
		case "debug":
			log.Printf(
				"level=debug method=%s path=%s query=%q remote=%s user_agent=%q status=%d duration_ms=%d",
				r.Method,
				r.URL.Path,
				r.URL.RawQuery,
				r.RemoteAddr,
				r.UserAgent(),
				writer.status,
				time.Since(start).Milliseconds(),
			)
		case "info":
			log.Printf(
				"level=info method=%s path=%s status=%d duration_ms=%d",
				r.Method,
				r.URL.Path,
				writer.status,
				time.Since(start).Milliseconds(),
			)
		case "warn", "error":
			// Suppress request-level info logs for warn/error levels.
		default:
			log.Printf(
				"level=info method=%s path=%s status=%d duration_ms=%d",
				r.Method,
				r.URL.Path,
				writer.status,
				time.Since(start).Milliseconds(),
			)
		}
	})
}

func normalizeLogLevel(level string) string {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug":
		return "debug"
	case "warn", "warning":
		return "warn"
	case "error":
		return "error"
	default:
		return "info"
	}
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(statusCode int) {
	w.status = statusCode
	w.ResponseWriter.WriteHeader(statusCode)
}

func (w *statusWriter) Flush() {
	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}
