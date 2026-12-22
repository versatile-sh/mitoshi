package srvconfig

import (
	"fmt"

	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

// OpenedProblems lists what keeps a binding with without_github from opening its repositories on this server, in the order of the bindings.
func (c Config) OpenedProblems(bindings []rbac.Binding) []error {
	var out []error
	served := httpx.NewAllowlist(c.Repos)
	for i, b := range bindings {
		if !b.WithoutGitHub || len(b.Repos) == 0 {
			continue
		}
		if c.GitHub.AppID == 0 {
			out = append(out, fmt.Errorf("binding %d: without_github reads the repositories with the GitHub App; set github.app_id", i+1))
			continue
		}
		for _, r := range b.Repos {
			if !served.Allows(r) {
				out = append(out, fmt.Errorf("binding %d: %s is not in repos, so this server never serves it", i+1, r))
			}
		}
	}
	return out
}

func (c Config) validateOpened() error {
	if bad := c.OpenedProblems(c.Auth.Bindings); len(bad) > 0 {
		return fmt.Errorf("config: auth.bindings: %w", bad[0])
	}
	return nil
}
