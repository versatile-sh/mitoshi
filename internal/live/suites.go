package live

import (
	"time"

	"github.com/versatile-sh/mitoshi/internal/e2ereport"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const readDelay = 2 * time.Minute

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
		if kept, err := p.tests.apply(ref, *b, heard); err == nil && kept {
			p.publishTests(r, ref, *b)
		}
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
			Running: suite.Running, Finished: suite.Finished, Suite: &suite,
		}
		if model.CountsSpecs(s.Progress.Runner) {
			b.Runner = s.Progress.Runner
		}
		if b.Running == nil {
			b.Running = []model.LiveTest{}
		}
		suite.Running, suite.Finished = nil, nil
		return b
	}
	return nil
}
