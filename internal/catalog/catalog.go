package catalog

import (
	"context"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/lcmaerz/1min-proxy/internal/onemin"
)

var defaultFeatures = []string{
	"UNIFY_CHAT_WITH_AI",
	"IMAGE_GENERATOR",
	"TEXT_TO_SPEECH",
	"SPEECH_TO_TEXT",
}

type ModelInfo struct {
	ID       string
	Name     string
	Provider string
	Features []string
	OwnedBy  string
}

type ModelCatalog struct {
	client        *onemin.Client
	features      []string
	ttl           time.Duration
	allowedModels map[string]struct{}

	mu      sync.RWMutex
	models  []ModelInfo
	index   map[string]struct{}
	updated time.Time
}

func New(client *onemin.Client, ttl time.Duration, allowedModels []string) *ModelCatalog {
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	allowed := make(map[string]struct{}, len(allowedModels))
	for _, m := range allowedModels {
		if m != "" {
			allowed[m] = struct{}{}
		}
	}
	return &ModelCatalog{
		client:        client,
		features:      defaultFeatures,
		ttl:           ttl,
		index:         make(map[string]struct{}),
		allowedModels: allowed,
	}
}

func (mc *ModelCatalog) List(ctx context.Context) []ModelInfo {
	mc.mu.RLock()
	if len(mc.models) > 0 && time.Since(mc.updated) < mc.ttl {
		result := mc.models
		mc.mu.RUnlock()
		return result
	}
	mc.mu.RUnlock()

	mc.mu.Lock()
	defer mc.mu.Unlock()

	if len(mc.models) > 0 && time.Since(mc.updated) < mc.ttl {
		return mc.models
	}

	models, index := mc.fetchAll(ctx)
	if len(models) > 0 {
		mc.models = models
		mc.index = index
		mc.updated = time.Now()
	}
	return mc.models
}

func (mc *ModelCatalog) Exists(ctx context.Context, modelID string) bool {
	_ = mc.List(ctx)
	mc.mu.RLock()
	defer mc.mu.RUnlock()
	_, ok := mc.index[modelID]
	return ok
}

func (mc *ModelCatalog) fetchAll(ctx context.Context) ([]ModelInfo, map[string]struct{}) {
	seen := make(map[string]struct{})
	var all []ModelInfo

	for _, feature := range mc.features {
		resp, err := mc.client.ListModels(ctx, feature)
		if err != nil {
			log.Printf("catalog: failed to list models for %s: %v", feature, err)
			continue
		}
		for i := range resp.Models {
			entry := &resp.Models[i]
			if entry.ModelID == "" {
				continue
			}
			// Upstream lists disabled models alongside active ones; only
			// advertise models the feature API will actually accept.
			if entry.Status != "" && !strings.EqualFold(entry.Status, "ACTIVE") {
				continue
			}
			if _, dup := seen[entry.ModelID]; dup {
				continue
			}
			if len(mc.allowedModels) > 0 {
				if _, ok := mc.allowedModels[entry.ModelID]; !ok {
					continue
				}
			}
			seen[entry.ModelID] = struct{}{}
			ownedBy := entry.Provider
			if ownedBy == "" {
				ownedBy = "1min.ai"
			}
			all = append(all, ModelInfo{
				ID:       entry.ModelID,
				Name:     entry.Name,
				Provider: entry.Provider,
				Features: entry.Features,
				OwnedBy:  ownedBy,
			})
		}
	}
	return all, seen
}
