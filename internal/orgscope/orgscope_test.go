package orgscope_test

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/discover"
	"github.com/versatile-sh/mitoshi/internal/orgscope"
	"github.com/versatile-sh/mitoshi/internal/settings"
)

func TestSetNormalizesPersistsAndNotifies(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "org-scope.json")
	var changes int
	f := discover.New(discover.Options{})
	s := orgscope.New(settings.NewFileDocument(path, settings.KeyOrgScope, nil), f, func() { changes++ })
	if s.View().Chosen {
		t.Fatal("a fresh scope must not be chosen")
	}
	v, err := s.Set(context.Background(), "me", []string{"Acme", "acme", "Ana"}, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !v.Chosen || v.Version != 1 || !reflect.DeepEqual(v.Owners, []string{"acme", "ana"}) || changes != 1 {
		t.Fatalf("view = %+v changes = %d", v, changes)
	}
	again := discover.New(discover.Options{})
	s2 := orgscope.New(settings.NewFileDocument(path, settings.KeyOrgScope, nil), again, nil)
	if err := s2.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := s2.View(); !got.Chosen || !reflect.DeepEqual(got.Owners, []string{"acme", "ana"}) || !reflect.DeepEqual(again.Orgs(), []string{"acme", "ana"}) {
		t.Fatalf("reloaded = %+v", got)
	}
}

func TestShowAllIsAChoice(t *testing.T) {
	t.Parallel()
	f := discover.New(discover.Options{})
	s := orgscope.New(settings.NewMemory(nil), f, nil)
	v, err := s.Set(context.Background(), "me", nil, 0, nil)
	if err != nil || !v.Chosen || len(v.Owners) != 0 {
		t.Fatalf("view = %+v err = %v", v, err)
	}
}

func TestPinnedScopeRefusesAWrite(t *testing.T) {
	t.Parallel()
	f := discover.New(discover.Options{Orgs: []string{"acme"}})
	s := orgscope.New(settings.NewMemory(nil), f, nil)
	if _, err := s.Set(context.Background(), "me", []string{"zed"}, 0, nil); !errors.Is(err, orgscope.ErrPinned) {
		t.Fatalf("err = %v", err)
	}
	if v := s.View(); !v.Pinned || !reflect.DeepEqual(v.Owners, []string{"acme"}) {
		t.Fatalf("view = %+v", v)
	}
}

func TestSetRejectsInvalidOwnersStaleVersionsAndAuditFailure(t *testing.T) {
	t.Parallel()
	f := discover.New(discover.Options{})
	s := orgscope.New(settings.NewMemory(nil), f, nil)
	ctx := context.Background()
	if _, err := s.Set(ctx, "me", []string{"bad owner"}, 0, nil); !errors.Is(err, orgscope.ErrInvalid) {
		t.Fatalf("invalid err = %v", err)
	}
	boom := errors.New("audit down")
	if _, err := s.Set(ctx, "me", []string{"a"}, 0, func(_, _ settings.Record) error { return boom }); !errors.Is(err, boom) {
		t.Fatalf("audit err = %v", err)
	}
	if s.View().Chosen {
		t.Fatal("an unaudited change was kept")
	}
	if _, err := s.Set(ctx, "me", []string{"a"}, 0, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Set(ctx, "me", []string{"b"}, 0, nil); !errors.Is(err, settings.ErrConflict) {
		t.Fatalf("stale err = %v", err)
	}
}

func TestRefreshPicksUpAnotherReplicasChange(t *testing.T) {
	t.Parallel()
	shared := settings.NewMemory(nil)
	a := orgscope.New(shared, discover.New(discover.Options{}), nil)
	var changes int
	b := orgscope.New(shared, discover.New(discover.Options{}), func() { changes++ })
	if _, err := a.Set(context.Background(), "me", []string{"acme"}, 0, nil); err != nil {
		t.Fatal(err)
	}
	if err := b.Refresh(context.Background()); err != nil || changes != 1 {
		t.Fatalf("changes = %d err = %v", changes, err)
	}
	if err := b.Refresh(context.Background()); err != nil || changes != 1 {
		t.Fatalf("an unchanged refresh signalled: %d", changes)
	}
	if !reflect.DeepEqual(b.View().Owners, []string{"acme"}) {
		t.Fatalf("view = %+v", b.View())
	}
}

func TestValidateDocument(t *testing.T) {
	t.Parallel()
	if err := orgscope.ValidateDocument("_global", []byte(`{"owners":["acme"]}`)); err != nil {
		t.Fatal(err)
	}
	if err := orgscope.ValidateDocument("_global", []byte(`{"owners":["a b"]}`)); err == nil {
		t.Fatal("an invalid owner was accepted")
	}
}
