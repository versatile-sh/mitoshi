package main

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

func offered(words ...string) string {
	_, out, _ := runWith(append([]string{completeWord}, words...)...)
	return out
}

func TestTheTabKeyFindsEveryCommandAndFlag(t *testing.T) {
	t.Setenv("RUNNER_TEMP", t.TempDir())
	all := "\n" + offered("")
	for _, name := range append(names(), "help", "version") {
		if !strings.Contains(all, "\n"+name+"\t") {
			t.Errorf("%s is not offered:%s", name, all)
		}
	}
	flags := regexp.MustCompile(`(?m)^  (--[a-z0-9-]+)`)
	for _, name := range names() {
		_, help, _ := runWith(name, "--help")
		var want, got []string
		for _, m := range flags.FindAllStringSubmatch(help, -1) {
			want = append(want, m[1])
		}
		for line := range strings.Lines(offered(name, "--")) {
			flag, _, _ := strings.Cut(line, "\t")
			got = append(got, flag)
		}
		slices.Sort(want)
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s offers %v, and its help has %v", name, got, want)
		}
	}
	for want, words := range map[string][]string{
		"analyze\twhy a run failed, as text, data or a prompt\n": {"an"},
		"doctor\twhy something does not work, and what helps\n":  {"help", "doc"},
		"text\t\njson\t\nmd\t\nprompt\t\n":                       {"analyze", "--format", ""},
		"check\t\n":                                              {"config", ""},
		"zsh\t\n":                                                {"completion", "z"},
		"list\t\n":                                               {"tests", "quarantine", ""},
		"":                                                       {"no-such-command", ""},
	} {
		if got := offered(words...); got != want {
			t.Errorf("%q offers %q, want %q", words, got, want)
		}
	}
}

func TestEachShellGetsItsScript(t *testing.T) {
	t.Parallel()
	for _, shell := range []string{"bash", "zsh", "fish"} {
		if code, out, errs := runWith("completion", shell); code != 0 || errs != "" || !strings.Contains(out, "mitoshi "+completeWord+" ") {
			t.Errorf("%s: exit %d, stderr %q\n%s", shell, code, errs, out)
		}
	}
	for _, words := range [][]string{nil, {"tcsh"}, {"bash", "zsh"}, {"../main.go"}} {
		if code, out, errs := runWith(append([]string{"completion"}, words...)...); code != 2 || out != "" || !strings.Contains(errs, "say for which shell: bash, zsh or fish.") {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", words, code, out, errs)
		}
	}
}
