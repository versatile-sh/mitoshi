package live

import (
	"slices"
	"sync"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type liveJob struct {
	state   model.JobTests
	lastRes int64
}

type liveRun struct {
	jobs    map[int64]*liveJob
	touched uint64
}

type testStore struct {
	mu   sync.Mutex
	runs map[sampleKey]*liveRun
	tick uint64
}

func newTestStore() *testStore { return &testStore{runs: make(map[sampleKey]*liveRun)} }

func (s *testStore) apply(ref model.RunRef, b model.TestBatch) error {
	k := sampleKey{ref.Repo, ref.ID}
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
			return ErrTooManyJobs
		}
		j = &liveJob{}
		lr.jobs[b.JobID] = j
	}
	s.tick++
	lr.touched = s.tick
	if j.state.Seq != 0 && b.Seq <= j.state.Seq && !b.T.After(j.state.T) {
		return nil
	}
	if b.Seq <= j.state.Seq {
		j.lastRes = 0
		j.state.Finished = nil
	}
	st := &j.state
	st.JobID, st.Seq, st.T, st.Runner = b.JobID, b.Seq, b.T, b.Runner
	st.Done, st.Total, st.Failed = b.Done, b.Total, b.Failed
	st.Running, st.RunningMore, st.Dropped = b.Running, b.RunningMore, b.Dropped
	for _, r := range b.Finished {
		if r.Seq > j.lastRes {
			j.lastRes = r.Seq
			st.Finished = append(st.Finished, r)
		}
	}
	trimFinished(st)
	return nil
}

func trimFinished(st *model.JobTests) {
	for len(st.Finished) > model.MaxLiveFinished {
		i := slices.IndexFunc(st.Finished, func(r model.TestResult) bool { return r.Outcome != model.OutcomeFail })
		if i < 0 {
			i = 0
		}
		st.Finished = slices.Delete(st.Finished, i, i+1)
	}
}

func (s *testStore) evictLocked(keep sampleKey) {
	for len(s.runs) > maxSampledRuns {
		var oldest sampleKey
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

func (s *testStore) get(ref model.RunRef) []model.JobTests {
	s.mu.Lock()
	defer s.mu.Unlock()
	lr := s.runs[sampleKey{ref.Repo, ref.ID}]
	if lr == nil {
		return nil
	}
	out := make([]model.JobTests, 0, len(lr.jobs))
	for _, j := range lr.jobs {
		st := j.state
		st.Running = slices.Clone(st.Running)
		st.Finished = slices.Clone(st.Finished)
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
	if err := p.tests.apply(ref, b); err != nil {
		return err
	}
	r.mu.Lock()
	run := ref
	p.publish(r, p.event(model.EventRunTests, 0, &run, b))
	r.mu.Unlock()
	return nil
}

// RunTests returns the live per-test state of every job of a run that pushed one.
func (p *Poller) RunTests(ref model.RunRef) []model.JobTests {
	if r := p.repo(ref.Repo); r != nil {
		ref.Repo = r.name
	}
	return p.tests.get(ref)
}
