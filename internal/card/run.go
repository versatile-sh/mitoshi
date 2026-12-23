package card

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const mostColumns = 40

type tally struct{ passed, failed, stopped, ended, all int }

func tallyOf(jobs []model.JobView) (t tally) {
	for _, j := range jobs {
		if j.Conclusion == model.ConclusionSkipped {
			continue
		}
		t.all++
		if j.Status != model.StatusCompleted {
			continue
		}
		t.ended++
		switch {
		case broke(j.Conclusion):
			t.failed++
		case j.Conclusion == model.ConclusionCancelled:
			t.stopped++
		default:
			t.passed++
		}
	}
	return t
}

func (t tally) of(n int, what string) string {
	if n == t.all {
		return plural(n, "job") + " " + what
	}
	return fmt.Sprintf("%d of %d jobs %s", n, t.all, what)
}

func (t tally) line(s state, end model.Conclusion) string {
	switch {
	case end == "startup_failure":
		return "it did not start"
	case s == waiting:
		return "for an approval"
	case t.all == 0:
		return ""
	case s == running && t.all > 1:
		return t.of(t.ended, "done")
	case s == stopped && t.failed > 0:
		return "stopped after " + plural(t.failed, "failure")
	case t.failed > 0:
		return t.of(t.failed, "failed")
	case t.passed > 0 || s == stopped && t.stopped > 0:
		return t.of(t.passed, "passed")
	}
	return plural(t.all, "job")
}

func (t tally) short(s state) string {
	if s == running || s == queued || s == waiting {
		return fmt.Sprintf("%d of %d done", t.ended, t.all)
	}
	var parts []string
	for _, p := range []struct {
		n    int
		what string
	}{{t.passed, "passed"}, {t.failed, "failed"}, {t.stopped, "cancelled"}} {
		if p.n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", p.n, p.what))
		}
	}
	return cmp.Or(strings.Join(parts, ", "), strconv.Itoa(t.all))
}

type heading struct{ full, shown, detail string }

func headingOf(title, workflow string, number int) heading {
	named := model.WorkflowOf(workflow)
	fallback := cmp.Or(named, "Workflow run")
	if number > 0 {
		fallback += fmt.Sprintf(" #%d", number)
	}
	title = strings.TrimSpace(title)
	if update := model.UpdateOf(workflow); update != "" && (title == "" || title == workflow) {
		h := heading{full: named + " in " + update, shown: named}
		if update != "/." {
			h.detail = "in " + clean(update)
		}
		return h
	}
	if title == "" || title == workflow {
		title = fallback
	}
	h := heading{full: title, shown: clean(title)}
	if !readable(title, h.shown) {
		h.shown = cmp.Or(clean(fallback), "Workflow run")
	}
	return h
}

func place(branch, repo string) string {
	if branch == "" {
		return "in " + repo
	}
	return "on " + branch + " in " + repo
}

func brokenJobs(jobs []model.JobView) string {
	var names []string
	for _, j := range jobs {
		if broke(j.Conclusion) {
			names = append(names, j.Name)
		}
	}
	const named = 3
	switch n := len(names); {
	case n == 0:
		return ""
	case n > named+1:
		return strings.Join(names[:named], ", ") + fmt.Sprintf(" and %d more", n-named)
	case n > 1:
		return strings.Join(names[:n-1], ", ") + " and " + names[n-1]
	}
	return names[0]
}

// Run is the card of one attempt of a run, with its timeline of jobs.
func Run(v model.RunView) Card {
	r := v.Run
	h, s, t := headingOf(r.Title, r.Workflow, r.Number), stateOf(r.Status, r.Conclusion), tallyOf(v.Jobs)
	c := Card{Title: short(h.full, longest), Color: webColor(s.ink), Text: s.word + " " + place(r.Branch, r.Repo)}
	if names := brokenJobs(v.Jobs); names != "" {
		c.Text += ": " + names
	}
	c.Text = short(c.Text, 2*longest) + "."
	c.drawn = poster{
		repo: clean(r.Repo), branch: clean(r.Branch), title: h.shown, detail: h.detail,
		state: s, took: clock(v.ElapsedS), count: t.line(s, r.Conclusion),
	}
	c.drawn.rows, c.drawn.total = timelineOf(v, s)
	c.words(t.short(s), t.all)
	if t.all > 0 {
		c.Alt = "The timeline of " + plural(t.all, "job") + ". " + c.Alt
	}
	return c
}

func (c *Card) words(jobs string, all int) {
	p := c.drawn
	c.Alt = p.state.word + ", " + p.took
	if p.count != "" {
		c.Alt += ", " + p.count
	}
	c.Alt += "."
	c.Facts = []Fact{{"Took", p.took}}
	if p.state == running || p.state == queued || p.state == waiting {
		c.Facts[0].Name = p.state.word + " for"
	}
	if all > 0 {
		c.Facts = append(c.Facts, Fact{"Jobs", jobs})
	}
}

func tallyOfRow(r model.RunSummary) tally {
	t := tally{all: r.JobsTotal, ended: r.JobsDone}
	if r.Conclusion == model.ConclusionSuccess {
		t.passed = r.JobsDone
	}
	return t
}

// Row is the card of a run that only the list of its repository knows: in place of the jobs it shows the run among the ones of its workflow before it.
func Row(r model.RunSummary, list []model.RunSummary) Card {
	h, s, t := headingOf(r.Title, r.Workflow, r.Number), stateOf(r.Status, r.Conclusion), tallyOfRow(r)
	c := Card{Title: short(h.full, longest), Color: webColor(s.ink), Text: short(s.word+" "+place(r.Branch, r.Repo), 2*longest) + "."}
	p := poster{repo: clean(r.Repo), branch: clean(r.Branch), title: h.shown, detail: h.detail, state: s, took: clock(r.DurationS), count: t.line(s, r.Conclusion)}
	workflow := model.WorkflowOf(r.Workflow)
	before := slices.DeleteFunc(slices.Clone(list), func(o model.RunSummary) bool {
		return model.WorkflowOf(o.Workflow) != workflow || o.Status != model.StatusCompleted || o.DurationS <= 0 || o.ID == r.ID || o.CreatedAt.After(r.CreatedAt)
	})
	if p.columns = columnsOf(before, mostColumns-1, true); len(p.columns) > 1 {
		p.columns = append(p.columns, column{seconds: within(r.DurationS, 1, eternity), ink: s.ink})
	} else {
		p.columns, p.total = nil, within(r.DurationS, 1, eternity)
		p.rows = s.wholeRun(p.total)
	}
	c.drawn = p
	c.words(t.short(s), t.all)
	if len(p.columns) > 0 {
		c.Alt = "The time of this run beside the ones before it. " + c.Alt
	}
	return c
}

func columnsOf(runs []model.RunSummary, most int, dim bool) (out []column) {
	slices.SortFunc(runs, func(a, b model.RunSummary) int {
		return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), cmp.Compare(a.ID, b.ID))
	})
	for _, r := range runs[max(0, len(runs)-most):] {
		out = append(out, column{seconds: within(r.DurationS, 0, eternity), ink: stateOf(r.Status, r.Conclusion).ink, dim: dim})
	}
	return out
}
