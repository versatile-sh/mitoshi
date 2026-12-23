package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"regexp"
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
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/store"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

var slowSchemes atomic.Int64

type slowGitHub struct {
	base  string
	takes time.Duration
	pages int
	began time.Time
	gone  chan struct{}

	mu    sync.Mutex
	asked map[string]int
}

func newSlowGitHub(takes time.Duration, pages int) *slowGitHub {
	scheme := fmt.Sprintf("slowhub%d", slowSchemes.Add(1))
	g := &slowGitHub{base: scheme + "://api", takes: takes, pages: pages, began: time.Now().UTC(), gone: make(chan struct{}), asked: map[string]int{}}
	http.DefaultTransport.(*http.Transport).RegisterProtocol(scheme, g)
	return g
}

func (g *slowGitHub) take(d time.Duration) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.takes = d
}

func (g *slowGitHub) answered() map[string]int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return maps.Clone(g.asked)
}

func (g *slowGitHub) RoundTrip(r *http.Request) (*http.Response, error) {
	query := []byte{}
	if r.Body != nil {
		query, _ = io.ReadAll(r.Body)
		_ = r.Body.Close()
	}
	g.mu.Lock()
	takes := g.takes
	g.mu.Unlock()
	select {
	case <-time.After(takes):
	case <-g.gone:
		return nil, io.ErrUnexpectedEOF
	case <-r.Context().Done():
		return nil, r.Context().Err()
	}
	g.mu.Lock()
	g.asked[r.URL.RequestURI()+string(query)]++
	g.mu.Unlock()
	h, status := http.Header{}, http.StatusOK
	body, found := pageBody(r.URL.Path, string(query), "Before", false, g.began.Add(-3*time.Hour))
	if r.URL.Path == "/repos/o/r/actions/runs" && g.pages > 0 {
		body = g.list(r, h)
	}
	if !found {
		status, body = http.StatusNotFound, []byte(`{"message":"Not Found"}`)
	}
	return &http.Response{StatusCode: status, Header: h, Body: io.NopCloser(bytes.NewReader(body)), Request: r, ProtoMajor: 1, ProtoMinor: 1}, nil
}

func (g *slowGitHub) list(r *http.Request, h http.Header) []byte {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	page = max(page, 1)
	per, _ := strconv.Atoi(q.Get("per_page"))
	total := g.pages * 100
	most := total
	if q.Get("created") != "" {
		most = min(total, 1000)
	}
	runs := []any{}
	for i := (page - 1) * per; i < min(page*per, most); i++ {
		at := g.began.Add(-time.Duration(i+1) * 14 * time.Minute)
		runs = append(runs, map[string]any{
			"id": 100000 - i, "name": "ci", "path": ".github/workflows/ci.yml", "workflow_id": 7, "head_branch": "main", "head_sha": pageSHA, "event": "push",
			"status": "completed", "conclusion": "success", "run_attempt": 1, "run_number": total - i, "created_at": at, "run_started_at": at, "updated_at": at.Add(5 * time.Minute),
			"html_url": "https://github.test/o/r/actions/runs/" + strconv.Itoa(100000-i),
		})
	}
	if page*per < most {
		q.Set("page", strconv.Itoa(page+1))
		h.Set("Link", "<"+r.URL.Path+"?"+q.Encode()+`>; rel="next"`)
	}
	raw, _ := json.Marshal(map[string]any{"total_count": min(total, most), "workflow_runs": runs})
	return raw
}

func overSlowGitHub(t *testing.T, g *slowGitHub) (h http.Handler, stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	st, err := store.Open("memory")
	if err != nil {
		t.Fatal(err)
	}
	cache, _ := st.(model.Cache)
	board := trail.New(time.Now)
	client := github.NewClient("token", g.base)
	client.SetCache(cache)
	client.Bind(ctx)
	client.OnChecked(board.Checked)
	src := github.NewDiagSource(github.NewSource(client), client, nil)
	eng := engine.New(src, sampler.GitHubSamples(client))
	eng.Store = st
	poller := live.New(live.Options{
		OnDemand: func(string) bool { return true }, Repos: []string{"o/r"}, Source: src, Engine: eng, Fast: 5 * time.Second, Slow: time.Minute,
		Cache: cache, ClientCounted: true, OnChecked: board.Checked, Looks: live.NewLooks(),
	})
	client.OnRead(poller.Read)
	srv := New(Deps{
		Hub: poller, Store: st, Source: src, Samples: sampler.GitHubSamples(client), UI: testUI, PRs: github.NewPRSource(client), Workflows: src, Facts: cache, Answers: board, Outdated: client.Outdated,
	}, Options{Mode: core.ModeLocal, Repos: []string{"o/r"}})
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = poller.Run(ctx)
	}()
	return srv.Handler(), func() {
		close(g.gone)
		cancel()
		<-done
		time.Sleep(time.Hour)
		_ = st.Close()
	}
}

const newestRuns = "/repos/o/r/actions/runs?per_page=30"

type slowPage struct{ path, unfinished string }

func slowPages() []slowPage {
	unfinished := map[string]string{
		"/api/overview": `"pending"`, "/api/runs": `[]`, "/api/run/graph": `"nodes"`, "/api/prs/page": `"neutral"`, "/api/pr/e2e": `"looking":1`,
		"/api/run": `"diagnosis"`, "/api/run/analysis": `"diagnosis"`,
	}
	var out []slowPage
	for _, p := range localPages {
		path, _, _ := strings.Cut(p.path, "?")
		out = append(out, slowPage{p.path, unfinished[path]})
	}
	for _, path := range []string{"tests", "analysis", "cache"} {
		out = append(out, slowPage{"/api/run/" + path + "?repo=o/r&id=100&attempt=1", unfinished["/api/run/"+path]})
	}
	for _, path := range []string{"trends/fleet", "cost/month", "cost/window", "delivery", "tuning", "tuning/storage", "tuning/runners"} {
		out = append(out, slowPage{"/api/" + path + "?repo=o/r", `"pending":`})
	}
	return append(out, slowPage{"/api/trends?repo=o/r&workflow=ci.yml", ""})
}

var (
	ownTime   = regexp.MustCompile(`^\d{4}-\d\d-\d\dT`)
	ownClocks = map[string]bool{"rev": true, "reading": true, "at": true, "since": true, "until": true}
)

func saysOf(body []byte) map[string]string {
	out := map[string]string{}
	var walk func(v any, at string)
	walk = func(v any, at string) {
		switch v := v.(type) {
		case map[string]any:
			for k, x := range v {
				if !ownClocks[k] {
					walk(x, at+"."+k)
				}
			}
		case []any:
			out[at+"[]"] = strconv.Itoa(len(v))
			for i, x := range v {
				walk(x, at+"["+strconv.Itoa(i)+"]")
			}
		case string:
			if !ownTime.MatchString(v) {
				out[at] = v
			}
		default:
			out[at] = fmt.Sprint(v)
		}
	}
	var v any
	if json.Unmarshal(body, &v) != nil {
		return map[string]string{"": string(body)}
	}
	walk(v, "")
	return out
}

func differs(got, want map[string]string) (out []string) {
	for k, v := range want {
		if w, ok := got[k]; !ok || w != v {
			out = append(out, fmt.Sprintf("%s is %q, want %q", k, w, v))
		}
	}
	for k, v := range got {
		if _, ok := want[k]; !ok {
			out = append(out, fmt.Sprintf("%s is %q, want nothing", k, v))
		}
	}
	slices.Sort(out)
	return out[:min(len(out), 5)]
}

type visit struct {
	last    map[string]string
	refused int
	longest time.Duration
	asked   map[string]int
}

func visitOver(t *testing.T, takes time.Duration, p slowPage, whole *visit) (v visit) {
	t.Helper()
	path, tries := p.path, 12
	if whole != nil {
		tries = 100
	}
	synctest.Test(t, func(t *testing.T) {
		g := newSlowGitHub(takes, 60)
		h, stop := overSlowGitHub(t, g)
		defer stop()
		for range tries {
			start, wait := time.Now(), 2*time.Second
			rec := do(h, http.MethodGet, path, nil)
			v.longest = max(v.longest, time.Since(start))
			if rec.Code == http.StatusGatewayTimeout {
				var p model.Problem
				if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil || p.Code != model.CodeTimedOut || p.RetryAfterS <= 0 {
					t.Fatalf("%s: refused with %s, which says no time to ask again", path, rec.Body)
				}
				wait = time.Duration(p.RetryAfterS) * time.Second
				v.refused++
			}
			v.last = saysOf(rec.Body.Bytes())
			if whole != nil && rec.Code == http.StatusOK {
				missing := differs(v.last, whole.last)
				if len(missing) == 0 {
					break
				}
				if p.unfinished == "" || !strings.Contains(rec.Body.String(), p.unfinished) {
					t.Errorf("%s with %s for each request to GitHub does not say that it holds less than the whole: %s", path, takes, strings.Join(missing, "; "))
				}
			}
			time.Sleep(wait)
		}
		v.asked = g.answered()
	})
	return v
}

func TestEveryPageEndsWithTheWholeOverASlowGitHub(t *testing.T) {
	for _, p := range slowPages() {
		whole := visitOver(t, time.Millisecond, p, nil)
		for _, tc := range []struct {
			takes          time.Duration
			refused, again int
		}{{time.Second, 0, 0}, {10 * time.Second, 2, 1}} {
			got := visitOver(t, tc.takes, p, &whole)
			if d := differs(got.last, whole.last); len(d) > 0 {
				t.Errorf("%s with %s for each request to GitHub stays without the whole: %s", p.path, tc.takes, strings.Join(d, "; "))
			}
			if got.refused > tc.refused || got.longest > httpx.RequestPatience {
				t.Errorf("%s with %s for each request to GitHub: refused %d times and waited %s, want at most %d and %s", p.path, tc.takes, got.refused, got.longest, tc.refused, httpx.RequestPatience)
			}
			delete(got.asked, newestRuns)
			for address, n := range got.asked {
				if n > max(whole.asked[address], 1)+tc.again {
					t.Errorf("%s with %s for each request to GitHub asked %d times for %s, want %d", p.path, tc.takes, n, address, max(whole.asked[address], 1)+tc.again)
				}
			}
		}
	}
}

func TestAStatisticThatGitHubGaveNoAnswerForSaysWhenItIsReadAgain(t *testing.T) {
	for _, path := range []string{"trends/fleet", "cost/window", "cost/month", "delivery", "tuning", "tuning/runners", "queue", "queue/plan"} {
		t.Run(path, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				g := newSlowGitHub(40*time.Second, 3)
				h, stop := overSlowGitHub(t, g)
				defer stop()
				read := func() model.ReadState {
					t.Helper()
					for {
						rec := do(h, http.MethodGet, "/api/"+path+"?repo=o/r", nil)
						var body struct {
							Reads model.ReadState `json:"reads"`
						}
						if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != http.StatusOK {
							t.Fatalf("status %d: %s", rec.Code, rec.Body)
						}
						if body.Reads.Pending == 0 {
							return body.Reads
						}
						time.Sleep(2 * time.Second)
					}
				}
				got := read()
				if got.Unavailable != 1 || got.RetryAfterS <= 0 || got.RetryAfterS > 60 || !strings.HasPrefix(got.Reason, "GitHub did not answer in time") {
					t.Fatalf("without an answer = %+v, want the reason and when it is tried again", got)
				}
				g.take(100 * time.Millisecond)
				time.Sleep(time.Duration(got.RetryAfterS) * time.Second)
				if got = read(); got.Read != 1 || got.Unavailable != 0 || got.RetryAfterS != 0 || got.Reason != "" {
					t.Errorf("after the named time = %+v, want the whole", got)
				}
			})
		})
	}
}
