package main

import (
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

func control(f *os.File, request uintptr, value *uint32) error {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), request, uintptr(unsafe.Pointer(value)))
	if errno != 0 {
		return errno
	}
	return nil
}

func TestACommandNeverWaitsForAnAnswerOfTheTerminal(t *testing.T) {
	t.Parallel()
	screen, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = screen.Close() }()
	var locked, number uint32
	if err := control(screen, syscall.TIOCSPTLCK, &locked); err != nil {
		t.Fatal(err)
	}
	if err := control(screen, syscall.TIOCGPTN, &number); err != nil {
		t.Fatal(err)
	}
	terminal, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", number), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), os.Args[0], "version")
	cmd.Env = append(os.Environ(), startedAlone+"=1", "TERM=xterm-256color", "CI=")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = terminal, terminal, terminal
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	began := time.Now()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	_ = terminal.Close()
	said, _ := io.ReadAll(screen)
	if err := cmd.Wait(); err != nil || string(said) != "mitoshi dev\r\n" {
		t.Errorf("%q after %v, %v", said, time.Since(began), err)
	}
	if strings.Contains(string(said), "\x1b") {
		t.Error("it asked the terminal something")
	}
}
