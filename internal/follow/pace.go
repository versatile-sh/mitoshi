package follow

import (
	"hash/fnv"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	usualGap   = 15 * time.Second
	nearGap    = 5 * time.Second
	scarceGap  = time.Minute
	longestGap = 10 * time.Minute
	nearAtMost = 5 * time.Minute
	lastJobFor = 2 * time.Minute
	stillShare = 40

	firstRetry   = 15 * time.Second
	longestRetry = 5 * time.Minute
	missingGap   = 10 * time.Minute
)

// Budget says how freely GitHub may be asked: Stretch makes every pause longer, Scarce allows one look a minute, and nothing is asked before Until.
type Budget struct {
	Stretch float64
	Scarce  bool
	Until   time.Time
}

func gapOf(st model.FollowState, b Budget, now time.Time) time.Duration {
	gap := goingGap(st, now)
	if st.Over() {
		gap = overGap(now.Sub(st.SeenEndAt))
	}
	if b.Stretch > 1 {
		gap = time.Duration(float64(gap) * b.Stretch)
	}
	if b.Scarce {
		gap = max(gap, scarceGap)
	}
	return gap
}

func goingGap(st model.FollowState, now time.Time) time.Duration {
	if nearEnd(st, now) {
		return nearGap
	}
	return min(max(usualGap, now.Sub(st.ChangedAt)/stillShare), longestGap)
}

func nearEnd(st model.FollowState, now time.Time) bool {
	if st.JobsTotal > 0 && st.JobsDone == st.JobsTotal && now.Sub(st.ChangedAt) < lastJobFor {
		return true
	}
	expected := time.Duration(st.ExpectedS) * time.Second
	left := expected - now.Sub(st.StartedAt)
	return expected > 0 && !st.StartedAt.IsZero() && left.Abs() <= min(expected/10, nearAtMost)
}

func overGap(since time.Duration) time.Duration {
	switch {
	case since < 10*time.Minute:
		return time.Minute
	case since < time.Hour:
		return 5 * time.Minute
	}
	return 30 * time.Minute
}

func pushedGap(st model.FollowState) time.Duration {
	if st.Over() {
		return usualGap
	}
	return nearGap
}

func retryGap(fails int) time.Duration {
	gap := firstRetry
	for i := 1; i < fails && gap < longestRetry; i++ {
		gap *= 2
	}
	return min(gap, longestRetry)
}

func printOf(run model.Run) uint64 {
	h := fnv.New64a()
	put := func(parts ...string) {
		for _, p := range parts {
			_, _ = h.Write([]byte(p))
			_, _ = h.Write([]byte{0})
		}
	}
	put(string(run.Status), string(run.Conclusion), run.Title)
	_, _ = h.Write([]byte{byte(run.Attempt)})
	for _, j := range run.Jobs {
		put(j.Name, string(j.Status), string(j.Conclusion))
		for _, s := range j.Steps {
			put(string(s.Status), string(s.Conclusion))
		}
	}
	return h.Sum64()
}
