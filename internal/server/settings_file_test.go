package server

import (
	"errors"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/settingsapi"
	"github.com/versatile-sh/mitoshi/internal/settings"
)

func configOf(t *testing.T, src string) *config.Config {
	t.Helper()
	c, err := config.Parse("mitoshi.yaml", []byte(src), nil)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func fileOf(c *config.Config) func() (*config.Config, error) {
	return func() (*config.Config, error) { return c, nil }
}

func TestAFileReadBeforeASaveInThePageDoesNotUndoIt(t *testing.T) {
	t.Parallel()
	fk := &liveFake{}
	s, _ := newSettingsServer(t, fk.hooks(filepath.Join(t.TempDir(), "mitoshi.yaml")), Options{Mode: core.ModeLocal})
	ratio := func() float64 { return s.settings.Config().Thresholds["PAR001"]["ratio"] }
	saved := make(chan int, 1)
	save := func() {
		saved <- send(s.Handler(), http.MethodPatch, "/api/settings", `{"detectors":{"PAR001":{"thresholds":{"ratio":5}}}}`).Code
	}
	if _, err := s.settingsH.ApplyFile(t.Context(), func() (*config.Config, error) {
		before := configOf(t, "thresholds: {PAR001: {ratio: 2}}\n")
		go save()
		for end := time.Now().Add(200 * time.Millisecond); len(saved) == 0 && time.Now().Before(end); {
			time.Sleep(time.Millisecond)
		}
		return before, nil
	}); err != nil {
		t.Fatal(err)
	}
	if code := <-saved; code != http.StatusOK || ratio() != 5 {
		t.Fatalf("the save answered %d and the ratio is %v, want the 5 of the page", code, ratio())
	}
}

func TestAFileIsAppliedUnderTheStoredSettings(t *testing.T) {
	t.Parallel()
	store := settings.WithValidation(settings.NewMemory(time.Now), settingsapi.Validators(nil))
	if _, err := store.Put(t.Context(), settings.Write{Scope: settings.GlobalScope, Key: settings.KeyDetectors, Body: []byte(`{"thresholds":{"PAR001":{"ratio":4}}}`), Actor: "alice"}); err != nil {
		t.Fatal(err)
	}
	fk := &liveFake{}
	hooks := fk.hooks("")
	hooks.Store, hooks.Base = store, configOf(t, "")
	var err error
	if hooks.Config, hooks.Versions, err = settingsapi.LoadSettings(t.Context(), store, hooks.Base, nil); err != nil {
		t.Fatal(err)
	}
	s, audit := newSettingsServer(t, hooks, Options{Mode: core.ModeLocal})
	ratio := func() float64 { return s.settings.Config().Thresholds["PAR001"]["ratio"] }
	for _, c := range []struct {
		file string
		want float64
		keys []string
	}{
		{"polling: {idle_max_s: 120}\n", 4, []string{"polling"}},
		{"thresholds: {PAR001: {ratio: 2}}\n", 2, []string{"thresholds", "polling"}},
		{"", 4, []string{"thresholds"}},
	} {
		ch, err := s.settingsH.ApplyFile(t.Context(), fileOf(configOf(t, c.file)))
		if err != nil || ratio() != c.want || !slices.Equal(ch.Changed, c.keys) {
			t.Fatalf("%q: ratio %v, changed %v, err %v", c.file, ratio(), ch.Changed, err)
		}
		if got := fk.reconfigure[len(fk.reconfigure)-1].Thresholds["PAR001"]["ratio"]; got != c.want {
			t.Fatalf("%q: the engines run with %v", c.file, got)
		}
	}
	if n := len(slices.DeleteFunc(audit.auditActions(), func(a string) bool { return a != "settings.file" })); n != 3 {
		t.Errorf("%d audit entries", n)
	}
	if rec := send(s.Handler(), http.MethodPatch, "/api/settings", `{"detectors":{"PAR001":{"thresholds":{"ratio":5}}}}`); rec.Code != http.StatusOK || ratio() != 5 {
		t.Fatalf("a page save after a file change: %d %s", rec.Code, rec.Body)
	}
}

func TestAFileTheProcessCannotFollowChangesNothing(t *testing.T) {
	t.Parallel()
	fk := &liveFake{repos: []string{"o/r"}}
	hooks := fk.hooks("mitoshi.yaml")
	hooks.Reconfigure = func(*config.Config) error {
		return errors.New("mitoshi.yaml:3: sink ops: environment variable OPS_URL is empty")
	}
	s, audit := newSettingsServer(t, hooks, Options{Mode: core.ModeLocal})
	before := s.settings.Config()
	if _, err := s.settingsH.ApplyFile(t.Context(), fileOf(configOf(t, "repos: [o/second]\ndisable: [PAR001]\n"))); err == nil {
		t.Fatal("no error")
	}
	if s.settings.Config() != before || len(fk.followed) != 0 || len(audit.auditActions()) != 0 {
		t.Fatalf("followed %v, audit %v", fk.followed, audit.auditActions())
	}
	shown := decode(t, send(s.Handler(), http.MethodGet, "/api/settings", ""))["config"].(map[string]any)
	if msgs := rowsOf(shown["errors"], "message"); len(msgs) != 1 || !strings.Contains(msgs[0], "OPS_URL is empty") || shown["failed_at"] == nil {
		t.Fatalf("config = %v", shown)
	}
}
