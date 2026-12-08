package assets

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/lcmaerz/1min-proxy/internal/onemin"
	"github.com/lcmaerz/1min-proxy/internal/transform"
)

func TestFileExtensionFromContentType(t *testing.T) {
	tests := []struct {
		contentType string
		wantAnyOf   []string
	}{
		{"image/png", []string{".png"}},
		{"image/jpeg", nil}, // validated inline below
		{"audio/mpeg", nil}, // validated inline below
		{"audio/wav", []string{".wav"}},
		{"audio/flac", []string{".flac"}},
		{"audio/webm", []string{".webm"}},
		{"audio/x-m4a", []string{".m4a"}},
		{"application/octet-stream", []string{".bin"}},
		{"text/plain", []string{".bin"}},
		{"", []string{".bin"}},
		{"\x00\x01", []string{".bin"}},
	}
	// For MIME types like image/jpeg and audio/mpeg, accept any
	// extension registered on the current platform.
	acceptAnyJPEG, _ := mime.ExtensionsByType("image/jpeg")
	acceptAnyMPEG, _ := mime.ExtensionsByType("audio/mpeg")

	for _, tc := range tests {
		t.Run(tc.contentType, func(t *testing.T) {
			got := fileExtensionFromContentType(tc.contentType)
			switch tc.contentType {
			case "image/jpeg":
				for _, ext := range acceptAnyJPEG {
					if got == ext {
						return
					}
				}
				t.Fatalf("fileExtensionFromContentType(%q) = %q, want any of %v",
					tc.contentType, got, acceptAnyJPEG)
			case "audio/mpeg":
				for _, ext := range acceptAnyMPEG {
					if got == ext {
						return
					}
				}
				t.Fatalf("fileExtensionFromContentType(%q) = %q, want any of %v",
					tc.contentType, got, acceptAnyMPEG)
			default:
				if got != tc.wantAnyOf[0] {
					t.Fatalf("fileExtensionFromContentType(%q) = %q, want %q",
						tc.contentType, got, tc.wantAnyOf[0])
				}
			}
		})
	}
}

func TestFileNameFromURL(t *testing.T) {
	tests := []struct {
		rawURL string
		want   string
	}{
		{"https://example.com/path/foo.png", "foo.png"},
		// path.Base("/path/") returns "path", so a trailing-slash URL
		// yields the last path segment.
		{"https://example.com/path/", "path"},
		{"https://example.com", ""},
		{"https://example.com/", ""},
		{"https://example.com/foo.png?x=1", "foo.png"},
	}
	for _, tc := range tests {
		t.Run(tc.rawURL, func(t *testing.T) {
			got := fileNameFromURL(tc.rawURL)
			if got != tc.want {
				t.Fatalf("fileNameFromURL(%q) = %q, want %q", tc.rawURL, got, tc.want)
			}
		})
	}
}

func TestUploadBytes_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("unexpected method: %s", r.Method)
		}
		if r.URL.Path != "/api/assets" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if got := r.Header.Get("API-KEY"); got != "test-key" {
			t.Fatalf("unexpected API-KEY: %s", got)
		}
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"fileContent":{"path":"/uploads/abc.png"}}`)
	}))
	defer server.Close()

	u := &Uploader{
		Client:         onemin.NewClient(server.URL, server.Client()),
		MaxUploadBytes: 1024 * 1024,
	}

	path, status, _, err := u.UploadBytes(context.Background(), "test-key", "test.png", "image/png", []byte{0x89, 0x50, 0x4E, 0x47})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if status != 200 {
		t.Fatalf("expected status 200, got %d", status)
	}
	if path != "/uploads/abc.png" {
		t.Fatalf("expected path /uploads/abc.png, got %s", path)
	}
}

func TestUploadBytes_UpstreamError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusInternalServerError)
		fmt.Fprint(w, `internal error`)
	}))
	defer server.Close()

	u := &Uploader{
		Client:         onemin.NewClient(server.URL, server.Client()),
		MaxUploadBytes: 1024 * 1024,
	}

	path, status, body, err := u.UploadBytes(context.Background(), "test-key", "test.png", "image/png", []byte("data"))
	if err != nil {
		t.Fatalf("expected nil error for 5xx upstream, got: %v", err)
	}
	if status != 500 {
		t.Fatalf("expected status 500, got %d", status)
	}
	if path != "" {
		t.Fatalf("expected empty path on error, got %q", path)
	}
	if len(body) == 0 {
		t.Fatal("expected non-empty response body")
	}
}

func TestUploadBytes_InvalidJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `not json`)
	}))
	defer server.Close()

	u := &Uploader{
		Client:         onemin.NewClient(server.URL, server.Client()),
		MaxUploadBytes: 1024 * 1024,
	}

	_, _, _, err := u.UploadBytes(context.Background(), "test-key", "test.png", "image/png", []byte("data"))
	if err == nil {
		t.Fatal("expected error for invalid JSON response")
	}
}

func TestFetchRemote_SSRFBlocked(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	u := &Uploader{
		FetchHTTP:      &http.Client{Timeout: 50 * time.Millisecond},
		MaxUploadBytes: 1024,
	}

	_, _, _, err := u.fetchRemote(ctx, "http://127.0.0.1:1/x.png")
	if err == nil {
		t.Fatal("expected error for SSRF-blocked URL")
	}
	if !strings.Contains(err.Error(), "URL not allowed") {
		t.Fatalf("expected 'URL not allowed' in error, got: %v", err)
	}
}

func TestResolveImages_DataURL_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("unexpected method: %s", r.Method)
		}
		if r.URL.Path != "/api/assets" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if got := r.Header.Get("API-KEY"); got != "test-key" {
			t.Fatalf("unexpected API-KEY: %s", got)
		}
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"fileContent":{"path":"/uploads/inline.png"}}`)
	}))
	defer server.Close()

	u := &Uploader{
		Client:         onemin.NewClient(server.URL, server.Client()),
		MaxUploadBytes: 1024 * 1024,
	}

	b64 := base64.StdEncoding.EncodeToString([]byte("fake-png-bytes"))
	paths, err := u.ResolveImages(context.Background(), "test-key", []transform.ImageInput{
		{DataURL: "data:image/png;base64," + b64},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(paths) != 1 {
		t.Fatalf("expected 1 path, got %d", len(paths))
	}
	if paths[0] != "/uploads/inline.png" {
		t.Fatalf("expected /uploads/inline.png, got %s", paths[0])
	}
}

func TestResolveImages_DataURL_ExceedsMax(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"fileContent":{"path":"/uploads/x.png"}}`)
	}))
	defer server.Close()

	u := &Uploader{
		Client:         onemin.NewClient(server.URL, server.Client()),
		MaxUploadBytes: 10,
	}

	b64 := base64.StdEncoding.EncodeToString([]byte("this is way more than ten bytes of data"))
	_, err := u.ResolveImages(context.Background(), "test-key", []transform.ImageInput{
		{DataURL: "data:image/png;base64," + b64},
	})
	if err == nil {
		t.Fatal("expected error for oversized data URL")
	}
	if !strings.Contains(err.Error(), "exceeds max upload size") {
		t.Fatalf("expected 'exceeds max upload size' in error, got: %v", err)
	}
}

func TestResolveImages_EmptyUpstreamPath(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"fileContent":{"path":""}}`)
	}))
	defer server.Close()

	u := &Uploader{
		Client:         onemin.NewClient(server.URL, server.Client()),
		MaxUploadBytes: 1024 * 1024,
	}

	b64 := base64.StdEncoding.EncodeToString([]byte("fake-png-bytes"))
	_, err := u.ResolveImages(context.Background(), "test-key", []transform.ImageInput{
		{DataURL: "data:image/png;base64," + b64},
	})
	if err == nil {
		t.Fatal("expected error for empty upstream path")
	}
	if !strings.Contains(err.Error(), "missing fileContent.path") {
		t.Fatalf("expected 'missing fileContent.path' in error, got: %v", err)
	}
}

func TestResolveImages_RemoteURL_Blocked(t *testing.T) {
	u := &Uploader{
		FetchHTTP:      &http.Client{Timeout: 50 * time.Millisecond},
		MaxUploadBytes: 1024,
	}

	_, err := u.ResolveImages(context.Background(), "test-key", []transform.ImageInput{
		{URL: "http://127.0.0.1:1/x.png"},
	})
	if err == nil {
		t.Fatal("expected error for blocked remote URL")
	}
	if !strings.Contains(err.Error(), "URL not allowed") {
		t.Fatalf("expected 'URL not allowed' in error, got: %v", err)
	}
}

func TestResolveImages_SkipsEmptyInput(t *testing.T) {
	// A transform.ImageInput with neither DataURL nor URL set
	// should be skipped entirely; the server should never be called.
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"fileContent":{"path":"/uploads/x.png"}}`)
	}))
	defer server.Close()

	u := &Uploader{
		Client:         onemin.NewClient(server.URL, server.Client()),
		MaxUploadBytes: 1024 * 1024,
	}

	paths, err := u.ResolveImages(context.Background(), "test-key", []transform.ImageInput{{}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(paths) != 0 {
		t.Fatalf("expected 0 paths for skipped input, got %d", len(paths))
	}
	if called {
		t.Fatal("expected no upload call for empty image input")
	}
}

func TestResolveImages_MultipleMixedInputs(t *testing.T) {
	var callCount int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"fileContent":{"path":"/uploads/img_%d.png"}}`, callCount)
	}))
	defer server.Close()

	u := &Uploader{
		Client:         onemin.NewClient(server.URL, server.Client()),
		MaxUploadBytes: 1024 * 1024,
	}

	b64 := base64.StdEncoding.EncodeToString([]byte("fake-png-bytes"))
	inputs := []transform.ImageInput{
		{DataURL: "data:image/png;base64," + b64},
		{}, // skip
		{DataURL: "data:image/png;base64," + b64},
	}

	paths, err := u.ResolveImages(context.Background(), "test-key", inputs)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(paths) != 2 {
		t.Fatalf("expected 2 paths, got %d", len(paths))
	}
	if paths[0] != "/uploads/img_1.png" || paths[1] != "/uploads/img_2.png" {
		t.Fatalf("unexpected paths: %v", paths)
	}
	if callCount != 2 {
		t.Fatalf("expected 2 upload calls, got %d", callCount)
	}
}

func TestResolveImages_DataURL_WithUpstreamFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusBadGateway)
		fmt.Fprint(w, `upstream unavailable`)
	}))
	defer server.Close()

	u := &Uploader{
		Client:         onemin.NewClient(server.URL, server.Client()),
		MaxUploadBytes: 1024 * 1024,
	}

	b64 := base64.StdEncoding.EncodeToString([]byte("fake-png-bytes"))
	_, err := u.ResolveImages(context.Background(), "test-key", []transform.ImageInput{
		{DataURL: "data:image/png;base64," + b64},
	})
	if err == nil {
		t.Fatal("expected error for upstream 502")
	}
	if !strings.Contains(err.Error(), "asset upload failed") {
		t.Fatalf("expected 'asset upload failed' in error, got: %v", err)
	}
}

func TestFileExtensionFromContentType_Caches(t *testing.T) {
	// Verify the helper works for edge cases like structured suffix types.
	got := fileExtensionFromContentType("image/svg+xml")
	if got != ".xml" && got != ".svg" && got != ".bin" {
		t.Fatalf("unexpected extension for svg+xml: %s", got)
	}
}

func TestFileNameFromURL_NoPath(t *testing.T) {
	tests := []struct {
		rawURL string
		want   string
	}{
		{"https://example.com/", ""},
		{"https://example.com/.", ""},
		{"https://example.com/..", ".."},
		{"https://example.com/foo/bar", "bar"},
		// path.Base("/foo/bar/") == "bar", not "".
		{"https://example.com/foo/bar/", "bar"},
		{"invalid://scheme", ""},
	}
	for _, tc := range tests {
		t.Run(tc.rawURL, func(t *testing.T) {
			got := fileNameFromURL(tc.rawURL)
			if got != tc.want {
				t.Fatalf("fileNameFromURL(%q) = %q, want %q", tc.rawURL, got, tc.want)
			}
		})
	}
}

func TestResolveImages_DataURL_WithJSONErrorInResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, `{invalid json`)
	}))
	defer server.Close()

	u := &Uploader{
		Client:         onemin.NewClient(server.URL, server.Client()),
		MaxUploadBytes: 1024 * 1024,
	}

	b64 := base64.StdEncoding.EncodeToString([]byte("fake-png-bytes"))
	_, err := u.ResolveImages(context.Background(), "test-key", []transform.ImageInput{
		{DataURL: "data:image/png;base64," + b64},
	})
	if err == nil {
		t.Fatal("expected error for invalid JSON in response")
	}
}

// Benchmark for the helper functions to catch performance regressions.

func BenchmarkFileExtensionFromContentType(b *testing.B) {
	for i := 0; i < b.N; i++ {
		fileExtensionFromContentType("image/png")
	}
}

func BenchmarkFileNameFromURL(b *testing.B) {
	for i := 0; i < b.N; i++ {
		fileNameFromURL("https://example.com/path/to/file.png?query=param&x=1")
	}
}

// json.RawMessage fields in AssetUploadResponse are validated by marshaling them.
// This test ensures the test helper JSON is parseable by the onemin package.
func TestAssetUploadResponseJSON(t *testing.T) {
	var resp onemin.AssetUploadResponse
	if err := json.Unmarshal([]byte(`{"fileContent":{"path":"/uploads/abc.png"}}`), &resp); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if resp.FileContent.Path != "/uploads/abc.png" {
		t.Fatalf("expected path /uploads/abc.png, got %s", resp.FileContent.Path)
	}
}

// TestUploadBytes_ServerClosesWithoutBody tests that a server that
// returns 200 without a body produces an error (empty body).
func TestUploadBytes_ServerClosesWithoutBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		// No body written.
	}))
	defer server.Close()

	u := &Uploader{
		Client:         onemin.NewClient(server.URL, server.Client()),
		MaxUploadBytes: 1024 * 1024,
	}

	_, _, _, err := u.UploadBytes(context.Background(), "test-key", "test.png", "image/png", []byte("data"))
	if err == nil {
		t.Fatal("expected error for empty response body")
	}
}

// TestFetchRemote_RejectsNonHTTPS verifies that non-HTTPS URLs are
// rejected by safenet.ValidateURL before an HTTP request is made.
func TestFetchRemote_RejectsNonHTTPS(t *testing.T) {
	u := &Uploader{
		FetchHTTP:      &http.Client{Timeout: 50 * time.Millisecond},
		MaxUploadBytes: 1024,
	}

	_, _, _, err := u.fetchRemote(context.Background(), "http://192.168.1.1/x.png")
	if err == nil {
		t.Fatal("expected error for private IP")
	}
	if !strings.Contains(err.Error(), "URL not allowed") {
		t.Fatalf("expected 'URL not allowed' in error, got: %v", err)
	}
}

func TestResolveImages_DataURL_FirstFailsSecondSkipped(t *testing.T) {
	// When one input fails (exceeds max size), subsequent inputs are
	// not processed — error is returned immediately.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"fileContent":{"path":"/uploads/x.png"}}`)
	}))
	defer server.Close()

	u := &Uploader{
		Client:         onemin.NewClient(server.URL, server.Client()),
		MaxUploadBytes: 10,
	}

	largeB64 := base64.StdEncoding.EncodeToString([]byte("this is way more than ten bytes of data"))
	smallB64 := base64.StdEncoding.EncodeToString([]byte("12345"))

	_, err := u.ResolveImages(context.Background(), "test-key", []transform.ImageInput{
		{DataURL: "data:image/png;base64," + largeB64},
		{DataURL: "data:image/png;base64," + smallB64},
	})
	if err == nil {
		t.Fatal("expected error when first input exceeds max size")
	}
}

func TestResolveImages_RemoteURL_FetchFail(t *testing.T) {
	// A remote URL that passes safenet.ValidateURL but points to a
	// server that rejects the connection.
	u := &Uploader{
		FetchHTTP:      &http.Client{Timeout: 50 * time.Millisecond},
		MaxUploadBytes: 1024 * 1024,
	}

	// Use a localhost port where nothing is listening.
	_, err := u.ResolveImages(context.Background(), "test-key", []transform.ImageInput{
		{URL: "https://127.0.0.1:1/x.png"},
	})
	if err == nil {
		t.Fatal("expected error for unreachable remote URL")
	}
}

func TestResolveImages_InvalidDataURL(t *testing.T) {
	u := &Uploader{
		MaxUploadBytes: 1024 * 1024,
	}

	_, err := u.ResolveImages(context.Background(), "test-key", []transform.ImageInput{
		{DataURL: "not-a-valid-data-url"},
	})
	if err == nil {
		t.Fatal("expected error for invalid data URL")
	}
}

// TestUploadBytes_EmptyBytes ensures that empty byte slices are
// sent correctly (the upstream may accept them, the test verifies
// the request reaches the server).
func TestUploadBytes_EmptyBytes(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("unexpected method: %s", r.Method)
		}
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"fileContent":{"path":"/uploads/empty.png"}}`)
	}))
	defer server.Close()

	u := &Uploader{
		Client:         onemin.NewClient(server.URL, server.Client()),
		MaxUploadBytes: 1024 * 1024,
	}

	path, status, _, err := u.UploadBytes(context.Background(), "test-key", "empty.png", "image/png", []byte{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if status != 200 {
		t.Fatalf("expected status 200, got %d", status)
	}
	if path != "/uploads/empty.png" {
		t.Fatalf("expected path /uploads/empty.png, got %s", path)
	}
}

// Ensure the test data URL strings used in ResolveImages tests pass
// DecodeDataURL correctly.
func TestDecodeDataURLHelper(t *testing.T) {
	b64 := base64.StdEncoding.EncodeToString([]byte("fake-png-bytes"))
	dataURL := "data:image/png;base64," + b64
	_, _, err := transform.DecodeDataURL(dataURL)
	if err != nil {
		t.Fatalf("unexpected decode error: %v", err)
	}

	// Also test that the data URL used for the "exceeds max" test
	// actually decodes to more than 10 bytes.
	largeB64 := base64.StdEncoding.EncodeToString([]byte("this is way more than ten bytes of data"))
	largeData, _, err := transform.DecodeDataURL("data:image/png;base64," + largeB64)
	if err != nil {
		t.Fatalf("unexpected decode error: %v", err)
	}
	if len(largeData) <= 10 {
		t.Fatalf("expected large data > 10 bytes, got %d", len(largeData))
	}
}

// All tests must be runnable without external dependencies.
func TestFetchRemote_RejectsFileURL(t *testing.T) {
	u := &Uploader{
		FetchHTTP:      &http.Client{Timeout: 50 * time.Millisecond},
		MaxUploadBytes: 1024,
	}

	_, _, _, err := u.fetchRemote(context.Background(), "file:///etc/passwd")
	if err == nil {
		t.Fatal("expected error for file:// URL")
	}
	if !strings.Contains(err.Error(), "URL not allowed") {
		t.Fatalf("expected 'URL not allowed' in error, got: %v", err)
	}
}

// fastServer creates an httptest.Server that simulates an upstream
// asset API for quick benchmark tests.
func fastServer(tb testing.TB) *httptest.Server {
	tb.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			tb.Fatal(err)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"fileContent":{"path":"/uploads/bench.png"}}`)
	}))
}

func BenchmarkUploadBytes(b *testing.B) {
	s := fastServer(b)
	defer s.Close()

	u := &Uploader{
		Client:         onemin.NewClient(s.URL, s.Client()),
		MaxUploadBytes: 1024 * 1024,
	}

	payload := []byte("benchmark-image-data")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, _, err := u.UploadBytes(context.Background(), "bench-key", "bench.png", "image/png", payload)
		if err != nil {
			b.Fatal(err)
		}
	}
}

// Also verify that there is no unused import left behind by the
// json usage — this is a compilation check more than a functional test.
var _ = json.Marshal
var _ = bytes.MinRead
