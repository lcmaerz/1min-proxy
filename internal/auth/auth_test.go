package auth

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestExtractAPIKey(t *testing.T) {
	tests := []struct {
		name    string
		header  string
		want    string
		wantErr bool
	}{
		{name: "empty header", header: "", want: "", wantErr: true},
		{name: "wrong scheme Basic", header: "Basic abc", want: "", wantErr: true},
		{name: "Bearer alone no token", header: "Bearer", want: "", wantErr: true},
		{name: "Bearer with only whitespace", header: "Bearer ", want: "", wantErr: true},
		{name: "Bearer with token", header: "Bearer abc", want: "abc", wantErr: false},
		{name: "lowercase bearer", header: "bearer abc", want: "abc", wantErr: false},
		{name: "uppercase BEARER", header: "BEARER abc", want: "abc", wantErr: false},
		{name: "leading trailing whitespace", header: "Bearer  abc  ", want: "abc", wantErr: false},
		{name: "multi-word token", header: "Bearer abc def", want: "abc def", wantErr: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tc.header != "" {
				req.Header.Set("Authorization", tc.header)
			}

			got, err := ExtractAPIKey(req)

			if tc.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				if !errors.Is(err, ErrMissingAuth) {
					t.Fatalf("expected ErrMissingAuth, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("want %q, got %q", tc.want, got)
			}
		})
	}
}

func TestErrMissingAuth(t *testing.T) {
	if ErrMissingAuth == nil {
		t.Fatal("ErrMissingAuth must not be nil")
	}
}
