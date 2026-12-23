package integrations

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/live"
	"github.com/versatile-sh/mitoshi/internal/server/hookhealth"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/sources"
)

const (
	maxHookBody  = 4 << 10
	webhookRoute = "/api/webhook"

	lookAtOnce   = 100
	lookers      = 4
	lookRefusals = 3
	lookTime     = 20 * time.Second
	lookWait     = 700 * time.Millisecond
)

type webhooksView struct {
	Configured  bool              `json:"configured"`
	CanManage   bool              `json:"can_manage"`
	CallbackURL string            `json:"callback_url"`
	Totals      hookhealth.Totals `json:"totals"`
	Repos       []hookhealth.Repo `json:"repos"`
	Scopes      []string          `json:"scopes"`
}

type hookRequest struct {
	Scope       string `json:"scope"`
	CallbackURL string `json:"callback_url"`
	Ping        bool   `json:"ping"`
}

type hookResult struct {
	Scope       string            `json:"scope"`
	CallbackURL string            `json:"callback_url"`
	Action      string            `json:"action"`
	HookID      int64             `json:"hook_id"`
	Report      github.HookReport `json:"report"`
	PingSent    bool              `json:"ping_sent"`
}

func (s *Handlers) callbackURL() string {
	if s.opt.PublicURL == "" {
		return ""
	}
	return strings.TrimRight(s.opt.PublicURL, "/") + webhookRoute
}

func (s *Handlers) liveSources() []live.SourceInfo {
	sp, ok := s.deps.Hub.(sourcer)
	if !ok {
		return nil
	}
	var out []live.SourceInfo
	for _, in := range sp.Sources() {
		if !sources.IsLocalRepo(in.Repo) {
			out = append(out, in)
		}
	}
	return out
}

func missingOf(rep github.HookReport) []string {
	if !rep.Found || !rep.Active {
		return nil
	}
	return rep.MissingEvents
}

func (s *Handlers) look(ctx context.Context, repos []string) {
	c, err := s.deps.HookClient(ctx)
	if err != nil || c == nil {
		return
	}
	admin, callback := github.HookAdmin{C: c}, s.callbackURL()
	todo := make(chan string, len(repos))
	for _, repo := range repos {
		todo <- repo
	}
	close(todo)
	var refused atomic.Int32
	var wg sync.WaitGroup
	for range min(lookers, len(repos)) {
		wg.Go(func() {
			for repo := range todo {
				if ctx.Err() != nil || refused.Load() >= lookRefusals {
					return
				}
				rep, err := admin.Verify(ctx, repo, callback)
				var api *github.APIError
				if err == nil || errors.As(err, &api) {
					s.health.Looked(repo, missingOf(rep))
				}
				if err != nil {
					refused.Add(1)
				}
			}
		})
	}
	wg.Wait()
}

func (s *Handlers) lookAtHooks(ctx context.Context, in []live.SourceInfo) {
	if !s.canManage() || s.callbackURL() == "" {
		return
	}
	repos := s.health.NotLooked(in, lookAtOnce)
	if len(repos) == 0 || !s.looking.CompareAndSwap(false, true) {
		return
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer s.looking.Store(false)
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), lookTime)
		defer cancel()
		s.look(ctx, repos)
	}()
	wait := time.NewTimer(lookWait)
	defer wait.Stop()
	select {
	case <-done:
	case <-wait.C:
	case <-ctx.Done():
	}
}

// Health writes the webhook health of every followed repository for a settings administrator; what the webhook of a repository lacks is asked of GitHub once.
func (s *Handlers) Health(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.G.SettingsActor(w, r); !ok {
		return
	}
	in := s.liveSources()
	s.lookAtHooks(r.Context(), in)
	repos := s.health.Build(in, nil)
	scopes := make([]string, 0, len(repos))
	for _, row := range repos {
		scopes = append(scopes, row.Repo)
	}
	httpx.WriteJSON(w, http.StatusOK, webhooksView{
		Configured: len(s.opt.WebhookSecret) > 0, CanManage: s.canManage(), CallbackURL: s.callbackURL(),
		Totals: s.health.Totals(), Repos: repos, Scopes: scopes,
	})
}

func (s *Handlers) canManage() bool {
	return s.deps.HookClient != nil && len(s.opt.WebhookSecret) > 0
}

func (s *Handlers) scopeAllowed(scope string) bool {
	if strings.Contains(scope, "/") {
		return httpx.ValidRepo(scope) && s.repos.Allows(scope)
	}
	return scope != "" && s.repos.Allows(scope+"/x")
}

func (s *Handlers) hookAdmin(w http.ResponseWriter, r *http.Request) (actor string, req hookRequest, admin github.HookAdmin, callback string, ok bool) {
	actor, ok = s.G.SettingsActor(w, r)
	if !ok || !s.G.MutationAllowed(w, r) {
		return "", req, admin, "", false
	}
	if !httpx.DecodeJSON(w, r, maxHookBody, true, &req, "the body is not a valid webhook request") {
		return "", req, admin, "", false
	}
	if !s.canManage() {
		httpx.WriteProblem(w, r, http.StatusConflict, "webhook setup needs a webhook secret and a GitHub credential")
		return "", req, admin, "", false
	}
	if !s.scopeAllowed(req.Scope) {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "scope must be a followed owner/name or an allowed owner")
		return "", req, admin, "", false
	}
	callback = strings.TrimSpace(req.CallbackURL)
	if callback == "" {
		callback = s.callbackURL()
	}
	if callback == "" {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "no public URL is configured: pass callback_url")
		return "", req, admin, "", false
	}
	c, err := s.deps.HookClient(r.Context())
	if err != nil || c == nil {
		httpx.WriteProblem(w, r, http.StatusConflict, "no GitHub credential is available")
		return "", req, admin, "", false
	}
	return actor, req, github.HookAdmin{C: c}, callback, true
}

func hookProblem(w http.ResponseWriter, r *http.Request, err error) {
	var api *github.APIError
	var limit *github.RateLimitError
	switch {
	case errors.As(err, &limit):
		httpx.WriteProblem(w, r, http.StatusTooManyRequests, "GitHub rate limit reached; retry later")
	case errors.As(err, &api) && api.Status == http.StatusUnprocessableEntity:
		httpx.WriteProblem(w, r, http.StatusUnprocessableEntity, "GitHub rejected the webhook (HTTP 422); check the callback URL")
	case errors.As(err, &api):
		httpx.WriteProblem(w, r, http.StatusBadGateway, "GitHub refused the request (HTTP "+strconv.Itoa(api.Status)+"); the token needs admin:repo_hook (repository) or admin:org_hook (organization), or the GitHub App needs the Webhooks permission")
	default:
		httpx.WriteProblem(w, r, http.StatusBadGateway, "GitHub could not be reached")
	}
}

// Setup registers or updates the repository or organization webhook, verifies it and optionally pings it; it audits the intent before calling GitHub.
func (s *Handlers) Setup(w http.ResponseWriter, r *http.Request) {
	actor, req, admin, callback, ok := s.hookAdmin(w, r)
	if !ok {
		return
	}
	ctx, done := httpx.Finish(r.Context())
	defer done()
	if s.G.Err(ctx, actor, "webhook.setup", req.Scope, "callback="+callback) != nil {
		s.metrics.AuditFailed.Add(1)
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "the change could not be recorded in the audit log")
		return
	}
	action, id, err := admin.Ensure(ctx, req.Scope, callback, s.opt.WebhookSecret)
	if err != nil {
		s.G.Audit(ctx, actor, "webhook.setup.failed", req.Scope, "reason="+failureReason(err))
		hookProblem(w, r, err)
		return
	}
	res := hookResult{Scope: req.Scope, CallbackURL: callback, Action: action, HookID: id}
	if res.Report, err = admin.Verify(ctx, req.Scope, callback); err != nil {
		hookProblem(w, r, err)
		return
	}
	s.noteLook(req.Scope, res.Report)
	if req.Ping {
		res.PingSent = admin.Ping(ctx, req.Scope, id) == nil
	}
	s.G.Audit(ctx, actor, "webhook.setup.done", req.Scope, "action="+action+" hook="+strconv.FormatInt(id, 10)+" ping="+strconv.FormatBool(res.PingSent))
	httpx.WriteJSON(w, http.StatusOK, res)
}

// Verify reads the hook of a repository or organization from GitHub and reports whether it is active, complete and answering; it audits the read.
func (s *Handlers) Verify(w http.ResponseWriter, r *http.Request) {
	actor, req, admin, callback, ok := s.hookAdmin(w, r)
	if !ok {
		return
	}
	ctx, done := httpx.Finish(r.Context())
	defer done()
	if s.G.Err(ctx, actor, "webhook.verify", req.Scope, "callback="+callback) != nil {
		s.metrics.AuditFailed.Add(1)
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "the check could not be recorded in the audit log")
		return
	}
	rep, err := admin.Verify(ctx, req.Scope, callback)
	if err != nil {
		hookProblem(w, r, err)
		return
	}
	s.noteLook(req.Scope, rep)
	httpx.WriteJSON(w, http.StatusOK, hookResult{Scope: req.Scope, CallbackURL: callback, HookID: rep.ID, Report: rep})
}

func (s *Handlers) noteLook(scope string, rep github.HookReport) {
	if strings.Contains(scope, "/") {
		s.health.Looked(scope, missingOf(rep))
	}
}

func failureReason(err error) string {
	var api *github.APIError
	if errors.As(err, &api) {
		return "http_" + strconv.Itoa(api.Status)
	}
	return "error"
}
