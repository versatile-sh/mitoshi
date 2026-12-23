package server

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

var pullPage = pageKind{
	look: "/api/refresh?repo=o/r&pull=7", menu: menuLook, stream: "/api/stream?answers=true", stays: true,
	reads: []string{"/api/pr?repo=o/r&number=7", "/api/pr/context?repo=o/r&number=7", "/api/overview?since=24h", "/api/sync"},
	draws: func(answer []byte) (drawing, error) {
		var pr model.PRDetail
		err := json.Unmarshal(answer, &pr)
		d := drawing{jobs: map[int64]model.Status{}, over: len(pr.Runs) > 0}
		for _, c := range pr.Checks {
			d.jobs[c.ID] = c.Status
		}
		for _, r := range pr.Runs {
			d.over = d.over && r.Status == model.StatusCompleted
		}
		return d, err
	},
}

var listPage = pageKind{
	look: "/api/refresh?repo=o/r&look=1", stream: "/api/stream?answers=true", stays: true,
	reads: []string{"/api/runs?repo=o/r&limit=50", "/api/overview?since=24h", "/api/sync"},
	draws: func(answer []byte) (drawing, error) {
		var rows []model.RunSummary
		err := json.Unmarshal(answer, &rows)
		d := drawing{jobs: map[int64]model.Status{}, over: len(rows) > 0 && rows[0].Status == model.StatusCompleted}
		for _, row := range rows {
			d.jobs[row.ID] = row.Status
		}
		return d, err
	},
}

func TestAnOpenPullRequestFollowsItsChecksWithoutAWebhook(t *testing.T) {
	watchRun(t, halfAnHour(), &pullPage, false, func(w watching) {
		calls := w.page.calls()
		t.Logf("%v, %d jobs: %d requests %v, %d counted %v, the page asked the server %d times %v", w.hub.lasts(), len(w.hub.jobs), sum(w.asked), w.asked, sum(w.counted), w.counted, sum(calls), calls)
		starts := w.page.delays(w.hub, "start", func(j clockedJob) time.Duration { return j.from })
		ends := w.page.delays(w.hub, "end", func(j clockedJob) time.Duration { return j.till })
		run := w.page.endAfter(w.hub)
		t.Logf("a job starts %v / %v, a job ends %v / %v, the run ends %v", starts[len(starts)/2], starts[len(starts)-1], ends[len(ends)/2], ends[len(ends)-1], run)
		if most := max(starts[len(starts)-1], ends[len(ends)-1], run); most > 12*time.Second || starts[len(starts)/2] > 4*time.Second || ends[len(ends)/2] > 4*time.Second {
			t.Errorf("a change came %v late at most, want 12 s, and 4 s in the middle", most)
		}
		if n := w.asked["job log"] + w.asked["annotations"]; n > 0 {
			t.Errorf("the page of a pull request read %d logs and annotations", n)
		}
	})
}

func TestTheTabsOfAPullRequestAreReadAgainWhenAJobEndsAndNotWhenOneStarts(t *testing.T) {
	tabs := []string{"/api/pr/e2e", "/api/pr/interface"}
	page := pullPage
	page.reads = slices.Clone(page.reads)
	for _, path := range tabs {
		page.reads = append(page.reads, path+"?repo=o/r&number=7")
	}
	var jobs []clockedJob
	for i := range 20 {
		from := time.Duration(i) * 50 * time.Second
		jobs = append(jobs, clockedJob{from: from, till: from + 30*time.Second, steps: 1})
	}
	watchRun(t, jobs, &page, false, func(w watching) {
		calls := w.page.calls()
		t.Logf("%d jobs: %v", len(jobs), calls)
		for _, path := range tabs {
			if n, most := calls[path], len(jobs)+15; n > most {
				t.Errorf("the page read %s %d times, want at most %d", path, n, most)
			}
		}
	})
}

func TestARunThatBeginsIsOnTheOpenPagesSoon(t *testing.T) {
	for name, open := range map[string]struct {
		page  pageKind
		shows string
	}{"a list of runs": {listPage, "start 100"}, "a pull request": {pullPage, "start 11"}} {
		t.Run(name, func(t *testing.T) {
			for _, quiet := range []time.Duration{10 * time.Minute, 11*time.Minute + 7*time.Second, 12*time.Minute + 14*time.Second} {
				watchRuns(t, scene{jobs: []clockedJob{{from: 0, till: time.Minute, steps: 1}}, pages: []pageKind{open.page}, pushed: quiet}, func(w watching) {
					late, shown := w.page.drawn[open.shows]
					t.Logf("a run that begins after %v is shown %v later", quiet, late)
					if !shown || late < 0 || late > 18*time.Second {
						t.Errorf("shown: %v, %v after the push, want 18 s at most", shown, late)
					}
				})
			}
		})
	}
}

func TestAnOpenPullRequestThatIsQuietCostsNothing(t *testing.T) {
	watchRun(t, []clockedJob{{from: 0, till: time.Second, steps: 1}}, &pullPage, false, func(w watching) {
		w.hub.forget()
		time.Sleep(time.Hour)
		asked, counted, _ := w.hub.counts()
		t.Logf("a quiet hour: asked %v, counted %v", asked, counted)
		if n := counted["graphql"]; n > 55 {
			t.Errorf("the reviews and the number of open pull requests were read %d times in an hour in which nothing happened", n)
		}
		if n := sum(counted) - counted["graphql"]; n > 0 {
			t.Errorf("a pull request in which nothing happened for an hour cost %d requests: %v", n, counted)
		}
		if n := sum(asked); n > 800 {
			t.Errorf("GitHub was asked %d times in a quiet hour: %v", n, asked)
		}
	})
}

func TestAnOpenListOfRunsFollowsThemWithoutAWebhook(t *testing.T) {
	watchRun(t, halfAnHour(), &listPage, false, func(w watching) {
		t.Logf("%v: %d requests %v, %d counted %v, the page asked the server %v", w.hub.lasts(), sum(w.asked), w.asked, sum(w.counted), w.counted, w.page.calls())
		if late := w.page.endAfter(w.hub); late > 20*time.Second {
			t.Errorf("the end of the run was on the list after %v, want 20 s at most", late)
		}
		w.hub.forget()
		time.Sleep(time.Hour)
		asked, counted, _ := w.hub.counts()
		t.Logf("a quiet hour: asked %v, counted %v", asked, counted)
		if counted["graphql"] > 11 || sum(counted) > counted["graphql"] || sum(asked) > 320 {
			t.Errorf("a list in which nothing happened for an hour asked %v, counted %v", asked, counted)
		}
	})
}

func TestALookAtEveryListSaysWhenTheNextOneIsDue(t *testing.T) {
	watchRun(t, []clockedJob{{from: 0, till: time.Hour, steps: 1}}, nil, false, func(w watching) {
		for address, due := range map[string]bool{
			"/api/refresh?look=600":           true,
			"/api/refresh?org=o&look=600":     true,
			"/api/refresh?org=o&look=0":       false,
			"/api/refresh?org=other&look=600": false,
		} {
			rec := do(w.handler, http.MethodPost, address, nil)
			var next []model.RepoSync
			if err := json.Unmarshal(rec.Body.Bytes(), &next); err != nil || rec.Code != http.StatusOK {
				t.Errorf("%s = %d %s", address, rec.Code, rec.Body)
				continue
			}
			if len(next) != 1 || next[0].Repo != "" || (next[0].NextS >= 1) != due {
				t.Errorf("%s = %+v, want one entry without a name, due %v: the only run is over, and nobody follows other", address, next, due)
			}
		}
	})
}

func TestALookNamesWhatItIsAt(t *testing.T) {
	watchRun(t, []clockedJob{{from: 0, till: time.Second, steps: 1}}, nil, false, func(w watching) {
		for address, want := range map[string]int{
			"/api/refresh?repo=o/r&pull=7":        http.StatusOK,
			"/api/refresh?repo=o/r&pull=0":        http.StatusBadRequest,
			"/api/refresh?repo=o/r&pull=x":        http.StatusBadRequest,
			"/api/refresh?repo=other/r&pull=7":    http.StatusNotFound,
			"/api/refresh?repo=o/r,other/r&look=": http.StatusNotFound,
			"/api/refresh?repo=o/r&look=1":        http.StatusOK,
			"/api/refresh?repo=o/r&look=0":        http.StatusOK,
			"/api/refresh?org=o%20r&look=1":       http.StatusBadRequest,
		} {
			rec := do(w.handler, http.MethodPost, address, nil)
			if rec.Code != want {
				t.Errorf("%s = %d %s, want %d", address, rec.Code, rec.Body, want)
				continue
			}
			var fresh []model.RepoSync
			if want == http.StatusOK && (json.Unmarshal(rec.Body.Bytes(), &fresh) != nil || !slices.ContainsFunc(fresh, func(s model.RepoSync) bool { return s.Repo == "o/r" && s.NextS >= 1 })) {
				t.Errorf("%s names no next look: %s", address, rec.Body)
			}
		}
	})
}
