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
