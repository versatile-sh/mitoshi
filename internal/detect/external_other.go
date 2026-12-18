//go:build !unix

package detect

import "os/exec"

func setProcessGroup(*exec.Cmd) {}

func killProcess(cmd *exec.Cmd) {
	if p := cmd.Process; p != nil {
		_ = p.Kill()
	}
}
