package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/extension"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/server/api"
	"github.com/versatile-sh/mitoshi/internal/server/settingsapi"
	"github.com/versatile-sh/mitoshi/internal/settings"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

const (
	switchesFile    = "extensions.json"
	extensionsWork  = "extensions-run"
	switchesRefresh = 30 * time.Second
	maxUntold       = 200
	auditActor      = "system"
)

type extensions struct {
	host     *extension.Host
	switches *extension.Switches
	env      config.Env
	team     bool

	mu     sync.Mutex
	tell   func(extension.Event)
	untold []extension.Event
}

type extensionsPlace struct {
	team  bool
	state string
	store settings.Store
}

func openExtensions(ctx context.Context, at extensionsPlace, stderr io.Writer) (*extensions, error) {
	work, store, kept := "", at.store, true
	switch {
	case at.state != "":
		work, store = filepath.Join(at.state, extensionsWork), settings.NewFileDocument(filepath.Join(at.state, switchesFile), settings.KeyExtensions, nil)
	case store == nil:
		store, kept = settings.NewMemory(time.Now), false
	}
	x := &extensions{switches: extension.NewSwitches(store, kept), env: os.Getenv, team: at.team}
	if _, err := x.switches.Load(ctx); err != nil {
		return nil, fmt.Errorf("the switches of the extensions cannot be read: %w", err)
	}
	x.host = extension.New(extension.Options{Work: work, Getenv: os.Getenv, Now: time.Now, Log: newLogger(stderr)})
	return x, nil
}

func (x *extensions) policy(c *config.Config) extension.Policy {
	dir := c.ExtensionDir(x.env, x.team)
	p := extension.Policy{Dir: dir, Secrets: c.ExtensionSecrets(dir), Programs: !x.team, Pins: c.Extensions.Pins, PinnedOnly: c.Extensions.PinnedOnly, Off: x.switches.Off()}
	if c.Extensions.Programs != nil {
		p.Programs = *c.Extensions.Programs
	}
	return p
}

func (x *extensions) said(events []extension.Event) {
	x.mu.Lock()
	defer x.mu.Unlock()
	for _, e := range events {
		if x.tell != nil {
			x.tell(e)
		} else if len(x.untold) < maxUntold {
			x.untold = append(x.untold, e)
		}
	}
}

func (x *extensions) listen(tell func(extension.Event)) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.tell = tell
	for _, e := range x.untold {
		tell(e)
	}
	x.untold = nil
}

func (a *actions) readers() model.ReportReaders { return a.ext.host.Current() }

func (a *actions) look(all bool) error {
	a.changing.Lock()
	defer a.changing.Unlock()
	return a.apply(a.current(), all)
}

func (a *actions) switched(ctx context.Context, actor, name string, on bool, audit func() error) error {
	if err := a.ext.switches.Set(ctx, actor, name, on, audit); err != nil {
		return err
	}
	return a.look(false)
}

func applied[T any](a *actions, read func() T) func() T {
	return func() T {
		a.changing.Lock()
		defer a.changing.Unlock()
		return read()
	}
}

func (a *actions) extensionHooks(notify state.Notifier) *settingsapi.Extensions {
	return &settingsapi.Extensions{
		View: applied(a, a.ext.host.View), Current: applied(a, a.ext.host.Current), Kept: a.ext.switches.Kept(), Look: a.look,
		Switch: func(ctx context.Context, actor, name string, on bool, audit func() error) error {
			err := a.switched(ctx, actor, name, on, audit)
			if err == nil && notify != nil {
				notify.Publish(state.TopicSettings, settings.GlobalScope+"/"+settings.KeyExtensions)
			}
			return err
		},
	}
}

func (a *actions) followSwitches(ctx context.Context, notify state.Notifier, onErr func(error)) {
	wake := make(chan struct{}, 1)
	if notify != nil {
		stop := notify.Subscribe(state.TopicSettings, func(id string) {
			if id != settings.GlobalScope+"/"+settings.KeyExtensions && id != "*" {
				return
			}
			select {
			case wake <- struct{}{}:
			default:
			}
		})
		defer stop()
	}
	t := time.NewTicker(switchesRefresh)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-wake:
		case <-t.C:
		}
		changed, err := a.ext.switches.Load(ctx)
		if err == nil && changed {
			err = a.look(false)
		}
		if err != nil && ctx.Err() == nil {
			onErr(err)
		}
	}
}

var extensionActions = map[string]string{
	extension.EventLoaded: "extension.load", extension.EventChanged: "extension.change", extension.EventRemoved: "extension.remove",
	extension.EventBroken: "extension.broken", extension.EventRefused: "extension.refuse", extension.EventOff: "extension.off",
}

func (s *Server) tellExtension(ctx context.Context) func(extension.Event) {
	return func(e extension.Event) {
		var detail []string
		args := []any{"extension", e.Name}
		for _, f := range [][2]string{{"version", e.Version}, {"digest", e.Digest}, {"was", e.Was}, {"problem", e.Problem}} {
			if f[1] != "" {
				detail, args = append(detail, f[0]+"="+strings.ReplaceAll(f[1], "\n", " ")), append(args, f[0], f[1])
			}
		}
		s.guard.Audit(ctx, auditActor, extensionActions[e.What], e.Name, strings.Join(detail, " "))
		if e.What == extension.EventBroken || e.What == extension.EventRefused {
			s.log.Warn("an extension was "+e.What, args...)
			return
		}
		s.log.Info("an extension was "+saidOf[e.What], args...)
		s.deps.Answers.Checked(ctx, "", api.ExtensionsPiece, trail.Changed)
	}
}

var saidOf = map[string]string{
	extension.EventLoaded: "loaded", extension.EventChanged: "changed", extension.EventRemoved: "removed", extension.EventOff: "switched off",
}

func (s *Server) readExtensions(act *actions, all bool) {
	if err := act.look(all); err != nil && !errors.Is(err, context.Canceled) {
		s.log.Warn("the extensions were not read, the last ones stay", "err", err.Error())
	}
}
