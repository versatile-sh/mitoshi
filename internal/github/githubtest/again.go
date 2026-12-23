package githubtest

import (
	"embed"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"
)

// What Again answers for.
const (
	AgainRepo = "versatile-sh/vtc"
	AgainID   = 50951038543
)

const quotedTime = `"` + time.RFC3339 + `"`

var (
	//go:embed testdata/again/*.json
	recorded embed.FS

	againEnded   = time.Date(2026, 12, 22, 2, 13, 56, 0, time.UTC)
	recordedTime = regexp.MustCompile(`"\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ"`)
)

// Again starts a GitHub with the recorded answers for one run: its first attempt ran 26 jobs, its second only two of them again.
// GitHub listed all 26 in both attempts.
func Again(t testing.TB) *httptest.Server {
	t.Helper()
	return AgainEnded(t, againEnded)
}

// AgainEnded is Again with every time moved, so that the second attempt ended at the given time.
func AgainEnded(t testing.TB, ended time.Time) *httptest.Server {
	t.Helper()
	read := func(name string) string {
		raw, err := recorded.ReadFile("testdata/again/" + name + ".json")
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	by := ended.UTC().Truncate(time.Second).Sub(againEnded)
	move := func(quoted string) string {
		at, err := time.Parse(quotedTime, quoted)
		if err != nil {
			t.Fatal(err)
		}
		return at.Add(by).Format(quotedTime)
	}
	first, second := read("run-1"), read("run-2")
	newest := strings.Replace(second, `"created_at":"2026-12-22T02:12:46Z"`, `"created_at":"2026-12-22T02:08:02Z"`, 1)
	base := fmt.Sprintf("/repos/%s/actions/runs/%d", AgainRepo, AgainID)
	pages := map[string]string{
		"/repos/" + AgainRepo:                   `{"full_name":"` + AgainRepo + `","default_branch":"main","permissions":{"pull":true}}`,
		"/repos/" + AgainRepo + "/actions/runs": `{"total_count":1,"workflow_runs":[` + newest + `]}`,
		base:                                    newest,
		base + "/attempts/1":                    first,
		base + "/attempts/2":                    second,
		base + "/attempts/1/jobs":               read("jobs-1"),
		base + "/attempts/2/jobs":               read("jobs-2"),
		base + "/jobs":                          read("jobs-2"),
		base + "/artifacts":                     `{"total_count":0,"artifacts":[]}`,
	}
	for path, page := range pages {
		pages[path] = recordedTime.ReplaceAllStringFunc(page, move)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page, ok := pages[r.URL.Path]
		if !ok || r.Method != http.MethodGet {
			w.WriteHeader(http.StatusNotFound)
			page = `{"message":"Not Found"}`
		}
		_, _ = io.WriteString(w, page)
	}))
	t.Cleanup(srv.Close)
	return srv
}
