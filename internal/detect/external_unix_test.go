//go:build unix

package detect_test

import (
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestExternalTimeoutKillsGrandchildren(t *testing.T) {
	t.Parallel()
	pidFile := filepath.Join(t.TempDir(), "pid")
	e, err := detect.NewExternal("EXT:grand", os.Args[0], []string{"-test.run=TestExternalHelperProcess", "--", "grandchild", pidFile}, os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	r := ruleRun()
	e.WithBudget(500 * time.Millisecond).Detect(model.Input{Run: r, Now: r.ObservedAt})
	raw, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if syscall.Kill(pid, 0) != nil {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("grandchild %d survived the timeout", pid)
}

func TestTryReportsAFailureOnceAndRunsInItsFolder(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "check.sh")
	if err := os.WriteFile(path, []byte("#!/bin/sh\necho x >>calls\ncat >/dev/null\nexit 4\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	e, err := detect.NewExternal("EXT:check", path, nil, os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	r := ruleRun()
	in := model.Input{Run: r, Now: r.ObservedAt}
	for range 2 {
		if fs, err := e.In(dir).Try(t.Context(), in); err == nil || err.Error() != "exit status 4" || len(fs) != 0 {
			t.Fatalf("%v %v", fs, err)
		}
	}
	if fs := e.Detect(in); len(fs) != 1 || fs[0].Severity != model.SeverityInfo {
		t.Fatalf("findings = %+v", fs)
	}
	calls, err := os.ReadFile(filepath.Join(dir, "calls"))
	if err != nil || string(calls) != "x\n" {
		t.Fatalf("calls = %q, %v: the same input was asked twice", calls, err)
	}
}
