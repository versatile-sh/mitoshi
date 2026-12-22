package store

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func quarantineOf(t *testing.T, s model.Store) model.QuarantineStore {
	t.Helper()
	q, ok := s.(model.QuarantineStore)
	if !ok {
		t.Fatalf("%T keeps no quarantine", s)
	}
	return q
}

func entry(repo, suite, name string) model.QuarantineEntry {
	return model.QuarantineEntry{Repo: repo, Suite: suite, Name: name, File: "a_test.go", Reason: "tracked in an issue", Actor: "alice", At: base}
}

func TestQuarantineRoundTripAndIdempotency(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for _, b := range backends() {
		t.Run(b.name, func(t *testing.T) {
			q := quarantineOf(t, b.open(t))
			repo := freshOwner() + "/App"
			got, err := q.ListQuarantine(ctx, repo)
			if err != nil || len(got) != 0 {
				t.Fatalf("empty store: %v %v", got, err)
			}
			added, err := q.PutQuarantine(ctx, entry(repo, "pkg", "TestB"))
			if err != nil || !added {
				t.Fatalf("first put: %v %v", added, err)
			}
			again, until := entry(repo, "pkg", "TestB"), base.Add(48*time.Hour).UTC()
			again.Actor, again.Reason, again.Stack, again.Until, again.At = "bob", "a race, see the issue", "go", &until, base.Add(time.Hour)
			if added, err := q.PutQuarantine(ctx, again); err != nil || added {
				t.Fatalf("repeated put: %v %v", added, err)
			}
			must(t, func() error { _, err := q.PutQuarantine(ctx, entry(repo, "pkg", "TestA")); return err }())
			got, err = q.ListQuarantine(ctx, strings.ToLower(repo))
			if err != nil || len(got) != 2 || got[0].Name != "TestA" || got[1].Name != "TestB" {
				t.Fatalf("list = %+v err = %v", got, err)
			}
			if b := got[1]; b.Actor != "bob" || b.Reason != again.Reason || b.Stack != "go" || b.Until == nil || !b.Until.Equal(until) || !b.At.Equal(base) {
				t.Errorf("a repeated put changes who, why and until when, and not since when: %+v", b)
			}
			if a := got[0]; a.Until != nil || a.Stack != "" || a.Actor != "alice" {
				t.Errorf("an entry without an end = %+v", a)
			}
			if removed, err := q.DeleteQuarantine(ctx, repo, "pkg", "TestB"); err != nil || !removed {
				t.Fatalf("delete: %v %v", removed, err)
			}
			if removed, err := q.DeleteQuarantine(ctx, repo, "pkg", "TestB"); err != nil || removed {
				t.Fatalf("second delete: %v %v", removed, err)
			}
			got, _ = q.ListQuarantine(ctx, repo)
			if len(got) != 1 || got[0].Name != "TestA" {
				t.Fatalf("after delete = %+v", got)
			}
			other, _ := q.ListQuarantine(ctx, freshOwner()+"/App")
			if len(other) != 0 {
				t.Fatalf("another repository sees %+v", other)
			}
		})
	}
}

func TestQuarantineRefusesInvalidEntriesAndForeignTenants(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for _, b := range backends() {
		t.Run(b.name, func(t *testing.T) {
			q := quarantineOf(t, b.open(t))
			repo := freshOwner() + "/app"
			bad := []model.QuarantineEntry{
				entry(repo, "pkg", ""),
				entry("not-a-repo", "pkg", "T"),
				entry(repo, "pkg", strings.Repeat("n", maxQuarantineKey+1)),
				func() model.QuarantineEntry { e := entry(repo, "pkg", "T"); e.Actor = ""; return e }(),
				func() model.QuarantineEntry {
					e := entry(repo, "pkg", "T")
					e.Reason = strings.Repeat("r", model.MaxQuarantineReason+1)
					return e
				}(),
			}
			for i, e := range bad {
				if added, err := q.PutQuarantine(ctx, e); err == nil || added {
					t.Errorf("entry %d accepted", i)
				}
			}
			scoped := WithTenant(ctx, "someone-else")
			if _, err := q.ListQuarantine(scoped, repo); !errors.Is(err, ErrTenantMismatch) {
				t.Errorf("list in another tenant: %v", err)
			}
			if _, err := q.PutQuarantine(scoped, entry(repo, "pkg", "T")); !errors.Is(err, ErrTenantMismatch) {
				t.Errorf("put in another tenant: %v", err)
			}
			if _, err := q.DeleteQuarantine(scoped, repo, "pkg", "T"); !errors.Is(err, ErrTenantMismatch) {
				t.Errorf("delete in another tenant: %v", err)
			}
		})
	}
}

func TestAFullQuarantineStillTakesChanges(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for _, b := range backends() {
		t.Run(b.name, func(t *testing.T) {
			q := quarantineOf(t, b.open(t))
			repo := freshOwner() + "/app"
			for i := range maxQuarantined {
				must(t, func() error { _, err := q.PutQuarantine(ctx, entry(repo, "pkg", "Test"+strconv.Itoa(i))); return err }())
			}
			if added, err := q.PutQuarantine(ctx, entry(repo, "pkg", "TestMore")); added || !errors.Is(err, model.ErrQuarantineFull) {
				t.Errorf("one more: %v %v", added, err)
			}
			if added, err := q.PutQuarantine(ctx, entry(repo, "pkg", "Test7")); added || err != nil {
				t.Errorf("a change of one that is there: %v %v", added, err)
			}
		})
	}
}

func TestQuarantineConcurrentPutsKeepOneEntry(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for _, b := range backends() {
		t.Run(b.name, func(t *testing.T) {
			q := quarantineOf(t, b.open(t))
			repo := freshOwner() + "/app"
			var wg sync.WaitGroup
			wins := make(chan bool, 8)
			for i := 0; i < 8; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					added, err := q.PutQuarantine(ctx, entry(repo, "pkg", "TestRace"))
					if err != nil {
						t.Error(err)
					}
					wins <- added
				}()
			}
			wg.Wait()
			close(wins)
			n := 0
			for w := range wins {
				if w {
					n++
				}
			}
			if got, _ := q.ListQuarantine(ctx, repo); n != 1 || len(got) != 1 {
				t.Fatalf("%d winners, list = %+v", n, got)
			}
		})
	}
}

func TestQuarantineFileSurvivesReopenAndLeavesNoDirtyRepository(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir := t.TempDir()
	repo := freshOwner() + "/app"
	q := quarantineOf(t, mustOpen(t, "file:"+dir))
	must(t, func() error { _, err := q.PutQuarantine(ctx, entry(repo, "pkg", "T")); return err }())
	st := mustOpen(t, "file:"+dir)
	got, err := quarantineOf(t, st).ListQuarantine(ctx, repo)
	if err != nil || len(got) != 1 {
		t.Fatalf("reopened: %+v %v", got, err)
	}
	if n, err := st.Prune(ctx, base); err != nil || n != 0 {
		t.Fatalf("prune = %d, %v", n, err)
	}
}
