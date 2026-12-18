package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	deviceGrant       = "urn:ietf:params:oauth:grant-type:device_code"
	maxDeviceFlows    = 1000
	maxDeviceLifetime = 15 * time.Minute
	defaultDeviceStep = 5 * time.Second
	slowDownStep      = 5 * time.Second
	maxDevicePoll     = 1 << 10
)

type deviceStatus string

// Statuses a device poll can report.
const (
	DevicePending    deviceStatus = "pending"
	DeviceSlowDown   deviceStatus = "slow_down"
	DeviceAuthorized deviceStatus = "authorized"
	DeviceDenied     deviceStatus = "denied"
	DeviceExpired    deviceStatus = "expired"
)

var errDeviceUpstream = errors.New("github device flow unavailable")

// DeviceFlow runs the GitHub device flow for the CLI: the server keeps the device code and hands out an opaque handle.
type DeviceFlow struct {
	ClientID string
	WebBase  string
	Scope    string
	HTTP     *http.Client
	Now      func() time.Time

	mu    sync.Mutex
	flows map[string]*deviceState
}

type deviceState struct {
	code     string
	interval time.Duration
	expires  time.Time
	next     time.Time
}

// DeviceStart is what the CLI shows the person: open the URI and type the code.
type DeviceStart struct {
	Handle          string `json:"handle"`
	UserCode        string `json:"user_code"`
	VerificationURI string `json:"verification_uri"`
	ExpiresIn       int    `json:"expires_in"`
	Interval        int    `json:"interval"`
}

// DevicePoll is the answer to one poll; Token is set once, when the status is authorized.
type DevicePoll struct {
	Status   deviceStatus `json:"status"`
	Interval int          `json:"interval,omitempty"`
	Token    string       `json:"-"`
}

type deviceTokenResponse struct {
	AccessToken string `json:"access_token"`
	Error       string `json:"error"`
	Interval    int    `json:"interval"`
}

func (d *DeviceFlow) now() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

func (d *DeviceFlow) client() *http.Client {
	if d.HTTP != nil {
		return d.HTTP
	}
	return &http.Client{Timeout: 10 * time.Second}
}

func (d *DeviceFlow) post(ctx context.Context, path string, form url.Values, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(d.WebBase, "/")+path, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := d.client().Do(req)
	if err != nil {
		return errDeviceUpstream
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return errDeviceUpstream
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(v); err != nil {
		return errDeviceUpstream
	}
	return nil
}

func (d *DeviceFlow) sweep(now time.Time) {
	for h, f := range d.flows {
		if !now.Before(f.expires) {
			delete(d.flows, h)
		}
	}
	if len(d.flows) >= maxDeviceFlows {
		evictSoonest(d.flows, func(f *deviceState) time.Time { return f.expires })
	}
}

// Start asks GitHub for a device and user code and remembers the device code behind a random handle.
func (d *DeviceFlow) Start(ctx context.Context) (DeviceStart, error) {
	form := url.Values{"client_id": {d.ClientID}}
	if d.Scope != "" {
		form.Set("scope", d.Scope)
	}
	var out struct {
		DeviceCode      string `json:"device_code"`
		UserCode        string `json:"user_code"`
		VerificationURI string `json:"verification_uri"`
		ExpiresIn       int    `json:"expires_in"`
		Interval        int    `json:"interval"`
	}
	if err := d.post(ctx, "/login/device/code", form, &out); err != nil {
		return DeviceStart{}, err
	}
	if out.DeviceCode == "" || out.UserCode == "" || out.VerificationURI == "" {
		return DeviceStart{}, errDeviceUpstream
	}
	life := min(time.Duration(out.ExpiresIn)*time.Second, maxDeviceLifetime)
	if life <= 0 {
		life = maxDeviceLifetime
	}
	step := time.Duration(out.Interval) * time.Second
	if step <= 0 {
		step = defaultDeviceStep
	}
	now := d.now()
	handle := randomToken(24)
	d.mu.Lock()
	if d.flows == nil {
		d.flows = map[string]*deviceState{}
	}
	d.sweep(now)
	d.flows[handle] = &deviceState{code: out.DeviceCode, interval: step, expires: now.Add(life), next: now.Add(step)}
	d.mu.Unlock()
	return DeviceStart{
		Handle: handle, UserCode: out.UserCode, VerificationURI: out.VerificationURI,
		ExpiresIn: int(life.Seconds()), Interval: int(step.Seconds()),
	}, nil
}

func (f *deviceState) transition(r deviceTokenResponse) (deviceStatus, string, bool) {
	switch {
	case r.AccessToken != "":
		return DeviceAuthorized, r.AccessToken, true
	case r.Error == "authorization_pending":
		return DevicePending, "", false
	case r.Error == "slow_down":
		if r.Interval > 0 {
			f.interval = time.Duration(r.Interval) * time.Second
		} else {
			f.interval += slowDownStep
		}
		return DeviceSlowDown, "", false
	case r.Error == "expired_token":
		return DeviceExpired, "", true
	}
	return DeviceDenied, "", true
}

// Poll advances one flow. Polling faster than the interval answers slow_down without calling GitHub.
func (d *DeviceFlow) Poll(ctx context.Context, handle string) (DevicePoll, error) {
	now := d.now()
	d.mu.Lock()
	f, ok := d.flows[handle]
	if !ok || !now.Before(f.expires) {
		delete(d.flows, handle)
		d.mu.Unlock()
		return DevicePoll{Status: DeviceExpired}, nil
	}
	if now.Before(f.next) {
		f.interval += slowDownStep
		f.next = now.Add(f.interval)
		out := DevicePoll{Status: DeviceSlowDown, Interval: int(f.interval.Seconds())}
		d.mu.Unlock()
		return out, nil
	}
	f.next = now.Add(f.interval)
	code := f.code
	d.mu.Unlock()
	var resp deviceTokenResponse
	form := url.Values{"client_id": {d.ClientID}, "device_code": {code}, "grant_type": {deviceGrant}}
	if err := d.post(ctx, "/login/oauth/access_token", form, &resp); err != nil {
		return DevicePoll{}, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	status, token, done := f.transition(resp)
	if done {
		delete(d.flows, handle)
	} else {
		f.next = d.now().Add(f.interval)
	}
	return DevicePoll{Status: status, Interval: int(f.interval.Seconds()), Token: token}, nil
}

func (s *Server) deviceLimited(w http.ResponseWriter, r *http.Request) bool {
	if !s.opt.Auth.githubLoginAllowed() {
		writeProblem(w, r, http.StatusNotFound, "not found")
		return true
	}
	if s.limiter.allow(s.clientIP(r)) {
		return false
	}
	w.Header().Set("Retry-After", "1")
	writeProblem(w, r, http.StatusTooManyRequests, "rate limited")
	return true
}

func (s *Server) handleDeviceStart(w http.ResponseWriter, r *http.Request) {
	if s.deviceLimited(w, r) {
		return
	}
	out, err := s.opt.Auth.Device.Start(r.Context())
	if err != nil {
		s.log.Warn("device flow start failed", "err", err.Error())
		writeProblem(w, r, http.StatusBadGateway, "github device flow unavailable")
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleDevicePoll(w http.ResponseWriter, r *http.Request) {
	if s.deviceLimited(w, r) {
		return
	}
	var body struct {
		Handle string `json:"handle"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, maxDevicePoll)).Decode(&body); err != nil || body.Handle == "" {
		writeProblem(w, r, http.StatusBadRequest, "send the handle of the device flow")
		return
	}
	a := s.opt.Auth
	res, err := a.Device.Poll(r.Context(), body.Handle)
	if err != nil {
		writeProblem(w, r, http.StatusBadGateway, "github device flow unavailable")
		return
	}
	if res.Status != DeviceAuthorized {
		writeJSON(w, http.StatusOK, res)
		return
	}
	login, token, err := a.deviceLogin(r.Context(), res.Token)
	if err != nil {
		s.audit(r.Context(), "anonymous", "login.failed", "", "device")
		writeJSON(w, http.StatusOK, DevicePoll{Status: DeviceDenied})
		return
	}
	sess := &session{login: login, token: token, linked: true, provider: githubProvider}
	if err := a.admit(r.Context(), sess); err != nil {
		s.audit(r.Context(), login, "login.denied", "", "device")
		writeJSON(w, http.StatusOK, map[string]string{"status": string(DeviceDenied), "reason": "no_access"})
		return
	}
	value, exp := a.putSession(sess)
	s.audit(r.Context(), login, "login", "", "device")
	writeJSON(w, http.StatusOK, map[string]any{
		"status": DeviceAuthorized, "login": login, "session": a.sign(value), "expires_at": exp.UTC().Format(time.RFC3339),
	})
}

func (a *Auth) deviceLogin(ctx context.Context, token string) (string, string, error) {
	var u struct {
		Login string `json:"login"`
	}
	if err := a.NewClient(token).GetJSON(ctx, "/user", &u); err != nil || u.Login == "" {
		return "", "", errOAuth
	}
	return u.Login, token, nil
}
