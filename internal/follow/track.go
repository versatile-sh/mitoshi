package follow

import (
	"cmp"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
)

type tracked struct {
	repo   string
	id     int64
	rows   map[string]model.Follow
	state  model.FollowState
	held   model.Glimpse
	print  uint64
	next   time.Time
	until  time.Time
	busy   bool
	unread bool
	fails  int
	saved  time.Time
	unsent string
	sendAt time.Time
}

func newTracked(row model.Follow, now time.Time) *tracked {
	t := &tracked{repo: row.Repo, id: row.ID, rows: map[string]model.Follow{}, state: row.State, next: now}
	st := row.State
	if !st.Over() || st.Workflow == "" {
		return t
	}
	t.held = model.Glimpse{At: st.CheckedAt, RunAt: st.CheckedAt, Run: model.Run{
		RunRef: model.RunRef{Provider: "github", Repo: row.Repo, ID: row.ID, Attempt: st.Attempt},
		Number: st.Number, Workflow: st.Workflow, Title: st.Title, Branch: st.Branch, URL: st.URL,
		Status: st.Status, Conclusion: st.Conclusion, CreatedAt: st.StartedAt, UpdatedAt: st.EndedAt,
	}}
	if len(row.Tell) == 0 {
		t.next = row.State.NextAt
	}
	return t
}

func outlived(st model.FollowState, now time.Time) bool {
	from := st.MissingAt
	if st.Over() {
		from = st.SeenEndAt
	}
	return !from.IsZero() && now.Sub(from) > Keep
}

func (t *tracked) lost(now time.Time) bool {
	last := t.state.CheckedAt
	for _, row := range t.rows {
		if row.FollowedAt.After(last) {
			last = row.FollowedAt
		}
	}
	return t.unread && now.Sub(last) > Keep
}

func sameLook(a, b model.FollowState) bool {
	a.ChangedAt, a.CheckedAt, a.NextAt = b.ChangedAt, b.CheckedAt, b.NextAt
	return a == b
}

func (t *tracked) older(got model.Glimpse) bool {
	run, seen := got.Run, t.state
	return run.ID == 0 || run.Attempt < seen.Attempt || got.At.Before(t.held.At) ||
		run.Attempt == seen.Attempt && seen.Over() && run.Status != model.StatusCompleted
}

func (t *tracked) take(got model.Glimpse, now time.Time) (again bool) {
	if got.At.After(t.held.At) {
		t.fails, t.state.MissingAt = 0, time.Time{}
	}
	if t.older(got) {
		return false
	}
	was := t.state
	st := stateOf(got.Run, cmp.Or(got.ExpectedS, was.ExpectedS))
	again = was.Attempt > 0 && st.Attempt > was.Attempt
	if !again && len(got.Run.Jobs) == 0 {
		st.JobsDone, st.JobsTotal, st.JobsFailed, st.FirstFail = was.JobsDone, was.JobsTotal, was.JobsFailed, was.FirstFail
	}
	st.CheckedAt, st.ChangedAt = got.At, was.ChangedAt
	if p := printOf(got.Run); p != t.print || st.ChangedAt.IsZero() {
		t.print, st.ChangedAt = p, now
	}
	if st.Over() {
		if st.SeenEndAt = was.SeenEndAt; again || st.SeenEndAt.IsZero() {
			st.SeenEndAt = now
		}
		got.Run.Jobs = nil
	}
	if again {
		t.unsent, t.sendAt = "", time.Time{}
		for person, row := range t.rows {
			row.Tell = slices.Clone(row.Sinks)
			t.rows[person] = row
		}
	}
	t.held, t.state = got, st
	return again
}

func (t *tracked) blocked(b Budget, now time.Time) bool {
	return b.Until.After(now) || t.until.After(now)
}

func (s *Service) planLocked(t *tracked, got model.Glimpse, err error, b Budget) {
	now, note := s.cfg.Now(), ""
	t.unread = errors.Is(err, ErrNotRead)
	if reset, limited := resetOf(err); limited {
		if t.until = reset; !reset.After(now) {
			t.until = now.Add(scarceGap)
		}
		err = nil
	}
	switch {
	case t.unread:
		t.fails++
		t.next, note = now.Add(retryGap(t.fails)), t.state.Note
	case t.blocked(b, now) && !got.Pushed:
		if t.next = t.until; b.Until.After(t.until) {
			t.next = b.Until
		}
		note = "GitHub requests are used up, next look at " + s.clock(t.next)
	case gone(err):
		t.next, note = now.Add(missingGap), "GitHub does not show this run any more"
		if t.state.MissingAt.IsZero() {
			t.state.MissingAt = now
		}
	case err != nil && !got.Pushed:
		t.fails++
		if t.next = now.Add(retryGap(t.fails)); t.fails > 1 {
			note = "GitHub does not answer, next look at " + s.clock(t.next)
		}
	case got.Pushed:
		if t.next = now.Add(pushedGap(t.state)); err != nil {
			t.fails++
			t.until = now.Add(retryGap(t.fails))
		}
	default:
		t.next = got.At.Add(gapOf(t.state, b, now))
	}
	if !t.sendAt.IsZero() && t.sendAt.Before(t.next) {
		t.next = t.sendAt
	}
	if soonest := now.Add(time.Second); t.next.Before(soonest) {
		t.next = soonest
	}
	t.state.Note, t.state.NextAt = cmp.Or(note, t.unsent), t.next
}

func (s *Service) clock(at time.Time) string {
	form := "15:04"
	if s.cfg.Zone == time.UTC {
		form += " UTC"
	}
	return at.In(s.cfg.Zone).Format(form)
}

func resetOf(err error) (time.Time, bool) {
	var limited interface{ RateLimitReset() time.Time }
	if !errors.As(err, &limited) {
		return time.Time{}, false
	}
	return limited.RateLimitReset(), true
}

func gone(err error) bool {
	var api *github.APIError
	return errors.As(err, &api) && (api.Status == http.StatusNotFound || api.Status == http.StatusGone)
}
