package handlers

import (
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"time"
)

type healthStatus struct {
	Status string `json:"status"`
}

func HealthzHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(healthStatus{Status: "ok"})
	}
}

func ReadyzHandler(deps Dependencies) http.HandlerFunc {
	address := upstreamDialAddress(deps.Config.UpstreamBaseURL)

	return func(w http.ResponseWriter, _ *http.Request) {
		dialer := &net.Dialer{Timeout: 2 * time.Second}
		conn, err := dialer.Dial("tcp", address)
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(healthStatus{Status: "not_ready"})
			return
		}
		_ = conn.Close()

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(healthStatus{Status: "ready"})
	}
}

func upstreamDialAddress(rawBaseURL string) string {
	parsed, err := url.Parse(rawBaseURL)
	if err != nil {
		return "api.1min.ai:443"
	}
	host := parsed.Hostname()
	port := parsed.Port()
	if host == "" {
		host = "api.1min.ai"
	}
	if port == "" {
		if parsed.Scheme == "http" {
			port = "80"
		} else {
			port = "443"
		}
	}
	return net.JoinHostPort(host, port)
}
