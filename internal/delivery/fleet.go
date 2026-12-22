package delivery

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// Fleet is the body of GET /api/delivery: the figures of every repository read together, then one report each, those with a deploy first.
// Measured counts the repositories whose deploy is known. With one repository its report carries the lists the figures were counted from.
type Fleet struct {
	Since        time.Time       `json:"since"`
	Until        time.Time       `json:"until"`
	Now          Figures         `json:"now"`
	Before       *Figures        `json:"before"`
	SlotS        int             `json:"slot_s"`
	Slots        []Slot          `json:"slots"`
	Measured     int             `json:"measured"`
	Repositories []Report        `json:"repositories"`
	Reads        model.ReadState `json:"reads"`
	PullReads    model.ReadState `json:"pull_reads"`
}

func rank(r Report) int {
	switch r.Reason {
	case "":
		return 0
	case NoDeploys:
		return 1
	}
	return 2
}

// FleetOf adds up the reports of one window and puts those with a deploy first, the most deployed on top.
func FleetOf(reports []Report, since, until time.Time) Fleet {
	out := Fleet{Since: since, Until: until, Repositories: append([]Report{}, reports...)}
	out.Now, out.Before, out.SlotS, out.Slots = Total(reports, since, until)
	for _, r := range reports {
		if r.Definition.Kind != "" {
			out.Measured++
		}
	}
	slices.SortStableFunc(out.Repositories, func(a, b Report) int {
		return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(b.Now.Deploys, a.Now.Deploys), strings.Compare(a.Repo, b.Repo))
	})
	return out
}
