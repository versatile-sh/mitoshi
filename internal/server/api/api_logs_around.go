package api

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/logs"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

const logAroundSpan = 5

func placeOf(q url.Values) (logs.Place, bool) {
	if line := q.Get("line"); line != "" {
		n, err := strconv.Atoi(line)
		return logs.Place{N: n}, err == nil && n > 0
	}
	t, err := time.Parse(time.RFC3339Nano, q.Get("at"))
	return logs.Place{T: t}, err == nil
}

func (s *Handlers) logHere(ctx context.Context, ref model.RunRef, job int64) (model.JobLog, bool) {
	if jl, ok := s.storedJobLog(ctx, model.Run{RunRef: ref}, model.Job{ID: job, Status: model.StatusCompleted}); ok {
		return jl, true
	}
	src, ok := s.diagSource(ref.Repo)
	if !ok {
		return model.JobLog{}, false
	}
	jl, err := src.JobLog(model.WithCachedLogsOnly(ctx), ref.Repo, job, true)
	return jl, err == nil
}

// LogsAround serves the lines before and after one line of the log search; it reads only logs that are here and never fetches one.
func (s *Handlers) LogsAround(w http.ResponseWriter, r *http.Request) {
	repo, id, attempt, ok := RunParams(w, r, httpx.WriteProblem)
	if !ok || !s.authorizeWith(w, r, httpx.WriteProblem, repo, rbac.ActionReadRuns, rbac.ActionExport) {
		return
	}
	job, err := strconv.ParseInt(r.URL.Query().Get("job"), 10, 64)
	if err != nil || job <= 0 {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid job")
		return
	}
	at, ok := placeOf(r.URL.Query())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "line must be the number of a line, or at its time")
		return
	}
	ref := model.RunRef{Provider: "github", Repo: repo, ID: id, Attempt: max(attempt, 1)}
	if jl, ok := s.logHere(r.Context(), ref, job); ok {
		if out, found := logs.Around(jl, at, logAroundSpan); found {
			httpx.WriteJSON(w, http.StatusOK, out)
			return
		}
	}
	httpx.WriteProblem(w, r, http.StatusNotFound, "no log that is here has that line")
}
