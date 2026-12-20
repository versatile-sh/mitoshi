package github

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestMatchArtifactIgnoresCaseAndHonoursGlobs(t *testing.T) {
	t.Parallel()
	globs := []string{"*junit*", "*test-results*"}
	for name, want := range map[string]bool{"JUnit-report": true, "go-test-results-1": true, "coverage": false, "": false} {
		if got := MatchArtifact(globs, name); got != want {
			t.Errorf("%q = %v, want %v", name, got, want)
		}
	}
}

func zipOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(body))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestRunTestsReadsVTCRecordsFromTheSamplerArtifact(t *testing.T) {
	t.Parallel()
	record := `{"schema":"vtc.run/1","id":"20261219T101010Z-ci","kind":"run","status":"passed","wall_ms":5,` +
		`"tests":[{"name":"ex/a.TestOne","package":"ex/a","outcome":"pass","ms":120,"retries":2,"flaky":"flaky"}],"cache":{"units":2,"hits":1}}`
	samples := zipOf(t, map[string]string{"mitoshi-samples.ndjson": "{}\n", "vtc/20261219T101010Z-ci/run.json": record})
	other := zipOf(t, map[string]string{"x.txt": "x"})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/runs/7/artifacts"):
			_, _ = w.Write([]byte(`{"artifacts":[{"id":1,"name":"mitoshi-samples-build-1","size_in_bytes":10},{"id":2,"name":"coverage","size_in_bytes":10}]}`))
		case strings.HasSuffix(r.URL.Path, "/artifacts/1/zip"):
			_, _ = w.Write(samples)
		case strings.HasSuffix(r.URL.Path, "/artifacts/2/zip"):
			_, _ = w.Write(other)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	d := NewDiagSource(nopSource{}, NewClient("tok", srv.URL), nil)
	got, err := d.RunTests(context.Background(), "o/r", 7, []string{"*junit*"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Artifacts != 1 || len(got.VTC) != 1 || len(got.Cases) != 1 {
		t.Fatalf("got = %+v", got)
	}
	c := got.Cases[0]
	if c.Source != model.SourceVTC || !c.Flaky || c.Retries != 2 || c.Suite != "ex/a" || c.Name != "TestOne" {
		t.Fatalf("case = %+v", c)
	}
}

func TestRunTestsFilesEachSamplerArtifactUnderItsJob(t *testing.T) {
	t.Parallel()
	rec := func(name string, ms int) string {
		return `{"schema":"vtc.run/1","id":"r","kind":"shard","status":"passed","tests":[{"name":"ex/a.` + name + `","package":"ex/a","outcome":"pass","ms":` + strconv.Itoa(ms) + `}]}`
	}
	zips := map[string][]byte{}
	var list []string
	for i := 1; i <= maxArtifactReads+2; i++ {
		id := strconv.Itoa(i)
		zips[id] = zipOf(t, map[string]string{"mitoshi-samples.ndjson": `{"job_id":` + strconv.Itoa(100+i) + `,"seq":0}` + "\n", "vtc/r/run.json": rec("Test"+id, 1000*i)})
		list = append(list, `{"id":`+id+`,"name":"mitoshi-samples-test-`+id+`","size_in_bytes":10}`)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/runs/7/artifacts") {
			_, _ = w.Write([]byte(`{"artifacts":[` + strings.Join(list, ",") + `]}`))
			return
		}
		parts := strings.Split(r.URL.Path, "/")
		if z, ok := zips[parts[len(parts)-2]]; ok {
			_, _ = w.Write(z)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	d := NewDiagSource(nopSource{}, NewClient("tok", srv.URL), nil)
	capped, err := d.RunTests(context.Background(), "o/r", 7, nil)
	if err != nil || len(capped.ByJob) != maxArtifactReads {
		t.Fatalf("capped scan read %d jobs, err %v", len(capped.ByJob), err)
	}
	got, err := d.RunTests(model.WithEveryJobTests(context.Background()), "o/r", 7, nil)
	if err != nil || len(got.ByJob) != maxArtifactReads+2 {
		t.Fatalf("every-job read %d jobs, err %v", len(got.ByJob), err)
	}
	c := got.ByJob[103]
	if len(c) != 1 || c[0].Name != "Test3" || c[0].DurationS != 3 {
		t.Fatalf("job 103 = %+v", c)
	}
}
