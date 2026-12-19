package fleet

import (
	"reflect"
	"testing"
	"time"
)

func TestTeamDiscoverySweepsReposNoViewerSeesAnyMore(t *testing.T) {
	t.Parallel()
	now := time.Unix(1_000_000, 0)
	var removed []string
	fl := New(newFakeHub(), []string{"acme/pinned"}, func(string) PollerHub { return &intervalPoller{fakeHub: newFakeHub()} })
	d := &TeamDiscovery{
		Follow: fl.Add,
		Unfollow: func(r string) bool {
			removed = append(removed, r)
			return fl.Remove(r)
		},
		Now: func() time.Time { return now },
	}
	d.note("acme/pinned", fl.Add("acme/pinned"))
	d.note("acme/a", fl.Add("acme/a"))
	now = now.Add(teamGrace - time.Minute)
	d.Sweep()
	if len(removed) != 0 {
		t.Fatalf("removed %v before the grace period", removed)
	}
	d.note("acme/a", fl.Add("acme/a"))
	now = now.Add(teamGrace - time.Minute)
	d.Sweep()
	if len(removed) != 0 {
		t.Fatalf("removed %v although a viewer saw the repo inside the grace period", removed)
	}
	now = now.Add(teamGrace + teamSweepEvery)
	d.Sweep()
	if !reflect.DeepEqual(removed, []string{"acme/a"}) {
		t.Fatalf("removed %v, want only the discovered repo", removed)
	}
	if got := fl.Repos(); len(got) != 0 {
		t.Fatalf("still followed %v", got)
	}
}
