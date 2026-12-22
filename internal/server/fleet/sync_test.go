package fleet

import (
	"context"
	"errors"
	"testing"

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

func TestFleetForwardsHeldViewsToTheHubThatFollowsTheRepository(t *testing.T) {
	t.Parallel()
	if v, ok := New(syncingHub{newFakeHub()}, []string{"o/a"}, nil).Held("o/a", 7, 1); !ok || v.Run.ID != 7 {
		t.Errorf("held = %+v, %v", v.Run.RunRef, ok)
	}
	if _, ok := New(newFakeHub(), []string{"o/a"}, nil).Held("o/a", 7, 1); ok {
		t.Error("a hub that keeps no views held one")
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
