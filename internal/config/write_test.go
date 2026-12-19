package config

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func noEnv(string) string { return "" }

func ptr[T any](v T) *T { return &v }

const sample = `# my settings
thresholds:
  PAR001:
    ratio: 2
# keep the sinks
sinks:
  - type: slack
    url_env: HOOK_URL
dashboard:
  panels:
    - id: runs
      type: runs
      span: 12
`

func TestSaveKeepsUnmanagedKeysAndComments(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "mitoshi.yaml")
	if err := os.WriteFile(path, []byte(sample), 0o640); err != nil {
		t.Fatal(err)
	}
	th := map[string]map[string]float64{"PAR001": {"ratio": 1.5}, "REG001": {"pct": 20}}
	err := Save(path, Patch{
		Repos:      ptr([]string{"a/b", "c/d"}),
		Polling:    ptr(Polling{FastS: 2, SlowS: 20}),
		Disable:    ptr([]string{"PAR004"}),
		Thresholds: &th,
	}, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	text := string(b)
	for _, want := range []string{"# my settings", "# keep the sinks", "sinks:\n  - type: slack", "dashboard:\n  panels:", "ratio: 1.5", "pct: 20", "  - a/b", "fast_s: 2", "  - PAR004"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in:\n%s", want, text)
		}
	}
	c, err := Load(path, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(c.Repos, []string{"a/b", "c/d"}) || c.Polling != (Polling{FastS: 2, SlowS: 20}) || c.Disable[0] != "PAR004" {
		t.Fatalf("round trip: %+v", c)
	}
	if st, _ := os.Stat(path); st.Mode().Perm() != 0o640 {
		t.Fatalf("mode = %v", st.Mode().Perm())
	}
}

func TestSaveRemovesEmptiedBlocks(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "mitoshi.yaml")
	if err := os.WriteFile(path, []byte(sample), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Save(path, Patch{Thresholds: ptr(map[string]map[string]float64{})}, noEnv); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	if strings.Contains(string(b), "thresholds") || !strings.Contains(string(b), "# keep the sinks") {
		t.Fatalf("unexpected result:\n%s", b)
	}
}

func TestSaveCreatesMissingFileAndDirectory(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "nested", "mitoshi.yaml")
	if err := Save(path, Patch{Repos: ptr([]string{"o/r"})}, noEnv); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(path)
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("stat = %v, %v", st, err)
	}
	c, err := Load(path, noEnv)
	if err != nil || len(c.Repos) != 1 {
		t.Fatalf("load = %+v, %v", c, err)
	}
}

func TestSaveRejectsAnInvalidResultAndLeavesTheFile(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "mitoshi.yaml")
	if err := os.WriteFile(path, []byte(sample), 0o600); err != nil {
		t.Fatal(err)
	}
	err := Save(path, Patch{Repos: ptr([]string{"not a repo"})}, noEnv)
	if err == nil {
		t.Fatal("want an error")
	}
	b, _ := os.ReadFile(path)
	if string(b) != sample {
		t.Fatalf("file changed:\n%s", b)
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Fatalf("leftover files: %v", entries)
	}
}

func TestSaveJSONKeepsUnknownKeys(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "mitoshi.json")
	if err := os.WriteFile(path, []byte(`{"features":{"prs":false},"repos":["x/y"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Save(path, Patch{Repos: ptr([]string{})}, noEnv); err != nil {
		t.Fatal(err)
	}
	c, err := Load(path, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	if c.Features.PRs || len(c.Repos) != 0 {
		t.Fatalf("config = %+v", c)
	}
}

func TestSaveRefusesAFlowRoot(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "mitoshi.yaml")
	if err := os.WriteFile(path, []byte(`{"features": {"prs": false}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Save(path, Patch{Repos: ptr([]string{"o/r"})}, noEnv); !errors.Is(err, ErrFlowRoot) {
		t.Fatalf("err = %v", err)
	}
}

func TestParseValidatesReposAndPolling(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"bad repo":      "repos:\n  - nope\n",
		"duplicate":     "repos:\n  - a/b\n  - A/B\n",
		"fast too big":  "polling:\n  fast_s: 30\n  slow_s: 10\n",
		"zero interval": "polling:\n  fast_s: 0\n",
		"unknown key":   "polling:\n  every: 3\n",
	}
	for name, src := range cases {
		if _, err := Parse("c.yaml", []byte(src), noEnv); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestUserPathPrefersXDG(t *testing.T) {
	t.Parallel()
	env := func(k string) string { return map[string]string{"XDG_CONFIG_HOME": "/x", "HOME": "/h"}[k] }
	if got := UserPath(env); got != filepath.Join("/x", "mitoshi", "mitoshi.yaml") {
		t.Fatalf("UserPath = %q", got)
	}
	home := func(k string) string { return map[string]string{"HOME": "/h"}[k] }
	if got := UserPath(home); got != filepath.Join("/h", ".config", "mitoshi", "mitoshi.yaml") {
		t.Fatalf("UserPath = %q", got)
	}
	if UserPath(noEnv) != "" {
		t.Fatal("want empty")
	}
}

func TestOpenFallsBackToTheUserFile(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	env := func(k string) string { return map[string]string{"XDG_CONFIG_HOME": home}[k] }
	if err := Save(UserPath(env), Patch{Repos: ptr([]string{"o/r"})}, env); err != nil {
		t.Fatal(err)
	}
	c, err := Open("", t.TempDir(), env)
	if err != nil || len(c.Repos) != 1 {
		t.Fatalf("Open = %+v, %v", c, err)
	}
}

func TestSaveRejectsInjectedKeys(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "mitoshi.yaml")
	bad := map[string]map[string]float64{"REG001": {"x\ndetectors": 1}}
	if err := Save(path, Patch{Thresholds: &bad}, noEnv); err == nil {
		t.Fatal("expected an error")
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("file written")
	}
}

func TestPollingRejectsReconcileBelowFast(t *testing.T) {
	t.Parallel()
	if _, err := Parse("m.yaml", []byte("polling: { fast_s: 30, slow_s: 60, reconcile_s: 5 }\n"), noEnv); err == nil {
		t.Fatal("expected an error")
	}
}

func TestPollingHookWindowParsesAndRoundTrips(t *testing.T) {
	t.Parallel()
	c, err := Parse("m.yaml", []byte("polling: { hook_window_s: 120 }\n"), noEnv)
	if err != nil || c.Polling.HookWindowS != 120 {
		t.Fatalf("Parse = %+v, %v", c.Polling, err)
	}
	path := filepath.Join(t.TempDir(), "mitoshi.yaml")
	if err := Save(path, Patch{Polling: &Polling{HookWindowS: 90}}, noEnv); err != nil {
		t.Fatal(err)
	}
	got, err := Open(path, t.TempDir(), noEnv)
	if err != nil || got.Polling.HookWindowS != 90 {
		t.Fatalf("Open = %+v, %v", got.Polling, err)
	}
	if _, err := Parse("m.yaml", []byte("polling: { hook_window_s: 0 }\n"), noEnv); err == nil {
		t.Fatal("zero window must fail")
	}
}
