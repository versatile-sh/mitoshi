//go:build !unix

package local

import (
	"io"
	"os/exec"
)

func isolateGroup(*exec.Cmd, io.Reader) {}
