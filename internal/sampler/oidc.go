package sampler

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// IngestTokenEnv names the variable that replaces the OIDC token in local mode.
const IngestTokenEnv = "MITOSHI_INGEST_TOKEN"

// AudienceEnv names the variable that overrides the OIDC audience of the sampler token.
const AudienceEnv = "MITOSHI_AUDIENCE"

// Audience is the default OIDC audience, equal to the server default of oidc.audience.
const Audience = "mitoshi"

const refreshBefore = 60 * time.Second

// TokenSource returns a bearer token for the ingest endpoint.
type TokenSource interface {
	Token(ctx context.Context) (string, error)
}

type staticToken string

func (t staticToken) Token(context.Context) (string, error) { return string(t), nil }

type oidcToken struct {
	requestURL   string
	requestToken string
	audience     string
	client       *http.Client
	now          func() time.Time
	mu           sync.Mutex
	token        string
	exp          time.Time
}

// NewTokenSource returns the token from IngestTokenEnv when set, else an OIDC source for the Actions runtime variables; an empty audience means Audience.
func NewTokenSource(getenv func(string) string, client *http.Client, now func() time.Time, audience string) (TokenSource, error) {
	if t := getenv(IngestTokenEnv); t != "" {
		return staticToken(t), nil
	}
	u, rt := getenv("ACTIONS_ID_TOKEN_REQUEST_URL"), getenv("ACTIONS_ID_TOKEN_REQUEST_TOKEN")
	if u == "" || rt == "" {
		return nil, errors.New("no OIDC token available: grant id-token: write or set " + IngestTokenEnv)
	}
	if audience == "" {
		audience = Audience
	}
	return &oidcToken{requestURL: u, requestToken: rt, audience: audience, client: client, now: now}, nil
}

func (o *oidcToken) Token(ctx context.Context) (string, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.token != "" && o.now().Add(refreshBefore).Before(o.exp) {
		return o.token, nil
	}
	sep := "?"
	if strings.Contains(o.requestURL, "?") {
		sep = "&"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, o.requestURL+sep+"audience="+url.QueryEscape(o.audience), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+o.requestToken)
	req.Header.Set("Accept", "application/json")
	resp, err := o.client.Do(req)
	if err != nil {
		return "", errors.New("oidc token request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("oidc token request: status %d", resp.StatusCode)
	}
	var out struct {
		Value string `json:"value"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&out); err != nil || out.Value == "" {
		return "", errors.New("oidc token response unreadable")
	}
	o.token = out.Value
	o.exp = tokenExpiry(out.Value, o.now())
	return o.token, nil
}

func tokenExpiry(jwt string, now time.Time) time.Time {
	parts := strings.Split(jwt, ".")
	if len(parts) == 3 {
		if b, err := base64.RawURLEncoding.DecodeString(parts[1]); err == nil {
			var c struct {
				Exp int64 `json:"exp"`
			}
			if json.Unmarshal(b, &c) == nil && c.Exp > 0 {
				return time.Unix(c.Exp, 0)
			}
		}
	}
	return now.Add(5 * time.Minute)
}
