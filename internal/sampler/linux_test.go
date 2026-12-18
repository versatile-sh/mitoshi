//go:build linux

package sampler

import (
	"testing"
	"time"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

func TestLinuxCollectorSmoke(t *testing.T) {
	c := newCollector(t.TempDir())
	t.Cleanup(func() { c.Close() })
	t0 := time.Now()
	first := c.Collect(t0)
	if first.CPUPct != na || first.Cores < 1 || first.MemTotal == 0 {
		t.Fatalf("first sample: %+v", first)
	}
	time.Sleep(50 * time.Millisecond)
	s := c.Collect(t0.Add(50 * time.Millisecond))
	if (s.CPUPct != na && (s.CPUPct < 0 || s.CPUPct > 100)) || s.MemUsed == 0 || s.MemUsed > s.MemTotal || s.Load1 < 0 {
		t.Fatalf("second sample: %+v", s)
	}
	if len(s.Top) == 0 || s.Top[0].Name == "" {
		t.Fatalf("no top processes: %+v", s.Top)
	}
}

func TestInsertTopKeepsFiveBest(t *testing.T) {
	t.Parallel()
	var top [topN]model.Proc
	n := 0
	for i := 0; i < 20; i++ {
		n = insertTop(&top, n, model.Proc{Name: string(rune('a' + i)), CPUPct: float64((i * 7) % 20)})
	}
	if n != topN {
		t.Fatalf("n = %d", n)
	}
	for i := 1; i < n; i++ {
		if top[i].CPUPct > top[i-1].CPUPct {
			t.Fatalf("not sorted: %+v", top)
		}
	}
	if top[0].CPUPct != 19 {
		t.Fatalf("best = %+v", top[0])
	}
}
