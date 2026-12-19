package sampler

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// isSamplerProcess reports whether pid still runs a sample command, so a stale pid file never signals an unrelated process.
func isSamplerProcess(pid int) bool {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
	if err != nil {
		_, procErr := os.Stat("/proc/self")
		return procErr != nil && errors.Is(procErr, fs.ErrNotExist)
	}
	return cmdlineIsSampler(b)
}

func cmdlineIsSampler(cmdline []byte) bool {
	for _, arg := range bytes.Split(bytes.TrimRight(cmdline, "\x00"), []byte{0}) {
		if string(arg) == "sample" {
			return true
		}
	}
	return false
}
