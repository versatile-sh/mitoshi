package figures

import (
	"cmp"
	"slices"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// Options are what one filter can be set to, in the order of the alphabet; with more than were asked for, the ones that most runs have. Total counts them all.
type Options struct {
	Options []string `json:"options"`
	Total   int      `json:"total"`
}

// Filters are the options of each filter over runs.
type Filters struct {
	Workflow Options `json:"workflow"`
	Branch   Options `json:"branch"`
	Event    Options `json:"event"`
	Actor    Options `json:"actor"`
}

// FiltersOf gives the values that the runs of the lists have and that hold search, at most as many as most for each filter.
func FiltersOf(lists []List, search string, most int) Filters {
	workflows, branches, events, actors := map[string]int{}, map[string]int{}, map[string]int{}, map[string]int{}
	for _, l := range lists {
		for i := range l.Runs {
			r := &l.Runs[i]
			workflows[model.WorkflowOf(r.Workflow)]++
			branches[r.Branch]++
			events[r.Event]++
			actors[r.Actor]++
		}
	}
	q := strings.ToLower(strings.TrimSpace(search))
	return Filters{
		Workflow: optionsOf(workflows, q, most), Branch: optionsOf(branches, q, most),
		Event: optionsOf(events, q, most), Actor: optionsOf(actors, q, most),
	}
}

func optionsOf(count map[string]int, q string, most int) Options {
	names := make([]string, 0, len(count))
	for v := range count {
		if v != "" && (q == "" || strings.Contains(strings.ToLower(v), q)) {
			names = append(names, v)
		}
	}
	total := len(names)
	if total > most {
		slices.SortFunc(names, func(a, b string) int { return cmp.Or(cmp.Compare(count[b], count[a]), cmp.Compare(a, b)) })
		names = names[:most]
	}
	slices.Sort(names)
	return Options{Options: names, Total: total}
}
