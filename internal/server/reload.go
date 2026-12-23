package server

import (
	"context"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/server/settingsapi"
)

var configEvery = time.Second

func hasTerminal() bool {
	f, err := os.Open("/dev/tty")
	if err != nil {
		return false
	}
	_ = f.Close()
	return true
}

type hangup struct{ had, ignored bool }

func (h hangup) stops(has bool) bool { return h.had && !h.ignored && !has }

func hangups(ctx context.Context) (context.Context, <-chan struct{}, func()) {
	start := hangup{had: hasTerminal(), ignored: signal.Ignored(syscall.SIGHUP)}
	ctx, stop := context.WithCancel(ctx)
	got, read := make(chan os.Signal, 1), make(chan struct{}, 1)
	signal.Notify(got, syscall.SIGHUP)
	go func() {
		defer signal.Stop(got)
		for {
			select {
			case <-ctx.Done():
				return
			case <-got:
			}
			if start.stops(hasTerminal()) {
				stop()
				return
			}
			select {
			case read <- struct{}{}:
			default:
			}
		}
	}()
	return ctx, read, stop
}

func (s *Server) followConfig(ctx context.Context, act *actions, force <-chan struct{}) {
	act.ext.listen(s.tellExtension(ctx))
	stamp := func() string { return act.from.Stamp() + act.ext.host.Stamp() }
	config.Watch(ctx, configEvery, stamp, act.stamp, force, func(forced bool) {
		s.readConfig(ctx, act.from)
		s.readExtensions(act, forced)
	})
}

func (s *Server) readConfig(ctx context.Context, from config.Source) {
	var next *config.Config
	ch, err := s.settingsH.ApplyFile(ctx, func() (c *config.Config, err error) {
		next, err = from.Open()
		return next, err
	})
	if err != nil {
		s.log.Warn("the configuration was not applied, the last good one stays", "err", err.Error())
		return
	}
	if len(ch.Changed) > 0 {
		s.log.Info("the configuration was applied", "file", next.Path, "digest", next.Digest, "keys", strings.Join(ch.Changed, ","))
	}
	for _, r := range ch.Restart {
		s.log.Warn("a key of the configuration waits for a restart", "key", r.Key, "why", r.Why)
	}
	for _, f := range ch.Flags {
		s.log.Warn("a flag of this process wins over a key of the configuration", "key", f.Key, "flag", "--"+f.Flag)
	}
}

func startOnly(path string) func() []config.Restart {
	at := config.Source{Path: path}
	was := at.Stamp()
	return func() []config.Restart {
		if at.Stamp() == was {
			return nil
		}
		return []config.Restart{{Key: path, Why: "the file of the server is read at the start"}}
	}
}

func (f *localFlags) wins() []settingsapi.FlagWins {
	var out []settingsapi.FlagWins
	for _, w := range []settingsapi.FlagWins{{Key: "polling.fast_s", Flag: "fast"}, {Key: "polling.slow_s", Flag: "slow"}, {Key: "github.budget_percent", Flag: "github-budget"}} {
		if f.set[w.Flag] {
			out = append(out, w)
		}
	}
	if f.syncMode != "" {
		out = append(out, settingsapi.FlagWins{Key: "polling.sync", Flag: "sync"})
	}
	return out
}

func (f *localFlags) intervals(p config.Polling) (fast, slow time.Duration) {
	fast, slow = f.fast, f.slow
	if p.FastS > 0 && !f.set["fast"] {
		fast = time.Duration(p.FastS) * time.Second
	}
	if p.SlowS > 0 && !f.set["slow"] {
		slow = time.Duration(p.SlowS) * time.Second
	}
	return fast, slow
}
