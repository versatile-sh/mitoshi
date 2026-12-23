package mcpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/mcp"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/answers"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

const maxMCPInternalBody = 8 << 20

type capturedResponse struct {
	h      http.Header
	status int
	body   bytes.Buffer
	over   bool
}

func (c *capturedResponse) Header() http.Header { return c.h }

func (c *capturedResponse) WriteHeader(status int) {
	if c.status == 0 {
		c.status = status
	}
}

func (c *capturedResponse) Write(p []byte) (int, error) {
	c.WriteHeader(http.StatusOK)
	if c.body.Len()+len(p) > maxMCPInternalBody {
		c.over = true
		return len(p), nil
	}
	return c.body.Write(p)
}

func (b *mcpBackend) dispatch(h http.HandlerFunc, path string, q url.Values, out any) error {
	req := b.r.Clone(b.r.Context())
	req.Method = http.MethodGet
	req.URL = &url.URL{Path: path, RawQuery: q.Encode()}
	req.RequestURI = req.URL.RequestURI()
	req.Body = http.NoBody
	req.ContentLength = 0
	rec := &capturedResponse{h: http.Header{}}
	h(rec, req)
	switch {
	case rec.over:
		return mcp.Public("result too large")
	case rec.status == http.StatusOK && q.Get("repo") != "" && rec.h.Get(answers.UnreadHeader) != "":
		return unreadList(q.Get("repo"), rec.h.Get("Retry-After"))
	case rec.status == http.StatusOK:
		if err := json.Unmarshal(rec.body.Bytes(), out); err != nil {
			return mcp.Public("unavailable")
		}
		return nil
	case rec.status == http.StatusUnauthorized, rec.status == http.StatusForbidden, rec.status == http.StatusNotFound:
		return errMCPNotFound
	case rec.status == http.StatusBadRequest:
		var p model.Problem
		if json.Unmarshal(rec.body.Bytes(), &p) == nil && p.Detail != "" {
			return mcp.Public(p.Detail)
		}
		return mcp.Public("invalid request")
	case rec.status == http.StatusTooManyRequests:
		return mcp.Public("rate limited, retry later")
	}
	switch rec.status {
	case http.StatusServiceUnavailable:
		return mcp.Public("still reading the reports of this run, retry in a few seconds")
	case http.StatusGatewayTimeout:
		return errMCPTooLate
	}
	if text, ok := closedFiles[rec.status]; ok {
		return mcp.Public(text)
	}
	return mcp.Public("unavailable")
}

func (b *mcpBackend) noteReads(repos []string) {
	seen := map[string]bool{}
	for _, repo := range repos {
		if repo == "" || seen[repo] {
			continue
		}
		seen[repo] = true
		b.s.G.Audit(b.r.Context(), b.actor, "mcp.read", repo, "allow")
	}
}

func windowQuery(q url.Values, since, until string) {
	if since != "" {
		q.Set("since", since)
	}
	if until != "" {
		q.Set("until", until)
	}
}

func (b *mcpBackend) RunDiagnosis(ctx context.Context, runURL string) (model.RunView, error) {
	v, err := b.RunView(ctx, runURL)
	if err != nil {
		return model.RunView{}, err
	}
	repo, id, attempt, err := github.ParseRunURL(runURL)
	if err != nil {
		return model.RunView{}, err
	}
	q := url.Values{"repo": {repo}, "id": {strconv.FormatInt(id, 10)}}
	if attempt > 0 {
		q.Set("attempt", strconv.Itoa(attempt))
	}
	var d model.Diagnosis
	if err := b.dispatch(b.s.API.Diagnosis, "/api/run/diagnosis", q, &d); err != nil {
		return model.RunView{}, err
	}
	v.Diagnosis = &d
	return v, nil
}

func (b *mcpBackend) Insights(_ context.Context, repo, since, until string) (model.FindingsReport, error) {
	q := url.Values{}
	if repo != "" {
		if err := b.allow(repo, rbac.ActionReadRuns, rbac.ActionReadAnalysis); err != nil {
			return model.FindingsReport{}, err
		}
		q.Set("repo", repo)
	}
	windowQuery(q, since, until)
	var rep model.FindingsReport
	if err := b.dispatch(b.s.API.Findings, "/api/findings", q, &rep); err != nil {
		return model.FindingsReport{}, err
	}
	if repo == "" {
		repos := make([]string, 0, len(rep.Groups))
		for _, g := range rep.Groups {
			repos = append(repos, g.Repo)
		}
		b.noteReads(repos)
	}
	return rep, nil
}

func (b *mcpBackend) Queue(_ context.Context, repo, since, until string) (model.QueueReport, error) {
	q := url.Values{}
	if repo != "" {
		if err := b.allow(repo, rbac.ActionReadRuns); err != nil {
			return model.QueueReport{}, err
		}
		q.Set("repo", repo)
	}
	windowQuery(q, since, until)
	var rep model.QueueReport
	if err := b.dispatch(b.s.API.Queue, "/api/queue", q, &rep); err != nil {
		return model.QueueReport{}, err
	}
	if repo == "" {
		repos := make([]string, 0, len(rep.Repos))
		for _, r := range rep.Repos {
			repos = append(repos, r.Repo)
		}
		b.noteReads(repos)
	}
	return rep, nil
}

func (b *mcpBackend) Cost(_ context.Context, repo, since, until string) (cost.Response, error) {
	q := url.Values{}
	if repo != "" {
		if err := b.allow(repo, rbac.ActionReadRuns); err != nil {
			return cost.Response{}, err
		}
		q.Set("repo", repo)
	}
	windowQuery(q, since, until)
	var rep cost.Response
	if err := b.dispatch(b.s.API.Cost, "/api/cost", q, &rep); err != nil {
		return cost.Response{}, err
	}
	if repo == "" {
		repos := make([]string, 0, len(rep.Repositories))
		for _, r := range rep.Repositories {
			repos = append(repos, r.Repo)
		}
		b.noteReads(repos)
	}
	return rep, nil
}

func (b *mcpBackend) Trend(_ context.Context, repo, workflow string, limit int, since, until string) ([]model.TrendPoint, error) {
	if err := b.allow(repo, rbac.ActionReadRuns); err != nil {
		return nil, err
	}
	q := url.Values{"repo": {repo}, "limit": {strconv.Itoa(limit)}}
	if workflow != "" {
		q.Set("workflow", workflow)
	}
	windowQuery(q, since, until)
	var points []model.TrendPoint
	if err := b.dispatch(b.s.API.Trends, "/api/trends", q, &points); err != nil {
		return nil, err
	}
	return points, nil
}

func (b *mcpBackend) SearchLogs(ctx context.Context, repo, query string, limit int, since, until string) (model.LogSearch, error) {
	if b.retrievalReady(query) {
		return b.retrieveLogs(ctx, repo, query, limit, since, until)
	}
	q := url.Values{"limit": {strconv.Itoa(limit)}}
	if repo != "" {
		if err := b.allow(repo, rbac.ActionReadRuns, rbac.ActionExport); err != nil {
			return model.LogSearch{}, err
		}
		query += ` repo:"` + repo + `"`
	}
	q.Set("query", query)
	windowQuery(q, since, until)
	var res model.LogSearch
	if err := b.dispatch(b.s.API.LogSearch, "/api/logs", q, &res); err != nil {
		return model.LogSearch{}, err
	}
	if repo != "" {
		res.Lines = slices.DeleteFunc(res.Lines, func(l model.LogLine) bool { return l.Repo != repo })
		return res, nil
	}
	repos := make([]string, 0, len(res.Lines))
	for _, l := range res.Lines {
		repos = append(repos, l.Repo)
	}
	b.noteReads(repos)
	return res, nil
}

func (b *mcpBackend) PullRequest(_ context.Context, repo string, number int) (model.PRDetail, error) {
	if err := b.allow(repo, rbac.ActionReadRuns); err != nil {
		return model.PRDetail{}, err
	}
	q := url.Values{"repo": {repo}, "number": {strconv.Itoa(number)}}
	var d model.PRDetail
	if err := b.dispatch(b.s.API.PR, "/api/pr", q, &d); err != nil {
		return model.PRDetail{}, err
	}
	return d, nil
}

func (b *mcpBackend) FlakyTests(_ context.Context, repo, since, until string) (model.FlakyReport, error) {
	q := url.Values{}
	if repo != "" {
		if err := b.allow(repo, rbac.ActionReadRuns); err != nil {
			return model.FlakyReport{}, err
		}
		q.Set("repo", repo)
	}
	windowQuery(q, since, until)
	var rep model.FlakyReport
	if err := b.dispatch(b.s.API.Flaky, "/api/flaky", q, &rep); err != nil {
		return model.FlakyReport{}, err
	}
	if repo == "" {
		repos := make([]string, 0, len(rep.Tests)+len(rep.Quarantined))
		for _, t := range append(slices.Clone(rep.Tests), rep.Quarantined...) {
			repos = append(repos, t.Repo)
		}
		b.noteReads(repos)
	}
	return rep, nil
}

func (b *mcpBackend) TestProfile(_ context.Context, repo, test, since, until string) (model.TestsReport, error) {
	if err := b.allow(repo, rbac.ActionReadRuns); err != nil {
		return model.TestsReport{}, err
	}
	q := url.Values{"repo": {repo}}
	if test != "" {
		q.Set("test", test)
	}
	windowQuery(q, since, until)
	var rep model.TestsReport
	if err := b.dispatch(b.s.API.Tests, "/api/tests", q, &rep); err != nil {
		return model.TestsReport{}, err
	}
	return rep, nil
}
