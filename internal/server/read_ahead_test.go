package server

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/server/answers"
)

func (g *pageGitHub) askedOf(repo string) []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	var out []string
	for _, p := range g.asked {
		if strings.HasPrefix(p, "/repos/"+repo+"/") {
			out = append(out, p)
		}
	}
	return out
}

func TestWhatAPageReadsBeforeAClickCostsGitHubNothing(t *testing.T) {
	ownFolders(t)
	gh, dir := newPageGitHub(t), t.TempDir()
	first := serveFor(t, gh.URL, dir)
	first.refresh(t, "repo=o/r")
	first.stop()

	anHourLater(t, dir)
	s := serveFor(t, gh.URL, dir)
	before := gh.askedOf("o/r")
	for _, p := range []struct{ path, shows string }{
		{"/api/runs?repo=o/r", `"id":100`},
		{"/api/runs?repo=o/r&limit=200&since=7d", `"id":100`},
		{"/api/failures?since=7d", `"failed":1`},
	} {
		if code, body := s.get(t, p.path, answers.Held); code != http.StatusOK || !strings.Contains(body, p.shows) {
			t.Errorf("%s = %d %.300s, want %s", p.path, code, body, p.shows)
		}
	}
	time.Sleep(200 * time.Millisecond)
	if after := gh.askedOf("o/r"); !slices.Equal(before, after) {
		t.Errorf("GitHub was asked for %v", after[len(before):])
	}

	if code, body := s.get(t, "/api/run/artifacts?repo=o/r&id=100&attempt=1", answers.Held); code != http.StatusOK {
		t.Fatalf("artifacts = %d %.300s", code, body)
	}
	if after := gh.askedOf("o/r"); len(after) == len(before) {
		t.Error("a list that nobody read before came without GitHub: this test sees no request")
	}
}
