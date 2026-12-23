// Package follow keeps an eye on the runs people asked to hear about: it looks at each at a pace that costs little, keeps what it saw and says how it ended.
package follow

import (
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	// Limit is how many runs one person follows at once.
	Limit = 20
	// Keep is how long a run stays listed after its end was seen.
	Keep = 24 * time.Hour
	// Farewell is how long a message that is on its way may still take once Run has to end; after that it is left for the next Run.
	Farewell = 2 * time.Second

	maxText = 300
)

var (
	// ErrFull says that a person already follows Limit runs that still go on.
	ErrFull = errors.New("follow: as many runs are followed as can be")
	// ErrNoSink says that a sink is not set up any more, so that trying again is of no use.
	ErrNoSink = errors.New("follow: no such sink")
	// ErrNotRead says that this process does not read the repository of a run: what is kept of it is left to the one that does.
	ErrNotRead = errors.New("follow: the repository is not read here")
)

// Message says how one attempt of a followed run ended.
type Message struct {
	Repo  string
	ID    int64
	State model.FollowState
}

func stateOf(run model.Run, expected int) model.FollowState {
	jobs := run.Ran()
	st := model.FollowState{
		Attempt: run.Attempt, Number: run.Number, Workflow: plain(run.Workflow), Title: plain(run.Title), Branch: plain(run.Branch), URL: run.URL,
		Status: run.Status, Conclusion: run.Conclusion, StartedAt: run.CreatedAt, JobsTotal: len(jobs), ExpectedS: expected,
	}
	if run.StartedAt != nil {
		st.StartedAt = *run.StartedAt
	}
	if st.Over() {
		if st.EndedAt = run.UpdatedAt; run.CompletedAt != nil {
			st.EndedAt = *run.CompletedAt
		}
	}
	var first *model.Job
	for i := range jobs {
		job := &jobs[i]
		if job.Status == model.StatusCompleted {
			st.JobsDone++
		}
		if !broke(job.Conclusion) {
			continue
		}
		st.JobsFailed++
		if first == nil || endOf(*job).Before(endOf(*first)) {
			first = job
		}
	}
	if first != nil {
		st.FirstFail = nameOf(*first)
	}
	return st
}

func broke(c model.Conclusion) bool {
	return c == model.ConclusionFailure || c == model.ConclusionTimedOut
}

func endOf(job model.Job) time.Time {
	if job.CompletedAt != nil {
		return *job.CompletedAt
	}
	return job.CreatedAt
}

func nameOf(job model.Job) string {
	i := slices.IndexFunc(job.Steps, func(s model.Step) bool { return broke(s.Conclusion) })
	if i < 0 {
		return plain(job.Name)
	}
	return plain(job.Name) + ", step " + plain(job.Steps[i].Name)
}

func plain(s string) string {
	s = strings.Join(strings.FieldsFunc(s, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }), " ")
	if r := []rune(s); len(r) > maxText {
		return string(r[:maxText-1]) + "…"
	}
	return s
}
