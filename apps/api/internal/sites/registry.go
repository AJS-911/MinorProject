package sites

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

type Registry struct {
	repo  *Repository
	mu    sync.RWMutex
	list  []Site
	byID  map[string]Site
	byKey map[string]Site
}

func NewRegistry(repo *Repository) *Registry {
	return &Registry{repo: repo, byID: map[string]Site{}, byKey: map[string]Site{}}
}

func (r *Registry) Refresh(ctx context.Context) error {
	list, err := r.repo.List(ctx)
	if err != nil {
		return err
	}

	byID := make(map[string]Site, len(list))
	byKey := make(map[string]Site, len(list))
	for _, site := range list {
		byID[site.SiteID] = site
		byKey[site.SiteKey] = site
	}

	r.mu.Lock()
	r.list, r.byID, r.byKey = list, byID, byKey
	r.mu.Unlock()
	return nil
}

func (r *Registry) Run(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := r.Refresh(ctx); err != nil {
				slog.Warn("could not refresh sites", "error", err)
			}
		}
	}
}

func (r *Registry) Get(siteID string) (Site, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	site, ok := r.byID[siteID]
	return site, ok
}

func (r *Registry) ByKey(siteKey string) (Site, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	site, ok := r.byKey[siteKey]
	return site, ok
}

func (r *Registry) List() []Site {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]Site(nil), r.list...)
}

func (r *Registry) AllowsOrigin(origin string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, site := range r.list {
		if site.AllowsOrigin(origin) {
			return true
		}
	}
	return false
}
