package mcp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/charmbracelet/x/term"

	"github.com/versatile-sh/mitoshi/internal/cli"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/local"
)

var version = "dev"

// ServerVersion is the version the server reports to MCP clients.
func ServerVersion() string { return version }

// Main runs the mcp command and returns the process exit code.
func Main(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := cli.New("mcp", "", "Answers an AI agent about runs over the Model Context Protocol on stdin and stdout. The agent starts it; it is not for a person.").
		Example("claude mcp add mitoshi -- mitoshi mcp", "let Claude Code start it; other agents take the command mitoshi with the argument mcp")
	apiURL := fs.String("api-url", "", "GitHub API `URL`, for GitHub Enterprise Server (default $GITHUB_API_URL, else the one of github.com)")
	server := fs.String("server", "", "`URL` of the server on this machine that lists this connection (default $MITOSHI_SERVER, else "+local.DefaultServer+")")
	noReport := fs.Bool("no-report", false, "do not tell the local server about this connection")
	if _, code, ok := fs.Read(args, stdout, stderr); !ok {
		return code
	}
	var rep Reporter
	if !*noReport {
		endpoint, err := reportEndpoint(*server, os.Getenv)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "mitoshi mcp: %v\n", err)
			return 2
		}
		rep = NewHTTPReporter(endpoint, func() string { return local.ResolveToken("", endpoint, os.Getenv, os.ReadFile) }, nil)
	}
	if term.IsTerminal(os.Stdin.Fd()) {
		_, _ = fmt.Fprint(stderr, forPeople)
	}
	return ended(stderr, serveWith(ctx, os.Stdin, stdout, &githubBackend{apiURL: github.APIURL(*apiURL, os.Getenv), dir: "."}, version, rep))
}

func ended(stderr io.Writer, err error) int {
	if err == nil || errors.Is(err, context.Canceled) {
		return 0
	}
	_, _ = fmt.Fprintf(stderr, "mitoshi mcp: %v\n", err)
	return 1
}

const forPeople = `This command waits for an AI agent, which starts it by itself. To set that up:
  Claude Code     claude mcp add mitoshi -- mitoshi mcp
  another agent   a stdio server with the command mitoshi and the argument mcp
To ask from the terminal, use mitoshi analyze. Ctrl+C ends this.
`

func reportEndpoint(flagValue string, getenv func(string) string) (string, error) {
	raw := flagValue
	if raw == "" {
		raw = getenv("MITOSHI_SERVER")
	}
	if raw == "" {
		return local.DefaultServer, nil
	}
	return local.ValidateServer(raw)
}
