package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/maerzlc/1min-proxy/internal/assets"
	"github.com/maerzlc/1min-proxy/internal/catalog"
	"github.com/maerzlc/1min-proxy/internal/config"
	"github.com/maerzlc/1min-proxy/internal/handlers"
	proxyhttp "github.com/maerzlc/1min-proxy/internal/http"
	"github.com/maerzlc/1min-proxy/internal/onemin"
	"github.com/maerzlc/1min-proxy/internal/safenet"
)

var version = "dev"

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	upstreamClient := &http.Client{
		Timeout: cfg.RequestTimeout,
	}
	safeFetchClient := &http.Client{
		Timeout:   cfg.RequestTimeout,
		Transport: safenet.NewSafeTransport(nil),
	}
	oneMinClient := onemin.NewClient(cfg.UpstreamBaseURL, upstreamClient)
	assetUploader := &assets.Uploader{
		Client:         oneMinClient,
		FetchHTTP:      safeFetchClient,
		MaxUploadBytes: cfg.MaxUploadBytes,
	}

	modelCatalog := catalog.New(oneMinClient, cfg.ModelCacheTTL, cfg.AllowedModels)

	deps := handlers.Dependencies{
		Config:       cfg,
		OneMin:       oneMinClient,
		AssetUpload:  assetUploader,
		HTTPClient:   safeFetchClient,
		ModelCatalog: modelCatalog,
	}

	server := &http.Server{
		Addr:    cfg.ListenAddr,
		Handler: proxyhttp.NewRouter(deps),
	}

	go func() {
		log.Printf("1min-proxy version=%s listening on %s", version, cfg.ListenAddr)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	shutdownSig := make(chan os.Signal, 1)
	signal.Notify(shutdownSig, syscall.SIGINT, syscall.SIGTERM)
	<-shutdownSig

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = server.Shutdown(ctx)
}
