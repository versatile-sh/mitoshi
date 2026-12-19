package sampler

import (
	"os"
	"strings"
	"testing"
)

func open(t *testing.T, name string) *os.File {
	t.Helper()
	f, err := os.Open("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

func TestParseStat(t *testing.T) {
	t.Parallel()
	c, cores := parseStat(open(t, "proc_stat"))
	if cores != 4 {
		t.Fatalf("cores = %d", cores)
	}
	want := cpuTimes{user: 4705, nice: 150, system: 3120, idle: 169940, iowait: 820, irq: 0, softirq: 215, steal: 42}
	if c != want {
		t.Fatalf("got %+v", c)
	}
	if c.total() != 4705+150+3120+169940+820+215+42 {
		t.Fatalf("total = %d", c.total())
	}
}

func TestParseMeminfo(t *testing.T) {
	t.Parallel()
	m := parseMeminfo(open(t, "proc_meminfo"))
	if m.total != 16368884*1024 || m.available != 13200512*1024 || m.swapTotal-m.swapFree != (4194300-4000000)*1024 {
		t.Fatalf("got %+v", m)
	}
	if m.availableBytes() != m.available {
		t.Fatal("MemAvailable must win")
	}
	old := memInfo{free: 10, buffers: 5, cached: 20, reclaimable: 1}
	if old.availableBytes() != 36 {
		t.Fatalf("fallback = %d", old.availableBytes())
	}
}

func TestParseLoadavg(t *testing.T) {
	t.Parallel()
	if v := parseLoadavg(open(t, "proc_loadavg")); v != 1.52 {
		t.Fatalf("got %v", v)
	}
	if v := parseLoadavg(strings.NewReader("")); v != na {
		t.Fatalf("empty = %v", v)
	}
}

func TestParseDiskstatsSumsWholeDisksOnly(t *testing.T) {
	t.Parallel()
	r, w := parseDiskstats(open(t, "proc_diskstats"))
	wantR := uint64(400000+80+56000) * 512
	wantW := uint64(250000+0+32000) * 512
	if r != wantR || w != wantW {
		t.Fatalf("got %d %d want %d %d", r, w, wantR, wantW)
	}
}

func TestIsWholeDisk(t *testing.T) {
	t.Parallel()
	cases := map[string]bool{
		"sda": true, "sda1": false, "vdb": true, "xvda": true, "xvda1": false, "nvme0n1": true, "nvme0n1p2": false,
		"mmcblk0": true, "mmcblk0p1": false, "loop0": false, "dm-0": false, "md0": false, "sr0": false,
	}
	for name, want := range cases {
		if got := isWholeDisk(name); got != want {
			t.Errorf("isWholeDisk(%q) = %v", name, got)
		}
	}
}

func TestParseNetDevSkipsLoopbackAndBridges(t *testing.T) {
	t.Parallel()
	rx, tx := parseNetDev(open(t, "proc_net_dev"))
	if rx != 1500000 || tx != 800000 {
		t.Fatalf("got %d %d", rx, tx)
	}
}

func TestParsePSI(t *testing.T) {
	t.Parallel()
	if v := parsePSI(open(t, "proc_pressure_cpu")); v != 12.34 {
		t.Fatalf("got %v", v)
	}
	if v := parsePSI(strings.NewReader("full avg10=1.00")); v != na {
		t.Fatalf("no some line = %v", v)
	}
}

func TestParseCounter(t *testing.T) {
	t.Parallel()
	n, ok := parseCounter(strings.NewReader("low 0\nhigh 0\noom 2\noom_kill 3\n"), "oom_kill")
	if !ok || n != 3 {
		t.Fatalf("got %d %v", n, ok)
	}
	if _, ok := parseCounter(strings.NewReader("a 1\n"), "oom_kill"); ok {
		t.Fatal("missing key reported present")
	}
}

func TestParseProcStatHandlesParenthesesInName(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile("testdata/proc_pid_stat")
	if err != nil {
		t.Fatal(err)
	}
	p, ok := parseProcStat(b, 4096)
	if !ok || p.comm != "my (weird) proc" || p.ticks != 300 || p.rss != 3000*4096 {
		t.Fatalf("got %+v %v", p, ok)
	}
	if _, ok := parseProcStat([]byte("garbage"), 4096); ok {
		t.Fatal("garbage accepted")
	}
}

func TestParseVMStat(t *testing.T) {
	t.Parallel()
	v := parseVMStat(open(t, "vm_stat"))
	if v.pageSize != 16384 || v.free != 10000 || v.wired != 90000 || v.compressed != 30000 {
		t.Fatalf("got %+v", v)
	}
	if v.availableBytes() != (10000+150000+5000+7000)*16384 {
		t.Fatalf("available = %d", v.availableBytes())
	}
}

func TestParseSysctlLoad(t *testing.T) {
	t.Parallel()
	if v := parseSysctlLoad(open(t, "sysctl_loadavg")); v != 2.34 {
		t.Fatalf("got %v", v)
	}
}

func TestParsePSAndTopKeepNameOnly(t *testing.T) {
	t.Parallel()
	procs := parsePS(open(t, "ps_darwin"))
	if len(procs) != 4 {
		t.Fatalf("got %d procs", len(procs))
	}
	top := topProcs(procs, 2)
	if len(top) != 2 || top[0].Name != "go" || top[0].CPUPct != 150 || top[1].Name != "Xcode" {
		t.Fatalf("top = %+v", top)
	}
	if procs[3].Name != "Some App" || procs[3].RSS != 80000*1024 {
		t.Fatalf("spaces in the name: %+v", procs[3])
	}
}

func TestParseNetstatCountsLinkRowsOnce(t *testing.T) {
	t.Parallel()
	rx, tx := parseNetstat(open(t, "netstat_ib"))
	if rx != 40000000 || tx != 10000000 {
		t.Fatalf("got %d %d", rx, tx)
	}
}

func TestIsVirtualInterface(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]bool{"lo": true, "docker0": true, "veth1a2b": true, "br-0f3c": true, "eth0": false, "ens5": false, "enp0s3": false} {
		if got := isVirtualInterface(name); got != want {
			t.Fatalf("%s = %v, want %v", name, got, want)
		}
	}
}
