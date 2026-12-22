package github

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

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
