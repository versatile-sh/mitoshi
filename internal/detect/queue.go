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
	for _, j := range in.Run.Jobs {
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
		f := newFinding(in, "QUE001", "runner:"+label, "Queue wait p95 is "+f0(p95)+" s on "+label, model.SeverityMedium, "high")
		f.Vs = "rule: p95 queue wait of at least " + f0(limit) + " s over at least " + itoa(minJobs) + " jobs of one runner label"
		f.Evidence["jobs"] = metric(float64(len(w)), "count")
		f.Evidence["p50_s"] = metric(queue.Percentile(w, 50), "s")
		f.Evidence["p95_s"] = metric(p95, "s")
		f.Action = model.Action{Kind: "add_runner_capacity", Text: "Add capacity for the " + label + " runners or start fewer jobs at once: " + itoa(len(w)) + " jobs waited a p95 of " + f0(p95) + " s."}
		f.Untrusted = map[string]string{"label": label}
		out = append(out, f)
	}
	return out
}
