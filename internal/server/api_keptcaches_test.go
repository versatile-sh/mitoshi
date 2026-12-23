package server

import (
	"encoding/json"
	"net/http"
	"reflect"
	"slices"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/api"
	"github.com/versatile-sh/mitoshi/internal/store"
)

const cachesKind = "log-caches-1"

func everyLogGone() *fakeDiag {
	return &fakeDiag{logErr: map[int64]error{20: model.ErrLogGone, 22: model.ErrLogGone, 24: model.ErrLogGone}}
}

func cachesOf(t *testing.T, kept model.Cache, view model.RunView, logs *wantedLogs) api.RunCaches {
	t.Helper()
	hub := newFakeHub()
	hub.view = view
	s := New(Deps{Hub: hub, UI: testUI, Source: logs, Facts: kept}, Options{Repos: []string{"o/r"}, LocalRuns: true})
	rec := do(s.Handler(), http.MethodGet, "/api/run/cache?id=1&repo="+view.Run.Repo, nil)
	var got api.RunCaches
	if err := json.Unmarshal(rec.Body.Bytes(), &got); rec.Code != http.StatusOK || err != nil || got.Pending != 0 {
		t.Fatalf("status %d, %v: %s", rec.Code, err, rec.Body.String())
	}
	return got
}

func openKept(t *testing.T) model.Cache {
	t.Helper()
	st, err := store.Open("file:" + t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st.(model.Cache)
}

func TestTheCachesOfARunOutliveItsLogsAndTheServer(t *testing.T) {
	for name, cut := range map[string]bool{api.CachesRead: false, api.CachesTooLong: true} {
		t.Run(name, func(t *testing.T) {
			kept := openKept(t)
			logs := &wantedLogs{cut: cut, fakeDiag: &fakeDiag{logs: map[int64]string{20: cacheLog}, logErr: map[int64]error{22: model.ErrLogGone, 24: model.ErrLogNotReady}}}
			first := cachesOf(t, kept, cacheView(), logs)
			if j := first.Jobs[0]; j.State != name || cut != (len(j.Uses) == 0) {
				t.Fatalf("job = %+v", j)
			}
			later := &wantedLogs{fakeDiag: everyLogGone()}
			second := cachesOf(t, kept, cacheView(), later)
			if !reflect.DeepEqual(second.Jobs[0], first.Jobs[0]) {
				t.Errorf("after a restart the job is %+v, want %+v", second.Jobs[0], first.Jobs[0])
			}
			if got := later.asked(); !slices.Equal(got, []int64{22, 24}) || !slices.Equal(later.wanted[22].Jobs, got) {
				t.Errorf("after a restart the logs of %v were asked for as part of %v, want only those that said nothing yet", got, later.wanted[22].Jobs)
			}
		})
	}
}

func TestWhatIsKeptOfCachesIsReadAgainWhenItMakesNoSense(t *testing.T) {
	want := cachesOf(t, nil, cacheView(), &wantedLogs{fakeDiag: &fakeDiag{logs: map[int64]string{20: cacheLog}}}).Jobs[0]
	for _, body := range []string{
		"", "{", "null", "[]", `{"20":null}`, `{"20":{"state":"read"}}`, `{"20":{"state":"read","uses":null}}`, `{"20":{"state":"gone","uses":[]}}`, `{"20":{"state":"<b>","uses":[]}}`, `{"x":{"state":"read","uses":[]}}`,
	} {
		kept := openKept(t)
		if err := kept.PutCache(t.Context(), cachesKind, "/o/r#1#1", model.CacheEntry{Body: []byte(body)}); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			logs := &wantedLogs{fakeDiag: &fakeDiag{logs: map[int64]string{20: cacheLog}}}
			if got := cachesOf(t, kept, cacheView(), logs).Jobs[0]; !reflect.DeepEqual(got, want) {
				t.Errorf("with %s kept, the job is %+v, want %+v", body, got, want)
			}
		}
		if e, ok, err := kept.GetCache(t.Context(), cachesKind, "/o/r#1#1"); err != nil || !ok || string(e.Body) == body {
			t.Errorf("%s is still kept", body)
		}
	}
}

func TestTheCachesOfALocalRunAreNotKept(t *testing.T) {
	view, kept := cacheView(), openKept(t)
	view.Run.Repo, view.Run.Provider = "local/shop", "local"
	for range 2 {
		logs := &wantedLogs{fakeDiag: &fakeDiag{logs: map[int64]string{20: cacheLog}}}
		cachesOf(t, kept, view, logs)
		if got := logs.asked(); !slices.Contains(got, 20) {
			t.Fatalf("read the logs of %v, want that of job 20 from this machine each time", got)
		}
	}
	if _, ok, _ := kept.GetCache(t.Context(), cachesKind, "/local/shop#1#1"); ok {
		t.Fatal("the caches of a local run are kept among the answers of GitHub")
	}
}

func TestOnlyTheFirstHundredJobsOfARunAreReadForCaches(t *testing.T) {
	view, kept := cacheView(), openKept(t)
	unit := view.Run.Jobs[0]
	view.Run.Jobs = nil
	for id := range int64(130) {
		unit.ID = 1000 + id
		view.Run.Jobs = append(view.Run.Jobs, unit)
	}
	total := 0
	for range 2 {
		logs := &wantedLogs{fakeDiag: &fakeDiag{}}
		got := cachesOf(t, kept, view, logs)
		total += len(logs.asked())
		if a, b := got.Jobs[99].State, got.Jobs[100].State; a != api.CachesRead || b != api.CachesUnread {
			t.Fatalf("the hundredth job is %s and the next %s", a, b)
		}
	}
	if total != 100 {
		t.Fatalf("read %d logs, want 100 at the most, once", total)
	}
}
