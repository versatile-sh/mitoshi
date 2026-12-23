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

func team(name string) *Command {
	c := New(name, "", "A command of a team.").First("config", "user")
	c.String("config", "", "configuration `file` of the server")
	c.String("server", "", "`URL` of the server")
	c.String("repo", "", "the repository, as `owner/name`")
	c.String("user", "", "GitHub `login` of the person")
	c.String("provider", "", "the `id` of a provider")
	c.Bool("in-place", false, "take the database as it is")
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

func TestTheHelpBeginsWithWhatPeopleType(t *testing.T) {
	t.Parallel()
	c := New("analyze", "[<run>]", "Says why a run failed, where its time went and what to change, for a person or a script.").
		Example("mitoshi analyze", "the newest run of the branch you are on").
		Example("mitoshi analyze owner/name#12", "the newest run of a pull request")
	c.Bool("quiet", false, "print less")
	const want = `usage: mitoshi analyze [<run>] [flags]

Says why a run failed, where its time went and what to change, for a person or a
script.

Examples:
  mitoshi analyze         the newest run of the branch you are on
  mitoshi analyze owner/name#12
                          the newest run of a pull request

Flags:
  --quiet                 print less
`
	if _, _, _, out, _ := read(c, "--help"); out != want {
		t.Errorf("%s", out)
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
		"url --addr":    "mitoshi serve: a value is missing: --addr <address>",
		"--format":      "mitoshi serve: a value is missing: --format <json|md>",
		"--every soon":  `mitoshi serve: --every takes a time such as 15s, 10m or 2h, not "soon".`,
		"--open=maybe":  `mitoshi serve: --open takes true or false, not "maybe".`,
		"--open False":  "mitoshi serve: the value of --open goes behind an equals sign: --open=false",
		"-open on url":  "mitoshi serve: the value of --open goes behind an equals sign: --open=true",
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

func TestAWordThatLooksLikeAValueIsAWordBehindOtherFlags(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"true"}, {"--format", "md", "off"}, {"--open", "url"}, {"--", "no"}} {
		if words, _, ok, _, errs := read(sample(), args...); !ok || len(words) != 1 {
			t.Errorf("%q: words %q, stderr %q", args, words, errs)
		}
	}
}

func TestACommandWithoutWordsSaysWhichFlagAWordNeeds(t *testing.T) {
	t.Parallel()
	for word, want := range map[string]string{
		"deploy/mitoshi.yaml":      "write the flag in front of it: --config deploy/mitoshi.yaml",
		"acme/api":                 "write the flag in front of it: --repo acme/api",
		"mitoshi.example.com":      "write the flag in front of it: --server https://mitoshi.example.com",
		"mitoshi.example.com:8443": "write the flag in front of it: --server https://mitoshi.example.com:8443",
		"localhost:7788":           "write the flag in front of it: --server http://localhost:7788",
		"127.0.0.1:7788":           "write the flag in front of it: --server http://127.0.0.1:7788",
		"https://ci.example.com/":  "write the flag in front of it: --server https://ci.example.com/",
		"now":                      `it takes only flags, and "now" is none.`,
	} {
		_, code, ok, _, errs := read(team("backup"), "--user", "x", word)
		if first, _, _ := strings.Cut(errs, "\n"); ok || code != 2 || first != "mitoshi backup: "+want {
			t.Errorf("%s: ok %v, exit %d, %q", word, ok, code, errs)
		}
	}
	if _, _, _, _, errs := read(New("migrate", "", ""), "mitoshi.yaml"); !strings.Contains(errs, `it takes only flags, and "mitoshi.yaml" is none.`) {
		t.Errorf("without such a flag: %q", errs)
	}
	answer := func(word string) string { return map[string]string{"api": "use --repo owner/api."}[word] }
	for word, want := range map[string]string{"api": "use --repo owner/api.", "mitoshi.yaml": "--config mitoshi.yaml"} {
		if _, _, _, _, errs := read(team("serve").Stray(answer), word); !strings.Contains(errs, want) {
			t.Errorf("with an answer of its own, %s: %q", word, errs)
		}
	}
}

func TestTheSecondWordOfACommandIsNoWordTooMany(t *testing.T) {
	t.Parallel()
	for args, want := range map[string]string{"check": "", "": "", "chek": "", "check now": `it takes only flags, and "now" is none.`} {
		_, _, ok, _, errs := read(team("auth check"), strings.Fields(args)...)
		if ok != (want == "") || !strings.Contains(errs, want) {
			t.Errorf("%q: ok %v, %q", args, ok, errs)
		}
	}
}

func TestMissingNamesOnlyWhatTheCallLeavesOut(t *testing.T) {
	t.Parallel()
	needs := []string{"config", "user", "repo"}
	either := []string{"config", "user|provider"}
	for _, c := range []struct {
		needs []string
		args  string
		want  string
	}{
		{needs, "", "it needs --config <file>, --user <login> and --repo <owner/name>."},
		{needs, "--config a.yaml", "it needs --user <login> and --repo <owner/name>."},
		{needs, "--config a.yaml --user x", "it needs --repo <owner/name>."},
		{needs, "--config a.yaml --user x --repo a/b", ""},
		{either, "", "it needs --config <file>, and --user <login> or --provider <id>."},
		{either, "--config a.yaml", "it needs --user <login> or --provider <id>."},
		{either, "--provider x", "it needs --config <file>."},
		{[]string{"user|in-place"}, "", "it needs --user <login> or --in-place."},
		{[]string{"user|in-place"}, "--in-place", ""},
	} {
		cmd := team("access")
		if _, _, ok, _, errs := read(cmd, strings.Fields(c.args)...); !ok {
			t.Fatal(errs)
		}
		if got := cmd.Missing(c.needs...); got != c.want {
			t.Errorf("%q: %q, want %q", c.args, got, c.want)
		}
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
		"start": "", "x": "", "": "", "dashboard": "", "tab": "", "jsno": "",
	} {
		if got := Closest(word, known); got != want {
			t.Errorf("%q: %q, want %q", word, got, want)
		}
	}
}

func TestAWrongChoiceNamesTheRightOnes(t *testing.T) {
	t.Parallel()
	known := []string{"text", "json", "md"}
	for got, want := range map[string]string{
		"JSON": `--format takes text, json or md, not "JSON"; did you mean json?`,
		"xml":  `--format takes text, json or md, not "xml"`,
		"yaml": `--format takes text, json or md, not "yaml"`,
	} {
		if err := Choice("--format", got, known); err.Error() != want {
			t.Errorf("%s: %v", got, err)
		}
	}
}
