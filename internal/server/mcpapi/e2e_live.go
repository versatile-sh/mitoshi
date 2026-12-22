package mcpapi

import (
	"context"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

// E2ELive returns the live state of the jobs of one run attempt, and nothing to a caller who may not read samples.
func (b *mcpBackend) E2ELive(_ context.Context, ref model.RunRef) []model.JobTests {
	hub, ok := b.s.deps.Hub.(core.TestHub)
	if !ok || !b.readable(ref.Repo, rbac.ActionReadSamples) {
		return nil
	}
	return hub.RunTests(ref)
}
