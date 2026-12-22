package tuning

import (
	"math"
	"slices"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	rootWithinS = 10.0
	clockSlackS = 2.0
)

type member struct {
	def  *model.WorkflowJob
	legs []string
}

func inner(def *model.WorkflowJob, name string) bool {
	return def == nil || def.Reusable
}

func connect(runs []seenRun, defs []model.WorkflowJob) []Job {
	names := make([]string, 0, len(runs[0].legs))
	for n := range runs[0].legs {
		names = append(names, n)
	}
	slices.SortFunc(names, natural)
	var order []string
	groups := map[string]*member{}
	for _, n := range names {
		def := model.MatchWorkflowJob(defs, n)
		id := model.JobKey(runs[0].legs[n].job)
		if !inner(def, n) {
			id = def.ID
		}
		g := groups[id]
		if g == nil {
			g = &member{def: def}
			groups[id] = g
			order = append(order, id)
		}
		g.legs = append(g.legs, n)
	}
	jobs := make([]Job, 0, len(order))
	for _, id := range order {
		g := groups[id]
		j := Job{ID: id, Name: model.JobKey(runs[0].legs[g.legs[0]].job), Sharded: numbered(g.legs)}
		for _, n := range g.legs {
			j.Legs = append(j.Legs, Leg{Name: n})
		}
		if inner(g.def, g.legs[0]) {
			j.Needs, j.Guessed = guessNeeds(id, order, groups, runs), true
		} else {
			j.Needs = declared(g.def, defs, groups, map[string]bool{})
		}
		jobs = append(jobs, j)
	}
	return jobs
}

func declared(def *model.WorkflowJob, defs []model.WorkflowJob, groups map[string]*member, seen map[string]bool) []string {
	var out []string
	add := func(id string) {
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	for _, need := range def.Needs {
		if seen[need] {
			continue
		}
		seen[need] = true
		if _, ran := groups[need]; ran {
			add(need)
			continue
		}
		i := slices.IndexFunc(defs, func(d model.WorkflowJob) bool { return d.ID == need })
		if i < 0 {
			continue
		}
		called := false
		for id, g := range groups {
			if g.def != nil && g.def.ID == need {
				add(id)
				called = true
			}
		}
		if !called {
			for _, id := range declared(&defs[i], defs, groups, seen) {
				add(id)
			}
		}
	}
	slices.Sort(out)
	return out
}

func span(g *member, r seenRun) (created, end float64) {
	created = math.Inf(1)
	for _, n := range g.legs {
		created = math.Min(created, r.legs[n].created)
		end = math.Max(end, r.legs[n].end)
	}
	return created, end
}

func guessNeeds(id string, order []string, groups map[string]*member, runs []seenRun) []string {
	late := 0
	for _, r := range runs {
		if created, _ := span(groups[id], r); created > rootWithinS {
			late++
		}
	}
	if 2*late <= len(runs) {
		return nil
	}
	before := slices.DeleteFunc(slices.Clone(order), func(o string) bool {
		return o == id || slices.ContainsFunc(runs, func(r seenRun) bool {
			created, _ := span(groups[id], r)
			_, end := span(groups[o], r)
			return end > created+clockSlackS
		})
	})
	var needs []string
	for _, r := range runs {
		last, lastEnd := "", 0.0
		for _, o := range before {
			if _, end := span(groups[o], r); end > lastEnd {
				last, lastEnd = o, end
			}
		}
		if last != "" && !slices.Contains(needs, last) {
			needs = append(needs, last)
		}
	}
	slices.Sort(needs)
	return needs
}

func sorted(jobs []Job) ([]Job, bool) {
	at := map[string]int{}
	for i, j := range jobs {
		at[j.ID] = i
	}
	state := make([]int, len(jobs))
	out := make([]Job, 0, len(jobs))
	var visit func(i int) bool
	visit = func(i int) bool {
		switch state[i] {
		case 1:
			return false
		case 2:
			return true
		}
		state[i] = 1
		for _, n := range jobs[i].Needs {
			if k, ok := at[n]; ok && !visit(k) {
				return false
			}
		}
		state[i] = 2
		out = append(out, jobs[i])
		return true
	}
	for i := range jobs {
		if !visit(i) {
			return jobs, false
		}
	}
	return out, true
}

func natural(a, b string) int {
	if c := byNumbers(a, b); c != 0 {
		return c
	}
	return strings.Compare(a, b)
}

func byNumbers(a, b string) int {
	for a != "" && b != "" {
		da, db := digits(a), digits(b)
		if da == 0 || db == 0 {
			if a[0] != b[0] {
				return int(a[0]) - int(b[0])
			}
			a, b = a[1:], b[1:]
			continue
		}
		na, nb := strings.TrimLeft(a[:da], "0"), strings.TrimLeft(b[:db], "0")
		if len(na) != len(nb) {
			return len(na) - len(nb)
		}
		if c := strings.Compare(na, nb); c != 0 {
			return c
		}
		a, b = a[da:], b[db:]
	}
	return len(a) - len(b)
}

func digits(s string) int {
	n := 0
	for n < len(s) && s[n] >= '0' && s[n] <= '9' {
		n++
	}
	return n
}
