package app

import (
	"context"

	"curated-backend/internal/opencode"
)

type organizationEngineKey struct{}

// The organization worker processes items serially. Keep one process for that
// job, including its bounded retries; direct actions own a short-lived process.
func (a *App) withOrganizationEngine(ctx context.Context) (context.Context, *opencode.Session, func()) {
	if engine, ok := ctx.Value(organizationEngineKey{}).(*opencode.Session); ok {
		return ctx, engine, func() {}
	}
	engine := a.agentRT.engines.New()
	return context.WithValue(ctx, organizationEngineKey{}, engine), engine, engine.Discard
}
