package fleet

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/live"
	"github.com/versatile-sh/mitoshi/internal/model"
)

type syncingHub struct{ *fakeHub }

func (syncingHub) Sync(repo string) (model.RepoSync, bool) {
	return model.RepoSync{Repo: repo, Syncing: true}, true
}

func (syncingHub) RunJobs(_ context.Context, repo string, id int64, attempt int) (model.Run, error) {
	return model.Run{RunRef: model.RunRef{Repo: repo, ID: id, Attempt: attempt}}, nil
}

func (syncingHub) Held(repo string, id int64, attempt int) (model.RunView, bool) {
	return model.RunView{Run: model.Run{RunRef: model.RunRef{Repo: repo, ID: id, Attempt: attempt}}}, true
}

func (syncingHub) Known(repo string, id int64, attempt int) (model.RunView, bool) {
	return model.RunView{Run: model.Run{RunRef: model.RunRef{Repo: repo, ID: id, Attempt: attempt}, Status: model.StatusInProgress}}, true
}

func (syncingHub) List(_ context.Context, repo string) []model.RunSummary {
	return []model.RunSummary{{RunRef: model.RunRef{Repo: repo, ID: 7}}}
}

func (syncingHub) RefreshRun(_ context.Context, repo string, id int64, attempt int) (model.RunView, error) {
	return model.RunView{Run: model.Run{RunRef: model.RunRef{Repo: repo, ID: id, Attempt: attempt}}}, nil
}

func (syncingHub) Glance(_ context.Context, repo string, id int64, held model.Glimpse, _ time.Duration) (model.Glimpse, error) {
	held.Run.RunRef = model.RunRef{Repo: repo, ID: id}
	return held, nil
}

func TestFleetLooksAtAFollowedRunOnlyWhereItsRepositoryIsRead(t *testing.T) {
	t.Parallel()
	f := New(syncingHub{newFakeHub()}, []string{"o/a"}, nil)
	if got, err := f.Glance(t.Context(), "o/a", 7, model.Glimpse{ExpectedS: 5}, time.Minute); err != nil || got.Run.ID != 7 || got.ExpectedS != 5 {
		t.Errorf("glance = %+v, %v", got, err)
	}
	if _, err := New(newFakeHub(), []string{"o/a"}, nil).Glance(t.Context(), "o/a", 7, model.Glimpse{}, time.Minute); !errors.Is(err, live.ErrNotFollowed) {
		t.Errorf("a hub that cannot look: %v, want ErrNotFollowed", err)
	}
}

func TestFleetForwardsAnswersAndRefreshesToTheHubThatFollowsTheRepository(t *testing.T) {
	t.Parallel()
	f := New(syncingHub{newFakeHub()}, []string{"o/a"}, nil)
	if rows := f.List(context.Background(), "o/a"); len(rows) != 1 || rows[0].Repo != "o/a" {
		t.Errorf("list = %+v", rows)
	}
	if v, err := f.RefreshRun(context.Background(), "o/a", 7, 2); err != nil || v.Run.ID != 7 || v.Run.Attempt != 2 {
		t.Errorf("refresh = %+v, %v", v.Run.RunRef, err)
	}
	plain := New(newFakeHub(), []string{"o/a"}, nil)
	if rows := plain.List(context.Background(), "o/a"); len(rows) != 0 {
		t.Errorf("the list of a hub without looks = %+v, want its runs", rows)
	}
	if _, err := plain.RefreshRun(context.Background(), "o/a", 7, 2); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("err = %v, want ErrUnsupported", err)
	}
}

func TestFleetForwardsHeldViewsToTheHubThatFollowsTheRepository(t *testing.T) {
	t.Parallel()
	if v, ok := New(syncingHub{newFakeHub()}, []string{"o/a"}, nil).Held("o/a", 7, 1); !ok || v.Run.ID != 7 {
		t.Errorf("held = %+v, %v", v.Run.RunRef, ok)
	}
	if v, ok := New(syncingHub{newFakeHub()}, []string{"o/a"}, nil).Known("o/a", 7, 1); !ok || v.Run.ID != 7 || v.Run.Over() {
		t.Errorf("known = %+v, %v", v.Run.RunRef, ok)
	}
	plain := New(newFakeHub(), []string{"o/a"}, nil)
	if _, ok := plain.Held("o/a", 7, 1); ok {
		t.Error("a hub that keeps no views held one")
	}
	if _, ok := plain.Known("o/a", 7, 1); ok {
		t.Error("a hub that keeps no views knew one")
	}
}

func TestFleetForwardsSyncAndLightRunsToTheHubThatFollowsTheRepository(t *testing.T) {
	t.Parallel()
	f := New(syncingHub{newFakeHub()}, []string{"o/a"}, nil)
	if got, ok := f.Sync("o/a"); !ok || !got.Syncing {
		t.Fatalf("sync = %+v ok=%v", got, ok)
	}
	run, err := f.RunJobs(context.Background(), "o/a", 7, 1)
	if err != nil || run.ID != 7 {
		t.Fatalf("run = %+v err = %v", run, err)
	}
}

func TestFleetSaysUnsupportedWhenTheHubHasNoLightRead(t *testing.T) {
	t.Parallel()
	f := New(newFakeHub(), []string{"o/a"}, nil)
	if _, ok := f.Sync("o/a"); ok {
		t.Fatal("a hub without freshness reported one")
	}
	if _, err := f.RunJobs(context.Background(), "o/a", 7, 1); !errors.Is(err, errors.ErrUnsupported) {
		t.Fatalf("err = %v, want ErrUnsupported", err)
	}
}
