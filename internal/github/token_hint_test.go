package github

import (
	"context"
	"strings"
	"testing"
)

func TestTokenErrorCarriesLoginHint(t *testing.T) {
	for _, n := range tokenEnvNames {
		t.Setenv(n, "")
	}
	t.Setenv("PATH", t.TempDir())
	_, err := Token(context.Background())
	if err == nil || !strings.Contains(err.Error(), "gh auth login") {
		t.Fatalf("want a gh auth login hint, got %v", err)
	}
}
