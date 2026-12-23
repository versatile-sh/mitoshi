package api

import (
	"cmp"
	"slices"
)

// Scan bounds how many stored runs one answer about the fleet reads, of each repository or workflow and in all; zero keeps the built-in bound.
type Scan struct {
	PerRepo int
	Total   int
}

func (c Scan) or(d Scan) Scan {
	return Scan{PerRepo: cmp.Or(c.PerRepo, d.PerRepo), Total: cmp.Or(c.Total, d.Total)}
}

func shareRefs(refs []scanRef, total int) (kept []scanRef, cut map[string]bool) {
	cut = map[string]bool{}
	if len(refs) <= total {
		return refs, cut
	}
	rank := make([]int, len(refs))
	order := make([]int, len(refs))
	seen := map[string]int{}
	for i, r := range refs {
		order[i], rank[i] = i, seen[r.repo]
		seen[r.repo]++
	}
	slices.SortStableFunc(order, func(a, b int) int {
		return cmp.Or(cmp.Compare(rank[a], rank[b]), refs[b].rs.CreatedAt.Compare(refs[a].rs.CreatedAt))
	})
	for _, i := range order[total:] {
		cut[refs[i].repo] = true
	}
	order = order[:total]
	slices.Sort(order)
	kept = make([]scanRef, total)
	for n, i := range order {
		kept[n] = refs[i]
	}
	return kept, cut
}
