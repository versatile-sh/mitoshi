// Command demo writes the sample data of the dashboard: it simulates a small organization, reads it with the real engine and stores the answers of the real server.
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
	"net/http/httptest"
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
	g.logs()
	g.sweep()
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
	authored := map[int]model.PRDetail{}
	for _, n := range []int{712, 709, 704} {
		var d model.PRDetail
		if err := readJSON(filepath.Join(dir, "pr", strconv.Itoa(n)+".json"), &d); err != nil {
			return nil, err
		}
		authored[n] = d
	}
	var repos []*simRepo
	for _, spec := range fleet(jobsOf(newest)) {
		r := &simRepo{spec: spec, full: owner + spec.name}
		r.simulate()
		byStart(r.runs)
		for _, s := range r.runs {
			if s.run.ID == newestID {
				s.run.Status, s.run.Conclusion, s.run.CompletedAt = model.StatusInProgress, "", nil
				s.run.Jobs, s.logs = runJobs(newest), map[int64]string{}
				s.run.SHA = newest.Run.SHA
			}
		}
		repos = append(repos, r)
	}
	w, err := newWorld(repos, newest, authored)
	if err != nil {
		return nil, err
	}
	return w, w.upload(dir)
}

func runJobs(v model.RunView) []model.Job {
	out := make([]model.Job, len(v.Jobs))
	for i, j := range v.Jobs {
		out[i] = j.Job
	}
	return out
}

func jobsOf(v model.RunView) []jobSpec {
	needs := map[string]string{"test-shard": "test-plan", "race": "race-plan", "portability": "changes", "e2e-browsers": "changes", "test": "test-shard", "race-check": "race", "portability-check": "portability"}
	out := make([]jobSpec, 0, len(v.Jobs))
	for _, j := range v.Jobs {
		spec := jobSpec{name: j.Name, group: j.Group, index: j.Index, labels: j.Labels, timeout: j.TimeoutMinutes}
		base, _, _ := strings.Cut(j.Name, " (")
		if need := needs[base]; need != "" {
			spec.needs = []string{need}
		}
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
	slices.SortStableFunc(out, func(a, b jobSpec) int { return len(a.needs) - len(b.needs) })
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
	err     error
}

func newWriter(w *world, dir string) *writer {
	names := make([]string, len(w.repos))
	for i, r := range w.repos {
		names[i] = r.full
	}
	srv := server.New(server.Deps{
		Hub: w, Source: w, Samples: w, PRs: w, Workflows: w, UI: fstest.MapFS{"index.html": {Data: []byte("<!doctype html>")}},
		Now: func() time.Time { return now }, Logger: slog.New(slog.DiscardHandler),
	}, server.Options{Repos: names, Scan: api.Scan{PerRepo: 500, Total: 5000}})
	return &writer{w: w, dir: dir, handler: srv.Handler(), names: map[string]bool{}}
}

func (g *writer) get(path string, params ...string) []byte {
	if g.err != nil {
		return nil
	}
	q := url.Values{}
	for i := 0; i+1 < len(params); i += 2 {
		q.Set(params[i], params[i+1])
	}
	target := "/api/" + path + "?" + q.Encode()
	for range 200 {
		rec := httptest.NewRecorder()
		g.handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://127.0.0.1"+target, nil))
		body := rec.Body.Bytes()
		if rec.Code != http.StatusOK {
			g.err = fmt.Errorf("%s: HTTP %d %s", target, rec.Code, bytes.TrimSpace(body))
			return nil
		}
		var pending struct {
			Pending  int `json:"pending"`
			Coverage struct {
				Pending int `json:"pending"`
			} `json:"coverage"`
		}
		if json.Unmarshal(body, &pending) != nil || pending.Pending+pending.Coverage.Pending == 0 {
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
	for _, j := range shown(r).run.Jobs {
		name := strconv.FormatInt(j.ID, 10)
		g.names["logs/"+name+".txt"], g.names["samples/"+name+".json"] = true, true
	}
}

func (g *writer) sweep() {
	for _, folder := range []string{"fleet", "logs", "samples"} {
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
			if g.names[name] || slices.ContainsFunc(g.kept, mine) || folder != "fleet" && len(job) != simulatedID {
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
	for _, path := range []string{"overview", "findings", "failures", "cost", "queue", "stats"} {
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
	g.json(base+"prs/counts.json", g.get("prs/counts", "repo", r.full))
	g.json(base+"repo/workflows.json", g.get("repo/workflows", "repo", r.full))
	if base != "" {
		g.run(base, r)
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

func (g *writer) run(base string, r *simRepo) {
	s := shown(r)
	ask := []string{"repo", r.full, "id", strconv.FormatInt(s.run.ID, 10), "attempt", "1"}
	g.json(base+"run.json", g.get("run", ask...))
	for _, part := range []string{"graph", "diagnosis", "attempts", "annotations", "artifacts", "workflow", "tests", "e2e", "e2e/timeline", "e2e/compare", "e2e/causes", "interface", "a11y"} {
		g.json(base+"run/"+part+".json", g.get("run/"+part, ask...))
	}
	if r.spec.name == shopName {
		g.json(base+"run/cache.json", g.get("run/cache", ask...))
		g.tests(base, s, ask)
	}
	samples, _ := g.w.Samples(context.Background(), s.run)
	for _, j := range s.run.Jobs {
		name := strconv.FormatInt(j.ID, 10)
		g.put("logs/"+name+".txt", []byte(s.logs[j.ID]))
		list := samples[j.ID]
		if list == nil {
			list = []model.Sample{}
		}
		g.value("samples/"+name+".json", list)
	}
}

func (g *writer) tests(base string, s *simRun, ask []string) {
	rec, err := g.w.E2EReport(context.Background(), s.run, nil)
	if err != nil && g.err == nil {
		g.err = err
	}
	for _, r := range rec.Runs {
		if r.Run.Framework != model.E2EPlaywright {
			continue
		}
		for _, t := range r.Tests {
			g.json(base+"run/e2e/test/"+t.Test.ID+".json", g.get("run/e2e/test", append(slices.Clone(ask), "test", t.Test.ID)...))
		}
	}
}

func (g *writer) pulls(r *simRepo) {
	for _, p := range r.pulls() {
		n := strconv.Itoa(p.number)
		ask := []string{"repo", r.full, "number", n}
		g.json("pr/"+n+".json", g.get("pr", ask...))
		if _, ok := g.w.authored[p.number]; ok {
			continue
		}
		g.json("pr/context-"+n+".json", g.get("pr/context", ask...))
		g.json("pr/files-"+n+".json", g.get("pr/files", ask...))
		if p.branch == savedCard && r.spec.name == shopName {
			g.json("pr/e2e-"+n+".json", g.get("pr/e2e", ask...))
			g.json("pr/runs-"+n+".json", g.get("pr/runs", ask...))
		} else {
			g.value("pr/e2e-"+n+".json", map[string]any{"repo": r.full, "number": p.number, "sha": r.headOf(p), "runs": []any{}, "reading": 0, "looking": 0, "not_read": 0})
		}
		g.value("pr/interface-"+n+".json", model.UIPull{Repo: r.full, Number: p.number, SHA: r.headOf(p), Runs: []model.UIPullRun{}})
	}
}
