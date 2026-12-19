package provider

import (
	"context"
	"iter"
	"strings"
	"testing"
)

type stub struct{ id string }

func (s stub) ID() string                 { return s.id }
func (s stub) Capabilities() Capabilities { return Capabilities{} }
func (s stub) Stream(context.Context, Request) (iter.Seq2[Event, error], error) {
	return nil, nil
}

func registerStub(t *testing.T) {
	t.Helper()
	regMu.Lock()
	factories["stub"] = func(e Entry, d Deps) (Provider, error) {
		if e.APIKeyEnv != "" && d.Getenv(e.APIKeyEnv) == "" {
			return nil, &Error{Provider: e.ID, Kind: ErrUnauthorized, Message: "environment variable " + e.APIKeyEnv + " is empty"}
		}
		return stub{id: e.ID}, nil
	}
	regMu.Unlock()
	t.Cleanup(func() {
		regMu.Lock()
		delete(factories, "stub")
		regMu.Unlock()
	})
}

func TestBuildRejectsUnknownKind(t *testing.T) {
	registerStub(t)
	_, err := Build([]Entry{{ID: "x", Kind: "nope", Locality: Private, Models: []string{"m"}}}, Deps{Getenv: func(string) string { return "" }})
	if err == nil || !strings.Contains(err.Error(), `unknown kind "nope"`) || !strings.Contains(err.Error(), "stub") {
		t.Fatalf("err = %v, want unknown kind naming the known kinds", err)
	}
}

func TestValidateEntries(t *testing.T) {
	registerStub(t)
	ok := Entry{ID: "a", Kind: "stub", Locality: External, Models: []string{"m"}}
	cases := map[string][]Entry{
		"bad id":         {{ID: "A b", Kind: "stub", Locality: External, Models: []string{"m"}}},
		"duplicate":      {ok, ok},
		"bad locality":   {{ID: "a", Kind: "stub", Locality: "cloud", Models: []string{"m"}}},
		"key not a name": {{ID: "a", Kind: "stub", Locality: External, APIKeyEnv: "sk-abc123", Models: []string{"m"}}},
		"no models":      {{ID: "a", Kind: "stub", Locality: External}},
	}
	for name, entries := range cases {
		if err := Validate(entries); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	if err := Validate([]Entry{ok}); err != nil {
		t.Fatalf("valid entry rejected: %v", err)
	}
}

func TestBuildAndSet(t *testing.T) {
	registerStub(t)
	set, err := Build([]Entry{{ID: "a", Kind: "stub", Locality: Private, Models: []string{"m"}}}, Deps{Getenv: func(string) string { return "" }})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := set.Provider("a"); !ok {
		t.Fatal("provider a missing")
	}
	if _, ok := set.Embedder("a"); ok {
		t.Fatal("stub must not be an embedder")
	}
	if got := set.IDs(); len(got) != 1 || got[0] != "a" {
		t.Fatalf("ids = %v", got)
	}
}

func TestScrubber(t *testing.T) {
	s := NewScrubber(nil, 20, "SECRETVALUE")
	if got := s("token SECRETVALUE is bad"); strings.Contains(got, "SECRETVALUE") {
		t.Fatalf("secret survived: %q", got)
	}
	if got := s(strings.Repeat("x", 100)); len([]rune(got)) > 23 {
		t.Fatalf("not truncated: %q", got)
	}
}

func TestLooksPrivate(t *testing.T) {
	t.Parallel()
	for base, want := range map[string]bool{
		"http://localhost:11434/v1": true,
		"http://10.0.0.5/v1":        true,
		"http://127.0.0.1:8080":     true,
		"http://llm.internal/v1":    true,
		"http://ollama:11434":       true,
		"https://api.openai.com/v1": false,
		"https://8.8.8.8/v1":        false,
		"://bad":                    false,
	} {
		if got := looksPrivate(base); got != want {
			t.Errorf("looksPrivate(%q) = %v, want %v", base, got, want)
		}
	}
}
