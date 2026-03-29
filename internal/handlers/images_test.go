package handlers

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/maerzlc/1min-proxy/internal/assets"
	"github.com/maerzlc/1min-proxy/internal/config"
	"github.com/maerzlc/1min-proxy/internal/onemin"
)

func TestImagesGenerationsHandler(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"aiRecord":{"uuid":"u1","model":"black-forest-labs/flux-schnell","type":"IMAGE_GENERATOR","status":"SUCCESS","aiRecordDetail":{"resultObject":["images/example.webp"]}}}`))
	}))
	defer upstream.Close()

	cfg := config.Config{
		DefaultImageModel: "black-forest-labs/flux-schnell",
		MaxUploadBytes:    50 * 1024 * 1024,
		RequestTimeout:    10 * time.Second,
	}
	httpClient := &http.Client{Timeout: cfg.RequestTimeout}
	client := onemin.NewClient(upstream.URL, httpClient)
	h := ImagesGenerationsHandler(Dependencies{
		Config: cfg,
		OneMin: client,
		AssetUpload: &assets.Uploader{
			Client:         client,
			FetchHTTP:      httpClient,
			MaxUploadBytes: cfg.MaxUploadBytes,
		},
		HTTPClient: httpClient,
	})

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
}
