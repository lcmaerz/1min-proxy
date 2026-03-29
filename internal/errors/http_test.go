package apierrors

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWriteUpstreamMapped_TooLarge(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteUpstreamMapped(rec, http.StatusRequestEntityTooLarge, []byte(`{"error":{"message":"too large"}}`))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "File too large") {
		t.Fatalf("expected file size message")
	}
}

func TestWriteAuthError(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteAuthError(rec)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestWriteModelNotFound(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteModelNotFound(rec, "banana-model", "chat")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "model_not_found") {
		t.Fatalf("expected model_not_found code in body: %s", body)
	}
	if !strings.Contains(body, "banana-model") {
		t.Fatalf("expected model name in body: %s", body)
	}
	if !strings.Contains(body, "chat") {
		t.Fatalf("expected feature context in body: %s", body)
	}
	if !strings.Contains(body, "/v1/models") {
		t.Fatalf("expected discovery hint in body: %s", body)
	}
	if !strings.Contains(body, `"param":"model"`) {
		t.Fatalf("expected param=model in body: %s", body)
	}
}

func TestWriteModelNotFound_NoFeature(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteModelNotFound(rec, "unknown", "")
	body := rec.Body.String()
	if !strings.Contains(body, "unknown") {
		t.Fatalf("expected model name in body: %s", body)
	}
	if !strings.Contains(body, "/v1/models") {
		t.Fatalf("expected discovery hint: %s", body)
	}
}
