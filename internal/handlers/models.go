package handlers

import (
	"encoding/json"
	"net/http"
	"time"

	apierrors "github.com/maerzlc/1min-proxy/internal/errors"
	"github.com/maerzlc/1min-proxy/internal/openai"
)

func ModelsHandler(deps Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		models := deps.ModelCatalog.List(r.Context())

		data := make([]openai.Model, 0, len(models))
		now := time.Now().Unix()
		for _, m := range models {
			data = append(data, openai.Model{
				ID:      m.ID,
				Object:  "model",
				Created: now,
				OwnedBy: m.OwnedBy,
			})
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(openai.ModelsResponse{
			Object: "list",
			Data:   data,
		})
	}
}

func ModelRetrieveHandler(deps Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		modelID := r.PathValue("model")
		if modelID == "" {
			apierrors.WriteBadRequest(w, "model id is required")
			return
		}

		models := deps.ModelCatalog.List(r.Context())
		for _, m := range models {
			if m.ID == modelID {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(openai.Model{
					ID:      m.ID,
					Object:  "model",
					Created: time.Now().Unix(),
					OwnedBy: m.OwnedBy,
				})
				return
			}
		}

		apierrors.WriteModelNotFound(w, modelID, "")
	}
}
