package github

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Token finds a token in VERSATILE_ACTIONS_TOKEN, GH_TOKEN, GITHUB_TOKEN or `gh auth token`.
func Token(ctx context.Context) (string, error) {
	for _, name := range []string{"VERSATILE_ACTIONS_TOKEN", "GH_TOKEN", "GITHUB_TOKEN"} {
		if v := strings.TrimSpace(os.Getenv(name)); v != "" {
			return v, nil
		}
	}
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(cctx, "gh", "auth", "token").Output()
	if err == nil {
		if v := strings.TrimSpace(string(out)); v != "" {
			return v, nil
		}
	}
	return "", errors.New("github: no token found in VERSATILE_ACTIONS_TOKEN, GH_TOKEN, GITHUB_TOKEN or gh auth token")
}
