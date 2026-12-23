package cards

import (
	"slices"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/core"
)

type commitHub struct {
	core.Hub
	jobs  map[int64][]model.JobView
	reads int
}

func (c *commitHub) Known(_ string, id int64, _ int) (model.RunView, bool) {
	c.reads++
	jobs, ok := c.jobs[id]
	return model.RunView{Jobs: jobs}, ok
}

func jobs(ends ...model.Conclusion) (out []model.JobView) {
	for i, end := range ends {
		j := model.JobView{Job: model.Job{ID: int64(i + 1), Name: "job", Status: model.StatusCompleted, Conclusion: end}}
		if end == "" {
			j.Status = model.StatusInProgress
		}
		out = append(out, j)
	}
	return out
}

func ran(id int64, attempt int, end model.Conclusion) model.RunSummary {
	r := model.RunSummary{RunRef: model.RunRef{Repo: "acme/shop", ID: id, Attempt: attempt}, SHA: "feedbeef", Workflow: "ci", Status: model.StatusCompleted, Conclusion: end}
	if end == "" {
		r.Status = model.StatusInProgress
	}
	return r
}

func kept(run int64, end model.Conclusion) model.Check {
	c := model.Check{Name: "held", RunID: run, JobID: run * 100, Status: model.StatusCompleted, Conclusion: end}
	if run == 0 {
		c.Name, c.JobID = "app", 0
	}
	if end == "" {
		c.Status = model.StatusInProgress
	}
	return c
}

func TestTheWorkOfAPullRequest(t *testing.T) {
	t.Parallel()
	const good, bad, cut, none = model.ConclusionSuccess, model.ConclusionFailure, model.ConclusionCancelled, model.Conclusion("")
	elsewhere := ran(50, 1, good)
	elsewhere.SHA = "0ddba11"
	for name, c := range map[string]struct {
		held []model.Check
		list []model.RunSummary
		jobs map[int64][]model.JobView
		want []string
	}{
		"nothing is known":                        {},
		"held and still right":                    {[]model.Check{kept(60, good), kept(61, bad)}, []model.RunSummary{ran(60, 1, good), ran(61, 1, bad), elsewhere}, nil, []string{"held success", "held failure"}},
		"goes on":                                 {[]model.Check{kept(60, good), kept(60, none)}, []model.RunSummary{ran(60, 1, none)}, nil, []string{"held success", "held"}},
		"ended since, with its jobs":              {[]model.Check{kept(60, good), kept(60, none), kept(61, good)}, []model.RunSummary{ran(61, 1, good), ran(60, 1, bad)}, map[int64][]model.JobView{60: jobs(good, bad)}, []string{"job success", "job failure", "held success"}},
		"ended since, its jobs are old too":       {[]model.Check{kept(60, none)}, []model.RunSummary{ran(60, 1, bad)}, map[int64][]model.JobView{60: jobs(good, none)}, []string{"ci failure"}},
		"ended since":                             {[]model.Check{kept(60, none), kept(61, good), kept(61, good)}, []model.RunSummary{ran(60, 1, bad), ran(61, 1, good)}, nil, []string{"ci failure", "ci success"}},
		"ended since, beside another app":         {[]model.Check{kept(60, none), kept(0, good)}, []model.RunSummary{ran(60, 1, good)}, nil, []string{"app success", "ci success"}},
		"between two jobs":                        {[]model.Check{kept(60, good)}, []model.RunSummary{ran(60, 1, none)}, map[int64][]model.JobView{60: jobs(good)}, []string{"ci"}},
		"run again":                               {[]model.Check{kept(60, bad)}, []model.RunSummary{ran(60, 1, bad), ran(60, 2, good)}, map[int64][]model.JobView{60: jobs(good, good)}, []string{"job success", "job success"}},
		"run again, with another failure":         {[]model.Check{kept(60, bad)}, []model.RunSummary{ran(60, 2, bad)}, map[int64][]model.JobView{60: jobs(good, bad)}, []string{"job success", "job failure"}},
		"run again, its jobs are not known":       {[]model.Check{kept(60, bad)}, []model.RunSummary{ran(60, 2, good)}, nil, []string{"ci success"}},
		"cancelled since":                         {[]model.Check{kept(60, good)}, []model.RunSummary{ran(60, 1, cut)}, nil, []string{"ci cancelled"}},
		"only in the list":                        {nil, []model.RunSummary{ran(61, 1, good), ran(60, 1, good), elsewhere}, nil, []string{"ci success", "ci success"}},
		"did not start":                           {nil, []model.RunSummary{ran(60, 1, "startup_failure")}, nil, []string{"ci startup_failure"}},
		"open, and older than every listed run":   {[]model.Check{kept(7, good), kept(7, none)}, []model.RunSummary{elsewhere}, nil, nil},
		"ended, and older than every listed run":  {[]model.Check{kept(7, good), kept(7, bad)}, []model.RunSummary{elsewhere}, nil, []string{"held success", "held failure"}},
		"open, and newer than every listed run":   {[]model.Check{kept(70, none)}, []model.RunSummary{elsewhere}, nil, []string{"held"}},
		"open at another app, with no listed run": {[]model.Check{kept(0, none)}, []model.RunSummary{elsewhere}, nil, []string{"app"}},
	} {
		h := open(&commitHub{jobs: c.jobs})
		_, work := h.workOf(model.PRSummary{HeadSHA: "feedbeef"}, c.held, c.list)
		var got []string
		for _, w := range work {
			if w.Conclusion != "" {
				w.Name += " " + string(w.Conclusion)
			}
			got = append(got, w.Name)
			if whole := w.RunID != 0 && w.JobID == 0; whole != (w.Name[:2] == "ci") {
				t.Errorf("%s: %+v", name, w)
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

func TestCountsWithoutChecksAreOnlyTrustedWhenTheyAreOver(t *testing.T) {
	t.Parallel()
	h := open(&commitHub{})
	over, goesOn := model.CheckRollup{Total: 3, Success: 3}, model.CheckRollup{Total: 3, Success: 2, Running: 1}
	if pr, work := h.workOf(model.PRSummary{Checks: over}, nil, nil); pr.Checks.Success != 3 || len(work) != 0 {
		t.Errorf("over: %+v %v", pr.Checks, work)
	}
	if pr, work := h.workOf(model.PRSummary{Checks: goesOn}, nil, nil); pr.Checks.Total != 0 || len(work) != 0 {
		t.Errorf("going on when a page read it: %+v %v", pr.Checks, work)
	}
}

func TestAPullRequestReadsFewRuns(t *testing.T) {
	t.Parallel()
	hub := &commitHub{jobs: map[int64][]model.JobView{}}
	var list []model.RunSummary
	for id := range int64(3 * mostRunsRead) {
		list = append(list, ran(id+1, 1, model.ConclusionSuccess))
		hub.jobs[id+1] = jobs(model.ConclusionSuccess)
	}
	_, work := open(hub).workOf(model.PRSummary{HeadSHA: "feedbeef"}, nil, list)
	if len(work) != len(list) || work[0].JobID != 0 || hub.reads != mostRunsRead {
		t.Errorf("%d of %d runs, %d read", len(work), len(list), hub.reads)
	}
}
