package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/local"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/quarantine"
	"github.com/versatile-sh/mitoshi/internal/remote"
	"github.com/versatile-sh/mitoshi/internal/store"
)

func (t testsTool) printQuarantine(ctx context.Context, repo, serverURL, dsn, format string, stdout, stderr io.Writer) int {
	entries, err := t.quarantined(ctx, repo, serverURL, dsn)
	if err != nil {
		say(stderr, "mitoshi: tests:", err)
		return 1
	}
	leftOut, err := quarantine.Write(stdout, format, entries, t.now())
	if err != nil {
		say(stderr, "mitoshi: tests:", err)
		return 1
	}
	if leftOut > 0 {
		say(stderr, fmt.Sprintf("mitoshi: tests: left out %d whose name has control characters", leftOut))
	}
	return 0
}

func (t testsTool) quarantined(ctx context.Context, repo, serverURL, dsn string) ([]model.QuarantineEntry, error) {
	if serverURL != "" {
		c, err := remote.Open(serverURL, t.getenv, os.UserHomeDir, t.now())
		if err != nil {
			return nil, err
		}
		return c.Quarantine(ctx, repo)
	}
	place := resolveStoreDSN(dsn, t.getenv, local.StateDir(t.getenv, os.UserHomeDir))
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
