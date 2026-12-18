package export

import "sort"

func less3(a1, a2, a3, b1, b2, b3 string) bool {
	if a1 != b1 {
		return a1 < b1
	}
	if a2 != b2 {
		return a2 < b2
	}
	return a3 < b3
}

func (s *Snapshot) sort() {
	sort.Slice(s.Runs, func(i, j int) bool {
		a, b := s.Runs[i], s.Runs[j]
		if a.Org != b.Org || a.Repo != b.Repo || a.Workflow != b.Workflow {
			return less3(a.Org, a.Repo, a.Workflow, b.Org, b.Repo, b.Workflow)
		}
		return a.Conclusion < b.Conclusion
	})
	sort.Slice(s.Duration, func(i, j int) bool {
		a, b := s.Duration[i], s.Duration[j]
		return less3(a.Org, a.Repo, a.Workflow, b.Org, b.Repo, b.Workflow)
	})
	sort.Slice(s.Queue, func(i, j int) bool {
		a, b := s.Queue[i], s.Queue[j]
		return less3(a.Org, a.Repo, a.Workflow, b.Org, b.Repo, b.Workflow)
	})
	for _, list := range [][]CountPoint{s.Flaky, s.Cost} {
		sort.Slice(list, func(i, j int) bool {
			a, b := list[i], list[j]
			return less3(a.Org, a.Repo, a.Workflow, b.Org, b.Repo, b.Workflow)
		})
	}
	sort.Slice(s.Findings, func(i, j int) bool {
		a, b := s.Findings[i], s.Findings[j]
		if a.Org != b.Org || a.Repo != b.Repo || a.Rule != b.Rule {
			return less3(a.Org, a.Repo, a.Rule, b.Org, b.Repo, b.Rule)
		}
		return a.Severity < b.Severity
	})
}

func sortedKeys(m map[string]int) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
