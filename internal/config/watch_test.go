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
		"several keys":   {base + "features: {logs: false}\nrepos: [o/r]\n", "features,repos"},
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
