package api

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cachelog"
	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

const (
	cacheLogLife = 24 * time.Hour
	cacheLogJobs = 100
	jobLogsWhat  = "job logs"
	jobLogsNeeds = "read access to the actions of the repository"
)

// The states of JobCaches: Uses is only complete in state read.
const (
	CachesRead    = "read"
	CachesNone    = "none"
	CachesRunning = "running"
	CachesPending = "pending"
	CachesGone    = "gone"
	CachesTooLong = "too_long"
	CachesUnread  = "unread"
)

// JobCaches is what the steps of one job did with their caches, and whether its log could tell.
type JobCaches struct {
	JobID int64          `json:"job_id"`
	Name  string         `json:"name"`
	State string         `json:"state"`
	Uses  []cachelog.Use `json:"uses"`
}

// RunCaches is what every job of a run did with its caches. Pending counts the logs that are still being read.
type RunCaches struct {
	Jobs    []JobCaches `json:"jobs"`
	Pending int         `json:"pending"`
	Reason  string      `json:"reason"`
}

type jobLogKey struct {
	run model.RunRef
	job int64
}

func mayCache(j model.Job) bool {
	return slices.ContainsFunc(j.Steps, func(st model.Step) bool {
		switch detect.StepKind(st.Name) {
		case detect.KindCache, detect.KindSetup, detect.KindInstall:
			return true
		case detect.KindCheckout:
			return false
		}
		return strings.HasPrefix(st.Name, "Post ")
	})
}

// RunCache serves what each job and step of a run did with a cache. It comes from the job logs, which are read once:
// all those of a finished run with one request to GitHub, those of a run that goes on with one for each finished job that may hold a cache.
func (s *Handlers) RunCache(w http.ResponseWriter, r *http.Request) {
	v, ok := s.viewOfJobs(w, r, httpx.ProblemFail, rbac.ActionReadRuns)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), logSearchBudget)
	defer cancel()
	out := RunCaches{Jobs: make([]JobCaches, len(v.Run.Jobs))}
	kept, learned := s.keptCaches(ctx, v.Run.RunRef), false
	want := model.LogsWanted{Run: v.Run}
	var keys []jobLogKey
	at, holders := map[jobLogKey]int{}, 0
	for i, j := range v.Run.Jobs {
		job := &out.Jobs[i]
		*job = JobCaches{JobID: j.ID, Name: j.Name, State: CachesNone, Uses: []cachelog.Use{}}
		done, holds := j.Status == model.StatusCompleted, mayCache(j)
		if done && holds {
			holders++
		}
		known, read := kept[j.ID]
		switch {
		case !done:
			job.State = CachesRunning
		case !holds:
		case holders > cacheLogJobs:
			job.State = CachesUnread
		case read:
			job.State, job.Uses = known.State, known.Uses
		default:
			key := jobLogKey{run: v.Run.RunRef, job: j.ID}
			keys, at[key], want.Jobs = append(keys, key), i, append(want.Jobs, j.ID)
		}
	}
	got := s.tuning.logs.gather(model.WithLogsWanted(ctx, want), keys, time.Time{})
	for key, i := range at {
		job := &out.Jobs[i]
		switch e, ok := got[key]; {
		case !ok:
			job.State = CachesPending
			out.Pending++
		case e.err != nil:
			job.State, out.Reason = CachesUnread, unreadReason(e.err, jobLogsWhat, jobLogsNeeds)
		default:
			job.State, job.Uses = e.val.State, e.val.Uses
			if e.val.lasts() {
				kept[key.job], learned = e.val, true
			}
		}
	}
	if learned {
		s.keepCaches(ctx, v.Run.RunRef, kept)
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (s *Handlers) fetchJobCaches(ctx context.Context, key jobLogKey, since time.Time, _ *readOf[jobLogRead]) (jobLogRead, time.Time, error) {
	ctx = github.WithHeld(trail.Without(ctx))
	v, err := s.deps.Hub.View(ctx, key.run.Repo, key.run.ID, key.run.Attempt)
	if err != nil {
		return jobLogRead{}, since, err
	}
	job, ok := findJob(v.Run, key.job)
	if !ok {
		return jobLogRead{}, since, model.ErrLogGone
	}
	log, stored := s.storedJobLog(ctx, v.Run, job)
	if !stored {
		src, ok := s.diagSource(key.run.Repo)
		if !ok {
			return jobLogRead{}, since, errors.ErrUnsupported
		}
		log, err = src.JobLog(ctx, key.run.Repo, job.ID, true)
		if errors.Is(err, model.ErrLogGone) {
			return jobLogRead{State: CachesGone, Uses: []cachelog.Use{}}, since, nil
		}
		if err != nil {
			return jobLogRead{}, since, err
		}
		s.storeLater(ctx, v.Run, job, log)
	}
	if log.Truncated || log.SkippedLines > 0 {
		return jobLogRead{State: CachesTooLong, Uses: []cachelog.Use{}}, since, nil
	}
	return jobLogRead{State: CachesRead, Uses: cachelog.Read(log, job.Steps)}, since, nil
}
