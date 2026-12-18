package server

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	sessionCookie  = "va_session"
	oauthCookie    = "va_oauth"
	sessionTTL     = 12 * time.Hour
	oauthTTL       = 10 * time.Minute
	readCacheTTL   = 60 * time.Second
	maxSessions    = 10000
	maxReadCache   = 10000
	maxOAuthStates = 1000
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

	mu       sync.Mutex
	sessions map[string]*session
	pending  map[string]pendingAuth
	reads    map[string]readEntry
}

type session struct {
	login string
	token string
	exp   time.Time
}

type pendingAuth struct {
	verifier string
	exp      time.Time
}

type readEntry struct {
	ok  bool
	exp time.Time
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

func (a *Auth) cookie(name, value string, ttl time.Duration) *http.Cookie {
	return &http.Cookie{
		Name: name, Value: value, Path: "/", HttpOnly: true, Secure: a.Secure,
		SameSite: http.SameSiteLaxMode, MaxAge: int(ttl.Seconds()),
	}
}

func (a *Auth) session(r *http.Request) (*session, bool) {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return nil, false
	}
	payload, ok := a.unsign(c.Value)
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
	s, ok := a.sessions[sid]
	if !ok || !a.now().Before(s.exp) {
		return nil, false
	}
	return s, true
}

func (a *Auth) createSession(login, token string) (string, time.Time) {
	a.init()
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	if len(a.sessions) >= maxSessions {
		for k, s := range a.sessions {
			if !now.Before(s.exp) {
				delete(a.sessions, k)
			}
		}
		if len(a.sessions) >= maxSessions {
			clear(a.sessions)
		}
	}
	sid := randomToken(24)
	exp := now.Add(sessionTTL)
	a.sessions[sid] = &session{login: login, token: token, exp: exp}
	return sid + "|" + strconv.FormatInt(exp.Unix(), 10), exp
}

func (a *Auth) dropSession(r *http.Request) string {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return ""
	}
	payload, ok := a.unsign(c.Value)
	if !ok {
		return ""
	}
	sid, _, _ := strings.Cut(payload, "|")
	a.init()
	a.mu.Lock()
	defer a.mu.Unlock()
	s := a.sessions[sid]
	delete(a.sessions, sid)
	if s == nil {
		return ""
	}
	return s.login
}

// User identifies a logged-in person and carries the token of their own session.
type User struct {
	Login string
	token string
}

// Authorizer decides whether a user may read a repository; OIDC, RBAC or ABAC plug in here.
type Authorizer interface {
	CanRead(ctx context.Context, user User, repo string) (bool, error)
}

// CanRead checks the repository with the user's own token and caches the answer for 60 s.
func (a *Auth) CanRead(ctx context.Context, u User, repo string) (bool, error) {
	key := u.Login + "\x00" + strings.ToLower(repo)
	a.init()
	a.mu.Lock()
	now := a.now()
	if e, ok := a.reads[key]; ok && now.Before(e.exp) {
		a.mu.Unlock()
		return e.ok, nil
	}
	a.mu.Unlock()
	var out struct {
		FullName string `json:"full_name"`
	}
	err := a.NewClient(u.token).GetJSON(ctx, "/repos/"+repo, &out)
	ok := err == nil
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.reads) >= maxReadCache {
		clear(a.reads)
	}
	a.reads[key] = readEntry{ok: ok, exp: now.Add(readCacheTTL)}
	return ok, nil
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

func (a *Auth) begin(w http.ResponseWriter) string {
	a.init()
	state := randomToken(24)
	verifier := randomToken(48)
	now := a.now()
	a.mu.Lock()
	if len(a.pending) >= maxOAuthStates {
		clear(a.pending)
	}
	a.pending[state] = pendingAuth{verifier: verifier, exp: now.Add(oauthTTL)}
	a.mu.Unlock()
	http.SetCookie(w, a.cookie(oauthCookie, a.sign(state+"|"+strconv.FormatInt(now.Add(oauthTTL).Unix(), 10)), oauthTTL))
	q := url.Values{}
	q.Set("client_id", a.ClientID)
	q.Set("redirect_uri", strings.TrimRight(a.PublicURL, "/")+"/auth/callback")
	q.Set("state", state)
	q.Set("code_challenge", pkceChallenge(verifier))
	q.Set("code_challenge_method", "S256")
	if a.Scope != "" {
		q.Set("scope", a.Scope)
	}
	return strings.TrimRight(a.WebBase, "/") + "/login/oauth/authorize?" + q.Encode()
}

var errOAuth = errors.New("oauth failed")

func (a *Auth) finish(ctx context.Context, w http.ResponseWriter, r *http.Request) (string, error) {
	c, err := r.Cookie(oauthCookie)
	if err != nil {
		return "", errOAuth
	}
	payload, ok := a.unsign(c.Value)
	if !ok {
		return "", errOAuth
	}
	state, expStr, _ := strings.Cut(payload, "|")
	exp, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil || !a.now().Before(time.Unix(exp, 0)) {
		return "", errOAuth
	}
	q := r.URL.Query()
	if q.Get("state") == "" || !hmac.Equal([]byte(q.Get("state")), []byte(state)) || q.Get("code") == "" {
		return "", errOAuth
	}
	a.init()
	a.mu.Lock()
	p, ok := a.pending[state]
	delete(a.pending, state)
	a.mu.Unlock()
	if !ok || !a.now().Before(p.exp) {
		return "", errOAuth
	}
	http.SetCookie(w, &http.Cookie{Name: oauthCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: a.Secure})
	token, err := a.exchange(ctx, q.Get("code"), p.verifier)
	if err != nil {
		return "", errOAuth
	}
	var u struct {
		Login string `json:"login"`
	}
	if err := a.NewClient(token).GetJSON(ctx, "/user", &u); err != nil || u.Login == "" {
		return "", errOAuth
	}
	value, _ := a.createSession(u.Login, token)
	http.SetCookie(w, a.cookie(sessionCookie, a.sign(value), sessionTTL))
	return u.Login, nil
}

func (a *Auth) exchange(ctx context.Context, code, verifier string) (string, error) {
	form := url.Values{}
	form.Set("client_id", a.ClientID)
	form.Set("client_secret", a.ClientSecret)
	form.Set("code", code)
	form.Set("redirect_uri", strings.TrimRight(a.PublicURL, "/")+"/auth/callback")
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

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, s.opt.Auth.begin(w), http.StatusFound)
}

func (s *Server) handleCallback(w http.ResponseWriter, r *http.Request) {
	login, err := s.opt.Auth.finish(r.Context(), w, r)
	if err != nil {
		s.audit(r.Context(), "anonymous", "login.failed", "", "")
		writeErr(w, http.StatusBadRequest, "login failed")
		return
	}
	s.audit(r.Context(), login, "login", "", "")
	http.Redirect(w, r, "/", http.StatusSeeOther)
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
	if !s.originOK(r) {
		writeErr(w, http.StatusForbidden, "origin not allowed")
		return
	}
	if login := s.opt.Auth.dropSession(r); login != "" {
		s.opt.Auth.PurgeUser(login)
		s.audit(r.Context(), login, "logout", "", "")
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: s.opt.Auth.Secure})
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
