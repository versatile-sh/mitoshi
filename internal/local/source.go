package local

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/store"
)

const (
	maxHistory = 20
	listCap    = 100
)

// ErrNotFound is returned when a local run does not exist.
var ErrNotFound = errors.New("local: run not found")

type opener func() (model.Store, func(), error)

type source struct{ open opener }

// NewSource returns the model.Source of local runs read from st.
func NewSource(st model.Store) model.Source {
	return &source{open: func() (model.Store, func(), error) { return st, func() {}, nil }}
}

// NewSourceFromDSN returns a model.Source that reopens the store on every call, so runs written by another process are seen.
func NewSourceFromDSN(dsn string) model.Source { return &source{open: dsnOpener(dsn)} }

func dsnOpener(dsn string) opener {
	return func() (model.Store, func(), error) {
		st, err := store.Open(dsn)
		if err != nil {
			return nil, nil, err
		}
		return st, func() { _ = st.Close() }, nil
	}
}

func (s *source) Provider() string { return Provider }

func (s *source) ListRuns(ctx context.Context, repo string, opt model.ListOptions) ([]model.Run, error) {
	st, done, err := s.open()
	if err != nil {
		return nil, err
	}
	defer done()
	return localRuns(ctx, st, NormalizeRepo(repo), opt)
}

// CountRuns counts the local runs of repo created at or after since from the store, however many there are.
func (s *source) CountRuns(ctx context.Context, repo string, since time.Time) (model.RunCount, error) {
	st, done, err := s.open()
	if err != nil {
		return model.RunCount{}, err
	}
	defer done()
	c, ok := st.(model.RunCounter)
	if !ok {
		return model.RunCount{}, errors.ErrUnsupported
	}
	return c.CountRuns(ctx, NormalizeRepo(repo), since)
}

func localRuns(ctx context.Context, st model.Store, repo string, opt model.ListOptions) ([]model.Run, error) {
	all, err := st.ListRuns(ctx, repo, opt)
	if err != nil {
		return nil, err
	}
	out := all[:0:0]
	for _, r := range all {
		if r.Provider == Provider {
			out = append(out, r)
		}
	}
	return out, nil
}

func (s *source) GetRun(ctx context.Context, repo string, id int64, attempt int) (model.Run, error) {
	st, done, err := s.open()
	if err != nil {
		return model.Run{}, err
	}
	defer done()
	if attempt <= 0 {
		attempt = 1
	}
	r, ok, err := st.GetRun(ctx, model.RunRef{Provider: Provider, Repo: NormalizeRepo(repo), ID: id, Attempt: attempt})
	if err != nil {
		return model.Run{}, err
	}
	if !ok {
		return model.Run{}, fmt.Errorf("%w: %s %d", ErrNotFound, repo, id)
	}
	return r, nil
}

func (s *source) History(ctx context.Context, run model.Run, n int) ([]model.Run, error) {
	if n <= 0 {
		return nil, nil
	}
	n = min(n, maxHistory)
	st, done, err := s.open()
	if err != nil {
		return nil, err
	}
	defer done()
	all, err := localRuns(ctx, st, NormalizeRepo(run.Repo), model.ListOptions{Limit: listCap})
	if err != nil {
		return nil, err
	}
	var out []model.Run
	for _, r := range all {
		if len(out) == n {
			break
		}
		if r.ID == run.ID || !r.CreatedAt.Before(run.CreatedAt) || r.Conclusion != model.ConclusionSuccess || !hasJobs(r, run) {
			continue
		}
		out = append(out, r)
	}
	return out, nil
}

func hasJobs(candidate, run model.Run) bool {
	have := map[string]bool{}
	for _, j := range candidate.Jobs {
		have[j.Name] = true
	}
	for _, j := range run.Jobs {
		if !have[j.Name] {
			return false
		}
	}
	return len(run.Jobs) > 0
}

func (s *source) JobLog(ctx context.Context, repo string, jobID int64, completed bool) (model.JobLog, error) {
	st, done, err := s.open()
	if err != nil {
		return model.JobLog{}, err
	}
	defer done()
	ls, ok := st.(model.LogStore)
	if !ok {
		return model.JobLog{}, model.ErrLogGone
	}
	ref := model.RunRef{Provider: Provider, Repo: NormalizeRepo(repo), ID: jobID, Attempt: 1}
	text, found, err := ls.JobLog(ctx, ref, jobID)
	if err != nil {
		return model.JobLog{}, err
	}
	if !found {
		if completed {
			return model.JobLog{}, model.ErrLogGone
		}
		return model.JobLog{}, model.ErrLogNotReady
	}
	return model.JobLog{Text: text, Truncated: strings.Contains(headLine(text), truncatedMarker)}, nil
}

func headLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}

// Annotations returns nothing: local runs have no check annotations.
func (s *source) Annotations(context.Context, string, int64) ([]model.Annotation, error) {
	return nil, nil
}

// CheckSuites returns nothing: local runs have no check suites.
func (s *source) CheckSuites(context.Context, string, string) ([]model.CheckSuite, error) {
	return nil, nil
}

// Deliveries returns nothing: local runs have no delivery problems.
func (s *source) Deliveries(context.Context, time.Time, time.Time) ([]model.DeliveryIssue, error) {
	return nil, nil
}

type samples struct{ open opener }

// NewSampleSource returns the model.SampleSource of local runs read from st.
func NewSampleSource(st model.Store) model.SampleSource {
	return &samples{open: func() (model.Store, func(), error) { return st, func() {}, nil }}
}

// NewSampleSourceFromDSN reopens the store on every call, like NewSourceFromDSN.
func NewSampleSourceFromDSN(dsn string) model.SampleSource { return &samples{open: dsnOpener(dsn)} }

func (s *samples) Samples(ctx context.Context, run model.Run) (map[int64][]model.Sample, error) {
	if run.Provider != Provider {
		return nil, nil
	}
	st, done, err := s.open()
	if err != nil {
		return nil, err
	}
	defer done()
	return st.Samples(ctx, run.RunRef)
}
