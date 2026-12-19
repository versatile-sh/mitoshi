package queue

import (
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

var t0 = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

func at(s int) *time.Time {
	v := t0.Add(time.Duration(s) * time.Second)
	return &v
}

func job(id int64, labels []string, runner string, created int, started, completed *time.Time) model.Job {
	return model.Job{
		ID: id, Labels: labels, RunnerName: runner, Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess,
		CreatedAt: *at(created), StartedAt: started, CompletedAt: completed,
	}
}

func TestSplitHandlesMissingAndReversedTimestamps(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		job  model.Job
		want Timing
	}{
		"normal":         {job(1, nil, "", 0, at(30), at(90)), Timing{Wait: 30, Exec: 60, Started: true, Finished: true}},
		"unstarted":      {job(2, nil, "", 0, nil, nil), Timing{}},
		"running":        {job(3, nil, "", 0, at(10), nil), Timing{Wait: 10, Started: true}},
		"started first":  {job(4, nil, "", 50, at(10), at(20)), Timing{Invalid: true}},
		"zero created":   {model.Job{ID: 5, StartedAt: at(10)}, Timing{Invalid: true}},
		"end before beg": {job(6, nil, "", 0, at(10), at(5)), Timing{Wait: 10, Started: true}},
	}
	for name, c := range cases {
		if got := Split(c.job); got != c.want {
			t.Errorf("%s: got %+v want %+v", name, got, c.want)
		}
	}
}

func TestLabelKinds(t *testing.T) {
	t.Parallel()
	cases := []struct {
		labels []string
		runner string
		label  string
		kind   string
	}{
		{[]string{"ubuntu-latest"}, "", "linux", KindHosted},
		{[]string{"ubuntu-latest-8-cores"}, "", "linux-8-cores", KindLarger},
		{[]string{"macos-latest-xlarge"}, "", "macos-xl", KindLarger},
		{[]string{"self-hosted", "linux", "x64"}, "box-1", "self-hosted", KindSelf},
		{[]string{"self-hosted", "gpu"}, "box-2", "self-hosted:gpu", KindSelf},
		{[]string{"self-hosted", "arc-build"}, "arc-build-x7k2p-runner-9fq2z", "arc:arc-build", KindARC},
	}
	for _, c := range cases {
		label, kind := Label(model.Job{Labels: c.labels, RunnerName: c.runner})
		if label != c.label || kind != c.kind {
			t.Errorf("%v: got %s/%s want %s/%s", c.labels, label, kind, c.label, c.kind)
		}
	}
}

func TestPercentileNearestRank(t *testing.T) {
	t.Parallel()
	v := []float64{40, 10, 30, 20, 50, 60, 70, 80, 90, 100}
	if got := Percentile(v, 50); got != 50 {
		t.Errorf("p50 = %v", got)
	}
	if got := Percentile(v, 95); got != 100 {
		t.Errorf("p95 = %v", got)
	}
	if got := Percentile(nil, 95); got != 0 {
		t.Errorf("empty = %v", got)
	}
}

func TestBuildGoldenAggregates(t *testing.T) {
	t.Parallel()
	hosted := []string{"ubuntu-latest"}
	arc := []string{"self-hosted", "arc-build"}
	entries := []Entry{
		{"a/x", job(1, hosted, "", 0, at(10), at(70))},
		{"a/x", job(2, hosted, "", 0, at(20), at(80))},
		{"a/x", job(2, hosted, "", 0, at(20), at(80))},
		{"a/y", job(3, hosted, "", 0, at(100), at(160))},
		{"a/y", job(4, arc, "arc-build-x7k2p-runner-9fq2z", 0, at(300), at(330))},
		{"a/y", job(5, arc, "arc-build-x7k2p-runner-aaaaa", 0, at(0), at(30))},
		{"a/y", job(6, hosted, "", 500, at(10), at(20))},
		{"a/y", model.Job{ID: 7, Labels: hosted, Status: model.StatusCompleted, Conclusion: model.ConclusionSkipped, CreatedAt: *at(0)}},
		{"a/y", model.Job{ID: 8, Labels: hosted, Status: model.StatusCompleted, Conclusion: model.ConclusionCancelled, CreatedAt: *at(0)}},
		{"a/y", model.Job{ID: 9, Labels: hosted, Status: model.StatusQueued, CreatedAt: *at(0)}},
	}
	rep := Build(entries, t0, *at(480), *at(480), Inventory{})
	if rep.Skipped != (model.QueueSkips{Unstarted: 1, Invalid: 1}) {
		t.Errorf("skipped = %+v", rep.Skipped)
	}
	wantLabels := []model.QueueGroup{
		{Label: "arc:arc-build", Kind: KindARC, Jobs: 2, WaitP50S: 0, WaitP95S: 300, WaitMaxS: 300, ExecP50S: 30, ExecP95S: 30},
		{Label: "linux", Kind: KindHosted, Jobs: 3, WaitP50S: 20, WaitP95S: 100, WaitMaxS: 100, ExecP50S: 60, ExecP95S: 60},
	}
	if len(rep.Labels) != len(wantLabels) {
		t.Fatalf("labels = %+v", rep.Labels)
	}
	for i, w := range wantLabels {
		if rep.Labels[i] != w {
			t.Errorf("label %d = %+v want %+v", i, rep.Labels[i], w)
		}
	}
	wantRepos := []model.QueueRepo{
		{Repo: "a/y", Jobs: 3, WaitP50S: 100, WaitP95S: 300, WaitMaxS: 300},
		{Repo: "a/x", Jobs: 2, WaitP50S: 10, WaitP95S: 20, WaitMaxS: 20},
	}
	for i, w := range wantRepos {
		if rep.Repos[i] != w {
			t.Errorf("repo %d = %+v want %+v", i, rep.Repos[i], w)
		}
	}
}

func TestSaturationPeaks(t *testing.T) {
	t.Parallel()
	hosted := []string{"ubuntu-latest"}
	entries := []Entry{
		{"a/x", job(1, hosted, "", 0, at(60), at(300))},
		{"a/x", job(2, hosted, "", 0, at(120), at(240))},
		{"a/x", job(3, hosted, "", 0, at(120), at(180))},
		{"a/x", model.Job{ID: 4, Labels: hosted, Status: model.StatusQueued, CreatedAt: *at(200)}},
	}
	rep := Build(entries, t0, *at(480), *at(480), Inventory{})
	if len(rep.Saturation.Series) != 1 {
		t.Fatalf("series = %+v", rep.Saturation.Series)
	}
	s := rep.Saturation.Series[0]
	if rep.Saturation.BucketS != 10 || len(s.Running) != Buckets {
		t.Fatalf("bucket %v len %d", rep.Saturation.BucketS, len(s.Running))
	}
	if s.PeakRunning != 3 || s.PeakWaiting != 3 {
		t.Errorf("peaks running %d waiting %d", s.PeakRunning, s.PeakWaiting)
	}
	if s.Running[0] != 0 || s.Running[6] != 1 || s.Running[12] != 3 || s.Running[20] != 2 || s.Running[28] != 1 || s.Running[40] != 0 {
		t.Errorf("running = %v", s.Running)
	}
	if rep.Saturation.RunnersOnline != nil {
		t.Errorf("runners online must be omitted")
	}
}

func TestBuildWithoutJobsIsEmptyNotNil(t *testing.T) {
	t.Parallel()
	rep := Build(nil, time.Time{}, time.Time{}, time.Time{}, Inventory{})
	if rep.Labels == nil || rep.Repos == nil || rep.Saturation.Series == nil || len(rep.Saturation.Series) != 0 {
		t.Errorf("report = %+v", rep)
	}
}

func TestSaturationCountsOnlineAndBusyRunnersPerSelfHostedLabel(t *testing.T) {
	t.Parallel()
	arc := []string{"self-hosted", "arc-build"}
	entries := []Entry{
		{"a/x", job(1, arc, "arc-build-x7k2p-runner-9fq2z", 0, at(10), at(70))},
		{"a/x", job(2, []string{"ubuntu-latest"}, "", 0, at(10), at(70))},
	}
	inv := Inventory{Read: true, Runners: []model.RunnerInfo{
		{ID: 1, Name: "arc-build-x7k2p-runner-9fq2z", Online: true, Busy: true, Labels: arc},
		{ID: 2, Name: "arc-build-x7k2p-runner-bbbbb", Online: true, Labels: arc},
		{ID: 3, Name: "arc-build-x7k2p-runner-ccccc", Online: false, Labels: arc},
		{ID: 4, Name: "box", Online: true, Labels: []string{"self-hosted", "linux"}},
	}}
	rep := Build(entries, t0, *at(120), *at(120), inv)
	if rep.Saturation.RunnersOnline == nil || *rep.Saturation.RunnersOnline != 3 {
		t.Fatalf("total online = %v", rep.Saturation.RunnersOnline)
	}
	for _, s := range rep.Saturation.Series {
		switch s.Label {
		case "arc:arc-build":
			if s.RunnersOnline == nil || *s.RunnersOnline != 2 || *s.RunnersBusy != 1 {
				t.Errorf("arc = %v/%v", s.RunnersOnline, s.RunnersBusy)
			}
		case "linux":
			if s.RunnersOnline != nil {
				t.Errorf("hosted label must carry no headcount")
			}
		}
	}
}

func TestSaturationOmitsRunnersWhenTheInventoryWasNotRead(t *testing.T) {
	t.Parallel()
	rep := Build([]Entry{{"a/x", job(1, []string{"self-hosted", "gpu"}, "", 0, at(1), at(2))}}, t0, *at(10), *at(10), Inventory{})
	if rep.Saturation.RunnersOnline != nil || rep.Saturation.Series[0].RunnersOnline != nil {
		t.Errorf("headcount must stay null: %+v", rep.Saturation)
	}
}
