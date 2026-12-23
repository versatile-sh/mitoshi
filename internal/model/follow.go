package model

import (
	"context"
	"math"
	"slices"
	"strings"
	"time"
)

// AnyAge, given as the age a Glimpse may have, means that GitHub is not asked: what is known already is the answer.
const AnyAge = time.Duration(math.MaxInt64)

// Glimpse is what one look at a followed run found: At is when the run was last read, RunAt when more than its jobs was, Pushed whether webhooks tell of changes.
// The next look gets it back, so that it asks only for what can have changed since. Run is empty when nothing is known.
type Glimpse struct {
	Run       Run
	At        time.Time
	RunAt     time.Time
	Pushed    bool
	ExpectedS int
}

// FollowState is what was last seen of a followed run, the same for everybody who follows it.
type FollowState struct {
	Attempt    int        `json:"attempt"`
	Number     int        `json:"number,omitempty"`
	Workflow   string     `json:"workflow,omitempty"`
	Title      string     `json:"title,omitempty"`
	Branch     string     `json:"branch,omitempty"`
	URL        string     `json:"url,omitempty"`
	Status     Status     `json:"status"`
	Conclusion Conclusion `json:"conclusion,omitempty"`
	StartedAt  time.Time  `json:"started_at,omitzero"`
	EndedAt    time.Time  `json:"ended_at,omitzero"`
	JobsDone   int        `json:"jobs_done,omitempty"`
	JobsTotal  int        `json:"jobs_total,omitempty"`
	JobsFailed int        `json:"jobs_failed,omitempty"`
	FirstFail  string     `json:"first_fail,omitempty"`
	ExpectedS  int        `json:"expected_s,omitempty"`
	ChangedAt  time.Time  `json:"changed_at,omitzero"`
	SeenEndAt  time.Time  `json:"seen_end_at,omitzero"`
	MissingAt  time.Time  `json:"missing_at,omitzero"`
	CheckedAt  time.Time  `json:"checked_at,omitzero"`
	NextAt     time.Time  `json:"next_at,omitzero"`
	Note       string     `json:"note,omitempty"`
}

// Over reports whether the run has ended.
func (s FollowState) Over() bool { return s.Status == StatusCompleted }

// Follow is one run a person follows. Person is an opaque key, and Tell names the sinks that still have to hear how this attempt ended.
type Follow struct {
	Person     string      `json:"person"`
	Repo       string      `json:"repo"`
	ID         int64       `json:"id"`
	Sinks      []string    `json:"sinks,omitempty"`
	Tell       []string    `json:"tell,omitempty"`
	FollowedAt time.Time   `json:"followed_at"`
	State      FollowState `json:"state"`
}

// Is reports whether the follow is of this run, in any spelling of its repository.
func (f Follow) Is(repo string, id int64) bool { return f.ID == id && strings.EqualFold(f.Repo, repo) }

// Choose changes the sinks that hear how the run ends. Once it is over nobody is added to those who still have to hear of it.
func (f *Follow) Choose(sinks []string) {
	f.Sinks = slices.Clone(sinks)
	if !f.State.Over() {
		f.Tell = slices.Clone(sinks)
		return
	}
	f.Tell = slices.DeleteFunc(slices.Clone(f.Tell), func(sink string) bool { return !slices.Contains(sinks, sink) })
}

// Pass takes sink out of those who still have to hear of the end, or puts it back when it was chosen.
func (f *Follow) Pass(sink string, back bool) {
	f.Tell = slices.DeleteFunc(slices.Clone(f.Tell), func(v string) bool { return v == sink })
	if back && slices.Contains(f.Sinks, sink) {
		f.Tell = append(f.Tell, sink)
	}
}

// FollowStore keeps what people follow. The state of a run is the same in the rows of everybody who follows it.
type FollowStore interface {
	// Follows lists what one person follows.
	Follows(ctx context.Context, person string) ([]Follow, error)
	// AllFollows lists what everybody follows.
	AllFollows(ctx context.Context) ([]Follow, error)
	// PutFollow adds a follow, or gives the one this person has of the run new sinks as Choose does, and returns what it keeps.
	PutFollow(ctx context.Context, f Follow) (Follow, error)
	// DropFollow removes the follow of one person, if there is one.
	DropFollow(ctx context.Context, person, repo string, id int64) error
	// SetFollowState saves what was seen of a run; again makes every chosen sink wait for the end anew.
	SetFollowState(ctx context.Context, repo string, id int64, st FollowState, again bool) error
	// TakeTell takes sink out of Tell in every row of this attempt, and is true for the one caller that found it there.
	TakeTell(ctx context.Context, repo string, id int64, attempt int, sink string) (bool, error)
	// GiveTell puts sink back for those who chose it, after a message that could not be sent.
	GiveTell(ctx context.Context, repo string, id int64, attempt int, sink string) error
}
