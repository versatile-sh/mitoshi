package server

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/answers"
)

const heldControl = `{"format":"mitoshi.interface/1","tool":"playwright","spec":"a.spec.ts","project":"chromium","title":["pays"],"view":"/cart","viewport":[1280,720],"size":[1280,900],"elements":[{"role":"button","name":"Pay","box":[1,2,30,40],"used":true}]}`

func (g *pageGitHub) holds(more map[string][]byte) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.more = more
}

func (g *pageGitHub) forget() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.asked = nil
}

func (g *pageGitHub) askedBesides(start []string) []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	once := map[string]bool{}
	for _, path := range start {
		once[path] = true
	}
	return slices.DeleteFunc(slices.Clone(g.asked), func(path string) bool {
		fine := once[path]
		once[path] = false
		return fine
	})
}

func richRun(t *testing.T, ended time.Time) map[string][]byte {
	t.Helper()
	blob, err := os.ReadFile("../e2ereport/testdata/playwright/report-1.zip")
	if err != nil {
		t.Fatal(err)
	}
	const line = `{"schema":"vtc.run/1","id":"20261219T101010Z-ci","kind":"run","status":"passed","wall_ms":5,` +
		`"tests":[{"name":"ex/a.TestOne","package":"ex/a","outcome":"pass","ms":120}],"cache":{"units":2,"hits":1}}`
	artifacts := map[int][]byte{
		5: zipOf(t, map[string]string{"x.txt": "x"}),
		6: zipOf(t, map[string]string{"report-1.zip": string(blob), "mitoshi-interface/1.jsonl": heldControl}),
		7: zipOf(t, map[string]string{"mitoshi-samples.ndjson": "{}\n", "vtc/20261219T101010Z-ci/run.json": line}),
	}
	names := map[int]string{5: "coverage", 6: "playwright-1", 7: "mitoshi-samples-test-1"}
	var list []any
	out := map[string][]byte{}
	for _, id := range slices.Sorted(maps.Keys(artifacts)) {
		list = append(list, map[string]any{"id": id, "name": names[id], "size_in_bytes": len(artifacts[id]), "created_at": ended, "expires_at": ended.Add(720 * time.Hour)})
		out[fmt.Sprintf("/repos/o/r/actions/artifacts/%d/zip", id)] = artifacts[id]
	}
	all, err := json.Marshal(map[string]any{"total_count": len(list), "artifacts": list})
	if err != nil {
		t.Fatal(err)
	}
	out["/repos/o/r/actions/runs/100/artifacts"], out["/repos/o/r/actions/artifacts"] = all, all
	out["/repos/o/r/actions/cache/usage"] = []byte(`{"full_name":"o/r","active_caches_size_in_bytes":2048,"active_caches_count":1}`)
	out["/repos/o/r/actions/caches"] = []byte(`{"total_count":1,"actions_caches":[{"id":1,"ref":"refs/heads/main","key":"go-1","version":"v","size_in_bytes":2048,"created_at":"2026-12-20T10:00:00Z","last_accessed_at":"2026-12-20T10:00:00Z"}]}`)
	out["/repos/o/r/actions/runners"] = []byte(`{"total_count":0,"runners":[]}`)
	out["/repos/o/r/pulls"], out["/repos/o/r/deployments"] = []byte(`[]`), []byte(`[]`)
	out["/repos/o/r/commits/"+pageSHA+"/pulls"] = []byte(`[{"number":7,"state":"open","head":{"ref":"feat","sha":"` + pageSHA + `"},"base":{"ref":"main"}}]`)
	return out
}

type aheadPage struct {
	route, path  string
	at           string
	never, moves string
}

func aheadPages(of e2eIDs) []aheadPage {
	const run, merged = "?repo=o/r&id=100&attempt=1", "what was merged and deployed lives in the process that read it"
	film := run + "&test=" + of.filmed
	return []aheadPage{
		{route: "/api/config"}, {route: "/api/alerting"}, {route: "/api/alerting/recent"}, {route: "/api/sync"}, {route: "/api/setup"},
		{route: "/api/alerting/effect", path: "?repo=o/r"},
		{route: "/api/panel", path: "?panel=none"},
		{route: "/api/overview"}, {route: "/api/overview", path: "?since=7d"},
		{route: "/api/runs", path: "?repo=o/r"},
		{route: "/api/fleet/runs"}, {route: "/api/fleet/runs", path: "?since=7d&status=failed&q=ci"}, {route: "/api/fleet/options"},
		{route: "/api/run", path: run}, {route: "/api/run", path: "?repo=o/r&id=100"},
		{route: "/api/run/samples", path: run + "&job=11"},
		{route: "/api/run/tests", path: run},
		{route: "/api/run/e2e", path: run}, {route: "/api/run/e2e/tests", path: run}, {route: "/api/run/e2e/causes", path: run},
		{route: "/api/run/e2e/timeline", path: run}, {route: "/api/run/e2e/compare", path: run},
		{route: "/api/run/e2e/test", path: run + "&test=" + of.failed},
		{route: "/api/run/e2e/media", path: run + "&media=" + of.picture, never: "the pictures of a test live in the process that fetched them"},
		{route: "/api/run/e2e/replay", path: film}, {route: "/api/run/e2e/replay/page", path: film + "&n=1"},
		{route: "/api/run/e2e/replay/frame", path: film + "&n=1"}, {route: "/api/run/e2e/replay/source", path: film + "&n=1"},
		{route: "/api/run/interface", path: run}, {route: "/api/run/interface/view", path: run + "&view=%2Fcart"}, {route: "/api/run/a11y", path: run},
		{route: "/api/run/attempts", path: run},
		{route: "/api/run/analysis", path: run + "&format=markdown"},
		{route: "/api/run/logs", path: run + "&job=11"},
		{route: "/api/run/diagnosis", path: run},
		{route: "/api/run/cache", path: run},
		{route: "/api/run/workflow", path: run},
		{route: "/api/run/graph", path: run},
		{route: "/api/run/artifacts", path: run},
		{route: "/api/run/annotations", path: run},
		{route: "/api/trends", path: "?repo=o/r&workflow=ci"},
		{route: "/api/logs", path: "?query=checkout"}, {route: "/api/logs/around", path: run + "&job=11&line=1"},
		{route: "/api/findings"}, {route: "/api/failures"}, {route: "/api/stats"}, {route: "/api/queue"},
		{route: "/api/cost"}, {route: "/api/queue/plan"}, {route: "/api/tuning/runners"}, {route: "/api/tuning/whatif", path: "?repo=o/r&workflow=ci"},
		{route: "/api/tuning/storage", path: "?repo=o/r"}, {route: "/api/cost/window", never: merged}, {route: "/api/tuning", never: merged},
		{route: "/api/trends/fleet"}, {route: "/api/delivery", never: merged}, {route: "/api/cost/month"},
		{route: "/api/tests"}, {route: "/api/tests/timings", path: "?repo=o/r"}, {route: "/api/tests/profile", path: "?repo=o/r"},
		{route: "/api/tests/history", path: "?repo=o/r&pkg=ex/a&name=TestOne"},
		{route: "/api/e2e"}, {route: "/api/e2e/suites"}, {route: "/api/e2e/specs"}, {route: "/api/e2e/tests"}, {route: "/api/e2e/errors"},
		{route: "/api/e2e/history", path: "?repo=o/r&test=" + of.failed},
		{route: "/api/e2e/errors/tests", path: "?repo=o/r&error=" + of.failure},
		{route: "/api/interface", path: "?repo=o/r"},
		{route: "/api/flaky"}, {route: "/api/flaky/history", path: "?repo=o/r&suite=ex/a&name=TestOne"}, {route: "/api/flaky/quarantine", path: "?repo=o/r"},
		{route: "/api/prs", path: "?repo=o/r"}, {route: "/api/prs/page", path: "?repo=o/r"}, {route: "/api/prs/counts", path: "?repo=o/r"},
		{route: "/api/pr", path: "?repo=o/r&number=7"},
		{route: "/api/pr/files", path: "?repo=o/r&number=7&head=" + pageSHA, moves: "body.at"},
		{route: "/api/pr/context", path: "?repo=o/r&number=7"},
		{route: "/api/pr/runs", path: "?repo=o/r&number=7"},
		{route: "/api/pr/e2e", path: "?repo=o/r&number=7"},
		{route: "/api/pr/interface", path: "?repo=o/r&number=7"},
		{route: "/api/repo/workflows", path: "?repo=o/r"},
		{route: "/api/github/actions", path: "?repo=o/r"},
		{route: "/api/stream", path: "?repo=o/r", never: "a stream waits for what comes"},
		{route: "/api/follows"}, {route: "/api/retention"}, {route: "/api/settings", moves: "body.tokens.github body.data.caches"}, {route: "/api/settings/versions"}, {route: "/api/settings/cost"},
		{route: "/api/settings/orgs"}, {route: "/api/extensions"}, {route: "/api/integrations", moves: "body.sources"}, {route: "/api/integrations/webhooks"},
		{route: "/api/me/preferences"}, {route: "/api/dashboards"}, {route: "/api/dashboards/{id}", at: "/api/dashboards/releases"}, {route: "/api/github/budget"},
		{route: "/api/assistant/conversations"}, {route: "/api/assistant/conversations/{id}", at: "/api/assistant/conversations/none"},
		{route: "/badge/{owner}/{file}", at: "/badge/o/r.svg"}, {route: "/badge/"},
		{route: "/card/mitoshi.png"}, {route: "/card/run/{owner}/{repo}/{id}/{file}", at: "/card/run/o/r/100/1.png"}, {route: "/card/pr/{owner}/{repo}/{file}", at: "/card/pr/o/r/7.png"}, {route: "/card/repo/{owner}/{file}", at: "/card/repo/o/r.png"},
		{route: "/card/"}, {route: "/mcp"}, {route: "/healthz"}, {route: "/readyz"}, {route: "/metrics", moves: "line "},
		{route: "/demo/run/e2e/replay/"}, {route: "/"},
	}
}

func (p aheadPage) address() string { return cmp.Or(p.at, p.route) + p.path }

func everyLocalRead(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile("testdata/routes.golden")
	if err != nil {
		t.Fatal(err)
	}
	local, _, _ := strings.Cut(string(raw), "\n# server-auth\n")
	var out []string
	for line := range strings.Lines(local) {
		if route, read := strings.CutPrefix(strings.TrimSpace(line), "GET "); read {
			out = append(out, route)
		}
	}
	if len(out) < 80 {
		t.Fatalf("only %d routes", len(out))
	}
	return out
}

type e2eIDs struct{ failed, filmed, picture, failure string }

func browserIDs(t *testing.T, s *localServer) e2eIDs {
	t.Helper()
	const run = "?repo=o/r&id=100&attempt=1"
	var rep model.E2ERunReport
	readJSON(t, s, "/api/run/e2e"+run, &rep)
	var ids e2eIDs
	for _, r := range rep.Runs {
		for _, g := range r.FailureGroups {
			ids.failure = g.ID
		}
		for _, one := range r.Tests {
			var d model.E2ETestDetail
			readJSON(t, s, "/api/run/e2e/test"+run+"&test="+one.ID, &d)
			if one.Outcome == model.E2EFailed {
				ids.failed = one.ID
			}
			for _, a := range d.Attempts {
				for _, m := range a.Media {
					if m.Available && m.Kind == model.E2EMediaImage {
						ids.filmed, ids.picture = one.ID, m.ID
					}
				}
			}
		}
	}
	if ids.failed == "" || ids.filmed == "" || ids.failure == "" {
		t.Fatalf("the report has no failed test, no picture or no error: %+v", ids)
	}
	return ids
}

func readJSON(t *testing.T, s *localServer, path string, v any) {
	t.Helper()
	soon(t, path, func() bool {
		code, body := s.get(t, path, "")
		return code == http.StatusOK && json.Unmarshal([]byte(body), v) == nil
	})
}

func refused(code int, h http.Header, body string) bool {
	return code == http.StatusNoContent && h.Get(answers.HeldHeader) == "no" && body == "" && h.Get("Content-Type") == ""
}

func valuesOf(code int, body string) map[string]string {
	out := map[string]string{"code": strconv.Itoa(code)}
	var walk func(at string, v any)
	walk = func(at string, v any) {
		switch v := v.(type) {
		case map[string]any:
			out[at] = "object"
			for k, x := range v {
				walk(at+"."+k, x)
			}
		case []any:
			out[at] = strconv.Itoa(len(v)) + " entries"
			for i, x := range v {
				walk(at+"["+strconv.Itoa(i)+"]", x)
			}
		default:
			out[at] = fmt.Sprint(v)
		}
	}
	var v any
	if json.Unmarshal([]byte(body), &v) == nil {
		walk("body", v)
		return out
	}
	for i, line := range strings.Split(body, "\n") {
		out["line "+strconv.Itoa(i)] = line
	}
	return out
}

func (p aheadPage) otherThan(before, got, after map[string]string) string {
	all := maps.Clone(before)
	maps.Copy(all, got)
	maps.Copy(all, after)
	var out []string
	for _, at := range slices.Sorted(maps.Keys(all)) {
		moves := slices.ContainsFunc(strings.Fields(p.moves), func(part string) bool { return strings.HasPrefix(at, part) })
		if !moves && before[at] == after[at] && got[at] != before[at] {
			out = append(out, fmt.Sprintf("%s = %.80q, not %.80q", at, got[at], before[at]))
		}
	}
	return strings.Join(out[:min(len(out), 8)], "; ")
}

func untimed(values map[string]string) map[string]string {
	for at, v := range values {
		switch when, err := time.Parse(time.RFC3339, v); {
		case err == nil && !when.IsZero():
			values[at] = "a time"
		case strings.HasSuffix(at, ".rev"):
			delete(values, at)
		}
	}
	return values
}

func filesIn(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path)
		out[path] = string(raw)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func (s *localServer) quietly(t *testing.T, dir, when string, reads func()) {
	t.Helper()
	files, log := filesIn(t, dir), s.log()
	reads()
	if now := filesIn(t, dir); !maps.Equal(now, files) {
		t.Errorf("%s, reading ahead wrote to the store: %d files, %d before", when, len(now), len(files))
	}
	if now := strings.TrimPrefix(s.log(), log); now != "" {
		t.Errorf("%s, reading ahead logged %s", when, now)
	}
}

func TestARefusedReadAheadLeavesNothingBehind(t *testing.T) {
	ownFolders(t)
	gh := newPageGitHub(t)
	gh.holds(richRun(t, gh.ended))
	in := map[*localServer]string{}
	serve := func() *localServer {
		dir := t.TempDir()
		s := serveFor(t, gh.URL, dir)
		in[s] = dir
		return s
	}
	plain, after := serve(), serve()
	plain.refresh(t, "repo=o/r")
	pages := aheadPages(browserIDs(t, plain))
	for _, p := range pages {
		after.get(t, p.address(), answers.Ahead)
	}
	after.refresh(t, "repo=o/r")
	browserIDs(t, after)
	for _, p := range pages {
		if p.route == "/api/stream" || p.route == "/api/github/budget" {
			continue
		}
		read := func(s *localServer) map[string]string {
			code, body := s.get(t, p.address(), "")
			port := s.base[strings.LastIndexByte(s.base, ':')+1:]
			return untimed(valuesOf(code, strings.NewReplacer(in[s], "its folder", s.base, "its address", "ingest-token-"+port, "its token").Replace(body)))
		}
		other := "not read"
		for began := time.Now(); other != "" && time.Since(began) < 10*time.Second; time.Sleep(10 * time.Millisecond) {
			before := read(plain)
			got := read(after)
			other = p.otherThan(before, got, read(plain))
		}
		if other != "" {
			t.Errorf("%s, opened after it was read ahead, is another answer: %s", p.address(), other)
		}
	}
}

func withinOneDay(t *testing.T) {
	t.Helper()
	if left := time.Until(time.Now().UTC().Truncate(24 * time.Hour).Add(24 * time.Hour)); left < 2*time.Minute {
		t.Logf("waits %s for the end of the UTC day: the history of runs is asked by the day", left)
		time.Sleep(left)
	}
}

func TestAReadAheadIsAnsweredWholeByWhatIsHeldOrNotAtAll(t *testing.T) {
	withinOneDay(t)
	ownFolders(t)
	atStart := []string{"/user", "/rate_limit", "/repos/o/r", "/graphql"}
	gh, dir := newPageGitHub(t), t.TempDir()
	gh.holds(richRun(t, gh.ended))
	first := serveFor(t, gh.URL, dir)
	first.refresh(t, "repo=o/r")
	pages := aheadPages(browserIDs(t, first))
	for _, route := range everyLocalRead(t) {
		if !slices.ContainsFunc(pages, func(p aheadPage) bool { return p.route == route }) {
			t.Errorf("GET %s has no address in this test: a page may read it ahead", route)
		}
	}
	for _, p := range pages {
		if p.never == "" {
			soon(t, p.address()+" is held after it was opened", func() bool {
				first.get(t, p.address(), "")
				return !refused(first.answer(t, p.address(), answers.Ahead))
			})
		}
	}
	first.stop()

	anHourLater(t, dir)
	gh.block()
	gh.forget()
	again := serveFor(t, gh.URL, dir)
	cold := map[string]map[string]string{}
	again.quietly(t, dir, "with everything held", func() {
		for _, p := range pages {
			code, h, body := again.answer(t, p.address(), answers.Ahead)
			says := h.Get(answers.HeldHeader)
			if no := refused(code, h, body); no != (p.never != "") || no != (says != "") {
				t.Errorf("%s = %d, held %q, %.200s, want it %s", p.address(), code, says, body, map[bool]string{true: "whole", false: "refused: " + p.never}[p.never == ""])
			}
			cold[p.address()] = valuesOf(code, body)
		}
	})
	for _, p := range pages {
		if p.never != "" {
			continue
		}
		before := valuesOf(again.get(t, p.address(), answers.Held))
		warm := valuesOf(again.get(t, p.address(), answers.Ahead))
		after := valuesOf(again.get(t, p.address(), answers.Held))
		for name, got := range map[string]map[string]string{"after a restart": cold[p.address()], "once more": warm} {
			if other := p.otherThan(before, got, after); other != "" {
				t.Errorf("%s, read ahead %s, is another answer: %s", p.address(), name, other)
			}
		}
	}
	again.stop()
	if more := gh.askedBesides(atStart); len(more) > 0 {
		t.Errorf("with everything held GitHub was asked for %q", more)
	}

	nothing := t.TempDir()
	gh.forget()
	empty := serveFor(t, gh.URL, nothing)
	whole := map[aheadPage]map[string]string{}
	empty.quietly(t, nothing, "with nothing held", func() {
		for _, p := range pages {
			if code, h, body := empty.answer(t, p.address(), answers.Ahead); !refused(code, h, body) {
				whole[p] = valuesOf(code, body)
			}
		}
	})
	for p, got := range whole {
		before := valuesOf(empty.get(t, p.address(), answers.Held))
		if other := p.otherThan(before, got, valuesOf(empty.get(t, p.address(), answers.Held))); other != "" {
			t.Errorf("%s, read ahead with nothing held, is another answer: %s", p.address(), other)
		}
	}
	empty.stop()
	if more := gh.askedBesides(atStart); len(more) > 0 {
		t.Errorf("with nothing held GitHub was asked for %q", more)
	}
	t.Logf("%d of %d addresses are whole with nothing held", len(whole), len(pages))
}
