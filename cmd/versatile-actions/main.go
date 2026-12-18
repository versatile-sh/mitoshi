// Command versatile-actions shows GitHub Actions runs live and turns them into AI-ready findings.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/versatile-sh/versatile-actions/internal/local"
	"github.com/versatile-sh/versatile-actions/internal/mcp"
	"github.com/versatile-sh/versatile-actions/internal/report"
	"github.com/versatile-sh/versatile-actions/internal/sampler"
	"github.com/versatile-sh/versatile-actions/internal/server"
	"github.com/versatile-sh/versatile-actions/internal/tui"
)

var version = "dev"

type command struct {
	name    string
	summary string
	run     func(ctx context.Context, args []string, stdout, stderr io.Writer) int
}

func commands() []command {
	return []command{
		{"serve", "local live dashboard for one or more repositories", server.MainServe},
		{"watch", "local live dashboard opened on one run URL", server.MainWatch},
		{"server", "team server: webhooks, GitHub App, storage, access control", server.MainServer},
		{"analyze", "analyze one run and print JSON or Markdown", report.Main},
		{"sample", "sample the runner inside a job and relay it live", sampler.Main},
		{"run", "run commands or a workflow job locally and record them", local.Main},
		{"mcp", "MCP server on stdio for agents", mcp.Main},
		{"tui", "terminal dashboard for one or more repositories or one run", tui.Main},
	}
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	os.Exit(run(ctx, os.Args[1:], os.Stdout, os.Stderr))
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		usage(stdout)
		return 0
	}
	if args[0] == "version" || args[0] == "--version" {
		fmt.Fprintln(stdout, "versatile-actions", version)
		return 0
	}
	for _, c := range commands() {
		if c.name == args[0] {
			return c.run(ctx, args[1:], stdout, stderr)
		}
	}
	fmt.Fprintf(stderr, "versatile-actions: unknown command %q\n", args[0])
	usage(stderr)
	return 2
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "usage: versatile-actions <command> [flags]")
	fmt.Fprintln(w)
	for _, c := range commands() {
		fmt.Fprintf(w, "  %-8s %s\n", c.name, c.summary)
	}
	fmt.Fprintf(w, "  %-8s %s\n", "version", "print the version")
}
