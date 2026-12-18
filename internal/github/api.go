// Package github is the GitHub provider of versatile-actions: REST client, run source, webhooks and app auth.
package github

import (
	"context"
	"errors"
	"net/http"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

var errNotBuilt = errors.New("github: not built yet")

// Client calls the GitHub REST API with ETag caching and rate-limit handling.
type Client struct{}

// NewClient returns a client for apiURL, which defaults to https://api.github.com when empty.
func NewClient(token, apiURL string) *Client { return &Client{} }

// GetJSON decodes the JSON at path into v, reusing the cached body on 304 Not Modified.
func (c *Client) GetJSON(ctx context.Context, path string, v any) error { return errNotBuilt }

// Get performs a raw GET of path or of an absolute URL; the caller closes the body.
func (c *Client) Get(ctx context.Context, path string) (*http.Response, error) {
	return nil, errNotBuilt
}

// Send performs method on path with body encoded as JSON and decodes the reply into v when not nil.
func (c *Client) Send(ctx context.Context, method, path string, body, v any) error {
	return errNotBuilt
}

// RateRemaining returns the last seen x-ratelimit-remaining, or -1 before the first call.
func (c *Client) RateRemaining() int { return -1 }

// Token finds a token in VERSATILE_ACTIONS_TOKEN, GH_TOKEN, GITHUB_TOKEN or `gh auth token`.
func Token(ctx context.Context) (string, error) { return "", errNotBuilt }

// NewSource returns the model.Source for GitHub backed by c.
func NewSource(c *Client) model.Source { return nil }

// ParseRunURL extracts owner/name, run id and attempt from a GitHub Actions run URL; attempt is 0 when absent.
func ParseRunURL(raw string) (repo string, id int64, attempt int, err error) {
	return "", 0, 0, errNotBuilt
}

// VerifyWebhook reports whether signature (X-Hub-Signature-256) matches body under secret.
func VerifyWebhook(secret, body []byte, signature string) bool { return false }

// WebhookRun returns the run a workflow_run or workflow_job delivery refers to.
func WebhookRun(event string, body []byte) (ref model.RunRef, ok bool) { return model.RunRef{}, false }

// AppTokens mints and caches installation tokens of a GitHub App.
type AppTokens struct {
	AppID          int64
	PrivateKeyPEM  []byte
	InstallationID int64
	APIURL         string
}

// Token returns a valid installation token, refreshing it before it expires.
func (a *AppTokens) Token(ctx context.Context) (string, error) { return "", errNotBuilt }
