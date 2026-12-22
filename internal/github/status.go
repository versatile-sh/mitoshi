package github

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const statusBody = 64 << 10

// Status is what a credential can do against GitHub; it never carries the credential.
type Status struct {
	Source    string      `json:"source"`
	Connected bool        `json:"connected"`
	Scopes    []string    `json:"scopes"`
	Rate      *RateStatus `json:"rate"`
	Problem   string      `json:"problem,omitempty"`
}

// RateStatus is the core REST rate limit of the credential.
type RateStatus struct {
	Limit     int       `json:"limit"`
	Remaining int       `json:"remaining"`
	Reset     time.Time `json:"reset"`
}

// Status probes GET /rate_limit, which GitHub does not count, and reports the scopes and rate limit seen.
func (c *Client) Status(ctx context.Context, source string) Status {
	st := Status{Source: source}
	resp, err := c.Get(ctx, "/rate_limit")
	if err != nil {
		st.Problem = ProblemOf(err)
		return st
	}
	defer func() { _ = resp.Body.Close() }()
	st.Connected = true
	if v := resp.Header.Values("X-OAuth-Scopes"); len(v) > 0 {
		st.Scopes = splitScopes(strings.Join(v, ","))
	}
	var body struct {
		Resources struct {
			Core struct {
				Limit     int   `json:"limit"`
				Remaining int   `json:"remaining"`
				Reset     int64 `json:"reset"`
			} `json:"core"`
		} `json:"resources"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, statusBody)).Decode(&body); err == nil && body.Resources.Core.Limit > 0 {
		core := body.Resources.Core
		st.Rate = &RateStatus{Limit: core.Limit, Remaining: core.Remaining, Reset: time.Unix(core.Reset, 0).UTC()}
	}
	return st
}

// StatusFunc returns a probe that keeps its last answer for ttl, so repeated asks cost one GitHub call.
func (c *Client) StatusFunc(source string, ttl time.Duration) func(context.Context) Status {
	var (
		mu   sync.Mutex
		at   time.Time
		last Status
	)
	return func(ctx context.Context) Status {
		mu.Lock()
		defer mu.Unlock()
		if !at.IsZero() && c.now().Sub(at) < ttl {
			return last
		}
		last = c.Status(ctx, source)
		at = c.now()
		return last
	}
}

func splitScopes(raw string) []string {
	out := []string{}
	for _, s := range strings.Split(raw, ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// ProblemNotFound is what ProblemOf calls a repository GitHub does not show to the token.
const ProblemNotFound = "http_404"

// ProblemOf names a failed GitHub request: rate_limited, bad_credentials, http_<status> or unreachable.
func ProblemOf(err error) string {
	var rl *RateLimitError
	var api *APIError
	switch {
	case errors.As(err, &rl):
		return "rate_limited"
	case errors.As(err, &api) && api.Status == http.StatusUnauthorized:
		return "bad_credentials"
	case errors.As(err, &api):
		return "http_" + strconv.Itoa(api.Status)
	default:
		return "unreachable"
	}
}
