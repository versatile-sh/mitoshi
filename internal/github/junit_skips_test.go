package github

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestRunTestsSaysWhatItLeftOut(t *testing.T) {
	t.Parallel()
	many := map[string]string{}
	for i := range 501 {
		many[fmt.Sprintf("f%d.png", i)] = "x"
	}
	bodies := map[string][]byte{
		"/artifacts/3/zip": zipOf(t, many),
		"/artifacts/4/zip": zipOf(t, map[string]string{"data.json": `{"hello":1}`}),
		"/artifacts/5/zip": []byte("not a zip"),
		"/artifacts/6/zip": zipOf(t, map[string]string{"r.xml": `<testsuite name="s"><testcase name="a" classname="s"/></testsuite>`}),
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/runs/7/artifacts") {
			if r.URL.Query().Get("page") == "2" {
				_, _ = w.Write([]byte(`{"total_count":7,"artifacts":[{"id":6,"name":"junit-ok","size_in_bytes":9,"created_at":"2026-12-21T12:00:00Z"}]}`))
				return
			}
			_, _ = w.Write([]byte(`{"total_count":7,"artifacts":[
				{"id":1,"name":"junit-old","size_in_bytes":9,"expired":true},
				{"id":2,"name":"junit-huge","size_in_bytes":9999999999},
				{"id":3,"name":"junit-many","size_in_bytes":9},
				{"id":4,"name":"junit-odd","size_in_bytes":9},
				{"id":5,"name":"junit-broken","size_in_bytes":9},
				{"id":8,"name":"unrelated","size_in_bytes":99999999}]}`))
			return
		}
		for suffix, body := range bodies {
			if strings.HasSuffix(r.URL.Path, suffix) {
				_, _ = w.Write(body)
				return
			}
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	got, err := NewDiagSource(nopSource{}, NewClient("tok", srv.URL), nil).RunTests(context.Background(), "o/r", 7, []string{"*junit*"})
	if err != nil {
		t.Fatal(err)
	}
	reasons := map[string]string{}
	for _, n := range got.Skipped {
		reasons[n.Artifact] = n.Reason
	}
	want := map[string]string{
		"junit-old": model.SkipExpired, "junit-huge": model.SkipTooLarge, "junit-many": model.SkipTooManyEntries,
		"junit-odd": model.SkipUnknownFormat, "junit-broken": model.SkipFailed,
	}
	if len(reasons) != len(want) {
		t.Errorf("reasons = %v", reasons)
	}
	for name, reason := range want {
		if reasons[name] != reason {
			t.Errorf("%s = %q, want %q", name, reasons[name], reason)
		}
	}
	if len(got.Cases) != 1 || got.Cases[0].ArtifactID != 6 || got.Cases[0].ArtifactAt == nil {
		t.Errorf("the artifact of the second page was not read: %+v", got.Cases)
	}
}
