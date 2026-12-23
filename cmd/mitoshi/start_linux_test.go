package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

const startedAlone = "MITOSHI_TEST_STARTED_ALONE"

func TestMain(m *testing.M) {
	if os.Getenv(startedAlone) != "" {
		main()
	}
	os.Exit(m.Run())
}

func control[T any](f *os.File, request uintptr, value *T) error {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), request, uintptr(unsafe.Pointer(value)))
	if errno != 0 {
		return errno
	}
	return nil
}

func newTerminal(t *testing.T) (screen, terminal *os.File) {
	t.Helper()
	screen, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = screen.Close() })
	var locked, number uint32
	if err := control(screen, syscall.TIOCSPTLCK, &locked); err != nil {
		t.Fatal(err)
	}
	if err := control(screen, syscall.TIOCGPTN, &number); err != nil {
		t.Fatal(err)
	}
	if err := control(screen, syscall.TIOCSWINSZ, &[4]uint16{40, 200}); err != nil {
		t.Fatal(err)
	}
	if terminal, err = os.OpenFile(fmt.Sprintf("/dev/pts/%d", number), os.O_RDWR|syscall.O_NOCTTY, 0); err != nil {
		t.Fatal(err)
	}
	return screen, terminal
}

func inTerminal(t *testing.T, env []string, args ...string) (screen *os.File, cmd *exec.Cmd) {
	t.Helper()
	screen, terminal := newTerminal(t)
	cmd = exec.CommandContext(t.Context(), os.Args[0], args...)
	cmd.Env = append(append(os.Environ(), startedAlone+"=1", "TERM=xterm-256color", "CI="), env...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = terminal, terminal, terminal
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	_ = terminal.Close()
	return screen, cmd
}

func TestTheSamplerTellsAPersonWhatItDoes(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	env := []string{"RUNNER_TEMP=" + dir, "MITOSHI_TOKEN=test-token", "GITHUB_API_URL=http://127.0.0.1:1"}
	screen, cmd := inTerminal(t, env, "sample", "--stop")
	said, _ := io.ReadAll(screen)
	if err := cmd.Wait(); err != nil || string(said) != "Nothing records in the background here. mitoshi sample --background starts it.\r\n" {
		t.Errorf("%q, %v", said, err)
	}
	screen, cmd = inTerminal(t, env, "sample")
	first, err := bufio.NewReader(screen).ReadString('\n')
	if want := "This records the machine every 2s into " + dir + "/mitoshi-samples.ndjson, until Ctrl+C.\r\n"; first != want {
		t.Errorf("%q, %v, want %q", first, err, want)
	}
	_ = cmd.Process.Signal(syscall.SIGINT)
	_, _ = io.Copy(io.Discard, screen)
	if err := cmd.Wait(); err != nil {
		t.Errorf("after Ctrl+C: %v", err)
	}
}

func TestACommandNeverWaitsForAnAnswerOfTheTerminal(t *testing.T) {
	t.Parallel()
	began := time.Now()
	screen, cmd := inTerminal(t, nil, "version")
	said, _ := io.ReadAll(screen)
	if err := cmd.Wait(); err != nil || string(said) != "mitoshi dev\r\n" {
		t.Errorf("%q after %v, %v", said, time.Since(began), err)
	}
	if strings.Contains(string(said), "\x1b") {
		t.Error("it asked the terminal something")
	}
}

func TestTheTerminalPageEndsWhenItIsStopped(t *testing.T) {
	t.Parallel()
	hub := newBrokenGitHub(t, "", neverAnswers)
	for range 8 {
		t.Run("", func(t *testing.T) {
			t.Parallel()
			cmd, said := newSignedInMachine(t, 0).start(t, nil, []string{"GITHUB_API_URL=" + hub.url}, "tui", exactRun)
			stopWhen(t, cmd, said, "\x1b[?1049h")
			if !strings.Contains(said.String(), "\x1b[?1049l") {
				t.Error("it left the terminal as it was")
			}
		})
	}
}
