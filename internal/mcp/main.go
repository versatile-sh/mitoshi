package mcp

import (
	"context"
	"fmt"
	"io"
	"os"
	"sync"

	"github.com/versatile-sh/mitoshi/internal/cli"
	"github.com/versatile-sh/mitoshi/internal/engine"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/local"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/sampler"
)

var version = "dev"

// ServerVersion is the version the server reports to MCP clients.
func ServerVersion() string { return version }

// Main runs the mcp command and returns the process exit code.
func Main(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := cli.New("mcp", "", "Answers an AI agent about runs over the Model Context Protocol on stdin and stdout. The agent starts it; it is not for a person.")
	apiURL := fs.String("api-url", "", "GitHub API `URL`, for GitHub Enterprise Server")
	server := fs.String("server", "", "`URL` of the server on this machine that lists this connection (default $MITOSHI_SERVER, else "+local.DefaultServer+")")
	noReport := fs.Bool("no-report", false, "do not tell the local server about this connection")
	if _, code, ok := fs.Read(args, stdout, stderr); !ok {
		return code
	}
	var rep Reporter
	if !*noReport {
		endpoint, err := reportEndpoint(*server, os.Getenv)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "mitoshi: mcp: %v\n", err)
			return 2
		}
		rep = NewHTTPReporter(endpoint, func() string { return local.ResolveToken("", endpoint, os.Getenv, os.ReadFile) }, nil)
	}
	if err := serveWith(ctx, os.Stdin, stdout, &githubBackend{apiURL: *apiURL}, version, rep); err != nil {
		_, _ = fmt.Fprintf(stderr, "mitoshi: mcp: %v\n", err)
		return 1
	}
	return 0
}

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

type githubBackend struct {
	apiURL string
	mu     sync.Mutex
	src    model.Source
	eng    *engine.Engine
}

func (g *githubBackend) init(ctx context.Context) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.src != nil {
		return nil
	}
	token, err := github.Token(ctx)
	if err != nil {
		return err
	}
	c := github.NewClient(token, g.apiURL)
	g.src = github.NewSource(c)
	g.eng = engine.New(g.src, sampler.GitHubSamples(c))
	return nil
}

func (g *githubBackend) ListRuns(ctx context.Context, repo string, opt model.ListOptions) ([]model.RunSummary, error) {
	if err := g.init(ctx); err != nil {
		return nil, err
	}
	runs, err := g.src.ListRuns(ctx, repo, opt)
	if err != nil {
		return nil, err
	}
	out := make([]model.RunSummary, len(runs))
	for i, r := range runs {
		out[i] = g.eng.Summary(r)
	}
	return out, nil
}

func (g *githubBackend) RunView(ctx context.Context, url string) (model.RunView, error) {
	if err := g.init(ctx); err != nil {
		return model.RunView{}, err
	}
	repo, id, attempt, err := github.ParseRunURL(url)
	if err != nil {
		return model.RunView{}, err
	}
	if !validRepo(repo) {
		return model.RunView{}, badArgs("repo must look like owner/name")
	}
	run, err := g.src.GetRun(ctx, repo, id, attempt)
	if err != nil {
		return model.RunView{}, err
	}
	return g.eng.View(ctx, run)
}

func (g *githubBackend) WorkflowText(ctx context.Context, run model.Run) (string, error) {
	if err := g.init(ctx); err != nil {
		return "", err
	}
	ws, ok := g.src.(model.WorkflowTextSource)
	if !ok {
		return "", fmt.Errorf("the source cannot read workflow files")
	}
	return ws.WorkflowText(ctx, run)
}
