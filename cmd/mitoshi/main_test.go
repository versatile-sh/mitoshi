package main

import (
	"context"
	"os"
	"regexp"
	"strings"
	"testing"
)

func runWith(args ...string) (code int, out, errs string) {
	var stdout, stderr strings.Builder
	code = run(context.Background(), args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func names() []string {
	var out []string
	for _, g := range groups() {
		for _, c := range g.commands {
			out = append(out, c.name)
		}
	}
	return out
}

func TestWithoutArgumentsItSaysWhereToStart(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{nil, {"help"}, {"--help"}, {"-h"}} {
		code, out, errs := runWith(args...)
		if code != 0 || errs != "" || !strings.Contains(out, "Start here:\n  mitoshi serve --open\n") {
			t.Errorf("%q: exit %d, stderr %q\n%s", args, code, errs, out)
		}
		for line := range strings.Lines(out) {
			if len(line) > 90 {
				t.Errorf("a long line: %q", line)
			}
		}
	}
}

func TestEveryCommandHasItsHelpAndRefusesAWrongFlag(t *testing.T) {
	t.Setenv("RUNNER_TEMP", t.TempDir())
	for _, name := range names() {
		title := map[string]string{"access": "access explain", "app": "app create", "auth": "auth check", "tests": "tests quarantine list"}[name]
		if title == "" {
			title = name
		}
		for _, args := range [][]string{{name, "--help"}, {"help", name}} {
			code, out, errs := runWith(args...)
			if code != 0 || errs != "" || !strings.HasPrefix(out, "usage: mitoshi "+title+" ") {
				t.Errorf("%q: exit %d, stderr %q\n%s", args, code, errs, out)
			}
		}
		code, out, errs := runWith(name, "--no-such-flag")
		want := 2
		if name == "sample" {
			want = 0
		}
		if code != want || out != "" || !strings.Contains(errs, "there is no flag --no-such-flag.") || strings.Count(errs, "\n") > 2 {
			t.Errorf("%s with a wrong flag: exit %d, stdout %q, stderr %q", name, code, out, errs)
		}
	}
}

func TestAWrongCommandSaysWhatToTypeInstead(t *testing.T) {
	t.Parallel()
	const run = "https://github.com/acme/api/actions/runs/5"
	for word, want := range map[string]string{
		"srve":   `mitoshi: there is no command "srve". Did you mean serve?`,
		"start":  `mitoshi: there is no command "start".`,
		"--open": "mitoshi: a command comes before its flags, for example mitoshi serve --open",
		run:      "mitoshi: to open one run, use mitoshi watch " + run,
	} {
		if code, out, errs := runWith(word); code != 2 || out != "" || errs != want+"\nRun mitoshi to see the commands.\n" {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", word, code, out, errs)
		}
	}
}

func TestTheGuideHasTheSameCommandsAndFlags(t *testing.T) {
	t.Setenv("RUNNER_TEMP", t.TempDir())
	raw, err := os.ReadFile("../../docs/guide/10-cli-tui-mcp.md")
	if err != nil {
		t.Fatal(err)
	}
	guide := string(raw)
	if _, list, _ := runWith(); !strings.Contains(guide, "```text\n"+list+"```\n") {
		t.Errorf("the guide does not hold this list:\n%s", list)
	}
	flags := regexp.MustCompile(`(?m)^  (--[a-z0-9-]+)`)
	for _, name := range names() {
		_, section, found := strings.Cut(guide, "\n## "+name+"\n")
		if !found {
			t.Errorf("the guide has no section %s", name)
			continue
		}
		section, _, _ = strings.Cut(section, "\n## ")
		if name == "watch" {
			_, section, _ = strings.Cut(guide, "\n## serve\n")
		}
		_, out, _ := runWith(name, "--help")
		for _, m := range flags.FindAllStringSubmatch(out, -1) {
			if !strings.Contains(section, "`"+m[1]+"`") && !strings.Contains(section, "`"+m[1]+" ") {
				t.Errorf("the guide does not explain %s of %s", m[1], name)
			}
		}
	}
}
