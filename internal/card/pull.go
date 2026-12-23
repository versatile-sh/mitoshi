package card

import (
	"cmp"
	"fmt"
	"image/color"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const longIdle = 60.0

func jobsOf(checks []model.Check) (jobs []model.JobView, took float64) {
	list := slices.DeleteFunc(slices.Clone(checks), func(c model.Check) bool { return model.CheckState(c) == "skipped" })
	slices.SortStableFunc(list, func(a, b model.Check) int {
		if a.StartedAt == nil || b.StartedAt == nil {
			return cmp.Compare(order(a), order(b))
		}
		return a.StartedAt.Compare(*b.StartedAt)
	})
	var first, end time.Time
	idle := 0.0
	for _, c := range list {
		j := model.JobView{Job: model.Job{Name: c.Name, Status: c.Status, Conclusion: c.Conclusion, StartedAt: c.StartedAt}, DurationS: within(c.DurationS, 0, eternity)}
		if c.StartedAt != nil {
			at := *c.StartedAt
			if first.IsZero() {
				first, end = at, at
			}
			if gap := at.Sub(end).Seconds(); gap > longIdle {
				idle += gap
			}
			j.OffsetS = within(at.Sub(first).Seconds()-idle, 0, eternity)
			if over := at.Add(time.Duration(j.DurationS * float64(time.Second))); over.After(end) {
				end = over
			}
			took = within(j.OffsetS+j.DurationS, took, eternity)
		}
		jobs = append(jobs, j)
	}
	return jobs, took
}

func order(c model.Check) int {
	if c.StartedAt == nil {
		return 1
	}
	return 0
}

func stateOfPull(p model.PRSummary) state {
	switch {
	case p.State == model.PRStateMerged:
		return merged
	case p.State == model.PRStateClosed:
		return closed
	case p.Checks.Failure > 0:
		return failed
	case p.Checks.Running > 0, p.Checks.Queued > 0 && p.Checks.Success > 0:
		return running
	case p.Checks.Queued > 0:
		return queued
	case p.Checks.Success > 0:
		return passed
	case p.Checks.Cancelled > 0:
		return stopped
	case p.Draft:
		return draft
	}
	return opened
}

func (t tally) split(s state) (value, count string) {
	n, what := t.passed, "passed"
	switch s {
	case failed:
		n, what = t.failed, "failed"
	case running, queued:
		n, what = t.ended, "done"
	}
	count = t.noun + "s " + what
	if t.all == 1 {
		count = t.noun + " " + what
	}
	if n == t.all {
		return strconv.Itoa(n), count
	}
	return fmt.Sprintf("%d of %d", n, t.all), count
}

func tallyOfPull(r model.CheckRollup, checks []model.Check) tally {
	ended := r.Success + r.Failure + r.Cancelled
	t := tally{noun: "check", passed: r.Success, failed: r.Failure, stopped: r.Cancelled, ended: ended, all: ended + r.Running + r.Queued}
	whole := 0
	for _, c := range checks {
		if c.RunID != 0 && c.JobID == 0 {
			whole++
		}
	}
	switch {
	case whole == 0:
		return t
	case whole < len(checks):
		return tally{}
	}
	t.noun = "run"
	return t
}

// Pull is the card of a pull request, with the timeline of the checks of its newest commit without the long times in which none ran, or else its branch.
// A check with a run and no job stands for that whole run; runs are counted as runs, and a mix of both is not counted.
func Pull(p model.PRSummary, checks []model.Check) Card {
	if len(checks) > 0 {
		p.Checks = model.Rollup(checks)
	}
	jobs, took := jobsOf(checks)
	name, s, t := fmt.Sprintf("#%d", p.Number), stateOfPull(p), tallyOfPull(p.Checks, checks)
	h := titled(p.Title, "Pull request "+name)
	by, into := "", ""
	if p.Author != "" {
		by = " by " + p.Author
	}
	if p.Base != "" {
		into = " into " + p.Base
	}
	shown := poster{repo: clean(p.Repo) + " " + name, branch: clean(p.Branch), title: h.shown, state: s, value: clean(into), count: cmp.Or(t.line(s, ""), clean(by))}
	told := s.word
	switch {
	case s == merged:
		told += into
	case s == closed:
		shown.value, told = "not merged", "Closed without merging"
	case took > 0:
		shown.value = clock(took)
	case t.all > 0:
		shown.value, shown.count = t.split(s)
	}
	if names := brokenJobs(jobs); names != "" && s == failed {
		told += ": " + names
	}
	c := Card{Title: short(h.full, longest), Color: webColor(s.ink), Text: short(name+" in "+p.Repo+by+". "+told, 2*longest) + "."}
	about := ""
	if len(jobs) > 0 {
		shown.rows, shown.total = timelineOf(model.RunView{Jobs: jobs, ElapsedS: took}, s)
		about = "The timeline of its checks. "
		if t.all > 0 {
			about = "The timeline of " + plural(t.all, t.noun) + ". "
		}
	} else {
		shown.fork = forkOf(s)
	}
	c.drawn = shown
	facts := []Fact{{"Checks", t.short(s)}}
	if t.noun == "run" {
		facts[0].Name = "Runs"
	}
	if took > 0 {
		facts = append([]Fact{s.time(took)}, facts...)
	}
	c.tell(about, facts...)
	return c
}

type fork int

const (
	noFork fork = iota
	forkOpen
	forkMerged
	forkClosed
)

func forkOf(s state) fork {
	switch s {
	case merged:
		return forkMerged
	case closed:
		return forkClosed
	}
	return forkOpen
}

func (c *canvas) fork(f field, k fork, ink color.RGBA) {
	const thick, node = 10.0, 13.0
	low, high := f.bottom-44, f.top+44
	from, to := f.left+34, f.right-54
	turn := math.Min(150, (to-from)/3)
	trunk := inks[toneIdle]
	c.box(f.left, low-thick/2, f.right, low+thick/2, trunk)
	c.stroke([][]point{bend(point{from, low}, point{from + turn*0.55, low}, point{from + turn*0.45, high}, point{from + turn, high})}, 0, 0, 1, thick, ink)
	switch k {
	case forkMerged:
		c.box(from+turn, high-thick/2, to-turn, high+thick/2, ink)
		c.stroke([][]point{bend(point{to - turn, high}, point{to - turn*0.45, high}, point{to - turn*0.55, low}, point{to, low})}, 0, 0, 1, thick, ink)
		c.node(to, low, node, ink)
	case forkClosed:
		c.box(from+turn, high-thick/2, to-turn, high+thick/2, ink)
		c.node(to-turn, high, node, ink)
	default:
		c.box(from+turn, high-thick/2, f.right, high+thick/2, ink)
	}
	c.node(from, low, node, trunk)
}

func (c *canvas) node(x, y, r float64, ink color.RGBA) {
	c.shape(x-r, y-r, x+r, y+r, ink, func(px, py float64) float64 { return math.Hypot(px-x, py-y) - r })
	c.shape(x-r, y-r, x+r, y+r, ground, func(px, py float64) float64 { return math.Hypot(px-x, py-y) - r*0.5 })
}
