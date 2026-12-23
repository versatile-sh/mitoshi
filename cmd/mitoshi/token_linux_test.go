package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

const (
	ghScript = "#!/bin/sh\necho asked >> \"$0.asked\"\nread -r token < \"$0.token\"\nread -r code < \"$0.code\"\necho \"$token\"\necho \"$token\" >&2\nexit \"$code\"\n"
	exactRun = "https://github.com/o/calc/actions/runs/71"
	repeated = "not with Bearer [token]"
)

var listening = regexp.MustCompile(`(?:http://|listening on )(127\.0\.0\.1:\d+)`)

type screen struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func (s *screen) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.text.Write(p)
}

func (s *screen) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.text.String()
}

func (s *screen) says(text string) bool {
	return strings.Contains(strings.Join(strings.Fields(s.String()), " "), text)
}

type signedInMachine struct {
	token, bin, home string
}

func newSignedInMachine(t *testing.T, code int) signedInMachine {
	t.Helper()
	m := signedInMachine{token: "madeup" + rand.Text(), bin: t.TempDir(), home: t.TempDir()}
	for name, text := range map[string]string{"gh": ghScript, "gh.token": m.token + "\n", "gh.code": strconv.Itoa(code) + "\n"} {
		if err := os.WriteFile(filepath.Join(m.bin, name), []byte(text), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"state", "config", "cache", "run", "tmp"} {
		if err := os.Mkdir(filepath.Join(m.home, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return m
}

func (m signedInMachine) start(t *testing.T, in io.Reader, env []string, args ...string) (*exec.Cmd, *screen) {
	t.Helper()
	at := func(name string) string { return filepath.Join(m.home, name) }
	said := &screen{}
	cmd := exec.CommandContext(t.Context(), os.Args[0], args...)
	cmd.Dir, cmd.Stdin, cmd.Stdout, cmd.Stderr = m.home, in, said, said
	cmd.Env = append([]string{
		startedAlone + "=1", "PATH=" + m.bin, "HOME=" + m.home, "TERM=dumb", "XDG_STATE_HOME=" + at("state"), "XDG_CONFIG_HOME=" + at("config"),
		"XDG_CACHE_HOME=" + at("cache"), "XDG_RUNTIME_DIR=" + at("run"), "TMPDIR=" + at("tmp"),
	}, env...)
	if args[0] == "tui" {
		shown, terminal := newTerminal(t)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = terminal, terminal, terminal
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
		go func() { _, _ = io.Copy(said, shown) }()
		defer func() { _ = terminal.Close() }()
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	return cmd, said
}

func (m signedInMachine) search(t *testing.T, where, text string) {
	t.Helper()
	secret := strings.TrimPrefix(m.token, "madeup")
	for _, part := range []string{secret[:len(secret)/2], secret[len(secret)/2:]} {
		if at := strings.Index(text, part); at >= 0 {
			t.Errorf("%s holds the token: %s", where, strings.ReplaceAll(text[max(0, at-200):at+len(part)], m.token, "<HERE>"))
		}
	}
}

func (m signedInMachine) searchFiles(t *testing.T) (files int) {
	t.Helper()
	err := filepath.WalkDir(m.home, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files++
		m.search(t, strings.TrimPrefix(path, m.home), path+"\n"+string(raw))
		return nil
	})
	if err != nil {
		t.Error(err)
	}
	return files
}

func (m signedInMachine) wasAsked() bool {
	_, err := os.Stat(filepath.Join(m.bin, "gh.asked"))
	return err == nil
}

type brokenGitHub struct {
	url  string
	sent atomic.Int64
	came chan struct{}
}

func newBrokenGitHub(t *testing.T, token string, faults ...http.HandlerFunc) *brokenGitHub {
	t.Helper()
	g := &brokenGitHub{came: make(chan struct{}, 1)}
	var turn atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "Bearer "+token {
			g.sent.Add(1)
			select {
			case g.came <- struct{}{}:
			default:
			}
		}
		faults[int(turn.Add(1)-1)%len(faults)](w, r)
	}))
	t.Cleanup(srv.Close)
	g.url = srv.URL
	return g
}

func repeats(code int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		text := "not with " + r.Header.Get("Authorization")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(map[string]any{"message": text, "errors": []any{map[string]string{"message": text}}})
	}
}

func hangsUp(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }

func neverAnswers(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }

func answersAPage(w http.ResponseWriter, r *http.Request) {
	_, _ = fmt.Fprintf(w, "<p>%s</p>", r.Header.Get("Authorization"))
}

func everyFault() []http.HandlerFunc {
	return []http.HandlerFunc{
		repeats(http.StatusUnauthorized), repeats(http.StatusForbidden), repeats(http.StatusOK), repeats(http.StatusInternalServerError), hangsUp, answersAPage,
	}
}

func TestACommandThatFailsNeverSaysTheTokenOfTheGitHubCLI(t *testing.T) {
	t.Parallel()
	job := []string{"GITHUB_REPOSITORY=o/calc", "GITHUB_RUN_ID=71", "GITHUB_RUN_ATTEMPT=1", "RUNNER_NAME=r", "GITHUB_SHA=" + strings.Repeat("a", 40)}
	calls := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}` + "\n"
	for i := range everyFault() {
		calls += fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"get_run","arguments":{"url":"https://github.com/o/calc/actions/runs/%d"}}}`+"\n", i+2, i+71)
	}
	for name, c := range map[string]struct {
		args   []string
		env    []string
		in     string
		faults []http.HandlerFunc
		says   string
	}{
		"doctor, refused":             {args: []string{"doctor", "o/calc", "--addr", "127.0.0.1:0"}, faults: []http.HandlerFunc{repeats(http.StatusUnauthorized)}, says: repeated},
		"doctor, a broken server":     {args: []string{"doctor", "o/calc", "--addr", "127.0.0.1:0"}, faults: []http.HandlerFunc{repeats(http.StatusInternalServerError)}, says: repeated},
		"doctor, a broken connection": {args: []string{"doctor", "o/calc", "--addr", "127.0.0.1:0"}, faults: []http.HandlerFunc{hangsUp}, says: "GitHub"},
		"analyze, refused":            {args: []string{"analyze", exactRun}, faults: []http.HandlerFunc{repeats(http.StatusUnauthorized)}, says: repeated},
		"analyze, not allowed":        {args: []string{"analyze", exactRun}, faults: []http.HandlerFunc{repeats(http.StatusForbidden)}, says: repeated},
		"analyze, another answer":     {args: []string{"analyze", exactRun}, faults: []http.HandlerFunc{answersAPage}, says: "mitoshi analyze"},
		"analyze, a run to find":      {args: []string{"analyze", "o/calc#12"}, faults: everyFault(), says: repeated},
		"watch":                       {args: []string{"watch", "o/calc#12", "--addr", "127.0.0.1:0"}, faults: everyFault(), says: repeated},
		"tui":                         {args: []string{"tui", exactRun}, faults: []http.HandlerFunc{repeats(http.StatusUnauthorized)}, says: repeated},
		"mcp":                         {args: []string{"mcp", "--no-report"}, in: calls, faults: everyFault(), says: repeated},
		"sample":                      {args: []string{"sample", "--relay", "checkrun", "--interval", "50ms"}, env: job, faults: everyFault(), says: "falling back to the artifact only"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			m := newSignedInMachine(t, 0)
			hub := newBrokenGitHub(t, m.token, c.faults...)
			cmd, said := m.start(t, strings.NewReader(c.in), append(c.env, "GITHUB_API_URL="+hub.url), c.args...)
			if c.args[0] == "sample" || c.args[0] == "tui" {
				stopWhen(t, cmd, said, c.says)
			} else {
				_ = cmd.Wait()
			}
			if hub.sent.Load() == 0 || !said.says(c.says) {
				t.Errorf("%d requests came with the token, and it said:\n%s", hub.sent.Load(), said)
			}
			m.search(t, "what it said", said.String())
			m.searchFiles(t)
		})
	}
}

func stopWhen(t *testing.T, cmd *exec.Cmd, said *screen, text string) {
	t.Helper()
	for end := time.Now().Add(30 * time.Second); !said.says(text); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Errorf("it never said %q:\n%s", text, said)
			break
		}
	}
	_ = cmd.Process.Signal(syscall.SIGTERM)
	late := time.AfterFunc(10*time.Second, func() { _ = cmd.Process.Signal(syscall.SIGQUIT) })
	_ = cmd.Wait()
	if !late.Stop() {
		t.Errorf("it went on for ten seconds after it was told to stop:\n%s", said)
	}
}

func TestAServerWhoseGitHubFailsNeverSaysTheTokenOfTheGitHubCLI(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		args []string
		says string
	}{
		"serve":  {[]string{"serve", "--addr", "127.0.0.1:0", "--sync", "background", "--fast", "100ms", "--slow", "100ms", "--repo", "o/calc", "--verbose"}, repeated},
		"server": {[]string{"server", "--config", "team.json"}, "login required"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			m := newSignedInMachine(t, 0)
			hub := newBrokenGitHub(t, m.token, everyFault()...)
			team, err := json.Marshal(map[string]any{
				"listen": "127.0.0.1:0", "public_url": "http://127.0.0.1", "store": "file:" + filepath.Join(m.home, "state"), "repos": []string{"o/calc"},
				"session_key_env": "MITOSHI_SESSION_KEY", "github": map[string]any{
					"api_url": hub.url, "client_id": "cid", "client_secret_env": "MITOSHI_CLIENT_SECRET", "webhook_secret_env": "MITOSHI_WEBHOOK_SECRET",
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(m.home, "team.json"), team, 0o600); err != nil {
				t.Fatal(err)
			}
			env := []string{"GITHUB_API_URL=" + hub.url}
			for _, name := range []string{"MITOSHI_SESSION_KEY", "MITOSHI_CLIENT_SECRET", "MITOSHI_WEBHOOK_SECRET"} {
				env = append(env, name+"="+rand.Text()+rand.Text())
			}
			cmd, said := m.start(t, nil, env, c.args...)
			answers := askEverything(t, addressOf(t, said))
			_ = cmd.Process.Signal(syscall.SIGTERM)
			_ = cmd.Wait()
			if hub.sent.Load() == 0 || !strings.Contains(answers+said.String(), c.says) {
				t.Errorf("%d requests came with the token, and nobody said %q:\n%s", hub.sent.Load(), c.says, said)
			}
			m.search(t, "an answer of the server", answers)
			m.search(t, "the log", said.String())
			if m.searchFiles(t) == 0 {
				t.Error("the server wrote no file, so nothing was searched")
			}
		})
	}
}

func addressOf(t *testing.T, said *screen) string {
	t.Helper()
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if at := listening.FindStringSubmatch(said.String()); at != nil {
			return "http://" + at[1]
		}
	}
	t.Fatalf("the server does not listen:\n%s", said)
	return ""
}

func askEverything(t *testing.T, base string) string {
	t.Helper()
	golden, err := os.ReadFile("../../internal/server/testdata/routes.golden")
	if err != nil {
		t.Fatal(err)
	}
	table, err := os.ReadFile("../../internal/server/query/reads.json")
	if err != nil {
		t.Fatal(err)
	}
	var known struct {
		Reads map[string]struct {
			Takes []string `json:"takes"`
		} `json:"reads"`
	}
	if err := json.Unmarshal(table, &known); err != nil || len(known.Reads) == 0 {
		t.Fatalf("%d reads, %v", len(known.Reads), err)
	}
	id := strings.Repeat("ab", 16)
	values := map[string]string{
		"repo": "o/calc", "id": "71", "attempt": "1", "job": "710", "number": "12", "line": "1", "n": "1", "query": "x", "name": "x", "view": "/",
		"panel": "x:y", "workflow": "ci.yml", "key": "polling", "provider": "github", "test": id, "media": id, "error": id,
	}
	fill := strings.NewReplacer("{owner}", "o", "{name}", "calc", "{repo}", "calc", "{id}", "71", "{$}", "", "{file}", "x", "{provider}", "x")
	paths := map[string]bool{}
	for line := range strings.Lines(string(golden)) {
		if path, ok := strings.CutPrefix(strings.TrimSpace(line), "GET "); ok {
			asked := url.Values{}
			for _, name := range known.Reads[path].Takes {
				if v := values[name]; v != "" {
					asked.Set(name, v)
				}
			}
			paths[fill.Replace(path)+"?"+asked.Encode()] = true
		}
	}
	all, places := &screen{}, make(chan struct{}, 8)
	var asked sync.WaitGroup
	for path := range paths {
		asked.Go(func() {
			places <- struct{}{}
			defer func() { <-places }()
			ctx, stop := context.WithTimeout(t.Context(), 3*time.Second)
			defer stop()
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
			if err != nil {
				t.Error(err)
				return
			}
			resp, err := http.DefaultTransport.RoundTrip(req)
			if err != nil {
				return
			}
			defer func() { _ = resp.Body.Close() }()
			body, _ := io.ReadAll(resp.Body)
			if strings.Contains(string(body), "unknown parameter") {
				t.Errorf("%s was not asked as a person asks it: %s", path, body)
			}
			_, _ = fmt.Fprintln(all, path, resp.Status, resp.Header, string(body))
		})
	}
	asked.Wait()
	return all.String()
}

func TestACrashNeverPrintsTheTokenOfTheGitHubCLI(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{
		{"doctor", "o/calc", "--addr", "127.0.0.1:0"}, {"analyze", exactRun}, {"serve", "--addr", "127.0.0.1:0", "--repo", "o/calc"},
	} {
		t.Run(args[0], func(t *testing.T) {
			t.Parallel()
			m := newSignedInMachine(t, 0)
			hub := newBrokenGitHub(t, m.token, neverAnswers)
			cmd, said := m.start(t, nil, []string{"GITHUB_API_URL=" + hub.url}, args...)
			select {
			case <-hub.came:
			case <-time.After(30 * time.Second):
				t.Errorf("it never asked GitHub:\n%s", said)
			}
			for _, name := range []string{"cmdline", "environ"} {
				raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/%s", cmd.Process.Pid, name))
				if err != nil || len(raw) == 0 {
					t.Errorf("%s: %d bytes, %v", name, len(raw), err)
				}
				m.search(t, "the "+name+" of the process", string(raw))
			}
			_ = cmd.Process.Signal(syscall.SIGQUIT)
			_ = cmd.Wait()
			if text := said.String(); !strings.Contains(text, "SIGQUIT") || !strings.Contains(text, "github.(*Client).do(") {
				t.Errorf("the text of the crash does not name the place where the token is:\n%s", text)
			}
			m.search(t, "the text of the crash", said.String())
			m.searchFiles(t)
		})
	}
}

func TestATokenThatTheGitHubCLIPrintsBeforeItFailsIsNotRepeated(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"doctor", "o/calc", "--addr", "127.0.0.1:0"}, {"analyze", exactRun}, {"watch", "o/calc#12", "--addr", "127.0.0.1:0"}} {
		t.Run(args[0], func(t *testing.T) {
			t.Parallel()
			m := newSignedInMachine(t, 1)
			cmd, said := m.start(t, nil, nil, args...)
			_ = cmd.Wait()
			if !m.wasAsked() || !strings.Contains(said.String(), "gh auth login") {
				t.Errorf("gh was asked: %t, and it said:\n%s", m.wasAsked(), said)
			}
			m.search(t, "what it said", said.String())
			m.searchFiles(t)
		})
	}
}

func TestTheSupportBundleNeverAsksForTheTokenOfTheGitHubCLI(t *testing.T) {
	t.Parallel()
	m := newSignedInMachine(t, 0)
	for name, text := range map[string]string{"team.json": `{"listen":"127.0.0.1:0","repos":["o/calc"]}`, "log.txt": `{"level":"WARN","msg":"no answer"}` + "\n"} {
		if err := os.WriteFile(filepath.Join(m.home, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cmd, said := m.start(t, nil, nil, "support-bundle", "--config", "team.json", "--log", "log.txt", "--out", "bundle.zip")
	if err := cmd.Wait(); err != nil || m.wasAsked() {
		t.Errorf("gh was asked: %t, %v:\n%s", m.wasAsked(), err, said)
	}
	m.search(t, "what it said", said.String())
}
