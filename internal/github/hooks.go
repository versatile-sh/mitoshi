package github

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var pageEvents = []string{"workflow_run", "workflow_job", "check_run", "pull_request", "pull_request_review", "push"}

// HookEvents are the webhook events mitoshi subscribes a repository hook to: those that move an open page and those that end a cached permission.
var HookEvents = append(slices.Clone(pageEvents), "member", "repository")

// OrgHookEvents are HookEvents plus the organization-only membership event; the GitHub App subscribes to the same list.
var OrgHookEvents = append(slices.Clone(HookEvents), "membership")

var hookScope = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}(/[A-Za-z0-9._-]{1,100})?$`)

// RepoHook is a webhook as GitHub reports it; the secret is never part of it.
type RepoHook struct {
	ID     int64    `json:"id"`
	Active bool     `json:"active"`
	Events []string `json:"events"`
	Config struct {
		URL         string `json:"url"`
		ContentType string `json:"content_type"`
		InsecureSSL string `json:"insecure_ssl"`
	} `json:"config"`
	LastResponse struct {
		Code    *int   `json:"code"`
		Status  string `json:"status"`
		Message string `json:"message"`
	} `json:"last_response"`
}

// Outcomes of HookAdmin.Ensure.
const (
	HookCreated = "created"
	HookUpdated = "updated"
)

// HookReport is what a verification found about the hook that points at a callback URL.
type HookReport struct {
	Found          bool     `json:"found"`
	ID             int64    `json:"id"`
	Active         bool     `json:"active"`
	MissingEvents  []string `json:"missing_events"`
	LastStatusCode int      `json:"last_status_code"`
	LastStatus     string   `json:"last_status"`
}

// HookAdmin registers and verifies webhooks of a repository ("owner/name") or an organization ("owner").
type HookAdmin struct {
	C *Client
}

func hookBase(scope string) (path string, events []string, err error) {
	if !hookScope.MatchString(scope) {
		return "", nil, errors.New("github: scope must be owner or owner/name")
	}
	if strings.Contains(scope, "/") {
		return "/repos/" + scope + "/hooks", HookEvents, nil
	}
	return "/orgs/" + scope + "/hooks", OrgHookEvents, nil
}

func samePayloadURL(a, b string) bool {
	return strings.TrimRight(strings.TrimSpace(a), "/") == strings.TrimRight(strings.TrimSpace(b), "/")
}

func (a HookAdmin) find(ctx context.Context, base, callback string) (*RepoHook, error) {
	var all []RepoHook
	err := a.C.GetPages(ctx, base+"?per_page=100", func(body []byte) error {
		var page []RepoHook
		if err := json.Unmarshal(body, &page); err != nil {
			return errors.New("github: decoding hooks failed")
		}
		all = append(all, page...)
		return nil
	})
	if err != nil {
		return nil, err
	}
	for i := range all {
		if samePayloadURL(all[i].Config.URL, callback) {
			return &all[i], nil
		}
	}
	return nil, nil
}

func validCallback(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil || u.Fragment != "" {
		return errors.New("github: callback must be an absolute http(s) URL without credentials")
	}
	return nil
}

// Ensure creates the hook for callback or, when one already points there, rewrites its secret, events and active flag; it returns HookCreated or HookUpdated and the hook id.
func (a HookAdmin) Ensure(ctx context.Context, scope, callback string, secret []byte) (action string, id int64, err error) {
	base, events, err := hookBase(scope)
	if err != nil {
		return "", 0, err
	}
	if err := validCallback(callback); err != nil {
		return "", 0, err
	}
	if len(secret) == 0 {
		return "", 0, errors.New("github: no webhook secret configured")
	}
	cfg := map[string]any{"url": callback, "content_type": "json", "secret": string(secret), "insecure_ssl": "0"}
	existing, err := a.find(ctx, base, callback)
	if err != nil {
		return "", 0, err
	}
	var out RepoHook
	if existing == nil {
		err = a.C.Send(ctx, "POST", base, map[string]any{"name": "web", "active": true, "events": events, "config": cfg}, &out)
		return HookCreated, out.ID, err
	}
	err = a.C.Send(ctx, "PATCH", base+"/"+strconv.FormatInt(existing.ID, 10), map[string]any{"active": true, "events": events, "config": cfg}, &out)
	return HookUpdated, existing.ID, err
}

// Verify reports whether a hook points at callback, is active, covers every event and how its last delivery went.
func (a HookAdmin) Verify(ctx context.Context, scope, callback string) (HookReport, error) {
	base, events, err := hookBase(scope)
	if err != nil {
		return HookReport{}, err
	}
	h, err := a.find(ctx, base, callback)
	if err != nil || h == nil {
		return HookReport{MissingEvents: events}, err
	}
	rep := HookReport{Found: true, ID: h.ID, Active: h.Active, LastStatus: h.LastResponse.Status}
	if h.LastResponse.Code != nil {
		rep.LastStatusCode = *h.LastResponse.Code
	}
	for _, e := range events {
		if !slices.Contains(h.Events, e) && !slices.Contains(h.Events, "*") {
			rep.MissingEvents = append(rep.MissingEvents, e)
		}
	}
	return rep, nil
}

// Ping asks GitHub to send a ping delivery through hook id, which proves the callback and the secret end to end.
func (a HookAdmin) Ping(ctx context.Context, scope string, id int64) error {
	base, _, err := hookBase(scope)
	if err != nil {
		return err
	}
	return a.C.Send(ctx, "POST", base+"/"+strconv.FormatInt(id, 10)+"/pings", nil, nil)
}
