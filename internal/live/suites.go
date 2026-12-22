package live

import (
	"time"

	"github.com/versatile-sh/mitoshi/internal/e2ereport"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	tasksPerSample = 1 << 16
	readDelay      = 2 * time.Minute
)

func (p *Poller) readSuites(run model.Run, samples map[int64][]model.Sample) {
	r := p.repo(run.Repo)
	if r == nil || run.Status == model.StatusCompleted {
		return
	}
	ref := run.RunRef
	ref.Repo = r.name
	for _, j := range run.Jobs {
		b := suiteBatch(j.ID, samples[j.ID])
		if b == nil {
			continue
		}
		heard := p.now()
		if ago := heard.Sub(b.T); ago > 0 && ago < readDelay {
			heard = b.T
		}
		if kept, err := p.tests.apply(ref, *b, heard); err != nil || !kept {
			continue
		}
		if over := len(b.Finished) - model.MaxBatchResults; over > 0 {
			b.Finished = b.Finished[over:]
		}
		p.publishTests(r, ref, *b)
	}
}

func suiteBatch(job int64, samples []model.Sample) *model.TestBatch {
	for i := len(samples) - 1; i >= 0; i-- {
		s := samples[i]
		if s.Progress == nil || s.Progress.Suite == nil {
			continue
		}
		suite := e2ereport.CleanSuite(*s.Progress.Suite)
		b := &model.TestBatch{
			JobID: job, Seq: s.Seq + 1, T: s.T, Runner: model.SuiteSpec, Done: s.Progress.Done, Total: s.Progress.Total, Failed: s.Progress.Failed,
			Running: suite.Running, Finished: endedSpecs(samples[:i+1]), Suite: &suite,
		}
		if model.CountsSpecs(s.Progress.Runner) {
			b.Runner = s.Progress.Runner
		}
		if b.Running == nil {
			b.Running = []model.LiveTest{}
		}
		suite.Running = nil
		return b
	}
	return nil
}

func endedSpecs(samples []model.Sample) []model.TestResult {
	var out []model.TestResult
	for _, s := range samples {
		if s.Progress == nil {
			continue
		}
		for n, t := range s.Progress.Tasks {
			name := e2ereport.SpecPath(t.Name)
			if t.Kind != model.TaskTest || name == "" || n >= tasksPerSample || (t.Status != model.OutcomePass && t.Status != model.OutcomeFail) {
				continue
			}
			out = append(out, model.TestResult{Seq: s.Seq*tasksPerSample + int64(n) + 1, Pkg: name, Outcome: t.Status, DurationS: max(t.DurationS, 0), At: s.T})
		}
	}
	return out
}
