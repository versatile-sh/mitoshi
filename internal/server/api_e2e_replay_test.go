package server

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/replay"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/store"
)

const (
	replayPath  = "/api/run/e2e/replay?repo=o/r&id=1&test="
	framePolicy = replay.PagePolicy + "; frame-ancestors 'self'; sandbox"
)

type servedReplay struct {
	replay.Replay
	Media string `json:"media"`
	Kind  string `json:"kind"`
	Retry int    `json:"retry"`
}

func newReplayFake(t *testing.T, trace string) *fakeBrowser {
	t.Helper()
	f := newBrowserFake(t)
	f.zip = zipOf(t, map[string]string{"shot.png": pngBytes, "report-1.zip": string(zipOf(t, map[string]string{"resources/trace.zip": trace}))})
	return f
}

func checkoutTrace(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "replay", "testdata", "checkout-1.zip"))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func within(dest string) func(*http.Request) {
	return func(r *http.Request) { r.Header.Set("Sec-Fetch-Dest", dest) }
}

func TestAReplayIsServedPartByPart(t *testing.T) {
	t.Parallel()
	fake := newReplayFake(t, checkoutTrace(t))
	h := browserServer(t, fake, nil)
	var doc servedReplay
	for _, which := range []string{"", "&retry=0", "&media=" + mediaID(3)} {
		doc = browserJSON[servedReplay](t, h, replayPath+payID+which)
		if doc.Format != replay.Format || len(doc.Steps) != 18 || doc.Failed != 18 || doc.Media != mediaID(3) || doc.Kind != model.E2EMediaTrace || doc.Retry != 0 {
			t.Fatalf("%q: %d steps, failed %d, media %q (%s), retry %d", which, len(doc.Steps), doc.Failed, doc.Media, doc.Kind, doc.Retry)
		}
	}
	if fake.opens.Load() > 2 {
		t.Errorf("the artifact was opened %d times", fake.opens.Load())
	}
	picture := do(h, http.MethodGet, "/api/run/e2e/replay/frame?repo=o/r&id=1&test="+payID+"&media="+mediaID(3)+"&n=1", nil)
	if picture.Code != http.StatusOK || picture.Header().Get("Content-Type") != "image/jpeg" || !strings.HasPrefix(picture.Body.String(), "\xff\xd8") {
		t.Errorf("picture: %d %v", picture.Code, picture.Header())
	}
	for k, want := range map[string]string{
		"Content-Security-Policy": "default-src 'none'; sandbox", "X-Content-Type-Options": "nosniff", "Cross-Origin-Resource-Policy": "same-origin", "Cache-Control": "private, max-age=300",
	} {
		if got := picture.Header().Get(k); got != want {
			t.Errorf("picture: %s = %q", k, got)
		}
	}
	source := browserJSON[struct{ Path, Text string }](t, h, "/api/run/e2e/replay/source?repo=o/r&id=1&test="+payID+"&n=1")
	if source.Path != doc.Files[0].Path || !strings.Contains(source.Text, "toHaveText") {
		t.Errorf("source = %q, %d bytes", source.Path, len(source.Text))
	}
	d := browserJSON[model.E2ETestDetail](t, h, "/api/run/e2e/test?repo=o/r&id=1&test="+payID)
	if m := d.Attempts[0].Media; !m[2].Replay || m[0].Replay || m[5].Replay {
		t.Errorf("only the trace can be stepped through: %+v", m)
	}
}

func TestAPageOfAReplayIsServedAsAHostileDocument(t *testing.T) {
	t.Parallel()
	h := browserServer(t, newReplayFake(t, checkoutTrace(t)), nil)
	target := "/api/run/e2e/replay/page?repo=o/r&id=1&test=" + payID + "&media=" + mediaID(3) + "&n=16"
	for _, dest := range []string{"", "iframe", "empty"} {
		page := do(h, http.MethodGet, target, within(dest))
		if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "Payment pending") {
			t.Fatalf("%q: %d %s", dest, page.Code, page.Body.String())
		}
		for k, want := range map[string]string{
			"Content-Type": "text/html; charset=utf-8", "Content-Security-Policy": framePolicy, "X-Frame-Options": "SAMEORIGIN", "X-Content-Type-Options": "nosniff",
			"Referrer-Policy": "no-referrer", "Cross-Origin-Resource-Policy": "same-origin", "X-DNS-Prefetch-Control": "off", "Cache-Control": "private, max-age=300",
			"Vary":                "Sec-Fetch-Dest, Accept-Encoding",
			"Content-Disposition": "", "Set-Cookie": "", "Access-Control-Allow-Origin": "",
		} {
			if got := strings.Join(page.Header().Values(k), ", "); got != want {
				t.Errorf("%q: %s = %q, want %q", dest, k, got, want)
			}
		}
	}
	for _, dest := range []string{"document", "object", "embed", "script", "worker"} {
		if rec := do(h, http.MethodGet, target, within(dest)); rec.Code != http.StatusForbidden || rec.Header().Get("Content-Type") != httpx.ProblemType {
			t.Errorf("%s: %d %v", dest, rec.Code, rec.Header())
		}
	}
	small := do(h, http.MethodGet, target, func(r *http.Request) { r.Header.Set("Accept-Encoding", "gzip") })
	zr, err := gzip.NewReader(small.Body)
	if err != nil || small.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("%v %v", small.Header(), err)
	}
	if raw, err := io.ReadAll(zr); err != nil || !strings.Contains(string(raw), "Payment pending") {
		t.Errorf("%d bytes, %v", len(raw), err)
	}
}

func TestAPageThatIsMissingSaysSoInsideItsFrame(t *testing.T) {
	t.Parallel()
	h := browserServer(t, newReplayFake(t, checkoutTrace(t)), nil)
	at := func(n string) string { return "/api/run/e2e/replay/page?repo=o/r&id=1&test=" + payID + "&n=" + n }
	for n, code := range map[string]int{"9999": http.StatusNotFound, "0": http.StatusBadRequest, "-1": http.StatusBadRequest, "x": http.StatusBadRequest, "": http.StatusBadRequest} {
		if rec := do(h, http.MethodGet, at(n), nil); rec.Code != code || rec.Header().Get("Content-Type") != httpx.ProblemType {
			t.Errorf("page %q: %d %v", n, rec.Code, rec.Header())
		}
		rec := do(h, http.MethodGet, at(n), within("iframe"))
		if rec.Code != code || rec.Header().Get("Content-Security-Policy") != framePolicy || rec.Header().Get("Content-Type") != "text/html; charset=utf-8" {
			t.Errorf("page %q in a frame: %d %v", n, rec.Code, rec.Header())
		}
		if body := rec.Body.String(); !strings.Contains(body, "This page cannot be shown.") || strings.Contains(body, "{") && strings.Contains(body, `"detail"`) {
			t.Errorf("page %q in a frame says %s", n, body)
		}
	}
}

func TestWhatCannotBeReplayedSaysWhy(t *testing.T) {
	t.Parallel()
	trace := func(events string) string { return string(zipOf(t, map[string]string{"test.trace": events})) }
	for name, tc := range map[string]struct {
		trace, query, code, says string
		status                   int
	}{
		"a version of tomorrow": {
			trace: trace(`{"version":99,"type":"context-options","playwrightVersion":"9.9.9","options":{}}` + "\n"), status: http.StatusUnsupportedMediaType, code: "unsupported",
			says: "Playwright 9.9.9 wrote version 99 of the trace format; this server reads the versions 7 to 10",
		},
		"a version of another tool": {
			trace: `{"type":"replay","format":"mitoshi.replay/2"}` + "\n", status: http.StatusUnsupportedMediaType, code: "unsupported", says: "this server reads version 1",
		},
		"another archive":   {trace: string(zipOf(t, map[string]string{"a.txt": "x"})), status: http.StatusUnsupportedMediaType, code: "unsupported", says: "neither a trace nor a recording"},
		"a cut archive":     {trace: checkoutTrace(t)[:2000], status: http.StatusUnprocessableEntity, code: "damaged", says: "ends early"},
		"a picture":         {trace: checkoutTrace(t), query: "&media=" + mediaID(1), status: http.StatusNotFound},
		"another attempt":   {trace: checkoutTrace(t), query: "&retry=1", status: http.StatusNotFound},
		"no such file":      {trace: checkoutTrace(t), query: "&media=" + mediaID(77), status: http.StatusNotFound},
		"a path as an id":   {trace: checkoutTrace(t), query: "&media=../../etc", status: http.StatusBadRequest},
		"a negative number": {trace: checkoutTrace(t), query: "&retry=-1", status: http.StatusBadRequest},
	} {
		rec := do(browserServer(t, newReplayFake(t, tc.trace), nil), http.MethodGet, replayPath+payID+tc.query, nil)
		p := problemOf(t, rec)
		detail, _ := p["detail"].(string)
		if rec.Code != tc.status || tc.code != "" && p["code"] != tc.code || !strings.Contains(detail, tc.says) {
			t.Errorf("%s: %d %v", name, rec.Code, p)
		}
	}
	h := browserServer(t, newReplayFake(t, checkoutTrace(t)), nil)
	for _, test := range []string{mediaID(77), "", "../x"} {
		if rec := do(h, http.MethodGet, replayPath+test, nil); rec.Code != http.StatusNotFound && rec.Code != http.StatusBadRequest {
			t.Errorf("test %q: %d", test, rec.Code)
		}
	}
}

func TestAReplayExpiredDisabledAndLimited(t *testing.T) {
	t.Parallel()
	gone := newReplayFake(t, checkoutTrace(t))
	gone.gone = true
	if rec := do(browserServer(t, gone, nil), http.MethodGet, replayPath+payID, nil); rec.Code != http.StatusGone || problemOf(t, rec)["code"] != "expired" {
		t.Errorf("gone: %d", rec.Code)
	}
	past := time.Unix(1, 0)
	old := newReplayFake(t, checkoutTrace(t))
	old.expires = &past
	if rec := do(browserServer(t, old, nil), http.MethodGet, replayPath+payID, nil); rec.Code != http.StatusGone || old.opens.Load() != 0 {
		t.Errorf("expired: %d", rec.Code)
	}
	off, err := config.Parse("x.yaml", []byte("tests:\n  media: off\n"), nil)
	if err != nil {
		t.Fatal(err)
	}
	h := browserServer(t, newReplayFake(t, checkoutTrace(t)), func(s *Server) { s.opt.Actions = off })
	if rec := do(h, http.MethodGet, replayPath+payID, nil); rec.Code != http.StatusNotFound || problemOf(t, rec)["code"] != "disabled" {
		t.Errorf("off: %d", rec.Code)
	}
	h = browserServer(t, newReplayFake(t, checkoutTrace(t)), nil)
	limited := false
	for range 600 {
		if rec := do(h, http.MethodGet, replayPath+payID, nil); rec.Code == http.StatusTooManyRequests {
			limited = rec.Header().Get("Retry-After") != ""
			break
		}
	}
	if !limited {
		t.Error("the replay requests of one person must be limited")
	}
}

func TestAReplayNeedsExport(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	f.srv.deps.Source, f.srv.deps.Branches = newReplayFake(t, checkoutTrace(t)), &model.BranchBook{}
	f.srv.resyncAPI()
	f.hub.view = diagView("o/web")
	alice, carol := f.signIn(t, "alice", []string{"platform"}, "alice"), f.signIn(t, "carol", []string{"contractors"}, "carol")
	f.allow("alice", "o/web")
	f.allow("carol", "o/web")
	for _, part := range []string{"replay?", "replay/page?n=16&", "replay/frame?n=1&", "replay/source?n=1&"} {
		at := func(repo string) string { return "/api/run/e2e/" + part + "repo=" + repo + "&id=1&test=" + payID }
		if code := do(f.h, http.MethodGet, at("o/web"), nil).Code; code != http.StatusUnauthorized {
			t.Errorf("anonymous %s: %d", part, code)
		}
		if code := f.get(at("o/secret"), carol).Code; code != http.StatusNotFound {
			t.Errorf("foreign %s: %d", part, code)
		}
		if code := f.get(at("o/web"), carol).Code; code != http.StatusNotFound {
			t.Errorf("without export %s: %d", part, code)
		}
		if code := f.get(at("o/web"), alice).Code; code != http.StatusOK {
			t.Errorf("alice %s: %d", part, code)
		}
	}
	rows, err := f.store.(store.Reader).AuditEntries(context.Background(), "o")
	if err != nil {
		t.Fatal(err)
	}
	opened := 0
	for _, e := range rows {
		if e.Action == "e2e.replay" {
			opened++
			if e.Target != "o/web" || !strings.HasPrefix(e.Detail, "run=1 kind=trace req=") {
				t.Errorf("audit = %+v", e)
			}
		}
	}
	if opened != 1 {
		t.Errorf("%d openings audited", opened)
	}
}

func TestThePagesOfTheDemoHaveTheHeadersOfARealReplay(t *testing.T) {
	t.Parallel()
	doc, err := json.Marshal(map[string]string{"format": replay.Format})
	if err != nil {
		t.Fatal(err)
	}
	ui := fstest.MapFS{
		"index.html":                          {Data: []byte("<title>Mitoshi</title>")},
		"demo/run/e2e/replay/a/page-1.html":   {Data: []byte("<p>still</p>")},
		"demo/run/e2e/replay/a.json":          {Data: doc},
		"demo/run/e2e/replay/a/frame-1.jpg":   {Data: []byte("\xff\xd8\xff")},
		"demo/run/e2e/other.html":             {Data: []byte("<p>other</p>")},
		"demo/run/e2e/replay/a/source-1.json": {Data: []byte("{}")},
	}
	h := diagServer(t, nil, func(s *Server) { s.ui = &httpx.StaticHandler{Fsys: ui} })
	page := do(h, http.MethodGet, "/demo/run/e2e/replay/a/page-1.html", within("iframe"))
	if page.Code != http.StatusOK || page.Body.String() != "<p>still</p>" || page.Header().Get("Content-Security-Policy") != framePolicy || page.Header().Get("X-Frame-Options") != "SAMEORIGIN" {
		t.Errorf("page: %d %v", page.Code, page.Header())
	}
	if got := page.Header().Values("Vary"); !slices.Contains(got, "Sec-Fetch-Dest") {
		t.Errorf("a page kept for a frame opens as a page of its own: Vary %v", got)
	}
	if rec := do(h, http.MethodGet, "/demo/run/e2e/replay/a/page-1.html", within("document")); rec.Code != http.StatusForbidden {
		t.Errorf("as a page of its own: %d", rec.Code)
	}
	for _, name := range []string{"/", "/demo/run/e2e/replay/a.json", "/demo/run/e2e/replay/a/frame-1.jpg", "/demo/run/e2e/replay/a/none.html", "/demo/run/e2e/other.html"} {
		rec := do(h, http.MethodGet, name, nil)
		if name != "/demo/run/e2e/replay/a/none.html" && (rec.Header().Get("X-Frame-Options") != "DENY" || !strings.Contains(rec.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'")) {
			t.Errorf("%s: %d %v", name, rec.Code, rec.Header())
		}
		if strings.Contains(rec.Header().Get("Content-Security-Policy"), "unsafe-inline") && strings.HasSuffix(name, ".json") {
			t.Errorf("%s: %v", name, rec.Header())
		}
	}
}
