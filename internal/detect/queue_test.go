package detect

import (
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func queueJob(id int64, label string, waitS int) model.Job {
	base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	started := base.Add(time.Duration(waitS) * time.Second)
	done := started.Add(time.Minute)
	return model.Job{ID: id, Labels: []string{label}, Status: model.StatusCompleted, CreatedAt: base, StartedAt: &started, CompletedAt: &done}
}

func TestQueueP95FlagsASaturatedLabelOnly(t *testing.T) {
	t.Parallel()
	in := model.Input{Run: model.Run{Jobs: []model.Job{
		queueJob(1, "ubuntu-latest", 5), queueJob(2, "ubuntu-latest", 10), queueJob(3, "ubuntu-latest", 400),
		queueJob(4, "windows-latest", 500), queueJob(5, "windows-latest", 600),
	}}}
	got := queueP95{}.Detect(in)
	if len(got) != 1 {
		t.Fatalf("findings = %+v", got)
	}
	f := got[0]
	if f.Target != "runner:linux" || f.Evidence["p95_s"].V != 400 || f.Evidence["jobs"].V != 3 {
		t.Fatalf("finding = %+v", f)
	}
}

func TestQueueP95ReadsItsThresholds(t *testing.T) {
	t.Parallel()
	in := model.Input{
		Run:    model.Run{Jobs: []model.Job{queueJob(1, "ubuntu-latest", 30), queueJob(2, "ubuntu-latest", 40)}},
		Config: model.Config{Thresholds: map[string]map[string]float64{"QUE001": {"p95_s": 30, "min_jobs": 2}}},
	}
	if got := (queueP95{}).Detect(in); len(got) != 1 {
		t.Fatalf("findings = %+v", got)
	}
	in.Config.Thresholds["QUE001"]["min_jobs"] = 3
	if got := (queueP95{}).Detect(in); len(got) != 0 {
		t.Fatalf("below min_jobs must stay quiet: %+v", got)
	}
}
