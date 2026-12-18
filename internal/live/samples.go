package live

import (
	"context"
	"sort"
	"sync"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	maxSamplesPerJob = 20000
	maxSampledRuns   = 64
)

type sampleKey struct {
	repo string
	id   int64
}

type sampleStore struct {
	mu    sync.Mutex
	runs  map[sampleKey]map[int64][]model.Sample
	order []sampleKey
}

func newSampleStore() *sampleStore {
	return &sampleStore{runs: make(map[sampleKey]map[int64][]model.Sample)}
}

func (s *sampleStore) add(ref model.RunRef, in []model.Sample) {
	k := sampleKey{ref.Repo, ref.ID}
	s.mu.Lock()
	defer s.mu.Unlock()
	jobs, ok := s.runs[k]
	if !ok {
		if len(s.order) >= maxSampledRuns {
			delete(s.runs, s.order[0])
			s.order = s.order[1:]
		}
		jobs = make(map[int64][]model.Sample)
		s.runs[k] = jobs
		s.order = append(s.order, k)
	}
	for _, sm := range in {
		list := append(jobs[sm.JobID], sm)
		if over := len(list) - maxSamplesPerJob; over > 0 {
			list = append([]model.Sample(nil), list[over:]...)
		}
		jobs[sm.JobID] = list
	}
}

func (s *sampleStore) get(ref model.RunRef) map[int64][]model.Sample {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[int64][]model.Sample, len(s.runs[sampleKey{ref.Repo, ref.ID}]))
	for id, list := range s.runs[sampleKey{ref.Repo, ref.ID}] {
		out[id] = append([]model.Sample(nil), list...)
	}
	return out
}

type mergedSamples struct {
	pushed *sampleStore
	inner  model.SampleSource
}

func (m *mergedSamples) Samples(ctx context.Context, run model.Run) (map[int64][]model.Sample, error) {
	var out map[int64][]model.Sample
	var innerErr error
	pushed := m.pushed.get(run.RunRef)
	if m.inner != nil && !(run.Status == model.StatusInProgress && len(pushed) > 0) {
		out, innerErr = m.inner.Samples(ctx, run)
	}
	if out == nil {
		out = make(map[int64][]model.Sample)
	}
	for id, extra := range pushed {
		type seen struct {
			seq int64
			t   int64
		}
		have := make(map[seen]struct{}, len(out[id]))
		for _, sm := range out[id] {
			have[seen{sm.Seq, sm.T.UnixNano()}] = struct{}{}
		}
		merged := append([]model.Sample(nil), out[id]...)
		for _, sm := range extra {
			if _, dup := have[seen{sm.Seq, sm.T.UnixNano()}]; !dup {
				merged = append(merged, sm)
			}
		}
		sort.SliceStable(merged, func(i, j int) bool { return merged[i].T.Before(merged[j].T) })
		out[id] = merged
	}
	if len(out) == 0 && innerErr != nil {
		return nil, innerErr
	}
	return out, nil
}
