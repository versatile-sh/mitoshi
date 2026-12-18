//go:build unix

package local

import (
	"io"
	"os"
	"os/exec"
	"syscall"

	xterm "github.com/charmbracelet/x/term"
)

func isolateGroup(cmd *exec.Cmd, stdin io.Reader) {
	if f, ok := stdin.(*os.File); ok && xterm.IsTerminal(f.Fd()) {
		return
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}
