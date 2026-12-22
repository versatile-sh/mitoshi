package api

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func refsOf(repo string, n int, newest time.Time) []scanRef {
	out := make([]scanRef, n)
	for i := range out {
		out[i] = scanRef{repo: repo, rs: model.RunSummary{
			RunRef: model.RunRef{Repo: repo, ID: int64(n - i), Attempt: 1}, CreatedAt: newest.Add(-time.Duration(i) * time.Hour),
		}}
	}
	return out
}

func countRefs(refs []scanRef) map[string]int {
	out := map[string]int{}
	for _, r := range refs {
		out[r.repo]++
	}
	return out
}

func TestShareRefsKeepsEveryRepository(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	var refs []scanRef
	for _, repo := range []string{"o/a", "o/b", "o/c", "o/d"} {
		refs = append(refs, refsOf(repo, 25, at)...)
	}
	refs = append(refs, refsOf("o/quiet", 2, at)...)
	kept, cut := shareRefs(refs, 50)
	if got, want := countRefs(kept), map[string]int{"o/a": 12, "o/b": 12, "o/c": 12, "o/d": 12, "o/quiet": 2}; !maps.Equal(got, want) {
		t.Fatalf("kept = %v, want %v", got, want)
	}
	if got := slices.Sorted(maps.Keys(cut)); !slices.Equal(got, []string{"o/a", "o/b", "o/c", "o/d"}) {
		t.Errorf("cut = %v, want the four busy repositories", got)
	}
	if first := kept[0].rs; first.CreatedAt != at {
		t.Errorf("first kept run is of %v, want the newest one", first.CreatedAt)
	}
}

func TestShareRefsTakesTheNewestOfManyRepositories(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	var refs []scanRef
	refs = append(refs, refsOf("o/old", 3, at.Add(-240*time.Hour))...)
	refs = append(refs, refsOf("o/new", 3, at)...)
	refs = append(refs, refsOf("o/mid", 3, at.Add(-24*time.Hour))...)
	kept, cut := shareRefs(refs, 2)
	if got, want := countRefs(kept), map[string]int{"o/new": 1, "o/mid": 1}; !maps.Equal(got, want) {
		t.Fatalf("kept = %v, want %v", got, want)
	}
	if len(cut) != 3 {
		t.Errorf("cut = %v, want all three repositories", cut)
	}
}

func TestShareRefsLeavesASmallListAlone(t *testing.T) {
	t.Parallel()
	refs := refsOf("o/a", 3, time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC))
	kept, cut := shareRefs(refs, 3)
	if len(kept) != 3 || len(cut) != 0 {
		t.Fatalf("kept = %d, cut = %v", len(kept), cut)
	}
}

func TestScanFallsBackToTheBuiltInBound(t *testing.T) {
	t.Parallel()
	if got := (Scan{Total: 900}).or(Scan{PerRepo: 25, Total: 150}); got != (Scan{PerRepo: 25, Total: 900}) {
		t.Fatalf("scan = %+v", got)
	}
}
