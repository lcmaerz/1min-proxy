package handlers

import (
	"net/http"

	"github.com/maerzlc/1min-proxy/internal/assets"
	"github.com/maerzlc/1min-proxy/internal/catalog"
	"github.com/maerzlc/1min-proxy/internal/config"
	"github.com/maerzlc/1min-proxy/internal/onemin"
)

type Dependencies struct {
	Config       config.Config
	OneMin       *onemin.Client
	AssetUpload  *assets.Uploader
	HTTPClient   *http.Client
	ModelCatalog *catalog.ModelCatalog
}
