package server

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const maxWebhookBody = 25 << 20

func (s *Server) audit(ctx context.Context, actor, action, target, detail string) {
	if s.deps.Store == nil {
		return
	}
	e := model.AuditEntry{T: s.now(), Actor: actor, Action: action, Target: target, Detail: joinDetail(detail, metaSuffix(ctx))}
	if err := s.deps.Store.Audit(ctx, e); err != nil {
		s.log.Warn("audit failed", "action", action, "err", err.Error())
	}
}

func (s *Server) handleWebhook(w http.ResponseWriter, r *http.Request) {
	if s.opt.Mode != ModeServer || len(s.opt.WebhookSecret) == 0 {
		writeProblem(w, r, http.StatusNotFound, "not found")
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
	if delivery != "" && s.deliveries.seen(delivery) {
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
	case "workflow_run", "workflow_job", "check_run":
		ref, ok := github.WebhookRun(event, body)
		if !ok || !s.repos.allows(ref.Repo) {
			return
		}
		s.deps.Hub.Touch(ref.Repo, ref.ID)
		s.audit(context.WithoutCancel(r.Context()), "github", "webhook."+event, ref.Repo+"#"+strconv.FormatInt(ref.ID, 10), "")
	}
}
