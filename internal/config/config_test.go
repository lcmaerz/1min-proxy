package config

import (
	"testing"
	"time"
)

func TestLoad_Defaults(t *testing.T) {
	t.Setenv("LISTEN_ADDR", "")
	t.Setenv("UPSTREAM_BASE_URL", "")
	t.Setenv("REQUEST_TIMEOUT", "")
	t.Setenv("MAX_UPLOAD_BYTES", "")
	t.Setenv("CORS_ORIGIN", "")
	t.Setenv("LOG_LEVEL", "")
	t.Setenv("DEFAULT_CHAT_MODEL", "")
	t.Setenv("DEFAULT_IMAGE_MODEL", "")
	t.Setenv("CHAT_BACKEND", "")
	t.Setenv("MODEL_CACHE_TTL", "")
	t.Setenv("IMAGE_ASYNC_TIMEOUT", "")
	t.Setenv("STT_ASYNC_TIMEOUT", "")
	t.Setenv("ALLOWED_MODELS", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}

	if cfg.ListenAddr != ":8080" {
		t.Errorf("ListenAddr: want %q got %q", ":8080", cfg.ListenAddr)
	}
	if cfg.UpstreamBaseURL != "https://api.1min.ai" {
		t.Errorf("UpstreamBaseURL: want %q got %q", "https://api.1min.ai", cfg.UpstreamBaseURL)
	}
	if cfg.RequestTimeout != 120*time.Second {
		t.Errorf("RequestTimeout: want %v got %v", 120*time.Second, cfg.RequestTimeout)
	}
	if cfg.MaxUploadBytes != 50*1024*1024 {
		t.Errorf("MaxUploadBytes: want %d got %d", 50*1024*1024, cfg.MaxUploadBytes)
	}
	if cfg.CORSOrigin != "*" {
		t.Errorf("CORSOrigin: want %q got %q", "*", cfg.CORSOrigin)
	}
	if cfg.LogLevel != "info" {
		t.Errorf("LogLevel: want %q got %q", "info", cfg.LogLevel)
	}
	if cfg.DefaultChatModel != "gpt-4o-mini" {
		t.Errorf("DefaultChatModel: want %q got %q", "gpt-4o-mini", cfg.DefaultChatModel)
	}
	if cfg.DefaultImageModel != "black-forest-labs/flux-dev" {
		t.Errorf("DefaultImageModel: want %q got %q", "black-forest-labs/flux-dev", cfg.DefaultImageModel)
	}
	if cfg.ChatBackend != "auto" {
		t.Errorf("ChatBackend: want %q got %q", "auto", cfg.ChatBackend)
	}
	if cfg.ModelCacheTTL != 5*time.Minute {
		t.Errorf("ModelCacheTTL: want %v got %v", 5*time.Minute, cfg.ModelCacheTTL)
	}
	if cfg.ImageAsyncTimeout != 5*time.Minute {
		t.Errorf("ImageAsyncTimeout: want %v got %v", 5*time.Minute, cfg.ImageAsyncTimeout)
	}
	if cfg.STTAsyncTimeout != 15*time.Minute {
		t.Errorf("STTAsyncTimeout: want %v got %v", 15*time.Minute, cfg.STTAsyncTimeout)
	}
	if cfg.AllowedModels != nil {
		t.Errorf("AllowedModels: want nil got %v", cfg.AllowedModels)
	}
}

func TestLoad_PlainStringFields(t *testing.T) {
	tests := []struct {
		name   string
		envVar string
		value  string
		field  func(Config) string
		want   string
	}{
		{"LISTEN_ADDR", "LISTEN_ADDR", ":9999", func(c Config) string { return c.ListenAddr }, ":9999"},
		{"UPSTREAM_BASE_URL", "UPSTREAM_BASE_URL", "https://example.com", func(c Config) string { return c.UpstreamBaseURL }, "https://example.com"},
		{"CORS_ORIGIN", "CORS_ORIGIN", "https://app.example.com", func(c Config) string { return c.CORSOrigin }, "https://app.example.com"},
		{"LOG_LEVEL", "LOG_LEVEL", "debug", func(c Config) string { return c.LogLevel }, "debug"},
		{"DEFAULT_CHAT_MODEL", "DEFAULT_CHAT_MODEL", "gpt-4o", func(c Config) string { return c.DefaultChatModel }, "gpt-4o"},
		{"DEFAULT_IMAGE_MODEL", "DEFAULT_IMAGE_MODEL", "dall-e-3", func(c Config) string { return c.DefaultImageModel }, "dall-e-3"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			for _, key := range []string{"LISTEN_ADDR", "UPSTREAM_BASE_URL", "REQUEST_TIMEOUT", "MAX_UPLOAD_BYTES", "CORS_ORIGIN", "LOG_LEVEL", "DEFAULT_CHAT_MODEL", "DEFAULT_IMAGE_MODEL", "CHAT_BACKEND", "MODEL_CACHE_TTL", "IMAGE_ASYNC_TIMEOUT", "STT_ASYNC_TIMEOUT", "ALLOWED_MODELS"} {
				t.Setenv(key, "")
			}
			t.Setenv(tc.envVar, tc.value)

			cfg, err := Load()
			if err != nil {
				t.Fatalf("Load() returned error: %v", err)
			}
			if got := tc.field(cfg); got != tc.want {
				t.Errorf("%s: want %q got %q", tc.envVar, tc.want, got)
			}
		})
	}
}

func TestLoad_ImageAsyncTimeout(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		t.Setenv("IMAGE_ASYNC_TIMEOUT", "90s")
		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() returned error: %v", err)
		}
		if cfg.ImageAsyncTimeout != 90*time.Second {
			t.Errorf("ImageAsyncTimeout: want %v got %v", 90*time.Second, cfg.ImageAsyncTimeout)
		}
	})

	t.Run("invalid", func(t *testing.T) {
		t.Setenv("IMAGE_ASYNC_TIMEOUT", "not-a-duration")
		if _, err := Load(); err == nil {
			t.Fatal("Load() expected error for invalid IMAGE_ASYNC_TIMEOUT")
		}
	})
}

func TestLoad_ChatBackend(t *testing.T) {
	t.Setenv("CHAT_BACKEND", "OPENAI")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}
	if cfg.ChatBackend != "openai" {
		t.Errorf("ChatBackend: want %q got %q", "openai", cfg.ChatBackend)
	}

	t.Setenv("CHAT_BACKEND", "bogus")
	if _, err := Load(); err == nil {
		t.Fatal("Load() expected error for invalid CHAT_BACKEND")
	}
}

func TestLoad_STTAsyncTimeout(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		t.Setenv("STT_ASYNC_TIMEOUT", "20m")
		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() returned error: %v", err)
		}
		if cfg.STTAsyncTimeout != 20*time.Minute {
			t.Errorf("STTAsyncTimeout: want %v got %v", 20*time.Minute, cfg.STTAsyncTimeout)
		}
	})

	t.Run("invalid", func(t *testing.T) {
		t.Setenv("STT_ASYNC_TIMEOUT", "not-a-duration")
		if _, err := Load(); err == nil {
			t.Fatal("Load() expected error for invalid STT_ASYNC_TIMEOUT")
		}
	})
}

func TestLoad_RequestTimeout(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		t.Setenv("REQUEST_TIMEOUT", "30s")
		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() returned error: %v", err)
		}
		if cfg.RequestTimeout != 30*time.Second {
			t.Errorf("RequestTimeout: want %v got %v", 30*time.Second, cfg.RequestTimeout)
		}
	})

	t.Run("invalid", func(t *testing.T) {
		t.Setenv("REQUEST_TIMEOUT", "not-a-duration")
		_, err := Load()
		if err == nil {
			t.Fatal("Load() expected error for invalid REQUEST_TIMEOUT")
		}
	})

	t.Run("zero", func(t *testing.T) {
		t.Setenv("REQUEST_TIMEOUT", "0s")
		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() returned error: %v", err)
		}
		if cfg.RequestTimeout != 0 {
			t.Errorf("RequestTimeout: want %v got %v", 0, cfg.RequestTimeout)
		}
	})
}

func TestLoad_MaxUploadBytes(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		t.Setenv("MAX_UPLOAD_BYTES", "1048576")
		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() returned error: %v", err)
		}
		if cfg.MaxUploadBytes != 1048576 {
			t.Errorf("MaxUploadBytes: want %d got %d", 1048576, cfg.MaxUploadBytes)
		}
	})

	t.Run("invalid", func(t *testing.T) {
		t.Setenv("MAX_UPLOAD_BYTES", "abc")
		_, err := Load()
		if err == nil {
			t.Fatal("Load() expected error for invalid MAX_UPLOAD_BYTES")
		}
	})

	t.Run("zero", func(t *testing.T) {
		t.Setenv("MAX_UPLOAD_BYTES", "0")
		_, err := Load()
		if err == nil {
			t.Fatal("Load() expected error for MAX_UPLOAD_BYTES=0")
		}
	})

	t.Run("negative", func(t *testing.T) {
		t.Setenv("MAX_UPLOAD_BYTES", "-1")
		_, err := Load()
		if err == nil {
			t.Fatal("Load() expected error for negative MAX_UPLOAD_BYTES")
		}
	})
}

func TestLoad_ModelCacheTTL(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		t.Setenv("MODEL_CACHE_TTL", "1m")
		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() returned error: %v", err)
		}
		if cfg.ModelCacheTTL != time.Minute {
			t.Errorf("ModelCacheTTL: want %v got %v", time.Minute, cfg.ModelCacheTTL)
		}
	})

	t.Run("invalid", func(t *testing.T) {
		t.Setenv("MODEL_CACHE_TTL", "abc")
		_, err := Load()
		if err == nil {
			t.Fatal("Load() expected error for invalid MODEL_CACHE_TTL")
		}
	})
}

func TestLoad_AllowedModels(t *testing.T) {
	t.Run("empty", func(t *testing.T) {
		t.Setenv("ALLOWED_MODELS", "")
		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() returned error: %v", err)
		}
		if cfg.AllowedModels != nil {
			t.Errorf("AllowedModels: want nil got %v", cfg.AllowedModels)
		}
	})

	t.Run("single", func(t *testing.T) {
		t.Setenv("ALLOWED_MODELS", "gpt-4o")
		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() returned error: %v", err)
		}
		if len(cfg.AllowedModels) != 1 || cfg.AllowedModels[0] != "gpt-4o" {
			t.Errorf("AllowedModels: want [gpt-4o] got %v", cfg.AllowedModels)
		}
	})

	t.Run("multiple", func(t *testing.T) {
		t.Setenv("ALLOWED_MODELS", "gpt-4o,claude-3,o3-mini")
		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() returned error: %v", err)
		}
		want := []string{"gpt-4o", "claude-3", "o3-mini"}
		if len(cfg.AllowedModels) != len(want) {
			t.Fatalf("AllowedModels len: want %d got %d", len(want), len(cfg.AllowedModels))
		}
		for i := range want {
			if cfg.AllowedModels[i] != want[i] {
				t.Errorf("AllowedModels[%d]: want %q got %q", i, want[i], cfg.AllowedModels[i])
			}
		}
	})

	t.Run("trim and drop empty", func(t *testing.T) {
		t.Setenv("ALLOWED_MODELS", " gpt-4o ,, claude-3 ")
		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() returned error: %v", err)
		}
		want := []string{"gpt-4o", "claude-3"}
		if len(cfg.AllowedModels) != len(want) {
			t.Fatalf("AllowedModels len: want %d got %d", len(want), len(cfg.AllowedModels))
		}
		for i := range want {
			if cfg.AllowedModels[i] != want[i] {
				t.Errorf("AllowedModels[%d]: want %q got %q", i, want[i], cfg.AllowedModels[i])
			}
		}
	})
}
