package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	defaultListenAddr      = ":8080"
	defaultUpstreamBaseURL = "https://api.1min.ai"
	defaultRequestTimeout  = 120 * time.Second
	defaultMaxUploadBytes  = int64(50 * 1024 * 1024)
	defaultCORSOrigin      = "*"
	defaultLogLevel        = "info"
	defaultChatModel       = "gpt-4o-mini"
	defaultImageModel      = "black-forest-labs/flux-dev"
	defaultChatBackend     = "auto"
	defaultModelCacheTTL   = 5 * time.Minute
	defaultImageAsyncTO    = 5 * time.Minute
	defaultSTTAsyncTO      = 15 * time.Minute
)

type Config struct {
	ListenAddr        string
	UpstreamBaseURL   string
	RequestTimeout    time.Duration
	MaxUploadBytes    int64
	CORSOrigin        string
	LogLevel          string
	DefaultChatModel  string
	DefaultImageModel string
	ChatBackend       string
	ModelCacheTTL     time.Duration
	ImageAsyncTimeout time.Duration
	STTAsyncTimeout   time.Duration
	AllowedModels     []string
}

func Load() (Config, error) {
	cfg := Config{
		ListenAddr:        envOrDefault("LISTEN_ADDR", defaultListenAddr),
		UpstreamBaseURL:   envOrDefault("UPSTREAM_BASE_URL", defaultUpstreamBaseURL),
		CORSOrigin:        envOrDefault("CORS_ORIGIN", defaultCORSOrigin),
		LogLevel:          envOrDefault("LOG_LEVEL", defaultLogLevel),
		DefaultChatModel:  envOrDefault("DEFAULT_CHAT_MODEL", defaultChatModel),
		DefaultImageModel: envOrDefault("DEFAULT_IMAGE_MODEL", defaultImageModel),
	}

	cfg.ChatBackend = strings.ToLower(strings.TrimSpace(envOrDefault("CHAT_BACKEND", defaultChatBackend)))
	switch cfg.ChatBackend {
	case "auto", "native", "openai":
	default:
		return Config{}, fmt.Errorf("parse CHAT_BACKEND: %q must be auto, native, or openai", cfg.ChatBackend)
	}

	timeoutRaw := envOrDefault("REQUEST_TIMEOUT", defaultRequestTimeout.String())
	timeout, err := time.ParseDuration(timeoutRaw)
	if err != nil {
		return Config{}, fmt.Errorf("parse REQUEST_TIMEOUT: %w", err)
	}
	cfg.RequestTimeout = timeout

	maxUploadRaw := envOrDefault("MAX_UPLOAD_BYTES", strconv.FormatInt(defaultMaxUploadBytes, 10))
	maxUpload, err := strconv.ParseInt(maxUploadRaw, 10, 64)
	if err != nil || maxUpload <= 0 {
		return Config{}, fmt.Errorf("parse MAX_UPLOAD_BYTES: %q", maxUploadRaw)
	}
	cfg.MaxUploadBytes = maxUpload

	cacheTTLRaw := envOrDefault("MODEL_CACHE_TTL", defaultModelCacheTTL.String())
	cacheTTL, err := time.ParseDuration(cacheTTLRaw)
	if err != nil {
		return Config{}, fmt.Errorf("parse MODEL_CACHE_TTL: %w", err)
	}
	cfg.ModelCacheTTL = cacheTTL

	imageAsyncRaw := envOrDefault("IMAGE_ASYNC_TIMEOUT", defaultImageAsyncTO.String())
	imageAsyncTimeout, err := time.ParseDuration(imageAsyncRaw)
	if err != nil {
		return Config{}, fmt.Errorf("parse IMAGE_ASYNC_TIMEOUT: %w", err)
	}
	cfg.ImageAsyncTimeout = imageAsyncTimeout

	sttAsyncRaw := envOrDefault("STT_ASYNC_TIMEOUT", defaultSTTAsyncTO.String())
	sttAsyncTimeout, err := time.ParseDuration(sttAsyncRaw)
	if err != nil {
		return Config{}, fmt.Errorf("parse STT_ASYNC_TIMEOUT: %w", err)
	}
	cfg.STTAsyncTimeout = sttAsyncTimeout

	if raw := os.Getenv("ALLOWED_MODELS"); raw != "" {
		for _, m := range strings.Split(raw, ",") {
			m = strings.TrimSpace(m)
			if m != "" {
				cfg.AllowedModels = append(cfg.AllowedModels, m)
			}
		}
	}

	return cfg, nil
}

func envOrDefault(key, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}
