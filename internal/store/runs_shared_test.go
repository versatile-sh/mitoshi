package store

import (
	"context"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func openRevisioned(t *testing.T) *postgres {
	t.Helper()
	return openAppRoleStore(t)
}

func TestUpsertRunBumpsRevisionOnlyWhenTheRunChanged(t *testing.T) {
	p := openRevisioned(t)
	ctx := context.Background()
	repo := freshOwner() + "/app"
	r := mkRun(repo, 1, 1, base)
	r.Status, r.Conclusion = model.StatusInProgress, ""
	r.UpdatedAt = base.Add(time.Minute)
	first, err := p.UpsertRun(ctx, r)
	must(t, err)
	if !first.Applied || first.Rev != 1 {
		t.Fatalf("first write = %+v", first)
	}
	again, err := p.UpsertRun(ctx, r)
	must(t, err)
	if again.Applied {
		t.Fatalf("an unchanged run must not bump the revision: %+v", again)
	}
	r.Status, r.Conclusion = model.StatusCompleted, model.ConclusionSuccess
	r.UpdatedAt = base.Add(2 * time.Minute)
	next, err := p.UpsertRun(ctx, r)
	must(t, err)
	if !next.Applied || next.Rev != 2 {
		t.Fatalf("changed write = %+v", next)
	}
}

func TestUpsertRunRefusesAnOlderGitHubUpdate(t *testing.T) {
	p := openRevisioned(t)
	ctx := context.Background()
	repo := freshOwner() + "/app"
	newer := mkRun(repo, 1, 1, base)
	newer.UpdatedAt = base.Add(5 * time.Minute)
	_, err := p.UpsertRun(ctx, newer)
	must(t, err)
	older := newer
	older.Status, older.Conclusion = model.StatusInProgress, ""
	older.UpdatedAt = base.Add(time.Minute)
	w, err := p.UpsertRun(ctx, older)
	must(t, err)
	if w.Applied {
		t.Fatalf("an older update was applied: %+v", w)
	}
	got, rev, ok, err := p.GetRunRev(ctx, newer.RunRef)
	must(t, err)
	if !ok || rev != 1 || got.Status != model.StatusCompleted {
		t.Fatalf("stored run moved backwards: ok=%v rev=%d status=%s", ok, rev, got.Status)
	}
}

func TestUpsertRunKeepsStoredJobsWhenTheWriteHasNone(t *testing.T) {
	p := openRevisioned(t)
	ctx := context.Background()
	repo := freshOwner() + "/app"
	full := mkRun(repo, 1, 1, base)
	full.UpdatedAt = base.Add(time.Minute)
	full.Jobs = []model.Job{{ID: 10, Name: "build", Status: model.StatusCompleted}}
	_, err := p.UpsertRun(ctx, full)
	must(t, err)
	bare := full
	bare.Jobs = nil
	bare.Title = "renamed"
	bare.UpdatedAt = base.Add(2 * time.Minute)
	w, err := p.UpsertRun(ctx, bare)
	must(t, err)
	if !w.Applied {
		t.Fatalf("a changed run was refused: %+v", w)
	}
	got, _, _, err := p.GetRunRev(ctx, full.RunRef)
	must(t, err)
	if got.Title != "renamed" || len(got.Jobs) != 1 {
		t.Fatalf("title=%q jobs=%d", got.Title, len(got.Jobs))
	}
}

func TestGetRunRevReadsTheLatestAttemptWhenNoneIsGiven(t *testing.T) {
	p := openRevisioned(t)
	ctx := context.Background()
	repo := freshOwner() + "/app"
	for attempt := 1; attempt <= 2; attempt++ {
		r := mkRun(repo, 1, attempt, base)
		r.UpdatedAt = base.Add(time.Duration(attempt) * time.Minute)
		_, err := p.UpsertRun(ctx, r)
		must(t, err)
	}
	got, _, ok, err := p.GetRunRev(ctx, model.RunRef{Provider: "github", Repo: repo, ID: 1})
	must(t, err)
	if !ok || got.Attempt != 2 {
		t.Fatalf("latest attempt = %d ok=%v", got.Attempt, ok)
	}
}

func TestUpsertRunStaysInsideItsTenant(t *testing.T) {
	p := openRevisioned(t)
	a, b := freshOwner(), freshOwner()
	r := mkRun(b+"/app", 1, 1, base)
	if _, err := p.UpsertRun(WithTenant(context.Background(), a), r); err == nil {
		t.Fatal("a run of another tenant was written")
	}
}

func TestClaimIsWonOncePerRunAttempt(t *testing.T) {
	p := openRevisioned(t)
	ctx := context.Background()
	ref := mkRun(freshOwner()+"/app", 1, 1, base).RunRef
	first, err := p.Claim(ctx, ref)
	must(t, err)
	second, err := p.Claim(ctx, ref)
	must(t, err)
	if !first || second {
		t.Fatalf("claims = %v then %v", first, second)
	}
	ref.Attempt = 2
	if again, err := p.Claim(ctx, ref); err != nil || !again {
		t.Fatalf("a new attempt must be claimable: %v %v", again, err)
	}
}
