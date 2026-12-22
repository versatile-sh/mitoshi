package intake

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/live"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/reach"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/sources"
)

const (
	// MaxIngestBody caps one ingest request body in bytes.
	MaxIngestBody = 1 << 20
	// MaxIngestSamples caps the samples accepted in one ingest request.
	MaxIngestSamples = 5000
)

type ingestLine struct {
	model.Sample
	Repo       string `json:"repo"`
	RunID      int64  `json:"run_id"`
	RunAttempt int    `json:"run_attempt"`
}

func (s *Handlers) ingestRef(w http.ResponseWriter, r *http.Request) (model.RunRef, bool) {
	ref, ok := s.claimedRef(w, r)
	if ok {
		reach.AddRepo(r.Context(), ref.Repo)
	}
	return ref, ok
}

func (s *Handlers) claimedRef(w http.ResponseWriter, r *http.Request) (model.RunRef, bool) {
	tok := httpx.Bearer(r)
	q := r.URL.Query()
	if s.opt.OIDC != nil && !strings.HasPrefix(tok, model.TokenPrefix) {
		c, err := s.opt.OIDC.VerifyRun(r.Context(), tok)
		if err != nil {
			s.G.Denied(r, "anonymous", "ingest.denied", "", "reason=invalid_oidc_token")
			httpx.WriteProblem(w, r, http.StatusUnauthorized, "invalid token")
			return model.RunRef{}, false
		}
		if !s.repos.Allows(c.Repository) {
			s.G.Denied(r, "anonymous", "ingest.denied", "", "reason=repository_not_allowed")
			httpx.WriteProblem(w, r, http.StatusForbidden, "repository not allowed")
			return model.RunRef{}, false
		}
		ref := model.RunRef{Provider: "github", Repo: c.Repository, ID: c.ID, Attempt: c.Attempt}
		if qr := q.Get("repo"); qr != "" && !strings.EqualFold(qr, ref.Repo) {
			httpx.WriteProblem(w, r, http.StatusForbidden, "run mismatch")
			return model.RunRef{}, false
		}
		return ref, true
	}
	tokenID, ok := s.G.IngestAuthorize(r)
	if !ok {
		s.G.Denied(r, "anonymous", "ingest.denied", "", "reason=invalid_token")
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "invalid token")
		return model.RunRef{}, false
	}
	repo := q.Get("repo")
	id, err1 := strconv.ParseInt(q.Get("run_id"), 10, 64)
	attempt, err2 := strconv.Atoi(q.Get("run_attempt"))
	if !httpx.ValidRepo(repo) || err1 != nil || id <= 0 || err2 != nil || attempt <= 0 {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "repo, run_id and run_attempt are required")
		return model.RunRef{}, false
	}
	if !s.repos.Allows(repo) || !s.G.IngestRepoAllowed(r, tokenID, repo) {
		httpx.WriteProblem(w, r, http.StatusForbidden, "repository not allowed")
		return model.RunRef{}, false
	}
	return model.RunRef{Provider: sources.ProviderOf(repo, s.opt.LocalRuns), Repo: repo, ID: id, Attempt: attempt}, true
}

func (s *Handlers) ingestRejected(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, live.ErrNotFollowed):
		httpx.WriteProblem(w, r, http.StatusNotFound, "repository not followed")
	case errors.Is(err, live.ErrUnknownRun):
		w.Header().Set("Retry-After", "5")
		httpx.WriteProblem(w, r, http.StatusConflict, "run not known yet")
	case errors.Is(err, live.ErrUnknownJob):
		httpx.WriteProblem(w, r, http.StatusUnprocessableEntity, "job is not part of the run")
	case errors.Is(err, live.ErrOversize), errors.Is(err, live.ErrTooManyJobs):
		httpx.WriteProblem(w, r, http.StatusRequestEntityTooLarge, "too many samples")
	default:
		s.log.Warn("ingest rejected", "repo", r.URL.Query().Get("repo"), "err", err.Error())
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "ingest failed")
	}
}

// Ingest accepts a sampler batch for one run: OIDC or ingest-token authenticated, rate limited, one JSON sample per line.
func (s *Handlers) Ingest(w http.ResponseWriter, r *http.Request) {
	if !s.limiter.Allow(httpx.ClientIP(r, s.opt.TrustedProxies)) {
		w.Header().Set("Retry-After", "1")
		httpx.WriteProblem(w, r, http.StatusTooManyRequests, "rate limited")
		return
	}
	ref, ok := s.ingestRef(w, r)
	if !ok {
		return
	}
	sc := bufio.NewScanner(http.MaxBytesReader(w, r.Body, MaxIngestBody))
	sc.Buffer(make([]byte, 0, 64<<10), MaxIngestBody)
	var samples []model.Sample
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		if len(samples) == MaxIngestSamples {
			httpx.WriteProblem(w, r, http.StatusRequestEntityTooLarge, "too many samples")
			return
		}
		var l ingestLine
		if err := json.Unmarshal(line, &l); err != nil {
			httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid sample")
			return
		}
		if (l.Repo != "" && !strings.EqualFold(l.Repo, ref.Repo)) ||
			(l.RunID != 0 && l.RunID != ref.ID) ||
			(l.RunAttempt != 0 && l.RunAttempt != ref.Attempt) {
			httpx.WriteProblem(w, r, http.StatusForbidden, "run mismatch")
			return
		}
		samples = append(samples, l.Sample)
	}
	if err := sc.Err(); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) || errors.Is(err, bufio.ErrTooLong) {
			httpx.WriteProblem(w, r, http.StatusRequestEntityTooLarge, "body too large")
			return
		}
		httpx.WriteProblem(w, r, http.StatusBadRequest, "unreadable body")
		return
	}
	if len(samples) == 0 {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "no samples")
		return
	}
	local := ref.Provider == "local"
	if !local {
		if err := s.deps.Hub.Ingest(ref, samples); err != nil {
			s.ingestRejected(w, r, err)
			return
		}
	}
	st := s.deps.Store
	if local && s.deps.LocalStore != nil {
		st = s.deps.LocalStore
	}
	if st != nil {
		if err := st.PutSamples(r.Context(), ref, samples); err != nil {
			s.log.Warn("store samples failed", "repo", ref.Repo, "run", ref.ID, "err", err.Error())
		}
	}
	if local {
		if s.deps.Follow != nil {
			s.deps.Follow(ref.Repo)
		}
		_ = s.deps.Hub.Ingest(ref, samples)
	}
	s.metrics.Samples.Add(uint64(len(samples)))
	httpx.WriteJSON(w, http.StatusAccepted, map[string]int{"accepted": len(samples)})
}
