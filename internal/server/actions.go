package server

import (
	"context"
	"io"
	"os"
	"time"

	"github.com/versatile-sh/versatile-actions/internal/config"
	"github.com/versatile-sh/versatile-actions/internal/engine"
	"github.com/versatile-sh/versatile-actions/internal/notify"
)

type actions struct {
	cfg *config.Config
	n   *notify.Notifier
}

func loadActions(ctx context.Context, path, dir string, stderr io.Writer) (*actions, error) {
	cfg, err := config.Open(path, dir, os.Getenv)
	if err != nil {
		return nil, err
	}
	n, err := cfg.Notifier(ctx, notify.Options{Getenv: os.Getenv, Now: time.Now, Logger: newLogger(stderr)})
	if err != nil {
		return nil, err
	}
	return &actions{cfg: cfg, n: n}, nil
}

func (a *actions) configure(e *engine.Engine) error { return a.cfg.Configure(e, a.n) }

func (a *actions) close() { a.n.Close() }
