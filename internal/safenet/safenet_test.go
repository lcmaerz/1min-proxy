package safenet

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

func TestValidateURL(t *testing.T) {
	tests := []struct {
		name    string
		rawURL  string
		wantErr bool
	}{
		{name: "public ip allowed", rawURL: "https://8.8.8.8/image.png", wantErr: false},
		{name: "localhost blocked", rawURL: "http://localhost:8080", wantErr: true},
		{name: "loopback blocked", rawURL: "http://127.0.0.1:8080", wantErr: true},
		{name: "metadata blocked", rawURL: "http://169.254.169.254/latest/meta-data", wantErr: true},
		{name: "private blocked", rawURL: "http://192.168.1.1/a.png", wantErr: true},
		{name: "non-http blocked", rawURL: "file:///etc/passwd", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateURL(tc.rawURL)
			if (err != nil) != tc.wantErr {
				t.Fatalf("unexpected error state for %q: %v", tc.rawURL, err)
			}
		})
	}
}

func TestValidateURLWithAllowedHosts(t *testing.T) {
	err := ValidateURLWithAllowedHosts("https://cdn.1min.ai/a.png", []string{"1min.ai", "amazonaws.com"})
	if err != nil {
		t.Fatalf("expected allowed host to pass validation: %v", err)
	}

	err = ValidateURLWithAllowedHosts("https://example.com/a.png", []string{"1min.ai", "amazonaws.com"})
	if err == nil {
		t.Fatalf("expected host allowlist validation to fail")
	}
}

func TestNewSafeTransport_BlocksPrivateDial(t *testing.T) {
	transport := NewSafeTransport(&http.Transport{})
	_, err := transport.DialContext(context.Background(), "tcp", "127.0.0.1:80")
	if err == nil {
		t.Fatalf("expected private dial to fail")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "url not allowed") {
		t.Fatalf("expected URL not allowed error, got: %v", err)
	}
}
