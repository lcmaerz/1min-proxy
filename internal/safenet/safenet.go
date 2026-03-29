package safenet

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var ErrURLNotAllowed = errors.New("URL not allowed")

func ValidateURL(rawURL string) error {
	parsed, err := parseHTTPURL(rawURL)
	if err != nil {
		return err
	}

	host := strings.ToLower(parsed.Hostname())
	if host == "" || host == "localhost" {
		return ErrURLNotAllowed
	}

	if ip := net.ParseIP(host); ip != nil {
		if err := validateIP(ip); err != nil {
			return err
		}
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return validateHost(ctx, host)
}

func ValidateURLWithAllowedHosts(rawURL string, allowedHosts []string) error {
	parsed, err := parseHTTPURL(rawURL)
	if err != nil {
		return err
	}
	host := strings.ToLower(parsed.Hostname())
	if host == "" || host == "localhost" {
		return ErrURLNotAllowed
	}
	if !hostAllowed(host, allowedHosts) {
		return ErrURLNotAllowed
	}

	if ip := net.ParseIP(host); ip != nil {
		return validateIP(ip)
	}
	return nil
}

func hostAllowed(host string, allowedHosts []string) bool {
	for _, allowedHost := range allowedHosts {
		allowedHost = strings.ToLower(strings.TrimSpace(allowedHost))
		if allowedHost == "" {
			continue
		}
		if host == allowedHost || strings.HasSuffix(host, "."+allowedHost) {
			return true
		}
	}
	return false
}

func NewSafeTransport(base *http.Transport) *http.Transport {
	var clone *http.Transport
	if base != nil {
		clone = base.Clone()
	} else {
		clone = http.DefaultTransport.(*http.Transport).Clone()
	}

	dialContext := clone.DialContext
	if dialContext == nil {
		dialer := &net.Dialer{
			Timeout:   30 * time.Second,
			KeepAlive: 30 * time.Second,
		}
		dialContext = dialer.DialContext
	}

	clone.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, _, err := net.SplitHostPort(addr)
		if err != nil {
			host = addr
		}
		host = strings.Trim(host, "[]")

		if ip := net.ParseIP(host); ip != nil {
			if err := validateIP(ip); err != nil {
				return nil, err
			}
		} else if host != "" {
			if err := validateHost(ctx, host); err != nil {
				return nil, err
			}
		}
		return dialContext(ctx, network, addr)
	}
	return clone
}

func parseHTTPURL(rawURL string) (*url.URL, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return nil, ErrURLNotAllowed
	}

	parsed, err := url.Parse(rawURL)
	if err != nil {
		return nil, ErrURLNotAllowed
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, ErrURLNotAllowed
	}
	if parsed.Hostname() == "" {
		return nil, ErrURLNotAllowed
	}
	return parsed, nil
}

func validateHost(ctx context.Context, host string) error {
	resolved, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil || len(resolved) == 0 {
		return ErrURLNotAllowed
	}
	for _, addr := range resolved {
		if err := validateIP(addr.IP); err != nil {
			return err
		}
	}
	return nil
}

func validateIP(ip net.IP) error {
	if ip == nil {
		return ErrURLNotAllowed
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
		return ErrURLNotAllowed
	}
	metadataIP := net.ParseIP("169.254.169.254")
	if metadataIP != nil && ip.Equal(metadataIP) {
		return ErrURLNotAllowed
	}
	return nil
}
