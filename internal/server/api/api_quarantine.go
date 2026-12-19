package api

import (
	"context"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/versatile-sh/mitoshi/internal/diag"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

const maxQuarantineBody = 4 << 10

func (s *Handlers) quarantineStore() model.QuarantineStore {
	q, _ := s.deps.Store.(model.QuarantineStore)
	return q
}

func (s *Handlers) quarantineOf(ctx context.Context, repo string) []model.QuarantineEntry {
	q := s.quarantineStore()
	if q == nil {
		return nil
	}
	es, err := q.ListQuarantine(ctx, repo)
	if err != nil {
		s.log.Warn("quarantine unavailable", "repo", repo, "err", err.Error())
		return nil
	}
	return es
}

func (s *Handlers) markQuarantined(ctx context.Context, repo string, failures []model.Failure) []model.Failure {
	if len(failures) == 0 {
		return failures
	}
	return diag.MarkQuarantined(failures, s.quarantineOf(ctx, repo))
}

type quarantineRequest struct {
	Repo   string `json:"repo"`
	Suite  string `json:"suite"`
	Name   string `json:"name"`
	File   string `json:"file"`
	Reason string `json:"reason"`
}

func (s *Handlers) quarantineActor(r *http.Request) string {
	if s.opt.Auth == nil {
		return "local"
	}
	sess, ok := s.live(r)
	if !ok {
		return ""
	}
	return auth.ActorOf(s.G.UserOf(sess))
}

func (s *Handlers) quarantineGate(w http.ResponseWriter, r *http.Request, repo string) (string, bool) {
	if !httpx.ValidRepo(repo) {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "repo must be owner/name")
		return "", false
	}
	if s.opt.Auth != nil {
		if code, msg := s.G.Check(r, repo, rbac.ActionReadRuns, rbac.ActionAdminSettings); code != 0 {
			httpx.WriteProblem(w, r, code, msg)
			return "", false
		}
	} else if !s.repos.Allows(repo) {
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		return "", false
	}
	if s.quarantineStore() == nil {
		httpx.WriteProblem(w, r, http.StatusNotImplemented, "this store keeps no quarantine")
		return "", false
	}
	actor := s.quarantineActor(r)
	if actor == "" {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "login required")
		return "", false
	}
	return actor, true
}

func validQuarantineText(v string, max int) bool {
	return utf8.ValidString(v) && utf8.RuneCountInString(v) <= max && !strings.ContainsAny(v, "\x00\r\n")
}

// QuarantineList serves the quarantined tests of one repository, or of every readable repository of the org.
func (s *Handlers) QuarantineList(w http.ResponseWriter, r *http.Request) {
	if !s.requireLinked(w, r) {
		return
	}
	org, ok := orgParam(w, r)
	if !ok {
		return
	}
	repos, ok := s.readableRepos(w, r, org, rbac.ActionReadRuns)
	if !ok {
		return
	}
	out := []model.QuarantineEntry{}
	for _, repo := range repos {
		out = append(out, s.quarantineOf(r.Context(), repo)...)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string][]model.QuarantineEntry{"quarantined": out})
}

// QuarantinePut quarantines one test; it needs admin_settings on the repository and is audited before it is saved.
func (s *Handlers) QuarantinePut(w http.ResponseWriter, r *http.Request) {
	if !s.G.MutationAllowed(w, r) {
		return
	}
	var body quarantineRequest
	if !httpx.DecodeJSON(w, r, maxQuarantineBody, true, &body, "the body is not a valid quarantine request") {
		return
	}
	actor, ok := s.quarantineGate(w, r, body.Repo)
	if !ok {
		return
	}
	if body.Name == "" || !validQuarantineText(body.Name, 512) || !validQuarantineText(body.Suite, 512) || !validQuarantineText(body.File, 512) ||
		!validQuarantineText(body.Reason, model.MaxQuarantineReason) {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "name is required and the fields must be short single-line text")
		return
	}
	detail := "suite=" + body.Suite + " test=" + body.Name
	if !s.G.Required(w, r, r.Context(), actor, "flaky.quarantine", body.Repo, detail) {
		return
	}
	e := model.QuarantineEntry{Repo: body.Repo, Suite: body.Suite, Name: body.Name, File: body.File, Reason: body.Reason, Actor: actor, At: s.now().UTC()}
	added, err := s.quarantineStore().PutQuarantine(r.Context(), e)
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "the quarantine could not be saved")
		return
	}
	status := http.StatusOK
	if added {
		status = http.StatusCreated
	}
	httpx.WriteJSON(w, status, e)
}

// QuarantineDelete lifts the quarantine of one test; it needs admin_settings on the repository and is audited before it is saved.
func (s *Handlers) QuarantineDelete(w http.ResponseWriter, r *http.Request) {
	if !s.G.MutationAllowed(w, r) {
		return
	}
	var body quarantineRequest
	if !httpx.DecodeJSON(w, r, maxQuarantineBody, true, &body, "the body is not a valid quarantine request") {
		return
	}
	actor, ok := s.quarantineGate(w, r, body.Repo)
	if !ok {
		return
	}
	if body.Name == "" || !validQuarantineText(body.Name, 512) || !validQuarantineText(body.Suite, 512) {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "name is required and the fields must be short single-line text")
		return
	}
	detail := "suite=" + body.Suite + " test=" + body.Name
	if !s.G.Required(w, r, r.Context(), actor, "flaky.unquarantine", body.Repo, detail) {
		return
	}
	removed, err := s.quarantineStore().DeleteQuarantine(r.Context(), body.Repo, body.Suite, body.Name)
	switch {
	case err != nil:
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "the quarantine could not be lifted")
	case !removed:
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
