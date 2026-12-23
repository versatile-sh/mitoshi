// Package intake receives sampler batches and GitHub webhooks and hands them to the hub.
package intake

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/hookhealth"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/memo"
	"github.com/versatile-sh/mitoshi/internal/server/obs"
)

// Run is the workflow run an OIDC token vouches for.
type Run struct {
	Repository string
	ID         int64
	Attempt    int
}

// ErrKeys says that the keys of the issuer cannot be read, so that no token can be checked for now.
var ErrKeys = errors.New("the keys of the issuer cannot be read")

// RunVerifier validates a bearer token and returns the run it was issued for.
type RunVerifier interface {
	VerifyRun(ctx context.Context, token string) (Run, error)
}

// Config carries what the intake handlers read from the server.
type Config struct {
	G              *guard.Guard
	Hub            core.Hub
	Store          model.Store
	LocalStore     model.Store
	Follow         func(repo string) bool
	OIDC           RunVerifier
	LocalRuns      bool
	WebhookSecret  []byte
	Auth           *auth.Auth
	TrustedProxies []netip.Prefix
	Repos          httpx.Allowlist
	Limiter        *httpx.Limiter
	Metrics        *obs.Metrics
	Deliveries     state.Deliveries
	Health         *hookhealth.Tracker
	Cache          *memo.Set
	Heard          func(h github.Hook)
	Log            *slog.Logger
	Now            func() time.Time
}

type deps struct {
	Hub        core.Hub
	Store      model.Store
	LocalStore model.Store
	Follow     func(repo string) bool
}

type opt struct {
	OIDC           RunVerifier
	LocalRuns      bool
	WebhookSecret  []byte
	Auth           *auth.Auth
	TrustedProxies []netip.Prefix
}

// Handlers serve the ingest and webhook endpoints.
type Handlers struct {
	G          *guard.Guard
	deps       deps
	opt        opt
	repos      httpx.Allowlist
	limiter    *httpx.Limiter
	metrics    *obs.Metrics
	deliveries state.Deliveries
	health     *hookhealth.Tracker
	cache      *memo.Set
	heard      func(h github.Hook)
	log        *slog.Logger
	now        func() time.Time
}

// New builds the intake handlers.
func New(c Config) *Handlers {
	return &Handlers{
		G:          c.G,
		deps:       deps{Hub: c.Hub, Store: c.Store, LocalStore: c.LocalStore, Follow: c.Follow},
		opt:        opt{OIDC: c.OIDC, LocalRuns: c.LocalRuns, WebhookSecret: c.WebhookSecret, Auth: c.Auth, TrustedProxies: c.TrustedProxies},
		repos:      c.Repos,
		limiter:    c.Limiter,
		metrics:    c.Metrics,
		deliveries: c.Deliveries,
		health:     c.Health,
		cache:      c.Cache,
		heard:      c.Heard,
		log:        c.Log,
		now:        c.Now,
	}
}

// Mount registers the webhook and ingest routes.
func (s *Handlers) Mount(mux httpx.Router) {
	mux.HandleFunc("POST /api/webhook", s.Webhook)
	mux.HandleFunc("POST /api/ingest", s.Ingest)
	mux.HandleFunc("POST /api/ingest/tests", s.IngestTests)
}

// RefuseRun answers for a token that names no run and writes the reason: a job tries again after a 503, which stands for keys that cannot be read, and not after a 401.
func RefuseRun(g *guard.Guard, w http.ResponseWriter, r *http.Request, action string, err error) {
	if errors.Is(err, ErrKeys) {
		g.Denied(r, "anonymous", action, "", "reason=issuer_unreachable")
		w.Header().Set("Retry-After", "10")
		httpx.WriteProblem(w, r, http.StatusServiceUnavailable, "the server cannot read the keys that GitHub signs the tokens of jobs with")
		return
	}
	g.Denied(r, "anonymous", action, "", "reason=invalid_oidc_token")
	httpx.WriteProblem(w, r, http.StatusUnauthorized, "invalid token")
}
