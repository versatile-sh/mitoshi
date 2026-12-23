package diag

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	maxGateNames   = 4
	maxUpstream    = 12
	cancelWindow   = 90 * time.Second
	failFastWindow = 120 * time.Second
	gateTitle      = "Gate failed"
)

var reGate = regexp.MustCompile(`(?i)(\bsucceeded\b|\bgate\b|\bci[- ]ok\b|\ball (?:checks|jobs|tests)\b|\brequired (?:checks|jobs)\b|\baggregate\b)`)

// RefineInput is the whole run around the failures of its jobs: History holds other runs, possibly of other workflows, used to explain cancellations.
type RefineInput struct {
	Run      model.Run
	History  []model.Run
	Failures []model.Failure
}

// Refine turns per-job failures into per-run ones: it explains cancelled jobs, collapses identical failures of sibling jobs into one with JobIDs,
// turns gate-job failures into FailGate failures, links each failure to the ones that came before it, and ranks them with Order.
func Refine(in RefineInput) []model.Failure {
	fs := explainCancelled(in, in.Failures)
	fs = collapse(fs)
	g := graphOf(in.Run)
	fs = markGates(g, fs)
	return Order(in.Run, linkEarlier(g, fs))
}

func collapseKey(f model.Failure) string { return strconv.Itoa(f.StepNumber) + "|" + failureKey(f) }

func collapse(fs []model.Failure) []model.Failure {
	at := map[string]int{}
	out := make([]model.Failure, 0, len(fs))
	for _, f := range fs {
		k := collapseKey(f)
		i, seen := at[k]
		if !seen {
			at[k] = len(out)
			out = append(out, f)
			continue
		}
		first := &out[i]
		if len(first.JobIDs) == 0 {
			first.JobIDs = []int64{first.JobID}
		}
		if !hasJob(first.JobIDs, f.JobID) {
			first.JobIDs = append(first.JobIDs, f.JobID)
		}
		first.Count = len(first.JobIDs)
	}
	return out
}

func hasJob(ids []int64, id int64) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

func failureIsGeneric(f model.Failure) bool {
	return f.Kind == model.FailUnknown && f.Tool == "" && (strings.HasPrefix(f.Title, "Step \"") || f.Title == "Job failed")
}

func stepNameOf(j model.Job, n int) string {
	for _, s := range j.Steps {
		if s.Number == n {
			return s.Name
		}
	}
	return ""
}

func looksLikeGate(j model.Job, f model.Failure) bool {
	if reGate.MatchString(stepNameOf(j, f.StepNumber)) || reGate.MatchString(j.Name) {
		return true
	}
	return f.StepNumber == 0 && (reGate.MatchString(f.Title) || failedStepLooksLikeGate(j))
}

func failedStepLooksLikeGate(j model.Job) bool {
	for _, s := range j.Steps {
		if s.Conclusion == model.ConclusionFailure && reGate.MatchString(s.Name) {
			return true
		}
	}
	return false
}

func failedJob(j model.Job) bool {
	return j.Conclusion == model.ConclusionFailure || j.Conclusion == model.ConclusionTimedOut || j.Conclusion == model.ConclusionCancelled
}

func (g needGraph) behindGate(f model.Failure, gates map[int64]bool) []model.Job {
	var out []model.Job
	for _, id := range jobsHit(f) {
		j, _ := jobByID(g.run, id)
		failed, known := g.failedNeeds(j, gates)
		if len(failed) == 0 && !known {
			return slices.DeleteFunc(slices.Clone(g.run.Jobs), func(j model.Job) bool { return gates[j.ID] || !failedJob(j) })
		}
		out = append(out, failed...)
	}
	return out
}

func gateNames(jobs []model.Job) string {
	var names []string
	seen := map[string]bool{}
	for _, j := range jobs {
		n := j.Name
		if j.Group != "" {
			n = j.Group
		}
		if !seen[n] {
			seen[n] = true
			names = append(names, n)
		}
	}
	extra := 0
	if len(names) > maxGateNames {
		extra = len(names) - maxGateNames
		names = names[:maxGateNames]
	}
	out := strings.Join(names, ", ")
	if extra > 0 {
		out += " and " + strconv.Itoa(extra) + " more"
	}
	return out
}

func markGates(g needGraph, fs []model.Failure) []model.Failure {
	gates := map[int64]bool{}
	for _, f := range fs {
		j, ok := jobByID(g.run, f.JobID)
		if ok && failureIsGeneric(f) && looksLikeGate(j, f) {
			gates[j.ID] = true
			for _, id := range f.JobIDs {
				gates[id] = true
			}
		}
	}
	if len(gates) == 0 {
		return fs
	}
	out := make([]model.Failure, len(fs))
	copy(out, fs)
	for i, f := range out {
		if !gates[f.JobID] || !failureIsGeneric(f) {
			continue
		}
		up := g.behindGate(f, gates)
		ids := upstreamIDs(fs, up, gates)
		if len(up) == 0 || len(ids) == 0 {
			continue
		}
		f.Kind = model.FailGate
		f.Title = cleanText(gateTitle+" because "+gateNames(up)+" failed", maxTitle)
		f.Message = "this job only reports the result of the jobs it waits for; its own log holds no cause"
		f.Hint = "Fix the failures listed in upstream: this job turns red only because they failed, and rerunning it alone changes nothing."
		f.Upstream = ids
		f.ID = failureID(f.JobID, f)
		out[i] = f
	}
	return out
}

func upstreamIDs(fs []model.Failure, up []model.Job, gates map[int64]bool) []string {
	want := map[int64]bool{}
	for _, j := range up {
		want[j.ID] = true
	}
	var ids []string
	for _, f := range fs {
		if gates[f.JobID] && failureIsGeneric(f) {
			continue
		}
		hit := want[f.JobID]
		for _, id := range f.JobIDs {
			hit = hit || want[id]
		}
		if hit && len(ids) < maxUpstream {
			ids = append(ids, f.ID)
		}
	}
	return ids
}

func earlierSteps(fs []model.Failure, f model.Failure, job int64) []string {
	var ids []string
	for _, e := range fs {
		if e.Kind != model.FailGate && e.StepNumber > 0 && e.StepNumber < f.StepNumber && hasJob(jobsHit(e), job) {
			ids = append(ids, e.ID)
		}
	}
	return ids
}

func linkEarlier(g needGraph, fs []model.Failure) []model.Failure {
	gates := map[int64]bool{}
	for _, f := range fs {
		if f.Kind == model.FailGate {
			for _, id := range jobsHit(f) {
				gates[id] = true
			}
		}
	}
	out := slices.Clone(fs)
	for i, f := range out {
		if f.Kind != model.FailGate {
			out[i].Upstream = g.earlier(fs, f, gates)
		}
	}
	return out
}

func (g needGraph) earlier(fs []model.Failure, f model.Failure, gates map[int64]bool) []string {
	var out []string
	for _, id := range jobsHit(f) {
		ids := earlierSteps(fs, f, id)
		if len(ids) == 0 {
			j, _ := jobByID(g.run, id)
			failed, _ := g.failedNeeds(j, gates)
			ids = upstreamIDs(fs, failed, gates)
		}
		if len(ids) == 0 {
			return nil
		}
		for _, id := range ids {
			if !slices.Contains(out, id) {
				out = append(out, id)
			}
		}
	}
	return out[:min(len(out), maxUpstream)]
}

func absDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

func supersededBy(in RefineInput, done time.Time) (model.Run, bool) {
	var best model.Run
	found := false
	var gap time.Duration
	for _, h := range in.History {
		if h.ID <= in.Run.ID || h.Workflow != in.Run.Workflow || h.Branch != in.Run.Branch {
			continue
		}
		d := absDuration(h.CreatedAt.Sub(done))
		if d > cancelWindow || (found && d >= gap) {
			continue
		}
		best, gap, found = h, d, true
	}
	return best, found
}

func failedSibling(in RefineInput, j model.Job, done time.Time) (model.Job, bool) {
	var best model.Job
	found := false
	var gap time.Duration
	for _, s := range in.Run.Jobs {
		if s.ID == j.ID || s.Group == "" || s.Group != j.Group || s.CompletedAt == nil {
			continue
		}
		if s.Conclusion != model.ConclusionFailure && s.Conclusion != model.ConclusionTimedOut {
			continue
		}
		d := done.Sub(*s.CompletedAt)
		if d < -5*time.Second || d > failFastWindow || (found && d >= gap) {
			continue
		}
		best, gap, found = s, d, true
	}
	return best, found
}

func explainCancelled(in RefineInput, fs []model.Failure) []model.Failure {
	out := make([]model.Failure, len(fs))
	copy(out, fs)
	for i, f := range out {
		if f.Kind != model.FailCancelled || f.Title != "Job was cancelled" {
			continue
		}
		j, ok := jobByID(in.Run, f.JobID)
		if !ok || j.CompletedAt == nil {
			continue
		}
		if h, ok := supersededBy(in, *j.CompletedAt); ok {
			f.Message = cleanText("cancelled when run "+strconv.FormatInt(h.ID, 10)+" started on branch "+h.Branch+" (a concurrency group with cancel-in-progress)", 600)
			f.Hint = "Nothing to fix here: a newer run of this workflow on the same branch superseded this one, so read run " + strconv.FormatInt(h.ID, 10) + " for the result; remove cancel-in-progress from the concurrency group only if runs must not cancel each other."
			out[i] = f
			continue
		}
		if s, ok := failedSibling(in, j, *j.CompletedAt); ok {
			f.Message = cleanText("cancelled after the sibling job "+s.Name+" failed (matrix fail-fast)", 600)
			f.Hint = "Fix the failed sibling job first: the matrix stops the others when one fails. Set strategy.fail-fast to false to see every job finish."
			out[i] = f
		}
	}
	return out
}
