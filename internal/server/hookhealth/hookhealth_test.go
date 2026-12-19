package hookhealth

import (
	"strconv"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/live"
)

func clock() (func() time.Time, func(time.Duration)) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	return func() time.Time { return now }, func(d time.Duration) { now = now.Add(d) }
}

func TestBuildDerivesStatusPerRepository(t *testing.T) {
	t.Parallel()
	now, advance := clock()
	tr := New(now)
	delivered := now()
	tr.Accepted("o/ok")
	tr.Accepted("o/stale")
	tr.Mismatch("o/bad")
	advance(time.Minute)
	tr.Mismatch("o/stale")
	src := []live.SourceInfo{
		{Repo: "o/ok", Source: live.SourceWebhook, LastDelivery: delivered},
		{Repo: "o/stale", Source: live.SourcePolling, LastDelivery: delivered},
		{Repo: "o/bad", Source: live.SourcePolling},
		{Repo: "o/new", Source: live.SourcePolling, PollInterval: 15 * time.Second},
	}
	want := map[string]string{"o/ok": StatusHealthy, "o/stale": StatusMisconfigured, "o/bad": StatusMisconfigured, "o/new": StatusNone}
	rows := tr.Build(src, nil)
	if len(rows) != 4 || rows[0].Repo != "o/bad" {
		t.Fatalf("rows = %+v", rows)
	}
	for _, r := range rows {
		if r.Status != want[r.Repo] {
			t.Errorf("%s status = %s, want %s", r.Repo, r.Status, want[r.Repo])
		}
	}
	if rows[1].PollIntervalS == nil || *rows[1].PollIntervalS != 15 {
		t.Fatalf("poll interval = %v", rows[1].PollIntervalS)
	}
	if got := rows[3]; got.Accepted != 1 || got.SignatureMismatches != 1 || got.LastMismatchAt == nil {
		t.Fatalf("counts = %+v", got)
	}
}

func TestStaleWhenDeliveriesAgedOutWithoutMismatch(t *testing.T) {
	t.Parallel()
	now, _ := clock()
	tr := New(now)
	rows := tr.Build([]live.SourceInfo{{Repo: "o/r", Source: live.SourcePolling, LastDelivery: now().Add(-time.Hour)}}, nil)
	if rows[0].Status != StatusStale {
		t.Fatalf("status = %s", rows[0].Status)
	}
}

func TestBuildHonoursTheRepoFilterAndNilTracker(t *testing.T) {
	t.Parallel()
	var tr *Tracker
	tr.Accepted("o/r")
	tr.Mismatch("")
	rows := tr.Build([]live.SourceInfo{{Repo: "o/a"}, {Repo: "o/b"}}, func(r string) bool { return r == "o/b" })
	if len(rows) != 1 || rows[0].Repo != "o/b" || tr.Totals().Accepted != 0 {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestTotalsCountAnonymousMismatchesAndCapRepos(t *testing.T) {
	t.Parallel()
	now, _ := clock()
	tr := New(now)
	tr.Mismatch("")
	for i := 0; i < maxRepos+10; i++ {
		tr.Rejected("o/" + strconv.Itoa(i))
	}
	tot := tr.Totals()
	if tot.SignatureMismatches != 1 || tot.Rejected != maxRepos+10 || tot.LastMismatchAt == nil {
		t.Fatalf("totals = %+v", tot)
	}
	if len(tr.repos) != maxRepos {
		t.Fatalf("tracked repos = %d", len(tr.repos))
	}
}
