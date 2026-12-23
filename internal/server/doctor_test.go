package server

import (
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/github/githubtest"
)

type gitHubForDoctor struct {
	scopes, runs string
	left         string
	status       int
}

func (g gitHubForDoctor) start(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if g.status != 0 {
			w.WriteHeader(g.status)
			return
		}
		if g.left == "" && githubtest.WithoutLimit(w, r) {
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-OAuth-Scopes", g.scopes)
		if g.left != "" {
			for name, value := range map[string]string{"Limit": "5000", "Remaining": g.left, "Reset": "1900000000", "Used": "1", "Resource": "core"} {
				w.Header().Set("X-RateLimit-"+name, value)
			}
		}
		switch r.URL.Path {
		case "/rate_limit":
			_, _ = w.Write([]byte(`{"resources":{"core":{"limit":5000,"remaining":` + g.left + `,"reset":1900000000}}}`))
		case "/user":
			_, _ = w.Write([]byte(`{"login":"octo-user"}`))
		case "/repos/acme/shop/actions/runs":
			_, _ = w.Write([]byte(g.runs))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func freeAddress(t *testing.T) string {
	t.Helper()
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	return ln.Addr().String()
}

func askDoctor(t *testing.T, apiURL, repo string, change func(*doctor)) (code int, out string) {
	t.Helper()
	var b strings.Builder
	d := &doctor{out: &b, getenv: os.Getenv, apiURL: apiURL, addr: freeAddress(t), state: filepath.Join(t.TempDir(), "state")}
	if change != nil {
		change(d)
	}
	code = d.run(t.Context(), repo)
	return code, b.String()
}

func entryOf(out, name string) string {
	at := regexp.MustCompile(`(?m)^  (ok|warn|fail|skipped) +` + regexp.QuoteMeta(name) + `( |$)`).FindStringIndex(out)
	if at == nil {
		return ""
	}
	rest := out[at[0]:]
	if end := regexp.MustCompile(`(?m)^  (ok|warn|fail|skipped) |^$`).FindAllStringIndex(rest, 2); len(end) == 2 {
		rest = rest[:end[1][0]]
	}
	return strings.Join(strings.Fields(rest), " ")
}

const aRun = `{"total_count":1,"workflow_runs":[{"id":7,"name":"ci","head_branch":"main","status":"completed","conclusion":"success","created_at":"2026-12-01T10:00:00Z","updated_at":"2026-12-01T10:05:00Z","run_attempt":1}]}`

func TestDoctorFindsNothingWrong(t *testing.T) {
	bareMachine(t)
	t.Setenv("GH_TOKEN", "a-token-for-the-test")
	code, out := askDoctor(t, gitHubForDoctor{scopes: "repo, workflow", left: "4321", runs: aRun}.start(t), "acme/shop", nil)
	if code != 0 || !strings.HasSuffix(out, "\nNothing is wrong.\n") || strings.Contains(out, "a-token-for-the-test") {
		t.Errorf("exit %d\n%s", code, out)
	}
	for name, want := range map[string]string{
		"configuration": "ok configuration none, and none is needed",
		"token":         "ok token the one in GH_TOKEN",
		"GitHub":        "ok GitHub answers octo-user; 4321 of 5000 requests are left until ",
		"repository":    "ok repository acme/shop, its newest run is ci on main",
		"store":         "ok store ",
		"address":       "ok address 127.0.0.1:",
	} {
		if got := entryOf(out, name); !strings.HasPrefix(got, want) {
			t.Errorf("%s: %q, want %q in\n%s", name, got, want, out)
		}
	}
	for line := range strings.Lines(out) {
		if len(line) > 81 && len(strings.Fields(line)) > 3 {
			t.Errorf("a long line: %q", line)
		}
	}
}

func TestDoctorTakesAGitHubThatCountsNoRequests(t *testing.T) {
	bareMachine(t)
	t.Setenv("GH_TOKEN", "a-token-for-the-test")
	code, out := askDoctor(t, gitHubForDoctor{scopes: "repo", runs: aRun}.start(t), "acme/shop", nil)
	if got, want := entryOf(out, "GitHub"), "ok GitHub answers octo-user; it sets no limit of requests"; code != 0 || got != want {
		t.Errorf("exit %d, %q, want %q\n%s", code, got, want, out)
	}
}

func TestDoctorSaysWhatIsWrongAndWhatHelps(t *testing.T) {
	const token = "a-token-for-the-test"
	repairs := regexp.MustCompile(`mitoshi [a-z]+|gh auth [a-z]+|--[a-z-]+|[A-Z]+_[A-Z_]+|\.github/workflows`)
	good := gitHubForDoctor{scopes: "repo", left: "10", runs: aRun}
	for name, c := range map[string]struct {
		token  string
		github gitHubForDoctor
		repo   string
		change func(t *testing.T, d *doctor)
		code   int
		entry  string
		want   []string
	}{
		"no token":                             {github: good, repo: "acme/shop", code: 1, entry: "token", want: []string{"fail token there is none", "gh auth login signs you in"}},
		"no token, so no repository":           {github: good, repo: "acme/shop", code: 1, entry: "repository", want: []string{"skipped repository acme/shop needs GitHub"}},
		"a token that GitHub refuses":          {token: token, github: gitHubForDoctor{status: http.StatusUnauthorized}, repo: "acme/shop", code: 1, entry: "GitHub", want: []string{"fail GitHub GitHub refused the token from GH_TOKEN", "Set a valid one there"}},
		"GitHub has a problem of its own":      {token: token, github: gitHubForDoctor{status: http.StatusBadGateway}, repo: "acme/shop", code: 1, entry: "GitHub", want: []string{"fail GitHub GitHub has a problem of its own", "mitoshi serve shows what was read before until then."}},
		"the address of a web page":            {token: token, github: gitHubForDoctor{status: http.StatusNotFound}, repo: "acme/shop", code: 1, entry: "GitHub", want: []string{"fail GitHub there is no API of GitHub at http://127.0.0.1:", "/api/v3. Give it with --api-url."}},
		"no requests left":                     {token: token, github: gitHubForDoctor{scopes: "repo", left: "0", runs: aRun}, repo: "acme/shop", code: 1, entry: "GitHub", want: []string{"fail GitHub answers octo-user; 0 of 5000 requests are left"}},
		"a token without private repositories": {token: token, github: gitHubForDoctor{scopes: "public_repo", left: "10", runs: aRun}, repo: "acme/shop", code: 0, entry: "GitHub", want: []string{"warn GitHub", "has no scope repo", "Set GH_TOKEN to a token that has it."}},
		"a repository that it cannot see":      {token: token, github: good, repo: "acme/none", code: 1, entry: "repository", want: []string{"fail repository acme/none: GitHub knows no such run or repository", "gh auth status shows which account is signed in."}},
		"a repository without runs":            {token: token, github: gitHubForDoctor{scopes: "repo", left: "10", runs: `{"total_count":0,"workflow_runs":[]}`}, repo: "acme/shop", code: 0, entry: "repository", want: []string{"warn repository acme/shop has no run of GitHub Actions yet"}},
		"no repository here":                   {token: token, github: good, code: 0, entry: "repository", want: []string{"skipped repository", "mitoshi doctor owner/name tries one."}},
		"a mistake in the configuration": {token: token, github: good, repo: "acme/shop", code: 1, entry: "configuration", want: []string{"fail configuration mitoshi.yaml:1: ", "mitoshi config check names every mistake."},
			change: func(t *testing.T, _ *doctor) { putFile(t, "mitoshi.yaml", "detector: 1\n") }},
		"a file that has to be named": {token: token, github: good, repo: "acme/shop", code: 1, entry: "configuration", want: []string{"fail configuration mitoshi.yaml declares external detectors; pass it with --config", "mitoshi serve --config mitoshi.yaml takes it."},
			change: func(t *testing.T, _ *doctor) {
				putFile(t, "mitoshi.yaml", "detectors:\n  - { exec: true, id: \"EXT:own\" }\n")
			}},
		"a secret that is not set": {token: token, github: good, repo: "acme/shop", code: 1, entry: "configuration", want: []string{"fail configuration other.yaml:1: sink slack-1: environment variable TEAM_CHAT_URL is empty", "mitoshi config check other.yaml names all that is missing."},
			change: func(t *testing.T, d *doctor) {
				putFile(t, "other.yaml", "sinks: [{ type: slack, url_env: TEAM_CHAT_URL }]\n")
				d.file = "other.yaml"
			}},
		"the file of a team server": {token: token, github: good, repo: "acme/shop", code: 1, entry: "configuration", want: []string{"fail configuration mitoshi.yaml is the file of a team server"},
			change: func(t *testing.T, _ *doctor) {
				putFile(t, "mitoshi.yaml", "public_url: https://x.example\norg: acme\n")
			}},
		"a store that is a file": {token: token, github: good, repo: "acme/shop", code: 1, entry: "store", want: []string{"cannot be written", "mitoshi serve --store file:<folder> keeps it in another place."},
			change: func(t *testing.T, d *doctor) {
				d.state = filepath.Join(t.TempDir(), "taken")
				putFile(t, d.state, "")
			}},
		"an address of another machine": {token: token, github: good, repo: "acme/shop", code: 1, entry: "address", want: []string{"fail address listen tcp 192.0.2.1:7788", "mitoshi serve --addr 127.0.0.1:0 takes a free one."},
			change: func(_ *testing.T, d *doctor) { d.addr = "192.0.2.1:7788" }},
		"a secret in the place of its name": {token: token, github: good, repo: "acme/shop", code: 1, entry: "configuration", want: []string{"fail configuration mitoshi.yaml:1: sink: url_env must name an environment variable"},
			change: func(t *testing.T, _ *doctor) {
				putFile(t, "mitoshi.yaml", "sinks: [{ type: slack, url_env: \"https://hooks.example/"+token+"\" }]\n")
			}},
		"another program at the address": {token: token, github: good, repo: "acme/shop", code: 0, entry: "address", want: []string{"warn address another program uses 127.0.0.1:", "mitoshi serve --addr 127.0.0.1:0 takes a free one."},
			change: func(t *testing.T, d *doctor) {
				srv := httptest.NewServer(http.NotFoundHandler())
				t.Cleanup(srv.Close)
				d.addr = strings.TrimPrefix(srv.URL, "http://")
			}},
	} {
		t.Run(name, func(t *testing.T) {
			bareMachine(t)
			t.Setenv("GH_TOKEN", c.token)
			code, out := askDoctor(t, c.github.start(t), c.repo, func(d *doctor) {
				if c.change != nil {
					c.change(t, d)
				}
			})
			got := entryOf(out, c.entry)
			for i := range len(token) - 5 {
				if strings.Contains(out, token[i:i+6]) {
					t.Errorf("a part of the token is printed:\n%s", out)
					break
				}
			}
			for _, name := range []string{"configuration", "token", "GitHub", "repository", "store", "address"} {
				if entry := entryOf(out, name); (strings.HasPrefix(entry, "fail ") || strings.HasPrefix(entry, "warn ")) && !repairs.MatchString(entry) {
					t.Errorf("nothing says how to repair %q", entry)
				}
			}
			for _, want := range c.want {
				if !strings.Contains(got, want) {
					t.Errorf("no %q in %q", want, got)
				}
			}
			if code != c.code || strings.Contains(out, "Nothing is wrong.") == (code == 1) || strings.Contains(out, " to repair.") != (code == 1) {
				t.Errorf("exit %d\n%s", code, out)
			}
		})
	}
}

func TestDoctorLeavesNothingBehind(t *testing.T) {
	bareMachine(t)
	dir := t.TempDir()
	if err := tryToWrite(filepath.Join(dir, "not", "there", "yet")); err != nil {
		t.Fatal(err)
	}
	if left, err := os.ReadDir(dir); err != nil || len(left) > 0 {
		t.Errorf("%v, left behind: %v", err, left)
	}
}

func TestDoctorTakesOneRepository(t *testing.T) {
	bareMachine(t)
	for _, args := range [][]string{{"shop"}, {"acme/shop", "acme/cart"}} {
		var out, errs strings.Builder
		if code := MainDoctor(os.Getenv)(t.Context(), args, &out, &errs); code != 2 || out.Len() > 0 || !strings.Contains(errs.String(), "it takes one repository, as owner/name.") {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", args, code, out.String(), errs.String())
		}
	}
}
