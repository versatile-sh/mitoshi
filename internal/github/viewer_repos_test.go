package github

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func viewerServer(t *testing.T, pages [][]string, hits *atomic.Int32) *Client {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if !strings.Contains(r.URL.RequestURI(), "affiliation=owner,collaborator,organization_member") {
			t.Errorf("asked for %s, want every affiliation", r.URL.RequestURI())
		}
		page := 1
		_, _ = fmt.Sscanf(r.URL.Query().Get("page"), "%d", &page)
		if page < len(pages) {
			w.Header().Set("Link", fmt.Sprintf(`<%s/user/repos?affiliation=owner,collaborator,organization_member&sort=pushed&per_page=100&page=%d>; rel="next"`, srv.URL, page+1))
		}
		var items []string
		if page <= len(pages) {
			for _, n := range pages[page-1] {
				items = append(items, fmt.Sprintf(`{"full_name":%q,"archived":%t}`, n, strings.HasPrefix(n, "x/")))
			}
		}
		_, _ = fmt.Fprintf(w, "[%s]", strings.Join(items, ","))
	}))
	t.Cleanup(srv.Close)
	return NewClient("t", srv.URL)
}

func TestViewerRepos(t *testing.T) {
	t.Parallel()
	four := [][]string{{"o/a", "o/b"}, {"o/c", "x/d"}, {"o/e", "o/f"}, {"o/g"}}
	for _, tc := range []struct {
		name  string
		pages [][]string
		limit int
		want  string
		more  bool
		reads int32
	}{
		{"one page costs one empty read", four[:1], 0, "o/a o/b", false, 2},
		{"every page without a limit", four, 0, "o/a o/b o/c x/d o/e o/f o/g", false, 4},
		{"a limit inside the first page", four, 1, "o/a", true, 2},
		{"a limit at the end of the pages read tells of more from the link, with no read for it", four, 4, "o/a o/b o/c x/d", true, 2},
		{"a limit equal to everything", four[:2], 4, "o/a o/b o/c x/d", false, 2},
		{"a limit past the first pages", four, 5, "o/a o/b o/c x/d o/e", true, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var hits atomic.Int32
			repos, more, err := viewerServer(t, tc.pages, &hits).ViewerRepos(context.Background(), tc.limit)
			if err != nil {
				t.Fatal(err)
			}
			names := make([]string, len(repos))
			for i, r := range repos {
				names[i] = r.FullName
				if r.Archived != strings.HasPrefix(r.FullName, "x/") {
					t.Errorf("%s archived = %t", r.FullName, r.Archived)
				}
			}
			if got := strings.Join(names, " "); got != tc.want || more != tc.more || hits.Load() != tc.reads {
				t.Fatalf("got %q more=%t in %d reads, want %q more=%t in %d", got, more, hits.Load(), tc.want, tc.more, tc.reads)
			}
		})
	}
}

func TestViewerReposReadsTheFirstPagesTogether(t *testing.T) {
	t.Parallel()
	var started atomic.Int32
	both := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if started.Add(1) == firstPages {
			close(both)
		}
		select {
		case <-both:
			_, _ = fmt.Fprintf(w, `[{"full_name":"o/%s"}]`, r.URL.Query().Get("page"))
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	repos, _, err := NewClient("t", srv.URL).ViewerRepos(ctx, 0)
	if err != nil || len(repos) != 2 || repos[0].FullName != "o/1" || repos[1].FullName != "o/2" {
		t.Fatalf("repos = %+v, err = %v", repos, err)
	}
}

func TestViewerReposFailsWithTheErrorOfAPage(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") == "2" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		<-r.Context().Done()
	}))
	t.Cleanup(srv.Close)
	if _, _, err := NewClient("t", srv.URL).ViewerRepos(context.Background(), 0); ProblemOf(err) != "bad_credentials" {
		t.Fatalf("err = %v, want the refusal of the second page", err)
	}
}
