package app

import (
	"context"
	"sync"

	"curated-backend/internal/opencode"
)

type organizationEngineKey struct{}

// Carry one exclusive session handle across related model calls and corrections.
func (a *App) withOrganizationEngine(ctx context.Context) (context.Context, *opencode.Session, func()) {
	if engine, ok := ctx.Value(organizationEngineKey{}).(*opencode.Session); ok {
		return ctx, engine, func() {}
	}
	engine := a.agentRT.engines.New()
	return context.WithValue(ctx, organizationEngineKey{}, engine), engine, engine.Discard
}

const organizationConcurrency = 2

type organizationLanes [organizationConcurrency]context.Context

func (a *App) organizationLanes(ctx context.Context) (organizationLanes, func()) {
	primary, _, release := a.withOrganizationEngine(ctx)
	second := a.agentRT.engines.New()
	return organizationLanes{primary, context.WithValue(ctx, organizationEngineKey{}, second)}, func() {
		second.Discard()
		release()
	}
}

// Each window holds disjoint pending inputs. Join the inference calls before
// the coordinator applies their results and reads the next durable window.
func (l organizationLanes) run(count int, work func(context.Context, int)) {
	var group sync.WaitGroup
	for i := 1; i < count; i++ {
		group.Go(func() { work(l[i], i) })
	}
	if count > 0 {
		work(l[0], 0)
	}
	group.Wait()
}

// An early reply can wait for a sibling or for write quota. Recheck the
// configuration used to admit the window before applying another result.
func (a *App) organizationSettingsUnchanged() func() bool {
	provider, policy := a.currentAIProviderConfig(), a.AIGovernanceSettings()
	return func() bool { return provider == a.currentAIProviderConfig() && policy == a.AIGovernanceSettings() }
}
