// Command mitoshi shows GitHub Actions runs live and turns them into AI-ready findings.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/versatile-sh/mitoshi/internal/cli"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/local"
	"github.com/versatile-sh/mitoshi/internal/mcp"
	"github.com/versatile-sh/mitoshi/internal/report"
	"github.com/versatile-sh/mitoshi/internal/sampler"
	"github.com/versatile-sh/mitoshi/internal/server"
	"github.com/versatile-sh/mitoshi/internal/tui"
)

var version = "dev"

type command struct {
	name    string
	summary string
	run     func(ctx context.Context, args []string, stdout, stderr io.Writer) int
}

type group struct {
	title    string
	commands []command
}

func groups() []group {
	return []group{
		{"On this machine", []command{
			{"serve", "the dashboard of your repositories", server.MainServe},
			{"watch", "the dashboard, opened on one run", server.MainWatch},
			{"tui", "the same runs in the terminal", tui.Main},
			{"analyze", "one run as data, a report or a prompt", report.Main},
			{"tests", "the tests in quarantine, also for a test runner", server.MainTests},
			{"mcp", "the same answers for an AI agent", mcp.Main},
			{"run", "run commands or a workflow job here, recorded", local.Main},
			{"extension", "write, check and list extensions", server.MainExtension},
			{"token", "the token to send data to a server", server.MainToken},
			{"app", "a GitHub App for serve, instead of your token", server.MainApp},
		}},
		{"In a job of GitHub Actions", []command{
			{"sample", "record CPU, memory, disk and tests while it runs", sampler.Main},
		}},
		{"For a team", []command{
			{"server", "the server of a team", server.MainServer},
			{"login", "sign in to it", server.MainLogin},
			{"logout", "sign out of it", server.MainLogout},
			{"auth", "test the sign-in providers of a configuration", server.MainAuth},
			{"access", "why somebody can or cannot read a repository", server.MainAccess},
			{"migrate", "apply the pending migrations of its database", server.MainMigrate},
			{"backup", "write a backup", server.MainBackup},
			{"restore", "restore one into an empty database", server.MainRestore},
			{"support-bundle", "one file to send when you ask for help", server.MainSupportBundle},
		}},
	}
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	os.Exit(run(ctx, os.Args[1:], os.Stdout, os.Stderr))
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) > 1 && args[0] == "help" {
		args = append(args[1:len(args):len(args)], "--help")
	}
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		usage(stdout)
		return 0
	}
	if args[0] == "version" || args[0] == "--version" {
		_, _ = fmt.Fprintln(stdout, "mitoshi", version)
		return 0
	}
	known := []string{"help", "version"}
	for _, g := range groups() {
		for _, c := range g.commands {
			if c.name == args[0] {
				return c.run(ctx, args[1:], stdout, stderr)
			}
			known = append(known, c.name)
		}
	}
	_, _ = fmt.Fprintf(stderr, "mitoshi: %s\nRun mitoshi to see the commands.\n", unknown(args[0], known))
	return 2
}

func unknown(word string, known []string) string {
	if _, _, _, err := github.ParseRunURL(word); err == nil {
		return "to open one run, use mitoshi watch " + word
	}
	if strings.HasPrefix(word, "-") {
		return "a command comes before its flags, for example mitoshi serve " + word
	}
	text := fmt.Sprintf("there is no command %q.", word)
	if near := cli.Closest(word, known); near != "" {
		text += " Did you mean " + near + "?"
	}
	return text
}

func usage(w io.Writer) {
	_, _ = fmt.Fprint(w, "Mitoshi shows the runs of GitHub Actions live, and finds what is slow, broken or flaky.\n\nStart here:\n  mitoshi serve --open\n")
	for _, g := range groups() {
		_, _ = fmt.Fprintf(w, "\n%s:\n", g.title)
		for _, c := range g.commands {
			_, _ = fmt.Fprintf(w, "  %-15s %s\n", c.name, c.summary)
		}
	}
	_, _ = fmt.Fprint(w, "\nmitoshi <command> --help shows its flags. mitoshi version prints the version.\n")
}
