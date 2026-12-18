//go:build !windows

package sampler

import "syscall"

func detachAttr() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setsid: true} }

func signalProcess(pid int) { _ = syscall.Kill(pid, syscall.SIGTERM) }
