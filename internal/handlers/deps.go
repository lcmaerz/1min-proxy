package handlers

import (
	"net/http"

	"github.com/lcmaerz/1min-proxy/internal/assets"
	"github.com/lcmaerz/1min-proxy/internal/catalog"
	"github.com/lcmaerz/1min-proxy/internal/config"
	"github.com/lcmaerz/1min-proxy/internal/onemin"
)

type Dependencies struct {
	Config       config.Config
	OneMin       *onemin.Client
	AssetUpload  *assets.Uploader
	HTTPClient   *http.Client
	ModelCatalog *catalog.ModelCatalog
}
