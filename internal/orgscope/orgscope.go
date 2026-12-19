// Package orgscope keeps the choice of which GitHub owners the server shows and applies it to discovery.
package orgscope

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/discover"
	"github.com/versatile-sh/mitoshi/internal/settings"
)

const maxOwners = 100

// ErrInvalid reports an owner list that cannot be stored.
var ErrInvalid = errors.New("orgscope: invalid owner list")

var loginRe = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})$`)

// Doc is the stored document; no owners means every owner.
type Doc struct {
	Owners []string `json:"owners"`
}

// View is the effective scope: Pinned says a flag or the server config fixes it, Chosen says someone saved a choice.
type View struct {
	Owners  []string
	Pinned  bool
	Chosen  bool
	Version int
}

// Normalize lower-cases, de-duplicates and sorts owners, rejecting anything that is not a GitHub login.
func Normalize(owners []string) ([]string, error) {
	if len(owners) > maxOwners {
		return nil, fmt.Errorf("%w: at most %d owners", ErrInvalid, maxOwners)
	}
	seen := map[string]struct{}{}
	out := make([]string, 0, len(owners))
	for _, o := range owners {
		o = strings.ToLower(strings.TrimSpace(o))
		if !loginRe.MatchString(o) {
			return nil, fmt.Errorf("%w: %q is not a GitHub owner", ErrInvalid, o)
		}
		if _, dup := seen[o]; !dup {
			seen[o] = struct{}{}
			out = append(out, o)
		}
	}
	slices.Sort(out)
	return out, nil
}

// ValidateDocument checks a stored document the way a write does.
func ValidateDocument(_ string, body []byte) error {
	var d Doc
	if err := json.Unmarshal(body, &d); err != nil {
		return errors.New("orgscope: the document is not valid")
	}
	_, err := Normalize(d.Owners)
	return err
}

// Scope reads and writes the choice and keeps the discovery filter in step with it.
type Scope struct {
	store  settings.Store
	finder *discover.Finder
	change func()

	mu      sync.Mutex
	version int
}

// New returns a Scope over store; change runs after every applied change so the poller can narrow at once.
func New(store settings.Store, finder *discover.Finder, change func()) *Scope {
	return &Scope{store: store, finder: finder, change: change}
}

// Finder is the discovery filter this scope drives.
func (s *Scope) Finder() *discover.Finder { return s.finder }

func (s *Scope) apply(rec settings.Record) error {
	var d Doc
	if rec.Version > 0 {
		if err := json.Unmarshal(rec.Body, &d); err != nil {
			return err
		}
	}
	s.mu.Lock()
	s.version = rec.Version
	s.mu.Unlock()
	s.finder.SetOrgs(d.Owners)
	return nil
}

// Load reads the stored choice and applies it, without signalling a change.
func (s *Scope) Load(ctx context.Context) error {
	rec, _, err := s.store.Get(ctx, settings.GlobalScope, settings.KeyOrgScope)
	if err != nil {
		return err
	}
	return s.apply(rec)
}

// Refresh re-reads the store and signals a change when another replica saved a new version.
func (s *Scope) Refresh(ctx context.Context) error {
	s.mu.Lock()
	before := s.version
	s.mu.Unlock()
	if err := s.Load(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	changed := s.version != before
	s.mu.Unlock()
	if changed && s.change != nil {
		s.change()
	}
	return nil
}

// Run refreshes every interval until ctx ends.
func (s *Scope) Run(ctx context.Context, every time.Duration, onErr func(error)) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := s.Refresh(ctx); err != nil && onErr != nil {
				onErr(err)
			}
		}
	}
}

// View returns the effective scope.
func (s *Scope) View() View {
	s.mu.Lock()
	v := s.version
	s.mu.Unlock()
	return View{Owners: s.finder.Orgs(), Pinned: s.finder.Pinned(), Chosen: v > 0, Version: v}
}

// ErrPinned reports a write while a flag or the server config fixes the scope.
var ErrPinned = errors.New("orgscope: the scope is fixed by the server configuration")

// Set stores the choice against expected version; audit runs before the write commits.
func (s *Scope) Set(ctx context.Context, actor string, owners []string, expected int, audit func(before, after settings.Record) error) (View, error) {
	if s.finder.Pinned() {
		return View{}, ErrPinned
	}
	norm, err := Normalize(owners)
	if err != nil {
		return View{}, err
	}
	body, err := json.Marshal(Doc{Owners: norm})
	if err != nil {
		return View{}, err
	}
	rec, err := s.store.Put(ctx, settings.Write{Scope: settings.GlobalScope, Key: settings.KeyOrgScope, Expected: expected, Body: body, Actor: actor, Record: audit})
	if err != nil {
		return View{}, err
	}
	if err := s.apply(rec); err != nil {
		return View{}, err
	}
	if s.change != nil {
		s.change()
	}
	return s.View(), nil
}
