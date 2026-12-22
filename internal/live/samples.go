package live

import (
	"context"
	"errors"
	"maps"
	"sort"
	"sync"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	maxSamplesPerJob = 20000
	maxSampledRuns   = 64
	maxJobsPerRun    = 256
	maxIngestBatch   = 5000
)

var (
	// ErrNotFollowed reports samples for a repository the poller does not follow.
	ErrNotFollowed = errors.New("live: repository is not followed")
	// ErrUnknownRun reports samples for a run the poller has not seen yet; the sender should retry.
	ErrUnknownRun = errors.New("live: run is not known yet")
	// ErrUnknownJob reports samples for a job that is not part of a known run.
	ErrUnknownJob = errors.New("live: job is not part of the run")
	// ErrOversize reports a sample batch above the per-request limit.
	ErrOversize = errors.New("live: too many samples in one batch")
	// ErrTooManyJobs reports samples that would give one run more jobs than the store keeps.
	ErrTooManyJobs = errors.New("live: too many jobs in one run")
)

type sampleKey struct {
	repo string
	id   int64
}

type ring struct {
	buf  []model.Sample
	next int
}

func (g *ring) push(s model.Sample) {
	if len(g.buf) < maxSamplesPerJob {
		g.buf = append(g.buf, s)
		return
	}
	g.buf[g.next] = s
	g.next = (g.next + 1) % maxSamplesPerJob
}

func (g *ring) list() []model.Sample {
	out := make([]model.Sample, 0, len(g.buf))
	out = append(out, g.buf[g.next:]...)
	return append(out, g.buf[:g.next]...)
}

type runSamples struct {
	jobs    map[int64]*ring
	touched uint64
}

type sampleStore struct {
	mu   sync.Mutex
	runs map[sampleKey]*runSamples
	tick uint64
}

func newSampleStore() *sampleStore {
	return &sampleStore{runs: make(map[sampleKey]*runSamples)}
}

func (s *sampleStore) add(ref model.RunRef, in []model.Sample) error {
	k := sampleKey{ref.Repo, ref.ID}
	s.mu.Lock()
	defer s.mu.Unlock()
	rs := s.runs[k]
	have := 0
	if rs != nil {
		have = len(rs.jobs)
	}
	fresh := make(map[int64]struct{})
	for _, sm := range in {
		if rs == nil || rs.jobs[sm.JobID] == nil {
			fresh[sm.JobID] = struct{}{}
		}
	}
	if have+len(fresh) > maxJobsPerRun {
		return ErrTooManyJobs
	}
	if rs == nil {
		rs = &runSamples{jobs: make(map[int64]*ring)}
		s.runs[k] = rs
		s.evictLocked(k)
	}
	s.tick++
	rs.touched = s.tick
	for _, sm := range in {
		g := rs.jobs[sm.JobID]
		if g == nil {
			g = &ring{}
			rs.jobs[sm.JobID] = g
		}
		g.push(sm)
	}
	return nil
}

func (s *sampleStore) evictLocked(keep sampleKey) {
	for len(s.runs) > maxSampledRuns {
		var oldest sampleKey
		var at uint64
		found := false
		for k, rs := range s.runs {
			if k != keep && (!found || rs.touched < at) {
				oldest, at, found = k, rs.touched, true
			}
		}
		if !found {
			return
		}
		delete(s.runs, oldest)
	}
}

func (s *sampleStore) get(ref model.RunRef) map[int64][]model.Sample {
	s.mu.Lock()
	defer s.mu.Unlock()
	rs := s.runs[sampleKey{ref.Repo, ref.ID}]
	if rs == nil {
		return map[int64][]model.Sample{}
	}
	out := make(map[int64][]model.Sample, len(rs.jobs))
	for id, g := range rs.jobs {
		out[id] = g.list()
	}
	return out
}

type mergedSamples struct {
	pushed *sampleStore
	inner  model.SampleSource
	read   func(run model.Run, samples map[int64][]model.Sample)
}

func (m *mergedSamples) Samples(ctx context.Context, run model.Run) (map[int64][]model.Sample, error) {
	var out map[int64][]model.Sample
	var innerErr error
	pushed := m.pushed.get(run.RunRef)
	if m.inner != nil && !(run.Status == model.StatusInProgress && len(pushed) > 0) {
		out, innerErr = m.inner.Samples(ctx, run)
		if m.read != nil {
			m.read(run, out)
		}
	}
	out = maps.Clone(out)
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
