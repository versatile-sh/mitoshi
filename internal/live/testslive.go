package live

import (
	"slices"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type liveJob struct {
	state   model.JobTests
	lastRes int64
	heard   time.Time
}

type liveRun struct {
	jobs    map[int64]*liveJob
	touched uint64
}

type attemptKey struct {
	repo    string
	id      int64
	attempt int
}

type testStore struct {
	mu   sync.Mutex
	runs map[attemptKey]*liveRun
	tick uint64
}

func newTestStore() *testStore { return &testStore{runs: make(map[attemptKey]*liveRun)} }

func (s *testStore) apply(ref model.RunRef, b model.TestBatch, heard time.Time) (bool, error) {
	k := attemptKey{ref.Repo, ref.ID, ref.Attempt}
	s.mu.Lock()
	defer s.mu.Unlock()
	lr := s.runs[k]
	if lr == nil {
		lr = &liveRun{jobs: make(map[int64]*liveJob)}
		s.runs[k] = lr
		s.evictLocked(k)
	}
	j := lr.jobs[b.JobID]
	if j == nil {
		if len(lr.jobs) >= maxJobsPerRun {
			return false, ErrTooManyJobs
		}
		j = &liveJob{}
		lr.jobs[b.JobID] = j
	}
	s.tick++
	lr.touched = s.tick
	if j.state.Seq != 0 && b.Seq <= j.state.Seq && !b.T.After(j.state.T) {
		return false, nil
	}
	j.heard = heard
	if b.Seq <= j.state.Seq {
		j.lastRes = 0
		j.state.Finished = nil
	}
	st := &j.state
	st.JobID, st.Seq, st.T, st.Runner = b.JobID, b.Seq, b.T, b.Runner
	st.Done, st.Total, st.Failed = b.Done, b.Total, b.Failed
	st.Running, st.RunningMore, st.Dropped, st.Suite = b.Running, b.RunningMore, b.Dropped, b.Suite
	for _, r := range b.Finished {
		if r.Seq > j.lastRes {
			j.lastRes = r.Seq
			st.Finished = append(st.Finished, r)
		}
	}
	st.Finished, _ = model.TrimResults(st.Finished, model.MaxLiveFinished, st.Suite != nil)
	return true, nil
}

func (s *testStore) evictLocked(keep attemptKey) {
	for len(s.runs) > maxSampledRuns {
		var oldest attemptKey
		var at uint64
		found := false
		for k, lr := range s.runs {
			if k != keep && (!found || lr.touched < at) {
				oldest, at, found = k, lr.touched, true
			}
		}
		if !found {
			return
		}
		delete(s.runs, oldest)
	}
}

func (s *testStore) runLocked(ref model.RunRef) *liveRun {
	k := attemptKey{ref.Repo, ref.ID, ref.Attempt}
	if ref.Attempt == 0 {
		for have := range s.runs {
			if have.repo == k.repo && have.id == k.id && have.attempt > k.attempt {
				k = have
			}
		}
	}
	return s.runs[k]
}

func (s *testStore) get(ref model.RunRef, now time.Time) []model.JobTests {
	s.mu.Lock()
	defer s.mu.Unlock()
	lr := s.runLocked(ref)
	if lr == nil {
		return nil
	}
	out := make([]model.JobTests, 0, len(lr.jobs))
	for _, j := range lr.jobs {
		st := j.state
		st.Running = slices.Clone(st.Running)
		st.Finished = slices.Clone(st.Finished)
		st.SilentS = max(now.Sub(j.heard).Seconds(), 0)
		out = append(out, st)
	}
	slices.SortFunc(out, func(a, b model.JobTests) int { return int(a.JobID - b.JobID) })
	return out
}

// IngestTests applies a pushed per-test batch to a followed run and publishes it to the run's subscribers.
// It rejects an unfollowed repository, an unknown run or job and an oversize batch before keeping anything.
func (p *Poller) IngestTests(ref model.RunRef, b model.TestBatch) error {
	if len(b.Finished) > model.MaxBatchResults || len(b.Running) > model.MaxLiveRunning {
		return ErrOversize
	}
	r := p.repo(ref.Repo)
	if r == nil {
		return ErrNotFollowed
	}
	ref.Repo = r.name
	r.mu.Lock()
	err := r.admitLocked(ref.ID, []model.Sample{{JobID: b.JobID}})
	r.mu.Unlock()
	if err != nil {
		return err
	}
	kept, err := p.tests.apply(ref, b, p.now())
	if err != nil {
		return err
	}
	if kept {
		p.publishTests(r, ref, b)
	}
	return nil
}

func (p *Poller) publishTests(r *repoState, ref model.RunRef, b model.TestBatch) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p.publish(r, p.event(model.EventRunTests, 0, &ref, b))
}

// RunTests returns the live per-test state of every job of one attempt of a run, or of its newest attempt when ref names none.
func (p *Poller) RunTests(ref model.RunRef) []model.JobTests {
	if r := p.repo(ref.Repo); r != nil {
		ref.Repo = r.name
	}
	return p.tests.get(ref, p.now())
}
