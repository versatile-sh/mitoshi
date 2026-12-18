package local

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/versatile-sh/versatile-actions/internal/model"
	"github.com/versatile-sh/versatile-actions/internal/sampler"
)

// DefaultServer is where `serve` listens by default.
const DefaultServer = "http://127.0.0.1:7788"

// Pusher sends samples of a run to a running local server.
type Pusher interface {
	Push(ctx context.Context, ref model.RunRef, samples []model.Sample) error
}

type httpPusher struct {
	endpoint string
	token    string
	client   *http.Client
}

// NewPusher returns a Pusher that POSTs NDJSON to endpoint/api/ingest with the per-process ingest token.
func NewPusher(endpoint, token string, client *http.Client) Pusher {
	if client == nil {
		client = &http.Client{}
	}
	return &httpPusher{endpoint: strings.TrimRight(endpoint, "/"), token: token, client: client}
}

func (h *httpPusher) Push(ctx context.Context, ref model.RunRef, samples []model.Sample) error {
	var body bytes.Buffer
	enc := json.NewEncoder(&body)
	for i := range samples {
		if err := enc.Encode(&samples[i]); err != nil {
			return err
		}
	}
	q := url.Values{"repo": {ref.Repo}, "run_id": {strconv.FormatInt(ref.ID, 10)}, "run_attempt": {strconv.Itoa(ref.Attempt)}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.endpoint+"/api/ingest?"+q.Encode(), &body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+h.token)
	req.Header.Set("Content-Type", "application/x-ndjson")
	resp, err := h.client.Do(req)
	if err != nil {
		return fmt.Errorf("server not reachable")
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("server answered %d", resp.StatusCode)
	}
	return nil
}

// ValidateServer accepts only loopback server URLs so nothing of a local run leaves the machine.
func ValidateServer(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("--server must be an http URL on 127.0.0.1")
	}
	host := u.Hostname()
	ip := net.ParseIP(host)
	if host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return "", fmt.Errorf("--server must be a loopback address, got %q", host)
	}
	return strings.TrimRight(u.String(), "/"), nil
}

// IngestTokenDir is the private directory of the ingest token: under XDG_RUNTIME_DIR, else a per-uid directory in the temp dir.
func IngestTokenDir(getenv func(string) string, uid int) string {
	if xdg := getenv("XDG_RUNTIME_DIR"); xdg != "" {
		return filepath.Join(xdg, "versatile-actions")
	}
	return filepath.Join(os.TempDir(), fmt.Sprintf("versatile-actions-%d", uid))
}

// IngestTokenPath is where the local server publishes its ingest token for the user with this uid.
func IngestTokenPath(getenv func(string) string, uid int) string {
	return filepath.Join(IngestTokenDir(getenv, uid), "ingest-token")
}

// TokenFile is where the local server publishes its ingest token for the current user.
func TokenFile(getenv func(string) string) string {
	return IngestTokenPath(getenv, os.Getuid())
}

// ResolveToken returns the flag value, then VERSATILE_ACTIONS_INGEST_TOKEN, then the token file; empty when none exists.
func ResolveToken(flagValue string, getenv func(string) string, readFile func(string) ([]byte, error)) string {
	if flagValue != "" {
		return flagValue
	}
	if t := getenv(sampler.IngestTokenEnv); t != "" {
		return t
	}
	raw, err := readFile(TokenFile(getenv))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

func osReadFile(path string) ([]byte, error) { return os.ReadFile(path) }
