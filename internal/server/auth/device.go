package auth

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

	"github.com/versatile-sh/mitoshi/internal/outbound"
	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

// DeviceGrant and DefaultDeviceStep are the grant type and the poll interval of the GitHub device flow.
const (
	DeviceGrant       = "urn:ietf:params:oauth:grant-type:device_code"
	maxDeviceLifetime = 15 * time.Minute
	DefaultDeviceStep = 5 * time.Second
	slowDownStep      = 5 * time.Second
	maxDevicePoll     = 1 << 10
)

// DeviceStatus is the state of one device flow poll.
type DeviceStatus string

// Statuses a device poll can report.
const (
	DevicePending    DeviceStatus = "pending"
	DeviceSlowDown   DeviceStatus = "slow_down"
	DeviceAuthorized DeviceStatus = "authorized"
	DeviceDenied     DeviceStatus = "denied"
	DeviceExpired    DeviceStatus = "expired"
)

var errDeviceUpstream = errors.New("github device flow unavailable")

// DeviceFlow runs the GitHub device flow for the CLI: the server keeps the device code and hands out an opaque handle.
type DeviceFlow struct {
	ClientID string
	WebBase  string
	Scope    string
	HTTP     *http.Client
	Now      func() time.Time
	Store    state.DeviceFlows

	once sync.Once
}

func (d *DeviceFlow) store() state.DeviceFlows {
	d.once.Do(func() {
		if d.Store == nil {
			d.Store = state.NewMemoryDevices()
		}
	})
	return d.Store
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
	Status   DeviceStatus `json:"status"`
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
	return &http.Client{Timeout: 10 * time.Second, CheckRedirect: outbound.NoRedirect}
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
		step = DefaultDeviceStep
	}
	now := d.now()
	handle := httpx.RandomToken(24)
	flow := state.DeviceFlow{Code: out.DeviceCode, Interval: step, Expires: now.Add(life), Next: now.Add(step)}
	if err := d.store().Put(ctx, handle, flow, now); err != nil {
		return DeviceStart{}, errDeviceUpstream
	}
	return DeviceStart{
		Handle: handle, UserCode: out.UserCode, VerificationURI: out.VerificationURI,
		ExpiresIn: int(life.Seconds()), Interval: int(step.Seconds()),
	}, nil
}

func transition(interval time.Duration, r deviceTokenResponse) (status DeviceStatus, token string, done bool, next time.Duration) {
	switch {
	case r.AccessToken != "":
		return DeviceAuthorized, r.AccessToken, true, interval
	case r.Error == "authorization_pending":
		return DevicePending, "", false, interval
	case r.Error == "slow_down":
		if r.Interval > 0 {
			interval = time.Duration(r.Interval) * time.Second
		} else {
			interval += slowDownStep
		}
		return DeviceSlowDown, "", false, interval
	case r.Error == "expired_token":
		return DeviceExpired, "", true, interval
	}
	return DeviceDenied, "", true, interval
}

// Poll advances one flow. Polling faster than the interval answers slow_down without calling GitHub.
func (d *DeviceFlow) Poll(ctx context.Context, handle string) (DevicePoll, error) {
	f, gate, err := d.store().Gate(ctx, handle, d.now(), slowDownStep)
	if err != nil {
		return DevicePoll{}, errDeviceUpstream
	}
	switch gate {
	case state.DeviceGone:
		return DevicePoll{Status: DeviceExpired}, nil
	case state.DeviceSlow:
		return DevicePoll{Status: DeviceSlowDown, Interval: int(f.Interval.Seconds())}, nil
	}
	var resp deviceTokenResponse
	form := url.Values{"client_id": {d.ClientID}, "device_code": {f.Code}, "grant_type": {DeviceGrant}}
	if err := d.post(ctx, "/login/oauth/access_token", form, &resp); err != nil {
		return DevicePoll{}, err
	}
	status, token, done, interval := transition(f.Interval, resp)
	if err := d.store().Settle(ctx, handle, interval, d.now(), done); err != nil {
		return DevicePoll{}, errDeviceUpstream
	}
	return DevicePoll{Status: status, Interval: int(interval.Seconds()), Token: token}, nil
}

func (h *Handlers) deviceLimited(w http.ResponseWriter, r *http.Request) bool {
	if !h.Auth.GitHubLoginAllowed() {
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		return true
	}
	if h.Limiter.Allow(httpx.ClientIP(r, h.TrustedProxies)) {
		return false
	}
	w.Header().Set("Retry-After", "1")
	httpx.WriteProblem(w, r, http.StatusTooManyRequests, "rate limited")
	return true
}

// DeviceStart begins a GitHub device flow for the CLI.
func (h *Handlers) DeviceStart(w http.ResponseWriter, r *http.Request) {
	if h.deviceLimited(w, r) {
		return
	}
	out, err := h.Auth.Device.Start(r.Context())
	if err != nil {
		h.Log.Warn("device flow start failed", "err", err.Error())
		httpx.WriteProblem(w, r, http.StatusBadGateway, "github device flow unavailable")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// DevicePoll advances a device flow and signs the CLI in once GitHub authorizes it.
func (h *Handlers) DevicePoll(w http.ResponseWriter, r *http.Request) {
	if h.deviceLimited(w, r) {
		return
	}
	var body struct {
		Handle string `json:"handle"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, maxDevicePoll)).Decode(&body); err != nil || body.Handle == "" {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "send the handle of the device flow")
		return
	}
	a := h.Auth
	res, err := a.Device.Poll(r.Context(), body.Handle)
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadGateway, "github device flow unavailable")
		return
	}
	if res.Status != DeviceAuthorized {
		httpx.WriteJSON(w, http.StatusOK, res)
		return
	}
	login, token, err := a.deviceLogin(r.Context(), res.Token)
	if err != nil {
		h.Audit.Audit(r.Context(), "anonymous", "login.failed", "", "device")
		httpx.WriteJSON(w, http.StatusOK, DevicePoll{Status: DeviceDenied})
		return
	}
	sess := &Session{login: login, token: token, linked: true, provider: GitHubProvider}
	if err := a.admit(r.Context(), sess); err != nil {
		h.Audit.Audit(r.Context(), login, "login.denied", "", "device")
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": string(DeviceDenied), "reason": "no_access"})
		return
	}
	value, exp, err := a.putSession(r.Context(), sess)
	if err != nil {
		h.Log.Warn("session not stored", "err", err.Error())
		httpx.WriteProblem(w, r, http.StatusServiceUnavailable, "sign-in unavailable")
		return
	}
	h.Audit.Audit(r.Context(), login, "login", "", "device")
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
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
