package extension

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/settings"
)

const (
	maxSwitches   = 200
	switchRetries = 5
)

// Switches keeps the names of the extensions that a person switched off.
type Switches struct {
	store settings.Store
	kept  bool

	mu      sync.Mutex
	off     []string
	version int
}

type switchesDoc struct {
	Off []string `json:"off"`
}

func readSwitches(body []byte) ([]string, error) {
	var d switchesDoc
	if len(body) == 0 {
		return nil, nil
	}
	if err := json.Unmarshal(body, &d); err != nil {
		return nil, errors.New("extension: the switches are not valid")
	}
	slices.Sort(d.Off)
	d.Off = slices.Compact(d.Off)
	if len(d.Off) > maxSwitches {
		return nil, fmt.Errorf("extension: at most %d extensions can be switched off", maxSwitches)
	}
	if i := slices.IndexFunc(d.Off, func(name string) bool { return !config.ExtensionName(name) }); i >= 0 {
		return nil, fmt.Errorf("extension: %q cannot be the name of an extension", d.Off[i])
	}
	return d.Off, nil
}

// ValidateSwitches checks a stored document as Set does.
func ValidateSwitches(_ string, body []byte) error {
	_, err := readSwitches(body)
	return err
}

// NewSwitches returns the switches that store keeps; kept says whether they outlive the process.
func NewSwitches(store settings.Store, kept bool) *Switches {
	return &Switches{store: store, kept: kept}
}

// Kept reports whether a switch stays as it is after the next start.
func (s *Switches) Kept() bool { return s.kept }

// Off returns the names of the extensions that are switched off.
func (s *Switches) Off() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.off)
}

func (s *Switches) take(rec settings.Record) (bool, error) {
	off, err := readSwitches(rec.Body)
	if err != nil {
		return false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	changed := !slices.Equal(off, s.off)
	s.off, s.version = off, rec.Version
	return changed, nil
}

// Load reads what is stored and reports whether it differs from what was known.
func (s *Switches) Load(ctx context.Context) (bool, error) {
	rec, _, err := s.store.Get(ctx, settings.GlobalScope, settings.KeyExtensions)
	if err != nil {
		return false, err
	}
	return s.take(rec)
}

// Set switches the extension called name on or off. audit runs before the change is stored, and an error of it leaves everything as it was.
func (s *Switches) Set(ctx context.Context, actor, name string, on bool, audit func() error) error {
	if !config.ExtensionName(name) {
		return fmt.Errorf("extension: %q cannot be the name of an extension", name)
	}
	var err error
	for range switchRetries {
		if _, err = s.Load(ctx); err != nil {
			return err
		}
		s.mu.Lock()
		next, version := slices.DeleteFunc(slices.Clone(s.off), func(n string) bool { return n == name }), s.version
		s.mu.Unlock()
		if !on {
			next = append(next, name)
		}
		slices.Sort(next)
		var body []byte
		if body, err = json.Marshal(switchesDoc{Off: append([]string{}, next...)}); err != nil {
			return err
		}
		var rec settings.Record
		rec, err = s.store.Put(ctx, settings.Write{
			Scope: settings.GlobalScope, Key: settings.KeyExtensions, Expected: version, Body: body, Actor: actor,
			Record: func(_, _ settings.Record) error { return audit() },
		})
		if err == nil {
			_, err = s.take(rec)
			return err
		}
		if !errors.Is(err, settings.ErrConflict) {
			return err
		}
	}
	return err
}
