package settingsapi

import (
	"context"
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

const (
	fileActor     = "system"
	maxFileErrors = 20
)

type fileState struct {
	LoadedAt time.Time
	FailedAt time.Time
	FileChange
	Errors []fileError
}

type fileError struct {
	Line    int    `json:"line,omitempty"`
	Message string `json:"message"`
}

func (e fileError) text() string {
	if e.Line == 0 {
		return e.Message
	}
	return "line " + strconv.Itoa(e.Line) + ": " + e.Message
}

type fileView struct {
	File     string           `json:"file"`
	Digest   string           `json:"digest"`
	LoadedAt time.Time        `json:"loaded_at"`
	Changed  []string         `json:"changed"`
	Restart  []config.Restart `json:"restart"`
	Flags    []FlagWins       `json:"flags"`
	Errors   []fileError      `json:"errors"`
	FailedAt *time.Time       `json:"failed_at,omitempty"`
}

func (c *Ctl) fileView() fileView {
	f := c.loaded
	v := fileView{
		File: c.file.Path, Digest: c.file.Digest, LoadedAt: f.LoadedAt.UTC(), Changed: append([]string{}, f.Changed...), Restart: append([]config.Restart{}, f.Restart...),
		Flags: append([]FlagWins{}, f.Flags...), Errors: append([]fileError{}, f.Errors...),
	}
	if c.h.StartOnly != nil {
		v.Restart = append(v.Restart, c.h.StartOnly()...)
	}
	if !f.FailedAt.IsZero() {
		at := f.FailedAt.UTC()
		v.FailedAt = &at
	}
	return v
}

func fileErrors(err error) []fileError {
	var es config.Errors
	if !errors.As(err, &es) {
		return []fileError{{Message: strings.TrimPrefix(err.Error(), "config: ")}}
	}
	out := make([]fileError, 0, min(len(es), maxFileErrors))
	for _, e := range es[:min(len(es), maxFileErrors)] {
		out = append(out, fileError{Line: e.Line, Message: e.Msg})
	}
	return out
}

// FileChange says what one reading of the configuration file did: the keys that are now in force, the ones that wait for a start, and the ones a flag overrides.
type FileChange struct {
	Changed []string
	Restart []config.Restart
	Flags   []FlagWins
}

// ApplyFile puts the configuration that open reads to work without a restart; nothing is saved in the page meanwhile, so a file from before a save never undoes it.
// The settings a database holds still win. When open fails, or the process cannot follow the file, the last configuration stays and the settings page says why.
func (s *Handlers) ApplyFile(ctx context.Context, open func() (*config.Config, error)) (FileChange, error) {
	next, ch, follow, unfollow, err := s.Ctl.applyFile(ctx, open)
	if err != nil {
		s.Ctl.failed(err)
		return FileChange{}, err
	}
	s.allow(follow, unfollow)
	if len(ch.Changed) > 0 {
		s.G.Audit(ctx, fileActor, "settings.file", "settings", "keys="+strings.Join(ch.Changed, ",")+" digest="+next.Digest)
	}
	return ch, nil
}

func (s *Handlers) catchUp(ctx context.Context) error {
	if s.Ctl.db != nil || s.Ctl.h.Open == nil {
		return nil
	}
	_, err := s.ApplyFile(ctx, func() (*config.Config, error) {
		next, err := s.Ctl.h.Open()
		if errors.Is(err, os.ErrNotExist) {
			return s.Ctl.file, nil
		}
		return next, err
	})
	return err
}

func (s *Handlers) allow(follow, unfollow []string) {
	for _, r := range follow {
		s.repos.Add(r)
	}
	for _, r := range unfollow {
		s.repos.Remove(r)
	}
}

func (c *Ctl) savedAs(next *config.Config) *config.Config {
	if c.h.Open == nil {
		return next
	}
	saved, err := c.h.Open()
	if err != nil {
		return next
	}
	c.noteFile(saved)
	return c.inForce(saved)
}

func (c *Ctl) inForce(file *config.Config) *config.Config {
	out := *file
	out.GitHub.Actions, out.Polling.Sync = c.cfg.GitHub.Actions, c.cfg.Polling.Sync
	return &out
}

func (c *Ctl) failed(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.loaded.Errors, c.loaded.FailedAt = fileErrors(err), c.now()
}

var flagKeys = map[string]func(*config.Config) any{
	"polling.fast_s":        func(c *config.Config) any { return c.Polling.FastS },
	"polling.slow_s":        func(c *config.Config) any { return c.Polling.SlowS },
	"polling.sync":          func(c *config.Config) any { return c.Polling.SyncMode() },
	"github.budget_percent": func(c *config.Config) any { return c.GitHub.BudgetPercent },
}

func (c *Ctl) compare(next *config.Config) FileChange {
	ch := FileChange{Changed: c.file.Changed(next)}
	wins := map[string]bool{}
	for _, f := range c.h.Flags {
		wins[f.Key] = true
		if value := flagKeys[f.Key]; value != nil && value(c.file) != value(next) {
			ch.Flags = append(ch.Flags, f)
		}
	}
	for _, r := range c.boot.NeedsRestart(next) {
		if !wins[r.Key] {
			ch.Restart = append(ch.Restart, r)
		}
	}
	return ch
}

func (c *Ctl) noteFile(next *config.Config) FileChange {
	ch := c.compare(next)
	if len(ch.Changed) == 0 {
		c.loaded.Errors, c.loaded.FailedAt = nil, time.Time{}
	} else {
		c.loaded = fileState{LoadedAt: c.now(), FileChange: ch}
	}
	c.file = next
	return ch
}

func (c *Ctl) applyFile(ctx context.Context, open func() (*config.Config, error)) (next *config.Config, ch FileChange, follow, unfollow []string, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if next, err = open(); err != nil {
		return nil, ch, nil, nil, err
	}
	if len(c.compare(next).Changed) == 0 {
		return next, c.noteFile(next), nil, nil, nil
	}
	eff := next
	var versions map[string]int
	if c.db != nil {
		rctx, cancel := context.WithTimeout(ctx, rbac.SettingsKeyTimeout)
		eff, versions, err = LoadSettings(rctx, c.db.store, next, c.db.env)
		cancel()
		if err != nil {
			return nil, ch, nil, nil, errors.New("the stored settings could not be read, so the file was not applied")
		}
	}
	eff = c.inForce(eff)
	if c.h.Reconfigure != nil {
		if err := c.h.Reconfigure(eff); err != nil {
			return nil, ch, nil, nil, err
		}
	}
	follow, unfollow = c.followFile(next)
	if c.h.Applied != nil {
		c.h.Applied(eff)
	}
	if c.db != nil {
		c.db.rebase(next, versions)
	}
	c.put(eff)
	return next, c.noteFile(next), follow, unfollow, nil
}

func (c *Ctl) followFile(next *config.Config) (follow, unfollow []string) {
	if !c.CanFollow() || c.h.Unfollow == nil {
		return nil, nil
	}
	has := func(list []string, repo string) bool {
		return slices.ContainsFunc(list, func(x string) bool { return strings.EqualFold(x, repo) })
	}
	for _, r := range c.file.Repos {
		if !has(next.Repos, r) && !has(c.h.Pinned, r) && c.h.Unfollow(r) {
			unfollow = append(unfollow, r)
		}
	}
	followed := c.Followed()
	for _, r := range next.Repos {
		if !has(followed, r) && c.h.Follow(r) {
			follow = append(follow, r)
		}
	}
	return follow, unfollow
}

func (d *settingsDB) rebase(base *config.Config, versions map[string]int) {
	d.base, d.versions = base, versions
	clear(d.managed)
	for _, k := range base.ManagedByFile() {
		d.managed[k] = true
	}
}
