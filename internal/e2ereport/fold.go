package e2ereport

import (
	"cmp"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func unitReport(r *Report) bool {
	return r.Framework != model.E2EPlaywright && r.Framework != model.E2ECypress
}

func (a *Artifact) fold() {
	a.adopt()
	folders := map[string][]*Report{}
	kept := a.Reports[:0:0]
	for _, r := range a.Reports {
		if !unitReport(r) {
			kept = append(kept, r)
			continue
		}
		key := r.kind() + "\x00" + path.Dir(r.Part)
		folders[key] = append(folders[key], r)
	}
	if len(folders) == 0 {
		return
	}
	groups := map[string][]*Report{}
	for _, key := range sortedKeys(folders) {
		list := foldFiles(folders[key])
		groups[list[0].kind()] = append(groups[list[0].kind()], list...)
	}
	for _, key := range sortedKeys(groups) {
		list := groups[key]
		if len(list) > 1 && !overlap(list) {
			list = foldFiles(list)
		}
		kept = append(kept, list...)
	}
	a.Reports = kept
}

func (r *Report) kind() string {
	return strings.Join([]string{r.Framework, r.Source, strconv.Itoa(r.Shard), strconv.Itoa(r.Shards), r.Split, strconv.Itoa(r.Attempt)}, "\x00")
}

func (a *Artifact) adopt() {
	known := func(r *Report) bool {
		return unitReport(r) && r.Framework != model.StackJUnit && r.Framework != model.StackTAP
	}
	folders, all := map[string]string{}, map[string]bool{}
	for _, r := range a.Reports {
		if known(r) {
			folders[path.Dir(r.Part)] = r.Framework
			all[r.Framework] = true
		}
	}
	for _, r := range a.Reports {
		if known(r) || !unitReport(r) || len(all) == 0 {
			continue
		}
		stack := folders[path.Dir(r.Part)]
		if stack == "" && len(all) == 1 {
			stack = sortedKeys(all)[0]
		}
		if stack != "" {
			r.rename(stack)
		}
	}
}

func (r *Report) rename(stack string) {
	r.Framework = stack
	for i := range r.Tests {
		r.driven(&r.Tests[i].Test)
	}
	r.joinRetries()
	for i := range r.Tests {
		r.seal(&r.Tests[i])
	}
}

func overlap(list []*Report) bool {
	seen := map[string]bool{}
	for _, r := range list {
		for i := range r.Tests {
			if seen[r.Tests[i].Test.ID] {
				return true
			}
		}
		for i := range r.Tests {
			seen[r.Tests[i].Test.ID] = true
		}
	}
	return false
}

func foldFiles(list []*Report) []*Report {
	if len(list) == 1 {
		return list
	}
	slices.SortStableFunc(list, func(a, b *Report) int { return cmp.Compare(a.Part, b.Part) })
	out, seen := *list[0], map[string]bool{}
	out.Tests, out.SpecTimes, out.Notes = nil, map[string]SpecTime{}, nil
	var whole clock
	var apart []*Report
	for i, r := range list {
		twice := slices.ContainsFunc(r.Tests, func(t model.E2ETestRecord) bool { return seen[t.Test.ID] })
		if twice {
			apart = append(apart, r)
			continue
		}
		for j := range r.Tests {
			seen[r.Tests[j].Test.ID] = true
		}
		out.Tests = append(out.Tests, r.Tests...)
		if r.StartedAt != nil && r.DurationMS != nil {
			whole.add(*r.StartedAt, duration(r.DurationMS))
		}
		out.join(r, i == 0)
	}
	if out.StartedAt = nil; !whole.to.IsZero() {
		out.StartedAt, out.DurationMS = ptr(whole.from), ptr(whole.to.Sub(whole.from).Milliseconds())
	}
	if len(out.SpecTimes) == 0 {
		out.SpecTimes = nil
	}
	if out.has(model.E2ELacksAttempts) {
		for i := range out.Tests {
			out.Tests[i].Test.Retries = cmp.Or(out.Tests[i].Test.Retries, new(int))
		}
	}
	return append([]*Report{&out}, apart...)
}

func (r *Report) join(part *Report, first bool) {
	for key, t := range part.SpecTimes {
		if held, ok := r.SpecTimes[key]; ok {
			c := clock{}
			c.add(*held.StartedAt, duration(&held.DurationMS))
			c.add(*t.StartedAt, duration(&t.DurationMS))
			t = SpecTime{StartedAt: ptr(c.from), DurationMS: c.to.Sub(c.from).Milliseconds()}
		}
		r.SpecTimes[key] = t
	}
	if first {
		r.Unavailable = slices.Clone(r.Unavailable)
		return
	}
	r.GlobalErrors += part.GlobalErrors
	if r.Status != part.Status {
		r.Status = worstStatus(r.Status, part.Status)
	}
	r.Unavailable = slices.DeleteFunc(r.Unavailable, func(fact string) bool { return anywhere(fact) && !slices.Contains(part.Unavailable, fact) })
	for _, fact := range part.Unavailable {
		if !anywhere(fact) && !slices.Contains(r.Unavailable, fact) {
			r.Unavailable = append(r.Unavailable, fact)
		}
	}
}

func anywhere(fact string) bool {
	switch fact {
	case model.E2ELacksMedia, model.E2ELacksProjects, model.E2ELacksStartTimes, model.E2ELacksAttempts:
		return true
	}
	return false
}

func worstStatus(a, b string) string {
	for _, s := range []string{model.E2EAttemptFailed, model.E2EAttemptTimedOut, model.E2EAttemptInterrupted, ""} {
		if a == s || b == s {
			return s
		}
	}
	return a
}
