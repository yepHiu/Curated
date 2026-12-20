package app

import (
	"context"
	"sync"
)

const organizationConcurrency = 2

// Each window holds disjoint pending inputs. Join the inference calls before
// the coordinator applies their results and reads the next durable window.
func runOrganizationWindow(ctx context.Context, count int, work func(context.Context, int)) {
	var group sync.WaitGroup
	for i := 1; i < count; i++ {
		group.Go(func() { work(ctx, i) })
	}
	if count > 0 {
		work(ctx, 0)
	}
	group.Wait()
}

// An early reply can wait for a sibling or for write quota. Recheck the
// configuration used to admit the window before applying another result.
func (a *App) organizationSettingsUnchanged() func() bool {
	provider, policy := a.currentAIProviderConfig(), a.AIGovernanceSettings()
	return func() bool { return provider == a.currentAIProviderConfig() && policy == a.AIGovernanceSettings() }
}
