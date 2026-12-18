package server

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
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	sessionCookie  = "mitoshi_session"
	oauthCookie    = "mitoshi_oauth"
	sessionTTL     = 12 * time.Hour
	oauthTTL       = 10 * time.Minute
	readCacheTTL   = 60 * time.Second
	maxSessions    = 10000
	maxReadCache   = 10000
	maxReaders     = 256
	readerTTL      = 10 * time.Minute
	maxOAuthStates = 1000
	rotateGrace    = 2 * time.Minute
)

// RepoReader reads the GitHub API with one user token; *github.Client satisfies it.
type RepoReader interface {
	GetJSON(ctx context.Context, path string, v any) error
}

// Auth runs the GitHub OAuth web flow and keeps sessions and user tokens in memory.
type Auth struct {
	Key          []byte
	ClientID     string
	ClientSecret string
	PublicURL    string
	WebBase      string
	Scope        string
	HTTP         *http.Client
	Now          func() time.Time
	NewClient    func(token string) RepoReader
	Secure       bool
	IDP          *IDP
	IDPs         map[string]*IDP
	Providers    []ProviderInfo
	Bindings     *BindingStore
	Device       *DeviceFlow
	Membership   MembershipSource
	RefreshEvery time.Duration
	StaticLinks  map[string]string
	SessionTTL   time.Duration
	IdleTimeout  time.Duration

	refreshMu sync.Mutex
	mu        sync.Mutex
	sessions  map[string]*session
	pending   map[string]pendingAuth
	reads     map[string]readEntry
	readers   map[string]readerEntry
	subLogin  map[string]string
	loginSub  map[string]string
	revoked   map[string]time.Time
	rotated   map[string]rotation
}

type rotation struct {
	sid   string
	until time.Time
}

type session struct {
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
	grants    []Grant
	orgs      []string
	teams     []string
	since     time.Time
	refreshed time.Time
	seen      time.Time
	gen       uint64
}

const (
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
	r   RepoReader
	exp time.Time
}

func (a *Auth) readerFor(token string) RepoReader {
	sum := sha256.Sum256([]byte(token))
	id := hex.EncodeToString(sum[:])
	now := a.now()
	a.mu.Lock()
	defer a.mu.Unlock()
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

func (a *Auth) init() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.sessions == nil {
		a.sessions = map[string]*session{}
		a.pending = map[string]pendingAuth{}
		a.reads = map[string]readEntry{}
		a.readers = map[string]readerEntry{}
		a.subLogin = map[string]string{}
		a.loginSub = map[string]string{}
		a.revoked = map[string]time.Time{}
		a.rotated = map[string]rotation{}
	}
}

func (a *Auth) sign(payload string) string {
	m := hmac.New(sha256.New, a.Key)
	m.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString([]byte(payload)) + "." + base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (a *Auth) unsign(value string) (string, bool) {
	p, s, ok := strings.Cut(value, ".")
	if !ok {
		return "", false
	}
	raw, err := base64.RawURLEncoding.DecodeString(p)
	if err != nil {
		return "", false
	}
	got, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return "", false
	}
	m := hmac.New(sha256.New, a.Key)
	m.Write(raw)
	if !hmac.Equal(got, m.Sum(nil)) {
		return "", false
	}
	return string(raw), true
}

func (a *Auth) ttl() time.Duration {
	if a.SessionTTL > 0 {
		return a.SessionTTL
	}
	return sessionTTL
}

func (a *Auth) cookie(name, value string, ttl time.Duration) *http.Cookie {
	return &http.Cookie{
		Name: name, Value: value, Path: "/", HttpOnly: true, Secure: a.Secure,
		SameSite: http.SameSiteLaxMode, MaxAge: int(ttl.Seconds()),
	}
}

func sessionValue(r *http.Request) string {
	if c, err := r.Cookie(sessionCookie); err == nil {
		return c.Value
	}
	return bearer(r)
}

func (a *Auth) requestSID(r *http.Request) string {
	payload, ok := a.unsign(sessionValue(r))
	if !ok {
		return ""
	}
	sid, _, _ := strings.Cut(payload, "|")
	return sid
}

func (a *Auth) session(r *http.Request) (*session, bool) {
	value := sessionValue(r)
	if value == "" {
		return nil, false
	}
	payload, ok := a.unsign(value)
	if !ok {
		return nil, false
	}
	sid, expStr, ok := strings.Cut(payload, "|")
	exp, err := strconv.ParseInt(expStr, 10, 64)
	if !ok || err != nil || !a.now().Before(time.Unix(exp, 0)) {
		return nil, false
	}
	a.init()
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	s, ok := a.sessions[sid]
	if !ok {
		if rot, moved := a.rotated[sid]; moved && now.Before(rot.until) {
			s, ok = a.sessions[rot.sid]
		}
	}
	if !ok || !now.Before(s.exp) {
		return nil, false
	}
	if a.IdleTimeout > 0 && !now.Before(s.seen.Add(a.IdleTimeout)) {
		delete(a.sessions, s.sid)
		return nil, false
	}
	s.seen = now
	return s, true
}

func evictSoonest[V any](m map[string]V, expiry func(V) time.Time) {
	var victim string
	var soonest time.Time
	for k, v := range m {
		if e := expiry(v); soonest.IsZero() || e.Before(soonest) {
			victim, soonest = k, e
		}
	}
	delete(m, victim)
}

func (a *Auth) putSession(s *session) (string, time.Time) {
	a.init()
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	if len(a.sessions) >= maxSessions {
		for k, o := range a.sessions {
			if !now.Before(o.exp) {
				delete(a.sessions, k)
			}
		}
		if len(a.sessions) >= maxSessions {
			evictSoonest(a.sessions, func(o *session) time.Time { return o.exp })
		}
	}
	s.sid = randomToken(24)
	if s.exp.IsZero() {
		s.exp = now.Add(a.ttl())
	}
	s.seen = now
	if s.since.IsZero() {
		s.since = now
	}
	s.refreshed = now
	if a.Bindings != nil {
		s.gen = a.Bindings.Gen()
	}
	a.sessions[s.sid] = s
	return s.sid + "|" + strconv.FormatInt(s.exp.Unix(), 10), s.exp
}

func (a *Auth) setSessionCookie(w http.ResponseWriter, value string, exp time.Time) {
	http.SetCookie(w, a.cookie(sessionCookie, a.sign(value), exp.Sub(a.now())))
}

func (a *Auth) dropSession(r *http.Request) (actor, login string) {
	sid := a.requestSID(r)
	if sid == "" {
		return "", ""
	}
	a.init()
	a.mu.Lock()
	defer a.mu.Unlock()
	if rot, moved := a.rotated[sid]; moved {
		delete(a.rotated, sid)
		sid = rot.sid
	}
	s := a.sessions[sid]
	delete(a.sessions, sid)
	if s == nil {
		return "", ""
	}
	return actorOf(User{Login: s.login, Sub: s.sub}), s.login
}

// User identifies a logged-in person and carries the token of their own session.
type User struct {
	Login  string
	Sub    string
	Email  string
	Groups []string
	Claims map[string]string
	Grants []Grant
	token  string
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
	key := u.Login + "\x00" + strings.ToLower(repo)
	a.init()
	a.mu.Lock()
	now := a.now()
	if e, ok := a.reads[key]; ok && now.Before(e.exp) {
		a.mu.Unlock()
		return e.meta, e.ok
	}
	a.mu.Unlock()
	var out struct {
		Private    *bool     `json:"private"`
		Visibility string    `json:"visibility"`
		Topics     *[]string `json:"topics"`
	}
	err := a.readerFor(u.token).GetJSON(ctx, "/repos/"+repo, &out)
	ok := err == nil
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
	a.reads[key] = readEntry{ok: ok, meta: meta, exp: now.Add(readCacheTTL)}
	return meta, ok
}

// PurgeUser forgets the cached repository permissions of one user.
func (a *Auth) PurgeUser(login string) {
	a.init()
	a.mu.Lock()
	defer a.mu.Unlock()
	for k := range a.reads {
		if strings.HasPrefix(k, login+"\x00") {
			delete(a.reads, k)
		}
	}
}

// PurgeAll forgets every cached repository permission.
func (a *Auth) PurgeAll() {
	a.init()
	a.mu.Lock()
	defer a.mu.Unlock()
	clear(a.reads)
}

func pkceChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func (a *Auth) startFlow(w http.ResponseWriter, p pendingAuth) (state string, out pendingAuth) {
	a.init()
	state = randomToken(24)
	now := a.now()
	p.verifier = randomToken(48)
	p.exp = now.Add(oauthTTL)
	a.mu.Lock()
	if len(a.pending) >= maxOAuthStates {
		for k, o := range a.pending {
			if !now.Before(o.exp) {
				delete(a.pending, k)
			}
		}
		if len(a.pending) >= maxOAuthStates {
			evictSoonest(a.pending, func(o pendingAuth) time.Time { return o.exp })
		}
	}
	a.pending[state] = p
	a.mu.Unlock()
	http.SetCookie(w, a.cookie(oauthCookie, a.sign(state+"|"+strconv.FormatInt(p.exp.Unix(), 10)), oauthTTL))
	return state, p
}

func (a *Auth) githubURL(state, verifier, callback string) string {
	q := url.Values{}
	q.Set("client_id", a.ClientID)
	q.Set("redirect_uri", strings.TrimRight(a.PublicURL, "/")+callback)
	q.Set("state", state)
	q.Set("code_challenge", pkceChallenge(verifier))
	q.Set("code_challenge_method", "S256")
	if a.Scope != "" {
		q.Set("scope", a.Scope)
	}
	return strings.TrimRight(a.WebBase, "/") + "/login/oauth/authorize?" + q.Encode()
}

func (a *Auth) begin(w http.ResponseWriter) string {
	state, p := a.startFlow(w, pendingAuth{kind: kindGitHub})
	return a.githubURL(state, p.verifier, "/auth/callback")
}

func (a *Auth) beginIDP(ctx context.Context, w http.ResponseWriter, idp *IDP, id string) (string, error) {
	state, p := a.startFlow(w, pendingAuth{kind: kindIDP, nonce: randomToken(24), provider: id})
	return idp.AuthorizeURL(ctx, state, p.nonce, p.verifier)
}

var (
	errNoAccess   = errors.New("no access binding matches")
	errOAuth      = errors.New("oauth failed")
	errLinkNeeded = errors.New("account link required")
	errLinkDenied = errors.New("account link refused")
)

func (a *Auth) takePending(w http.ResponseWriter, r *http.Request, kind string) (pendingAuth, url.Values, error) {
	c, err := r.Cookie(oauthCookie)
	if err != nil {
		return pendingAuth{}, nil, errOAuth
	}
	payload, ok := a.unsign(c.Value)
	if !ok {
		return pendingAuth{}, nil, errOAuth
	}
	state, expStr, _ := strings.Cut(payload, "|")
	exp, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil || !a.now().Before(time.Unix(exp, 0)) {
		return pendingAuth{}, nil, errOAuth
	}
	q := r.URL.Query()
	if q.Get("state") == "" || !hmac.Equal([]byte(q.Get("state")), []byte(state)) || q.Get("code") == "" {
		return pendingAuth{}, nil, errOAuth
	}
	a.init()
	a.mu.Lock()
	p, ok := a.pending[state]
	delete(a.pending, state)
	a.mu.Unlock()
	if !ok || p.kind != kind || !a.now().Before(p.exp) {
		return pendingAuth{}, nil, errOAuth
	}
	http.SetCookie(w, &http.Cookie{Name: oauthCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: a.Secure})
	return p, q, nil
}

func (a *Auth) githubLogin(ctx context.Context, code, verifier, callback string) (login, token string, err error) {
	token, err = a.exchange(ctx, code, verifier, callback)
	if err != nil {
		return "", "", errOAuth
	}
	var u struct {
		Login string `json:"login"`
	}
	if err := a.NewClient(token).GetJSON(ctx, "/user", &u); err != nil || u.Login == "" {
		return "", "", errOAuth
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
	s := &session{login: login, token: token, linked: true, provider: githubProvider}
	if err := a.admit(ctx, s); err != nil {
		return login, err
	}
	value, exp := a.putSession(s)
	a.setSessionCookie(w, value, exp)
	return login, nil
}

func (a *Auth) admit(ctx context.Context, s *session) error {
	if a.Bindings == nil {
		return nil
	}
	if err := a.loadMembership(ctx, s); err != nil {
		return errOAuth
	}
	s.grants = a.resolveGrants(s)
	if len(s.grants) == 0 {
		return errNoAccess
	}
	return nil
}

func (a *Auth) finishIDP(ctx context.Context, w http.ResponseWriter, r *http.Request, idp *IDP, id string) (string, error) {
	p, q, err := a.takePending(w, r, kindIDP)
	if err != nil {
		return "", err
	}
	if p.provider != id {
		return "", errOAuth
	}
	ident, err := idp.Exchange(ctx, q.Get("code"), p.verifier, p.nonce)
	if err != nil {
		return "", errOAuth
	}
	if a.isRevoked(ident.Subject) {
		return "", errLinkDenied
	}
	now := a.now()
	s := &session{
		sub: ident.Subject, email: ident.Email, groups: ident.Groups, claims: ident.Claims, provider: id,
		cap: minTime(now.Add(a.ttl()), ident.AuthTime.Add(idpMaxAge)), exp: now.Add(oauthTTL),
	}
	if a.Bindings != nil {
		if s.grants = a.resolveGrants(s); len(s.grants) == 0 && !a.Bindings.needsGitHub(id) {
			return ident.Subject, errNoAccess
		}
	}
	value, exp := a.putSession(s)
	a.setSessionCookie(w, value, exp)
	return ident.Subject, nil
}

func minTime(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

func (a *Auth) isRevoked(sub string) bool {
	a.init()
	a.mu.Lock()
	defer a.mu.Unlock()
	until, ok := a.revoked[sub]
	return ok && a.now().Before(until)
}

func (a *Auth) beginLink(w http.ResponseWriter, r *http.Request) (string, error) {
	sess, ok := a.session(r)
	if !ok || sess.sub == "" || sess.linked {
		return "", errLinkNeeded
	}
	state, p := a.startFlow(w, pendingAuth{kind: kindLink, sid: sess.sid})
	return a.githubURL(state, p.verifier, "/auth/link/callback"), nil
}

func (a *Auth) finishLink(ctx context.Context, w http.ResponseWriter, r *http.Request) (sub, login string, err error) {
	sess, ok := a.session(r)
	if !ok || sess.sub == "" || sess.linked {
		return "", "", errOAuth
	}
	p, q, err := a.takePending(w, r, kindLink)
	if err != nil || p.sid != sess.sid {
		return "", "", errOAuth
	}
	login, token, err := a.githubLogin(ctx, q.Get("code"), p.verifier, "/auth/link/callback")
	if err != nil {
		return "", "", err
	}
	if err := a.bindLink(sess, login); err != nil {
		return sess.sub, login, err
	}
	linked := &session{
		login: login, token: token, sub: sess.sub, email: sess.email, groups: sess.groups,
		claims: sess.claims, linked: true, cap: sess.cap, exp: sess.cap, provider: sess.provider,
	}
	if err := a.admit(ctx, linked); err != nil {
		return sess.sub, login, err
	}
	value, exp := a.putSession(linked)
	a.mu.Lock()
	delete(a.sessions, sess.sid)
	a.mu.Unlock()
	a.setSessionCookie(w, value, exp)
	return sess.sub, login, nil
}

func (a *Auth) bindLink(sess *session, login string) error {
	lower := strings.ToLower(login)
	if a.isRevoked(sess.sub) {
		return errLinkDenied
	}
	for _, key := range []string{strings.ToLower(sess.sub), sess.email} {
		if want, ok := a.StaticLinks[key]; ok && key != "" && want != lower {
			return errLinkDenied
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if cur, ok := a.subLogin[sess.sub]; ok && cur != lower {
		return errLinkDenied
	}
	if cur, ok := a.loginSub[lower]; ok && cur != sess.sub {
		return errLinkDenied
	}
	a.subLogin[sess.sub] = lower
	a.loginSub[lower] = sess.sub
	return nil
}

// RevokeSubject drops every session of an IDP user (by subject or email) and forgets their cached permissions.
func (a *Auth) RevokeSubject(id string) int {
	a.init()
	id = strings.ToLower(strings.TrimSpace(id))
	if id == "" {
		return 0
	}
	a.mu.Lock()
	var logins []string
	n := 0
	for sid, s := range a.sessions {
		if s.sub != "" && (strings.ToLower(s.sub) == id || s.email == id) {
			if s.login != "" {
				logins = append(logins, s.login)
			}
			a.revoked[s.sub] = a.now().Add(oauthTTL)
			delete(a.sessions, sid)
			n++
		}
	}
	for sub := range a.subLogin {
		if strings.ToLower(sub) == id {
			a.revoked[sub] = a.now().Add(oauthTTL)
		}
	}
	a.mu.Unlock()
	for _, l := range logins {
		a.PurgeUser(l)
	}
	return n
}

func (a *Auth) exchange(ctx context.Context, code, verifier, callback string) (string, error) {
	form := url.Values{}
	form.Set("client_id", a.ClientID)
	form.Set("client_secret", a.ClientSecret)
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
		hc = &http.Client{Timeout: 10 * time.Second}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	var out struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK || out.Error != "" || out.AccessToken == "" {
		return "", fmt.Errorf("token exchange refused")
	}
	return out.AccessToken, nil
}

func (a *Auth) hasIDP() bool { return a.IDP != nil || len(a.IDPs) > 0 }

func (a *Auth) idpOf(id string) (*IDP, bool) {
	if id == legacyIDPID && a.IDP != nil {
		return a.IDP, true
	}
	idp, ok := a.IDPs[id]
	return idp, ok
}

func (a *Auth) githubLoginAllowed() bool {
	if a.IDP != nil {
		return false
	}
	if len(a.Providers) == 0 {
		return true
	}
	return slices.ContainsFunc(a.Providers, func(p ProviderInfo) bool { return p.ID == githubProvider })
}

func (a *Auth) defaultProvider() string {
	switch {
	case a.IDP != nil:
		return legacyIDPID
	case len(a.Providers) == 1:
		return a.Providers[0].ID
	case len(a.Providers) == 0:
		return githubProvider
	}
	return ""
}

func wantsHTML(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept"), "text/html")
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	a := s.opt.Auth
	id := r.PathValue("provider")
	if id == "" {
		id = a.defaultProvider()
	}
	if id == "" {
		http.Redirect(w, r, "/#/login", http.StatusFound)
		return
	}
	if idp, ok := a.idpOf(id); ok {
		target, err := a.beginIDP(r.Context(), w, idp, id)
		if err != nil {
			s.log.Warn("idp discovery failed", "provider", id, "err", err.Error())
			writeProblem(w, r, http.StatusBadGateway, "identity provider unavailable")
			return
		}
		http.Redirect(w, r, target, http.StatusFound)
		return
	}
	if id == githubProvider && a.githubLoginAllowed() {
		http.Redirect(w, r, a.begin(w), http.StatusFound)
		return
	}
	writeProblem(w, r, http.StatusNotFound, "unknown provider")
}

func (s *Server) loginFailed(w http.ResponseWriter, r *http.Request, who string, err error) {
	code, status, detail, action := "login_failed", http.StatusBadRequest, "login failed", "login.failed"
	if errors.Is(err, errNoAccess) {
		code, status, detail, action = "no_access", http.StatusForbidden, "no access binding matches this account", "login.denied"
	}
	if who == "" || action == "login.failed" {
		who = "anonymous"
	}
	s.audit(r.Context(), who, action, "", "")
	if wantsHTML(r) {
		http.Redirect(w, r, "/#/login?error="+code, http.StatusSeeOther)
		return
	}
	writeProblem(w, r, status, detail)
}

func (s *Server) handleCallback(w http.ResponseWriter, r *http.Request) {
	a := s.opt.Auth
	var who string
	var err error
	viaIDP := true
	if id := r.PathValue("provider"); id != "" {
		idp, ok := a.idpOf(id)
		if !ok {
			writeProblem(w, r, http.StatusNotFound, "unknown provider")
			return
		}
		who, err = a.finishIDP(r.Context(), w, r, idp, id)
	} else if a.IDP != nil {
		who, err = a.finishIDP(r.Context(), w, r, a.IDP, legacyIDPID)
	} else {
		viaIDP = false
		who, err = a.finish(r.Context(), w, r)
	}
	if err != nil {
		s.loginFailed(w, r, who, err)
		return
	}
	s.opt.Auth.dropSession(r)
	s.audit(r.Context(), who, "login", "", "")
	if viaIDP {
		http.Redirect(w, r, "/auth/link", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) handleLink(w http.ResponseWriter, r *http.Request) {
	target, err := s.opt.Auth.beginLink(w, r)
	if err != nil {
		writeProblem(w, r, http.StatusUnauthorized, "sign in with the identity provider first")
		return
	}
	http.Redirect(w, r, target, http.StatusFound)
}

func (s *Server) handleLinkCallback(w http.ResponseWriter, r *http.Request) {
	sub, login, err := s.opt.Auth.finishLink(r.Context(), w, r)
	if err != nil {
		s.audit(r.Context(), sub, "link.refused", login, "")
		if wantsHTML(r) {
			http.Redirect(w, r, "/#/login?error=link_refused", http.StatusSeeOther)
			return
		}
		writeProblem(w, r, http.StatusForbidden, "account link refused")
		return
	}
	s.audit(r.Context(), sub, "link", login, "")
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) csrfOK(r *http.Request) bool {
	return bearer(r) != "" || s.originOK(r)
}

func (s *Server) originOK(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return false
	}
	want, err := url.Parse(s.opt.Auth.PublicURL)
	if err != nil {
		return false
	}
	return origin == want.Scheme+"://"+want.Host
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if !s.csrfOK(r) {
		writeProblem(w, r, http.StatusForbidden, "origin not allowed")
		return
	}
	if actor, login := s.opt.Auth.dropSession(r); actor != "" {
		if login != "" {
			s.opt.Auth.PurgeUser(login)
		}
		s.audit(r.Context(), actor, "logout", "", "")
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: s.opt.Auth.Secure})
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
