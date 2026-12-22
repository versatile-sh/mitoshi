package delivery

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const maxTogether = 200

// RepoDeploy is a deploy in a list over several repositories.
type RepoDeploy struct {
	Repo string `json:"repo"`
	Deploy
}

// RepoChange is a change in a list over several repositories.
type RepoChange struct {
	Repo string `json:"repo"`
	Change
}

// Fleet is the body of GET /api/delivery: the figures of every repository read together, then one report each, those with a deploy first.
// Measured counts the repositories whose deploy is known. The lists the figures were counted from are in the report of the one repository asked for, else in Deploys and Changes.
type Fleet struct {
	Since        time.Time       `json:"since"`
	Until        time.Time       `json:"until"`
	Now          Figures         `json:"now"`
	Before       *Figures        `json:"before"`
	SlotS        int             `json:"slot_s"`
	Slots        []Slot          `json:"slots"`
	Measured     int             `json:"measured"`
	Repositories []Report        `json:"repositories"`
	Deploys      []RepoDeploy    `json:"deploys,omitempty"`
	Changes      []RepoChange    `json:"changes,omitempty"`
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

// Together moves the lists of every report into one, the newest 200 deploys and changes first, and leaves the reports brief.
func (f Fleet) Together() Fleet {
	reports := make([]Report, 0, len(f.Repositories))
	for _, r := range f.Repositories {
		for _, d := range r.Deploys {
			f.Deploys = append(f.Deploys, RepoDeploy{r.Repo, d})
		}
		for _, c := range r.Changes {
			f.Changes = append(f.Changes, RepoChange{r.Repo, c})
		}
		reports = append(reports, r.Brief())
	}
	f.Repositories = reports
	slices.SortStableFunc(f.Deploys, func(a, b RepoDeploy) int { return b.DoneAt.Compare(a.DoneAt) })
	slices.SortStableFunc(f.Changes, func(a, b RepoChange) int { return b.DeployAt.Compare(a.DeployAt) })
	f.Deploys = f.Deploys[:min(len(f.Deploys), maxTogether)]
	f.Changes = f.Changes[:min(len(f.Changes), maxTogether)]
	return f
}
