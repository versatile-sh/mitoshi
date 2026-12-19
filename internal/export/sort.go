package export

import "sort"

func (s *Snapshot) sort() {
	for _, list := range [][]CountPoint{s.Runs, s.Flaky, s.FlakyPRs, s.Cost, s.JobRuns, s.Red, s.Wasted, s.RunnerSeconds, s.RunnerBilled, s.RunnerCost} {
		sortCounts(list)
	}
	for _, list := range [][]HistPoint{s.Duration, s.Queue, s.JobDuration, s.TimeToGreen} {
		sortHists(list)
	}
	sort.Slice(s.Findings, func(i, j int) bool {
		a, b := s.Findings[i], s.Findings[j]
		if a.Org != b.Org {
			return a.Org < b.Org
		}
		if a.Repo != b.Repo {
			return a.Repo < b.Repo
		}
		if a.Rule != b.Rule {
			return a.Rule < b.Rule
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
