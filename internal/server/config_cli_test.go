package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func bareMachine(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"PATH", "MITOSHI_TOKEN", "GH_TOKEN", "GITHUB_TOKEN", "MITOSHI_DATABASE_URL", "TEAM_CHAT_URL", "MITOSHI_WEBHOOK_SECRET", "MITOSHI_SESSION_KEY"} {
		t.Setenv(name, "")
	}
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(dir, "state"))
	work := filepath.Join(dir, "work")
	if err := os.Mkdir(work, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(work)
	return work
}

func putFile(t *testing.T, name, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestConfigCheckNamesEveryMistake(t *testing.T) {
	const runsAProgram = "detectors:\n  - { exec: ./gone, id: \"EXT:gone\" }\n"
	for name, c := range map[string]struct {
		files map[string]string
		args  []string
		code  int
		want  []string
	}{
		"none":  {code: 0, want: []string{"There is no configuration here, and Mitoshi needs none. It looks for mitoshi.yaml, "}},
		"right": {files: map[string]string{"mitoshi.yaml": "repos: [acme/shop]\n"}, code: 0, want: []string{"mitoshi.yaml has no mistakes.\n"}},
		"three mistakes": {
			files: map[string]string{"mitoshi.yaml": "repos: [acme]\ndetector:\n  x: 1\nsinks:\n  - { type: slak, url_env: TEAM_CHAT_URL }\n"},
			code:  1, want: []string{"mitoshi.yaml:1: ", "mitoshi.yaml:2: ", "mitoshi.yaml:5: "},
		},
		"a secret in the place of its name": {
			files: map[string]string{"mitoshi.yaml": "sinks:\n  - { type: slack, url_env: \"https://hooks.example/secret-part\" }\n"},
			code:  1, want: []string{"mitoshi.yaml:2: sink: url_env must name an environment variable"},
		},
		"a secret that is not here": {
			files: map[string]string{"mitoshi.yaml": "sinks:\n  - { type: slack, url_env: TEAM_CHAT_URL, name: chat }\n"},
			code:  0, want: []string{"mitoshi.yaml has no mistakes.\nIt names what this machine does not have:\n  mitoshi.yaml:2: sink chat: environment variable TEAM_CHAT_URL is empty\n"},
		},
		"a program in a file that is found": {
			files: map[string]string{"mitoshi.yaml": runsAProgram},
			code:  0, want: []string{
				"mitoshi.yaml has no mistakes.\nWithout --config the other commands refuse it: mitoshi.yaml declares external detectors; pass it with --config to allow running programs from it.\n",
				"  mitoshi.yaml:2: detector EXT:gone: there is no program ./gone\n",
			},
		},
		"a program in a file that is named": {
			files: map[string]string{"mitoshi.yaml": runsAProgram}, args: []string{"mitoshi.yaml"},
			code: 0, want: []string{"mitoshi.yaml has no mistakes.\nIt names what this machine does not have:\n  mitoshi.yaml:2: detector EXT:gone: there is no program ./gone\n"},
		},
		"the file of the person": {files: map[string]string{"../config/mitoshi/mitoshi.yaml": "repos: [acme]\n"}, code: 1, want: []string{"/config/mitoshi/mitoshi.yaml:1: "}},
		"no such file":           {args: []string{"other.yaml"}, code: 1, want: []string{"there is no file other.yaml in "}},
	} {
		t.Run(name, func(t *testing.T) {
			bareMachine(t)
			for file, text := range c.files {
				putFile(t, file, text)
			}
			var out, errs strings.Builder
			code := configCommand(append([]string{"check"}, c.args...), &out, &errs, os.Getenv)
			if code != c.code || errs.Len() > 0 {
				t.Errorf("exit %d, stderr %q", code, errs.String())
			}
			for _, want := range c.want {
				if !strings.Contains(out.String(), want) {
					t.Errorf("no %q in\n%s", want, out.String())
				}
			}
			if strings.Contains(out.String(), "secret-part") {
				t.Errorf("a secret is printed:\n%s", out.String())
			}
			if lines := strings.Count(out.String(), "\n"); c.code == 1 && lines != len(c.want) {
				t.Errorf("%d lines for %d mistakes:\n%s", lines, len(c.want), out.String())
			}
		})
	}
}

func TestConfigCheckReadsTheFileOfATeamServer(t *testing.T) {
	example, err := os.ReadFile("../../deploy/config/server.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	const appless = "public_url: https://actions.example.org\norg: example-org\n"
	for name, c := range map[string]struct {
		server, actions string
		code            int
		want            string
	}{
		"right, its secrets elsewhere": {server: string(example), code: 0, want: "server.yaml, the file of a team server, has no mistakes.\nIt names what this machine does not have:\n  "},
		"without a GitHub App":         {server: appless, code: 0, want: "a GitHub App: mitoshi server --config server.yaml --setup creates it\n"},
		"a wrong key":                  {server: string(example) + "sesion: 1\n", code: 1, want: `server.yaml:18: unknown key "sesion"; did you mean session?` + "\n"},
		"a wrong value":                {server: string(example) + "repos: [acme]\n", code: 1, want: `server.yaml: invalid repos entry "acme"` + "\n"},
		"a mistake in the other file":  {server: string(example) + "actions_config: mitoshi.yaml\n", actions: "detector: 1\n", code: 1, want: "mitoshi.yaml:1: "},
	} {
		t.Run(name, func(t *testing.T) {
			bareMachine(t)
			putFile(t, "server.yaml", c.server)
			if c.actions != "" {
				putFile(t, "mitoshi.yaml", c.actions)
			}
			var out, errs strings.Builder
			if code := configCommand([]string{"check", "server.yaml"}, &out, &errs, os.Getenv); code != c.code || errs.Len() > 0 || !strings.Contains(out.String(), c.want) {
				t.Errorf("exit %d, stderr %q\n%s", code, errs.String(), out.String())
			}
		})
	}
}

func TestConfigWithoutCheckSaysWhatToType(t *testing.T) {
	bareMachine(t)
	for _, args := range [][]string{nil, {"list"}, {"check", "a", "b"}} {
		var out, errs strings.Builder
		if code := MainConfig(os.Getenv)(t.Context(), args, &out, &errs); code != 2 || out.Len() > 0 || !strings.Contains(errs.String(), "it is mitoshi config check, and then the file") {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", args, code, out.String(), errs.String())
		}
	}
}
