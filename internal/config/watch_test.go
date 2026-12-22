package config

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAWatchedFileIsReadOnceItStopsChanging(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "mitoshi.yaml")
	write := func(body string) {
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Error(err)
		}
	}
	write("disable: [CAC001]\n")
	src := Source{Path: path}
	got := make(chan string, 8)
	force := make(chan struct{}, 1)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	started := src.Stamp()
	go func() {
		defer close(done)
		Watch(ctx, 20*time.Millisecond, src.Stamp, started, force, func(forced bool) {
			c, err := src.Open()
			switch {
			case err != nil:
				got <- err.Error()
			case forced:
				got <- "forced " + strings.Join(c.Disable, ",")
			default:
				got <- strings.Join(c.Disable, ",")
			}
		})
	}()
	next := func(want string) {
		t.Helper()
		select {
		case v := <-got:
			if !strings.Contains(v, want) {
				t.Fatalf("read %q, want %q", v, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("no read, want %q", want)
		}
	}
	write("disable: [CAC001, SET001]\n")
	next("CAC001,SET001")
	write("disable: [CAC001, SET001]\nthreshold: {}\n")
	next(`mitoshi.yaml:2: unknown key "threshold"`)
	force <- struct{}{}
	next("unknown key")
	write("disable: [SET001]\n")
	next("SET001")
	select {
	case v := <-got:
		t.Fatalf("a file nobody touched was read again: %q", v)
	case <-time.After(150 * time.Millisecond):
	}
	cancel()
	<-done
}

func TestChangedNamesTheKeysThatMeanSomethingElse(t *testing.T) {
	t.Parallel()
	parse := func(src string) *Config {
		t.Helper()
		c, err := Parse("mitoshi.yaml", []byte(src), nil)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	base := "thresholds: {PAR001: {ratio: 3}}\nsinks:\n  - {type: slack, url_env: A}\n"
	for name, tc := range map[string]struct{ next, want string }{
		"only the text":  {"# a comment\nsinks: [{url_env: A, type: slack}]\nthresholds:\n  PAR001:\n    ratio: 3.0\ndisable: []\n", ""},
		"a threshold":    {strings.Replace(base, "3", "4", 1), "thresholds"},
		"several keys":   {base + "features: {logs: false}\nrepos: [o/r]\nextensions: {programs: false}\n", "features,repos,extensions"},
		"a budget":       {base + "cost: {budget: {monthly_usd: 100}}\n", "cost"},
		"a deploy":       {base + "delivery: {o/r: \"branch:main\"}\n", "delivery"},
		"a removed sink": {"thresholds: {PAR001: {ratio: 3}}\n", "sinks"},
	} {
		if got := strings.Join(parse(base).Changed(parse(tc.next)), ","); got != tc.want {
			t.Errorf("%s: changed %q, want %q", name, got, tc.want)
		}
	}
	restart := parse(base).NeedsRestart(parse(base + "github: {actions: {write: true}}\npolling: {sync: background, fast_s: 5}\n"))
	if len(restart) != 2 || restart[0].Key != "github.actions.write" || restart[1].Key != "polling.sync" {
		t.Errorf("restart = %+v", restart)
	}
}

func TestExtensionsSection(t *testing.T) {
	t.Parallel()
	digest := "sha256:" + strings.Repeat("ab", 32)
	c, err := Parse("/etc/mitoshi/mitoshi.yaml", []byte("extensions:\n  dir: ext\n  secrets: /run/secrets\n  programs: true\n  pinned_only: true\n  pins:\n    slow-pull: "+digest+"\n"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if e := c.Extensions; e.Programs == nil || !*e.Programs || !e.PinnedOnly || e.Pins["slow-pull"] != digest || c.ExtensionSecrets("/x") != "/run/secrets" || c.ExtensionDir(nil, true) != "/etc/mitoshi/ext" {
		t.Errorf("extensions = %+v", e)
	}
	env := func(k string) string { return map[string]string{"XDG_CONFIG_HOME": "/home/ana/.config"}[k] }
	plain, err := Parse("/work/clone/mitoshi.yaml", nil, env)
	if err != nil {
		t.Fatal(err)
	}
	if got := plain.ExtensionDir(env, false); got != "/home/ana/.config/mitoshi/extensions" {
		t.Errorf("a dashboard on a machine looks in %q, want the folder of the user and never the one of a clone", got)
	}
	if got := plain.ExtensionDir(env, true); got != "/work/clone/extensions" || plain.ExtensionSecrets(got) != "/work/clone/extension-secrets" {
		t.Errorf("a team server looks in %q and %q", got, plain.ExtensionSecrets(got))
	}
	for src, want := range map[string]string{
		"extensions: {pins: {Slow: sha256:x}}":      "cannot be the name",
		"extensions: {pins: {slow: sha256:abc}}":    "64 hex digits",
		"extensions: {programs: yes}":               "true or false",
		"extensions: {allow: true}":                 "unknown key",
		"extensions: {enabled: false, dir: [a, b]}": "must be text",
	} {
		if _, err := Parse("mitoshi.yaml", []byte(src), nil); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", src, err, want)
		}
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "mitoshi.yaml"), []byte("extensions: {dir: ./here}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open("", dir, env); err == nil || !strings.Contains(err.Error(), "--config") {
		t.Errorf("a file found in a repository said which extensions run: %v", err)
	}
}

func TestSinksReadTheirSecretsFromFilesAndHaveOneNameEach(t *testing.T) {
	t.Parallel()
	c, err := Parse("/etc/mitoshi/mitoshi.yaml", []byte("sinks:\n  - {type: webhook, url_file: secrets/url, secret_file: /run/key}\n"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if s := c.SinkSpecs()[0]; s.URLFile != "/etc/mitoshi/secrets/url" || s.SecretFile != "/run/key" || c.Sinks[0].URLFile != "secrets/url" {
		t.Errorf("spec = %+v", s)
	}
	for src, want := range map[string]string{
		"sinks:\n  - {type: slack, url_env: A, url_file: b}":                                     "not both",
		"sinks:\n  - {type: slack}":                                                              "url_env",
		"sinks:\n  - {type: slack, url_env: A, name: x}\n  - {type: teams, url_env: B, name: x}": ":3: sink: the name \"x\" is used twice",
	} {
		if _, err := Parse("mitoshi.yaml", []byte(src), nil); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", src, err, want)
		}
	}
}
