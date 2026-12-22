package server

import (
	"context"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cli"
	"github.com/versatile-sh/mitoshi/internal/live"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestWatchDefaultsToBackgroundSyncAndServeDoesNot(t *testing.T) {
	t.Parallel()
	parse := func(args ...string) *localFlags {
		f := &localFlags{}
		c := f.define(cli.New("watch", "", ""), true)
		if _, _, ok := c.Read(args, io.Discard, io.Discard); !ok {
			t.Fatal("wrong flags")
		}
		f.markSet(c)
		return f
	}
	f := parse()
	defaultWatchSync(f)
	if f.syncMode != "background" {
		t.Fatalf("watch default = %q", f.syncMode)
	}
	f = parse("--sync=on-demand")
	defaultWatchSync(f)
	if f.syncMode != "on-demand" {
		t.Fatalf("explicit flag lost: %q", f.syncMode)
	}
	if f = parse(); f.syncMode != "" {
		t.Fatalf("serve default = %q, want the config or on-demand", f.syncMode)
	}
}

type listSource struct{}

func (listSource) Provider() string { return "fake" }
func (listSource) ListRuns(context.Context, string, model.ListOptions) ([]model.Run, error) {
	return []model.Run{{RunRef: model.RunRef{Provider: "fake", Repo: "o/a", ID: 1, Attempt: 1}, Status: model.StatusCompleted}}, nil
}
func (listSource) GetRun(context.Context, string, int64, int) (model.Run, error) {
	return model.Run{}, nil
}
func (listSource) History(context.Context, model.Run, int) ([]model.Run, error) { return nil, nil }

func TestRunsRequestOnAnOnDemandServerTriggersTheFirstSyncSoNoSkeletonSticks(t *testing.T) {
	t.Parallel()
	p := live.New(live.Options{Repos: []string{"o/a"}, Source: listSource{}, OnDemand: func(string) bool { return true }})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = p.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	s := New(Deps{Hub: p, UI: testUI}, Options{Repos: []string{"o/a"}})

	before, _ := p.Sync("o/a")
	if !before.Syncing || before.Stored != 0 {
		t.Fatalf("before any request = %+v, want syncing with nothing stored", before)
	}
	if rec := do(s.Handler(), http.MethodGet, "/api/runs?repo=o/a", nil); rec.Code != http.StatusOK {
		t.Fatalf("runs status = %d", rec.Code)
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		got, _ := p.Sync("o/a")
		if !got.Syncing && got.SyncedAt != nil && got.Stored == 1 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the runs request never completed the first sync: %+v", got)
		}
		time.Sleep(5 * time.Millisecond)
	}
}
