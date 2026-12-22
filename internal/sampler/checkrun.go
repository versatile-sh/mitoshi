package sampler

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
)

// CheckRunPrefix starts the name of every check run the sampler creates; the reader filters on it.
const CheckRunPrefix = "mitoshi sampler · "

const checkRunEvery = 30 * time.Second

// Sender is the write side of the GitHub client the check-run relay needs.
type Sender interface {
	Send(ctx context.Context, method, path string, body, v any) error
}

type checkRunOutput struct {
	Title   string `json:"title"`
	Summary string `json:"summary"`
	Text    string `json:"text,omitempty"`
}

type checkRunBody struct {
	Name        string          `json:"name,omitempty"`
	HeadSHA     string          `json:"head_sha,omitempty"`
	ExternalID  string          `json:"external_id,omitempty"`
	Status      string          `json:"status"`
	StartedAt   string          `json:"started_at,omitempty"`
	CompletedAt string          `json:"completed_at,omitempty"`
	Conclusion  string          `json:"conclusion,omitempty"`
	Output      *checkRunOutput `json:"output,omitempty"`
}

type checkRun struct {
	api         Sender
	repo        string
	id          int64
	every       time.Duration
	now         func() time.Time
	warn        io.Writer
	mu          sync.Mutex
	series      *Series
	suite       *model.SuiteState
	last        time.Time
	off         bool
	patchWarned bool
	kick        chan struct{}
	stop        chan struct{}
	done        chan struct{}
}

// CheckRunParams identifies the check run to create.
type CheckRunParams struct {
	Repo, SHA, Job, ExternalID string
}

// NewCheckRunRelay creates the check run and returns a Relay that patches it at most every 30 s; it falls back to no relay when GitHub refuses.
func NewCheckRunRelay(ctx context.Context, api Sender, p CheckRunParams, now func() time.Time, warn io.Writer) Relay {
	r := newCheckRun(ctx, api, p, now, warn)
	if r == nil {
		return noneRelay{}
	}
	go r.worker()
	return r
}

func newCheckRun(ctx context.Context, api Sender, p CheckRunParams, now func() time.Time, warn io.Writer) *checkRun {
	r := &checkRun{api: api, repo: p.Repo, every: checkRunEvery, now: now, warn: warn, series: NewSeries(0), kick: make(chan struct{}, 1), stop: make(chan struct{}), done: make(chan struct{})}
	var created struct {
		ID int64 `json:"id"`
	}
	t := now().UTC()
	body := checkRunBody{
		Name: CheckRunPrefix + p.Job, HeadSHA: p.SHA, ExternalID: p.ExternalID, Status: "in_progress",
		StartedAt: t.Format(time.RFC3339),
		Output:    &checkRunOutput{Title: "Runner footprint", Summary: "Sampling started."},
	}
	if err := api.Send(ctx, "POST", "/repos/"+p.Repo+"/check-runs", body, &created); err != nil || created.ID == 0 {
		r.explain(err)
		return nil
	}
	r.id, r.last = created.ID, t
	return r
}

func forbidden(err error) bool {
	var api *github.APIError
	return errors.As(err, &api) && api.Status == http.StatusForbidden
}

func (r *checkRun) explain(err error) {
	if forbidden(err) {
		warnf(r.warn, "the check-run relay needs the checks: write permission; falling back to the artifact only")
		return
	}
	warnf(r.warn, "check-run relay unavailable; falling back to the artifact only")
}

func (r *checkRun) worker() {
	defer close(r.done)
	for {
		select {
		case <-r.kick:
			r.flush(context.Background(), false)
		case <-r.stop:
			return
		}
	}
}

func (r *checkRun) Push(s model.Sample) {
	r.mu.Lock()
	if s.Progress != nil && s.Progress.Suite != nil {
		r.suite = s.Progress.Suite
		s = suited(s, nil)
	}
	r.series.Add(s)
	due := !r.off && r.now().Sub(r.last) >= r.every
	r.mu.Unlock()
	if due {
		select {
		case r.kick <- struct{}{}:
		default:
		}
	}
}

func (r *checkRun) Close(ctx context.Context) {
	close(r.stop)
	<-r.done
	r.flush(ctx, true)
}

func (r *checkRun) flush(ctx context.Context, final bool) {
	r.mu.Lock()
	if r.off {
		r.mu.Unlock()
		return
	}
	samples := r.series.Snapshot()
	if n := len(samples); n > 0 && r.suite != nil && samples[n-1].Progress != nil {
		samples[n-1] = suited(samples[n-1], r.suite)
	}
	r.last = r.now()
	r.mu.Unlock()
	text, err := EncodeText(samples, maxTextChars)
	if err != nil {
		warnf(r.warn, "could not encode samples: %v", err)
		return
	}
	body := checkRunBody{Status: "in_progress", Output: &checkRunOutput{Title: "Runner footprint", Summary: shortSummary(samples), Text: text}}
	if final {
		body.Status = "completed"
		body.Conclusion = "neutral"
		body.CompletedAt = r.now().UTC().Format(time.RFC3339)
	}
	if err := r.api.Send(ctx, "PATCH", fmt.Sprintf("/repos/%s/check-runs/%d", r.repo, r.id), body, nil); err != nil {
		r.mu.Lock()
		first := !r.off
		r.off = forbidden(err)
		r.mu.Unlock()
		if first && r.off {
			r.explain(err)
		} else if !r.off && !r.patchWarned {
			r.patchWarned = true
			warnf(r.warn, "check-run update failed: %v", err)
		}
	}
}

func suited(s model.Sample, suite *model.SuiteState) model.Sample {
	p := *s.Progress
	p.Suite = suite
	s.Progress = &p
	return s
}

func shortSummary(samples []model.Sample) string {
	f := Summarize(samples)
	if f.Samples == 0 {
		return "No samples yet."
	}
	return fmt.Sprintf("%d samples over %s. CPU avg %.0f%% peak %.0f%%. Memory peak %s of %s.",
		f.Samples, f.Duration.Round(time.Second), f.CPUAvg, f.CPUPeak, humanBytes(f.MemPeak), humanBytes(f.MemTotal))
}
