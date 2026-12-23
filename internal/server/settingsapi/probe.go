package settingsapi

import (
	"context"
	"errors"

	"github.com/versatile-sh/mitoshi/internal/github"
)

// GitHubProbe builds a token probe that asks GitHub.
func GitHubProbe(c *github.Client) func(ctx context.Context) (TokenProbe, error) {
	return ProbeFromStatus(func(ctx context.Context) github.Status { return c.Status(ctx, "") })
}

// ProbeFromStatus builds a token probe from a GitHub connection status.
func ProbeFromStatus(status func(context.Context) github.Status) func(context.Context) (TokenProbe, error) {
	return func(ctx context.Context) (TokenProbe, error) {
		st := status(ctx)
		if !st.Connected {
			return TokenProbe{}, errors.New(st.Problem)
		}
		p := TokenProbe{Scopes: st.Scopes, ScopesKnown: st.Scopes != nil, NoLimit: st.NoLimit}
		if st.Rate != nil {
			p.Limit, p.Remaining, p.Reset = st.Rate.Limit, st.Rate.Remaining, st.Rate.Reset
		}
		return p, nil
	}
}
