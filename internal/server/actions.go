package server

import (
	"context"
	"io"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/engine"
	"github.com/versatile-sh/mitoshi/internal/export"
	"github.com/versatile-sh/mitoshi/internal/live"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/notify"
	"github.com/versatile-sh/mitoshi/internal/server/e2e"
)

type actions struct {
	n        *notify.Notifier
	x        *export.Exporter
	settler  *live.Settler
	branches *model.BranchBook

	mu      sync.Mutex
	cfg     *config.Config
	engines []*engine.Engine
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
	branches := &model.BranchBook{}
	x, err := cfg.Exporter(ctx, export.Options{Getenv: os.Getenv, Now: time.Now, Logger: newLogger(stderr), DefaultBranch: branches.Get})
	if err != nil {
		n.Close()
		return nil, err
	}
	a := &actions{cfg: cfg, n: n, x: x, branches: branches}
	a.settler = live.NewSettler(live.SettlerOptions{Needs: func(run model.Run) bool { return n.Wants(run) || x.Wants(run) }, Log: newLogger(stderr)})
	return a, nil
}

func (a *actions) configure(e *engine.Engine) error {
	a.mu.Lock()
	cfg := a.cfg
	a.engines = append(a.engines, e)
	a.mu.Unlock()
	e.DefaultBranch = a.branches.Get
	return cfg.Configure(e)
}

func (a *actions) current() *config.Config {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg
}

func (a *actions) browserTests(src model.Source, st model.Store, dir string, log *slog.Logger) *e2e.Service {
	return e2e.New(e2e.Config{
		Source: src, Store: st, Branches: a.branches, MediaDir: dir, Log: log,
		Globs: func() []string { return a.current().TestArtifactGlobs() }, Media: func() bool { return a.current().TestMedia() },
	})
}

func (a *actions) settled(e *engine.Engine) func(model.RunView) {
	return func(v model.RunView) {
		a.n.Observe(v)
		a.x.Observe(v, e.Prices.Run(v.Run, v.At))
	}
}

func (a *actions) reconfigure(next *config.Config) error {
	ds, err := next.DetectorSet()
	if err != nil {
		return err
	}
	applied := next.Apply(detect.DefaultConfig())
	applied.PricePerMinute = next.CostPrices
	a.mu.Lock()
	a.cfg = next
	engines := append([]*engine.Engine(nil), a.engines...)
	a.mu.Unlock()
	for _, e := range engines {
		e.Reconfigure(ds, applied)
	}
	return nil
}

func (a *actions) close() {
	a.n.Close()
	a.x.Close()
}
