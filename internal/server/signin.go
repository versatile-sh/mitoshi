package server

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
)

const (
	signInEvery = 2 * time.Second
	signInTries = 5
)

var errSignedIn = errors.New("the gh CLI has another token")

func hasGH() bool {
	_, err := exec.LookPath("gh")
	return err == nil
}

type signInWatch struct {
	apiURL  string
	held    string
	missing func() bool
	file    string
	seen    string
	tries   int
}

func (s *signInWatch) look(ctx context.Context) bool {
	if !s.missing() {
		s.seen = ""
		return false
	}
	stamp := "none"
	if info, err := os.Stat(s.file); err == nil {
		stamp = info.ModTime().String()
	}
	if stamp != s.seen {
		s.seen, s.tries = stamp, signInTries
	}
	if s.tries == 0 {
		return false
	}
	s.tries--
	token, source, err := github.TokenSource(ctx, s.apiURL)
	return err == nil && source == github.SourceGH && token != s.held
}

func (s *signInWatch) wait(ctx context.Context, found func()) {
	tick := time.NewTicker(signInEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if s.look(ctx) {
				found()
				return
			}
		}
	}
}
