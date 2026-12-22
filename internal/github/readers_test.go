package github

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/e2ereport"
	"github.com/versatile-sh/mitoshi/internal/model"
)

type lineReaders struct {
	digest string
	reads  atomic.Int64
	fail   error
}

func (l *lineReaders) Digest() string { return l.digest }

func (l *lineReaders) Wants(_, name string) bool {
	return strings.HasSuffix(name, ".rows") || strings.HasSuffix(name, "rows.json") || strings.HasPrefix(name, "bare-")
}

func (l *lineReaders) Read(_ context.Context, f model.ReportFile) ([]model.TestCase, error) {
	l.reads.Add(1)
	if l.fail != nil {
		return nil, l.fail
	}
	var out []model.TestCase
	for line := range strings.Lines(string(f.Content)) {
		name, status, _ := strings.Cut(strings.TrimSpace(line), " ")
		out = append(out, model.TestCase{Name: name, Suite: f.Name, Status: model.TestStatus(status), Source: model.SourceExtension + "rows"})
	}
	return out, nil
}

func artifactHost(t *testing.T, zips map[string][]byte) (*httptest.Server, *atomic.Int64) {
	t.Helper()
	var list []string
	for name, body := range zips {
		list = append(list, `{"id":`+strings.TrimPrefix(name[strings.LastIndex(name, "-"):], "-")+`,"name":"`+name+`","size_in_bytes":`+strconv.Itoa(len(body))+`}`)
	}
	gets := &atomic.Int64{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/artifacts") {
			_, _ = w.Write([]byte(`{"artifacts":[` + strings.Join(list, ",") + `]}`))
			return
		}
		for name, body := range zips {
			switch id := name[strings.LastIndex(name, "-")+1:]; {
			case strings.HasSuffix(r.URL.Path, "/artifacts/"+id+"/zip"):
				gets.Add(1)
				http.Redirect(w, r, "http://"+r.Host+"/storage/"+id, http.StatusFound)
				return
			case r.URL.Path == "/storage/"+id:
				http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(body))
				return
			}
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv, gets
}

func skippedText(t model.RunTests) string {
	var out []string
	for _, n := range t.Skipped {
		out = append(out, n.Artifact+" "+n.Reason+" "+strconv.Itoa(n.Count))
	}
	return strings.Join(out, ", ")
}

func TestReadersGetWhatNoBuiltInFormatReads(t *testing.T) {
	t.Parallel()
	junit := `<testsuite name="s"><testcase name="a" classname="s"/></testsuite>`
	srv, gets := artifactHost(t, map[string][]byte{
		"tests-1": zipOf(t, map[string]string{"x.rows": "one passed\none failed\none passed\ntwo skipped\n", "y.rows.json": "three failed\n", "other.json": `{"hello":1}`, "r.xml": junit}),
	})
	c := NewClient("tok", srv.URL)
	c.SetCache(&memCache{})
	d, by := NewDiagSource(nopSource{}, c, nil), &lineReaders{digest: "1"}
	read := func(ctx context.Context) model.RunTests {
		t.Helper()
		got, err := d.RunTests(ctx, "o/r", 7, []string{"tests-*"})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := read(t.Context()); len(got.Cases) != 1 || by.reads.Load() != 0 {
		t.Fatalf("without readers: %+v", got.Cases)
	}
	d.SetReaders(func() model.ReportReaders { return by })
	if got := read(model.WithCachedLogsOnly(t.Context())); len(got.Cases) != 1 || skippedText(got) != "tests-1 failed 1" {
		t.Errorf("a read that may not ask GitHub: %+v, %s", got.Cases, skippedText(got))
	}
	got := read(t.Context())
	by1 := map[string]model.TestCase{}
	for _, c := range got.Cases {
		by1[c.Name] = c
	}
	if len(got.Cases) != 4 || !by1["one"].Flaky || by1["two"].Status != "skipped" || by1["three"].Status != model.TestFailed || by1["two"].ArtifactID != 1 || skippedText(got) != "" {
		t.Errorf("results = %+v, left out %s", got.Cases, skippedText(got))
	}
	asked := gets.Load()
	if again := read(t.Context()); len(again.Cases) != 4 || by.reads.Load() != 2 || gets.Load() != asked {
		t.Errorf("a second look read %d files with %d more downloads", by.reads.Load(), gets.Load()-asked)
	}
	by.digest = "2"
	if read(t.Context()); by.reads.Load() != 4 {
		t.Errorf("a reader that changed did not read again: %d", by.reads.Load())
	}
	by.digest, by.fail = "3", errors.New("no")
	if got := read(t.Context()); len(got.Cases) != 1 || skippedText(got) != "tests-1 failed 2" {
		t.Errorf("a reader that fails: %+v, %s", got.Cases, skippedText(got))
	}
	by.fail = nil
	if got := read(t.Context()); len(got.Cases) != 4 {
		t.Errorf("a failure was kept: %+v", got.Cases)
	}
}

func TestReadersHaveLimits(t *testing.T) {
	t.Parallel()
	many := map[string]string{}
	for i := range maxReaderFiles + 5 {
		many["f"+strconv.Itoa(i)+".rows"] = "t" + strconv.Itoa(i) + " passed\n"
	}
	srv, _ := artifactHost(t, map[string][]byte{
		"many-1": zipOf(t, many), "large-2": zipOf(t, map[string]string{"x.rows": strings.Repeat("a", maxReaderFile+1)}), "bare-3": []byte("alone passed\n"), "plain-4": []byte("alone passed\n"),
	})
	d := NewDiagSource(nopSource{}, NewClient("tok", srv.URL), nil)
	d.SetReaders(func() model.ReportReaders { return &lineReaders{digest: "1"} })
	got, err := d.RunTests(t.Context(), "o/r", 7, []string{"*"})
	if err != nil {
		t.Fatal(err)
	}
	text := skippedText(got)
	if len(got.Cases) != maxReaderFiles+1 || !strings.Contains(text, "many-1 truncated 1") || !strings.Contains(text, "large-2 too_large 1") || !strings.Contains(text, "plain-4 failed 1") || strings.Contains(text, "bare-3") {
		t.Errorf("%d results, left out %s", len(got.Cases), text)
	}
	zips := map[string][]byte{}
	for i := range maxReaderOpens + 1 {
		zips["tests-"+strconv.Itoa(i+1)] = zipOf(t, map[string]string{"x.rows": "t passed\n"})
	}
	srv, _ = artifactHost(t, zips)
	d = NewDiagSource(nopSource{}, NewClient("tok", srv.URL), nil)
	d.SetReaders(func() model.ReportReaders { return &lineReaders{digest: "1"} })
	if got, err := d.RunTests(t.Context(), "o/r", 7, []string{"*"}); err != nil || len(got.Cases) != maxReaderOpens || !strings.Contains(skippedText(got), "too_many_artifacts 1") {
		t.Errorf("%d results, left out %s, %v", len(got.Cases), skippedText(got), err)
	}
}

func TestTheReportOfARunHasWhatTheReadersFind(t *testing.T) {
	t.Parallel()
	junit := `<testsuite name="s"><testcase name="a" classname="s"/></testsuite>`
	srv, _ := artifactHost(t, map[string][]byte{
		"tests-1": zipOf(t, map[string]string{"x.rows": "one passed\none failed\ntwo skipped\n", "cut-rows.json": `{"numTotalTests":`, "r.xml": junit}),
		"bare-2":  []byte("three failed\n"),
	})
	c := NewClient("tok", srv.URL)
	c.SetCache(&memCache{})
	d, by := NewDiagSource(nopSource{}, c, nil), &lineReaders{digest: "1"}
	read := func() (model.E2ERecord, map[string]string) {
		t.Helper()
		rec, err := d.E2EReport(t.Context(), model.Run{RunRef: model.RunRef{Repo: "o/r", ID: 7, Attempt: 1}, Status: model.StatusCompleted}, []string{"tests-*", "bare-*"})
		if err != nil {
			t.Fatal(err)
		}
		tools := map[string]string{}
		for _, r := range rec.Runs {
			for _, test := range r.Run.Tests {
				tools[r.Run.Framework] += strings.Join(test.TitlePath, " ") + ":" + string(test.Outcome) + " "
			}
		}
		return rec, tools
	}
	left := func(rec model.E2ERecord) string { return skippedText(model.RunTests{Skipped: rec.Coverage}) }
	rec, tools := read()
	if len(tools) != 1 || by.reads.Load() != 0 || rec.Artifacts != 2 || left(rec) != "bare-2 failed 1, tests-1 failed 1" && left(rec) != "tests-1 failed 1, bare-2 failed 1" {
		t.Fatalf("without readers: %v, %d artifacts, left out %s", tools, rec.Artifacts, left(rec))
	}
	d.SetReaders(func() model.ReportReaders { return by })
	rec, tools = read()
	for _, want := range []string{"one:failed ", "two:skipped ", "three:failed "} {
		if !strings.Contains(tools["rows"], want) || tools["junit"] != "a:passed " || left(rec) != "" {
			t.Errorf("with readers: %v lacks %s, left out %s", tools, want, left(rec))
		}
	}
	if _, again := read(); by.reads.Load() != 3 || !maps.Equal(again, tools) {
		t.Errorf("a second look: %d files read, %v", by.reads.Load(), again)
	}
	by.digest, by.fail = "2", errors.New("no")
	if rec, tools = read(); len(tools) != 1 || !strings.Contains(left(rec), "tests-1 failed 2") || !strings.Contains(left(rec), "bare-2 failed 1") {
		t.Errorf("a reader that fails: %v, left out %s", tools, left(rec))
	}
}

type stuckReaders struct{ lineReaders }

func (*stuckReaders) Read(ctx context.Context, _ model.ReportFile) ([]model.TestCase, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestAReaderThatHangsDoesNotHoldTheReportOfARun(t *testing.T) {
	t.Parallel()
	body := zipOf(t, map[string]string{"x.rows": "one failed\n"})
	srv, _ := artifactHost(t, map[string][]byte{"tests-1": body})
	d := NewDiagSource(nopSource{}, NewClient("tok", srv.URL), nil)
	d.SetReaders(func() model.ReportReaders { return &stuckReaders{lineReaders{digest: "1"}} })
	base, err := repoPath("o/r")
	if err != nil {
		t.Fatal(err)
	}
	p := d.readerPass("o/r", base, 7, maxE2EReads)
	p.until = time.Now().Add(50 * time.Millisecond)
	got := artifactRead{E2E: &e2ereport.Artifact{Name: "tests-1", Files: []e2ereport.Entry{{Name: "x.rows"}}}}
	if err := p.extend(t.Context(), wireRunArtifact{ID: 1, Name: "tests-1", Size: int64(len(body))}, &got, nil); err != nil {
		t.Fatal(err)
	}
	if n := got.E2E.Notes; len(n) != 1 || n[0].Reason != model.SkipFailed || len(got.E2E.Reports) != 0 {
		t.Errorf("notes %+v, %d reports", n, len(got.E2E.Reports))
	}
}
