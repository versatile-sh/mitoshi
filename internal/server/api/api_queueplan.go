package api

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/queue"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

const maxOffsetMin = 14 * 60

// QueuePlan serves the wait by weekday and hour, and what more or fewer runners would have done to it. offset_min shifts the hours from UTC to those of the reader.
func (s *Handlers) QueuePlan(w http.ResponseWriter, r *http.Request) {
	offset := 0
	if v := r.URL.Query().Get("offset_min"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < -maxOffsetMin || n > maxOffsetMin {
			httpx.WriteProblem(w, r, http.StatusBadRequest, "offset_min must be the minutes from UTC, at most 14 hours")
			return
		}
		offset = n
	}
	ask, ok := s.tuningAsk(w, r, false)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), logSearchBudget)
	defer cancel()
	q := s.queueRuns(ctx, ask)
	inv, status := s.runnerInventory(ctx, q.refs)
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, model.QueuePlan{
		Heat: queue.Heat(q.jobsSince(time.Time{}), time.Duration(offset)*time.Minute), Capacity: queue.Capacity(q.jobsSince(q.whole), inv, q.cut),
		ReplayedSince: q.whole, Runners: status, Reads: q.reads, Coverage: q.coverage,
	})
}
