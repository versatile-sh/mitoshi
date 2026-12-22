package intake

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/e2ereport"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/redact"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/textx"
)

func cleanBatch(b model.TestBatch) (model.TestBatch, bool) {
	if b.JobID <= 0 || b.Seq <= 0 || len(b.Running) > model.MaxLiveRunning || len(b.Finished) > model.MaxBatchResults {
		return b, false
	}
	b.Runner = truncate(b.Runner, 32)
	if b.Suite != nil {
		suite := e2ereport.CleanSuite(*b.Suite)
		suite.Running, suite.Finished = nil, nil
		b.Suite = &suite
		if !model.CountsSpecs(b.Runner) {
			b.Runner = model.SuiteSpec
		}
	}
	for i := range b.Running {
		b.Running[i].Pkg = truncate(b.Running[i].Pkg, model.MaxTestNameLen)
		b.Running[i].Name = truncate(b.Running[i].Name, model.MaxTestNameLen)
	}
	kept := b.Finished[:0]
	for _, r := range b.Finished {
		if r.Seq <= 0 || r.Pkg == "" || (r.Outcome != model.OutcomePass && r.Outcome != model.OutcomeFail && r.Outcome != model.OutcomeSkip) {
			continue
		}
		r.Pkg, r.Name = truncate(r.Pkg, model.MaxTestNameLen), truncate(r.Name, model.MaxTestNameLen)
		if len(r.Output) > model.MaxResultOutput {
			r.Output = r.Output[len(r.Output)-model.MaxResultOutput:]
		}
		for i, l := range r.Output {
			r.Output[i] = redact.Redact(truncate(l, model.MaxOutputLine))
		}
		kept = append(kept, r)
	}
	b.Finished = kept
	return b, true
}

func truncate(s string, n int) string {
	return textx.Clip(strings.ReplaceAll(s, "\x00", ""), n)
}

// IngestTests accepts the per-test batch of one job of a run, authenticated like Ingest: the live state goes to the run's subscribers and the finished tests to the store.
// The results of a browser suite are not stored: its report has them.
func (s *Handlers) IngestTests(w http.ResponseWriter, r *http.Request) {
	if !s.limiter.Allow(httpx.ClientIP(r, s.opt.TrustedProxies)) {
		w.Header().Set("Retry-After", "1")
		httpx.WriteProblem(w, r, http.StatusTooManyRequests, "rate limited")
		return
	}
	hub, ok := s.deps.Hub.(core.TestHub)
	if !ok {
		httpx.WriteProblem(w, r, http.StatusNotImplemented, "per-test data is not supported")
		return
	}
	ref, ok := s.ingestRef(w, r)
	if !ok {
		return
	}
	var b model.TestBatch
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxIngestBody)).Decode(&b); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			httpx.WriteProblem(w, r, http.StatusRequestEntityTooLarge, "body too large")
			return
		}
		httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid batch")
		return
	}
	b, ok = cleanBatch(b)
	if !ok {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid batch")
		return
	}
	local := ref.Provider == "local"
	st := s.deps.Store
	if local && s.deps.LocalStore != nil {
		st = s.deps.LocalStore
	}
	if local {
		if s.deps.Follow != nil {
			s.deps.Follow(ref.Repo)
		}
		_ = hub.IngestTests(ref, b)
	} else if err := hub.IngestTests(ref, b); err != nil {
		s.ingestRejected(w, r, err)
		return
	}
	if rs, ok := st.(model.TestResultStore); ok && b.Suite == nil && len(b.Finished) > 0 {
		if err := rs.PutTestResults(r.Context(), ref, b.JobID, b.Finished); err != nil {
			s.log.Warn("store test results failed", "repo", ref.Repo, "run", ref.ID, "err", err.Error())
		}
	}
	httpx.WriteJSON(w, http.StatusAccepted, map[string]int{"accepted": len(b.Finished)})
}
