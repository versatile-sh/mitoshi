package sampler

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/vtcrun"
)

func startBackground(cfg config, getenv func(string) string) error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("cannot locate the sampler binary: %w", err)
	}
	logf, err := os.OpenFile(cfg.logFile(getenv), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer logf.Close()
	_ = os.Remove(cfg.stopFile(getenv))
	writeStart(cfg.startFile(getenv), time.Now())
	cmd := exec.Command(exe, append([]string{"sample"}, cfg.childArgs()...)...)
	cmd.Stdout, cmd.Stderr = logf, logf
	cmd.SysProcAttr = detachAttr()
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("cannot start the background sampler: %w", err)
	}
	pid := cmd.Process.Pid
	if err := os.WriteFile(cfg.pidFile(getenv), []byte(strconv.Itoa(pid)), 0o600); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func readPID(path string) int {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || pid <= 0 {
		return 0
	}
	return pid
}

func waitRemoved(path string, timeout, poll time.Duration, sleep func(time.Duration)) bool {
	for waited := time.Duration(0); waited < timeout; waited += poll {
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
			return true
		}
		sleep(poll)
	}
	return false
}

func stopSampler(_ context.Context, cfg config, getenv func(string) string, stderr io.Writer) error {
	pidPath := cfg.pidFile(getenv)
	pid := readPID(pidPath)
	if pid > 0 && !isSamplerProcess(pid) {
		warnf(stderr, "ignoring a stale sampler pid file")
		_ = os.Remove(pidPath)
		pid = 0
	}
	if pid > 0 {
		if err := os.WriteFile(cfg.stopFile(getenv), nil, 0o600); err != nil {
			warnf(stderr, "cannot request stop: %v", err)
		}
		signalProcess(pid)
		if !waitRemoved(pidPath, stopWait, 100*time.Millisecond, time.Sleep) {
			warnf(stderr, "the sampler did not flush within %s", stopWait)
		}
	}
	if cfg.vtcRecords {
		if start, ok := readStart(cfg.startFile(getenv)); ok {
			collectVTCRecords(getenv("GITHUB_WORKSPACE"), filepath.Join(tempDir(getenv), vtcrun.Dir), start)
		}
	}
	_ = os.Remove(cfg.startFile(getenv))
	if !cfg.summary {
		return nil
	}
	return writeStepSummary(cfg.out, getenv("GITHUB_STEP_SUMMARY"), getenv("GITHUB_JOB"))
}

func writeStepSummary(samplesPath, summaryPath, job string) error {
	if summaryPath == "" {
		return nil
	}
	f, err := os.Open(samplesPath)
	if err != nil {
		return err
	}
	defer f.Close()
	samples, _ := ReadNDJSON(f)
	out, err := os.OpenFile(summaryPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.WriteString(out, Summarize(samples).Markdown(job)+"\n")
	return err
}
