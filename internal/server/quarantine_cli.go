package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cli"
	"github.com/versatile-sh/mitoshi/internal/local"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/quarantine"
	"github.com/versatile-sh/mitoshi/internal/remote"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/store"
)

// MainTests runs mitoshi tests quarantine list, which prints the quarantined tests of a repository for a person or a test runner.
func MainTests(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := cli.New("tests quarantine list", "", "Prints the quarantined tests of a repository, for a person, a script or a test runner that skips them.").First("repo", "format", "server")
	repo := fs.String("repo", os.Getenv("GITHUB_REPOSITORY"), "the repository, as `owner/name` (default $GITHUB_REPOSITORY)")
	format := fs.String("format", "table", "`form` of the list: "+strings.Join(quarantine.Formats(), ", "))
	serverURL := fs.String("server", "", "read it from the team server at this `URL`, with the session of mitoshi login")
	dsn := fs.String("store", "", "read it from the store of mitoshi serve at this `place` (default the one that serve uses)")
	words, code, ok := fs.Read(args, stdout, stderr)
	switch {
	case !ok:
		return code
	case !slices.Equal(words, []string{"quarantine", "list"}):
		return fs.Misuse(stderr, "it is mitoshi tests quarantine list.")
	case !httpx.ValidRepo(*repo):
		return fs.Misuse(stderr, "--repo needs a repository, as owner/name.")
	case !slices.Contains(quarantine.Formats(), *format):
		return fs.Misuse(stderr, "--format is one of "+strings.Join(quarantine.Formats(), ", ")+".")
	case *serverURL != "" && *dsn != "":
		return fs.Misuse(stderr, "--server and --store are two places, give one.")
	}
	entries, err := quarantined(ctx, *repo, *serverURL, *dsn)
	if err != nil {
		say(stderr, "mitoshi: tests:", err)
		return 1
	}
	leftOut, err := quarantine.Write(stdout, *format, entries, time.Now())
	if err != nil {
		say(stderr, "mitoshi: tests:", err)
		return 1
	}
	if leftOut > 0 {
		say(stderr, fmt.Sprintf("mitoshi: tests: left out %d whose name has control characters", leftOut))
	}
	return 0
}

func quarantined(ctx context.Context, repo, serverURL, dsn string) ([]model.QuarantineEntry, error) {
	if serverURL != "" {
		c, err := remote.Open(serverURL, os.Getenv, os.UserHomeDir, time.Now())
		if err != nil {
			return nil, err
		}
		return c.Quarantine(ctx, repo)
	}
	place := resolveStoreDSN(dsn, os.Getenv, local.StateDir(os.Getenv, os.UserHomeDir))
	if place == "memory" {
		return nil, errors.New("a store in memory belongs to one process; give --server or another --store")
	}
	if dir, isFile := strings.CutPrefix(place, "file:"); isFile {
		if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("there is no store at %s yet; mitoshi serve makes it", dir)
		}
	}
	st, err := store.Open(place)
	if err != nil {
		return nil, fmt.Errorf("open the store: %w", err)
	}
	defer func() { _ = st.Close() }()
	q, ok := st.(model.QuarantineStore)
	if !ok {
		return nil, errors.New("this store keeps no quarantine")
	}
	return q.ListQuarantine(ctx, repo)
}
