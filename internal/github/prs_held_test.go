package github

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestHeldPullRequestIsFoundInThePagesOfTheList(t *testing.T) {
	t.Parallel()
	for state, limit := range map[string]int{"open": 100, "closed": 50} {
		p := newPRTestSource(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !strings.HasSuffix(r.URL.Path, "/pulls") {
				http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
				return
			}
			_, _ = fmt.Fprint(w, `[{"number":8,"title":"in the list","state":"open","head":{"ref":"feat","sha":"abc1234"},"base":{"ref":"main"},"updated_at":"2026-12-20T09:00:00Z"}]`)
		}))
		if _, err := p.PullRequestsPage(t.Context(), "o/r", state, limit, ""); err != nil {
			t.Fatal(err)
		}
		if pr, _, ok := p.HeldPullRequest(t.Context(), "o/r", 8); !ok || pr.Title != "in the list" {
			t.Errorf("%d %s ones: %+v, %v", limit, state, pr, ok)
		}
	}
}

func TestHeldPullRequestAnswersFromWhatWasReadAndNeverAsks(t *testing.T) {
	t.Parallel()
	const sha = "0123456789abcdef0123456789abcdef01234567"
	var asked atomic.Int32
	p := newPRTestSource(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		one := func(number int, title, at string) string {
			return fmt.Sprintf(`{"number":%d,"title":%q,"state":"open","user":{"login":"octocat"},"head":{"ref":"feat","sha":%q},"base":{"ref":"main"},"updated_at":%q}`, number, title, sha, at)
		}
		switch {
		case strings.HasSuffix(r.URL.Path, "/pulls/7"):
			_, _ = fmt.Fprint(w, one(7, "from its own answer", "2026-12-20T10:00:00Z"))
		case strings.HasSuffix(r.URL.Path, "/pulls"):
			_, _ = fmt.Fprintf(w, `[%s,%s]`, one(7, "from a list", "2026-12-20T09:00:00Z"), one(8, "only in a list", "2026-12-20T09:00:00Z"))
		case strings.HasSuffix(r.URL.Path, "/check-runs"):
			if r.URL.Query().Get("page") == "2" {
				_, _ = fmt.Fprint(w, `{"check_runs":[{"name":"test","status":"completed","conclusion":"failure"}]}`)
				return
			}
			w.Header().Set("Link", fmt.Sprintf(`<http://%s%s?per_page=100&page=2>; rel="next"`, r.Host, r.URL.Path))
			_, _ = fmt.Fprint(w, `{"check_runs":[{"name":"lint","status":"completed","conclusion":"success"},{"name":"mitoshi sampler · test","status":"queued"}]}`)
		default:
			http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
		}
	}))
	ctx := context.Background()
	if _, _, ok := p.HeldPullRequest(ctx, "o/r", 7); ok || asked.Load() != 0 {
		t.Errorf("a pull request that nobody read is held, after %d requests", asked.Load())
	}
	if _, err := p.PullRequestsPage(ctx, "o/r", "open", 100, ""); err != nil {
		t.Fatal(err)
	}
	if pr, _, ok := p.HeldPullRequest(ctx, "O/R", 8); !ok || pr.Title != "only in a list" || pr.HeadSHA != sha {
		t.Errorf("from the list: %+v, %v", pr, ok)
	}
	if _, _, err := p.PullRequestDetail(ctx, "o/r", 7); err != nil {
		t.Fatal(err)
	}
	before := asked.Load()
	pr, checks, ok := p.HeldPullRequest(ctx, "o/r", 7)
	if !ok || pr.Title != "from its own answer" || pr.Author != "octocat" || pr.Branch != "feat" || pr.Base != "main" || pr.State != model.PRStateOpen {
		t.Errorf("its own answer: %+v, %v", pr, ok)
	}
	if len(checks) != 2 || checks[0].Name != "lint" || checks[1].Name != "test" {
		t.Errorf("its checks: %+v", checks)
	}
	for _, c := range []struct {
		repo   string
		number int
	}{{"o/r", 9}, {"o/r", 0}, {"o/r", -7}, {"o/other", 7}, {"../r", 7}, {"", 7}} {
		if pr, _, ok := p.HeldPullRequest(ctx, c.repo, c.number); ok {
			t.Errorf("%+v is held: %+v", c, pr)
		}
	}
	if n := asked.Load() - before; n != 0 {
		t.Errorf("%d requests for what is held", n)
	}
}
