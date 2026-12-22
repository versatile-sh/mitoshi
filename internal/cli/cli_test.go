package cli

import (
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func sample() *Command {
	c := New("serve", "[<url>]", "The dashboard of your repositories.").First("open")
	c.Bool("open", false, "open it in the browser")
	c.String("addr", "127.0.0.1:7788", "listen on this `address`")
	c.Duration("every", 3*time.Second, "read GitHub this often, which is a text long enough to need more than one line of the help")
	c.Int("a-flag-with-a-long-name", 0, "how `many`")
	c.String("format", "json", "`json|md`: how to print it")
	return c
}

func read(c *Command, args ...string) (words []string, code int, ok bool, out, errs string) {
	var stdout, stderr strings.Builder
	words, code, ok = c.Read(args, &stdout, &stderr)
	return words, code, ok, stdout.String(), stderr.String()
}

func TestHelpGoesToStdoutAndEndsWell(t *testing.T) {
	t.Parallel()
	const want = `usage: mitoshi serve [<url>] [flags]

The dashboard of your repositories.

Flags:
  --open                  open it in the browser

Other flags:
  --a-flag-with-a-long-name many
                          how many
  --addr address          listen on this address (default 127.0.0.1:7788)
  --every duration        read GitHub this often, which is a text long enough to
                          need more than one line of the help (default 3s)
  --format json|md        how to print it (default json)
`
	for _, flag := range []string{"--help", "-h"} {
		_, code, ok, out, errs := read(sample(), "word", flag)
		if ok || code != 0 || errs != "" || out != want {
			t.Errorf("%s: ok %v, exit %d, stderr %q, stdout\n%s", flag, ok, code, errs, out)
		}
		for line := range strings.Lines(out) {
			if n := utf8.RuneCountInString(line); n > helpWidth+1 {
				t.Errorf("a line of %d characters: %q", n, line)
			}
		}
	}
}

func TestACommandWithoutFlagsHasNone(t *testing.T) {
	t.Parallel()
	if _, _, _, out, _ := read(New("version", "", "Prints the version."), "--help"); out != "usage: mitoshi version\n\nPrints the version.\n" {
		t.Errorf("%q", out)
	}
}

func TestTheFlagsStandBeforeAnotherProgramInTheHelp(t *testing.T) {
	t.Parallel()
	c := New("run", "[-- <command>...]", "Runs it.").Leading()
	c.Bool("quiet", false, "print less")
	if _, _, _, out, _ := read(c, "--help"); !strings.HasPrefix(out, "usage: mitoshi run [flags] [-- <command>...]\n") {
		t.Errorf("%q", out)
	}
}

func TestAMistakeIsOneShortErrorAndTheWayToTheHelp(t *testing.T) {
	t.Parallel()
	const help = "\nRun mitoshi serve --help to see how to use it.\n"
	for args, want := range map[string]string{
		"--opne":        "mitoshi serve: there is no flag --opne. Did you mean --open?",
		"--colour":      "mitoshi serve: there is no flag --colour.",
		"url --addr":    "mitoshi serve: --addr needs a value.",
		"--every soon":  `mitoshi serve: invalid value "soon" for --every: parse error.`,
		"--open=maybe":  `mitoshi serve: invalid boolean value "maybe" for --open: parse error.`,
		"-addr=x --e=1": "mitoshi serve: there is no flag --e.",
	} {
		_, code, ok, out, errs := read(sample(), strings.Fields(args)...)
		if ok || code != 2 || out != "" || errs != want+help {
			t.Errorf("%s: ok %v, exit %d, stdout %q, stderr %q", args, ok, code, out, errs)
		}
	}
}

func TestFlagsStandBeforeAndAfterTheWords(t *testing.T) {
	t.Parallel()
	c := sample()
	words, _, ok, _, _ := read(c, "one", "--open", "two", "-addr", "x")
	if !ok || !slices.Equal(words, []string{"one", "two"}) || c.Lookup("open").Value.String() != "true" || c.Lookup("addr").Value.String() != "x" {
		t.Errorf("ok %v, words %q", ok, words)
	}
}

func TestTheFlagsOfAnotherProgramAreItsOwn(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"--open", "go", "test", "--every"}, {"--open", "--", "go", "test", "--every"}} {
		words, _, ok, _, errs := read(sample().Leading(), args...)
		if !ok || !slices.Equal(words, []string{"go", "test", "--every"}) {
			t.Errorf("%q: words %q, stderr %q", args, words, errs)
		}
	}
}

func TestClosestFindsATypoAndNothingFarther(t *testing.T) {
	t.Parallel()
	known := []string{"serve", "server", "watch", "analyze", "tui", "mcp", "run"}
	for word, want := range map[string]string{
		"srve": "serve", "sevrer": "server", "analyse": "analyze", "wacth": "watch", "ru": "run", "serve": "serve",
		"start": "", "x": "", "": "", "dashboard": "",
	} {
		if got := Closest(word, known); got != want {
			t.Errorf("%q: %q, want %q", word, got, want)
		}
	}
}
