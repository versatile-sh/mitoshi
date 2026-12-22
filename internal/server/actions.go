package server

import (
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/cost"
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
	from     config.Source
	ext      *extensions
	stamp    string

	changing sync.Mutex
	mu       sync.Mutex
	cfg      *config.Config
	engines  []*engine.Engine
}

func loadActions(ctx context.Context, path, dir string, at extensionsPlace, stderr io.Writer) (*actions, error) {
	from := config.Source{Path: path, Dir: dir, Env: os.Getenv}
	stamp := from.Stamp()
	file, err := from.Open()
	if err != nil {
		return nil, err
	}
	ext, err := openExtensions(ctx, at, stderr)
	if err != nil {
		return nil, err
	}
	found := ext.host.Look(ext.policy(file), true)
	cfg := file.With(found.Set().Extra)
	n, err := cfg.Notifier(ctx, notify.Options{Getenv: os.Getenv, Now: time.Now, Logger: newLogger(stderr), OnDelivery: ext.host.Delivered})
	if err != nil {
		ext.host.Close()
		return nil, sinkError(cfg, err)
	}
	branches := &model.BranchBook{}
	x, err := cfg.Exporter(ctx, export.Options{Getenv: os.Getenv, Now: time.Now, Logger: newLogger(stderr), DefaultBranch: branches.Get, Live: true})
	if err != nil {
		n.Close()
		ext.host.Close()
		return nil, cfg.At("exports", err)
	}
	ext.said(found.Keep())
	a := &actions{cfg: cfg, n: n, x: x, branches: branches, from: from, ext: ext, stamp: stamp + ext.host.Seen()}
	a.settler = live.NewSettler(live.SettlerOptions{Needs: func(run model.Run) bool { return n.Wants(run) || x.Wants(run) }, Log: newLogger(stderr)})
	return a, nil
}

func sinkError(cfg *config.Config, err error) error {
	var bad *notify.SinkError
	if errors.As(err, &bad) && bad.Index < len(cfg.Sinks) {
		return cfg.At("sinks."+strconv.Itoa(bad.Index), err)
	}
	return err
}

func (a *actions) configure(e *engine.Engine) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.engines = append(a.engines, e)
	e.DefaultBranch = a.branches.Get
	return a.cfg.Configure(e)
}

func (a *actions) current() *config.Config {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg
}

func (a *actions) browserTests(cfg e2e.Config, storeDSN string) *e2e.Service {
	cfg.Branches, cfg.Alerts = a.branches, a.n
	cfg.Globs = func() []string { return a.current().TestArtifactGlobs() }
	cfg.Media = func() bool { return a.current().TestMedia() }
	if storeDSN == "memory" {
		cfg.AlertsSince = time.Now()
	}
	return e2e.New(cfg)
}

func (a *actions) settled(e *engine.Engine) func(model.RunView) {
	return func(v model.RunView) {
		a.n.Observe(v)
		a.x.Observe(v, e.Price(v.Run, v.At))
	}
}

func (a *actions) use(file *config.Config) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cfg = file.With(a.ext.host.Current().Extra)
}

func (a *actions) reconfigure(next *config.Config) error {
	a.changing.Lock()
	defer a.changing.Unlock()
	return a.apply(next, false)
}

func (a *actions) apply(next *config.Config, all bool) error {
	found := a.ext.host.Look(a.ext.policy(next), all)
	if next != a.current() || found.Changed() {
		if err := a.put(next.With(found.Set().Extra)); err != nil {
			found.Drop()
			return err
		}
	}
	a.ext.said(found.Keep())
	return nil
}

func (a *actions) put(next *config.Config) error {
	ds, err := next.DetectorSet()
	if err != nil {
		return next.At("detectors", err)
	}
	sinks, err := a.n.Prepare(next.SinkSpecs())
	if err != nil {
		return sinkError(next, err)
	}
	prices := cost.New(next.Prices())
	exports, err := a.x.Prepare(next.Exports.In(next.Dir()), prices)
	if err != nil {
		return next.At("exports", err)
	}
	applied := next.Apply(detect.DefaultConfig())
	applied.PricePerMinute = next.Prices()
	sinks()
	exports()
	a.mu.Lock()
	stale := a.cfg.AnalysisDigest() != next.AnalysisDigest()
	a.cfg = next
	engines := slices.Clone(a.engines)
	a.mu.Unlock()
	if !stale {
		return nil
	}
	for _, e := range engines {
		e.SetPrices(prices)
		e.Reconfigure(ds, applied)
	}
	return nil
}

func (a *actions) close() {
	a.n.Close()
	a.x.Close()
	a.ext.host.Close()
}
