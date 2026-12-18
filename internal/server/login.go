package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

var hostFile = regexp.MustCompile(`[^a-z0-9._-]+`)

// Credential is the session a CLI keeps for one team server.
type Credential struct {
	Server    string    `json:"server"`
	Login     string    `json:"login"`
	Session   string    `json:"session"`
	ExpiresAt time.Time `json:"expires_at"`
}

// Expired reports whether the session is past its expiry at now.
func (c Credential) Expired(now time.Time) bool { return !now.Before(c.ExpiresAt) }

// CredentialDir is where the CLI keeps sessions: mitoshi/keyring under XDG_CONFIG_HOME, else ~/.config.
func CredentialDir(getenv func(string) string, home func() (string, error)) (string, error) {
	base := getenv("XDG_CONFIG_HOME")
	if base == "" {
		h, err := home()
		if err != nil {
			return "", err
		}
		base = filepath.Join(h, ".config")
	}
	return filepath.Join(base, "mitoshi", "keyring"), nil
}

func normalizeServer(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || u.User != nil || (u.Path != "" && u.Path != "/") {
		return "", errors.New("--server must be the base URL of the team server")
	}
	ip, perr := netip.ParseAddr(u.Hostname())
	loopback := u.Hostname() == "localhost" || (perr == nil && ip.IsLoopback())
	if u.Scheme != "https" && !(u.Scheme == "http" && loopback) {
		return "", errors.New("--server must use https (http only on loopback)")
	}
	return u.Scheme + "://" + u.Host, nil
}

func credentialFile(dir, server string) string {
	u, _ := url.Parse(server)
	return filepath.Join(dir, hostFile.ReplaceAllString(strings.ToLower(u.Scheme+"_"+u.Host), "_")+".json")
}

// SaveCredential writes the credential with mode 0600 inside a 0700 directory.
func SaveCredential(dir string, c Credential) error {
	if err := privateDir(dir); err != nil {
		return err
	}
	body, err := json.Marshal(c)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".cred-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := io.Copy(tmp, bytes.NewReader(body)); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), credentialFile(dir, c.Server))
}

// LoadCredential reads the stored session of one server; it refuses a file other users can read.
func LoadCredential(dir, server string) (Credential, error) {
	server, err := normalizeServer(server)
	if err != nil {
		return Credential{}, err
	}
	file := credentialFile(dir, server)
	fi, err := os.Stat(file)
	if err != nil {
		return Credential{}, err
	}
	if fi.Mode().Perm()&0o077 != 0 {
		return Credential{}, errors.New("credential file is readable by others; run mitoshi login again")
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return Credential{}, err
	}
	var c Credential
	if err := json.Unmarshal(b, &c); err != nil {
		return Credential{}, err
	}
	return c, nil
}

type deviceClient struct {
	Server string
	HTTP   *http.Client
	Sleep  func(ctx context.Context, d time.Duration) error
	Out    io.Writer
	Now    func() time.Time
}

type devicePollBody struct {
	Status    string `json:"status"`
	Interval  int    `json:"interval"`
	Login     string `json:"login"`
	Session   string `json:"session"`
	ExpiresAt string `json:"expires_at"`
	Reason    string `json:"reason"`
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func (c *deviceClient) call(ctx context.Context, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Server+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return errors.New("server not reachable")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		var p model.Problem
		_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&p)
		if p.Detail == "" {
			p.Detail = http.StatusText(resp.StatusCode)
		}
		return fmt.Errorf("server answered %d: %s", resp.StatusCode, p.Detail)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(out)
}

func (c *deviceClient) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

func (c *deviceClient) Login(ctx context.Context) (Credential, error) {
	var start DeviceStart
	if err := c.call(ctx, "/auth/device/start", nil, &start); err != nil {
		return Credential{}, err
	}
	say(c.Out, "Open", start.VerificationURI, "and enter the code:", start.UserCode)
	interval := time.Duration(start.Interval) * time.Second
	if interval <= 0 {
		interval = defaultDeviceStep
	}
	deadline := c.now().Add(time.Duration(start.ExpiresIn) * time.Second)
	for {
		if err := c.Sleep(ctx, interval); err != nil {
			return Credential{}, err
		}
		if !c.now().Before(deadline) {
			return Credential{}, errors.New("the code expired; run mitoshi login again")
		}
		var res devicePollBody
		if err := c.call(ctx, "/auth/device/poll", map[string]string{"handle": start.Handle}, &res); err != nil {
			return Credential{}, err
		}
		switch deviceStatus(res.Status) {
		case DevicePending:
		case DeviceSlowDown:
			if res.Interval > 0 {
				interval = time.Duration(res.Interval) * time.Second
			}
		case DeviceAuthorized:
			exp, err := time.Parse(time.RFC3339, res.ExpiresAt)
			if err != nil || res.Session == "" {
				return Credential{}, errors.New("the server sent an unreadable session")
			}
			return Credential{Server: c.Server, Login: res.Login, Session: res.Session, ExpiresAt: exp}, nil
		case DeviceDenied:
			if res.Reason == "no_access" {
				return Credential{}, errors.New("signed in with GitHub, but no access binding matches this account")
			}
			return Credential{}, errors.New("sign-in was denied")
		default:
			return Credential{}, errors.New("the code expired; run mitoshi login again")
		}
	}
}

// MainLogin signs the CLI in to a team server with the GitHub device flow and keeps the session token under XDG_CONFIG_HOME.
func MainLogin(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("login", flag.ContinueOnError)
	fs.SetOutput(stderr)
	server := fs.String("server", os.Getenv("MITOSHI_SERVER"), "base URL of the team server")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	base, err := normalizeServer(*server)
	if err != nil {
		say(stderr, "mitoshi login:", err)
		return 2
	}
	dir, err := CredentialDir(os.Getenv, os.UserHomeDir)
	if err != nil {
		say(stderr, "mitoshi login:", err)
		return 1
	}
	c := &deviceClient{Server: base, HTTP: &http.Client{Timeout: 15 * time.Second}, Sleep: sleepCtx, Out: stdout}
	cred, err := c.Login(ctx)
	if err != nil {
		say(stderr, "mitoshi login:", err)
		return 1
	}
	if err := SaveCredential(dir, cred); err != nil {
		say(stderr, "mitoshi login: could not store the session:", err)
		return 1
	}
	say(stdout, "signed in to", base, "as", cred.Login)
	return 0
}
