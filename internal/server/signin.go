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

// signInWatch notices that a person signed in with the gh CLI while the token of the local server is missing or refused. It asks gh only
// after its file of accounts changed, a few times, because gh keeps the token and the account in two places.
type signInWatch struct {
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
	token, source, err := github.TokenSource(ctx)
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
