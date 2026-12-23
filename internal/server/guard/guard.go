// Package guard is the authorization and request-security kernel shared by every handler package.
package guard

import (
	"log/slog"
	"net/netip"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/server/auditlog"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/obs"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/server/secrets"
)

// Config carries what a Guard needs; every field is shared with the root, never copied state.
type Config struct {
	Auth           *auth.Auth
	Sessions       *auth.Handlers
	Authz          auth.Authorizer
	Policy         *rbac.Policy
	Audit          *auditlog.Writer
	Repos          httpx.Allowlist
	RepoPatterns   []string
	TrustedProxies []netip.Prefix
	SecureCookies  bool
	SCIMToken      *secrets.Value
	IngestToken    string
	Tokens         auth.TokenAuthority
	Metrics        *obs.Metrics
	Limiter        *httpx.Limiter
	AuthLimit      *httpx.Limiter
	LogoutLimit    *httpx.Limiter
	DenyLimit      *httpx.Limiter
	Limits         Limits
	Now            func() time.Time
	Log            *slog.Logger
	Page           []byte
	OtherGitHub    bool
}

// Guard decides who may do what and applies the request-security middleware; it embeds the audit writer.
type Guard struct {
	*auditlog.Writer
	cfg      Config
	rotateMu sync.Mutex
	tokenMu  sync.RWMutex
	ingest   string
	csp      string
}

// New builds a Guard from cfg.
func New(cfg Config) *Guard {
	csp := PolicyFor(cfg.Page)
	if cfg.OtherGitHub {
		csp = WithoutPictures(csp)
	}
	return &Guard{Writer: cfg.Audit, cfg: cfg, ingest: cfg.IngestToken, csp: csp}
}
