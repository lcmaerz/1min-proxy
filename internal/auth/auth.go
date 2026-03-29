package auth

import (
	"errors"
	"net/http"
	"strings"
)

var ErrMissingAuth = errors.New("missing authorization header")

func ExtractAPIKey(r *http.Request) (string, error) {
	header := r.Header.Get("Authorization")
	if header == "" {
		return "", ErrMissingAuth
	}
	parts := strings.SplitN(header, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || strings.TrimSpace(parts[1]) == "" {
		return "", ErrMissingAuth
	}
	return strings.TrimSpace(parts[1]), nil
}
