// Package auditlog writes audit entries with request metadata and drop and failure accounting.
package auditlog

import (
	"context"
	"log/slog"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/obs"
)

// Writer records audit entries into Store; a nil Store makes every write a no-op.
type Writer struct {
	Store          model.Store
	Log            *slog.Logger
	Now            func() time.Time
	Metrics        *obs.Metrics
	DenyLimiter    *httpx.Limiter
	TrustedProxies []netip.Prefix
}

// Denied records a denial, rate limited per client address and action. A read ahead that ended because something is not held was not denied.
func (w *Writer) Denied(r *http.Request, actor, action, target, detail string) {
	if ahead.Missed(r.Context()) {
		return
	}
	if !w.DenyLimiter.Allow(httpx.ClientIP(r, w.TrustedProxies) + "\x00" + action) {
		w.Metrics.AuditDropped.Add(1)
		return
	}
	w.Audit(r.Context(), actor, action, target, strings.TrimSpace(detail))
}

// Audit records an entry and ignores a write failure after logging it.
func (w *Writer) Audit(ctx context.Context, actor, action, target, detail string) {
	_ = w.Err(ctx, actor, action, target, detail)
}

// Err records an entry and returns the store error.
func (w *Writer) Err(ctx context.Context, actor, action, target, detail string) error {
	if w.Store == nil {
		return nil
	}
	e := model.AuditEntry{T: w.Now(), Actor: actor, Action: action, Target: target, Detail: httpx.JoinDetail(detail, httpx.MetaSuffix(ctx))}
	err := w.Store.Audit(ctx, e)
	if err != nil {
		w.Log.Warn("audit failed", "action", action, "err", err.Error())
	}
	return err
}

// Required records an admin or policy change and answers 500 when the audit write fails.
func (w *Writer) Required(rw http.ResponseWriter, r *http.Request, ctx context.Context, actor, action, target, detail string) bool {
	if w.Err(ctx, actor, action, target, detail) == nil {
		return true
	}
	w.Metrics.AuditFailed.Add(1)
	httpx.WriteProblem(rw, r, http.StatusInternalServerError, "the change could not be recorded in the audit log")
	return false
}
