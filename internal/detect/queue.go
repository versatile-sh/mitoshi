package detect

import (
	"slices"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/queue"
)

const (
	queueP95DefaultS = 120
	queueMinJobs     = 3
)

type queueP95 struct{}

func (queueP95) ID() string { return "QUE001" }

func (queueP95) Needs() []string { return []string{"jobs"} }

func (queueP95) Detect(in model.Input) []model.Finding {
	limit := Param(in.Config, "QUE001", "p95_s", queueP95DefaultS)
	minJobs := int(Param(in.Config, "QUE001", "min_jobs", queueMinJobs))
	waits := map[string][]float64{}
	for _, j := range in.Run.Ran() {
		if t := queue.Split(j); t.Started {
			label, _ := queue.Label(j)
			waits[label] = append(waits[label], t.Wait)
		}
	}
	labels := make([]string, 0, len(waits))
	for label := range waits {
		labels = append(labels, label)
	}
	slices.Sort(labels)
	var out []model.Finding
	for _, label := range labels {
		w := waits[label]
		p95 := queue.Percentile(w, 95)
		if len(w) < minJobs || p95 < limit {
			continue
		}
		title, said := waitsOf(w, p95)
		f := newFinding(in, "QUE001", "runner:"+label, title, model.SeverityMedium, "high")
		f.Happened = said
		f.Vs = "a start within " + dur(limit)
		f.Evidence["jobs"] = metric(float64(len(w)), "count")
		f.Evidence["p50_s"] = metric(queue.Percentile(w, 50), "s")
		f.Evidence["p95_s"] = metric(p95, "s")
		f.Action = model.Action{Kind: "add_runner_capacity", Text: "Add machines of this kind, or start fewer of these jobs at once."}
		f.Untrusted = map[string]string{"label": label}
		out = append(out, f)
	}
	return out
}

func waitsOf(waits []float64, long float64) (title, said string) {
	n, of := 0, len(waits)
	for _, w := range waits {
		if w >= long-0.05 {
			n++
		}
	}
	if n == of {
		return "All " + itoa(of) + " jobs waited " + dur(long) + " or longer for this kind of machine", "None of them started sooner."
	}
	return "Some jobs waited " + dur(long) + " or longer for this kind of machine",
		itoa(n) + " of " + itoa(of) + " jobs waited that long. Half of all waited " + dur(queue.Percentile(waits, 50)) + " or less."
}
