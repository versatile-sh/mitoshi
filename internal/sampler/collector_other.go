//go:build !linux && !darwin && !windows

package sampler

import (
	"runtime"
	"time"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

type nullCollector struct{}

func newCollector(string) Collector { return nullCollector{} }

func (nullCollector) Close() error { return nil }

func (nullCollector) Collect(now time.Time) model.Sample {
	s := unavailable()
	s.T = now
	s.Cores = runtime.NumCPU()
	return s
}
