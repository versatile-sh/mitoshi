package server

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github/githubtest"
	"github.com/versatile-sh/mitoshi/internal/runref"
	"github.com/versatile-sh/mitoshi/internal/server/core"
)

func TestServeSaysWhereItIsAndWhatItFollows(t *testing.T) {
	t.Parallel()
	const base = "http://127.0.0.1:7788"
	for name, c := range map[string]struct {
		in   greeting
		want string
	}{
		"every repository": {
			greeting{base: base, account: "octocat", source: "gh", most: 100},
			`mitoshi listening on http://127.0.0.1:7788
  repositories  all that octocat can see, at most 100
  github        octocat, with the token of the gh CLI
  to stop       Ctrl+C
`,
		},
		"some, and those of an owner, with a token of the environment": {
			greeting{base: base, source: "MITOSHI_TOKEN", most: 20, owners: []string{"acme", "widgets"}, repos: []string{"a/a", "b/b", "c/c", "d/d", "e/e"}},
			`mitoshi listening on http://127.0.0.1:7788
  repositories  a/a, b/b, c/c and 2 more, and those of acme, widgets that your token can see, at most 20
  github        the token in MITOSHI_TOKEN
  to stop       Ctrl+C
`,
		},
		"one run, for another machine, without a token file": {
			greeting{base: base, page: "run/a/a/5/1", access: "key", repos: []string{"a/a"}, account: "octocat", source: "gh", app: "acme-ci", ingest: "secret"},
			`mitoshi listening on http://127.0.0.1:7788
  run           http://127.0.0.1:7788/run/a/a/5/1
  sign in       http://127.0.0.1:7788/?access=key for one new browser; those already signed in stay in
  repositories  a/a
  github        the app acme-ci in its organizations, else the token of the gh CLI
  ingest token  secret as MITOSHI_INGEST_TOKEN on a runner; its file could not be written
  to stop       Ctrl+C
`,
		},
		"only an app": {
			greeting{base: base, app: "acme-ci", repos: []string{"a/a", "b/b"}},
			`mitoshi listening on http://127.0.0.1:7788
  repositories  a/a, b/b
  github        the app acme-ci
  to stop       Ctrl+C
`,
		},
		"a build without its pages": {
			greeting{base: base, repos: []string{"a/a"}, app: "acme-ci", bare: true},
			`mitoshi listening on http://127.0.0.1:7788
  repositories  a/a
  github        the app acme-ci
  dashboard     none in this build; the page says how to get it
  to stop       Ctrl+C
`,
		},
		"no token and nothing to follow": {
			greeting{base: base},
			`mitoshi listening on http://127.0.0.1:7788
  repositories  only the runs of this machine, from mitoshi run
  github        not signed in
  to stop       Ctrl+C
`,
		},
		"no token yet": {
			greeting{base: base, repos: []string{"a/a"}, most: 100},
			`mitoshi listening on http://127.0.0.1:7788
  repositories  a/a, and all that you can see, at most 100, as soon as you are signed in
  github        not signed in
  to stop       Ctrl+C
`,
		},
		"in a container that lets nobody in": {
			greeting{base: base, source: "GH_TOKEN", repos: []string{"a/a"}, boxed: true},
			`mitoshi listening on http://127.0.0.1:7788
  repositories  a/a
  github        the token in GH_TOKEN
  container     only this container can open that address; --addr 0.0.0.0:7788 --allow-remote lets your browser in
  to stop       Ctrl+C
`,
		},
	} {
		var out strings.Builder
		if c.in.write(&out); out.String() != c.want {
			t.Errorf("%s:\n%s", name, out.String())
		}
	}
}

func TestABusyPortNamesWhoHoldsIt(t *testing.T) {
	t.Parallel()
	mitoshi := httptest.NewServer(New(Deps{Hub: newFakeHub(), UI: testUI}, Options{Mode: core.ModeLocal}).Handler())
	defer mitoshi.Close()
	other := httptest.NewServer(http.NotFoundHandler())
	defer other.Close()
	for url, want := range map[string]string{
		mitoshi.URL: "it is already running on " + mitoshi.URL + ". Open that, or start a second one: --addr 127.0.0.1:0 takes a free port.",
		other.URL:   "another program uses " + strings.TrimPrefix(other.URL, "http://") + ". --addr 127.0.0.1:0 takes a free port.",
	} {
		addr := strings.TrimPrefix(url, "http://")
		_, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", addr)
		if err == nil {
			t.Fatal("the port was free")
		}
		if got := whyNotListening(context.Background(), addr, err); got != want {
			t.Errorf("%s: %q", url, got)
		}
	}
	var out, errb strings.Builder
	addr := strings.TrimPrefix(other.URL, "http://")
	if code := MainServe(context.Background(), []string{"--addr", addr}, &out, &errb); code != 1 || out.Len() != 0 || !strings.HasPrefix(errb.String(), "mitoshi: another program uses "+addr) {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out.String(), errb.String())
	}
	if _, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "256.0.0.1:1"); whyNotListening(context.Background(), "256.0.0.1:1", err) != err.Error() {
		t.Error("another error lost its text")
	}
}

func TestServeLogsRequestsOnlyWhenAsked(t *testing.T) {
	t.Parallel()
	for verbose, want := range map[bool]string{false: "level=WARN msg=late", true: "level=INFO msg=request route=/"} {
		var out strings.Builder
		log := localLogger(&out, verbose)
		log.Info("request", "route", "/")
		log.Warn("late")
		first, _, _ := strings.Cut(out.String(), "\n")
		clock, text, _ := strings.Cut(first, " ")
		if _, err := time.Parse("time=15:04:05", clock); err != nil || text != want {
			t.Errorf("verbose %v: %q", verbose, out.String())
		}
	}
}

func TestServeAndWatchSayWhatToTypeInstead(t *testing.T) {
	t.Chdir(t.TempDir())
	const forms = "give the address or the number of a run, a pull request (owner/name#12), owner/name for its newest run, or nothing in a clone of it."
	const run = "https://github.com/acme/api/actions/runs/5"
	for _, c := range []struct {
		main func(context.Context, []string, *strings.Builder) int
		args []string
		want string
	}{
		{serveTo, []string{run}, "mitoshi serve: to open one run, use mitoshi watch " + run},
		{serveTo, []string{"acme/api"}, "mitoshi serve: to follow one repository, use --repo acme/api."},
		{serveTo, []string{"acme/api#5"}, "mitoshi serve: to open one run, use mitoshi watch acme/api#5"},
		{serveTo, []string{"acme"}, "mitoshi serve: to follow one repository, use --repo owner/name."},
		{watchTo, nil, "mitoshi watch: this folder is no git repository; " + forms},
		{watchTo, []string{"acme"}, `mitoshi watch: "acme" names no run; ` + forms},
	} {
		var errb strings.Builder
		code := c.main(context.Background(), c.args, &errb)
		if first, _, _ := strings.Cut(errb.String(), "\n"); code != 2 || first != c.want {
			t.Errorf("%q: exit %d, %q", c.args, code, errb.String())
		}
	}
}

func TestWatchFindsTheRunOfAPullRequest(t *testing.T) {
	t.Setenv("MITOSHI_TOKEN", "test-token")
	api := githubtest.Serve(t).URL
	var said strings.Builder
	got, err := lookUp(t.Context(), api, runref.Target{Repo: githubtest.Repo, Pull: githubtest.Pull}, &said)
	if want := (runref.Target{Repo: githubtest.Repo, ID: githubtest.RunID, Attempt: 1}); err != nil || got != want {
		t.Errorf("watch opens %+v, %v, want %+v", got, err, want)
	}
	if said.String() != "mitoshi watch: CI of o/calc on main (027eb08), run 71.\n" {
		t.Errorf("it says %q", said.String())
	}
	if _, err := lookUp(t.Context(), api, runref.Target{Repo: githubtest.Private}, &said); err == nil || !strings.HasPrefix(err.Error(), "GitHub knows no such run or repository") {
		t.Errorf("a repository that cannot be read: %v", err)
	}
}

func serveTo(ctx context.Context, args []string, errb *strings.Builder) int {
	return MainServe(ctx, args, errb, errb)
}

func watchTo(ctx context.Context, args []string, errb *strings.Builder) int {
	return MainWatch(ctx, args, errb, errb)
}
