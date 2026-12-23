// Package detect holds the rule engine that turns a run into findings.
package detect

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// All returns every built-in detector in a stable order.
func All() []model.Detector {
	return append([]model.Detector{
		shardImbalance{}, criticalPath{}, dominantStep{}, duplicateWork{}, queueWait{}, queueP95{},
		setupOverhead{}, cacheCost{},
		underusedRunner{}, cpuSaturation{}, memoryPressure{}, ioBound{},
		timeoutProximity{}, regression{}, cost{},
	}, append(failureDetectors(), vtcHints{})...)
}

// CriticalPath returns the job IDs, in time order, of the chain that sets the run end, among the jobs that the attempt ran itself.
// It starts at the last-finishing job and repeatedly steps back to the latest-finishing job that ended before the current one started; it ignores needs.
func CriticalPath(r model.Run) []int64 {
	type node struct {
		id         int64
		start, end time.Time
	}
	var nodes []node
	for _, j := range r.Ran() {
		if j.StartedAt == nil || skippedJob(j) {
			continue
		}
		end := *j.StartedAt
		if j.CompletedAt != nil {
			end = *j.CompletedAt
		} else if r.ObservedAt.After(end) {
			end = r.ObservedAt
		}
		nodes = append(nodes, node{j.ID, *j.StartedAt, end})
	}
	if len(nodes) == 0 {
		return nil
	}
	later := func(a, b node) bool { return a.end.After(b.end) || (a.end.Equal(b.end) && a.id < b.id) }
	cur := nodes[0]
	for _, n := range nodes[1:] {
		if later(n, cur) {
			cur = n
		}
	}
	path := []int64{cur.id}
	seen := map[int64]bool{cur.id: true}
	for {
		var next *node
		for i := range nodes {
			n := nodes[i]
			if seen[n.id] || n.end.After(cur.start) {
				continue
			}
			if next == nil || later(n, *next) {
				next = &nodes[i]
			}
		}
		if next == nil {
			break
		}
		cur = *next
		seen[cur.id] = true
		path = append(path, cur.id)
	}
	for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
		path[i], path[j] = path[j], path[i]
	}
	return path
}

func engineID(ds []model.Detector) string {
	ids := make([]string, len(ds))
	for i, d := range ds {
		ids[i] = d.ID()
	}
	h := sha256.Sum256([]byte(strings.Join(ids, ",")))
	return "mitoshi/" + hex.EncodeToString(h[:4])
}

func missingInput(in model.Input, d model.Detector) string {
	for _, n := range d.Needs() {
		switch n {
		case "jobs":
			if len(in.Run.Ran()) == 0 {
				return "no jobs"
			}
		case "samples":
			if !hasSamples(in.Samples) {
				return "nothing was measured on the machines"
			}
		case "history":
			if len(in.History) == 0 {
				return "there is no earlier run to compare with"
			}
		}
	}
	return ""
}

func savingsOf(f model.Finding) float64 {
	if f.Savings.Seconds == nil {
		return 0
	}
	return *f.Savings.Seconds
}

func offPath(f model.Finding) bool {
	jobs, counted := f.Evidence["path_jobs"]
	return counted && jobs.V == 0
}

func sortFindings(fs []model.Finding) {
	sort.SliceStable(fs, func(a, b int) bool {
		ra, rb := model.SeverityRank(fs[a].Severity), model.SeverityRank(fs[b].Severity)
		if ra != rb {
			return ra > rb
		}
		if sa, sb := savingsOf(fs[a]), savingsOf(fs[b]); sa != sb {
			return sa > sb
		}
		if oa, ob := offPath(fs[a]), offPath(fs[b]); oa != ob && fs[a].Detector == fs[b].Detector {
			return ob
		}
		return fs[a].ID < fs[b].ID
	})
}

// TotalsOf sums a run into duration, machine time, waiting time, billed minutes, cost, longest path and the savings of fs without counting a job twice.
func TotalsOf(in model.Input, fs []model.Finding) model.Totals {
	now := Clock(in)
	t := model.Totals{CriticalPath: CriticalPath(in.Run)}
	if t.CriticalPath == nil {
		t.CriticalPath = []int64{}
	}
	if w := RunEnd(in.Run, now).Sub(RunStart(in.Run)).Seconds(); w > 0 {
		t.WallS = round2(w)
	}
	var runner, queue float64
	for _, j := range in.Run.Ran() {
		if !skippedJob(j) {
			runner += JobDurationS(j, now)
		}
		queue += QueueS(j, now)
	}
	t.RunnerS, t.QueueS = round2(runner), round2(queue)
	t.BilledMin, t.CostUSD = billed(in)

	secs, usd := map[string]float64{}, map[string]float64{}
	hasUSD := false
	for _, f := range fs {
		key := f.ID
		if f.JobID != 0 {
			key = "job:" + strconv.FormatInt(f.JobID, 10)
		}
		if s := savingsOf(f); s > secs[key] {
			secs[key] = s
		}
		if f.Savings.USD != nil {
			hasUSD = true
			if *f.Savings.USD > usd[key] {
				usd[key] = *f.Savings.USD
			}
		}
	}
	if len(secs) > 0 {
		var s float64
		for _, v := range secs {
			s += v
		}
		t.SavedS = ptr(round2(s))
	}
	if hasUSD {
		var s float64
		for _, v := range usd {
			s += v
		}
		t.SavedUSD = ptr(round2(s))
	}
	return t
}

// Analyze runs ds over in and returns the sorted findings with totals and coverage; it is pure and deterministic.
func Analyze(in model.Input, ds []model.Detector) model.Analysis {
	in.Config = Resolve(in.Config)
	in.Now = Clock(in)
	cov := model.Coverage{Sources: []string{"jobs"}, Skipped: []model.Skipped{}}
	if len(in.History) > 0 {
		cov.Sources = append(cov.Sources, "history")
	}
	if hasSamples(in.Samples) {
		cov.Sources = append(cov.Sources, "samples")
	}
	findings := []model.Finding{}
	for _, d := range ds {
		if why := missingInput(in, d); why != "" {
			cov.Skipped = append(cov.Skipped, model.Skipped{ID: d.ID(), Reason: why})
			continue
		}
		findings = append(findings, d.Detect(in)...)
	}
	sortFindings(findings)
	return model.Analysis{
		Schema:   model.SchemaVersion,
		Run:      in.Run.RunRef,
		URL:      in.Run.URL,
		Status:   in.Run.Status,
		Totals:   TotalsOf(in, findings),
		Coverage: cov,
		Findings: findings,
		Engine:   engineID(ds),
		At:       in.Now,
	}
}
