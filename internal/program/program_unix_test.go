//go:build unix

package program_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/program"
)

func sh(t *testing.T, body string) program.Spec {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "run.sh")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return program.Spec{Path: path, Dir: dir, Env: program.Env(os.Getenv), Timeout: 5 * time.Second, MaxOutput: 1 << 10}
}

func TestRunGivesTheInputAndTheFolderAndNoSecret(t *testing.T) {
	t.Setenv("MITOSHI_TOKEN", "ghp_secret")
	s := sh(t, `cat; echo "$1|$MITOSHI_TOKEN|$MITOSHI_EXTERNAL"; ls`)
	s.Args = []string{"$(id)"}
	out, err := program.Run(context.Background(), s, strings.NewReader("in\n"))
	if err != nil || string(out) != "in\n$(id)||1\nrun.sh\n" {
		t.Fatalf("%q %v", out, err)
	}
}

func TestRunSaysWhyThereIsNoAnswer(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		body, why, stderr string
	}{
		"a failure":       {"echo bad input >&2; exit 3", "exit status 3", "bad input\n"},
		"too slow":        {"exec sleep 30", "no answer within 0 s", ""},
		"too much output": {"while :; do echo xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx; done", "output above 1024 bytes", ""},
	} {
		s := sh(t, c.body)
		if name == "too slow" {
			s.Timeout = 300 * time.Millisecond
		}
		_, err := program.Run(context.Background(), s, nil)
		var f *program.Failure
		if !errors.As(err, &f) || f.Why != c.why || f.Stderr != c.stderr {
			t.Errorf("%s: %v %+v", name, err, f)
		}
	}
	_, err := program.Run(context.Background(), program.Spec{Path: "/nonexistent/program"}, nil)
	if err == nil || err.Error() != "could not start" {
		t.Errorf("a missing program: %v", err)
	}
}

func TestRunLeavesNoChildBehind(t *testing.T) {
	t.Parallel()
	s := sh(t, "sleep 30 >/dev/null 2>&1 </dev/null & echo $!")
	out, err := program.Run(context.Background(), s, nil)
	if err != nil {
		t.Fatal(err)
	}
	pid := 0
	for _, c := range strings.TrimSpace(string(out)) {
		pid = pid*10 + int(c-'0')
	}
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
			return
		}
	}
	t.Fatalf("process %d lives on", pid)
}

func TestRunStopsWithItsCaller(t *testing.T) {
	t.Parallel()
	s := sh(t, "exec sleep 30")
	var wg sync.WaitGroup
	started := time.Now()
	for range 6 {
		wg.Go(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
			defer cancel()
			if _, err := program.Run(ctx, s, nil); !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("err = %v", err)
			}
		})
	}
	wg.Wait()
	if took := time.Since(started); took > 4*time.Second {
		t.Errorf("took %v", took)
	}
}
