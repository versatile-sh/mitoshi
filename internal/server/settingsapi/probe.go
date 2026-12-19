package settingsapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
)

const maxProbeBody = 1 << 16

// GitHubProbe builds a token probe from the GitHub rate limit endpoint.
func GitHubProbe(c *github.Client) func(ctx context.Context) (TokenProbe, error) {
	return func(ctx context.Context) (TokenProbe, error) {
		resp, err := c.Get(ctx, "/rate_limit")
		if err != nil {
			return TokenProbe{}, err
		}
		defer func() { _ = resp.Body.Close() }()
		var doc struct {
			Resources struct {
				Core struct {
					Limit     int   `json:"limit"`
					Remaining int   `json:"remaining"`
					Reset     int64 `json:"reset"`
				} `json:"core"`
			} `json:"resources"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, maxProbeBody)).Decode(&doc); err != nil {
			return TokenProbe{}, errors.New("unreadable rate limit")
		}
		p := TokenProbe{Limit: doc.Resources.Core.Limit, Remaining: doc.Resources.Core.Remaining}
		if doc.Resources.Core.Reset > 0 {
			p.Reset = time.Unix(doc.Resources.Core.Reset, 0)
		}
		if vals, ok := resp.Header["X-Oauth-Scopes"]; ok {
			p.ScopesKnown = true
			for _, v := range vals {
				for _, sc := range strings.Split(v, ",") {
					if sc = strings.TrimSpace(sc); sc != "" {
						p.Scopes = append(p.Scopes, sc)
					}
				}
			}
		}
		return p, nil
	}
}

// ProbeFromStatus builds a token probe from a GitHub connection status.
func ProbeFromStatus(status func(context.Context) github.Status) func(context.Context) (TokenProbe, error) {
	return func(ctx context.Context) (TokenProbe, error) {
		st := status(ctx)
		if !st.Connected {
			return TokenProbe{}, errors.New(st.Problem)
		}
		p := TokenProbe{Scopes: st.Scopes, ScopesKnown: st.Scopes != nil}
		if st.Rate != nil {
			p.Limit, p.Remaining, p.Reset = st.Rate.Limit, st.Rate.Remaining, st.Rate.Reset
		}
		return p, nil
	}
}
