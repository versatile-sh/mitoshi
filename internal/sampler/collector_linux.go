//go:build linux

package sampler

import (
	"bytes"
	"io"
	"os"
	"strconv"
	"time"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

const topN = 5

type procReader struct {
	f   *os.File
	buf []byte
}

func openProc(path string) *procReader {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	return &procReader{f: f, buf: make([]byte, 8192)}
}

func (p *procReader) read() []byte {
	if p == nil {
		return nil
	}
	n := 0
	for {
		if n == len(p.buf) {
			p.buf = append(p.buf, make([]byte, len(p.buf))...)
		}
		m, err := p.f.ReadAt(p.buf[n:], int64(n))
		n += m
		if err == io.EOF {
			return p.buf[:n]
		}
		if err != nil {
			return nil
		}
	}
}

func (p *procReader) close() {
	if p != nil {
		p.f.Close()
	}
}

type linuxCollector struct {
	stat, mem, load, disk, net *procReader
	psi                        [3]*procReader
	cgEvents                   *procReader
	vmstat                     *procReader
	workspace                  string
	pageSize                   uint64
	clkTck                     float64
	cpuModel                   string
	oomBase                    uint64
	oomBaseSet                 bool

	prevAt    time.Time
	prevCPU   cpuTimes
	prevDiskR uint64
	prevDiskW uint64
	prevRx    uint64
	prevTx    uint64
	prevProcs map[int]uint64
	prevIO    map[int]procIO
	curProcs  map[int]uint64
	procBuf   []byte
	have      bool
	first     bool
}

func newCollector(workspace string) Collector {
	c := &linuxCollector{
		stat: openProc("/proc/stat"), mem: openProc("/proc/meminfo"), load: openProc("/proc/loadavg"),
		disk: openProc("/proc/diskstats"), net: openProc("/proc/net/dev"),
		cgEvents: openProc("/sys/fs/cgroup/memory.events"), vmstat: openProc("/proc/vmstat"),
		workspace: workspace, pageSize: uint64(os.Getpagesize()), clkTck: 100,
		prevProcs: map[int]uint64{}, prevIO: map[int]procIO{}, curProcs: map[int]uint64{}, first: true, procBuf: make([]byte, 2048),
	}
	for i, n := range []string{"cpu", "memory", "io"} {
		c.psi[i] = openProc("/proc/pressure/" + n)
	}
	if f, err := os.Open("/proc/cpuinfo"); err == nil {
		c.cpuModel = parseCPUModel(f)
		f.Close()
	}
	return c
}

func (c *linuxCollector) Close() error {
	for _, p := range []*procReader{c.stat, c.mem, c.load, c.disk, c.net, c.cgEvents, c.vmstat, c.psi[0], c.psi[1], c.psi[2]} {
		p.close()
	}
	return nil
}

func (c *linuxCollector) oom() int {
	var n uint64
	var ok bool
	if b := c.cgEvents.read(); b != nil {
		n, ok = parseCounter(bytes.NewReader(b), "oom_kill")
	}
	if !ok {
		if b := c.vmstat.read(); b != nil {
			n, ok = parseCounter(bytes.NewReader(b), "oom_kill")
		}
	}
	if !ok {
		return -1
	}
	if !c.oomBaseSet {
		c.oomBase, c.oomBaseSet = n, true
	}
	if n < c.oomBase {
		return 0
	}
	return int(n - c.oomBase)
}

func (c *linuxCollector) Collect(now time.Time) model.Sample {
	s := unavailable()
	s.T = now
	dt := now.Sub(c.prevAt).Seconds()
	if b := c.stat.read(); b != nil {
		cpu, cores := parseStat(bytes.NewReader(b))
		s.Cores = cores
		if c.have {
			c.cpuDeltas(&s, cpu)
		}
		c.prevCPU = cpu
	}
	if b := c.mem.read(); b != nil {
		m := parseMeminfo(bytes.NewReader(b))
		s.MemTotal = m.total
		s.MemAvailable = m.availableBytes()
		if m.total > s.MemAvailable {
			s.MemUsed = m.total - s.MemAvailable
		}
		if m.swapTotal > m.swapFree {
			s.SwapUsed = m.swapTotal - m.swapFree
		}
	}
	if b := c.load.read(); b != nil {
		s.Load1 = parseLoadavg(bytes.NewReader(b))
	}
	if b := c.disk.read(); b != nil {
		r, w := parseDiskstats(bytes.NewReader(b))
		if c.have {
			s.DiskReadBps, s.DiskWriteBps = rate(r, c.prevDiskR, dt), rate(w, c.prevDiskW, dt)
		}
		c.prevDiskR, c.prevDiskW = r, w
	}
	if b := c.net.read(); b != nil {
		rx, tx := parseNetDev(bytes.NewReader(b))
		if c.have {
			s.NetRxBps, s.NetTxBps = rate(rx, c.prevRx, dt), rate(tx, c.prevTx, dt)
		}
		c.prevRx, c.prevTx = rx, tx
	}
	for i, dst := range []*float64{&s.PSICPU, &s.PSIMemory, &s.PSIIO} {
		if b := c.psi[i].read(); b != nil {
			*dst = parsePSI(bytes.NewReader(b))
		}
	}
	s.OOMKills = c.oom()
	s.DiskFree = freeBytes(c.workspace)
	s.Top = c.topProcs(dt)
	if c.first {
		s.CPUModel = c.cpuModel
		c.first = false
	}
	c.prevAt, c.have = now, true
	return s
}

func (c *linuxCollector) cpuDeltas(s *model.Sample, cur cpuTimes) {
	if r, ok := cpuDelta(c.prevCPU, cur); ok {
		s.CPUPct, s.CPUUser, s.CPUSystem, s.CPUIOWait, s.CPUSteal = r.busy, r.user, r.system, r.iowait, r.steal
	}
}

func (c *linuxCollector) topProcs(dt float64) []model.Proc {
	d, err := os.Open("/proc")
	if err != nil {
		return nil
	}
	names, _ := d.Readdirnames(-1)
	d.Close()
	clear(c.curProcs)
	var top [topN]model.Proc
	n := 0
	buf := c.procBuf
	path := make([]byte, 0, 32)
	for _, name := range names {
		pid, err := strconv.Atoi(name)
		if err != nil {
			continue
		}
		path = append(append(append(path[:0], "/proc/"...), name...), "/stat"...)
		f, err := os.Open(string(path))
		if err != nil {
			continue
		}
		m, _ := f.Read(buf)
		f.Close()
		ps, ok := parseProcStat(buf[:m], c.pageSize)
		if !ok {
			continue
		}
		c.curProcs[pid] = ps.ticks
		cpu := 0.0
		if prev, seen := c.prevProcs[pid]; seen && dt > 0 && ps.ticks >= prev {
			cpu = float64(ps.ticks-prev) / c.clkTck / dt * 100
		}
		n = insertTop(&top, n, model.Proc{Name: ps.comm, CPUPct: cpu, RSS: ps.rss, PID: pid})
	}
	c.prevProcs, c.curProcs = c.curProcs, c.prevProcs
	c.readTopIO(top[:n], dt)
	if !c.have {
		return nil
	}
	return append([]model.Proc(nil), top[:n]...)
}

func (c *linuxCollector) readTopIO(top []model.Proc, dt float64) {
	cur := make(map[int]procIO, len(top))
	path := make([]byte, 0, 32)
	for i := range top {
		pid := top[i].PID
		top[i].PID = 0
		path = append(append(append(path[:0], "/proc/"...), strconv.Itoa(pid)...), "/io"...)
		b, err := os.ReadFile(string(path))
		if err != nil {
			continue
		}
		pio, ok := parseProcIO(b)
		if !ok {
			continue
		}
		cur[pid] = pio
		if prev, seen := c.prevIO[pid]; seen && dt > 0 && pio.read >= prev.read && pio.write >= prev.write {
			top[i].IOReadBps = float64(pio.read-prev.read) / dt
			top[i].IOWriteBps = float64(pio.write-prev.write) / dt
		}
	}
	c.prevIO = cur
}

func insertTop(top *[topN]model.Proc, n int, p model.Proc) int {
	better := func(a, b model.Proc) bool {
		if a.CPUPct != b.CPUPct {
			return a.CPUPct > b.CPUPct
		}
		return a.RSS > b.RSS
	}
	i := n
	if n == topN {
		if !better(p, top[topN-1]) {
			return n
		}
		i = topN - 1
	} else {
		n++
	}
	for i > 0 && better(p, top[i-1]) {
		top[i] = top[i-1]
		i--
	}
	top[i] = p
	return n
}
