package proxyhttp

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/lcmaerz/1min-proxy/internal/config"
	"github.com/lcmaerz/1min-proxy/internal/handlers"
)

func TestNewRouter_Healthz(t *testing.T) {
	router := NewRouter(handlers.Dependencies{
		Config: config.Config{
			CORSOrigin:      "*",
			LogLevel:        "info",
			UpstreamBaseURL: "https://api.1min.ai",
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 got %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestNewRouter_Readyz(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()

	router := NewRouter(handlers.Dependencies{
		Config: config.Config{
			CORSOrigin:      "*",
			LogLevel:        "info",
			UpstreamBaseURL: upstream.URL,
			RequestTimeout:  10 * time.Second,
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 got %d body=%s", rec.Code, rec.Body.String())
	}
}
