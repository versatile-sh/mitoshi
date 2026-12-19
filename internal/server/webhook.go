package server

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/live"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	maxWebhookBody = 25 << 20

	// LocalWebhookSecretEnv names the variable that enables the webhook endpoint of a local serve, for `gh webhook forward --secret`.
	LocalWebhookSecretEnv = "MITOSHI_WEBHOOK_SECRET"
	minLocalWebhookSecret = 16
	defaultReconcile      = 10 * time.Minute
	defaultIdleMax        = 5 * time.Minute
)

func localWebhookSecret(getenv func(string) string) []byte {
	if v := getenv(LocalWebhookSecretEnv); len(v) >= minLocalWebhookSecret {
		return []byte(v)
	}
	return nil
}

func withTuning(o live.Options, p config.Polling) live.Options {
	o.Reconcile, o.IdleMax = defaultReconcile, defaultIdleMax
	if p.ReconcileS > 0 {
		o.Reconcile = time.Duration(p.ReconcileS) * time.Second
	}
	if p.IdleMaxS > 0 {
		o.IdleMax = time.Duration(p.IdleMaxS) * time.Second
	}
	return o
}

func (s *Server) audit(ctx context.Context, actor, action, target, detail string) {
	_ = s.auditErr(ctx, actor, action, target, detail)
}

func (s *Server) auditErr(ctx context.Context, actor, action, target, detail string) error {
	if s.deps.Store == nil {
		return nil
	}
	e := model.AuditEntry{T: s.now(), Actor: actor, Action: action, Target: target, Detail: joinDetail(detail, metaSuffix(ctx))}
	err := s.deps.Store.Audit(ctx, e)
	if err != nil {
		s.log.Warn("audit failed", "action", action, "err", err.Error())
	}
	return err
}

// auditRequired records an admin or policy change and answers 500 when the audit write fails.
func (s *Server) auditRequired(w http.ResponseWriter, r *http.Request, ctx context.Context, actor, action, target, detail string) bool {
	if s.auditErr(ctx, actor, action, target, detail) == nil {
		return true
	}
	s.metrics.auditFailed.Add(1)
	writeProblem(w, r, http.StatusInternalServerError, "the change could not be recorded in the audit log")
	return false
}

func signatureShaped(v string) bool {
	hexSig, ok := strings.CutPrefix(v, "sha256=")
	return ok && len(hexSig) == 64
}

func (s *Server) handleWebhook(w http.ResponseWriter, r *http.Request) {
	if len(s.opt.WebhookSecret) == 0 {
		writeProblem(w, r, http.StatusNotFound, "not found")
		return
	}
	if !s.limiter.allow(s.clientIP(r)) {
		w.Header().Set("Retry-After", "1")
		s.metrics.webhook("rate_limited")
		writeProblem(w, r, http.StatusTooManyRequests, "rate limited")
		return
	}
	if !signatureShaped(r.Header.Get("X-Hub-Signature-256")) {
		s.metrics.webhook("bad_signature")
		s.auditDenied(r, "anonymous", "webhook.denied", "", "reason=bad_signature")
		writeProblem(w, r, http.StatusUnauthorized, "bad signature")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxWebhookBody))
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			s.metrics.webhook("too_large")
			writeProblem(w, r, http.StatusRequestEntityTooLarge, "body too large")
			return
		}
		s.metrics.webhook("unreadable")
		writeProblem(w, r, http.StatusBadRequest, "unreadable body")
		return
	}
	if !github.VerifyWebhook(s.opt.WebhookSecret, body, r.Header.Get("X-Hub-Signature-256")) {
		s.metrics.webhook("bad_signature")
		s.auditDenied(r, "anonymous", "webhook.denied", "", "reason=bad_signature")
		writeProblem(w, r, http.StatusUnauthorized, "bad signature")
		return
	}
	delivery := r.Header.Get("X-GitHub-Delivery")
	if delivery != "" && !s.claimDelivery(r.Context(), delivery) {
		s.metrics.webhook("duplicate")
		writeJSON(w, http.StatusAccepted, map[string]string{"status": "duplicate"})
		return
	}
	event := r.Header.Get("X-GitHub-Event")
	s.metrics.webhook("accepted")
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "accepted"})
	switch event {
	case "member", "membership", "repository", "installation_repositories":
		if s.opt.Auth != nil {
			s.opt.Auth.PurgeAll()
		}
		s.audit(context.WithoutCancel(r.Context()), "github", "webhook."+event, "", "permissions purged")
	case "pull_request":
		s.pullRequestHook(body)
	case "workflow_run", "workflow_job", "check_run", "push":
		s.applyHook(context.WithoutCancel(r.Context()), event, body)
	}
}

func (s *Server) claimDelivery(ctx context.Context, id string) bool {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), stateTimeout)
	defer cancel()
	fresh, err := s.deliveries.Claim(ctx, id, s.now())
	if err != nil {
		s.log.Warn("webhook delivery not recorded", "err", err.Error())
		return true
	}
	return fresh
}

func (s *Server) pullRequestHook(body []byte) {
	h, ok := github.ParseHook("pull_request", body, s.now())
	if !ok || !s.repos.allows(h.Repo) {
		return
	}
	s.dropPRCache(h.Repo)
	s.deps.Hub.Touch(h.Repo, 0)
}

type hookApplier interface {
	ApplyHook(h github.Hook)
}

func (s *Server) applyHook(ctx context.Context, event string, body []byte) {
	h, ok := github.ParseHook(event, body, s.now())
	if !ok || !s.repos.allows(h.Repo) {
		return
	}
	if ap, ok := s.deps.Hub.(hookApplier); ok {
		ap.ApplyHook(h)
		if event == "workflow_run" || event == "workflow_job" || event == "check_run" {
			s.audit(ctx, "github", "webhook."+event, h.Repo+"#"+strconv.FormatInt(h.Ref.ID, 10), "")
		}
		return
	}
	ref, ok := github.WebhookRun(event, body)
	if !ok {
		return
	}
	s.deps.Hub.Touch(ref.Repo, ref.ID)
	s.audit(ctx, "github", "webhook."+event, ref.Repo+"#"+strconv.FormatInt(ref.ID, 10), "")
}
