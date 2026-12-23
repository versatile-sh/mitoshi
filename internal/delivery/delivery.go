// Package delivery measures how a repository ships: how often it deploys, how long a change takes to get there, how often a deploy fails and how long it takes to recover.
// Every figure is counted from a list the report carries, and a figure without a source is absent.
package delivery

import (
	"cmp"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/queue"
)

// Kinds of definition: what counts as a deploy.
const (
	ByEnvironment = "environment"
	ByWorkflow    = "workflow"
	ByBranch      = "branch"
)

// Reasons a repository has no figures.
const (
	NoDefinition = "no_definition"
	NoDeploys    = "no_deploys"
)

// Outcomes of a deploy, and why one that ended well still counts as failed.
const (
	Success    = "success"
	Failed     = "failed"
	RolledBack = "rolled_back"
	Reverted   = "reverted"
)

const (
	maxName      = 200
	maxListed    = 200
	maxOptions   = 50
	briefOptions = 8
	leadHigh     = 90
	week         = 7 * 24 * time.Hour
)

// Definition says what a deploy is: a deployment to an environment, a finished run of a workflow, or a push to a branch. Auto is true when nobody named it.
type Definition struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
	Auto bool   `json:"auto"`
}

// ParseDefinition reads "environment:NAME", "workflow:NAME" or "branch:NAME".
func ParseDefinition(s string) (Definition, bool) {
	kind, name, ok := strings.Cut(s, ":")
	name = strings.TrimSpace(name)
	if !ok || name == "" || len(name) > maxName || (kind != ByEnvironment && kind != ByWorkflow && kind != ByBranch) {
		return Definition{}, false
	}
	return Definition{Kind: kind, Name: name}, true
}

// String is the definition as ParseDefinition reads it, empty for none.
func (d Definition) String() string {
	if d.Kind == "" {
		return ""
	}
	return d.Kind + ":" + d.Name
}

// Deploy is one finished deploy. DoneAt is when it ended; RestoreS is the time from there to the next good one, null while there is none.
type Deploy struct {
	ID         string        `json:"id"`
	At         time.Time     `json:"at"`
	DoneAt     time.Time     `json:"done_at"`
	SHA        string        `json:"sha"`
	Ref        string        `json:"ref"`
	URL        string        `json:"url"`
	Run        *model.RunRef `json:"run"`
	Outcome    string        `json:"outcome"`
	Changes    int           `json:"changes"`
	RestoredAt *time.Time    `json:"restored_at"`
	RestoreS   *float64      `json:"restore_s"`
}

// Change is one pull request on its way to a deploy. Title and Author are text of the repository.
type Change struct {
	Number    int       `json:"number"`
	Title     string    `json:"title"`
	Author    string    `json:"author"`
	URL       string    `json:"url"`
	StartedAt time.Time `json:"started_at"`
	MergedAt  time.Time `json:"merged_at"`
	DeployAt  time.Time `json:"deployed_at"`
	Deploy    string    `json:"deploy"`
	LeadS     float64   `json:"lead_s"`
	MergeS    float64   `json:"merge_s"`
}

// Figures are the four measures of one period, each with how many rows it was counted from; null when nothing supports it.
type Figures struct {
	Deploys     int      `json:"deploys"`
	PerDay      *float64 `json:"per_day"`
	Changes     int      `json:"changes"`
	LeadP50S    *float64 `json:"lead_p50_s"`
	LeadP90S    *float64 `json:"lead_p90_s"`
	Finished    int      `json:"finished"`
	Failures    int      `json:"failures"`
	FailurePct  *float64 `json:"failure_pct"`
	Restores    int      `json:"restores"`
	Unrestored  int      `json:"unrestored"`
	RestoreP50S *float64 `json:"restore_p50_s"`
}

// Slot is the deploys and changes of one day or week.
type Slot struct {
	At       time.Time `json:"at"`
	Good     int       `json:"good"`
	Bad      int       `json:"bad"`
	LeadP50S *float64  `json:"lead_p50_s"`
}

// Option is something a person can name as the deploy, with how often it was seen.
type Option struct {
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Count  int    `json:"count"`
	Likely bool   `json:"likely"`
}

// Report is the delivery of one repository. Before is null when the period before was not read whole. PartialBefore is set when some of the window was not read,
// and Unread when the token may not read the deployments of the repository.
type Report struct {
	Repo          string     `json:"repo"`
	Definition    Definition `json:"definition"`
	Reason        string     `json:"reason,omitempty"`
	Now           Figures    `json:"now"`
	Before        *Figures   `json:"before"`
	SlotS         int        `json:"slot_s"`
	Slots         []Slot     `json:"slots"`
	Deploys       []Deploy   `json:"deploys"`
	Changes       []Change   `json:"changes"`
	Options       []Option   `json:"options"`
	PartialBefore *time.Time `json:"partial_before"`
	Merged        int        `json:"merged"`
	Unread        bool       `json:"deployments_unread,omitempty"`
	list, past    lists
}

// Brief is the report without its lists, for a table of many repositories.
func (r Report) Brief() Report {
	r.Deploys, r.Changes = []Deploy{}, []Change{}
	r.Options = r.Options[:min(len(r.Options), briefOptions)]
	return r
}

// Total measures several repositories as one: every deploy and every change counts once. Before is null when one of them was not read that far.
// The slots are those of the reports, which must cover the same window.
func Total(reports []Report, since, until time.Time) (now Figures, before *Figures, slotS int, sum []Slot) {
	var list, past lists
	whole, size := true, slotSize(since, until)
	for _, r := range reports {
		if r.Definition.Kind == "" {
			continue
		}
		list = list.with(r.list)
		past = past.with(r.past)
		whole = whole && r.Before != nil
	}
	now = measure(list, until.Sub(since))
	if whole {
		f := measure(past, until.Sub(since))
		before = &f
	}
	return now, before, int(size.Seconds()), slots(list, since, until, size)
}

// Input is what a report is built from: what the repository host recorded, the finished runs, and the definition a person gave, if any.
type Input struct {
	Repo         string
	Facts        model.DeliveryFacts
	Runs         model.RunHistory
	Definition   Definition
	Since, Until time.Time
}

var (
	likelyEnvironment = regexp.MustCompile(`(?i)^(prod|production|live)\b`)
	likelyWorkflow    = regexp.MustCompile(`(?i)\b(deploy|release|publish|ship|rollout|promote)`)
	likelyBranch      = regexp.MustCompile(`(?i)^(prod|production|release|live|stable)\b`)
	versionTag        = regexp.MustCompile(`^v?\d+(\.\d+)+`)
	revertTitle       = regexp.MustCompile(`^Revert "(.+)"$`)
	revertNumber      = regexp.MustCompile(`#(\d+)\)?"?$`)
)

// Build measures a repository from Since to Until and compares it with the equally long period before.
func Build(in Input) Report {
	rep := Report{Repo: in.Repo, Definition: in.Definition, Slots: []Slot{}, Deploys: []Deploy{}, Changes: []Change{}, Options: options(in), Unread: in.Facts.DeploymentsUnread}
	previous := in.Since.Add(-in.Until.Sub(in.Since))
	for _, p := range in.Facts.Pulls {
		if within(p.MergedAt, in.Since, in.Until) {
			rep.Merged++
		}
	}
	if rep.Definition.Kind == "" {
		rep.Definition = automatic(rep.Options)
	}
	if rep.Definition.Kind == "" {
		rep.Reason = NoDefinition
		return rep
	}
	all := in.deploys(rep.Definition)
	changes := in.changes(all)
	blame(all, in.Facts.Pulls, changes)
	restore(all)
	reach := in.reach(rep.Definition)
	if reach.After(in.Since) {
		rep.PartialBefore = &reach
	}
	span := in.Until.Sub(in.Since)
	rep.list = period(all, changes, in.Since, in.Until)
	rep.Now = measure(rep.list, span)
	if !reach.After(previous) {
		rep.past = period(all, changes, previous, in.Since.Add(-time.Nanosecond))
		before := measure(rep.past, span)
		rep.Before = &before
	}
	if len(rep.list.deploys) == 0 {
		rep.Reason = NoDeploys
	}
	size := slotSize(in.Since, in.Until)
	rep.SlotS, rep.Slots = int(size.Seconds()), slots(rep.list, in.Since, in.Until, size)
	rep.Deploys = append(rep.Deploys, rep.list.deploys[:min(len(rep.list.deploys), maxListed)]...)
	rep.Changes = append(rep.Changes, rep.list.changes[:min(len(rep.list.changes), maxListed)]...)
	return rep
}

func slotSize(since, until time.Time) time.Duration {
	if until.Sub(since) > 45*24*time.Hour {
		return week
	}
	return 24 * time.Hour
}

func within(t, since, until time.Time) bool { return !t.Before(since) && !t.After(until) }

func (in Input) reach(d Definition) time.Time {
	from := in.Runs.From
	if d.Kind == ByEnvironment {
		from = in.Facts.DeploymentsFrom
	}
	if in.Facts.PullsFrom.After(from) {
		from = in.Facts.PullsFrom
	}
	return from
}

func options(in Input) []Option {
	type key struct{ kind, name string }
	count := map[key]int{}
	for _, d := range in.Facts.Deployments {
		count[key{ByEnvironment, d.Environment}]++
	}
	for _, r := range in.Runs.Runs {
		if r.Workflow != "" && model.WorkflowOf(r.Workflow) != model.Dependabot {
			count[key{ByWorkflow, r.Workflow}]++
		}
		if r.Event == "push" && r.Branch != "" && !versionTag.MatchString(r.Branch) {
			count[key{ByBranch, r.Branch}]++
		}
	}
	out := make([]Option, 0, len(count))
	for k, n := range count {
		o := Option{Kind: k.kind, Name: k.name, Count: n}
		switch k.kind {
		case ByEnvironment:
			o.Likely = likelyEnvironment.MatchString(k.name)
		case ByWorkflow:
			o.Likely = likelyWorkflow.MatchString(k.name)
		case ByBranch:
			o.Likely = likelyBranch.MatchString(k.name)
		}
		out = append(out, o)
	}
	order := map[string]int{ByEnvironment: 0, ByWorkflow: 1, ByBranch: 2}
	slices.SortFunc(out, func(a, b Option) int {
		likely := 0
		if a.Likely != b.Likely {
			likely = 1
			if a.Likely {
				likely = -1
			}
		}
		return cmp.Or(cmp.Compare(order[a.Kind], order[b.Kind]), likely, cmp.Compare(b.Count, a.Count), strings.Compare(a.Name, b.Name))
	})
	return out[:min(len(out), maxOptions)]
}

func automatic(list []Option) Definition {
	if len(list) == 0 || list[0].Kind != ByEnvironment {
		return Definition{}
	}
	return Definition{Kind: ByEnvironment, Name: list[0].Name, Auto: true}
}

func (in Input) deploys(d Definition) []Deploy {
	var out []Deploy
	switch d.Kind {
	case ByEnvironment:
		out = fromDeployments(in.Facts.Deployments, d.Name)
	case ByWorkflow:
		out = fromRuns(in.Runs.Runs, d.Name)
	case ByBranch:
		out = fromBranch(in.Runs.Runs, d.Name)
	}
	slices.SortStableFunc(out, func(a, b Deploy) int { return a.DoneAt.Compare(b.DoneAt) })
	return out
}

func fromDeployments(list []model.Deployment, environment string) (out []Deploy) {
	for _, d := range list {
		if !strings.EqualFold(d.Environment, environment) {
			continue
		}
		v := Deploy{ID: strconv.FormatInt(d.ID, 10), At: d.CreatedAt, SHA: d.SHA, Ref: d.Ref, URL: d.URL}
		for _, s := range d.States {
			switch strings.ToLower(s.State) {
			case "success", "active":
				if v.Outcome != Success {
					v.Outcome, v.DoneAt = Success, s.At
				}
			case "failure", "error":
				v.Outcome, v.DoneAt = Failed, s.At
			case "inactive":
				if v.Outcome == "" {
					v.Outcome, v.DoneAt = Success, d.CreatedAt
				}
			}
		}
		if v.Outcome != "" {
			out = append(out, v)
		}
	}
	return out
}

func outcomeOf(c model.Conclusion) string {
	switch c {
	case model.ConclusionSuccess:
		return Success
	case model.ConclusionFailure, model.ConclusionTimedOut:
		return Failed
	}
	return ""
}

func fromRuns(runs []model.Run, workflow string) (out []Deploy) {
	for _, r := range runs {
		outcome := outcomeOf(r.Conclusion)
		if !strings.EqualFold(r.Workflow, workflow) || r.CompletedAt == nil || outcome == "" || strings.HasPrefix(r.Event, "pull_request") {
			continue
		}
		ref := r.RunRef
		out = append(out, Deploy{ID: strconv.FormatInt(r.ID, 10), At: r.CreatedAt, DoneAt: *r.CompletedAt, SHA: r.SHA, Ref: r.Branch, URL: r.URL, Run: &ref, Outcome: outcome})
	}
	return out
}

func fromBranch(runs []model.Run, branch string) (out []Deploy) {
	bySHA := map[string]int{}
	for _, r := range runs {
		if r.Event != "push" || r.Branch != branch || r.CompletedAt == nil {
			continue
		}
		outcome := outcomeOf(r.Conclusion)
		if outcome == "" {
			continue
		}
		i, ok := bySHA[r.SHA]
		if !ok {
			ref := r.RunRef
			bySHA[r.SHA] = len(out)
			out = append(out, Deploy{ID: r.SHA, At: r.CreatedAt, DoneAt: *r.CompletedAt, SHA: r.SHA, Ref: r.Branch, URL: r.URL, Run: &ref, Outcome: outcome})
			continue
		}
		d := &out[i]
		if r.CreatedAt.Before(d.At) {
			d.At = r.CreatedAt
		}
		if r.CompletedAt.After(d.DoneAt) {
			d.DoneAt = *r.CompletedAt
		}
		if outcome == Failed && d.Outcome != Failed {
			ref := r.RunRef
			d.Outcome, d.URL, d.Run = Failed, r.URL, &ref
		}
	}
	return out
}

func (in Input) changes(all []Deploy) (out []Change) {
	for _, p := range in.Facts.Pulls {
		if in.Facts.DefaultBranch != "" && p.Base != in.Facts.DefaultBranch {
			continue
		}
		i := slices.IndexFunc(all, func(d Deploy) bool {
			return d.Outcome == Success && (d.SHA == p.MergeSHA && p.MergeSHA != "" || !d.At.Before(p.MergedAt))
		})
		if i < 0 {
			continue
		}
		start := p.CreatedAt
		if p.FirstCommitAt != nil && p.FirstCommitAt.Before(start) {
			start = *p.FirstCommitAt
		}
		all[i].Changes++
		out = append(out, Change{
			Number: p.Number, Title: p.Title, Author: p.Author, URL: p.URL, StartedAt: start, MergedAt: p.MergedAt, DeployAt: all[i].DoneAt,
			Deploy: all[i].ID, LeadS: math.Max(0, all[i].DoneAt.Sub(start).Seconds()), MergeS: math.Max(0, p.MergedAt.Sub(start).Seconds()),
		})
	}
	slices.SortStableFunc(out, func(a, b Change) int { return cmp.Or(a.DeployAt.Compare(b.DeployAt), cmp.Compare(a.Number, b.Number)) })
	return out
}

func blame(all []Deploy, pulls []model.MergedPull, changes []Change) {
	first := map[string]int{}
	last := -1
	for i := range all {
		if all[i].Outcome != Success {
			continue
		}
		at, seen := first[all[i].SHA]
		if !seen {
			first[all[i].SHA] = i
		}
		if seen && last >= 0 && at < first[all[last].SHA] && all[last].Outcome == Success {
			all[last].Outcome = RolledBack
		}
		last = i
	}
	deployed := map[int]string{}
	titles := map[string]int{}
	for _, c := range changes {
		deployed[c.Number] = c.Deploy
		titles[c.Title] = c.Number
	}
	for _, p := range pulls {
		m := revertTitle.FindStringSubmatch(p.Title)
		if m == nil {
			continue
		}
		number, ok := titles[m[1]]
		if n := revertNumber.FindStringSubmatch(m[1]); !ok && n != nil {
			number, _ = strconv.Atoi(n[1])
		}
		for i := range all {
			if all[i].ID == deployed[number] && all[i].Outcome == Success && all[i].DoneAt.Before(p.MergedAt) {
				all[i].Outcome = Reverted
			}
		}
	}
}

func restore(all []Deploy) {
	var good *Deploy
	for i := len(all) - 1; i >= 0; i-- {
		d := &all[i]
		if d.Outcome == Success {
			good = d
			continue
		}
		if good != nil {
			at, s := good.DoneAt, good.DoneAt.Sub(d.DoneAt).Seconds()
			d.RestoredAt, d.RestoreS = &at, &s
		}
	}
}

type lists struct {
	deploys []Deploy
	changes []Change
}

func (l lists) with(more lists) lists {
	return lists{append(l.deploys, more.deploys...), append(l.changes, more.changes...)}
}

func period(all []Deploy, changes []Change, since, until time.Time) (l lists) {
	for i := len(all) - 1; i >= 0; i-- {
		if within(all[i].DoneAt, since, until) {
			l.deploys = append(l.deploys, all[i])
		}
	}
	for i := len(changes) - 1; i >= 0; i-- {
		if within(changes[i].DeployAt, since, until) {
			l.changes = append(l.changes, changes[i])
		}
	}
	return l
}

func measure(l lists, span time.Duration) Figures {
	f := Figures{Changes: len(l.changes)}
	var restores, leads []float64
	for _, d := range l.deploys {
		f.Finished++
		if d.Outcome != Failed {
			f.Deploys++
		}
		if d.Outcome == Success {
			continue
		}
		f.Failures++
		if d.RestoreS == nil {
			f.Unrestored++
			continue
		}
		restores = append(restores, *d.RestoreS)
	}
	for _, c := range l.changes {
		leads = append(leads, c.LeadS)
	}
	f.Restores = len(restores)
	if f.Finished == 0 {
		return f
	}
	perDay := round2(float64(f.Deploys) / math.Max(1, span.Hours()/24))
	pct := math.Round(1000*float64(f.Failures)/float64(f.Finished)) / 10
	f.PerDay, f.FailurePct = &perDay, &pct
	if len(leads) > 0 {
		p50, p90 := math.Round(detect.Median(leads)), math.Round(queue.Percentile(leads, leadHigh))
		f.LeadP50S, f.LeadP90S = &p50, &p90
	}
	if len(restores) > 0 {
		p50 := math.Round(detect.Median(restores))
		f.RestoreP50S = &p50
	}
	return f
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

func slots(l lists, since, until time.Time, size time.Duration) []Slot {
	first := since.UTC().Truncate(size)
	out := make([]Slot, int(until.Sub(first)/size)+1)
	leads := make([][]float64, len(out))
	for i := range out {
		out[i].At = first.Add(time.Duration(i) * size)
	}
	for _, d := range l.deploys {
		if i := int(d.DoneAt.Sub(first) / size); d.Outcome == Success {
			out[i].Good++
		} else {
			out[i].Bad++
		}
	}
	for _, c := range l.changes {
		i := int(c.DeployAt.Sub(first) / size)
		leads[i] = append(leads[i], c.LeadS)
	}
	for i, v := range leads {
		if len(v) > 0 {
			p50 := math.Round(detect.Median(v))
			out[i].LeadP50S = &p50
		}
	}
	return out
}
