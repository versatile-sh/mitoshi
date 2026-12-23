package intake

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/live"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

const (
	// MaxWebhookBody caps one webhook delivery body in bytes.
	MaxWebhookBody = 25 << 20

	// LocalWebhookSecretEnv names the variable that enables the webhook endpoint of a local serve, for `gh webhook forward --secret`.
	LocalWebhookSecretEnv = "MITOSHI_WEBHOOK_SECRET"
	minLocalWebhookSecret = 16
	defaultReconcile      = 10 * time.Minute
	defaultIdleMax        = 5 * time.Minute
)

// LocalWebhookSecret returns the webhook secret of a local serve, or nil when the variable is unset or too short.
func LocalWebhookSecret(getenv func(string) string) []byte {
	if v := getenv(LocalWebhookSecretEnv); len(v) >= minLocalWebhookSecret {
		return []byte(v)
	}
	return nil
}

// Tuning is the polling section as a poller takes it, with the defaults of a server where the section says nothing.
func Tuning(p config.Polling) live.Tuning {
	t := live.Tuning{Reconcile: defaultReconcile, IdleMax: defaultIdleMax, HookTTL: time.Duration(p.HookWindowS) * time.Second}
	if p.ReconcileS > 0 {
		t.Reconcile = time.Duration(p.ReconcileS) * time.Second
	}
	if p.IdleMaxS > 0 {
		t.IdleMax = time.Duration(p.IdleMaxS) * time.Second
	}
	return t
}

// WithTuning applies the polling reconcile and idle settings on top of the default live options.
func WithTuning(o live.Options, p config.Polling) live.Options {
	t := Tuning(p)
	o.Reconcile, o.HookTTL, o.IdleMax = t.Reconcile, t.HookTTL, t.IdleMax
	return o
}

func signatureShaped(v string) bool {
	hexSig, ok := strings.CutPrefix(v, "sha256=")
	return ok && len(hexSig) == 64
}

// Webhook verifies and applies a GitHub webhook delivery.
func (s *Handlers) Webhook(w http.ResponseWriter, r *http.Request) {
	if len(s.opt.WebhookSecret) == 0 {
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		return
	}
	if !s.limiter.Allow(httpx.ClientIP(r, s.opt.TrustedProxies)) {
		w.Header().Set("Retry-After", "1")
		s.metrics.Webhook("rate_limited")
		httpx.WriteProblem(w, r, http.StatusTooManyRequests, "rate limited")
		return
	}
	if !signatureShaped(r.Header.Get("X-Hub-Signature-256")) {
		s.metrics.Webhook("bad_signature")
		s.health.Mismatch("")
		s.G.Denied(r, "anonymous", "webhook.denied", "", "reason=bad_signature")
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "bad signature")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxWebhookBody))
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			s.metrics.Webhook("too_large")
			httpx.WriteProblem(w, r, http.StatusRequestEntityTooLarge, "body too large")
			return
		}
		s.metrics.Webhook("unreadable")
		httpx.WriteProblem(w, r, http.StatusBadRequest, "unreadable body")
		return
	}
	if !github.VerifyWebhook(s.opt.WebhookSecret, body, r.Header.Get("X-Hub-Signature-256")) {
		s.metrics.Webhook("bad_signature")
		s.health.Mismatch(s.claimedRepo(body))
		s.G.Denied(r, "anonymous", "webhook.denied", "", "reason=bad_signature")
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "bad signature")
		return
	}
	delivery := r.Header.Get("X-GitHub-Delivery")
	if delivery != "" && !s.claimDelivery(r.Context(), delivery) {
		s.metrics.Webhook("duplicate")
		httpx.WriteJSON(w, http.StatusAccepted, map[string]string{"status": "duplicate"})
		return
	}
	event := r.Header.Get("X-GitHub-Event")
	s.metrics.Webhook("accepted")
	s.health.Accepted(s.claimedRepo(body))
	httpx.WriteJSON(w, http.StatusAccepted, map[string]string{"status": "accepted"})
	ctx, done := httpx.Finish(r.Context())
	defer done()
	switch event {
	case "member", "membership", "repository", "installation_repositories":
		if s.opt.Auth != nil {
			s.opt.Auth.PurgeAll()
		}
		s.G.Audit(ctx, "github", "webhook."+event, "", "permissions purged")
	case "pull_request", "pull_request_review", "workflow_run", "workflow_job", "check_run", "push":
		s.applyHook(ctx, event, body)
	}
}

func (s *Handlers) claimedRepo(body []byte) string {
	var p struct {
		Repository struct {
			FullName string `json:"full_name"`
		} `json:"repository"`
	}
	if json.Unmarshal(body, &p) != nil || !s.repos.Allows(p.Repository.FullName) {
		return ""
	}
	return p.Repository.FullName
}

func (s *Handlers) claimDelivery(ctx context.Context, id string) bool {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), core.StateTimeout)
	defer cancel()
	fresh, err := s.deliveries.Claim(ctx, id, s.now())
	if err != nil {
		s.log.Warn("webhook delivery not recorded", "err", err.Error())
		return true
	}
	return fresh
}

// HookApplier is a hub that applies a parsed webhook directly instead of polling.
type HookApplier interface {
	ApplyHook(h github.Hook)
}

type hinter interface{ Hint(repo string) }

func (s *Handlers) applyPull(repo string) {
	if s.heard == nil {
		s.cache.DropPR(repo)
	}
	if h, ok := s.deps.Hub.(hinter); ok {
		h.Hint(repo)
		return
	}
	s.deps.Hub.Touch(repo, 0)
}

func (s *Handlers) applyHook(ctx context.Context, event string, body []byte) {
	h, ok := github.ParseHook(event, body, s.now())
	if !ok || !s.repos.Allows(h.Repo) {
		s.health.Rejected(s.claimedRepo(body))
		return
	}
	if s.heard != nil {
		s.heard(h)
	}
	if event == "pull_request" || event == "pull_request_review" {
		s.applyPull(h.Repo)
		return
	}
	if ap, ok := s.deps.Hub.(HookApplier); ok {
		ap.ApplyHook(h)
		if event == "workflow_run" || event == "workflow_job" || event == "check_run" {
			s.G.Audit(ctx, "github", "webhook."+event, h.Repo+"#"+strconv.FormatInt(h.Ref.ID, 10), "")
		}
		return
	}
	ref, ok := github.WebhookRun(event, body)
	if !ok {
		return
	}
	s.deps.Hub.Touch(ref.Repo, ref.ID)
	s.G.Audit(ctx, "github", "webhook."+event, ref.Repo+"#"+strconv.FormatInt(ref.ID, 10), "")
}
