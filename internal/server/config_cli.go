package server

import (
	"cmp"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/cli"
	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/server/srvconfig"
)

var teamKeys = []string{"listen", "public_url", "org", "store", "auth", "session_key_env", "session_key_file"}

// MainConfig returns the command mitoshi config check, which names every mistake of a configuration by its line. It needs no token and opens no connection.
func MainConfig(getenv config.Env) func(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	return func(_ context.Context, args []string, stdout, stderr io.Writer) int {
		return configCommand(args, stdout, stderr, getenv)
	}
}

func configCommand(args []string, stdout, stderr io.Writer, getenv config.Env) int {
	c := cli.New("config check", "[<file>]", "Reads a configuration and names every mistake by its line. It needs no token, starts nothing and sends nothing.").
		Example("mitoshi config check", "the configuration that the commands use in this folder").
		Example("mitoshi config check deploy/mitoshi.yaml", "another file, also the one of a team server")
	words, code, ok := c.Read(args, stdout, stderr)
	switch {
	case !ok:
		return code
	case len(words) == 0 || words[0] != "check" || len(words) > 2:
		return c.Misuse(stderr, "it is mitoshi config check, and then the file if it is not the one of this folder.")
	}
	found := checkConfig(strings.Join(words[1:], ""), getenv)
	found.write(stdout, getenv)
	if len(found.mistakes) > 0 {
		return 1
	}
	return 0
}

type checkedConfig struct {
	file, refused     string
	team              bool
	mistakes, missing []string
}

func checkConfig(file string, getenv config.Env) checkedConfig {
	at := cmp.Or(file, configHere(getenv))
	switch {
	case at == "":
		return checkedConfig{}
	case ofTeam(at):
		return checkTeamConfig(at, getenv)
	}
	k := checkLocalConfig(at, getenv)
	if file == "" && len(k.mistakes) == 0 {
		if _, err := config.Open("", ".", getenv); err != nil {
			k.refused = strings.Join(mistakesIn(err), "\n")
		}
	}
	return k
}

func configHere(getenv config.Env) string {
	if at, ok := config.Find("."); ok {
		return at
	}
	own := config.UserPath(getenv)
	if st, err := os.Stat(own); own == "" || err != nil || !st.Mode().IsRegular() {
		return ""
	}
	return own
}

func checkLocalConfig(file string, getenv config.Env) checkedConfig {
	k := checkedConfig{file: file}
	cfg, err := config.Load(file, getenv)
	if err != nil {
		k.mistakes = mistakesIn(err)
		return k
	}
	for _, err := range cfg.Missing(getenv) {
		k.missing = append(k.missing, err.Error())
	}
	return k
}

func checkTeamConfig(file string, getenv config.Env) checkedConfig {
	k := checkedConfig{file: file, team: true}
	if firstRun(file) {
		k.missing = []string{"a GitHub App: mitoshi server --config " + file + " --setup creates it"}
		return k
	}
	cfg, err := srvconfig.LoadConfig(file)
	if err != nil {
		k.mistakes = mistakesIn(err)
		return k
	}
	if _, err := cfg.Resolve(getenv); err != nil {
		k.missing = mistakesIn(err)
	}
	if cfg.ActionsConfig != "" {
		actions := checkLocalConfig(cfg.ActionsConfig, getenv)
		k.mistakes, k.missing = actions.mistakes, append(k.missing, actions.missing...)
	}
	return k
}

func ofTeam(file string) bool {
	src, err := os.ReadFile(file)
	if err != nil {
		return false
	}
	var keys map[string]json.RawMessage
	if err := config.DecodeStrict(filepath.Base(file), src, &keys); err != nil {
		return false
	}
	return slices.ContainsFunc(teamKeys, func(key string) bool { return keys[key] != nil })
}

func mistakesIn(err error) []string {
	text := strings.TrimPrefix(err.Error(), "config: ")
	return strings.Split(strings.Replace(text, ": config: ", ": ", 1), "\n")
}

func (k checkedConfig) name() string {
	if k.team {
		return k.file + ", the file of a team server,"
	}
	return k.file
}

func (k checkedConfig) write(w io.Writer, getenv config.Env) {
	switch {
	case len(k.mistakes) > 0:
		say(w, strings.Join(k.mistakes, "\n"))
		return
	case k.file == "":
		say(w, "There is no configuration here, and Mitoshi needs none. It looks for "+strings.Join(config.FileNames, ", ")+" in this folder, and then for "+config.UserPath(getenv)+".")
		return
	}
	say(w, k.name(), "has no mistakes.")
	if k.refused != "" {
		say(w, "Without --config the other commands refuse it: "+k.refused+".")
	}
	if len(k.missing) > 0 {
		say(w, "It names what this machine does not have:\n  "+strings.Join(k.missing, "\n  "))
	}
}
