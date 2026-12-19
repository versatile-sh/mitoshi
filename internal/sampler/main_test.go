package sampler

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

func noEnv(string) string { return "" }

func TestParseFlagsDefaults(t *testing.T) {
	t.Parallel()
	c, err := parseFlags(nil, func(k string) string {
		if k == "RUNNER_TEMP" {
			return "/tmp/rt"
		}
		return ""
	}, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	if c.interval != 2*time.Second || c.out != filepath.Join("/tmp/rt", "mitoshi-samples.ndjson") || c.relay != "none" || c.progressFormat != "auto" {
		t.Fatalf("got %+v", c)
	}
	if c.pidFile(func(string) string { return "/tmp/rt" }) != filepath.Join("/tmp/rt", "mitoshi-sampler.pid") {
		t.Fatal("pid file")
	}
}

func TestParseFlagsClampsIntervalAndRejectsRelay(t *testing.T) {
	t.Parallel()
	c, err := parseFlags([]string{"--interval", "1ms"}, noEnv, &bytes.Buffer{})
	if err != nil || c.interval != minInterval {
		t.Fatalf("got %v %v", c.interval, err)
	}
	if _, err := parseFlags([]string{"--relay", "carrier-pigeon"}, noEnv, &bytes.Buffer{}); err == nil {
		t.Fatal("unknown relay accepted")
	}
}

func TestChildArgsRoundTrip(t *testing.T) {
	t.Parallel()
	in := []string{"--interval", "5s", "--out", "/o.ndjson", "--relay", "otlp", "--endpoint", "https://e", "--progress-file", "/p", "--progress-format", "vtc", "--progress-plan", "/plan", "--progress-total", "9", "--progress-shard", "2", "--background"}
	c, err := parseFlags(in, noEnv, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	back, err := parseFlags(c.childArgs(), noEnv, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	c.background = false
	if !reflect.DeepEqual(c, back) {
		t.Fatalf("round trip differs:\n%+v\n%+v", c, back)
	}
}

func TestMainNeverFailsTheJob(t *testing.T) {
	t.Parallel()
	var errBuf bytes.Buffer
	if code := Main(context.Background(), []string{"--relay", "bogus"}, &bytes.Buffer{}, &errBuf); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(errBuf.String(), "::warning::") {
		t.Fatalf("stderr = %q", errBuf.String())
	}
	if code := Main(context.Background(), []string{"--nope"}, &bytes.Buffer{}, &bytes.Buffer{}); code != 0 {
		t.Fatalf("bad flag exit %d", code)
	}
	if code := Main(context.Background(), []string{"-h"}, &bytes.Buffer{}, &bytes.Buffer{}); code != 0 {
		t.Fatalf("help exit %d", code)
	}
}

func TestHeadSHAUsesPullRequestHead(t *testing.T) {
	t.Parallel()
	env := map[string]string{"GITHUB_EVENT_NAME": "pull_request", "GITHUB_EVENT_PATH": "/ev.json", "GITHUB_SHA": "merge-sha"}
	get := func(k string) string { return env[k] }
	read := func(string) ([]byte, error) { return []byte(`{"pull_request":{"head":{"sha":"head-sha"}}}`), nil }
	if got := headSHA(get, read); got != "head-sha" {
		t.Fatalf("got %q", got)
	}
	env["GITHUB_EVENT_NAME"] = "push"
	if got := headSHA(get, read); got != "merge-sha" {
		t.Fatalf("push: got %q", got)
	}
	env["GITHUB_EVENT_NAME"] = "pull_request_target"
	if got := headSHA(get, func(string) ([]byte, error) { return []byte("{"), nil }); got != "merge-sha" {
		t.Fatalf("bad event file: got %q", got)
	}
}

func TestWaitRemoved(t *testing.T) {
	t.Parallel()
	p := filepath.Join(t.TempDir(), "pid")
	if err := os.WriteFile(p, []byte("1"), 0o600); err != nil {
		t.Fatal(err)
	}
	n := 0
	ok := waitRemoved(p, time.Second, 100*time.Millisecond, func(time.Duration) {
		n++
		if n == 3 {
			os.Remove(p)
		}
	})
	if !ok || n != 3 {
		t.Fatalf("ok %v n %d", ok, n)
	}
	if err := os.WriteFile(p, []byte("1"), 0o600); err != nil {
		t.Fatal(err)
	}
	if waitRemoved(p, 300*time.Millisecond, 100*time.Millisecond, func(time.Duration) {}) {
		t.Fatal("timeout must report false")
	}
}

func TestReadPID(t *testing.T) {
	t.Parallel()
	p := filepath.Join(t.TempDir(), "pid")
	if readPID(p) != 0 {
		t.Fatal("missing file")
	}
	os.WriteFile(p, []byte(" 4242\n"), 0o600)
	if readPID(p) != 4242 {
		t.Fatal("pid")
	}
	os.WriteFile(p, []byte("abc"), 0o600)
	if readPID(p) != 0 {
		t.Fatal("garbage")
	}
}

func TestStopWithoutPIDStillWritesSummary(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	out := filepath.Join(dir, "s.ndjson")
	var b bytes.Buffer
	for _, s := range ramp(2) {
		l, _ := jsonLine(s)
		b.Write(l)
	}
	os.WriteFile(out, b.Bytes(), 0o600)
	sum := filepath.Join(dir, "sum.md")
	env := map[string]string{"RUNNER_TEMP": dir, "GITHUB_STEP_SUMMARY": sum, "GITHUB_JOB": "j"}
	cfg := config{out: out, summary: true}
	if err := stopSampler(context.Background(), cfg, func(k string) string { return env[k] }, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(sum)
	if !strings.Contains(string(got), "Runner footprint: j") {
		t.Fatalf("summary = %q", got)
	}
}

func TestCmdlineIsSampler(t *testing.T) {
	t.Parallel()
	if !cmdlineIsSampler([]byte("/usr/bin/mitoshi\x00sample\x00--out\x00x\x00")) {
		t.Fatal("sampler command line not recognised")
	}
	if cmdlineIsSampler([]byte("/usr/sbin/sshd\x00-D\x00")) {
		t.Fatal("an unrelated process matched")
	}
}

func TestStopIgnoresStalePIDFile(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" {
		t.Skip("needs /proc")
	}
	dir := t.TempDir()
	env := map[string]string{"RUNNER_TEMP": dir}
	cfg := config{out: filepath.Join(dir, "none.ndjson")}
	os.WriteFile(cfg.pidFile(func(k string) string { return env[k] }), []byte("1"), 0o600)
	var warn bytes.Buffer
	if err := stopSampler(context.Background(), cfg, func(k string) string { return env[k] }, &warn); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(cfg.pidFile(func(k string) string { return env[k] })); !os.IsNotExist(err) {
		t.Fatalf("stale pid file kept: %v", err)
	}
}
