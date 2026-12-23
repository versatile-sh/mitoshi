package figures

import (
	"cmp"
	"slices"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// Page is the beginning of the list of runs an Ask is about: InRange counts what the filters and the range leave, Found those of them that the search finds, Total those of them that ended as asked.
// Cut counts the repositories with more runs in the range than are held, so that their older ones are missing, and Kept is the most that is held of one of these.
type Page struct {
	Runs    []model.RunSummary `json:"runs"`
	Total   int                `json:"total"`
	Found   int                `json:"found"`
	InRange int                `json:"in_range"`
	Running int                `json:"running"`
	Failed  int                `json:"failed"`
	Passed  int                `json:"passed"`
	Repos   int                `json:"repos"`
	Cut     int                `json:"cut,omitempty"`
	Kept    int                `json:"kept,omitempty"`
	Newest  *time.Time         `json:"newest"`
}

type stamped struct {
	run *model.RunSummary
	at  int64
	n   int
}

func later(a, b stamped) int { return cmp.Or(cmp.Compare(b.at, a.at), cmp.Compare(a.n, b.n)) }

type newest struct {
	most  int
	rows  []stamped
	floor int64
	full  bool
	n     int
}

const slack = 64

func (k *newest) add(r *model.RunSummary) {
	at := r.CreatedAt.UnixNano()
	k.n++
	if k.full && at < k.floor {
		return
	}
	k.rows = append(k.rows, stamped{run: r, at: at, n: k.n})
	if len(k.rows) >= 2*k.most+slack {
		k.sorted()
		k.floor, k.full = k.rows[len(k.rows)-1].at, true
	}
}

func (k *newest) sorted() []stamped {
	slices.SortFunc(k.rows, later)
	k.rows = k.rows[:min(len(k.rows), k.most)]
	return k.rows
}

// PageOf gives the first runs of the lists that a is about, at most as many as most: the ones that still go first, then the newest.
func PageOf(lists []List, a Ask, most int) Page {
	p := Page{Repos: len(lists)}
	goes, over, found := newest{most: most}, newest{most: most}, a.search()
	var last time.Time
	for _, l := range lists {
		if a.cuts(l) {
			p.Cut++
			p.Kept = max(p.Kept, len(l.Runs))
		}
		for i := range l.Runs {
			r := &l.Runs[i]
			if r.CreatedAt.After(last) {
				last = r.CreatedAt
			}
			if !a.covers(r.CreatedAt) || !a.picks(r) {
				continue
			}
			p.InRange++
			if !found(r) {
				continue
			}
			p.Found++
			switch {
			case r.Status != model.StatusCompleted:
				p.Running++
			case isFailed(r):
				p.Failed++
			case isPassed(r):
				p.Passed++
			}
			if !a.ended(r) {
				continue
			}
			p.Total++
			if r.Status == model.StatusCompleted {
				over.add(r)
			} else {
				goes.add(r)
			}
		}
	}
	if !last.IsZero() {
		p.Newest = &last
	}
	rows := append(goes.sorted(), over.sorted()...)
	p.Runs = make([]model.RunSummary, 0, min(len(rows), most))
	for _, s := range rows[:min(len(rows), most)] {
		p.Runs = append(p.Runs, *s.run)
	}
	return p
}
