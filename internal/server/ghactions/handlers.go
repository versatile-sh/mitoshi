// Package ghactions serves the portal actions that write to GitHub: rerun, cancel, dispatch, approve and merge.
package ghactions

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/memo"
	"github.com/versatile-sh/mitoshi/internal/server/obs"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

const (
	maxBody      = 16 << 10
	capsTTL      = 5 * time.Minute
	ratePerSec   = 10.0 / 60
	rateBurst    = 3
	actionApprov = "github.pr.approve"
)

// Config carries what the handlers read from the server.
type Config struct {
	G       *guard.Guard
	Enabled bool
	Approve bool
	Team    bool
	App     bool
	Client  func(ctx context.Context) (*github.Client, error)
	User    func(token string) *github.Client
	Login   string
	Hub     core.Hub
	Cache   *memo.Set
	Metrics *obs.Metrics
	Now     func() time.Time
}

// Handlers serve the GitHub write actions; every one is off unless Enabled.
type Handlers struct {
	g        *guard.Guard
	enabled  bool
	approve  bool
	team     bool
	app      bool
	client   func(ctx context.Context) (*github.Client, error)
	user     func(token string) *github.Client
	login    string
	hub      core.Hub
	cache    *memo.Set
	metrics  *obs.Metrics
	limiter  *httpx.Limiter
	caps     *memo.Cache[repoCaps]
	mu       sync.Mutex
	inflight map[string]struct{}
}

type repoCaps struct {
	Write   bool
	Merge   bool
	Methods []string
}

// New builds the handlers.
func New(cfg Config) *Handlers {
	return &Handlers{
		g: cfg.G, enabled: cfg.Enabled, approve: cfg.Approve, team: cfg.Team, app: cfg.App, client: cfg.Client, user: cfg.User,
		login: cfg.Login, hub: cfg.Hub, cache: cfg.Cache, metrics: cfg.Metrics,
		limiter:  httpx.NewLimiter(ratePerSec, rateBurst, cfg.Now),
		caps:     memo.NewCache[repoCaps](capsTTL, cfg.Now),
		inflight: map[string]struct{}{},
	}
}

// Enabled reports whether the write actions are on and have a credential to act with: in a team server a configured GitHub App and the signed-in person's own token, locally the local token.
func (s *Handlers) Enabled() bool {
	if !s.enabled {
		return false
	}
	if s.team {
		return s.app && s.user != nil
	}
	return s.client != nil
}

// Reason says why the actions are off, or is empty while they are on.
func (s *Handlers) Reason() string {
	switch {
	case s.Enabled():
		return ""
	case !s.enabled:
		return "GitHub actions are switched off on this server"
	case s.team && !s.app:
		return "GitHub actions on a team server need a configured GitHub App"
	}
	return "GitHub actions have no GitHub credential to act with"
}

// Mount registers the capability read and the write routes.
func (s *Handlers) Mount(mux httpx.Router) {
	mux.HandleFunc("GET /api/github/actions", s.Capabilities)
	mux.HandleFunc("POST /api/github/runs/rerun", s.Rerun)
	mux.HandleFunc("POST /api/github/runs/rerun-failed", s.RerunFailed)
	mux.HandleFunc("POST /api/github/runs/cancel", s.Cancel)
	mux.HandleFunc("POST /api/github/workflows/dispatch", s.Dispatch)
	mux.HandleFunc("POST /api/github/pr/approve", s.Approve)
	mux.HandleFunc("POST /api/github/pr/merge", s.Merge)
}

type capabilities struct {
	Enabled      bool     `json:"enabled"`
	Allowed      bool     `json:"allowed"`
	Approve      bool     `json:"approve"`
	CanMerge     bool     `json:"can_merge"`
	Reason       string   `json:"reason,omitempty"`
	MergeMethods []string `json:"merge_methods,omitempty"`
}

func (s *Handlers) clientFor(ctx context.Context, r *http.Request) (c *github.Client, login string, problem string) {
	if s.team {
		login, token := s.g.UserToken(r)
		if token == "" {
			return nil, "", "sign in with GitHub again: your session holds no GitHub token to act with"
		}
		return s.user(token), login, ""
	}
	c, err := s.client(ctx)
	if err != nil || c == nil {
		return nil, "", "no GitHub credential is available"
	}
	return c, s.login, ""
}

func (s *Handlers) repoCaps(ctx context.Context, r *http.Request, repo string) (repoCaps, bool) {
	c, login, bad := s.clientFor(ctx, r)
	if bad != "" {
		return repoCaps{}, false
	}
	key := strings.ToLower(login + "\x00" + repo)
	if v, ok := s.caps.Get(key); ok {
		return v, true
	}
	info, err := (github.ActionAdmin{C: c}).Repo(ctx, repo)
	if err != nil {
		return repoCaps{}, false
	}
	v := repoCaps{Write: info.Permissions.CanWrite(), Merge: info.Permissions.CanMerge(), Methods: info.Allowed()}
	if !s.team {
		v.Write, v.Merge = true, true
	}
	if !ahead.Is(ctx) {
		s.caps.Put(key, v)
	}
	return v, true
}

// Capabilities says whether the actions are on and allowed for the caller on one repository, and which merge methods it takes; the answer is cached for five minutes per person and repository.
func (s *Handlers) Capabilities(w http.ResponseWriter, r *http.Request) {
	repo := r.URL.Query().Get("repo")
	out := capabilities{}
	if !s.Enabled() {
		out.Reason = s.Reason()
		httpx.WriteJSON(w, http.StatusOK, out)
		return
	}
	out.Enabled = true
	_, status, msg := s.g.RepoGate(r, repo, rbac.ActionActGitHub, false)
	switch {
	case status == http.StatusUnauthorized, status == http.StatusBadRequest:
		httpx.WriteProblem(w, r, status, msg)
		return
	case status != 0:
		out.Reason = "your role cannot act on GitHub here; it needs the maintainer or admin role"
		httpx.WriteJSON(w, http.StatusOK, out)
		return
	}
	rc, ok := s.repoCaps(r.Context(), r, repo)
	switch {
	case !ok && s.team:
		out.Reason = "your GitHub permissions on this repository could not be read"
	case !rc.Write:
		out.Reason = "your GitHub account cannot push to this repository"
	default:
		out.Allowed, out.Approve, out.CanMerge = true, s.approve, rc.Merge
		if r.URL.Query().Get("methods") == "1" {
			out.MergeMethods = rc.Methods
		}
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

type request struct {
	Repo     string            `json:"repo"`
	RunID    int64             `json:"run_id"`
	Workflow string            `json:"workflow"`
	Ref      string            `json:"ref"`
	Inputs   map[string]string `json:"inputs"`
	Number   int               `json:"number"`
	SHA      string            `json:"sha"`
	Method   string            `json:"method"`
	Title    string            `json:"title"`
	Message  string            `json:"message"`
	Comment  string            `json:"body"`
}

type result struct {
	OK     bool   `json:"ok"`
	Action string `json:"action"`
	Repo   string `json:"repo"`
	Target string `json:"target"`
	Merged bool   `json:"merged,omitempty"`
	SHA    string `json:"sha,omitempty"`
}

type need int

const (
	needWrite need = iota
	needMerge
)

type spec struct {
	name   string
	method string
	target string
	detail string
	runID  int64
	need   need
	valid  bool
	call   func(ctx context.Context, a github.ActionAdmin, info github.RepoInfo, login string) (github.MergeResult, error)
}

func (s *Handlers) deny(w http.ResponseWriter, r *http.Request, status int, code, name, repo, reason, detail string) {
	s.g.Denied(r, s.g.RequestActor(r), name+".denied", repo, "reason="+reason)
	httpx.WriteProblemCode(w, r, status, code, detail)
}

func (s *Handlers) hold(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, busy := s.inflight[key]; busy {
		return false
	}
	s.inflight[key] = struct{}{}
	return true
}

func (s *Handlers) release(key string) {
	s.mu.Lock()
	delete(s.inflight, key)
	s.mu.Unlock()
}

func (s *Handlers) serve(w http.ResponseWriter, r *http.Request, name string, build func(req request) spec) {
	if !s.Enabled() {
		s.deny(w, r, http.StatusNotFound, "actions_off", name, "", "disabled", "GitHub actions are switched off on this server")
		return
	}
	if name == actionApprov && !s.approve {
		s.deny(w, r, http.StatusNotFound, "approve_off", name, "", "approve_off", "approving from the portal is switched off on this server")
		return
	}
	if !s.g.MutationAllowed(w, r) {
		return
	}
	var req request
	if !httpx.DecodeJSON(w, r, maxBody, true, &req, "the body is not a valid action request") {
		return
	}
	actor, status, msg := s.g.RepoGate(r, req.Repo, rbac.ActionActGitHub, true)
	if status != 0 {
		if status != http.StatusBadRequest {
			s.g.Denied(r, s.g.RequestActor(r), name+".denied", req.Repo, "reason=status_"+strconv.Itoa(status))
		}
		httpx.WriteProblem(w, r, status, msg)
		return
	}
	if !s.limiter.Allow(actor + "\x00" + strings.ToLower(req.Repo)) {
		w.Header().Set("Retry-After", "6")
		s.deny(w, r, http.StatusTooManyRequests, "rate_limited", name, req.Repo, "rate", "too many GitHub actions; wait a few seconds")
		return
	}
	sp := build(req)
	if !sp.valid || !github.ValidActionRepo(req.Repo) {
		s.deny(w, r, http.StatusBadRequest, "invalid_input", name, req.Repo, "invalid_input", "the request has an invalid run, workflow, ref, input, commit or method")
		return
	}
	key := actor + "\x00" + name + "\x00" + req.Repo + sp.target
	if !s.hold(key) {
		s.deny(w, r, http.StatusConflict, "in_flight", name, req.Repo, "in_flight", "the same action is already being sent")
		return
	}
	defer s.release(key)
	s.execute(w, r, actor, req, sp)
}

func (s *Handlers) execute(w http.ResponseWriter, r *http.Request, actor string, req request, sp spec) {
	if s.g.Store == nil {
		httpx.WriteProblemCode(w, r, http.StatusServiceUnavailable, "audit_off", "GitHub actions need an audit store to record into")
		return
	}
	c, login, bad := s.clientFor(r.Context(), r)
	if bad != "" {
		s.deny(w, r, http.StatusForbidden, "no_credential", sp.name, req.Repo, "no_credential", bad)
		return
	}
	ctx, done := httpx.Finish(r.Context())
	defer done()
	admin := github.ActionAdmin{C: c}
	var info github.RepoInfo
	if s.team || sp.need == needMerge {
		var err error
		if info, err = admin.Repo(ctx, req.Repo); err != nil {
			s.g.Audit(ctx, actor, sp.name+".failed", req.Repo+sp.target, sp.detail+" method="+sp.method+" result="+failureReason(err))
			problem(w, r, sp.name, err)
			return
		}
	}
	if s.team && (sp.need == needWrite && !info.Permissions.CanWrite() || sp.need == needMerge && !info.Permissions.CanMerge()) {
		s.deny(w, r, http.StatusNotFound, "not_found", sp.name, req.Repo, "permission", "not found")
		return
	}
	target := req.Repo + sp.target
	if s.g.Err(ctx, actor, sp.name, target, sp.detail+" method="+sp.method) != nil {
		s.metrics.AuditFailed.Add(1)
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "the action could not be recorded in the audit log")
		return
	}
	res, err := sp.call(ctx, admin, info, login)
	if err != nil {
		s.g.Audit(ctx, actor, sp.name+".failed", target, sp.detail+" method="+sp.method+" result="+failureReason(err))
		problem(w, r, sp.name, err)
		return
	}
	s.g.Audit(ctx, actor, sp.name+".done", target, sp.detail+" method="+sp.method+" result=ok")
	s.cache.DropPR(req.Repo)
	s.hub.Touch(req.Repo, sp.runID)
	httpx.WriteJSON(w, http.StatusOK, result{OK: true, Action: sp.name, Repo: req.Repo, Target: sp.target, Merged: res.Merged, SHA: res.SHA})
}

func runTarget(id int64) string { return "#run:" + strconv.FormatInt(id, 10) }

func prTarget(n int) string { return "#pr:" + strconv.Itoa(n) }

func (s *Handlers) runOp(w http.ResponseWriter, r *http.Request, name, verb string, send func(a github.ActionAdmin, ctx context.Context, repo string, id int64) error) {
	s.serve(w, r, name, func(req request) spec {
		return spec{
			name: name, method: verb, target: runTarget(req.RunID), runID: req.RunID, valid: req.RunID > 0,
			call: func(ctx context.Context, a github.ActionAdmin, _ github.RepoInfo, _ string) (github.MergeResult, error) {
				return github.MergeResult{}, send(a, ctx, req.Repo, req.RunID)
			},
		}
	})
}

// Rerun reruns every job of a finished run.
func (s *Handlers) Rerun(w http.ResponseWriter, r *http.Request) {
	s.runOp(w, r, "github.rerun", "rerun", func(a github.ActionAdmin, ctx context.Context, repo string, id int64) error {
		return a.Rerun(ctx, repo, id)
	})
}

// RerunFailed reruns the failed jobs of a finished run.
func (s *Handlers) RerunFailed(w http.ResponseWriter, r *http.Request) {
	s.runOp(w, r, "github.rerun_failed", "rerun-failed-jobs", func(a github.ActionAdmin, ctx context.Context, repo string, id int64) error {
		return a.RerunFailed(ctx, repo, id)
	})
}

// Cancel cancels a run that is still going.
func (s *Handlers) Cancel(w http.ResponseWriter, r *http.Request) {
	s.runOp(w, r, "github.cancel", "cancel", func(a github.ActionAdmin, ctx context.Context, repo string, id int64) error {
		return a.Cancel(ctx, repo, id)
	})
}

// Dispatch starts a workflow on a ref with its workflow_dispatch inputs.
func (s *Handlers) Dispatch(w http.ResponseWriter, r *http.Request) {
	s.serve(w, r, "github.dispatch", func(req request) spec {
		valid := github.ValidWorkflow(req.Workflow) && github.ValidRef(req.Ref) && github.ValidInputs(req.Inputs)
		sp := spec{name: "github.dispatch", method: "dispatch", valid: valid}
		if valid {
			sp.target = "#workflow:" + req.Workflow
			sp.detail = "ref=" + strconv.Quote(req.Ref) + " inputs=" + strconv.Itoa(len(req.Inputs))
		}
		sp.call = func(ctx context.Context, a github.ActionAdmin, _ github.RepoInfo, _ string) (github.MergeResult, error) {
			return github.MergeResult{}, a.Dispatch(ctx, req.Repo, req.Workflow, req.Ref, req.Inputs)
		}
		return sp
	})
}

// Approve approves a pull request at the head commit the caller saw; it is off unless github.actions.approve is on, and it refuses the author's own pull request.
func (s *Handlers) Approve(w http.ResponseWriter, r *http.Request) {
	s.serve(w, r, actionApprov, func(req request) spec {
		valid := req.Number > 0 && github.ValidSHA(req.SHA) && github.ValidReviewText(req.Comment, 4000)
		return spec{
			name: actionApprov, method: "approve", target: prTarget(req.Number), valid: valid,
			detail: "sha=" + shortSHA(req.SHA),
			call: func(ctx context.Context, a github.ActionAdmin, _ github.RepoInfo, login string) (github.MergeResult, error) {
				if err := a.CheckApprove(ctx, req.Repo, req.Number, req.SHA, login); err != nil {
					return github.MergeResult{}, err
				}
				return github.MergeResult{}, a.Approve(ctx, req.Repo, req.Number, req.SHA, req.Comment)
			},
		}
	})
}

// Merge merges a pull request only while it is open, ready, mergeable and still at the SHA the caller saw, with a method the repository allows.
func (s *Handlers) Merge(w http.ResponseWriter, r *http.Request) {
	s.serve(w, r, "github.pr.merge", func(req request) spec {
		valid := req.Number > 0 && github.ValidSHA(req.SHA) && github.ValidReviewText(req.Title, 256) && github.ValidReviewText(req.Message, 4000) &&
			(req.Method == github.MergeMethodMerge || req.Method == github.MergeMethodSquash || req.Method == github.MergeMethodRebase)
		return spec{
			name: "github.pr.merge", method: strconv.Quote(req.Method), target: prTarget(req.Number), valid: valid, need: needMerge,
			detail: "sha=" + shortSHA(req.SHA),
			call: func(ctx context.Context, a github.ActionAdmin, info github.RepoInfo, login string) (github.MergeResult, error) {
				if !info.Allows(req.Method) {
					return github.MergeResult{}, errMethodNotAllowed
				}
				if err := a.CheckMerge(ctx, req.Repo, req.Number, req.SHA, login); err != nil {
					return github.MergeResult{}, err
				}
				return a.Merge(ctx, req.Repo, req.Number, github.MergeRequest{Method: req.Method, SHA: req.SHA, Title: req.Title, Message: req.Message})
			},
		}
	})
}

var errMethodNotAllowed = errors.New("merge method not allowed")

func shortSHA(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

func failureReason(err error) string {
	var api *github.APIError
	var limit *github.RateLimitError
	var gate *github.Gate
	switch {
	case errors.As(err, &gate):
		return gate.Code
	case errors.As(err, &api):
		return "http_" + strconv.Itoa(api.Status)
	case errors.As(err, &limit):
		return "rate_limited"
	case errors.Is(err, github.ErrActionInput):
		return "invalid_input"
	case errors.Is(err, errMethodNotAllowed):
		return "method_not_allowed"
	}
	return "error"
}

func problem(w http.ResponseWriter, r *http.Request, name string, err error) {
	var api *github.APIError
	var limit *github.RateLimitError
	var gate *github.Gate
	switch {
	case errors.As(err, &gate):
		httpx.WriteProblemCode(w, r, gateStatus(gate.Code), gate.Code, gate.Detail)
	case errors.Is(err, github.ErrActionInput):
		httpx.WriteProblemCode(w, r, http.StatusBadRequest, "invalid_input", "the request has an invalid repository, run, workflow, ref, input or commit")
	case errors.Is(err, errMethodNotAllowed):
		httpx.WriteProblemCode(w, r, http.StatusUnprocessableEntity, "method_not_allowed", "this repository does not allow that merge method")
	case errors.As(err, &limit):
		httpx.WriteProblemCode(w, r, http.StatusTooManyRequests, "rate_limited", "GitHub rate limit reached; retry later")
	case errors.As(err, &api):
		status, code, detail := mapStatus(name, api)
		httpx.WriteProblemCode(w, r, status, code, detail)
	default:
		httpx.WriteProblemCode(w, r, http.StatusBadGateway, "unreachable", "GitHub could not be reached")
	}
}

func gateStatus(code string) int {
	switch code {
	case github.GateSelfApproval:
		return http.StatusForbidden
	case github.GateNotOpen, github.GateDraft:
		return http.StatusUnprocessableEntity
	}
	return http.StatusConflict
}

func mapStatus(name string, e *github.APIError) (int, string, string) {
	merge := name == "github.pr.merge"
	switch e.Status {
	case http.StatusForbidden:
		return http.StatusForbidden, "github_forbidden", "GitHub refused: the App or token lacks the permission this action needs (actions:write for runs and workflows, pull_requests:write and contents:write for pull requests)" + upstream(e)
	case http.StatusNotFound:
		return http.StatusNotFound, "github_not_found", "GitHub does not know this run, workflow or pull request, or the credential cannot see it" + upstream(e)
	case http.StatusMethodNotAllowed:
		if merge {
			return http.StatusConflict, github.GateBlocked, "Merge blocked: the pull request is not mergeable (branch protection, required reviews or checks, a draft, or conflicts)" + upstream(e)
		}
		return http.StatusConflict, "not_allowed", "GitHub does not allow this action now" + upstream(e)
	case http.StatusConflict:
		if merge {
			return http.StatusConflict, github.GateHeadChanged, "The pull request changed since you looked at it; reload and review it again" + upstream(e)
		}
		return http.StatusConflict, "run_state", "The run is not in a state that allows this (already running, finished or too old)" + upstream(e)
	case http.StatusUnprocessableEntity:
		switch name {
		case "github.dispatch":
			return http.StatusUnprocessableEntity, "dispatch_rejected", "GitHub rejected the dispatch: the workflow has no workflow_dispatch trigger on that ref, or the inputs are invalid" + upstream(e)
		case actionApprov:
			return http.StatusUnprocessableEntity, "review_rejected", "GitHub rejected the review: you cannot approve your own pull request, or the head moved" + upstream(e)
		case "github.pr.merge":
			return http.StatusUnprocessableEntity, "merge_rejected", "GitHub rejected the merge request" + upstream(e)
		}
		return http.StatusUnprocessableEntity, "rejected", "GitHub rejected the request" + upstream(e)
	}
	return http.StatusBadGateway, "github_error", "GitHub refused the request (HTTP " + strconv.Itoa(e.Status) + ")"
}

func upstream(e *github.APIError) string {
	m := strings.TrimSpace(e.Message)
	if m == "" {
		return ""
	}
	if len(m) > 200 {
		m = strings.ToValidUTF8(m[:200], "")
	}
	return ": " + strconv.Quote(m)
}
