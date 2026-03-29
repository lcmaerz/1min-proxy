package handlers

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/maerzlc/1min-proxy/internal/assets"
	"github.com/maerzlc/1min-proxy/internal/config"
	"github.com/maerzlc/1min-proxy/internal/onemin"
)

func TestAudioSpeechHandler(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"aiRecord":{"uuid":"u1","model":"tts-1","type":"TEXT_TO_SPEECH","status":"SUCCESS","temporaryUrl":"https://tts-assets.amazonaws.com/audio.mp3","aiRecordDetail":{"resultObject":["audio/path.mp3"]}}}`))
	}))
	defer upstream.Close()

	cfg := config.Config{
		MaxUploadBytes: 50 * 1024 * 1024,
		RequestTimeout: 10 * time.Second,
	}
	httpClient := &http.Client{
		Timeout: cfg.RequestTimeout,
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if strings.Contains(req.URL.Host, "amazonaws.com") {
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(strings.NewReader("fake-audio-bytes")),
					Header:     make(http.Header),
				}, nil
			}
			return http.DefaultTransport.RoundTrip(req)
		}),
	}
	client := onemin.NewClient(upstream.URL, httpClient)
	h := AudioSpeechHandler(Dependencies{
		Config: cfg,
		OneMin: client,
		AssetUpload: &assets.Uploader{
			Client:         client,
			FetchHTTP:      httpClient,
			MaxUploadBytes: cfg.MaxUploadBytes,
		},
		HTTPClient: httpClient,
	})

	req := httptest.NewRequest(http.MethodPost, "/v1/audio/speech", bytes.NewBufferString(`{"model":"tts-1","voice":"alloy","input":"hello","response_format":"mp3"}`))
	req.Header.Set("Authorization", "Bearer test-key")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 got %d", rec.Code)
	}
	if rec.Body.String() != "fake-audio-bytes" {
		t.Fatalf("expected proxied audio bytes")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

func TestAudioTranscription_InvalidMissingFile(t *testing.T) {
	cfg := config.Config{MaxUploadBytes: 50 * 1024 * 1024}
	h := AudioTranscriptionsHandler(Dependencies{
		Config:      cfg,
		AssetUpload: &assets.Uploader{},
	})

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.WriteField("model", "whisper-1")
	_ = writer.Close()

	req := httptest.NewRequest(http.MethodPost, "/v1/audio/transcriptions", &body)
	req.Header.Set("Authorization", "Bearer test-key")
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 got %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestReadAudioPart_Valid(t *testing.T) {
	content := []byte("RIFF....WAVE")
	file, header := createMultipartFile(t, "file", "audio.wav", "audio/wav", content)
	defer file.Close()

	bytesRead, contentType, err := readAudioPart(file, header, 1024)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !bytes.Equal(bytesRead, content) {
		t.Fatalf("unexpected bytes")
	}
	if contentType != "audio/wav" {
		t.Fatalf("unexpected content type: %s", contentType)
	}
}

func createMultipartFile(t *testing.T, fieldName, filename, contentType string, content []byte) (multipart.File, *multipart.FileHeader) {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile(fieldName, filename)
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatalf("write form file: %v", err)
	}
	_ = writer.Close()

	req := httptest.NewRequest(http.MethodPost, "/upload", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if err := req.ParseMultipartForm(1024 * 1024); err != nil {
		t.Fatalf("parse multipart form: %v", err)
	}
	file, header, err := req.FormFile(fieldName)
	if err != nil {
		t.Fatalf("read form file: %v", err)
	}
	header.Header.Set("Content-Type", contentType)
	return file, header
}

func TestContentTypeForAudioFormat(t *testing.T) {
	if got := contentTypeForAudioFormat("mp3"); got != "audio/mpeg" {
		t.Fatalf("unexpected content type: %s", got)
	}
	if got := contentTypeForAudioFormat("wav"); got != "audio/wav" {
		t.Fatalf("unexpected content type: %s", got)
	}
}

func TestAudioTranscription_RejectUnsupported(t *testing.T) {
	cfg := config.Config{MaxUploadBytes: 50 * 1024 * 1024}
	h := AudioTranscriptionsHandler(Dependencies{
		Config: cfg,
	})

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, _ := writer.CreateFormFile("file", "audio.txt")
	_, _ = io.Copy(part, bytes.NewBufferString("not audio"))
	_ = writer.WriteField("model", "whisper-1")
	_ = writer.Close()

	req := httptest.NewRequest(http.MethodPost, "/v1/audio/transcriptions", &body)
	req.Header.Set("Authorization", "Bearer test-key")
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 got %d", rec.Code)
	}
}
