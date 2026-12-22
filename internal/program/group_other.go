//go:build !unix

package program

import "os/exec"

func setProcessGroup(*exec.Cmd) {}

func killChildren(*exec.Cmd) {}

func killProcess(cmd *exec.Cmd) {
	if p := cmd.Process; p != nil {
		_ = p.Kill()
	}
}
