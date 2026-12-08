package handlers

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/lcmaerz/1min-proxy/internal/assets"
	"github.com/lcmaerz/1min-proxy/internal/config"
	"github.com/lcmaerz/1min-proxy/internal/onemin"
)

func newImagesTestHandler(upstreamURL string, asyncTimeout time.Duration) http.Handler {
	cfg := config.Config{
		DefaultImageModel: "black-forest-labs/flux-dev",
		MaxUploadBytes:    50 * 1024 * 1024,
		RequestTimeout:    10 * time.Second,
		ImageAsyncTimeout: asyncTimeout,
	}
	httpClient := &http.Client{Timeout: cfg.RequestTimeout}
	client := onemin.NewClient(upstreamURL, httpClient)
	return ImagesGenerationsHandler(Dependencies{
		Config: cfg,
		OneMin: client,
		AssetUpload: &assets.Uploader{
			Client:         client,
			FetchHTTP:      httpClient,
			MaxUploadBytes: cfg.MaxUploadBytes,
		},
		HTTPClient: httpClient,
	})
}

func TestImagesGenerationsHandler(t *testing.T) {
	var featuresBody []byte
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/features" {
			featuresBody, _ = io.ReadAll(r.Body)
		}
		_, _ = w.Write([]byte(`{"aiRecord":{"uuid":"u1","model":"black-forest-labs/flux-dev","type":"IMAGE_GENERATOR","status":"SUCCESS","aiRecordDetail":{"resultObject":["images/example.webp"]}}}`))
	}))
	defer upstream.Close()

	h := newImagesTestHandler(upstream.URL, 10*time.Second)

	req := httptest.NewRequest(http.MethodPost, "/v1/images/generations", bytes.NewBufferString(`{"model":"dall-e-3","prompt":"logo","n":1}`))
	req.Header.Set("Authorization", "Bearer test-key")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 got %d body=%s", rec.Code, rec.Body.String())
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte(`https://api.1min.ai/images/example.webp`)) {
		t.Fatalf("expected transformed asset URL")
	}
	if !bytes.Contains(featuresBody, []byte(`"async":true`)) {
		t.Fatalf("expected async=true in upstream request, got %s", featuresBody)
	}
}

func TestImagesGenerationsHandler_AsyncPolling(t *testing.T) {
	var polls int
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/features":
			_, _ = w.Write([]byte(`{"aiRecord":{"uuid":"u1","status":"PROCESSING"}}`))
		case "/api/results/u1":
			polls++
			if polls < 2 {
				_, _ = w.Write([]byte(`{"aiRecord":{"uuid":"u1","status":"PROCESSING"}}`))
				return
			}
			_, _ = w.Write([]byte(`{"aiRecord":{"uuid":"u1","status":"SUCCESS","aiRecordDetail":{"resultObject":["images/out.webp"]}}}`))
		default:
			t.Errorf("unexpected upstream path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstream.Close()

	h := newImagesTestHandler(upstream.URL, 10*time.Second)

	req := httptest.NewRequest(http.MethodPost, "/v1/images/generations", bytes.NewBufferString(`{"prompt":"logo"}`))
	req.Header.Set("Authorization", "Bearer test-key")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 got %d body=%s", rec.Code, rec.Body.String())
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte(`https://api.1min.ai/images/out.webp`)) {
		t.Fatalf("expected polled asset URL, body=%s", rec.Body.String())
	}
	if polls < 2 {
		t.Fatalf("expected at least 2 polls, got %d", polls)
	}
}

func TestImagesGenerationsHandler_AsyncTimeout(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"aiRecord":{"uuid":"u1","status":"PROCESSING"}}`))
	}))
	defer upstream.Close()

	h := newImagesTestHandler(upstream.URL, 50*time.Millisecond)

	req := httptest.NewRequest(http.MethodPost, "/v1/images/generations", bytes.NewBufferString(`{"prompt":"logo"}`))
	req.Header.Set("Authorization", "Bearer test-key")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusGatewayTimeout {
		t.Fatalf("expected 504 got %d body=%s", rec.Code, rec.Body.String())
	}
}
