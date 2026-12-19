package github

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func viewerServer(t *testing.T, pages [][]string, hits *[]string) *Client {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*hits = append(*hits, r.URL.RequestURI())
		page := 1
		_, _ = fmt.Sscanf(r.URL.Query().Get("page"), "%d", &page)
		if page < len(pages) {
			w.Header().Set("Link", fmt.Sprintf(`<%s/user/repos?affiliation=owner,collaborator,organization_member&sort=pushed&per_page=100&page=%d>; rel="next"`, srv.URL, page+1))
		}
		var items []string
		for _, n := range pages[page-1] {
			items = append(items, fmt.Sprintf(`{"full_name":%q,"archived":%t}`, n, strings.HasPrefix(n, "x/")))
		}
		_, _ = fmt.Fprintf(w, "[%s]", strings.Join(items, ","))
	}))
	t.Cleanup(srv.Close)
	return NewClient("t", srv.URL)
}

func TestViewerReposFollowsPagesAndAsksForEveryAffiliation(t *testing.T) {
	t.Parallel()
	var hits []string
	c := viewerServer(t, [][]string{{"o/a", "o/b"}, {"o/c", "x/d"}}, &hits)
	repos, more, err := c.ViewerRepos(context.Background(), 0)
	if err != nil || more {
		t.Fatalf("err=%v more=%v", err, more)
	}
	if len(repos) != 4 || repos[3].FullName != "x/d" || !repos[3].Archived {
		t.Fatalf("repos = %+v", repos)
	}
	if len(hits) != 2 || !strings.Contains(hits[0], "affiliation=owner,collaborator,organization_member") {
		t.Fatalf("hits = %v", hits)
	}
}

func TestViewerReposStopsAtTheLimit(t *testing.T) {
	t.Parallel()
	var hits []string
	c := viewerServer(t, [][]string{{"o/a", "o/b"}, {"o/c", "o/d"}}, &hits)
	repos, more, err := c.ViewerRepos(context.Background(), 2)
	if err != nil || !more || len(repos) != 2 {
		t.Fatalf("repos=%d more=%v err=%v", len(repos), more, err)
	}
}
