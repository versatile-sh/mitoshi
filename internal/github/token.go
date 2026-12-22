package github

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"
)

// NoTokenHelp tells a person at a terminal the two ways to give Mitoshi a GitHub token.
const NoTokenHelp = `Sign in with the GitHub CLI:
  gh auth login
or set a token:
  export MITOSHI_TOKEN=<token>`

var tokenEnvNames = []string{"MITOSHI_TOKEN", "GH_TOKEN", "GITHUB_TOKEN"}

// Token finds a token in MITOSHI_TOKEN, GH_TOKEN, GITHUB_TOKEN or `gh auth token`.
func Token(ctx context.Context) (string, error) {
	token, _, err := TokenSource(ctx)
	return token, err
}

// TokenSource is Token that also names where the token came from: an environment variable name or "gh".
func TokenSource(ctx context.Context) (token, source string, err error) {
	for _, name := range tokenEnvNames {
		if v := strings.TrimSpace(os.Getenv(name)); v != "" {
			return v, name, nil
		}
	}
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(cctx, "gh", "auth", "token").Output()
	if err == nil {
		if v := strings.TrimSpace(string(out)); v != "" {
			return v, "gh", nil
		}
	}
	return "", "", errors.New("github: no token found in MITOSHI_TOKEN, GH_TOKEN, GITHUB_TOKEN or gh auth token; set MITOSHI_TOKEN or run gh auth login")
}
