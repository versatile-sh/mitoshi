package flaky

import (
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

var t0 = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

func obs(repo, name string, run int64, sha string, status model.TestStatus, hours int) Observation {
	return Observation{Repo: repo, Workflow: "ci", Suite: "pkg", Name: name, RunID: run, Attempt: 1, SHA: sha, At: t0.Add(time.Duration(hours) * time.Hour), Status: status}
}

func TestRankCountsCommitsThatFailedAndPassed(t *testing.T) {
	t.Parallel()
	got := Rank([]Observation{
		obs("o/r", "TestA", 1, "aaa", model.TestFailed, 0),
		obs("o/r", "TestA", 2, "aaa", model.TestPassed, 1),
		obs("o/r", "TestA", 3, "bbb", model.TestPassed, 2),
		obs("o/r", "TestA", 4, "ccc", model.TestError, 3),
		obs("o/r", "TestA", 5, "ccc", model.TestPassed, 4),
		obs("o/r", "TestSteady", 1, "aaa", model.TestFailed, 0),
		obs("o/r", "TestSteady", 2, "aaa", model.TestFailed, 1),
		obs("o/r", "TestGreen", 1, "aaa", model.TestPassed, 0),
	})
	if len(got) != 1 {
		t.Fatalf("ranked %d tests, want only the flaky one: %+v", len(got), got)
	}
	a := got[0]
	if a.Name != "TestA" || a.Flips != 2 || a.SHAs != 3 || a.Runs != 5 {
		t.Fatalf("TestA = %+v", a)
	}
	if a.FlipRate < 0.66 || a.FlipRate > 0.67 {
		t.Errorf("flip rate = %v", a.FlipRate)
	}
	if !a.LastSeen.Equal(t0.Add(4*time.Hour)) || !a.LastFlip.Equal(t0.Add(4*time.Hour)) {
		t.Errorf("last seen %v last flip %v", a.LastSeen, a.LastFlip)
	}
}

func TestRankIgnoresDifferentWorkflowsSkippedAndShaless(t *testing.T) {
	t.Parallel()
	other := obs("o/r", "TestA", 2, "aaa", model.TestPassed, 1)
	other.Workflow = "nightly"
	skipped := obs("o/r", "TestA", 3, "aaa", model.TestSkipped, 2)
	noSHA1 := obs("o/r", "TestB", 4, "", model.TestFailed, 3)
	noSHA2 := obs("o/r", "TestB", 5, "", model.TestPassed, 4)
	got := Rank([]Observation{obs("o/r", "TestA", 1, "aaa", model.TestFailed, 0), other, skipped, noSHA1, noSHA2})
	if len(got) != 0 {
		t.Fatalf("want no flips, got %+v", got)
	}
}

func TestRankCountsAFailThenPassInsideOneReport(t *testing.T) {
	t.Parallel()
	o := obs("o/r", "TestA", 1, "aaa", model.TestPassed, 0)
	o.InReport = true
	got := Rank([]Observation{o})
	if len(got) != 1 || got[0].Flips != 1 || got[0].FlipRate != 1 {
		t.Fatalf("got %+v", got)
	}
}

func TestRankOrdersByFlipsThenRateThenRecency(t *testing.T) {
	t.Parallel()
	var in []Observation
	flip := func(repo, name string, n int, hour int) {
		for i := 0; i < n; i++ {
			sha := name + string(rune('a'+i))
			in = append(in, obs(repo, name, int64(100+i*2), sha, model.TestFailed, hour+i), obs(repo, name, int64(101+i*2), sha, model.TestPassed, hour+i))
		}
	}
	flip("o/r", "TestTwo", 2, 0)
	flip("o/r", "TestOne", 1, 10)
	flip("o/z", "TestOne", 1, 0)
	got := Rank(in)
	var names []string
	for _, g := range got {
		names = append(names, g.Repo+":"+g.Name)
	}
	want := []string{"o/r:TestTwo", "o/r:TestOne", "o/z:TestOne"}
	if len(names) != 3 || names[0] != want[0] || names[1] != want[1] || names[2] != want[2] {
		t.Fatalf("order = %v", names)
	}
}

func TestHistoryIsNewestFirstAndMarksFlips(t *testing.T) {
	t.Parallel()
	in := []Observation{
		obs("o/r", "TestA", 1, "aaa", model.TestFailed, 0),
		obs("o/r", "TestA", 2, "aaa", model.TestPassed, 1),
		obs("o/r", "TestA", 3, "bbb", model.TestPassed, 2),
		obs("o/r", "TestOther", 3, "bbb", model.TestFailed, 2),
	}
	in[2].Number = 812
	h := History(in, "o/r", "pkg", "TestA")
	if len(h) != 3 || h[0].RunID != 3 || h[2].RunID != 1 {
		t.Fatalf("history = %+v", h)
	}
	if h[0].RunNumber != 812 {
		t.Errorf("the newest run has number %d, want 812", h[0].RunNumber)
	}
	if h[0].Flip || !h[1].Flip || !h[2].Flip {
		t.Errorf("flip marks = %+v", h)
	}
}

func TestHistoryTellsWhichRunOfACommitNeededARetry(t *testing.T) {
	t.Parallel()
	retried := obs("o/r", "TestA", 2, "aaa", model.TestPassed, 1)
	retried.InReport = true
	h := History([]Observation{obs("o/r", "TestA", 1, "aaa", model.TestPassed, 0), retried}, "o/r", "pkg", "TestA")
	if len(h) != 2 || !h[0].Flip || !h[1].Flip {
		t.Fatalf("history = %+v, want two runs of a commit that flipped", h)
	}
	if !h[0].Retried || h[1].Retried {
		t.Errorf("retried = %v and %v, want only the run whose report shows it", h[0].Retried, h[1].Retried)
	}
}

func TestHistoryIsCapped(t *testing.T) {
	t.Parallel()
	var in []Observation
	for i := 0; i < MaxHistory+20; i++ {
		in = append(in, obs("o/r", "TestA", int64(i+1), "s", model.TestPassed, i))
	}
	if n := len(History(in, "o/r", "pkg", "TestA")); n != MaxHistory {
		t.Fatalf("history length = %d", n)
	}
}
