package remote

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	maxBody        = 32 << 20
	maxWaitSeconds = 30
	maxRows        = 200
)

// ErrUnauthorized marks a session the server no longer accepts.
var ErrUnauthorized = errors.New("remote: session rejected")

// StatusError is a non-success answer of the server; Wait is how long it asks to wait before the next try, 0 when it does not say.
type StatusError struct {
	Code   int
	Detail string
	Wait   time.Duration
}

func (e *StatusError) Error() string { return fmt.Sprintf("server answered %d: %s", e.Code, e.Detail) }

// Client reads the REST API of a team server as the signed-in person.
type Client struct {
	Server string
	Login  string
	token  string
	HTTP   *http.Client
}

// Open loads the session saved by mitoshi login for server and refuses an expired one.
func Open(server string, getenv func(string) string, home func() (string, error), now time.Time) (*Client, error) {
	base, err := NormalizeServer(server)
	if err != nil {
		return nil, err
	}
	dir, err := CredentialDir(getenv, home)
	if err != nil {
		return nil, err
	}
	cred, err := LoadCredential(dir, base)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("not signed in to %s; run: mitoshi login --server %s", base, base)
	}
	if err != nil {
		return nil, err
	}
	if cred.Session == "" || cred.Expired(now) {
		return nil, fmt.Errorf("the session for %s expired; run: mitoshi login --server %s", base, base)
	}
	return New(base, cred), nil
}

// New builds a client from a credential.
func New(base string, cred Credential) *Client {
	return &Client{Server: base, Login: cred.Login, token: cred.Session, HTTP: &http.Client{Timeout: 30 * time.Second, CheckRedirect: noRedirect}}
}

func noRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

func unreachable(server string, err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	return fmt.Errorf("server %s not reachable: %w", server, err)
}

// Token returns the bearer secret; callers print it only on explicit request.
func (c *Client) Token() string { return c.token }

func (c *Client) rejected() error {
	return fmt.Errorf("%w: %s no longer accepts the session (expired or revoked); run: mitoshi login --server %s", ErrUnauthorized, c.Server, c.Server)
}

func (c *Client) do(ctx context.Context, method, path string, q url.Values, out any) error {
	u := c.Server + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return unreachable(c.Server, err)
	}
	defer func() { _ = resp.Body.Close() }()
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return c.rejected()
	case resp.StatusCode == http.StatusNoContent && out == nil:
		return nil
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		var p model.Problem
		_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&p)
		if p.Detail == "" {
			p.Detail = http.StatusText(resp.StatusCode)
		}
		wait, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
		return &StatusError{Code: resp.StatusCode, Detail: p.Detail, Wait: time.Duration(min(max(wait, 0), maxWaitSeconds)) * time.Second}
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(out)
}

// Repos lists the repositories the signed-in person can see.
func (c *Client) Repos(ctx context.Context) ([]string, error) {
	var doc struct {
		Repos []string `json:"repos"`
	}
	if err := c.do(ctx, http.MethodGet, "/api/config", nil, &doc); err != nil {
		return nil, err
	}
	return doc.Repos, nil
}

// Runs lists the recent runs of one repository.
func (c *Client) Runs(ctx context.Context, repo string) ([]model.RunSummary, error) {
	var out []model.RunSummary
	err := c.do(ctx, http.MethodGet, "/api/runs", url.Values{"repo": {repo}, "limit": {strconv.Itoa(maxRows)}}, &out)
	return out, err
}

// ListRuns lists the recent runs of repo that opt takes, newest first, as model.Source does.
func (c *Client) ListRuns(ctx context.Context, repo string, opt model.ListOptions) ([]model.Run, error) {
	q := url.Values{"repo": {repo}, "limit": {strconv.Itoa(min(max(opt.Limit, 1), maxRows))}}
	for name, value := range map[string]string{"workflow": opt.Workflow, "branch": opt.Branch} {
		if value != "" {
			q.Set(name, value)
		}
	}
	var rows []model.RunSummary
	if err := c.do(ctx, http.MethodGet, "/api/runs", q, &rows); err != nil {
		return nil, err
	}
	runs := make([]model.Run, len(rows))
	for i, s := range rows {
		runs[i] = model.Run{RunRef: s.RunRef, Number: s.Number, Workflow: s.Workflow, Event: s.Event, Branch: s.Branch, SHA: s.SHA, Title: s.Title, URL: s.URL, Status: s.Status, Conclusion: s.Conclusion, CreatedAt: s.CreatedAt}
	}
	return runs, nil
}

// RunsOf lists the recent runs of one commit.
func (c *Client) RunsOf(ctx context.Context, repo, sha string) ([]model.Run, error) {
	runs, err := c.ListRuns(ctx, repo, model.ListOptions{Limit: maxRows})
	return slices.DeleteFunc(runs, func(r model.Run) bool { return r.SHA != sha }), err
}

// HeadOf returns the newest commit of a pull request, the one its runs are of.
func (c *Client) HeadOf(ctx context.Context, repo string, pull int) (string, error) {
	d, err := c.PullRequest(ctx, repo, pull)
	return d.PR.HeadSHA, err
}

// RunView reads one run with its analysis and, when one of its jobs failed, with the reasons the server found.
// A server that cannot say why leaves the diagnosis empty.
func (c *Client) RunView(ctx context.Context, repo string, id int64, attempt int) (model.RunView, error) {
	q := url.Values{"repo": {repo}, "id": {strconv.FormatInt(id, 10)}}
	if attempt > 0 {
		q.Set("attempt", strconv.Itoa(attempt))
	}
	var v model.RunView
	if err := c.do(ctx, http.MethodGet, "/api/run", q, &v); err != nil {
		return v, err
	}
	if !slices.ContainsFunc(v.Jobs, func(j model.JobView) bool { return j.Conclusion.Failed() }) {
		return v, nil
	}
	var d model.Diagnosis
	if err := c.do(ctx, http.MethodGet, "/api/run/diagnosis", q, &d); err == nil {
		v.Diagnosis = &d
	}
	return v, nil
}

// PullRequests lists pull requests in one state.
func (c *Client) PullRequests(ctx context.Context, repo, state string, limit int) ([]model.PRSummary, error) {
	var out []model.PRSummary
	err := c.do(ctx, http.MethodGet, "/api/prs", url.Values{"repo": {repo}, "state": {state}, "limit": {strconv.Itoa(limit)}}, &out)
	return out, err
}

// PullRequest reads one pull request with its checks.
func (c *Client) PullRequest(ctx context.Context, repo string, number int) (model.PRDetail, error) {
	var d model.PRDetail
	err := c.do(ctx, http.MethodGet, "/api/pr", url.Values{"repo": {repo}, "number": {strconv.Itoa(number)}}, &d)
	return d, err
}

// Comparison reads what a run did to its tests against its base, asking again until ctx ends while the server reads the reports.
func (c *Client) Comparison(ctx context.Context, ref model.RunRef) (model.E2EComparison, error) {
	var out model.E2EComparison
	err := c.whenReady(ctx, "/api/run/e2e/compare", ref, &out)
	return out, err
}

// Causes reads why the tests of a run failed, asking again as Comparison does.
func (c *Client) Causes(ctx context.Context, ref model.RunRef) (model.E2ECauses, error) {
	var out model.E2ECauses
	err := c.whenReady(ctx, "/api/run/e2e/causes", ref, &out)
	return out, err
}

func (c *Client) whenReady(ctx context.Context, path string, ref model.RunRef, out any) error {
	q := url.Values{"repo": {ref.Repo}, "id": {strconv.FormatInt(ref.ID, 10)}}
	if ref.Attempt > 0 {
		q.Set("attempt", strconv.Itoa(ref.Attempt))
	}
	for {
		err := c.do(ctx, http.MethodGet, path, q, out)
		var se *StatusError
		if !errors.As(err, &se) || se.Code != http.StatusServiceUnavailable || se.Wait == 0 {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(se.Wait):
		}
	}
}

// Tests reads the tests of repo that fail most, are slowest or are flaky; since is a time, or a span back from now such as 7d.
func (c *Client) Tests(ctx context.Context, repo, since string) (model.TestsReport, error) {
	var out model.TestsReport
	err := c.do(ctx, http.MethodGet, "/api/tests", url.Values{"repo": {repo}, "since": {since}}, &out)
	return out, err
}

// Quarantine lists the quarantined tests of one repository, the ones whose time is over included.
func (c *Client) Quarantine(ctx context.Context, repo string) ([]model.QuarantineEntry, error) {
	var doc struct {
		Quarantined []model.QuarantineEntry `json:"quarantined"`
	}
	err := c.do(ctx, http.MethodGet, "/api/flaky/quarantine", url.Values{"repo": {repo}}, &doc)
	return doc.Quarantined, err
}

// Logout asks the server to drop the session; a server without the endpoint is not an error.
func (c *Client) Logout(ctx context.Context) error {
	err := c.do(ctx, http.MethodPost, "/auth/logout", nil, nil)
	var se *StatusError
	if err == nil || errors.Is(err, ErrUnauthorized) || (errors.As(err, &se) && (se.Code == http.StatusNotFound || se.Code == http.StatusMethodNotAllowed)) {
		return nil
	}
	return err
}
