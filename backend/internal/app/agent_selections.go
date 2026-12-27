package app

import (
	"context"
	"curated-backend/internal/agent/core"
	"curated-backend/internal/contracts"
	"slices"
	"time"
)

func (a *App) SelectionCapabilities(ctx context.Context) (contracts.SelectionCapabilities, error) {
	scope, err := a.store.SelectionScope(ctx)
	if err != nil {
		return contracts.SelectionCapabilities{}, err
	}
	cfg := a.MCPConfig()
	c := contracts.SelectionCapabilities{Scope: scope, Enabled: cfg.Enabled, Kinds: []string{}}
	if cfg.Enabled {
		c.Kinds = []string{"movie", "actor"}
		if cfg.IsPackEnabled(core.PackMediaVisual) {
			c.Kinds = append(c.Kinds, "frame")
		}
		if cfg.IsPackEnabled(core.PackBooksLibrary) {
			if a.ComicLibraryEnabled() {
				c.Kinds = append(c.Kinds, "comic")
			}
			if a.PhotoLibraryEnabled() {
				c.Kinds = append(c.Kinds, "photo")
			}
		}
		if cfg.IsPackEnabled(core.PackDiscoveryWishlist) {
			c.Kinds = append(c.Kinds, "wishlist")
		}
	}
	return c, nil
}
func (a *App) CreateSelection(ctx context.Context, req contracts.SelectionRequest) (contracts.SelectionHeader, error) {
	c, err := a.SelectionCapabilities(ctx)
	if err != nil {
		return contracts.SelectionHeader{}, err
	}
	if !slices.Contains(c.Kinds, req.Kind) {
		return contracts.SelectionHeader{}, contracts.ErrSelectionDisabled
	}
	return a.store.CreateSelection(ctx, req, time.Now())
}
func (a *App) ResolveSelection(ctx context.Context, code string, offset, limit int) (contracts.SelectionPage, error) {
	c, err := a.SelectionCapabilities(ctx)
	if err != nil {
		return contracts.SelectionPage{}, err
	}
	if !c.Enabled {
		return contracts.SelectionPage{}, contracts.ErrSelectionDisabled
	}
	return a.store.ResolveSelection(ctx, code, offset, limit, time.Now(), func(kind string) bool { return slices.Contains(c.Kinds, kind) })
}
func (a *App) RevokeSelection(ctx context.Context, code, key string) error {
	return a.store.RevokeSelection(ctx, code, key)
}

func (a *App) GetActorProfileByID(ctx context.Context, id string) (contracts.ActorProfileDTO, error) {
	return a.store.GetActorProfileByID(ctx, id)
}
