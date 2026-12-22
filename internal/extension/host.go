package extension

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/notify"
)

const (
	leftAlone = 48 * time.Hour
	touchTime = time.Hour
)

var grace = time.Minute

// Options are what a Host needs of the process: Now is the clock, and Work the folder for the copies of the programs, a temporary one when it is empty.
type Options struct {
	Work   string
	Getenv func(string) string
	Now    func() time.Time
	Log    *slog.Logger
}

type entry struct {
	name     string
	stamp    string
	allowed  string
	state    string
	problems []Problem
	disk     *version
	live     *version
	loaded   time.Time
	act      *activity
}

func (e *entry) running() bool { return e != nil && e.live != nil }

// Host knows the extensions of a folder. Only Look reads the folder, and only what Look found and Keep took is in force.
type Host struct {
	opt  Options
	work string
	set  atomic.Pointer[Set]

	looking sync.Mutex
	mu      sync.Mutex
	policy  Policy
	looked  time.Time
	problem string
	entries map[string]*entry
	acts    map[string]*activity

	stop chan struct{}
	once sync.Once
}

// New returns a Host that has no extension yet.
func New(o Options) *Host {
	if o.Getenv == nil {
		o.Getenv = func(string) string { return "" }
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	h := &Host{opt: o, entries: map[string]*entry{}, acts: map[string]*activity{}, stop: make(chan struct{})}
	h.set.Store(&Set{})
	return h
}

// Current returns what the extensions add now.
func (h *Host) Current() *Set {
	if h == nil {
		return &Set{}
	}
	return h.set.Load()
}

func (h *Host) now() (Policy, map[string]*entry) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.policy, h.entries
}

// Stamp tells one state of the folder from another without reading the files.
func (h *Host) Stamp() string {
	p, entries := h.now()
	if p.Dir == "" {
		return ""
	}
	names, err := folders(p.Dir)
	if err != nil {
		return err.Error()
	}
	var b strings.Builder
	for _, name := range names[:min(len(names), maxFolders+1)] {
		stampLine(&b, name, stamp(filepath.Join(p.Dir, name))+stampSecrets(entries[name].secrets()))
	}
	return b.String()
}

// Seen is the Stamp of the folder as the last look saw it, so what changed since then makes another one.
func (h *Host) Seen() string {
	_, entries := h.now()
	var b strings.Builder
	for _, name := range sortedKeys(entries) {
		stampLine(&b, name, entries[name].stamp)
	}
	return b.String()
}

func stampLine(b *strings.Builder, name, stamp string) { fmt.Fprintf(b, "%s|%x\n", name, stamp) }

func stampSecrets(files []string) string {
	out := ""
	for _, s := range files {
		if st, err := os.Stat(s); err == nil {
			out += fmt.Sprintf("|%d|%d", st.Size(), st.ModTime().UnixNano())
		} else {
			out += "|-"
		}
	}
	return out
}

func (e *entry) secrets() []string {
	var out []string
	if e == nil {
		return nil
	}
	for _, v := range []*version{e.disk, e.live} {
		if v != nil {
			out = append(out, v.secrets...)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// Found is what one look at the folder found. It changes nothing until Keep; a caller that does not keep it calls Drop.
type Found struct {
	h       *Host
	policy  Policy
	problem string
	entries map[string]*entry
	made    []*copied
	set     *Set
	changed bool
}

// Set returns what the extensions add once Found is kept.
func (f *Found) Set() *Set { return f.set }

// Changed reports whether the extensions add something else than before.
func (f *Found) Changed() bool { return f.changed }

// Look reads the folder of p and checks every extension that changed since the last look, or every one when all is set.
func (h *Host) Look(p Policy, all bool) *Found {
	h.looking.Lock()
	defer h.looking.Unlock()
	_, was := h.now()
	f := &Found{h: h, policy: p, entries: map[string]*entry{}}
	names, err := []string(nil), error(nil)
	if p.Dir != "" {
		names, err = folders(p.Dir)
	}
	if err != nil {
		f.problem, f.entries = err.Error(), maps.Clone(was)
		names = nil
	}
	if len(names) > maxFolders {
		f.problem = fmt.Sprintf("the folder holds %d extensions, and only the first %d are read", len(names), maxFolders)
		names = names[:maxFolders]
	}
	for _, name := range names {
		f.entries[name] = h.look(f, name, was[name], all)
	}
	f.set = assemble(f.entries, h.set.Load())
	f.changed = f.set != h.set.Load()
	return f
}

func (p Policy) about(name string) string {
	return fmt.Sprintf("%s|%v|%s|%v|%v", p.Secrets, p.Programs, p.Pins[name], p.PinnedOnly, slices.Contains(p.Off, name))
}

func (h *Host) activityOf(name string) *activity {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.acts[name] == nil {
		h.acts[name] = &activity{}
	}
	return h.acts[name]
}

func (h *Host) look(f *Found, name string, old *entry, all bool) *entry {
	dir := filepath.Join(f.policy.Dir, name)
	at := stamp(dir)
	e := &entry{name: name, allowed: f.policy.about(name), act: h.activityOf(name)}
	if old != nil {
		if !all && at+stampSecrets(old.secrets()) == old.stamp && e.allowed == old.allowed {
			return old
		}
		if old.live != nil && f.policy.refuses(name, old.live) == "" {
			e.live, e.loaded = old.live, old.loaded
		}
	}
	b := &builder{name: name, secrets: f.policy.Secrets, getenv: h.opt.Getenv, act: e.act, now: h.opt.Now}
	im, err := read(dir)
	if err != nil {
		b.problems = append(b.problems, Problem{Message: err.Error()})
	}
	if !config.ExtensionName(name) {
		b.problems = append(b.problems, Problem{Message: "the name of the folder must be a lower-case letter and then at most 31 letters, digits or dashes"})
	}
	if len(b.problems) == 0 {
		e.disk = b.read(im)
	}
	if slices.Contains(f.policy.Off, name) {
		e.state, e.live = StateOff, nil
	} else if len(b.problems) > 0 {
		e.state = StateBroken
	} else if why := f.policy.refuses(name, e.disk); why != "" {
		e.state, b.problems = StateRefused, []Problem{{Message: why}}
	} else {
		h.build(f, b, e)
	}
	e.problems, e.stamp = b.problems, at+stampSecrets(e.secrets())
	return e
}

func (h *Host) build(f *Found, b *builder, e *entry) {
	work, err := h.place(e.disk.programs)
	if err != nil {
		e.state, b.problems = StateBroken, []Problem{{Message: "there is no place for a copy of its programs"}}
		return
	}
	b.work = work
	b.finish(e.disk)
	if len(b.problems) > 0 {
		e.disk.home.drop()
		e.state = StateBroken
		return
	}
	e.state = StateOK
	if e.live.same(e.disk) {
		e.disk.home.drop()
		e.disk = e.live
		return
	}
	if e.disk.home != nil {
		f.made = append(f.made, e.disk.home)
	}
	e.live, e.loaded = e.disk, h.opt.Now()
}

func (v *version) same(o *version) bool { return v != nil && v.digest == o.digest && v.from == o.from }

func (h *Host) place(needed bool) (string, error) {
	select {
	case <-h.stop:
		return "", errors.New("the host is closed")
	default:
	}
	if !needed || h.work != "" {
		return h.work, nil
	}
	if h.opt.Work != "" {
		if err := os.MkdirAll(h.opt.Work, 0o700); err != nil {
			return "", err
		}
		sweep(h.opt.Work, h.opt.Now())
	}
	dir, err := os.MkdirTemp(h.opt.Work, "mitoshi-extensions-")
	if err != nil {
		return "", err
	}
	h.work = dir
	go h.touch(dir)
	return dir, nil
}

func sweep(dir string, now time.Time) {
	list, _ := os.ReadDir(dir)
	for _, e := range list {
		st, err := e.Info()
		if err == nil && st.IsDir() && st.Mode()&fs.ModeSymlink == 0 && strings.HasPrefix(e.Name(), "mitoshi-extensions-") && now.Sub(st.ModTime()) > leftAlone {
			_ = os.RemoveAll(filepath.Join(dir, e.Name()))
		}
	}
}

func (h *Host) touch(dir string) {
	t := time.NewTicker(touchTime)
	defer t.Stop()
	for {
		select {
		case <-h.stop:
			return
		case <-t.C:
			now := h.opt.Now()
			_ = os.Chtimes(dir, now, now)
		}
	}
}

func assemble(entries map[string]*entry, now *Set) *Set {
	out := &Set{}
	var id, readers, analysis []string
	for _, name := range sortedKeys(entries) {
		v := entries[name].live
		if v == nil {
			continue
		}
		id = append(id, name, v.digest, v.from)
		if len(v.detectors)+len(v.manifest.Prices) > 0 {
			analysis = append(analysis, name, v.digest, v.from)
		}
		out.Extra.Detectors = append(out.Extra.Detectors, v.detectors...)
		out.Detectors = append(out.Detectors, v.detects...)
		out.Extra.Sinks = append(out.Extra.Sinks, v.sinks...)
		for label, price := range v.manifest.Prices {
			if out.Extra.Prices == nil {
				out.Extra.Prices = map[string]float64{}
			}
			if label = strings.ToLower(label); !hasKey(out.Extra.Prices, label) {
				out.Extra.Prices[label] = price
			}
		}
		for _, p := range v.manifest.Panels {
			out.Panels = append(out.Panels, Panel{Extension: name, ManifestPanel: p})
		}
		out.Links = append(out.Links, v.links...)
		out.readers = append(out.readers, v.readers...)
		for _, r := range v.readers {
			out.Extra.Artifacts = append(out.Extra.Artifacts, r.artifacts...)
			readers = append(readers, name, r.id, v.digest)
		}
	}
	if len(readers) > 0 {
		out.digest = digestText(readers...)
	}
	if len(analysis) > 0 {
		out.Extra.Digest = digestText(analysis...)
	}
	if out.id = digestText(id...); out.id == now.id || len(id) == 0 && now.id == "" {
		return now
	}
	return out
}

func hasKey[V any](m map[string]V, k string) bool {
	_, ok := m[k]
	return ok
}

// Keep puts what was found in force and returns what happened to each extension. What it replaced is removed when nothing uses it any more.
func (f *Found) Keep() []Event {
	h := f.h
	h.mu.Lock()
	defer h.mu.Unlock()
	was := h.entries
	h.policy, h.problem, h.entries, h.looked = f.policy, f.problem, f.entries, h.opt.Now()
	h.set.Store(f.set)
	for _, name := range sortedKeys(was) {
		if old := was[name]; old.running() && (h.entries[name] == nil || h.entries[name].live != old.live) {
			h.retire(old.live.home)
		}
		if h.entries[name] == nil {
			delete(h.acts, name)
		}
	}
	return eventsBetween(was, h.entries)
}

func (h *Host) retire(c *copied) {
	if c != nil {
		time.AfterFunc(grace, c.drop)
	}
}

// Drop forgets what was found; the extensions that are in force stay.
func (f *Found) Drop() {
	for _, c := range f.made {
		c.drop()
	}
}

func eventsBetween(was, now map[string]*entry) []Event {
	var out []Event
	names := slices.Concat(sortedKeys(was), sortedKeys(now))
	slices.Sort(names)
	for _, name := range slices.Compact(names) {
		old, e := was[name], now[name]
		ev := Event{Name: name}
		if old.running() {
			ev.Was = old.live.digest
		}
		if e == nil {
			ev.What = EventRemoved
			out = append(out, ev)
			continue
		}
		if old == e || old != nil && old.state == e.state && old.shownDigest() == e.shownDigest() && firstProblem(old) == firstProblem(e) {
			continue
		}
		if e.disk != nil {
			ev.Version, ev.Digest = e.disk.manifest.Version, e.disk.digest
		}
		ev.Problem = firstProblem(e)
		switch {
		case e.state == StateBroken:
			ev.What = EventBroken
		case e.state == StateRefused:
			ev.What = EventRefused
		case e.state == StateOff:
			ev.What = EventOff
		case old.running() && old.live.digest != e.live.digest:
			ev.What = EventChanged
		default:
			ev.What = EventLoaded
		}
		out = append(out, ev)
	}
	return out
}

func (e *entry) shownDigest() string {
	if e.disk == nil {
		return ""
	}
	return e.disk.digest
}

func firstProblem(e *entry) string {
	if len(e.problems) == 0 {
		return ""
	}
	return e.problems[0].Error()
}

// View is the whole folder as the interface shows it.
type View struct {
	Dir      string
	Problem  string
	LookedAt time.Time
	Policy   Policy
	List     []Status
}

// View returns every extension of the folder, sorted by name.
func (h *Host) View() View {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := View{Dir: h.policy.Dir, Problem: h.problem, LookedAt: h.looked, Policy: h.policy, List: []Status{}}
	for _, name := range sortedKeys(h.entries) {
		out.List = append(out.List, h.entries[name].status())
	}
	return out
}

func (e *entry) status() Status {
	s := Status{Name: e.name, State: e.state, LoadedAt: e.loaded, Adds: []Part{}, Problems: append([]Problem{}, e.problems...), Did: e.act.read()}
	if v := e.disk; v != nil {
		s.Version, s.Description, s.Digest, s.Adds, s.Programs = v.manifest.Version, v.manifest.Description, v.digest, v.parts, v.programs
	}
	if e.live != nil && e.live.digest != s.Digest {
		s.Running = &Running{Version: e.live.manifest.Version, Digest: e.live.digest}
	}
	return s
}

// Delivered notes a message that a sink of an extension was given.
func (h *Host) Delivered(d notify.Delivery) {
	if h == nil || d.Extension == "" {
		return
	}
	h.mu.Lock()
	act := h.acts[d.Extension]
	h.mu.Unlock()
	if act != nil {
		act.add(Deed{At: d.At, Kind: KindSink, Part: strings.TrimPrefix(d.Sink, d.Extension+":"), Repo: d.Repo, RunID: d.RunID, What: d.Event, Count: d.Tries, Error: d.Error}, time.Duration(d.Millis)*time.Millisecond, "")
	}
}

// Close removes the copies of the programs.
func (h *Host) Close() {
	if h == nil {
		return
	}
	h.once.Do(func() {
		close(h.stop)
		h.looking.Lock()
		defer h.looking.Unlock()
		if h.work != "" {
			_ = os.RemoveAll(h.work)
		}
	})
}
