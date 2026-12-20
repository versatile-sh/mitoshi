// Package ghactions serves the portal actions that write to GitHub: rerun, cancel, dispatch, approve and merge.
package ghactions

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/memo"
	"github.com/versatile-sh/mitoshi/internal/server/obs"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

const maxBody = 16 << 10

// Config carries what the handlers read from the server.
type Config struct {
	G       *guard.Guard
	Enabled bool
	Client  func(ctx context.Context) (*github.Client, error)
	Hub     core.Hub
	Cache   *memo.Set
	Metrics *obs.Metrics
}

// Handlers serve the GitHub write actions; every one is off unless Enabled.
type Handlers struct {
	g       *guard.Guard
	enabled bool
	client  func(ctx context.Context) (*github.Client, error)
	hub     core.Hub
	cache   *memo.Set
	metrics *obs.Metrics
}

// New builds the handlers.
func New(cfg Config) *Handlers {
	return &Handlers{g: cfg.G, enabled: cfg.Enabled, client: cfg.Client, hub: cfg.Hub, cache: cfg.Cache, metrics: cfg.Metrics}
}

// Enabled reports whether the write actions are switched on.
func (s *Handlers) Enabled() bool { return s.enabled && s.client != nil }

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
	Reason       string   `json:"reason,omitempty"`
	MergeMethods []string `json:"merge_methods,omitempty"`
}

// Capabilities says whether the actions are on and allowed for the caller on one repository, and which merge methods it takes.
func (s *Handlers) Capabilities(w http.ResponseWriter, r *http.Request) {
	repo := r.URL.Query().Get("repo")
	out := capabilities{}
	if !s.Enabled() {
		out.Reason = "GitHub actions are switched off on this server"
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
	out.Allowed = true
	if r.URL.Query().Get("methods") == "1" {
		if c, err := s.client(r.Context()); err == nil && c != nil {
			if m, err := (github.ActionAdmin{C: c}).MergeMethods(r.Context(), repo); err == nil {
				out.MergeMethods = m.Allowed()
			}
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

type op struct {
	name   string
	method string
	target string
	detail string
	runID  int64
	call   func(ctx context.Context, a github.ActionAdmin) (github.MergeResult, error)
}

func (s *Handlers) begin(w http.ResponseWriter, r *http.Request, name string, req *request) (actor string, ok bool) {
	if !s.Enabled() {
		s.g.Denied(r, s.g.RequestActor(r), name+".denied", "", "reason=disabled")
		httpx.WriteProblemCode(w, r, http.StatusNotFound, "actions_off", "GitHub actions are switched off on this server")
		return "", false
	}
	if !s.g.MutationAllowed(w, r) {
		return "", false
	}
	if !httpx.DecodeJSON(w, r, maxBody, true, req, "the body is not a valid action request") {
		return "", false
	}
	actor, status, msg := s.g.RepoGate(r, req.Repo, rbac.ActionActGitHub, true)
	if status != 0 {
		if status != http.StatusBadRequest {
			s.g.Denied(r, s.g.RequestActor(r), name+".denied", req.Repo, "reason=status_"+strconv.Itoa(status))
		}
		httpx.WriteProblem(w, r, status, msg)
		return "", false
	}
	return actor, true
}

func (s *Handlers) execute(w http.ResponseWriter, r *http.Request, actor string, req request, o op) {
	c, err := s.client(r.Context())
	if err != nil || c == nil {
		httpx.WriteProblemCode(w, r, http.StatusConflict, "no_credential", "no GitHub credential is available")
		return
	}
	ctx := context.WithoutCancel(r.Context())
	target := req.Repo + o.target
	if s.g.Err(ctx, actor, o.name, target, o.detail+" method="+o.method) != nil {
		s.metrics.AuditFailed.Add(1)
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "the action could not be recorded in the audit log")
		return
	}
	res, err := o.call(ctx, github.ActionAdmin{C: c})
	if err != nil {
		s.g.Audit(ctx, actor, o.name+".failed", target, o.detail+" method="+o.method+" result="+failureReason(err))
		problem(w, r, o.name, err)
		return
	}
	s.g.Audit(ctx, actor, o.name+".done", target, o.detail+" method="+o.method+" result=ok")
	s.cache.DropPR(req.Repo)
	s.hub.Touch(req.Repo, o.runID)
	httpx.WriteJSON(w, http.StatusOK, result{OK: true, Action: o.name, Repo: req.Repo, Target: o.target, Merged: res.Merged, SHA: res.SHA})
}

func runTarget(id int64) string { return "#run:" + strconv.FormatInt(id, 10) }

func prTarget(n int) string { return "#pr:" + strconv.Itoa(n) }

func (s *Handlers) runOp(w http.ResponseWriter, r *http.Request, name, verb string, send func(a github.ActionAdmin, ctx context.Context, repo string, id int64) error) {
	var req request
	actor, ok := s.begin(w, r, name, &req)
	if !ok {
		return
	}
	if req.RunID <= 0 {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "run_id must be a positive number")
		return
	}
	s.execute(w, r, actor, req, op{
		name: name, method: verb, target: runTarget(req.RunID), runID: req.RunID,
		call: func(ctx context.Context, a github.ActionAdmin) (github.MergeResult, error) {
			return github.MergeResult{}, send(a, ctx, req.Repo, req.RunID)
		},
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
	var req request
	actor, ok := s.begin(w, r, "github.dispatch", &req)
	if !ok {
		return
	}
	s.execute(w, r, actor, req, op{
		name: "github.dispatch", method: "dispatch", target: "#workflow:" + req.Workflow,
		detail: "ref=" + req.Ref + " inputs=" + strconv.Itoa(len(req.Inputs)),
		call: func(ctx context.Context, a github.ActionAdmin) (github.MergeResult, error) {
			return github.MergeResult{}, a.Dispatch(ctx, req.Repo, req.Workflow, req.Ref, req.Inputs)
		},
	})
}

// Approve approves a pull request at the head commit the caller saw.
func (s *Handlers) Approve(w http.ResponseWriter, r *http.Request) {
	var req request
	actor, ok := s.begin(w, r, "github.pr.approve", &req)
	if !ok {
		return
	}
	s.execute(w, r, actor, req, op{
		name: "github.pr.approve", method: "approve", target: prTarget(req.Number), detail: "sha=" + shortSHA(req.SHA),
		call: func(ctx context.Context, a github.ActionAdmin) (github.MergeResult, error) {
			return github.MergeResult{}, a.Approve(ctx, req.Repo, req.Number, req.SHA, req.Comment)
		},
	})
}

// Merge merges a pull request only while its head is still the SHA the caller saw, with a method the repository allows.
func (s *Handlers) Merge(w http.ResponseWriter, r *http.Request) {
	var req request
	actor, ok := s.begin(w, r, "github.pr.merge", &req)
	if !ok {
		return
	}
	s.execute(w, r, actor, req, op{
		name: "github.pr.merge", method: req.Method, target: prTarget(req.Number), detail: "sha=" + shortSHA(req.SHA),
		call: func(ctx context.Context, a github.ActionAdmin) (github.MergeResult, error) {
			m, err := a.MergeMethods(ctx, req.Repo)
			if err != nil {
				return github.MergeResult{}, err
			}
			if !m.Allows(req.Method) {
				return github.MergeResult{}, errMethodNotAllowed
			}
			return a.Merge(ctx, req.Repo, req.Number, github.MergeRequest{Method: req.Method, SHA: req.SHA, Title: req.Title, Message: req.Message})
		},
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
	switch {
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
	switch {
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

func mapStatus(name string, e *github.APIError) (int, string, string) {
	merge := name == "github.pr.merge"
	switch e.Status {
	case http.StatusForbidden:
		return http.StatusForbidden, "github_forbidden", "GitHub refused: the App or token lacks the permission this action needs (actions:write for runs and workflows, pull_requests:write and contents:write for pull requests)" + upstream(e)
	case http.StatusNotFound:
		return http.StatusNotFound, "github_not_found", "GitHub does not know this run, workflow or pull request, or the credential cannot see it" + upstream(e)
	case http.StatusMethodNotAllowed:
		if merge {
			return http.StatusConflict, "merge_blocked", "Merge blocked: the pull request is not mergeable (branch protection, required reviews or checks, a draft, or conflicts)" + upstream(e)
		}
		return http.StatusConflict, "not_allowed", "GitHub does not allow this action now" + upstream(e)
	case http.StatusConflict:
		if merge {
			return http.StatusConflict, "head_changed", "The pull request changed since you looked at it; reload and review it again" + upstream(e)
		}
		return http.StatusConflict, "run_state", "The run is not in a state that allows this (already running, finished or too old)" + upstream(e)
	case http.StatusUnprocessableEntity:
		switch name {
		case "github.dispatch":
			return http.StatusUnprocessableEntity, "dispatch_rejected", "GitHub rejected the dispatch: the workflow has no workflow_dispatch trigger on that ref, or the inputs are invalid" + upstream(e)
		case "github.pr.approve":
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
	return ": " + m
}
