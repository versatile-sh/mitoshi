package github

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// NoTokenHelp tells a person at a terminal the two ways to give Mitoshi a GitHub token.
const NoTokenHelp = `Sign in with the GitHub CLI:
  gh auth login
or set a token:
  export MITOSHI_TOKEN=<token>`

// SourceGH is the source of a token that came from the gh CLI.
const SourceGH = "gh"

var tokenEnvNames = []string{"MITOSHI_TOKEN", "GH_TOKEN", "GITHUB_TOKEN"}

// AccountsFile is the file that the gh CLI rewrites each time a person signs in or out, or "" when the home folder is unknown.
func AccountsFile(getenv func(string) string) string {
	dir := getenv("GH_CONFIG_DIR")
	switch home, err := os.UserHomeDir(); {
	case dir != "":
	case getenv("XDG_CONFIG_HOME") != "":
		dir = filepath.Join(getenv("XDG_CONFIG_HOME"), "gh")
	case runtime.GOOS == "windows" && getenv("AppData") != "":
		dir = filepath.Join(getenv("AppData"), "GitHub CLI")
	case err != nil:
		return ""
	default:
		dir = filepath.Join(home, ".config", "gh")
	}
	return filepath.Join(dir, "hosts.yml")
}

// Token finds a token for the GitHub of apiURL in MITOSHI_TOKEN, GH_TOKEN, GITHUB_TOKEN or `gh auth token`.
func Token(ctx context.Context, apiURL string) (string, error) {
	token, _, err := TokenSource(ctx, apiURL)
	return token, err
}

// TokenSource is Token that also names where the token came from: an environment variable name or "gh".
// The gh CLI keeps one token per GitHub, so it is asked for the one of this host and never gives that of another.
func TokenSource(ctx context.Context, apiURL string) (token, source string, err error) {
	if v, name := tokenVariable(); name != "" {
		return v, name, nil
	}
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(cctx, "gh", "auth", "token", "--hostname", hostOf(WebOf(apiURL))).Output()
	if err == nil {
		if v := strings.TrimSpace(string(out)); v != "" {
			return v, SourceGH, nil
		}
	}
	return "", "", errors.New("github: no token found in MITOSHI_TOKEN, GH_TOKEN, GITHUB_TOKEN or gh auth token; set MITOSHI_TOKEN or run gh auth login")
}

func tokenVariable() (token, name string) {
	for _, name := range tokenEnvNames {
		if v := strings.TrimSpace(os.Getenv(name)); v != "" {
			return v, name
		}
	}
	return "", ""
}
