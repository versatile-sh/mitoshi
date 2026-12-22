package extension

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/settings"
)

func TestASwitchOutlivesTheProcess(t *testing.T) {
	t.Parallel()
	path, ctx := filepath.Join(t.TempDir(), "state", "extensions.json"), context.Background()
	open := func() *Switches {
		return NewSwitches(settings.NewFileDocument(path, settings.KeyExtensions, nil), true)
	}
	s, audits := open(), 0
	if changed, err := s.Load(ctx); err != nil || changed || len(s.Off()) != 0 {
		t.Fatalf("nothing was stored: %v, %v", s.Off(), err)
	}
	audit := func() error { audits++; return nil }
	for _, name := range []string{"b", "a", "b"} {
		if err := s.Set(ctx, "local", name, false, audit); err != nil {
			t.Fatal(err)
		}
	}
	other := open()
	if changed, err := other.Load(ctx); err != nil || !changed || !slices.Equal(other.Off(), []string{"a", "b"}) || audits != 3 {
		t.Errorf("after a start: %v, %v, %d audits", other.Off(), err, audits)
	}
	if err := s.Set(ctx, "local", "a", true, audit); err != nil || !slices.Equal(s.Off(), []string{"b"}) {
		t.Errorf("switched on: %v, %v", s.Off(), err)
	}
	refused := errors.New("no audit")
	if err := s.Set(ctx, "local", "c", false, func() error { return refused }); !errors.Is(err, refused) || !slices.Equal(s.Off(), []string{"b"}) {
		t.Errorf("a change that could not be audited: %v, %v", s.Off(), err)
	}
	if err := s.Set(ctx, "local", "../x", false, audit); err == nil {
		t.Error("a name that no extension can have was stored")
	}
}

type racing struct {
	settings.Store
	before func()
}

func (r *racing) Put(ctx context.Context, w settings.Write) (settings.Record, error) {
	if before := r.before; before != nil {
		r.before = nil
		before()
	}
	return r.Store.Put(ctx, w)
}

func TestTwoReplicasSwitchAtTheSameTime(t *testing.T) {
	t.Parallel()
	store, ctx, audit := settings.NewMemory(time.Now), context.Background(), func() error { return nil }
	two := NewSwitches(store, true)
	one := NewSwitches(&racing{Store: store, before: func() {
		if err := two.Set(ctx, "bo", "b", false, audit); err != nil {
			t.Error(err)
		}
	}}, true)
	if err := one.Set(ctx, "ana", "a", false, audit); err != nil {
		t.Fatal(err)
	}
	if _, err := two.Load(ctx); err != nil || !slices.Equal(two.Off(), []string{"a", "b"}) || !slices.Equal(one.Off(), two.Off()) {
		t.Errorf("switches = %v and %v, %v", one.Off(), two.Off(), err)
	}
}

func TestSwitchesThatAreNotValid(t *testing.T) {
	t.Parallel()
	for body, want := range map[string]string{`{"off": 1}`: "not valid", `{"off": ["A"]}`: "cannot be the name", `{"off": ["a", "a"]}`: ""} {
		if err := ValidateSwitches("", []byte(body)); (err == nil) != (want == "") || err != nil && !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", body, err)
		}
	}
}
