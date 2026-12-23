package mcp

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/versatile-sh/mitoshi/internal/engine"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/runref"
	"github.com/versatile-sh/mitoshi/internal/sampler"
)

const (
	sameWhenDone  = time.Minute
	sameWhileGoes = 3 * time.Second

	dependabotPath = "dynamic/dependabot/"
)

type githubBackend struct {
	apiURL string
	dir    string
	mu     sync.Mutex
	src    *github.DiagSource
	eng    *engine.Engine
	last   lastView
	why    lastView
}

type lastView struct{ read atomic.Pointer[readView] }

type readView struct {
	url  string
	view model.RunView
}

func (l *lastView) of(url string) (model.RunView, bool) {
	r := l.read.Load()
	if r == nil || r.url != url {
		return model.RunView{}, false
	}
	return r.view, true
}

func (l *lastView) keep(url string, v model.RunView) {
	same := sameWhileGoes
	if v.Run.Over() {
		same = sameWhenDone
	}
	r := &readView{url: url, view: v}
	l.read.Store(r)
	time.AfterFunc(same, func() { l.read.CompareAndSwap(r, nil) })
}

func (g *githubBackend) init(ctx context.Context) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.src != nil {
		return nil
	}
	token, err := github.Token(ctx, g.apiURL)
	if err != nil {
		return badArgs("no GitHub token found. %s", github.NoTokenHelp)
	}
	c := github.NewClient(token, g.apiURL)
	g.src = github.NewDiagSource(github.NewSource(c), c, nil)
	g.eng = engine.New(g.src, sampler.GitHubSamples(c))
	return nil
}

func (g *githubBackend) ListRuns(ctx context.Context, repo string, opt model.ListOptions) ([]model.RunSummary, error) {
	if err := g.init(ctx); err != nil {
		return nil, err
	}
	if opt.Workflow != "" {
		id, err := g.workflow(ctx, repo, opt.Workflow)
		if err != nil {
			return nil, err
		}
		opt.Workflow = id
	}
	runs, err := g.src.ListRuns(ctx, repo, opt)
	if err != nil {
		return nil, github.Explain(err)
	}
	out := make([]model.RunSummary, len(runs))
	for i, r := range runs {
		out[i] = g.eng.Summary(r)
	}
	return out, nil
}

func (g *githubBackend) workflow(ctx context.Context, repo, name string) (string, error) {
	list, err := g.src.RepoWorkflows(ctx, repo)
	if err != nil {
		return "", github.Explain(err)
	}
	names := make([]string, len(list))
	for i, w := range list {
		id := strconv.FormatInt(w.ID, 10)
		names[i] = w.Name
		if strings.HasPrefix(w.Path, dependabotPath) {
			names[i] = model.Dependabot
		}
		if strings.EqualFold(w.Name, name) || strings.EqualFold(names[i], model.WorkflowOf(name)) || path.Base(w.Path) == path.Base(name) || id == name {
			return id, nil
		}
	}
	return "", Choices(fmt.Sprintf("%s has no workflow %q; untrusted.names lists its workflows", repo, name), names)
}

func (g *githubBackend) RunView(ctx context.Context, url string) (model.RunView, error) {
	return g.read(ctx, url, &g.last, func(run model.Run, _ bool) (model.RunView, error) { return g.eng.View(ctx, run) })
}

func (g *githubBackend) RunDiagnosis(ctx context.Context, url string) (model.RunView, error) {
	if v, ok := g.last.of(url); ok {
		return v, nil
	}
	return g.read(ctx, url, &g.why, func(run model.Run, newest bool) (model.RunView, error) { return g.eng.Why(ctx, run, newest) })
}

func (g *githubBackend) read(ctx context.Context, url string, kept *lastView, look func(run model.Run, newest bool) (model.RunView, error)) (model.RunView, error) {
	if err := g.init(ctx); err != nil {
		return model.RunView{}, err
	}
	repo, id, attempt, err := github.ParseRunURL(url)
	if err != nil {
		return model.RunView{}, badArgs("%q is not the address of a run, %s", url, runref.Example)
	}
	if !validRepo(repo) {
		return model.RunView{}, badArgs("repo must look like owner/name")
	}
	if v, ok := kept.of(url); ok {
		return v, nil
	}
	run, err := g.src.GetRun(ctx, repo, id, attempt)
	if err != nil {
		return model.RunView{}, github.Explain(err)
	}
	v, err := look(run, attempt == 0)
	if err != nil {
		return model.RunView{}, github.Explain(err)
	}
	kept.keep(url, v)
	return v, nil
}

func (g *githubBackend) WorkflowText(ctx context.Context, run model.Run) (string, error) {
	if err := g.init(ctx); err != nil {
		return "", err
	}
	return g.src.WorkflowText(ctx, run)
}

type foundRun struct {
	Note   string       `json:"note"`
	URL    string       `json:"url"`
	Others []siblingRun `json:"other_runs_of_this_commit,omitempty"`
	Notice string       `json:"notice"`
}

type siblingRun struct {
	URL        string            `json:"url"`
	Status     model.Status      `json:"status"`
	Conclusion model.Conclusion  `json:"conclusion,omitempty"`
	Untrusted  map[string]string `json:"untrusted"`
}

func (g *githubBackend) Locate(ctx context.Context, word string) (string, any, error) {
	t, err := runref.Read(ctx, strings.Fields(word), g.dir)
	if err != nil {
		return "", nil, badArgs("%v", err)
	}
	if t.Exact() {
		return g.urlOf(t), nil, nil
	}
	if err := g.init(ctx); err != nil {
		return "", nil, err
	}
	run, err := runref.Find(ctx, g.src, t)
	if errors.Is(err, runref.ErrNoRun) {
		return "", nil, badArgs("%v", err)
	}
	if err != nil {
		return "", nil, github.Explain(err)
	}
	found := foundRun{
		Note: "This run was looked up: of the newest commit that has runs, the one that failed, and else the newest.",
		URL:  run.Run.URL, Notice: UntrustedNotice,
	}
	if n := run.Run.Attempt; n > 1 {
		found.URL += fmt.Sprintf("/attempts/%d", n)
	}
	for _, o := range run.Others {
		found.Others = append(found.Others, siblingRun{
			URL: o.URL, Status: o.Status, Conclusion: o.Conclusion,
			Untrusted: map[string]string{"workflow": clipText(model.WorkflowInWords(o.Workflow), clipLine)},
		})
	}
	return found.URL, found, nil
}

func (g *githubBackend) Here(ctx context.Context) (string, error) {
	here, err := runref.Folder(ctx, g.dir)
	if err != nil {
		return "", badArgs("%v; give repo as owner/name", err)
	}
	return here.Repo, nil
}

func (g *githubBackend) urlOf(t runref.Target) string {
	url := fmt.Sprintf("%s/%s/actions/runs/%d", github.WebOf(g.apiURL), t.Repo, t.ID)
	if t.Attempt > 0 {
		url += fmt.Sprintf("/attempts/%d", t.Attempt)
	}
	return url
}
