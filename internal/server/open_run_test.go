package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/engine"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/live"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/sampler"
	"github.com/versatile-sh/mitoshi/internal/server/answers"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/store"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

type clockedJob struct {
	from, till time.Duration
	steps      int
	fails      bool
}

type clockedGitHub struct {
	base  string
	began time.Time
	jobs  []clockedJob
	twin  bool

	mu      sync.Mutex
	asked   map[string]int
	counted map[string]int
	early   []string
	where   map[string]int
}

var clockedSchemes atomic.Int64

const (
	openRun = 100
	twinRun = 101
)

func newClockedGitHub(s scene) *clockedGitHub {
	g := &clockedGitHub{began: time.Now().Add(s.pushed), jobs: s.jobs, twin: s.followed == twinRun, asked: map[string]int{}, counted: map[string]int{}, where: map[string]int{}}
	scheme := fmt.Sprintf("clocked%d", clockedSchemes.Add(1))
	http.DefaultTransport.(*http.Transport).RegisterProtocol(scheme, g)
	g.base = scheme + "://api"
	return g
}

func (g *clockedGitHub) lasts() (longest time.Duration) {
	for _, j := range g.jobs {
		longest = max(longest, j.till)
	}
	return longest + 5*time.Second
}

func (g *clockedGitHub) RoundTrip(req *http.Request) (*http.Response, error) {
	time.Sleep(300 * time.Millisecond)
	kind, now := "other", time.Now()
	for _, k := range requestKinds {
		if kind == "other" && k.path.MatchString(req.URL.Path) {
			kind = k.name
		}
	}
	body, status := g.answer(kind, req.URL.Path, now.Sub(g.began))
	tag := fmt.Sprintf(`"%x"`, sha256.Sum256(body))
	if status == http.StatusOK && req.Header.Get("If-None-Match") == tag {
		body, status = nil, http.StatusNotModified
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.asked[kind]++
	if status != http.StatusNotModified {
		g.counted[kind]++
		g.where[req.URL.String()]++
	}
	if (kind == "job log" || kind == "artifact list") && now.Sub(g.began) < g.lasts() {
		g.early = append(g.early, req.URL.Path)
	}
	head := http.Header{"Etag": {tag}, "Content-Type": {"application/json"}, "X-Ratelimit-Limit": {"5000"}, "X-Ratelimit-Remaining": {"4000"}, "X-Ratelimit-Reset": {strconv.FormatInt(now.Add(time.Hour).Unix(), 10)}}
	return &http.Response{StatusCode: status, Status: http.StatusText(status), Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1, Header: head, Body: io.NopCloser(bytes.NewReader(body)), ContentLength: int64(len(body)), Request: req}, nil
}

func (g *clockedGitHub) answer(kind, path string, at time.Duration) ([]byte, int) {
	type obj = map[string]any
	id, first, sha := openRun, 11, pageSHA
	if strings.Contains(path, fmt.Sprint("/runs/", twinRun)) {
		id, first, sha = twinRun, 1011, strings.Repeat("e", len(pageSHA))
	}
	jobs, checks, uploads := []any{}, []any{}, []any{}
	failed, pushed := false, g.jobs
	if at < 0 {
		pushed = nil
	}
	for i, j := range pushed {
		job := obj{"id": first + i, "run_id": id, "run_attempt": 1, "name": fmt.Sprintf("test (%d)", i), "status": "queued", "created_at": g.began}
		took, steps := j.till-j.from, []any{}
		for s := range j.steps {
			from, till := j.from+took*time.Duration(s)/time.Duration(j.steps), j.from+took*time.Duration(s+1)/time.Duration(j.steps)
			step := obj{"number": s + 1, "name": fmt.Sprintf("step %d", s), "status": "queued"}
			if at >= from {
				step["status"], step["started_at"] = "in_progress", g.began.Add(from)
			}
			if at >= till {
				step["status"], step["conclusion"], step["completed_at"] = "completed", "success", g.began.Add(till)
			}
			steps = append(steps, step)
		}
		if at >= j.from {
			job["status"], job["started_at"], job["steps"] = "in_progress", g.began.Add(j.from), steps
		}
		if at >= j.till {
			job["status"], job["conclusion"], job["completed_at"] = "completed", "success", g.began.Add(j.till)
			if j.fails {
				job["conclusion"], failed = "failure", true
			}
			uploads = append(uploads, obj{"id": 500 + i, "name": fmt.Sprintf("coverage-%d", i), "size_in_bytes": 10, "created_at": g.began.Add(j.till), "expires_at": g.began.Add(24 * time.Hour)})
		}
		jobs = append(jobs, job)
		checks = append(checks, obj{"id": first + i, "name": job["name"], "status": job["status"], "conclusion": job["conclusion"], "details_url": fmt.Sprintf("https://github.test/o/r/actions/runs/%d/job/%d", id, first+i), "app": obj{"slug": "github-actions"}})
	}
	run := obj{
		"id": id, "name": "ci", "display_title": "one", "path": ".github/workflows/ci.yml", "workflow_id": 7, "head_branch": "main", "head_sha": sha, "event": "push",
		"status": "in_progress", "run_attempt": 1, "run_number": id - 91, "created_at": g.began, "run_started_at": g.began, "updated_at": g.began, "html_url": fmt.Sprint("https://github.test/o/r/actions/runs/", id),
	}
	if at >= g.lasts() {
		run["status"], run["conclusion"], run["updated_at"] = "completed", "success", g.began.Add(g.lasts())
		if failed {
			run["conclusion"] = "failure"
		}
	}
	var out any = obj{"full_name": "o/r", "default_branch": "main", "total_count": 1}
	switch kind {
	case "run list":
		runs := []any{run}
		if g.twin {
			other := maps.Clone(run)
			other["id"], other["run_number"], other["head_sha"] = twinRun, twinRun-91, strings.Repeat("e", len(pageSHA))
			runs = append(runs, other)
		}
		if at < 0 {
			runs = []any{}
		}
		out = obj{"total_count": len(runs), "workflow_runs": runs}
	case "workflow runs":
		out = obj{"total_count": 0, "workflow_runs": []any{}}
	case "graphql":
		out = obj{"data": obj{"repository": obj{"pullRequest": obj{"mergeable": "MERGEABLE", "mergeStateStatus": "CLEAN", "createdAt": g.began}}}}
	case "pull request":
		out = obj{"number": 7, "title": "one", "state": "open", "updated_at": g.began, "head": obj{"ref": "main", "sha": pageSHA, "repo": obj{"full_name": "o/r"}}, "base": obj{"ref": "main"}}
	case "workflow file":
		file := "on: push\njobs:\n  test:\n    runs-on: ubuntu-latest\n    strategy:\n      matrix:\n        shard: [0, 1]\n    steps:\n      - run: go test ./...\n"
		out = obj{"type": "file", "encoding": "base64", "content": base64.StdEncoding.EncodeToString([]byte(file))}
	case "run":
		out = run
	case "jobs":
		out = obj{"total_count": len(jobs), "jobs": jobs}
	case "annotations":
		out = []any{}
	case "artifact list":
		out = obj{"total_count": len(uploads), "artifacts": uploads}
	case "check runs":
		out = obj{"total_count": len(checks), "check_runs": checks}
	case "job log":
		var job int
		_, _ = fmt.Sscanf(path[strings.Index(path, "/jobs/"):], "/jobs/%d/logs", &job)
		if at < g.jobs[job%1000-11].till+2*time.Second {
			return []byte(`{"message":"Not Found"}`), http.StatusNotFound
		}
		return []byte("2026-12-20T10:00:00.0000000Z --- FAIL: TestCheckout (0.01s)\n2026-12-20T10:00:01.0000000Z FAIL\n"), http.StatusOK
	}
	raw, _ := json.Marshal(out)
	return raw, http.StatusOK
}

func (g *clockedGitHub) counts() (asked, counted map[string]int, early []string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return maps.Clone(g.asked), maps.Clone(g.counted), slices.Clone(g.early)
}

func (g *clockedGitHub) forget() {
	g.mu.Lock()
	defer g.mu.Unlock()
	clear(g.asked)
	clear(g.counted)
	clear(g.where)
}

func sum(counts map[string]int) (n int) {
	for _, c := range counts {
		n += c
	}
	return n
}

type sentEvents struct {
	header http.Header
	rest   []byte
	take   func(data []byte)
}

func (w *sentEvents) Header() http.Header { return w.header }
func (w *sentEvents) WriteHeader(int)     {}
func (w *sentEvents) Flush()              {}

func (w *sentEvents) Write(b []byte) (int, error) {
	w.rest = append(w.rest, b...)
	for {
		line, rest, ok := bytes.Cut(w.rest, []byte("\n"))
		if !ok {
			return len(b), nil
		}
		w.rest = rest
		if data, ok := bytes.CutPrefix(line, []byte("data: ")); ok {
			w.take(data)
		}
	}
}

type drawing struct {
	jobs map[int64]model.Status
	over bool
}

type pageKind struct {
	look, menu, stream string
	reads, early       []string
	draws              func(answer []byte) (drawing, error)
	stays              bool
}

const menuLook = "/api/refresh?repo=o/r&look=0"

var runPage = pageKind{
	look: "/api/refresh?repo=o/r&id=100&attempt=1", menu: menuLook, stream: "/api/stream?repo=o/r&id=100&attempt=1",
	reads: []string{
		"/api/run?repo=o/r&id=100&attempt=1", "/api/run/attempts?repo=o/r&id=100", "/api/run/diagnosis?repo=o/r&id=100&attempt=1", "/api/run/annotations?repo=o/r&id=100&attempt=1",
		"/api/runs?repo=o/r&limit=50", "/api/overview?since=24h", "/api/sync",
	},
	early: []string{
		"/api/run/graph?repo=o/r&id=100&attempt=1", "/api/run/workflow?repo=o/r&id=100&attempt=1", "/api/run/tests?repo=o/r&id=100&attempt=1", "/api/run/cache?repo=o/r&id=100&attempt=1",
	},
	draws: func(answer []byte) (drawing, error) {
		var v model.RunView
		err := json.Unmarshal(answer, &v)
		d := drawing{jobs: map[int64]model.Status{}, over: v.Run.Status == model.StatusCompleted}
		for _, j := range v.Run.Jobs {
			d.jobs[j.ID] = j.Status
		}
		return d, err
	},
}

type pageOnScreen struct {
	pageKind
	t     *testing.T
	h     http.Handler
	began time.Time
	shows map[string]string

	mu     sync.Mutex
	asked  map[string]int
	told   map[string]bool
	readAt map[string]time.Time
	drawn  map[string]time.Duration
	over   bool
}

func openOnScreen(ctx context.Context, t *testing.T, h http.Handler, began time.Time, kind pageKind) *pageOnScreen {
	t.Helper()
	p := &pageOnScreen{pageKind: kind, t: t, h: h, began: began, shows: map[string]string{}, asked: map[string]int{}, told: map[string]bool{}, readAt: map[string]time.Time{}, drawn: map[string]time.Duration{}}
	var all sync.WaitGroup
	for _, address := range kind.reads {
		p.shows[strings.TrimPrefix(address, "/api/")] = address
		all.Go(func() { p.read(address, "") })
	}
	all.Wait()
	for _, address := range kind.early {
		p.shows[strings.TrimPrefix(address, "/api/")] = address
	}
	for _, address := range kind.early {
		go p.read(address, answers.Ahead)
	}
	go p.listen(ctx)
	go p.check(ctx, kind.look)
	if kind.menu != "" {
		go p.check(ctx, kind.menu)
	}
	return p
}

func (p *pageOnScreen) read(address, how string) {
	path, _, _ := strings.Cut(address, "?")
	p.mu.Lock()
	p.asked[path]++
	p.readAt[address] = time.Now()
	p.mu.Unlock()
	rec := do(p.h, http.MethodGet, address, func(r *http.Request) {
		if how != "" {
			r.Header.Set(answers.Header, how)
		}
	})
	if how == answers.Ahead && rec.Code == http.StatusNoContent {
		p.mu.Lock()
		delete(p.shows, strings.TrimPrefix(address, "/api/"))
		p.mu.Unlock()
		return
	}
	if rec.Code != http.StatusOK {
		p.t.Errorf("%s = %d %s", address, rec.Code, rec.Body)
	}
	if address == p.reads[0] {
		p.draw(rec.Body.Bytes())
	}
}

func (p *pageOnScreen) draw(answer []byte) {
	d, err := p.draws(answer)
	if err != nil {
		p.t.Error(err)
	}
	at := time.Since(p.began)
	p.mu.Lock()
	defer p.mu.Unlock()
	first := func(what string) {
		if _, seen := p.drawn[what]; !seen {
			p.drawn[what] = at
		}
	}
	for id, status := range d.jobs {
		if status != model.StatusQueued {
			first(fmt.Sprintf("start %d", id))
		}
		if status == model.StatusCompleted {
			first(fmt.Sprintf("end %d", id))
		}
	}
	if d.over {
		first("run")
	}
	p.over = d.over
}

func (p *pageOnScreen) listen(ctx context.Context) {
	w := &sentEvents{header: http.Header{}, take: func(data []byte) {
		var e struct {
			Type string
			Data json.RawMessage
		}
		var told answers.Told
		if json.Unmarshal(data, &e) != nil {
			p.t.Errorf("event %s", data)
		}
		switch e.Type {
		case model.EventRunView, model.EventRunCompleted:
			p.draw(e.Data)
		case model.EventAnswer:
			if json.Unmarshal(e.Data, &told) == nil && told.Changed {
				p.hear(told.Path)
			}
		}
	}}
	p.h.ServeHTTP(w, httptest.NewRequestWithContext(ctx, http.MethodGet, p.stream, nil))
}

func (p *pageOnScreen) hear(path string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	address := p.shows[path]
	if address == "" || strings.HasPrefix(path, "run?") {
		return
	}
	if len(p.told) == 0 {
		time.AfterFunc(300*time.Millisecond, func() {
			p.mu.Lock()
			told := p.told
			p.told = map[string]bool{}
			p.mu.Unlock()
			for address := range told {
				how := answers.Held
				if slices.Contains(p.early, address) {
					how = answers.Ahead
				}
				go p.read(address, how)
			}
		})
	}
	p.told[address] = true
}

func (p *pageOnScreen) check(ctx context.Context, look string) {
	for ctx.Err() == nil {
		p.mu.Lock()
		p.asked["a check"]++
		p.mu.Unlock()
		rec := do(p.h, http.MethodPost, look, nil)
		var fresh []model.RepoSync
		if err := json.Unmarshal(rec.Body.Bytes(), &fresh); err != nil || len(fresh) != 1 || fresh[0].NextS < 1 {
			p.t.Errorf("a check answers %d %s", rec.Code, rec.Body)
			return
		}
		next := time.Duration(fresh[0].NextS * float64(time.Second))
		p.mu.Lock()
		over := p.over && (!p.stays || look == p.menu)
		for address, at := range p.readAt {
			if look == p.look && !slices.Contains(p.early, address) && time.Since(at) >= max(time.Minute, 6*next) {
				go p.read(address, "")
			}
		}
		p.mu.Unlock()
		if over {
			return
		}
		select {
		case <-ctx.Done():
		case <-time.After(next):
		}
	}
}

func (p *pageOnScreen) calls() map[string]int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return maps.Clone(p.asked)
}

func (p *pageOnScreen) endAfter(g *clockedGitHub) time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	at, seen := p.drawn["run"]
	if !seen {
		p.t.Error("the end of the run was never shown")
	}
	return at - g.lasts()
}

func (p *pageOnScreen) delays(g *clockedGitHub, what string, of func(clockedJob) time.Duration) (all []time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i, j := range g.jobs {
		at, seen := p.drawn[fmt.Sprintf("%s %d", what, 11+i)]
		if !seen {
			p.t.Errorf("job %d never showed its %s", i, what)
		}
		all = append(all, at-of(j))
	}
	slices.Sort(all)
	return all
}

type watching struct {
	handler http.Handler
	hub     *clockedGitHub
	page    *pageOnScreen
	pages   []*pageOnScreen
	asked   map[string]int
	counted map[string]int
	early   []string
}

func watchRun(t *testing.T, jobs []clockedJob, page *pageKind, follow bool, check func(w watching)) {
	t.Helper()
	var pages []pageKind
	if page != nil {
		pages = append(pages, *page)
	}
	followed := 0
	if follow {
		followed = openRun
	}
	watchRuns(t, scene{jobs: jobs, pages: pages, followed: followed}, check)
}

type scene struct {
	jobs     []clockedJob
	pages    []pageKind
	followed int
	pushed   time.Duration
}

func watchRuns(t *testing.T, sc scene, check func(w watching)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancel(t.Context())
		g := newClockedGitHub(sc)
		st, err := store.Open("memory")
		if err != nil {
			t.Fatal(err)
		}
		client, gov, board := github.NewClient("tok", g.base), github.NewGovernor(50, nil), trail.New(time.Now)
		client.SetGovernor(gov)
		client.SetCache(st.(model.Cache))
		client.Bind(ctx)
		client.OnChecked(board.Checked)
		src := github.NewDiagSource(github.NewSource(client), client, nil)
		eng := engine.New(src, sampler.GitHubSamples(client))
		eng.Store = st
		p := live.New(live.Options{Repos: []string{"o/r"}, Source: src, Engine: eng, Budget: gov, OnDemand: func(string) bool { return true }, ClientCounted: true, OnChecked: board.Checked, Heard: client.Heard})
		client.OnRead(p.Read)
		follows := newFollows(followParts{store: st, hub: p, budget: gov, zone: time.UTC})
		var all sync.WaitGroup
		all.Go(func() { _ = p.Run(ctx) })
		all.Go(func() { follows.Run(ctx) })
		client.Knows(p.CommitRuns)
		s := New(Deps{Hub: p, UI: testUI, Store: st, Source: src, Workflows: src, PRs: github.NewPRSource(client), Samples: sampler.GitHubSamples(client), Answers: board, Outdated: client.Outdated, Heard: client.Heard, Follows: follows}, Options{Mode: core.ModeLocal, Repos: []string{"o/r"}})
		t.Cleanup(func() { stop(); all.Wait(); time.Sleep(time.Minute) })
		synctest.Wait()

		w := watching{handler: s.Handler(), hub: g}
		for _, page := range sc.pages {
			w.pages = append(w.pages, openOnScreen(ctx, t, s.Handler(), g.began, page))
			w.page = w.pages[0]
		}
		if sc.followed != 0 {
			if rec := send(s.Handler(), http.MethodPost, followsURL, fmt.Sprintf(`{"repo":"o/r","id":%d}`, sc.followed)); rec.Code != http.StatusOK {
				t.Fatalf("follow: %d %s", rec.Code, rec.Body)
			}
		}
		time.Sleep(time.Until(g.began.Add(g.lasts() + 3*time.Minute)))
		synctest.Wait()
		w.asked, w.counted, w.early = g.counts()
		check(w)
	})
}

func halfAnHour() (jobs []clockedJob) {
	for i := range 28 {
		from := time.Duration(i%4)*7*time.Second + time.Duration(i/7)*4*time.Minute
		jobs = append(jobs, clockedJob{from: from, till: from + 3*time.Minute + time.Duration(i*i%17)*51*time.Second, steps: 8, fails: i == 20})
	}
	return jobs
}

func TestAnOpenRunOfHalfAnHourAsksOnlyForWhatChanged(t *testing.T) {
	watchRun(t, halfAnHour(), &runPage, true, func(w watching) {
		calls := w.page.calls()
		t.Logf("%v, %d jobs: %d requests %v, %d counted %v, the page asked the server %d times %v", w.hub.lasts(), len(w.hub.jobs), sum(w.asked), w.asked, sum(w.counted), w.counted, sum(calls), calls)
		starts := w.page.delays(w.hub, "start", func(j clockedJob) time.Duration { return j.from })
		ends := w.page.delays(w.hub, "end", func(j clockedJob) time.Duration { return j.till })
		run := w.page.endAfter(w.hub)
		t.Logf("a job starts %v / %v, a job ends %v / %v, the run ends %v", starts[len(starts)/2], starts[len(starts)-1], ends[len(ends)/2], ends[len(ends)-1], run)
		if most := max(starts[len(starts)-1], ends[len(ends)-1], run); most > 7*time.Second || starts[len(starts)/2] > 4*time.Second || ends[len(ends)/2] > 4*time.Second {
			t.Errorf("a change came %v late at most, want 7 s, and 4 s in the middle", most)
		}
		if slices.ContainsFunc(w.early, func(path string) bool { return strings.HasSuffix(path, "/artifacts") }) {
			t.Error("the artifacts were asked for before the run ended, and nobody looks at them")
		}
		for kind, most := range map[string]int{"jobs": 340, "run": 45, "check runs": 18, "annotations": 100, "artifact list": 2, "job log": 2, "run list": 33, "workflow runs": 1, "workflow file": 1} {
			if w.asked[kind] > most {
				t.Errorf("%d requests for %s, want at most %d", w.asked[kind], kind, most)
			}
		}
		if n := w.counted["run list"]; n > 4 {
			t.Errorf("the list of runs, looked at once a minute for the menu, was counted %d times", n)
		}
		if n := sum(w.counted); n > 235 {
			t.Errorf("%d counted requests, want at most 235", n)
		}
		if n := sum(calls); n > 680 {
			t.Errorf("the page asked the server %d times, want at most 680", n)
		}
		for _, path := range []string{"/api/run/annotations", "/api/run/diagnosis", "/api/run/tests", "/api/run/cache"} {
			if n, most := calls[path], len(w.hub.jobs)+20; n > most {
				t.Errorf("the page read %s %d times, want at most %d: when a job ends, and not when one starts or at each step", path, n, most)
			}
		}
		for _, path := range []string{"/api/run/graph", "/api/run/workflow"} {
			if n := calls[path]; n != 1 {
				t.Errorf("the page read %s %d times, want once: what the workflow file says does not change while the run goes on", path, n)
			}
		}
	})
}

func TestFollowingARunWithThePageClosedReadsNoLogAndNoArtifact(t *testing.T) {
	watchRun(t, halfAnHour(), nil, true, func(w watching) {
		t.Logf("%v, %d jobs: %d requests %v, %d counted %v", w.hub.lasts(), len(w.hub.jobs), sum(w.asked), w.asked, sum(w.counted), w.counted)
		if len(w.early) != 0 {
			t.Errorf("asked for %v before the run ended", w.early)
		}
		if n := w.asked["run"] + w.asked["jobs"]; n != sum(w.asked) || n > 170 {
			t.Errorf("asked %v, want the run and its jobs alone, 170 times at most", w.asked)
		}
	})
}

func TestACheckOfAQuietRunCostsNothing(t *testing.T) {
	jobs := []clockedJob{{from: 0, till: 40 * time.Minute, steps: 1}}
	watchRun(t, jobs, &runPage, false, func(w watching) {
		t.Logf("40 minutes: %d requests %v, %d counted %v", sum(w.asked), w.asked, sum(w.counted), w.counted)
		if n := w.counted["jobs"]; n > 3 || w.asked["jobs"] < 200 {
			t.Errorf("the jobs of a run in which nothing happened for 40 minutes were asked for %d times, %d of them counted; want 3 at most", w.asked["jobs"], n)
		}
		if calls := w.page.calls(); sum(calls) > 600 {
			t.Errorf("the page asked the server %v, want a check every 10 seconds and the rest once a minute", calls)
		}
	})
}
