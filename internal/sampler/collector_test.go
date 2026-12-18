package sampler

import "testing"

func TestRateAndPct(t *testing.T) {
	t.Parallel()
	if rate(300, 100, 2) != 100 {
		t.Fatal("rate")
	}
	if rate(100, 300, 2) != na || rate(1, 0, 0) != na {
		t.Fatal("counter reset or zero interval must be unavailable")
	}
	if pct(50, 200) != 25 || pct(1, 0) != na || pct(300, 100) != 100 {
		t.Fatal("pct")
	}
}

func TestUnavailableMarksEveryRateAndPressure(t *testing.T) {
	t.Parallel()
	s := unavailable()
	for name, v := range map[string]float64{
		"cpu": s.CPUPct, "user": s.CPUUser, "system": s.CPUSystem, "iowait": s.CPUIOWait, "steal": s.CPUSteal, "load": s.Load1,
		"dr": s.DiskReadBps, "dw": s.DiskWriteBps, "rx": s.NetRxBps, "tx": s.NetTxBps, "psi cpu": s.PSICPU, "psi mem": s.PSIMemory, "psi io": s.PSIIO,
	} {
		if v != -1 {
			t.Errorf("%s = %v", name, v)
		}
	}
	if s.OOMKills != -1 {
		t.Errorf("oom = %d", s.OOMKills)
	}
}

func TestCPUDelta(t *testing.T) {
	t.Parallel()
	prev := cpuTimes{user: 100, system: 50, idle: 800, iowait: 50}
	cur := cpuTimes{user: 200, system: 100, idle: 1550, iowait: 100, steal: 50}
	r, ok := cpuDelta(prev, cur)
	if !ok || r.busy != 20 || r.user != 10 || r.system != 5 || r.iowait != 5 || r.steal != 5 {
		t.Fatalf("got %+v %v", r, ok)
	}
	if _, ok := cpuDelta(cur, cur); ok {
		t.Fatal("no time elapsed must be unavailable")
	}
}

func TestCPUDeltaIgnoresCountersThatWentBackwards(t *testing.T) {
	t.Parallel()
	prev := cpuTimes{user: 100, system: 50, idle: 800, iowait: 60}
	cur := cpuTimes{user: 200, system: 100, idle: 1550, iowait: 55}
	r, ok := cpuDelta(prev, cur)
	if !ok || r.iowait != 0 || r.busy < 0 || r.busy > 100 {
		t.Fatalf("got %+v %v", r, ok)
	}
}
