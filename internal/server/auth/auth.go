package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/outbound"
	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/server/auditlog"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/server/secrets"
)

// Cookie names and the lifetimes the session and repository-read caches rely on.
const (
	SessionCookie  = "mitoshi_session"
	OAuthCookie    = "mitoshi_oauth"
	SessionTTL     = 12 * time.Hour
	oauthTTL       = 10 * time.Minute
	ReadCacheTTL   = 60 * time.Second
	readErrorTTL   = 5 * time.Second
	maxReadCache   = 10000
	maxReaders     = 256
	readerTTL      = 10 * time.Minute
	RotateGrace    = 2 * time.Minute
	deprovisionTTL = 30 * 24 * time.Hour
)

// Auth runs the GitHub OAuth web flow; sessions, pending sign-ins and links live in State, in memory unless a shared store is set.
// AppReader reads as the GitHub App, only for what a binding opens to people without a GitHub account; nil refuses all of it.
type Auth struct {
	Keys         *secrets.Ring
	ClientID     string
	ClientSecret *secrets.Value
	PublicURL    string
	WebBase      string
	Scope        string
	HTTP         *http.Client
	Now          func() time.Time
	NewClient    func(token string) core.RepoReader
	AppReader    func(ctx context.Context) (core.RepoReader, error)
	Secure       bool
	IDP          IdentityProvider
	IDPs         map[string]IdentityProvider
	Providers    []ProviderInfo
	Bindings     *rbac.BindingStore
	Directory    GrantSource
	Implicit     func(login string) []rbac.Grant
	Device       *DeviceFlow
	Membership   MembershipSource
	RefreshEvery time.Duration
	StaticLinks  map[string]string
	SessionTTL   time.Duration
	IdleTimeout  time.Duration
	State        *state.Stores
	Log          *slog.Logger
	OnLoginEnded func(login string)

	refreshMu sync.Mutex
	mu        sync.Mutex
	once      sync.Once
	reads     map[string]readEntry
	readers   map[string]readerEntry
}

// Handlers serves the login, callback, link, logout and device endpoints and resolves the live session of a request.
type Handlers struct {
	Auth           *Auth
	Audit          *auditlog.Writer
	Log            *slog.Logger
	Limiter        *httpx.Limiter
	TrustedProxies []netip.Prefix
}

// Session is one signed-in person: the identity, the token and the grants a request is authorized with.
type Session struct {
	sid    string
	login  string
	token  string
	sub    string
	email  string
	groups []string
	claims map[string]string
	linked bool
	cap    time.Time
	exp    time.Time

	provider  string
	grants    []rbac.Grant
	orgs      []string
	teams     []string
	since     time.Time
	refreshed time.Time
	seen      time.Time
	gen       uint64
	retryAt   time.Time
	api       *TokenIdentity

	issuer   string
	acr      string
	amr      []string
	authAt   time.Time
	idpSID   string
	hint     string
	attached bool
}

// IdentityProvider is the single sign-in port the OAuth flow drives; the root adapts the OpenID Connect client to it.
// LogoutURL is empty when a sign-out stays in Mitoshi; VerifyLogout checks a token that the provider sent to end a session.
type IdentityProvider interface {
	AuthorizeURL(ctx context.Context, state, nonce, verifier string) (string, error)
	Exchange(ctx context.Context, code, verifier, nonce string) (Identity, error)
	Level() Level
	LogoutURL(ctx context.Context, hint string) (string, error)
	VerifyLogout(ctx context.Context, token string) (LogoutNotice, error)
}

// Identity is the verified result of an identity provider sign-in; SID is the session at the provider and Token the ID token itself.
// Issuer and Subject together name one person; a subject alone is unique only at its issuer.
type Identity struct {
	Issuer   string
	Subject  string
	Email    string
	Groups   []string
	Claims   map[string]string
	AuthTime time.Time
	ACR      string
	AMR      []string
	SID      string
	Token    string
}

const (
	pathHome = "/"
	pathLink = "/auth/link"
)

const (
	maxIDPAge  = 12 * time.Hour
	kindGitHub = "github"
	kindIDP    = "idp"
	kindLink   = "link"
)

type pendingAuth struct {
	kind     string
	verifier string
	nonce    string
	sid      string
	provider string
	exp      time.Time
}

type readerEntry struct {
	r   core.RepoReader
	exp time.Time
}

func (a *Auth) readerFor(token string) core.RepoReader {
	sum := sha256.Sum256([]byte(token))
	id := hex.EncodeToString(sum[:])
	now := a.now()
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.readers == nil {
		a.readers = map[string]readerEntry{}
	}
	if e, ok := a.readers[id]; ok && now.Before(e.exp) {
		return e.r
	}
	if len(a.readers) >= maxReaders {
		clear(a.readers)
	}
	r := a.NewClient(token)
	a.readers[id] = readerEntry{r: r, exp: now.Add(readerTTL)}
	return r
}

func (p pendingAuth) loginState() state.LoginState {
	return state.LoginState{Kind: p.kind, Verifier: p.verifier, Nonce: p.nonce, SID: p.sid, Provider: p.provider}
}

func pendingOf(l state.LoginState) pendingAuth {
	return pendingAuth{kind: l.Kind, verifier: l.Verifier, nonce: l.Nonce, sid: l.SID, provider: l.Provider}
}

type readEntry struct {
	ok   bool
	meta RepoMeta
	exp  time.Time
}

// RepoMeta holds the repository attributes GitHub reports to the user's own token.
type RepoMeta struct {
	Owner      string
	Name       string
	Topics     []string
	Visibility string
	Complete   bool
}

func (a *Auth) now() time.Time {
	if a.Now != nil {
		return a.Now()
	}
	return time.Now()
}

// Init prepares the shared state stores; it is safe to call more than once.
func (a *Auth) Init() {
	a.once.Do(func() {
		a.mu.Lock()
		a.reads = map[string]readEntry{}
		if a.State == nil {
			a.State = state.NewMemory()
		}
		a.mu.Unlock()
		a.State.Notify.Subscribe(state.TopicPermissions, a.purgeNotified)
	})
}

func (a *Auth) logger() *slog.Logger {
	if a.Log != nil {
		return a.Log
	}
	return slog.New(slog.NewJSONHandler(core.Discard{}, nil))
}

func (a *Auth) stateCtx(parent context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(parent), core.StateTimeout)
}

func signature(key, payload []byte) []byte {
	m := hmac.New(sha256.New, key)
	m.Write(payload)
	return m.Sum(nil)
}

func (a *Auth) sign(payload string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(payload)) + "." + base64.RawURLEncoding.EncodeToString(signature(a.Keys.Keys()[0], []byte(payload)))
}

// Unsign returns the payload of a signed cookie value, or false when no key of the ring made the signature.
func (a *Auth) Unsign(value string) (string, bool) {
	p, s, ok := strings.Cut(value, ".")
	if !ok {
		return "", false
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(p)
	if err != nil {
		return "", false
	}
	got, err := base64.RawURLEncoding.Strict().DecodeString(s)
	if err != nil {
		return "", false
	}
	ok = slices.ContainsFunc(a.Keys.Keys(), func(key []byte) bool { return hmac.Equal(got, signature(key, raw)) })
	if !ok {
		return "", false
	}
	return string(raw), true
}

func (a *Auth) ttl() time.Duration {
	if a.SessionTTL > 0 {
		return a.SessionTTL
	}
	return SessionTTL
}

func (a *Auth) cookie(base, value string, ttl time.Duration) *http.Cookie {
	return &http.Cookie{
		Name: httpx.CookieName(base, a.Secure), Value: value, Path: "/", HttpOnly: true, Secure: a.Secure,
		SameSite: http.SameSiteLaxMode, MaxAge: int(ttl.Seconds()),
	}
}

func (a *Auth) expired(base string) *http.Cookie { return a.cookie(base, "", -time.Second) }

func (a *Auth) clearSession(w http.ResponseWriter, r *http.Request) {
	gone := a.expired(SessionCookie)
	http.SetCookie(w, gone)
	if a.Secure && len(r.CookiesNamed(SessionCookie)) > 0 {
		gone.Name = SessionCookie
		http.SetCookie(w, gone)
	}
}

// HasSessionCookie reports whether the request carries a session cookie under a name that can count, valid or not.
func (a *Auth) HasSessionCookie(r *http.Request) bool {
	_, err := r.Cookie(httpx.CookieName(SessionCookie, a.Secure))
	return err == nil || len(r.CookiesNamed(SessionCookie)) > 0
}

func (a *Auth) shown(r *http.Request) httpx.ShownCookie {
	if c, ok := httpx.CookieOf(r, SessionCookie, a.Secure); ok {
		return c
	}
	return httpx.ShownCookie{Value: httpx.Bearer(r)}
}

// SessionValue is what the request shows for its session: the cookie, else the bearer token.
func (a *Auth) SessionValue(r *http.Request) string { return a.shown(r).Value }

type ticket struct {
	sid   string
	until time.Time
	plain bool
}

func (a *Auth) ticketOf(r *http.Request) (ticket, bool) {
	c := a.shown(r)
	payload, ok := a.Unsign(c.Value)
	if !ok {
		return ticket{}, false
	}
	sid, until, ok := strings.Cut(payload, "|")
	exp, err := strconv.ParseInt(until, 10, 64)
	if !ok || err != nil || !c.Covers(sid) {
		return ticket{}, false
	}
	return ticket{sid, time.Unix(exp, 0), c.Plain}, true
}

func (a *Auth) requestSID(r *http.Request) string {
	t, _ := a.ticketOf(r)
	return t.sid
}

func (a *Auth) session(r *http.Request) (*Session, bool) {
	t, ok := a.ticketOf(r)
	if !ok || !a.now().Before(t.until) {
		return nil, false
	}
	a.Init()
	ctx, cancel := a.stateCtx(r.Context())
	defer cancel()
	now := a.now()
	s, ok := a.load(ctx, t.sid)
	if !ok {
		return nil, false
	}
	if a.IdleTimeout > 0 && !now.Before(s.seen.Add(a.IdleTimeout)) {
		_, _, _ = a.State.Sessions.Delete(ctx, s.sid)
		return nil, false
	}
	s.seen = now
	if err := a.State.Sessions.Touch(ctx, s.sid, now); err != nil {
		a.logger().Warn("session touch failed", "err", err.Error())
	}
	return s, true
}

func (a *Auth) load(ctx context.Context, sid string) (*Session, bool) {
	rec, ok, err := a.State.Sessions.Get(ctx, sid, a.now())
	if err != nil {
		a.logger().Warn("session read failed", "err", err.Error())
		return nil, false
	}
	if !ok {
		return nil, false
	}
	s, err := sessionOf(rec)
	if err != nil {
		a.logger().Warn("session unreadable", "err", err.Error())
		return nil, false
	}
	if why := a.outgrown(s); why != "" {
		a.logger().Info("session ended by the rules of its provider", "provider", s.provider, "reason", why)
		_, _, _ = a.State.Sessions.Delete(ctx, s.sid)
		return nil, false
	}
	return s, true
}

func (a *Auth) outgrown(s *Session) string {
	if s.sub == "" {
		return ""
	}
	idp, ok := a.idpOf(s.provider)
	if !ok {
		return reasonNoProvider
	}
	level := idp.Level()
	if !level.Holds(s.acr, s.amr) {
		return ReasonLevel
	}
	if !s.authAt.IsZero() && level.Stale(s.authAt, a.now()) {
		return ReasonTooOld
	}
	return ""
}

func (a *Auth) putSession(ctx context.Context, s *Session) (string, time.Time, error) {
	s.sid = httpx.CookieToken(24, a.Secure)
	return a.persist(ctx, s)
}

func (a *Auth) persist(ctx context.Context, s *Session) (string, time.Time, error) {
	a.Init()
	ctx, cancel := a.stateCtx(ctx)
	defer cancel()
	now := a.now()
	if s.exp.IsZero() {
		s.exp = now.Add(a.ttl())
	}
	s.seen = now
	if s.since.IsZero() {
		s.since = now
	}
	s.refreshed = now
	if a.Bindings != nil {
		s.gen = a.grantGen()
	}
	rec, err := s.record()
	if err != nil {
		return "", time.Time{}, err
	}
	if err := a.State.Sessions.Put(ctx, rec); err != nil {
		return "", time.Time{}, err
	}
	return s.sid + "|" + strconv.FormatInt(s.exp.Unix(), 10), s.exp, nil
}

func (a *Auth) setSessionCookie(w http.ResponseWriter, value string, exp time.Time) {
	http.SetCookie(w, a.cookie(SessionCookie, a.sign(value), exp.Sub(a.now())))
}

func (a *Auth) dropSession(r *http.Request) (actor, login string) {
	sid := a.requestSID(r)
	if sid == "" {
		return "", ""
	}
	a.Init()
	ctx, cancel := a.stateCtx(r.Context())
	defer cancel()
	gone, ok, err := a.State.Sessions.Delete(ctx, sid)
	if err != nil {
		a.logger().Warn("session delete failed", "err", err.Error())
		return "", ""
	}
	if !ok {
		return "", ""
	}
	return ActorOf(User{Login: gone.Login, Sub: gone.Sub}), gone.Login
}

// User identifies a logged-in person and carries the token of their own session.
type User struct {
	Login         string
	Sub           string
	Email         string
	Groups        []string
	Claims        map[string]string
	Grants        []rbac.Grant
	Service       bool
	WithoutGitHub bool
	token         string
}

// Authorizer decides whether a user may read a repository; OIDC, RBAC or ABAC plug in here.
type Authorizer interface {
	CanRead(ctx context.Context, user User, repo string) (bool, error)
}

// CanRead checks the repository with the user's own token and caches the answer for 60 s.
func (a *Auth) CanRead(ctx context.Context, u User, repo string) (bool, error) {
	_, ok := a.RepoInfo(ctx, u, repo)
	return ok, nil
}

// RepoInfo reads the repository with the user's own token; ok is false when GitHub refuses it. Cached for 60 s.
func (a *Auth) RepoInfo(ctx context.Context, u User, repo string) (RepoMeta, bool) {
	if u.Login == "" {
		return RepoMeta{}, false
	}
	return a.repoInfo(ctx, u.Login+"\x00"+strings.ToLower(repo), repo, false, func() (core.RepoReader, error) { return a.readerFor(u.token), nil })
}

func (a *Auth) repoInfo(ctx context.Context, key, repo string, sameName bool, reader func() (core.RepoReader, error)) (RepoMeta, bool) {
	a.Init()
	a.mu.Lock()
	now := a.now()
	if e, ok := a.reads[key]; ok && now.Before(e.exp) {
		a.mu.Unlock()
		return e.meta, e.ok
	}
	a.mu.Unlock()
	if ahead.Miss(ctx) {
		return RepoMeta{}, false
	}
	var out struct {
		FullName   string    `json:"full_name"`
		Private    *bool     `json:"private"`
		Visibility string    `json:"visibility"`
		Topics     *[]string `json:"topics"`
	}
	r, err := reader()
	if err == nil {
		err = r.GetJSON(ctx, "/repos/"+repo, &out)
	}
	ok := err == nil && (!sameName || strings.EqualFold(out.FullName, repo))
	owner, name, _ := strings.Cut(repo, "/")
	meta := RepoMeta{Owner: strings.ToLower(owner), Name: name}
	if ok {
		meta.Visibility = strings.ToLower(out.Visibility)
		if meta.Visibility == "" && out.Private != nil {
			meta.Visibility = map[bool]string{true: "private", false: "public"}[*out.Private]
		}
		if out.Topics != nil {
			meta.Topics = *out.Topics
		}
		meta.Complete = meta.Visibility != "" && out.Topics != nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.reads) >= maxReadCache {
		clear(a.reads)
	}
	ttl := ReadCacheTTL
	if transientReadError(err) {
		ttl = readErrorTTL
	}
	a.reads[key] = readEntry{ok: ok, meta: meta, exp: now.Add(ttl)}
	return meta, ok
}

func transientReadError(err error) bool {
	if err == nil {
		return false
	}
	var api *github.APIError
	if errors.As(err, &api) {
		return api.Status >= http.StatusInternalServerError || api.Status == http.StatusTooManyRequests
	}
	return true
}

// PurgeUser forgets the cached repository permissions of one user on every replica.
func (a *Auth) PurgeUser(login string) {
	a.Init()
	a.purgeNotified(login)
	a.State.Notify.Publish(state.TopicPermissions, login)
}

// PurgeAll forgets every cached repository permission on every replica.
func (a *Auth) PurgeAll() {
	a.Init()
	a.purgeNotified(state.AllIDs)
	a.State.Notify.Publish(state.TopicPermissions, state.AllIDs)
}

// CachedReads counts the cached repository reads whose key starts with prefix.
func (a *Auth) CachedReads(prefix string) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	n := 0
	for k := range a.reads {
		if strings.HasPrefix(k, prefix) {
			n++
		}
	}
	return n
}

func (a *Auth) purgeNotified(login string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if login == state.AllIDs {
		clear(a.reads)
		return
	}
	for k := range a.reads {
		if strings.HasPrefix(k, login+"\x00") {
			delete(a.reads, k)
		}
	}
}

func (a *Auth) startFlow(ctx context.Context, w http.ResponseWriter, p pendingAuth) (st string, out pendingAuth, err error) {
	a.Init()
	st = httpx.RandomToken(24)
	now := a.now()
	p.verifier = httpx.RandomToken(48)
	p.exp = now.Add(oauthTTL)
	sctx, cancel := a.stateCtx(ctx)
	defer cancel()
	if err := a.State.Logins.Put(sctx, st, p.loginState(), p.exp); err != nil {
		return "", pendingAuth{}, err
	}
	http.SetCookie(w, a.cookie(OAuthCookie, a.sign(st+"|"+strconv.FormatInt(p.exp.Unix(), 10)), oauthTTL))
	return st, p, nil
}

func (a *Auth) githubURL(state, verifier, callback string) string {
	q := url.Values{}
	q.Set("client_id", a.ClientID)
	q.Set("redirect_uri", strings.TrimRight(a.PublicURL, "/")+callback)
	q.Set("state", state)
	q.Set("code_challenge", PKCEChallenge(verifier))
	q.Set("code_challenge_method", "S256")
	if a.Scope != "" {
		q.Set("scope", a.Scope)
	}
	return strings.TrimRight(a.WebBase, "/") + "/login/oauth/authorize?" + q.Encode()
}

func (a *Auth) begin(ctx context.Context, w http.ResponseWriter) (string, error) {
	state, p, err := a.startFlow(ctx, w, pendingAuth{kind: kindGitHub})
	if err != nil {
		return "", err
	}
	return a.githubURL(state, p.verifier, "/auth/callback"), nil
}

func (a *Auth) beginIDP(ctx context.Context, w http.ResponseWriter, idp IdentityProvider, id string) (string, error) {
	state, p, err := a.startFlow(ctx, w, pendingAuth{kind: kindIDP, nonce: httpx.RandomToken(24), provider: id})
	if err != nil {
		return "", err
	}
	return idp.AuthorizeURL(ctx, state, p.nonce, p.verifier)
}

var (
	errNoAccess = errors.New("no access binding matches")
	errOAuth    = errors.New("oauth failed")
)

func (a *Auth) takePending(w http.ResponseWriter, r *http.Request, kind string) (pendingAuth, url.Values, error) {
	gone := &Refusal{Code: ReasonState}
	c, err := r.Cookie(httpx.CookieName(OAuthCookie, a.Secure))
	if err != nil {
		return pendingAuth{}, nil, gone
	}
	payload, ok := a.Unsign(c.Value)
	if !ok {
		return pendingAuth{}, nil, gone
	}
	state, expStr, _ := strings.Cut(payload, "|")
	exp, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil || !a.now().Before(time.Unix(exp, 0)) {
		return pendingAuth{}, nil, gone
	}
	q := r.URL.Query()
	if q.Get("state") == "" || !hmac.Equal([]byte(q.Get("state")), []byte(state)) {
		return pendingAuth{}, nil, gone
	}
	a.Init()
	sctx, cancel := a.stateCtx(r.Context())
	defer cancel()
	ls, ok, err := a.State.Logins.Take(sctx, state, a.now())
	if err != nil {
		a.logger().Warn("login state read failed", "err", err.Error())
		return pendingAuth{}, nil, &Refusal{Code: ReasonStore}
	}
	p := pendingOf(ls)
	if !ok || p.kind != kind {
		return pendingAuth{}, nil, gone
	}
	http.SetCookie(w, a.expired(OAuthCookie))
	if q.Get("code") == "" {
		return pendingAuth{}, nil, denial(kind, q.Get("error"), q.Get("error_description"))
	}
	return p, q, nil
}

func (a *Auth) githubLogin(ctx context.Context, code, verifier, callback string) (login, token string, err error) {
	token, err = a.exchange(ctx, code, verifier, callback)
	if err != nil {
		return "", "", err
	}
	var u struct {
		Login string `json:"login"`
	}
	if err := a.NewClient(token).GetJSON(ctx, "/user", &u); err != nil || u.Login == "" {
		return "", "", &Refusal{Code: ReasonGitHub, Detail: "GitHub did not say who signed in"}
	}
	return u.Login, token, nil
}

func (a *Auth) finish(ctx context.Context, w http.ResponseWriter, r *http.Request) (string, error) {
	p, q, err := a.takePending(w, r, kindGitHub)
	if err != nil {
		return "", err
	}
	login, token, err := a.githubLogin(ctx, q.Get("code"), p.verifier, "/auth/callback")
	if err != nil {
		return "", err
	}
	s := &Session{login: login, token: token, linked: true, provider: GitHubProvider}
	if err := a.admit(ctx, s); err != nil {
		return login, err
	}
	value, exp, err := a.putSession(ctx, s)
	if err != nil {
		a.logger().Warn("session not stored", "err", err.Error())
		return login, &Refusal{Code: ReasonStore}
	}
	a.setSessionCookie(w, value, exp)
	return login, nil
}

func (a *Auth) admit(ctx context.Context, s *Session) error {
	if a.Bindings == nil {
		if a.Implicit != nil {
			s.grants = a.Implicit(s.login)
		}
		return nil
	}
	if err := a.loadMembership(ctx, s); err != nil {
		return &Refusal{Code: ReasonGitHub, Detail: "the organizations and teams could not be read"}
	}
	s.grants = a.resolveGrants(ctx, s)
	if len(s.grants) == 0 {
		return errNoAccess
	}
	return nil
}

type arrival struct {
	who, next string
	access    string
}

func (a *Auth) finishIDP(ctx context.Context, w http.ResponseWriter, r *http.Request, idp IdentityProvider, id string) (arrival, error) {
	p, q, err := a.takePending(w, r, kindIDP)
	if err != nil {
		return arrival{}, err
	}
	if p.provider != id {
		return arrival{}, &Refusal{Code: ReasonState}
	}
	ident, err := idp.Exchange(ctx, q.Get("code"), p.verifier, p.nonce)
	if err != nil {
		return arrival{}, err
	}
	now, level := a.now(), idp.Level()
	if err := level.Check(ident, now); err != nil {
		return arrival{}, err
	}
	if a.isRevoked(ctx, ident.Subject, ident.Email) {
		return arrival{}, &Refusal{Code: ReasonBlocked}
	}
	in := arrival{who: ident.Subject, next: pathLink}
	s := &Session{
		sub: ident.Subject, email: ident.Email, groups: ident.Groups, claims: ident.Claims, provider: id,
		cap: minTime(now.Add(a.ttl()), ident.AuthTime.Add(level.Life())), exp: now.Add(oauthTTL), issuer: ident.Issuer,
		acr: ident.ACR, amr: ident.AMR, authAt: ident.AuthTime, idpSID: ident.SID, hint: hintOf(ident.Token), attached: true,
	}
	if a.Bindings != nil {
		if s.grants = a.resolveGrants(ctx, s); len(s.grants) == 0 && !a.Bindings.NeedsGitHub(id) {
			return in, &noAccess{groups: len(ident.Groups)}
		}
	}
	s.settle(&in)
	value, exp, err := a.putSession(ctx, s)
	if err != nil {
		a.logger().Warn("session not stored", "err", err.Error())
		return in, &Refusal{Code: ReasonStore}
	}
	a.setSessionCookie(w, value, exp)
	return in, nil
}

func minTime(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

func (a *Auth) isRevoked(ctx context.Context, subjects ...string) bool {
	a.Init()
	sctx, cancel := a.stateCtx(ctx)
	defer cancel()
	hit, err := a.State.Revocations.Revoked(sctx, subjects, a.now())
	if err != nil {
		a.logger().Warn("revocation check failed", "err", err.Error())
		return true
	}
	return hit
}

func noSignInToLink() error {
	return &Refusal{Code: ReasonState, Detail: "no sign-in of this browser waits for a GitHub account"}
}

func (a *Auth) beginLink(ctx context.Context, w http.ResponseWriter, r *http.Request) (string, error) {
	sess, ok := a.session(r)
	if !ok || !sess.waitsForLink() {
		return "", noSignInToLink()
	}
	st, p, err := a.startFlow(ctx, w, pendingAuth{kind: kindLink, sid: sess.sid})
	if err != nil {
		a.logger().Warn("login state not stored", "err", err.Error())
		return "", &Refusal{Code: ReasonStore}
	}
	target := a.githubURL(st, p.verifier, "/auth/link/callback")
	if r.URL.Query().Get("account") == "choose" {
		target += "&prompt=select_account"
	}
	return target, nil
}

func (s *Session) waitsForLink() bool { return s.sub != "" && s.issuer != "" && !s.linked }

type linking struct{ sub, login, provider string }

func (a *Auth) finishLink(ctx context.Context, w http.ResponseWriter, r *http.Request) (linking, error) {
	sess, ok := a.session(r)
	if !ok || !sess.waitsForLink() {
		return linking{}, noSignInToLink()
	}
	who := linking{sub: sess.sub, provider: sess.provider}
	p, q, err := a.takePending(w, r, kindLink)
	if err != nil {
		return who, err
	}
	if p.sid != sess.sid {
		return who, &Refusal{Code: ReasonState, Detail: "the GitHub account was asked for by another sign-in"}
	}
	login, token, err := a.githubLogin(ctx, q.Get("code"), p.verifier, "/auth/link/callback")
	if err != nil {
		return who, err
	}
	who.login = login
	if err := a.mayLink(ctx, sess, login); err != nil {
		return who, err
	}
	linked := &Session{
		login: login, token: token, sub: sess.sub, email: sess.email, groups: sess.groups,
		claims: sess.claims, linked: true, cap: sess.cap, exp: sess.cap, provider: sess.provider, issuer: sess.issuer,
		acr: sess.acr, amr: sess.amr, authAt: sess.authAt, idpSID: sess.idpSID, hint: sess.hint, attached: sess.attached,
	}
	if err := a.admit(ctx, linked); err != nil {
		return who, err
	}
	if err := a.bindLink(ctx, state.Link{Issuer: sess.issuer, Subject: sess.sub, Login: login, Since: a.now()}); err != nil {
		return who, err
	}
	value, exp, err := a.putSession(ctx, linked)
	if err != nil {
		a.logger().Warn("session not stored", "err", err.Error())
		return who, &Refusal{Code: ReasonStore}
	}
	sctx, cancel := a.stateCtx(ctx)
	defer cancel()
	_, _, _ = a.State.Sessions.Delete(sctx, sess.sid)
	a.setSessionCookie(w, value, exp)
	return who, nil
}

func (a *Auth) mayLink(ctx context.Context, sess *Session, login string) error {
	if a.isRevoked(ctx, sess.sub, sess.email) {
		return &Refusal{Code: ReasonBlocked}
	}
	for _, key := range []string{strings.ToLower(sess.sub), sess.email} {
		if want, ok := a.StaticLinks[key]; ok && key != "" && want != strings.ToLower(login) {
			return &Refusal{Code: ReasonPinned, Detail: "the policy file names another GitHub account for this person"}
		}
	}
	return nil
}

func (a *Auth) bindLink(ctx context.Context, l state.Link) error {
	sctx, cancel := a.stateCtx(ctx)
	defer cancel()
	err := a.State.Links.Bind(sctx, l)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, state.ErrLoginTaken):
		return &Refusal{Code: ReasonTaken, Detail: "another identity is linked to this GitHub account"}
	case errors.Is(err, state.ErrSubjectLinked):
		return &Refusal{Code: ReasonOther, Detail: "this identity is linked to another GitHub account"}
	}
	a.logger().Warn("identity link not stored", "err", err.Error())
	return &Refusal{Code: ReasonStore}
}

// RevokeSubject drops every session of an IDP user (by subject or email), blocks their sign-in for ten minutes and forgets their cached permissions.
func (a *Auth) RevokeSubject(id string) int {
	n, _ := a.revokeSubject(id, oauthTTL)
	return n
}

// ReinstateSubject lifts the sign-in block a deprovision left on id.
func (a *Auth) ReinstateSubject(id string) {
	a.Init()
	id = strings.ToLower(strings.TrimSpace(id))
	if id == "" {
		return
	}
	ctx, cancel := a.stateCtx(context.Background())
	defer cancel()
	if err := a.State.Revocations.Clear(ctx, id); err != nil {
		a.logger().Warn("revocation not cleared", "err", err.Error())
	}
}

// DeprovisionSubject is RevokeSubject for an identity provider deprovision call: the sign-in stays blocked for 30 days, even when the person had no live session.
func (a *Auth) DeprovisionSubject(id string) int {
	n, _ := a.revokeSubject(id, deprovisionTTL)
	return n
}

// DeprovisionIdentity is DeprovisionSubject that also returns the identity provider subjects of the ended sessions, which the caller keeps to lift the block later.
func (a *Auth) DeprovisionIdentity(id string) (int, []string) {
	return a.revokeSubject(id, deprovisionTTL)
}

func (a *Auth) revokeSubject(id string, block time.Duration) (int, []string) {
	a.Init()
	id = strings.ToLower(strings.TrimSpace(id))
	if id == "" {
		return 0, nil
	}
	ctx, cancel := a.stateCtx(context.Background())
	defer cancel()
	until := a.now().Add(block)
	if err := a.State.Revocations.Revoke(ctx, id, until); err != nil {
		a.logger().Warn("revocation not stored", "err", err.Error())
	}
	gone, err := a.State.Sessions.DeleteBy(ctx, state.Selector{Subject: id})
	if err != nil {
		a.logger().Warn("sessions not revoked", "err", err.Error())
	}
	var subs []string
	for _, s := range gone {
		a.loginEnded(s.Login)
		if s.Sub != "" {
			_ = a.State.Revocations.Revoke(ctx, s.Sub, until)
			subs = append(subs, strings.ToLower(s.Sub))
		}
		if s.Login != "" {
			a.PurgeUser(s.Login)
		}
	}
	return len(gone), subs
}

func (a *Auth) exchange(ctx context.Context, code, verifier, callback string) (string, error) {
	form := url.Values{}
	form.Set("client_id", a.ClientID)
	form.Set("client_secret", a.ClientSecret.Get())
	form.Set("code", code)
	form.Set("redirect_uri", strings.TrimRight(a.PublicURL, "/")+callback)
	form.Set("code_verifier", verifier)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(a.WebBase, "/")+"/login/oauth/access_token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	hc := a.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 10 * time.Second, CheckRedirect: outbound.NoRedirect}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return "", &Refusal{Code: ReasonGitHub, Detail: "GitHub could not be reached"}
	}
	defer func() { _ = resp.Body.Close() }()
	var out struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil {
		return "", &Refusal{Code: ReasonGitHub, Detail: fmt.Sprintf("GitHub answered %d without a token", resp.StatusCode)}
	}
	if resp.StatusCode != http.StatusOK || out.Error != "" || out.AccessToken == "" {
		return "", &Refusal{Code: ReasonGitHub, Detail: fmt.Sprintf("GitHub answered %d %s", resp.StatusCode, ErrorWord(out.Error))}
	}
	return out.AccessToken, nil
}

// HasIDP reports whether any identity provider is configured.
func (a *Auth) HasIDP() bool { return a.IDP != nil || len(a.IDPs) > 0 }

func (a *Auth) idpOf(id string) (IdentityProvider, bool) {
	if id == LegacyIDPID && a.IDP != nil {
		return a.IDP, true
	}
	idp, ok := a.IDPs[id]
	return idp, ok
}

// GitHubLoginAllowed reports whether GitHub sign-in is on offer.
func (a *Auth) GitHubLoginAllowed() bool {
	if a.IDP != nil {
		return false
	}
	if len(a.Providers) == 0 {
		return true
	}
	return slices.ContainsFunc(a.Providers, func(p ProviderInfo) bool { return p.ID == GitHubProvider })
}

func (a *Auth) defaultProvider() string {
	switch {
	case a.IDP != nil:
		return LegacyIDPID
	case len(a.Providers) == 1:
		return a.Providers[0].ID
	case len(a.Providers) == 0:
		return GitHubProvider
	}
	return ""
}

func wantsHTML(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept"), "text/html")
}

// Login starts the sign-in of the requested provider.
func (h *Handlers) Login(w http.ResponseWriter, r *http.Request) {
	a := h.Auth
	id := r.PathValue("provider")
	if id == "" {
		id = a.defaultProvider()
	}
	if id == "" {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}
	if idp, ok := a.idpOf(id); ok {
		target, err := a.beginIDP(r.Context(), w, idp, id)
		if err != nil {
			h.Log.Warn("sign-in not started", "provider", id, "err", err.Error())
			if wantsHTML(r) {
				h.toLogin(w, r, "login_failed", ReasonOf(err), id)
				return
			}
			httpx.WriteProblem(w, r, http.StatusBadGateway, "identity provider unavailable")
			return
		}
		http.Redirect(w, r, target, http.StatusFound)
		return
	}
	if id == GitHubProvider && a.GitHubLoginAllowed() {
		target, err := a.begin(r.Context(), w)
		if err != nil {
			h.Log.Warn("login state not stored", "err", err.Error())
			httpx.WriteProblem(w, r, http.StatusServiceUnavailable, "sign-in unavailable")
			return
		}
		http.Redirect(w, r, target, http.StatusFound)
		return
	}
	httpx.WriteProblem(w, r, http.StatusNotFound, "unknown provider")
}

func (h *Handlers) loginFailed(w http.ResponseWriter, r *http.Request, who, provider string, err error) {
	code, status, detail, action, why := "login_failed", http.StatusBadRequest, "login failed", "login.failed", ReasonOf(err)
	if errors.Is(err, errNoAccess) {
		code, status, detail, action, why = "no_access", http.StatusForbidden, "no access binding matches this account", "login.denied", ""
	}
	if who == "" || action == "login.failed" {
		who = "anonymous"
	}
	h.Log.Warn("sign-in refused", "provider", provider, "err", err.Error(), "request_id", w.Header().Get(httpx.RequestIDHeader))
	h.Audit.Audit(r.Context(), who, action, "", signInDetail(provider, why))
	if wantsHTML(r) {
		h.toLogin(w, r, code, why, provider)
		return
	}
	httpx.WriteProblem(w, r, status, detail)
}

func signInDetail(provider, reason string) string {
	if reason == "" {
		return "provider=" + provider
	}
	return "provider=" + provider + " reason=" + reason
}

func (h *Handlers) toLogin(w http.ResponseWriter, r *http.Request, code, reason, provider string) {
	q := "error=" + code
	for _, p := range [][2]string{{"reason", reason}, {"provider", provider}, {"request", w.Header().Get(httpx.RequestIDHeader)}} {
		if p[1] != "" {
			q += "&" + p[0] + "=" + url.QueryEscape(p[1])
		}
	}
	http.Redirect(w, r, "/login?"+q, http.StatusSeeOther)
}

// Callback finishes a sign-in and stores the session.
func (h *Handlers) Callback(w http.ResponseWriter, r *http.Request) {
	a := h.Auth
	id := r.PathValue("provider")
	if id == "" && a.IDP != nil {
		id = LegacyIDPID
	}
	idp, viaIDP := a.idpOf(id)
	if id != "" && !viaIDP {
		httpx.WriteProblem(w, r, http.StatusNotFound, "unknown provider")
		return
	}
	in := arrival{next: pathHome}
	var err error
	if viaIDP {
		in, err = a.finishIDP(r.Context(), w, r, idp, id)
	} else {
		id = GitHubProvider
		in.who, err = a.finish(r.Context(), w, r)
	}
	if err != nil {
		h.loginFailed(w, r, in.who, id, err)
		return
	}
	h.Auth.dropSession(r)
	h.Audit.Audit(r.Context(), in.who, "login", "", signInDetail(id, "")+in.access)
	http.Redirect(w, r, in.next, http.StatusSeeOther)
}

// Link starts linking a GitHub account to an identity provider session.
func (h *Handlers) Link(w http.ResponseWriter, r *http.Request) {
	target, err := h.Auth.beginLink(r.Context(), w, r)
	if err != nil {
		h.Log.Warn("account link not started", "err", err.Error(), "request_id", w.Header().Get(httpx.RequestIDHeader))
		if wantsHTML(r) {
			h.toLogin(w, r, "link_refused", ReasonOf(err), "")
			return
		}
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "sign in with the identity provider first")
		return
	}
	http.Redirect(w, r, target, http.StatusFound)
}

func (h *Handlers) linkRefused(w http.ResponseWriter, r *http.Request, who linking, err error) {
	code, detail, why := "link_refused", "account link refused", ReasonOf(err)
	if errors.Is(err, errNoAccess) {
		code, detail, why = "no_access", "no access binding matches this account", reasonNoAccess
	}
	if who.sub == "" {
		who.sub = "anonymous"
	}
	h.Log.Warn("account link refused", "provider", who.provider, "err", err.Error(), "request_id", w.Header().Get(httpx.RequestIDHeader))
	h.Audit.Audit(r.Context(), who.sub, "link.refused", who.login, signInDetail(who.provider, why))
	if wantsHTML(r) {
		h.toLogin(w, r, code, why, who.provider)
		return
	}
	httpx.WriteProblem(w, r, http.StatusForbidden, detail)
}

// LinkCallback finishes linking a GitHub account.
func (h *Handlers) LinkCallback(w http.ResponseWriter, r *http.Request) {
	who, err := h.Auth.finishLink(r.Context(), w, r)
	if err != nil {
		h.linkRefused(w, r, who, err)
		return
	}
	h.Audit.Audit(r.Context(), who.sub, "link", who.login, signInDetail(who.provider, ""))
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// CSRFOK accepts a bearer request or a request whose Origin is the public URL.
func (h *Handlers) CSRFOK(r *http.Request) bool {
	return httpx.Bearer(r) != "" || h.OriginOK(r)
}

// OriginOK reports whether the Origin header is the public URL of the server.
func (h *Handlers) OriginOK(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return false
	}
	want, err := url.Parse(h.Auth.PublicURL)
	if err != nil {
		return false
	}
	return origin == want.Scheme+"://"+want.Host
}
