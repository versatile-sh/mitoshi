package server

import (
	"bufio"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/versatile-sh/mitoshi/internal/platform/leader"
	"github.com/versatile-sh/mitoshi/internal/server/auditstream"
)

const (
	replicaConfigEnv = "MITOSHI_TEST_REPLICA_CONFIG"
	replicaHost      = "mitoshi.test"
	replicaRepo      = "acme/web"
	replicaHook      = "webhook-value-of-this-test"
	replicaWait      = 30 * time.Second
)

func TestMain(m *testing.M) {
	path := os.Getenv(replicaConfigEnv)
	if path == "" {
		os.Exit(m.Run())
	}
	if names := os.Getenv(replicaNamesEnv); names != "" {
		net.DefaultResolver = noNames(names)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := MainServer(ctx, []string{"--config", path}, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

type replicaGitHub struct {
	mu     sync.Mutex
	runs   []map[string]any
	lists  map[string]int
	closed map[string]bool
}

func (g *replicaGitHub) set(id int, status, conclusion string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now().UTC()
	run := map[string]any{
		"id": id, "name": "ci", "path": ".github/workflows/ci.yml", "workflow_id": 7, "head_branch": "main", "head_sha": fmt.Sprintf("%040d", id),
		"event": "push", "status": status, "conclusion": nil, "run_attempt": 1, "run_number": id, "created_at": now, "run_started_at": now,
		"updated_at": now, "html_url": "https://github.test/" + replicaRepo + "/actions/runs/" + strconv.Itoa(id),
	}
	if conclusion != "" {
		run["conclusion"] = conclusion
	}
	i := slices.IndexFunc(g.runs, func(r map[string]any) bool { return r["id"] == id })
	if i < 0 {
		g.runs = append([]map[string]any{run}, g.runs...)
		return
	}
	run["created_at"], run["run_started_at"] = g.runs[i]["created_at"], g.runs[i]["run_started_at"]
	g.runs[i] = run
}

func (g *replicaGitHub) run(id string) map[string]any {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, r := range g.runs {
		if fmt.Sprint(r["id"]) == id {
			return r
		}
	}
	return nil
}

func (g *replicaGitHub) polls(replica string) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.lists[replica]
}

func (g *replicaGitHub) shut(login string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.closed[login] = true
}

func (g *replicaGitHub) handler(replica string) http.Handler {
	answer := func(w http.ResponseWriter, code int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(v)
	}
	person := func(r *http.Request) string {
		login, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer tok-")
		return login
	}
	const repo = "GET /api/v3/repos/" + replicaRepo
	mux := http.NewServeMux()
	mux.HandleFunc("POST /login/oauth/access_token", func(w http.ResponseWriter, r *http.Request) {
		answer(w, http.StatusOK, map[string]string{"access_token": "tok-" + r.PostFormValue("code")})
	})
	mux.HandleFunc("POST /api/v3/app/installations/7/access_tokens", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, http.StatusCreated, map[string]any{"token": "ghs_of_this_test", "expires_at": time.Now().Add(time.Hour).UTC()})
	})
	mux.HandleFunc("GET /api/v3/user", func(w http.ResponseWriter, r *http.Request) {
		answer(w, http.StatusOK, map[string]any{"login": person(r), "id": len(person(r))})
	})
	mux.HandleFunc(repo, func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		closed := g.closed[person(r)]
		g.mu.Unlock()
		if closed {
			answer(w, http.StatusNotFound, map[string]string{"message": "Not Found"})
			return
		}
		answer(w, http.StatusOK, map[string]any{"full_name": replicaRepo, "private": true, "visibility": "private", "topics": []string{}, "default_branch": "main"})
	})
	mux.HandleFunc(repo+"/actions/runs", func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		defer g.mu.Unlock()
		if poll := r.URL.Query().Get("created") == ""; poll {
			g.lists[replica]++
		}
		answer(w, http.StatusOK, map[string]any{"total_count": len(g.runs), "workflow_runs": g.runs})
	})
	one := func(w http.ResponseWriter, r *http.Request) {
		run := g.run(r.PathValue("id"))
		if run == nil {
			answer(w, http.StatusNotFound, map[string]string{"message": "Not Found"})
			return
		}
		answer(w, http.StatusOK, run)
	}
	mux.HandleFunc(repo+"/actions/runs/{id}", one)
	mux.HandleFunc(repo+"/actions/runs/{id}/attempts/{n}", one)
	mux.HandleFunc(repo+"/actions/runs/{id}/attempts/{n}/jobs", func(w http.ResponseWriter, r *http.Request) {
		run := g.run(r.PathValue("id"))
		if run == nil {
			answer(w, http.StatusNotFound, map[string]string{"message": "Not Found"})
			return
		}
		answer(w, http.StatusOK, map[string]any{"total_count": 1, "jobs": []any{map[string]any{
			"id": 10, "name": "build", "status": run["status"], "conclusion": run["conclusion"], "started_at": run["run_started_at"], "completed_at": run["updated_at"],
		}}})
	})
	mux.HandleFunc(repo+"/actions/runs/{id}/artifacts", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, http.StatusOK, map[string]any{"total_count": 0, "artifacts": []any{}})
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, http.StatusNotFound, map[string]string{"message": "Not Found"})
	})
	return mux
}

type auditSink struct {
	mu   sync.Mutex
	rows map[string]map[int64]auditstream.Record
	gaps int
}

func (s *auditSink) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer token-of-this-test" {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	dec := json.NewDecoder(r.Body)
	s.mu.Lock()
	defer s.mu.Unlock()
	for {
		var line struct {
			Event auditstream.Record `json:"event"`
		}
		if err := dec.Decode(&line); err != nil {
			return
		}
		if line.Event.Action == auditstream.GapAction {
			s.gaps++
			continue
		}
		if s.rows[line.Event.Tenant] == nil {
			s.rows[line.Event.Tenant] = map[int64]auditstream.Record{}
		}
		s.rows[line.Event.Tenant][line.Event.Seq] = line.Event
	}
}

type cluster struct {
	t       *testing.T
	github  *replicaGitHub
	siem    *auditSink
	sink    string
	key     string
	session string
	owner   string
	store   string
	db      *pgx.Conn
	dir     string
	change  func(config map[string]any) []string
}

func freshDatabase(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("MITOSHI_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("MITOSHI_TEST_POSTGRES_DSN not set")
	}
	admin, err := pgx.Connect(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Close(context.Background()) })
	name := fmt.Sprintf("mitoshi_server_%d", time.Now().UnixNano())
	if _, err := admin.Exec(t.Context(), "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DROP DATABASE "+name+" WITH (FORCE)"); err != nil {
			t.Error(err)
		}
	})
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	return u.String()
}

func newCluster(t *testing.T) *cluster {
	t.Helper()
	dsn := freshDatabase(t)
	db, err := pgx.Connect(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close(context.Background()) })
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("mitoshi_role", "mitoshi_app")
	u.RawQuery = q.Encode()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	c := &cluster{
		t: t, owner: dsn, store: u.String(), db: db, dir: t.TempDir(), session: strings.Repeat("k", 32),
		github: &replicaGitHub{lists: map[string]int{}, closed: map[string]bool{}},
		siem:   &auditSink{rows: map[string]map[int64]auditstream.Record{}},
	}
	c.key = filepath.Join(c.dir, "app.pem")
	if err := os.WriteFile(c.key, pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}), 0o600); err != nil {
		t.Fatal(err)
	}
	sink := httptest.NewServer(c.siem)
	t.Cleanup(sink.Close)
	c.sink = sink.URL
	return c
}

type replica struct {
	name string
	url  string
	path string
	cmd  *exec.Cmd
	logs *syncBuffer
	addr chan string
	gone chan struct{}
}

func (c *cluster) start(names ...string) []*replica {
	c.t.Helper()
	out := make([]*replica, 0, len(names))
	for _, name := range names {
		out = append(out, c.launch(name))
	}
	for _, r := range out {
		select {
		case at := <-r.addr:
			r.url = "http://" + at
		case <-r.gone:
			c.t.Fatalf("replica %s did not start: %s", r.name, tailOf(r.logs.String(), 2000))
		case <-time.After(replicaWait):
			c.t.Fatalf("replica %s is slow to start: %s", r.name, tailOf(r.logs.String(), 2000))
		}
	}
	return out
}

func (c *cluster) launch(name string) *replica {
	c.t.Helper()
	hub := httptest.NewServer(c.github.handler(name))
	c.t.Cleanup(hub.Close)
	config := map[string]any{
		"listen": "127.0.0.1:0", "public_url": "http://" + replicaHost, "store": c.store, "repos": []string{replicaRepo},
		"access":          map[string]any{"default_role": "viewer", "admins": []string{"alice"}},
		"session_key_env": "MITOSHI_SESSION_KEY",
		"github": map[string]any{
			"api_url": hub.URL + "/api/v3", "app_id": 5, "installation_id": 7, "private_key_file": c.key, "client_id": "cid",
			"client_secret_env": "MITOSHI_CLIENT_SECRET", "webhook_secret_env": "MITOSHI_WEBHOOK_SECRET",
		},
		"platform": map[string]any{"mode": "ha", "leader": map[string]any{"enabled": true, "retry_s": 1}, "bus": map[string]any{"enabled": true}},
		"audit": map[string]any{"streams": []any{map[string]any{
			"id": "siem", "kind": "https", "address": c.sink, "token_env": "MITOSHI_AUDIT_TOKEN", "from": "start",
		}}},
	}
	var env []string
	if c.change != nil {
		env = c.change(config)
	}
	raw, err := json.Marshal(config)
	if err != nil {
		c.t.Fatal(err)
	}
	home := filepath.Join(c.dir, name)
	path := filepath.Join(home, "server.json")
	if err := os.MkdirAll(home, 0o700); err != nil {
		c.t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		c.t.Fatal(err)
	}
	r := &replica{name: name, path: path, logs: &syncBuffer{}, addr: make(chan string, 1), gone: make(chan struct{})}
	r.cmd = exec.Command(os.Args[0])
	r.cmd.Env = []string{
		replicaConfigEnv + "=" + path, "HOME=" + home, "XDG_STATE_HOME=" + home, "XDG_CACHE_HOME=" + home, "XDG_DATA_HOME=" + home, "XDG_RUNTIME_DIR=" + home, "TMPDIR=" + home,
		"MITOSHI_SESSION_KEY=" + c.session, "MITOSHI_CLIENT_SECRET=client-value-of-this-test", "MITOSHI_WEBHOOK_SECRET=" + replicaHook, "MITOSHI_AUDIT_TOKEN=token-of-this-test",
	}
	r.cmd.Env = append(r.cmd.Env, env...)
	r.cmd.Stderr = r.logs
	out, err := r.cmd.StdoutPipe()
	if err != nil {
		c.t.Fatal(err)
	}
	if err := r.cmd.Start(); err != nil {
		c.t.Fatal(err)
	}
	c.t.Cleanup(func() {
		_ = r.cmd.Process.Kill()
		<-r.gone
		if strings.Contains(r.logs.String(), "DATA RACE") || strings.Contains(r.logs.String(), "no check had allowed") || c.t.Failed() {
			c.t.Errorf("replica %s:\n%s", name, tailOf(r.logs.String(), 6000))
		}
	})
	go func() {
		defer close(r.gone)
		lines := bufio.NewScanner(out)
		for lines.Scan() {
			if at, ok := strings.CutPrefix(lines.Text(), "mitoshi server listening on "); ok {
				r.addr <- at
			}
		}
		_ = r.cmd.Wait()
	}()
	return r
}

func tailOf(text string, n int) string { return text[max(0, len(text)-n):] }

func (r *replica) end(t *testing.T, sig os.Signal) {
	t.Helper()
	if err := r.cmd.Process.Signal(sig); err != nil {
		t.Fatal(err)
	}
	select {
	case <-r.gone:
	case <-time.After(replicaWait):
		t.Fatalf("replica %s does not stop", r.name)
	}
}

type visitor struct {
	t       *testing.T
	cookies map[string]string
}

func (v *visitor) ask(r *replica, method, target, body string) (*http.Response, string) {
	v.t.Helper()
	resp := v.open(v.t.Context(), r, method, target, body)
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		v.t.Fatal(err)
	}
	return resp, string(raw)
}

func (v *visitor) open(ctx context.Context, r *replica, method, target, body string) *http.Response {
	v.t.Helper()
	req, err := http.NewRequestWithContext(ctx, method, r.url+target, strings.NewReader(body))
	if err != nil {
		v.t.Fatal(err)
	}
	req.Host = replicaHost
	if method != http.MethodGet {
		req.Header.Set("Origin", "http://"+replicaHost)
		req.Header.Set("Content-Type", "application/json")
	}
	for name, value := range v.cookies {
		req.AddCookie(&http.Cookie{Name: name, Value: value})
	}
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		v.t.Fatal(err)
	}
	for _, c := range resp.Cookies() {
		if c.MaxAge < 0 || c.Value == "" {
			delete(v.cookies, c.Name)
			continue
		}
		v.cookies[c.Name] = c.Value
	}
	return resp
}

func (c *cluster) signIn(t *testing.T, login string, first, second *replica) *visitor {
	t.Helper()
	v := &visitor{t: t, cookies: map[string]string{}}
	resp, _ := v.ask(first, http.MethodGet, "/auth/login/github", "")
	at, err := url.Parse(resp.Header.Get("Location"))
	if err != nil || resp.StatusCode != http.StatusFound {
		t.Fatalf("sign-in on %s: %d %v", first.name, resp.StatusCode, err)
	}
	resp, body := v.ask(second, http.MethodGet, "/auth/callback?code="+login+"&state="+url.QueryEscape(at.Query().Get("state")), "")
	if resp.StatusCode != http.StatusSeeOther || strings.Contains(resp.Header.Get("Location"), "error") {
		t.Fatalf("callback on %s: %d %s %s", second.name, resp.StatusCode, resp.Header.Get("Location"), body)
	}
	return v
}

type feed struct {
	mu   sync.Mutex
	text strings.Builder
	over bool
}

func (f *feed) has(parts ...string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for line := range strings.Lines(f.text.String()) {
		if !slices.ContainsFunc(parts, func(p string) bool { return !strings.Contains(line, p) }) {
			return true
		}
	}
	return false
}

func (f *feed) ended() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.over
}

func (v *visitor) follow(r *replica) *feed {
	v.t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	v.t.Cleanup(cancel)
	resp := v.open(ctx, r, http.MethodGet, "/api/stream?repo="+replicaRepo, "")
	if resp.StatusCode != http.StatusOK {
		v.t.Fatalf("stream on %s: %d", r.name, resp.StatusCode)
	}
	f := &feed{}
	go func() {
		defer func() { _ = resp.Body.Close() }()
		lines := bufio.NewScanner(resp.Body)
		lines.Buffer(nil, 1<<20)
		for lines.Scan() {
			f.mu.Lock()
			f.text.WriteString(lines.Text() + "\n")
			f.mu.Unlock()
		}
		f.mu.Lock()
		f.over = true
		f.mu.Unlock()
	}()
	return f
}

func deliver(t *testing.T, r *replica, event, delivery string, payload any) string {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	mac := hmac.New(sha256.New, []byte(replicaHook))
	mac.Write(body)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, r.url+"/api/webhook", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	req.Header.Set("X-GitHub-Delivery", delivery)
	req.Header.Set("X-GitHub-Event", event)
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}
	resp, err := client.Do(req)
	if err != nil {
		t.Error(err)
		return ""
	}
	defer func() { _ = resp.Body.Close() }()
	var out struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || resp.StatusCode != http.StatusAccepted {
		t.Errorf("webhook on %s: %d %v", r.name, resp.StatusCode, err)
	}
	return out.Status
}

func (c *cluster) runHook(id int, action string) map[string]any {
	return map[string]any{"action": action, "repository": map[string]any{"full_name": replicaRepo}, "workflow_run": c.github.run(strconv.Itoa(id))}
}

func (c *cluster) count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := c.db.QueryRow(t.Context(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

const holders = `SELECT pid FROM pg_locks WHERE locktype = 'advisory' AND granted AND objsubid = 1
	AND database = (SELECT oid FROM pg_database WHERE datname = current_database())
	AND ((classid::bigint << 32) | objid::bigint) = $1`

func (c *cluster) held(t *testing.T, role leader.Role) []int {
	t.Helper()
	rows, err := c.db.Query(t.Context(), holders, leader.Key(role))
	if err != nil {
		t.Fatal(err)
	}
	pids, err := pgx.CollectRows(rows, pgx.RowTo[int])
	if err != nil {
		t.Fatal(err)
	}
	return pids
}

func (v *visitor) leads(r *replica, role leader.Role) bool {
	v.t.Helper()
	_, text := v.ask(r, http.MethodGet, "/metrics", "")
	if !strings.Contains(text, fmt.Sprintf("mitoshi_leader{role=%q}", role)) {
		v.t.Fatalf("no figure of the role %s on %s: %s", role, r.name, tailOf(text, 400))
	}
	return strings.Contains(text, fmt.Sprintf("mitoshi_leader{role=%q} 1", role))
}

func soon(t *testing.T, what string, ok func() bool) time.Duration {
	t.Helper()
	begin := time.Now()
	for time.Since(begin) < replicaWait {
		if ok() {
			return time.Since(begin)
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("it did not happen in %s: %s", replicaWait, what)
	return 0
}
