// Command demo writes the sample data of the dashboard: it simulates a small organization, reads it with the real engine and stores the answers of the real server.
// The newest run of vtc was recorded: its jobs, logs and samples are read from the sample itself. The context and the files of the pull requests in toldByHand were written by hand, and what the browser tests say of those in browserByHand.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing/fstest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server"
	"github.com/versatile-sh/mitoshi/internal/server/api"
)

const (
	window    = "14d"
	rootRepo  = "vtc"
	shortStep = 20

	simulatedID = 13
)

var (
	toldByHand    = []int{712, 709, 704, 701}
	browserByHand = []int{712, 709}

	numbered = []string{"logs", "samples"}
	everyRun = api.Scan{PerRepo: 500, Total: 5000}
)

func main() {
	out := flag.String("out", "web/public/demo", "folder of the sample data")
	only := flag.String("only", "", "write the files of this repository and the ones that count every repository, and no other")
	flag.Parse()
	if err := run(*out, *only, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "demo:", err)
		os.Exit(1)
	}
}

func run(dir, only string, log io.Writer) error {
	w, err := simulate(dir)
	if err != nil {
		return err
	}
	if only != "" && w.repo(owner+only) == nil {
		return fmt.Errorf("no repository has the name %q", only)
	}
	g := newWriter(w, dir)
	g.fleet()
	for _, r := range w.repos {
		if only != "" && r.spec.name != only {
			g.keep(r)
			continue
		}
		g.repository(r)
		g.pulls(r)
		fmt.Fprintln(log, r.describe(w.rows[r.full]))
	}
	g.flakyOfAll()
	g.live()
	g.logs()
	g.alerting()
	g.performance(only)
	if only == "" {
		g.sweep("fleet", "logs", "samples", "cost", "delivery", "queue", "trends", "tuning")
	} else {
		g.sweep("fleet", "logs", "samples")
	}
	return g.err
}

func readJSON(path string, into any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, into)
}

func simulate(dir string) (*world, error) {
	var newest model.RunView
	if err := readJSON(filepath.Join(dir, "run.json"), &newest); err != nil {
		return nil, err
	}
	contexts := map[int]model.PRContext{}
	for _, n := range toldByHand {
		var c model.PRContext
		if err := readJSON(filepath.Join(dir, "pr", "context-"+strconv.Itoa(n)+".json"), &c); err != nil {
			return nil, err
		}
		contexts[n] = c
	}
	var repos []*simRepo
	for _, spec := range fleet(jobsOf(newest)) {
		r := &simRepo{spec: spec, full: owner + spec.name}
		r.simulate()
		byStart(r.runs)
		for _, s := range r.runs {
			if s.run.ID != newestID {
				continue
			}
			if err := s.record(dir, newest); err != nil {
				return nil, err
			}
		}
		repos = append(repos, r)
	}
	w, err := newWorld(repos)
	if err != nil {
		return nil, err
	}
	w.contexts = contexts
	w.upload(dir)
	return w, nil
}

func jobsOf(v model.RunView) []jobSpec {
	out := make([]jobSpec, 0, len(v.Jobs))
	for _, j := range v.Jobs {
		base, _, _ := strings.Cut(j.Name, " (")
		spec := jobSpec{id: base, name: j.Name, group: j.Group, index: j.Index, labels: j.Labels, needs: j.Needs, timeout: j.TimeoutMinutes}
		for _, s := range j.Steps {
			d := 0.0
			if s.StartedAt != nil && s.CompletedAt != nil {
				d = s.CompletedAt.Sub(*s.StartedAt).Seconds()
			}
			if d > 1200 {
				d *= 0.62
			}
			spec.steps = append(spec.steps, stepSpec{s.Name, d})
		}
		out = append(out, spec)
	}
	slices.SortStableFunc(out, func(a, b jobSpec) int { return min(1, len(a.needs)) - min(1, len(b.needs)) })
	return out
}

func (r *simRepo) describe(rows []model.RunSummary) string {
	failed, open := 0, 0
	for _, s := range rows {
		switch {
		case s.Status != model.StatusCompleted:
			open++
		case s.Conclusion == model.ConclusionFailure:
			failed++
		}
	}
	return fmt.Sprintf("%-11s %3d runs, %2d failed, %d open, since %s", r.spec.name, len(rows), failed, open, rows[len(rows)-1].CreatedAt.Format("01-02 15:04"))
}

type writer struct {
	w       *world
	dir     string
	handler http.Handler
	names   map[string]bool
	kept    []string
	past    *writer
	err     error
}

func newWriter(w *world, dir string) *writer {
	return &writer{w: w, dir: dir, handler: handlerOf(w, w, nil), names: map[string]bool{}}
}

func handlerOf(w *world, source model.Source, memory model.Store) http.Handler {
	deps := depsOf(w)
	deps.Source, deps.Store = source, memory
	return server.New(deps, optionsOf(w)).Handler()
}

func depsOf(w *world) server.Deps {
	return server.Deps{
		Hub: w, Source: w, Samples: w, PRs: w, Workflows: w, UI: fstest.MapFS{"index.html": {Data: []byte("<!doctype html>")}},
		Now: func() time.Time { return now }, Logger: slog.New(slog.DiscardHandler),
	}
}

func optionsOf(w *world) server.Options { return server.Options{Repos: w.names(), Scan: everyRun} }

type part struct {
	Pending int `json:"pending"`
	Reading int `json:"reading"`
	Looking int `json:"looking"`
}

func (p part) open() int { return p.Pending + p.Reading + p.Looking }

func (g *writer) get(path string, params ...string) []byte {
	if g.err != nil {
		return nil
	}
	q := url.Values{}
	for i := 0; i+1 < len(params); i += 2 {
		q.Add(params[i], params[i+1])
	}
	target := path + "?" + q.Encode()
	for n := range mostAsks {
		beforeAsk(n)
		rec := asked(g.handler, http.MethodGet, target, "")
		body := rec.Body.Bytes()
		if rec.Code != http.StatusOK {
			g.err = fmt.Errorf("%s: HTTP %d %s", target, rec.Code, bytes.TrimSpace(body))
			return nil
		}
		var open struct {
			part
			Coverage  part `json:"coverage"`
			Reads     part `json:"reads"`
			PullReads part `json:"pull_reads"`
			Usage     part `json:"usage_reads"`
		}
		if json.Unmarshal(body, &open) != nil || open.open()+open.Coverage.open()+open.Reads.open()+open.PullReads.open()+open.Usage.open() == 0 {
			return body
		}
	}
	g.err = fmt.Errorf("%s: still pending", target)
	return nil
}

func (g *writer) put(name string, data []byte) {
	if g.err != nil {
		return
	}
	path := filepath.Join(g.dir, filepath.FromSlash(name))
	if g.err = os.MkdirAll(filepath.Dir(path), 0o755); g.err == nil {
		g.err = os.WriteFile(path, data, 0o644)
	}
	g.names[name] = true
}

func (g *writer) keep(r *simRepo) {
	g.kept = append(g.kept, "fleet/"+r.spec.name+"/")
	for _, s := range append(open(r), shown(r)) {
		for _, j := range s.run.Jobs {
			name := strconv.FormatInt(j.ID, 10)
			g.names["logs/"+name+".txt"], g.names["samples/"+name+".json"] = true, true
		}
	}
}

func (g *writer) sweep(folders ...string) {
	for _, folder := range folders {
		if g.err != nil {
			return
		}
		g.err = filepath.WalkDir(filepath.Join(g.dir, folder), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			name, err := filepath.Rel(g.dir, path)
			if err != nil {
				return err
			}
			name = filepath.ToSlash(name)
			job, _, _ := strings.Cut(d.Name(), ".")
			mine := func(kept string) bool { return strings.HasPrefix(name, kept) }
			if g.names[name] || slices.ContainsFunc(g.kept, mine) || slices.Contains(numbered, folder) && len(job) != simulatedID {
				return nil
			}
			return os.Remove(path)
		})
	}
}

func (g *writer) json(name string, body []byte) {
	if g.err != nil {
		return
	}
	var data []byte
	if data, g.err = rowsJSON(body); g.err == nil {
		g.put(name, data)
	}
}

func (g *writer) value(name string, v any) {
	body, err := json.Marshal(v)
	if err != nil && g.err == nil {
		g.err = err
	}
	g.json(name, body)
}

func (g *writer) fleet() {
	for _, path := range []string{"overview", "findings", "failures", "cost", "stats"} {
		g.json(path+".json", g.get(path, "since", window))
	}
	g.json("sync.json", g.get("sync"))
	g.put("cost.csv", g.get("cost", "since", window, "format", "csv"))
}

func (g *writer) repository(r *simRepo) {
	base := "fleet/" + r.spec.name + "/"
	if r.spec.name == rootRepo {
		base = ""
	}
	g.json(base+"runs.json", g.get("runs", "repo", r.full, "limit", "200"))
	g.trends(base+"trends.json", r)
	g.json(base+"prs.json", g.get("prs", "repo", r.full, "state", "all"))
	g.json(base+"prs/page.json", g.get("prs/page", "repo", r.full, "state", "all"))
	for _, state := range []string{"open", "closed"} {
		g.json(base+"prs/page-"+state+".json", g.get("prs/page", "repo", r.full, "state", state))
	}
	g.json(base+"prs/counts.json", g.get("prs/counts", "repo", r.full))
	g.json(base+"repo/workflows.json", g.get("repo/workflows", "repo", r.full))
	g.json("stats/"+r.spec.name+".json", g.get("stats", "since", window, "repo", r.full))
	g.testLists(r)
	if base == "" {
		g.recorded(shown(r))
		return
	}
	g.run(base, r, shown(r))
	for _, s := range open(r) {
		g.run(base+"running/", r, s)
	}
}

func (g *writer) trends(name string, r *simRepo) {
	var points []model.TrendPoint
	body := g.get("trends", "repo", r.full, "workflow", r.spec.workflows[0].name)
	if g.err != nil {
		return
	}
	if g.err = json.Unmarshal(body, &points); g.err != nil {
		return
	}
	for _, p := range points {
		maps.DeleteFunc(p.Steps, func(_ string, s float64) bool { return s < shortStep })
	}
	g.value(name, points)
}

func shown(r *simRepo) *simRun {
	for _, s := range r.runs {
		if s.run.Conclusion == model.ConclusionFailure {
			return s
		}
	}
	return r.runs[0]
}

func open(r *simRepo) []*simRun {
	var out []*simRun
	for _, s := range r.runs {
		if s.run.Status != model.StatusCompleted {
			out = append(out, s)
		}
	}
	return out
}

func asking(run model.Run) []string {
	return []string{"repo", run.Repo, "id", strconv.FormatInt(run.ID, 10), "attempt", "1"}
}

func (g *writer) run(base string, r *simRepo, s *simRun) {
	ask := asking(s.run)
	g.json(base+"run.json", g.get("run", ask...))
	for _, part := range []string{"graph", "diagnosis", "attempts", "annotations", "artifacts", "workflow", "tests", "interface", "a11y"} {
		g.json(base+"run/"+part+".json", g.get("run/"+part, ask...))
	}
	for _, part := range []string{"e2e", "e2e/timeline", "e2e/compare", "e2e/causes"} {
		g.json(base+"run/"+part+".json", g.recall(r, "run/"+part, ask...))
	}
	if r.spec.name == shopName {
		g.json(base+"run/cache.json", g.get("run/cache", ask...))
		g.tests(base, r, s, ask)
		g.results(base, r)
	}
	samples, _ := g.w.Samples(context.Background(), s.run)
	for _, j := range s.run.Jobs {
		name := strconv.FormatInt(j.ID, 10)
		if j.Status == model.StatusCompleted {
			g.put("logs/"+name+".txt", []byte(s.logs[j.ID]))
		}
		list := samples[j.ID]
		if list == nil {
			list = []model.Sample{}
		}
		g.value("samples/"+name+".json", list)
	}
}

func (g *writer) pulls(r *simRepo) {
	for _, p := range r.pulls() {
		n := strconv.Itoa(p.number)
		ask := []string{"repo", r.full, "number", n}
		g.json("pr/"+n+".json", g.get("pr", ask...))
		g.json("pr/runs-"+n+".json", g.get("pr/runs", ask...))
		if !slices.Contains(toldByHand, p.number) {
			g.json("pr/context-"+n+".json", g.get("pr/context", ask...))
			g.json("pr/files-"+n+".json", g.get("pr/files", ask...))
		}
		if slices.Contains(browserByHand, p.number) {
			continue
		}
		if p.branch == savedCard && r.spec.name == shopName {
			g.json("pr/e2e-"+n+".json", g.recall(r, "pr/e2e", ask...))
		} else {
			g.value("pr/e2e-"+n+".json", map[string]any{"repo": r.full, "number": p.number, "sha": r.headOf(p), "runs": []any{}, "reading": 0, "looking": 0, "not_read": 0})
		}
		g.value("pr/interface-"+n+".json", model.UIPull{Repo: r.full, Number: p.number, SHA: r.headOf(p), Runs: []model.UIPullRun{}})
	}
}
