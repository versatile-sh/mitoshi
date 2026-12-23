package main

import (
	"context"
	"os"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"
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
		if code != 0 || errs != "" || !strings.Contains(out, "Start here:\n  mitoshi serve --open ") {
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
		title := map[string]string{"app": "app create", "auth": "auth check", "config": "config check"}[name]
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
		if _, help, _ := runWith(name, "--help"); !strings.HasPrefix(help, "usage: mitoshi "+title+" [flags]\n") {
			continue
		}
		if code, out, errs := runWith(append(strings.Fields(title), "superfluous")...); code != want || out != "" || errs == "" {
			t.Errorf("%s with a word too many: exit %d, stdout %q, stderr %q", name, code, out, errs)
		}
	}
}

func TestAWrongCallSaysWhatToTypeInstead(t *testing.T) {
	for _, name := range []string{"MITOSHI_SERVER", "MITOSHI_STORE", "GITHUB_REPOSITORY"} {
		t.Setenv(name, "")
	}
	here := t.TempDir()
	t.Chdir(here)
	if err := os.MkdirAll(".github/workflows", 0o700); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"mitoshi.yaml": "repos: [acme/api]\n", ".github/workflows/ci.yml": "jobs:\n  unit:\n    steps:\n      - run: make test\n",
	} {
		if err := os.WriteFile(name, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	near := "there is no file mitoshi.yml in " + here + "; did you mean mitoshi.yaml?"
	for call, want := range map[string]string{
		"serve --discover false":                  "mitoshi serve: the value of --discover goes behind an equals sign: --discover=false",
		"serve --max-repos many":                  `mitoshi serve: --max-repos takes a whole number, not "many".`,
		"serve --fast soon":                       `mitoshi serve: --fast takes a time such as 15s, 10m or 2h, not "soon".`,
		"serve --repo":                            "mitoshi serve: a value is missing: --repo <owner/name>",
		"serve --addr here":                       `mitoshi serve: --addr takes a port, or an address with one such as 127.0.0.1:7788, not "here".`,
		"watch a/b --addr here":                   `mitoshi watch: --addr takes a port, or an address with one such as 127.0.0.1:7788, not "here".`,
		"doctor --addr here":                      `mitoshi doctor: --addr takes a port, or an address with one such as 127.0.0.1:7788, not "here".`,
		"extension new lnk board":                 `mitoshi extension: new takes detector, test-reader, sink, panel, prices or link, not "lnk"; did you mean link?`,
		"extension new link Board":                `mitoshi extension: the name "Board" must be a lower-case letter and then at most 31 letters, digits or dashes.`,
		"serve --config mitoshi.yml":              "mitoshi: config: " + near,
		"serve mitoshi.yaml":                      "mitoshi serve: write the flag in front of it: --config mitoshi.yaml",
		"analyze --format xml":                    `mitoshi analyze: --format takes text, json, md or prompt, not "xml".`,
		"analyze a/b --quarantine q":              "mitoshi analyze: --quarantine: there is no file q in " + here + ". mitoshi tests quarantine list --format json writes such a file",
		"tests a/b --since monday":                `mitoshi tests: --since takes a span such as 24h or 30d, or a time such as 2026-12-01T00:00:00Z, not "monday".`,
		"tests a/b --format xml":                  `mitoshi tests: --format takes table or json, not "xml".`,
		"tests a/b --format jsn":                  `mitoshi tests: --format takes table or json, not "jsn"; did you mean json?`,
		"analyze a/b --fail-on hihg":              `mitoshi analyze: --fail-on takes critical, high, medium, low or info, not "hihg"; did you mean high?`,
		"mcp 127.0.0.1:7971":                      "mitoshi mcp: write the flag in front of it: --server http://127.0.0.1:7971",
		"mcp --server 10.0.0.1:80":                "mitoshi mcp: --server takes the address of a server on this machine, such as http://127.0.0.1:7788",
		"token --server localhost:1":              "mitoshi token: --server takes the whole address: --server http://localhost:1",
		"run":                                     "mitoshi: nothing to run: write a command behind --, as in mitoshi run -- go test ./..., or give --step, --workflow or --from-act",
		"run --job unit":                          "mitoshi: --job is a job of a workflow, so it needs the file: --workflow .github/workflows/ci.yml",
		"run --job gone":                          "mitoshi: --job is a job of a workflow, so it needs the file: --workflow .github/workflows/<file>.yml",
		"run --workflow ci.yml":                   "mitoshi: there is no file ci.yml in " + here + "; did you mean .github/workflows/ci.yml?",
		"config check mitoshi.yml":                "",
		"login":                                   "mitoshi login: it needs --server <URL>.",
		"login ci.example.com":                    "mitoshi login: write the flag in front of it: --server https://ci.example.com",
		"login --server ci.example.com":           "mitoshi login: --server takes the whole address: --server https://ci.example.com",
		"login --server http://ci.example.com":    "mitoshi login: --server must use https, so write https://ci.example.com; http is for a server on this machine",
		"login --server https://ci.example.com/x": "mitoshi login: --server takes the address of a server and nothing behind it, such as https://mitoshi.example.com",
		"logout":                                "mitoshi logout: it needs --server <URL>.",
		"server":                                "mitoshi server: it needs --config <file>.",
		"server mitoshi.yaml":                   "mitoshi server: write the flag in front of it: --config mitoshi.yaml",
		"server --config mitoshi.yml":           "mitoshi: config: " + near,
		"auth check":                            "mitoshi auth check: it needs --config <file>.",
		"access explain --config mitoshi.yaml":  "mitoshi access: it needs --user <login> and --repo <owner/name>.",
		"migrate":                               "mitoshi migrate: it needs --config <file> or --store <DSN>.",
		"migrate --config mitoshi.yml":          "mitoshi: config: " + near,
		"migrate --store file:x":                "mitoshi migrate: --store takes a postgres:// address, and so does $MITOSHI_STORE.",
		"backup --config mitoshi.yaml":          "mitoshi backup: it needs --out <folder>.",
		"backup --config mitoshi.yml --out x":   "mitoshi: config: " + near,
		"restore --from x":                      "mitoshi restore: it needs --config <file> or --store <DSN>.",
		"restore --config mitoshi.yml --from x": "mitoshi: config: " + near,
		"support-bundle --config mitoshi.yaml":  "mitoshi support-bundle: it needs --out <file>.",
	} {
		code, out, errs := runWith(strings.Fields(call)...)
		said, _, _ := strings.Cut(errs, "\n")
		if call == "config check mitoshi.yml" {
			if code != 1 || out != near+"\n" {
				t.Errorf("%s: exit %d, stdout %q", call, code, out)
			}
			continue
		}
		if code != 2 || out != "" || said != want {
			t.Errorf("mitoshi %s\n got exit %d, %q%s\nwant %q", call, code, said, out, want)
		}
	}
}

func TestTheHelpOfEveryCommandHasExamplesThatExist(t *testing.T) {
	t.Setenv("RUNNER_TEMP", t.TempDir())
	flag := regexp.MustCompile(`(?m)^  (--[a-z0-9-]+)`)
	used := regexp.MustCompile(`--[a-z0-9-]+`)
	for _, name := range names() {
		_, out, _ := runWith(name, "--help")
		_, examples, found := strings.Cut(out, "\nExamples:\n")
		if !found {
			t.Errorf("%s has no example:\n%s", name, out)
			continue
		}
		examples, flags, _ := strings.Cut(examples, "\n\n")
		known := map[string]bool{}
		for _, m := range flag.FindAllStringSubmatch(flags, -1) {
			known[m[1]] = true
		}
		own := regexp.MustCompile(`mitoshi ` + name + `\b[^|)]*`)
		if !own.MatchString(examples) {
			t.Errorf("no example starts %s:\n%s", name, examples)
		}
		for _, command := range own.FindAllString(examples, -1) {
			command, _, _ = strings.Cut(command, "\n")
			for _, f := range used.FindAllString(command, -1) {
				if !known[f] {
					t.Errorf("an example of %s uses %s, which it does not have: %s", name, f, command)
				}
			}
		}
		for line := range strings.Lines(out) {
			if n := utf8.RuneCountInString(line) - 1; n > 80 && len(strings.Fields(line)) > 1 {
				t.Errorf("%s: a line of %d characters: %q", name, n, line)
			}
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
		run: "mitoshi: a command comes first.\n  mitoshi analyze " + run + "\n      says why the run failed, or how it went\n" +
			"  mitoshi watch " + run + "\n      opens it in your browser",
		"acme/api#12": "mitoshi: a command comes first.\n  mitoshi analyze acme/api#12\n      says why the run failed, or how it went\n" +
			"  mitoshi watch acme/api#12\n      opens it in your browser",
		"acme/api": "mitoshi: a command comes first.\n  mitoshi analyze acme/api\n      says how its newest run went\n" +
			"  mitoshi serve --open --discover=false --repo acme/api\n      opens its dashboard in your browser",
		"12": `mitoshi: there is no command "12".`,
	} {
		if code, out, errs := runWith(word); code != 2 || out != "" || errs != want+"\nRun mitoshi to see the commands.\n" {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", word, code, out, errs)
		}
	}
}

func TestTheVersionHasThreeSpellings(t *testing.T) {
	t.Parallel()
	for _, word := range []string{"version", "--version", "-v"} {
		if code, out, errs := runWith(word); code != 0 || out != "mitoshi dev\n" || errs != "" {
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
