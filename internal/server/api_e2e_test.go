package server

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/e2ereport"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/store"
	"github.com/versatile-sh/mitoshi/internal/zipfetch"
)

const pngBytes = "\x89PNG\r\n\x1a\n0123456789"

type fakeBrowser struct {
	*fakeDiag
	zip     []byte
	gone    bool
	reports atomic.Int32
	opens   atomic.Int32
	expires *time.Time
}

func (f *fakeBrowser) E2EReport(_ context.Context, run model.Run, _ []string) (model.E2ERecord, error) {
	f.reports.Add(1)
	return browserRecord(run, model.E2EFailed, f.expires), nil
}

func (f *fakeBrowser) OpenArtifact(_ context.Context, _ string, id, _ int64) (model.ArtifactFile, error) {
	f.opens.Add(1)
	if f.gone || id != 9 {
		return nil, &github.APIError{Status: http.StatusGone, Message: "gone"}
	}
	return zipfetch.Bytes(f.zip), nil
}

func mediaID(n int) string { return fmt.Sprintf("%032x", n) }

var payID = e2ereport.TestID("playwright", "chromium", "e2e/pay.spec.ts", []string{"Pay", "card"})

func browserRecord(run model.Run, outcome model.E2EOutcome, expires *time.Time) model.E2ERecord {
	zero, took := 0, int64(100)
	test := func(project string, o model.E2EOutcome) model.E2ETest {
		titles := []string{"Pay", "card"}
		return model.E2ETest{ID: e2ereport.TestID("playwright", project, "e2e/pay.spec.ts", titles), Spec: "e2e/pay.spec.ts", Project: project, TitlePath: titles, Outcome: o, DurationMS: &took, Retries: &zero}
	}
	media := func(n int, kind, entry, inner string, size int64) model.E2EMedia {
		return model.E2EMedia{ID: mediaID(n), Kind: kind, Name: entry, Available: true, SizeBytes: size, ExpiresAt: expires, Loc: model.E2EMediaLoc{ArtifactID: 9, Entry: entry, Inner: inner}}
	}
	card, other := test("chromium", outcome), test("firefox", model.E2EPassed)
	failed := 0
	if outcome == model.E2EFailed {
		failed = 1
	}
	return model.E2ERecord{
		Ref: run.RunRef, Workflow: run.Workflow, SHA: run.SHA, At: run.CreatedAt, Coverage: []model.CoverageNote{},
		Runs: []model.E2ERunRecord{{
			Run: model.E2ERun{
				Framework: "playwright", Source: model.E2ESourcePlaywrightBlob, Unavailable: []string{}, Totals: model.E2ETotals{Tests: 2, Passed: 2 - failed, Failed: failed, Flaky: &zero},
				Projects: []model.E2EProject{{Name: "chromium"}, {Name: "firefox"}}, Specs: []model.E2ESpec{}, Tests: []model.E2ETest{card, other},
				FailureGroups: []model.E2EFailureGroup{{ID: "g", Rule: 3, Message: "secret text", Others: map[string]string{other.ID: "secret text of another"}, Count: 1, Tests: []string{card.ID}}},
			},
			Tests: []model.E2ETestRecord{
				{Test: card, Attempts: []model.E2EAttempt{{
					Status: "failed", Errors: []model.E2EError{{Message: "secret text"}}, Steps: []model.E2EStep{},
					Media: []model.E2EMedia{
						media(1, model.E2EMediaImage, "shot.png", "", 18), media(2, model.E2EMediaImage, "page.png", "", 30),
						media(3, model.E2EMediaTrace, "report-1.zip", "resources/trace.zip", 5), media(4, model.E2EMediaImage, "lies.png", "", 1),
						media(5, model.E2EMediaImage, "missing.png", "", 1), media(6, model.E2EMediaVideo, "big.webm", "", 200<<20),
					},
				}}},
				{Test: other, Attempts: []model.E2EAttempt{}},
			},
		}},
	}
}

func zipOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func newBrowserFake(t *testing.T) *fakeBrowser {
	t.Helper()
	return &fakeBrowser{fakeDiag: newDiagFake(), zip: zipOf(t, map[string]string{
		"shot.png": pngBytes, "page.png": "<html><script>alert(1)</script>", "lies.png": strings.Repeat("a", 11<<20),
		"report-1.zip": string(zipOf(t, map[string]string{"resources/trace.zip": "PK\x03\x04trace"})),
	})}
}

func browserServer(t *testing.T, fake *fakeBrowser, mutate func(*Server)) http.Handler {
	t.Helper()
	return diagServer(t, nil, func(s *Server) {
		s.deps.Source, s.deps.Branches = fake, &model.BranchBook{}
		if mutate != nil {
			mutate(s)
		}
	})
}

func withMemory(t *testing.T) (model.Store, func(*Server)) {
	t.Helper()
	st, err := store.Open("memory")
	if err != nil {
		t.Fatal(err)
	}
	return st, func(s *Server) { s.deps.Store = st }
}

func browserJSON[T any](t *testing.T, h http.Handler, target string) T {
	t.Helper()
	rec := do(h, http.MethodGet, target, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s: %d %s", target, rec.Code, rec.Body.String())
	}
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestBrowserReportIsReadOnceThenStored(t *testing.T) {
	t.Parallel()
	fake := newBrowserFake(t)
	st, use := withMemory(t)
	h := browserServer(t, fake, use)
	for range 2 {
		rep := browserJSON[model.E2ERunReport](t, h, "/api/run/e2e?repo=o/r&id=1")
		if len(rep.Runs) != 1 || !rep.CanReadDetail || rep.Runs[0].FailureGroups[0].Message == "" || rep.Runs[0].Tests[0].Failure != model.E2EFailureUnknown {
			t.Fatalf("report = %+v", rep)
		}
	}
	if fake.reports.Load() != 1 {
		t.Errorf("the artifacts were read %d times", fake.reports.Load())
	}
	if _, ok, _ := st.(model.E2EStore).E2ERun(context.Background(), diagView("o/r").Run.RunRef); !ok {
		t.Error("a completed run must be stored")
	}
	d := browserJSON[model.E2ETestDetail](t, h, "/api/run/e2e/test?repo=o/r&id=1&test="+payID)
	if d.Attempts[0].Errors[0].Message != "secret text" || d.Attempts[0].Media[5].Reason != model.E2EMediaTooLarge || d.Attempts[0].Media[5].Available {
		t.Errorf("detail = %+v", d)
	}
	if tl := browserJSON[model.E2ETimeline](t, h, "/api/run/e2e/timeline?repo=o/r&id=1"); !tl.Unavailable {
		t.Errorf("timeline = %+v", tl)
	}
	for target, want := range map[string]int{
		"/api/run/e2e/test?repo=o/r&id=1&test=" + mediaID(77): http.StatusNotFound, "/api/run/e2e/test?repo=o/r&id=1&test=../x": http.StatusBadRequest,
		"/api/run/e2e?repo=o/other&id=1": http.StatusNotFound,
	} {
		if code := do(h, http.MethodGet, target, nil).Code; code != want {
			t.Errorf("%s: %d, want %d", target, code, want)
		}
	}
}

func TestBrowserReportWithoutAStoreOrASource(t *testing.T) {
	t.Parallel()
	fake := newBrowserFake(t)
	h := browserServer(t, fake, nil)
	browserJSON[model.E2ERunReport](t, h, "/api/run/e2e?repo=o/r&id=1")
	browserJSON[model.E2ETestDetail](t, h, "/api/run/e2e/test?repo=o/r&id=1&test="+payID)
	if fake.reports.Load() != 1 {
		t.Errorf("read %d times", fake.reports.Load())
	}
	if rep := browserJSON[model.E2ERunReport](t, diagServer(t, newDiagFake(), nil), "/api/run/e2e?repo=o/r&id=1"); rep.Runs == nil || len(rep.Runs) != 0 || rep.Coverage == nil {
		t.Errorf("a source without artifacts = %+v", rep)
	}
	if f := browserJSON[model.E2EFleet](t, h, "/api/e2e"); f.Coverage.StoredHistory || f.PassRate != nil {
		t.Errorf("fleet = %+v", f)
	}
}

func TestBrowserMediaIsServedAsHostileContent(t *testing.T) {
	t.Parallel()
	fake := newBrowserFake(t)
	h := browserServer(t, fake, nil)
	at := func(n int) string { return "/api/run/e2e/media?repo=o/r&id=1&media=" + mediaID(n) }
	shot := do(h, http.MethodGet, at(1), nil)
	if shot.Code != http.StatusOK || shot.Body.String() != pngBytes || shot.Header().Get("Content-Type") != "image/png" || shot.Header().Get("Content-Disposition") != "" {
		t.Fatalf("image: %d %v", shot.Code, shot.Header())
	}
	for k, want := range map[string]string{
		"Content-Security-Policy": "default-src 'none'; sandbox", "X-Content-Type-Options": "nosniff", "Cross-Origin-Resource-Policy": "same-origin", "Cache-Control": "private, max-age=300",
	} {
		if got := shot.Header().Get(k); got != want {
			t.Errorf("%s = %q", k, got)
		}
	}
	part := do(h, http.MethodGet, at(1), func(r *http.Request) { r.Header.Set("Range", "bytes=1-3") })
	if part.Code != http.StatusPartialContent || part.Body.String() != "PNG" {
		t.Errorf("range: %d %q", part.Code, part.Body.String())
	}
	if fake.opens.Load() != 1 {
		t.Errorf("the artifact was opened %d times", fake.opens.Load())
	}
	html := do(h, http.MethodGet, at(2), nil)
	if html.Header().Get("Content-Type") != "application/octet-stream" || !strings.HasPrefix(html.Header().Get("Content-Disposition"), "attachment") {
		t.Errorf("a page named .png must be a download: %v", html.Header())
	}
	trace := do(h, http.MethodGet, at(3), nil)
	if trace.Body.String() != "PK\x03\x04trace" || trace.Header().Get("Content-Disposition") != `attachment; filename="trace.zip"` {
		t.Errorf("trace: %d %q %v", trace.Code, trace.Body.String(), trace.Header())
	}
	for n, want := range map[int]int{4: http.StatusRequestEntityTooLarge, 5: http.StatusNotFound, 6: http.StatusRequestEntityTooLarge, 99: http.StatusNotFound} {
		if rec := do(h, http.MethodGet, at(n), nil); rec.Code != want {
			t.Errorf("media %d: %d, want %d", n, rec.Code, want)
		}
	}
}

func TestBrowserMediaExpiredDisabledAndLimited(t *testing.T) {
	t.Parallel()
	target := "/api/run/e2e/media?repo=o/r&id=1&media=" + mediaID(1)
	fake := newBrowserFake(t)
	fake.gone = true
	if rec := do(browserServer(t, fake, nil), http.MethodGet, target, nil); rec.Code != http.StatusGone || problemOf(t, rec)["code"] != "expired" {
		t.Errorf("gone: %d", rec.Code)
	}
	past := time.Unix(1, 0)
	old := newBrowserFake(t)
	old.expires = &past
	if rec := do(browserServer(t, old, nil), http.MethodGet, target, nil); rec.Code != http.StatusGone || old.opens.Load() != 0 {
		t.Errorf("expired: %d", rec.Code)
	}
	off, err := config.Parse("x.yaml", []byte("tests:\n  media: off\n"), nil)
	if err != nil {
		t.Fatal(err)
	}
	h := browserServer(t, newBrowserFake(t), func(s *Server) { s.opt.Actions = off })
	if rec := do(h, http.MethodGet, target, nil); rec.Code != http.StatusNotFound || problemOf(t, rec)["code"] != "disabled" {
		t.Errorf("off: %d", rec.Code)
	}
	if d := browserJSON[model.E2ETestDetail](t, h, "/api/run/e2e/test?repo=o/r&id=1&test="+payID); d.Attempts[0].Media[0].Reason != model.E2EMediaDisabled {
		t.Errorf("media = %+v", d.Attempts[0].Media[0])
	}
	h = browserServer(t, newBrowserFake(t), nil)
	limited := false
	for range 200 {
		if rec := do(h, http.MethodGet, target, nil); rec.Code == http.StatusTooManyRequests {
			limited = rec.Header().Get("Retry-After") != ""
			break
		}
	}
	if !limited {
		t.Error("media requests of one person must be limited")
	}
}

func TestBrowserDetailNeedsExport(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	f.srv.deps.Source, f.srv.deps.Branches = newBrowserFake(t), &model.BranchBook{}
	f.srv.resyncAPI()
	f.hub.view = diagView("o/web")
	alice, carol := f.signIn(t, "alice", []string{"platform"}, "alice"), f.signIn(t, "carol", []string{"contractors"}, "carol")
	f.allow("alice", "o/web")
	f.allow("carol", "o/web")
	open := []string{
		"/api/run/e2e?repo=%s&id=1", "/api/run/e2e/timeline?repo=%s&id=1", "/api/e2e/history?repo=%s&test=" + payID, "/api/e2e?repo=%s", "/api/e2e/suites?repo=%s", "/api/e2e/specs?repo=%s", "/api/e2e/tests?repo=%s",
	}
	detail := []string{
		"/api/run/e2e/test?repo=%s&id=1&test=" + payID, "/api/run/e2e/causes?repo=%s&id=1", "/api/run/e2e/media?repo=%s&id=1&media=" + mediaID(3),
	}
	for i, p := range append(open, detail...) {
		target := strings.Replace(p, "%s", "o/web", 1)
		if code := do(f.h, http.MethodGet, target, nil).Code; code != http.StatusUnauthorized {
			t.Errorf("anonymous %s: %d", target, code)
		}
		if code := f.get(strings.Replace(p, "%s", "o/secret", 1), carol).Code; code != http.StatusNotFound {
			t.Errorf("foreign %s: %d", target, code)
		}
		if code := f.get(target, carol).Code; i >= len(open) && code != http.StatusNotFound {
			t.Errorf("without export %s: %d", target, code)
		}
	}
	if body := f.get("/api/run/e2e/causes?repo=o/web&id=1", alice).Body.String(); !strings.Contains(body, `"message":"secret text"`) || !strings.Contains(body, `"total":1`) {
		t.Errorf("causes = %s", body)
	}
	if body := f.get("/api/run/analysis?repo=o/web&id=1&format=prompt", alice).Body.String(); !strings.Contains(body, "## Failed tests") || !strings.Contains(body, "e2e/pay.spec.ts › Pay › card") {
		t.Errorf("the prompt has no failed test:\n%s", body)
	}
	if body := f.get("/api/run/e2e?repo=o/web&id=1", carol).Body.String(); strings.Contains(body, "secret text") || !strings.Contains(body, `"can_read_detail":false`) {
		t.Errorf("error text leaked: %s", body)
	}
	if rec := f.get("/api/run/e2e/media?repo=o/web&id=1&media="+mediaID(3), alice); rec.Code != http.StatusOK {
		t.Errorf("alice: %d", rec.Code)
	}
	rows, err := f.store.(store.Reader).AuditEntries(context.Background(), "o")
	if err != nil {
		t.Fatal(err)
	}
	downloads := 0
	for _, e := range rows {
		if e.Action == "e2e.download" {
			downloads++
			if e.Target != "o/web" || strings.Contains(e.Detail, "report-1") {
				t.Errorf("audit = %+v", e)
			}
		}
	}
	if downloads != 1 {
		t.Errorf("%d downloads audited", downloads)
	}
}

func TestBrowserHistoryPages(t *testing.T) {
	t.Parallel()
	st, use := withMemory(t)
	outcomes := []model.E2EOutcome{model.E2EPassed, model.E2EFailed, model.E2EFailed}
	for i, o := range outcomes {
		run := model.Run{RunRef: model.RunRef{Provider: "github", Repo: "o/r", ID: int64(100 + i), Attempt: 1}, SHA: "abc1234", Workflow: "ci", CreatedAt: diagNow.Add(time.Duration(i-10) * time.Hour)}
		rec := browserRecord(run, o, nil)
		rec.RefClass = model.RefDefault
		if err := st.(model.E2EStore).PutE2E(context.Background(), rec); err != nil {
			t.Fatal(err)
		}
	}
	h := browserServer(t, newBrowserFake(t), use)
	first := browserJSON[model.E2EFleet](t, h, "/api/e2e?limit=2")
	second := browserJSON[model.E2EFleet](t, h, "/api/e2e?limit=2&cursor="+first.Next)
	if len(first.Runs) != 2 || first.RunCount != 3 || first.Runs[0].RunID != 102 || *first.PassRate != 0.3333 || len(second.Runs) != 1 || second.Runs[0].RunID != 100 || second.Next != "" {
		t.Errorf("pages = %+v\n%+v", first, second)
	}
	tests := browserJSON[model.E2ETests](t, h, "/api/e2e/tests?limit=1")
	if tests.Total != 2 || tests.Tests[0].ID != payID || !tests.Tests[0].Broken || tests.Tests[0].MixedCommits != 1 || tests.Sort != "all" || tests.Failing != nil {
		t.Errorf("tests = %+v", tests)
	}
	if failing := browserJSON[model.E2ETests](t, h, "/api/e2e/tests?sort=failing"); failing.Total != 1 || failing.Tests[0].ID != payID || failing.Failing == nil || *failing.Failing != (model.E2EFailing{Still: 1}) {
		t.Errorf("a test that never failed is not one that fails most: %+v", failing)
	}
	if next := browserJSON[model.E2ETests](t, h, "/api/e2e/tests?limit=1&cursor="+tests.Next); next.Tests[0].Project != "firefox" || next.Next != "" {
		t.Errorf("next = %+v", next)
	}
	if none := browserJSON[model.E2ETests](t, h, "/api/e2e/tests?spec=other"); none.Total != 0 || none.Tests == nil {
		t.Errorf("spec filter = %+v", none)
	}
	if all := browserJSON[model.E2ETests](t, h, "/api/e2e/tests"); all.Total != 2 {
		t.Errorf("filtering one answer must not change the next: %+v", all)
	}
	if specs := browserJSON[model.E2ESpecs](t, h, "/api/e2e/specs"); specs.Total != 1 || specs.Specs[0].Failed != 2 {
		t.Errorf("specs = %+v", specs)
	}
	hist := browserJSON[model.E2EHistory](t, h, "/api/e2e/history?repo=o/r&test="+payID)
	if len(hist.Results) != 3 || hist.FirstFailing == nil || hist.FirstFailing.RunID != 101 || len(hist.Projects) != 2 {
		t.Errorf("history = %+v", hist)
	}
	rep := browserJSON[model.E2ERunReport](t, h, "/api/run/e2e?repo=o/r&id=1")
	if c := rep.Runs[0].Tests[0]; c.Failure != model.E2EFailureKnown || !c.Broken || !slices.Equal(c.FlakyReasons, []string{model.E2EFlakyCommit}) {
		t.Errorf("annotated = %+v", c)
	}
	for _, bad := range []string{"/api/e2e?cursor=!!", "/api/e2e?cursor=eA", "/api/e2e/tests?cursor=eA", "/api/e2e/tests?sort=x", "/api/e2e/specs?sort=all", "/api/e2e?ref=x"} {
		if code := do(h, http.MethodGet, bad, nil).Code; code != http.StatusBadRequest {
			t.Errorf("%s: %d", bad, code)
		}
	}
}

func TestARankingCountsOnlyTheRunsItRead(t *testing.T) {
	t.Parallel()
	st, use := withMemory(t)
	for i := range 4 {
		run := model.Run{RunRef: model.RunRef{Provider: "github", Repo: "o/r", ID: int64(100 + i), Attempt: 1}, SHA: "abc1234", Workflow: "ci", CreatedAt: diagNow.Add(time.Duration(i-10) * time.Hour)}
		rec := browserRecord(run, model.E2EPassed, nil)
		tests := &rec.Runs[0].Run.Tests
		*tests = nil
		for j := range 100 {
			titles := []string{strings.Repeat("n", 30_000), fmt.Sprint(i, j)}
			*tests = append(*tests, model.E2ETest{ID: e2ereport.TestID("playwright", "", "a.spec.ts", titles), Spec: "a.spec.ts", TitlePath: titles, Outcome: model.E2EPassed})
		}
		if err := st.(model.E2EStore).PutE2E(context.Background(), rec); err != nil {
			t.Fatal(err)
		}
	}
	h := browserServer(t, newBrowserFake(t), use)
	if all := browserJSON[model.E2EFleet](t, h, "/api/e2e"); all.Coverage.Runs != 4 || all.Coverage.Truncated {
		t.Errorf("runs = %+v", all.Coverage)
	}
	if tests := browserJSON[model.E2ETests](t, h, "/api/e2e/tests?limit=1"); tests.Total != 300 || tests.Coverage.Runs != 3 || !tests.Coverage.Truncated {
		t.Errorf("%d tests over %+v", tests.Total, tests.Coverage)
	}
	if specs := browserJSON[model.E2ESpecs](t, h, "/api/e2e/specs"); specs.Specs[0].Runs != 3 || specs.Coverage.Runs != 3 || !specs.Coverage.Truncated {
		t.Errorf("specs = %+v", specs)
	}
}
