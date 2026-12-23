package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/store"
)

var moment = time.Date(2026, 12, 23, 15, 0, 0, 0, time.UTC)

func at(t time.Time) func() time.Time { return func() time.Time { return t } }

func TestTheSameNumbersMakeTheSameCompany(t *testing.T) {
	a, b := newCompany(120, 30, 7, moment), newCompany(120, 30, 7, moment)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("two companies of the same numbers differ")
	}
	if c := newCompany(120, 30, 8, moment); reflect.DeepEqual(a.repos, c.repos) {
		t.Fatal("another seed made the same company")
	}
}

func TestEverySizeIsTheSameKindOfCompany(t *testing.T) {
	for _, size := range []int{200, 1000, 5000} {
		c := newCompany(size, 14, 1, moment)
		names, teams, owners, kinds := map[string]bool{}, map[string]bool{}, map[string]int{}, map[kind]int{}
		for _, r := range c.repos {
			names[strings.ToLower(r.full())] = true
			owners[r.org]++
			kinds[r.kind]++
			if r.team != "" {
				teams[r.org+"/"+r.team] = true
			}
			if len(r.runs) == 0 && r.kind == busy {
				t.Errorf("%s of %d is busy and has no runs", r.full(), size)
			}
			if len(r.runs) > 0 && r.kind == never {
				t.Errorf("%s of %d never ran and has %d runs", r.full(), size, len(r.runs))
			}
		}
		if len(names) != size || len(c.byName) != size {
			t.Errorf("%d repositories have %d names", size, len(names))
		}
		if len(owners) != 3 || len(teams) != 40 {
			t.Errorf("%d repositories have %d organizations and %d teams, want 3 and 40", size, len(owners), len(teams))
		}
		if share := kinds[busy] * 100 / size; share != 10 {
			t.Errorf("%d of 100 repositories are busy in a company of %d, want 10", share, size)
		}
	}
}

func TestEveryRunHasItsOwnNumber(t *testing.T) {
	seen := map[int64]string{}
	for _, r := range newCompany(400, 20, 1, moment).repos {
		for i, x := range r.runs {
			if was, twice := seen[x.id]; twice {
				t.Fatalf("run %d is in %s and in %s", x.id, was, r.full())
			}
			if seen[x.id] = r.full(); i > 0 && x.start.Before(r.runs[i-1].start) {
				t.Fatalf("the runs of %s are not in order", r.full())
			}
		}
	}
}

func TestTheClientReadsTheStandIn(t *testing.T) {
	c := newCompany(230, 20, 1, moment)
	hub := httptest.NewServer(newStandIn(c, at(moment), 0).handler())
	defer hub.Close()
	ctx := context.Background()
	client := github.NewClient("t", hub.URL)
	repos, more, err := client.ViewerRepos(ctx, 0)
	if err != nil || more || len(repos) != 230 {
		t.Fatalf("the client found %d repositories (%v), want 230", len(repos), err)
	}
	i := slices.IndexFunc(c.repos, func(r *repo) bool { return r.kind == broken && len(r.known(moment)) > 40 })
	if i < 0 {
		t.Fatal("no broken repository with more than 40 runs")
	}
	of := c.repos[i]
	src := github.NewDiagSource(github.NewSource(client), client, nil)
	runs, err := src.ListRuns(ctx, of.full(), model.ListOptions{Limit: 30})
	if err != nil || len(runs) != 30 {
		t.Fatalf("the client listed %d runs of %s (%v), want 30", len(runs), of.full(), err)
	}
	for _, listed := range runs {
		if listed.Conclusion != model.ConclusionFailure {
			continue
		}
		full, err := src.GetRun(ctx, of.full(), listed.ID, listed.Attempt)
		if err != nil {
			t.Fatal(err)
		}
		for _, j := range full.Jobs {
			if j.Conclusion != model.ConclusionFailure {
				continue
			}
			got, err := src.JobLog(ctx, of.full(), j.ID, true)
			if err != nil || !strings.Contains(got.Text, "##[error]") {
				t.Fatalf("the log of the failed job says %q (%v)", got.Text, err)
			}
			return
		}
		t.Fatalf("run %d of %s failed without a failed job", full.ID, of.full())
	}
	t.Fatalf("no failed run among the newest 30 of %s, a broken repository", of.full())
}

func TestAFilledStoreAnswersWithoutGitHub(t *testing.T) {
	ctx := context.Background()
	c := newCompany(40, 10, 1, moment)
	st, err := store.Open("file:" + filepath.Join(t.TempDir(), "store"))
	if err != nil {
		t.Fatal(err)
	}
	if err := fill(ctx, st, newStandIn(c, at(moment), 0), true); err != nil {
		t.Fatal(err)
	}
	cache := st.(model.Cache)
	for _, r := range c.repos {
		entry, ok, err := cache.GetCache(ctx, rowsKind, r.full())
		var rows []model.RunSummary
		if err != nil || !ok || json.Unmarshal(entry.Body, &rows) != nil {
			t.Fatalf("%s has no rows (%v)", r.full(), err)
		}
		if want := min(len(r.known(moment)), rowsKept); len(rows) != want {
			t.Errorf("%s has %d rows, want %d", r.full(), len(rows), want)
		}
		kept, err := st.ListRuns(ctx, r.full(), model.ListOptions{Limit: 1000})
		if want := min(len(r.known(moment)), 1000); err != nil || len(kept) != want {
			t.Errorf("%s has %d runs in the store (%v), want %d", r.full(), len(kept), err, want)
		}
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
}
