//go:build unix

package sampler

import (
	"runtime"
	"syscall"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

func selfOverhead() *model.Overhead {
	var ru syscall.Rusage
	if syscall.Getrusage(syscall.RUSAGE_SELF, &ru) != nil {
		return nil
	}
	cpu := float64(ru.Utime.Sec) + float64(ru.Utime.Usec)/1e6 + float64(ru.Stime.Sec) + float64(ru.Stime.Usec)/1e6
	var rss uint64
	if ru.Maxrss > 0 {
		rss = uint64(ru.Maxrss)
	}
	if runtime.GOOS != "darwin" {
		rss *= 1024
	}
	return &model.Overhead{CPUS: cpu, RSSPeak: rss}
}
