package server

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cli"
	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/local"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/quarantine"
	"github.com/versatile-sh/mitoshi/internal/remote"
	"github.com/versatile-sh/mitoshi/internal/report"
	"github.com/versatile-sh/mitoshi/internal/runref"
	"github.com/versatile-sh/mitoshi/internal/server/api"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

const (
	testsWait  = time.Minute
	testsPause = 2 * time.Second
	testsSince = "7d"
)

type testsTool struct {
	getenv config.Env
	now    func() time.Time
}

// MainTests makes mitoshi tests, which prints the tests of a repository that fail most, are slowest or are flaky as a running server knows them, and mitoshi tests quarantine list.
func MainTests(getenv config.Env, now func() time.Time) func(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	return testsTool{getenv: getenv, now: now}.main
}

func (t testsTool) main(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	c := cli.New("tests", "[<owner/name>] | quarantine list", "Prints the tests of a repository that fail most, are slowest or are flaky, from the server that runs on this machine. With quarantine list it prints the tests that are set aside, for a person, a script or a test runner that skips them.").
		Example("mitoshi tests", "the tests of the repository you are in, while mitoshi serve runs").
		Example("mitoshi tests owner/name --since 30d", "another repository, a longer time").
		Example("mitoshi tests quarantine list", "the tests that are set aside, by whom, why and until when").
		Example(`go test -skip "$(mitoshi tests quarantine list --format go)" ./...`, "run all other tests").First("repo", "since", "format", "server")
	repo := c.String("repo", t.getenv("GITHUB_REPOSITORY"), "the repository, as `owner/name` (default $GITHUB_REPOSITORY, else the one of this folder)")
	since := c.String("since", testsSince, "how far back to look, as a `time` such as 24h, 30d or 2026-12-01T00:00:00Z")
	format := c.String("format", "table", "`form` of the list: table or json, and for the quarantine also "+strings.Join(quarantine.Formats()[2:], ", "))
	server := c.String("server", "", "`URL` of the server (default "+local.DefaultServer+"; the quarantine is read from the store)")
	dsn := c.String("store", "", "read the quarantine from the store of mitoshi serve at this `place` (default the one that serve uses)")
	words, code, ok := c.Read(args, stdout, stderr)
	aside := slices.Contains(words, "quarantine")
	switch {
	case !ok:
		return code
	case aside && !slices.Equal(words, []string{"quarantine", "list"}):
		return c.Misuse(stderr, "it is mitoshi tests quarantine list.")
	case !aside && len(words) == 1:
		*repo = words[0]
	case !aside && len(words) > 1:
		return c.Misuse(stderr, "it takes one repository, as owner/name.")
	}
	if *repo == "" {
		here, err := runref.Folder(ctx, ".")
		if err != nil {
			return c.Misuse(stderr, "name a repository, as owner/name: "+cli.Sentence(err))
		}
		*repo = here.Repo
	}
	forms := []string{"table", "json"}
	if aside {
		forms = quarantine.Formats()
	}
	switch {
	case !httpx.ValidRepo(*repo):
		return c.Misuse(stderr, fmt.Sprintf("a repository is written owner/name, not %q.", *repo))
	case !slices.Contains(forms, *format):
		return c.Misuse(stderr, cli.Sentence(cli.Choice("--format", *format, forms)))
	case aside && *server != "" && *dsn != "":
		return c.Misuse(stderr, "--server and --store are two places, give one.")
	case aside:
		return t.printQuarantine(ctx, *repo, *server, *dsn, *format, stdout, stderr)
	case *dsn != "":
		return c.Misuse(stderr, "--store goes with quarantine list. The other lists come from a running server.")
	case !isSince(*since):
		return c.Misuse(stderr, fmt.Sprintf("--since takes a span such as 24h or 30d, or a time such as 2026-12-01T00:00:00Z, not %q.", *since))
	}
	list := testList{testsTool: t, repo: *repo, since: *since, server: cmp.Or(*server, local.DefaultServer), json: *format == "json", pause: testsPause}
	if err := list.print(ctx, stdout, stderr); err != nil {
		say(stderr, "mitoshi: tests:", err)
		return 1
	}
	return 0
}

func isSince(word string) bool {
	_, err := time.Parse(time.RFC3339, word)
	_, span := api.RelativeSpan(word)
	return err == nil || span
}

type testList struct {
	testsTool
	repo, since, server string
	json                bool
	pause               time.Duration
}

func (t testList) print(ctx context.Context, stdout, stderr io.Writer) error {
	c, err := t.client()
	if err != nil {
		return err
	}
	rep, err := t.read(ctx, c, stderr)
	if err != nil {
		return t.explain(err)
	}
	if t.json {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(rep)
	}
	return report.WriteTests(stdout, t.repo, t.since, rep, cli.ScreenOf(stdout, t.getenv))
}

func (t testList) client() (*remote.Client, error) {
	at, err := local.ValidateServer(t.server)
	if err != nil {
		return remote.Open(t.server, t.getenv, os.UserHomeDir, t.now())
	}
	return remote.New(at, remote.Credential{Session: local.FileToken(at, t.getenv, os.ReadFile)}), nil
}

func (t testList) read(ctx context.Context, c *remote.Client, stderr io.Writer) (model.TestsReport, error) {
	ctx, stop := context.WithTimeout(ctx, testsWait)
	defer stop()
	for told := false; ; told = true {
		rep, err := c.Tests(ctx, t.repo, t.since)
		if err != nil || rep.Coverage.Pending == 0 {
			return rep, err
		}
		if !told {
			say(stderr, "mitoshi: tests: the server still reads the test reports of", rep.Coverage.Pending, "runs")
		}
		select {
		case <-ctx.Done():
			return rep, nil
		case <-time.After(t.pause):
		}
	}
}

func (t testList) explain(err error) error {
	if se, ok := errors.AsType[*remote.StatusError](err); ok && se.Code == http.StatusNotFound {
		return fmt.Errorf("the server at %s does not follow %s, or you cannot read it. mitoshi serve --repo %s follows it", t.server, t.repo, t.repo)
	}
	if _, ok := errors.AsType[*net.OpError](err); ok && t.server == local.DefaultServer {
		return fmt.Errorf("no server of yours is on %s. Start mitoshi serve --repo %s in another terminal, or give the address of the one you use with --server", t.server, t.repo)
	}
	return err
}
