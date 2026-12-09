package handlers

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"
	"time"

	"github.com/lcmaerz/1min-proxy/internal/assets"
	"github.com/lcmaerz/1min-proxy/internal/config"
	"github.com/lcmaerz/1min-proxy/internal/onemin"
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

func TestAudioTranscriptions_ForwardsOptionalFields(t *testing.T) {
	var captured onemin.FeatureRequest

	features := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/features" {
			t.Errorf("unexpected features path: %s", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&captured); err != nil {
			t.Errorf("decode features body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"aiRecord":{"uuid":"u1","model":"whisper-1","type":"SPEECH_TO_TEXT","status":"SUCCESS","aiRecordDetail":{"resultObject":"hello world"}}}`))
	}))
	defer features.Close()

	assetUp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/assets" {
			t.Errorf("unexpected asset path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"fileContent":{"path":"/uploads/audio.wav","type":"audio/wav","status":"SUCCESS"}}`))
	}))
	defer assetUp.Close()

	cfg := config.Config{
		MaxUploadBytes: 50 * 1024 * 1024,
		RequestTimeout: 10 * time.Second,
	}
	assetClient := onemin.NewClient(assetUp.URL, assetUp.Client())
	h := AudioTranscriptionsHandler(Dependencies{
		Config: cfg,
		OneMin: onemin.NewClient(features.URL, features.Client()),
		AssetUpload: &assets.Uploader{
			Client:         assetClient,
			FetchHTTP:      &http.Client{Timeout: 5 * time.Second},
			MaxUploadBytes: cfg.MaxUploadBytes,
		},
	})

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", `form-data; name="file"; filename="audio.wav"`)
	header.Set("Content-Type", "audio/wav")
	part, _ := writer.CreatePart(header)
	_, _ = part.Write([]byte("RIFF\x00\x00\x00\x00WAVE"))
	_ = writer.WriteField("model", "whisper-1")
	_ = writer.WriteField("response_format", "text")
	_ = writer.WriteField("language", "en")
	_ = writer.WriteField("prompt", "Transcribe technical terms carefully.")
	_ = writer.WriteField("temperature", "0.2")
	_ = writer.Close()

	req := httptest.NewRequest(http.MethodPost, "/v1/audio/transcriptions", &body)
	req.Header.Set("Authorization", "Bearer test-key")
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 got %d body=%s", rec.Code, rec.Body.String())
	}

	if captured.Type != "SPEECH_TO_TEXT" {
		t.Fatalf("expected type=SPEECH_TO_TEXT got %q", captured.Type)
	}
	if !captured.Async {
		t.Fatal("expected async=true in upstream STT request")
	}
	if captured.PromptObject.AudioURL != "/uploads/audio.wav" {
		t.Fatalf("expected audioURL=/uploads/audio.wav got %q", captured.PromptObject.AudioURL)
	}
	if captured.PromptObject.ResponseFmt != "text" {
		t.Fatalf("expected response_format=text got %q", captured.PromptObject.ResponseFmt)
	}
	if captured.PromptObject.Language != "en" {
		t.Fatalf("expected language=en got %q", captured.PromptObject.Language)
	}
	if captured.PromptObject.Prompt != "Transcribe technical terms carefully." {
		t.Fatalf("expected prompt got %q", captured.PromptObject.Prompt)
	}
	if captured.PromptObject.Temperature == nil {
		t.Fatalf("expected temperature pointer, got nil")
	}
	if *captured.PromptObject.Temperature != 0.2 {
		t.Fatalf("expected temperature=0.2 got %v", *captured.PromptObject.Temperature)
	}
}

func newTranscriptionsTestHandler(featuresURL, assetsURL string, sttTimeout time.Duration) http.Handler {
	cfg := config.Config{
		MaxUploadBytes:  50 * 1024 * 1024,
		RequestTimeout:  10 * time.Second,
		STTAsyncTimeout: sttTimeout,
	}
	assetClient := onemin.NewClient(assetsURL, &http.Client{Timeout: 10 * time.Second})
	return AudioTranscriptionsHandler(Dependencies{
		Config: cfg,
		OneMin: onemin.NewClient(featuresURL, &http.Client{Timeout: 10 * time.Second}),
		AssetUpload: &assets.Uploader{
			Client:         assetClient,
			FetchHTTP:      &http.Client{Timeout: 10 * time.Second},
			MaxUploadBytes: cfg.MaxUploadBytes,
		},
	})
}

func newAssetsTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"fileContent":{"path":"/uploads/audio.wav","type":"audio/wav","status":"SUCCESS"}}`))
	}))
}

func runTranscriptionsRequest(t *testing.T, h http.Handler) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", `form-data; name="file"; filename="audio.wav"`)
	header.Set("Content-Type", "audio/wav")
	part, _ := writer.CreatePart(header)
	_, _ = part.Write([]byte("RIFF\x00\x00\x00\x00WAVE"))
	_ = writer.WriteField("model", "whisper-1")
	_ = writer.Close()

	req := httptest.NewRequest(http.MethodPost, "/v1/audio/transcriptions", &body)
	req.Header.Set("Authorization", "Bearer test-key")
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestAudioTranscriptions_AsyncPolling(t *testing.T) {
	var polls int
	features := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
			_, _ = w.Write([]byte(`{"aiRecord":{"uuid":"u1","status":"SUCCESS","aiRecordDetail":{"resultObject":"hello from polling"}}}`))
		default:
			t.Errorf("unexpected upstream path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer features.Close()

	assetUp := newAssetsTestServer(t)
	defer assetUp.Close()

	rec := runTranscriptionsRequest(t, newTranscriptionsTestHandler(features.URL, assetUp.URL, 10*time.Second))

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 got %d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "hello from polling") {
		t.Fatalf("expected polled transcription text, body=%s", rec.Body.String())
	}
	if polls < 2 {
		t.Fatalf("expected at least 2 polls, got %d", polls)
	}
}

func TestAudioTranscriptions_AsyncTimeout(t *testing.T) {
	features := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"aiRecord":{"uuid":"u1","status":"PROCESSING"}}`))
	}))
	defer features.Close()

	assetUp := newAssetsTestServer(t)
	defer assetUp.Close()

	rec := runTranscriptionsRequest(t, newTranscriptionsTestHandler(features.URL, assetUp.URL, 50*time.Millisecond))

	if rec.Code != http.StatusGatewayTimeout {
		t.Fatalf("expected 504 got %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestAudioTranscriptions_InvalidTemperature(t *testing.T) {
	assetUp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"fileContent":{"path":"/uploads/audio.wav","type":"audio/wav","status":"SUCCESS"}}`))
	}))
	defer assetUp.Close()

	cfg := config.Config{MaxUploadBytes: 50 * 1024 * 1024}
	h := AudioTranscriptionsHandler(Dependencies{
		Config: cfg,
		AssetUpload: &assets.Uploader{
			Client:         onemin.NewClient(assetUp.URL, assetUp.Client()),
			MaxUploadBytes: cfg.MaxUploadBytes,
		},
	})

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", `form-data; name="file"; filename="audio.wav"`)
	header.Set("Content-Type", "audio/wav")
	part, _ := writer.CreatePart(header)
	_, _ = part.Write([]byte("RIFF\x00\x00\x00\x00WAVE"))
	_ = writer.WriteField("model", "whisper-1")
	_ = writer.WriteField("temperature", "not-a-number")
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
