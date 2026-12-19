package sampler

import (
	"bufio"
	"bytes"
	"io"
	"strconv"
	"strings"
)

type cpuTimes struct {
	user, nice, system, idle, iowait, irq, softirq, steal uint64
}

func (c cpuTimes) total() uint64 {
	return c.user + c.nice + c.system + c.idle + c.iowait + c.irq + c.softirq + c.steal
}

type memInfo struct {
	total, free, available, buffers, cached, reclaimable, swapTotal, swapFree uint64
}

func (m memInfo) availableBytes() uint64 {
	if m.available > 0 {
		return m.available
	}
	return m.free + m.buffers + m.cached + m.reclaimable
}

func parseStat(r io.Reader) (cpuTimes, int) {
	var c cpuTimes
	cores := 0
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 5 || !strings.HasPrefix(f[0], "cpu") {
			continue
		}
		if f[0] != "cpu" {
			cores++
			continue
		}
		v := make([]uint64, 8)
		for i := 0; i < 8 && i+1 < len(f); i++ {
			v[i], _ = strconv.ParseUint(f[i+1], 10, 64)
		}
		c = cpuTimes{v[0], v[1], v[2], v[3], v[4], v[5], v[6], v[7]}
	}
	return c, cores
}

func parseMeminfo(r io.Reader) memInfo {
	var m memInfo
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		key, rest, ok := strings.Cut(sc.Text(), ":")
		if !ok {
			continue
		}
		f := strings.Fields(rest)
		if len(f) == 0 {
			continue
		}
		kb, err := strconv.ParseUint(f[0], 10, 64)
		if err != nil {
			continue
		}
		b := kb * 1024
		switch key {
		case "MemTotal":
			m.total = b
		case "MemFree":
			m.free = b
		case "MemAvailable":
			m.available = b
		case "Buffers":
			m.buffers = b
		case "Cached":
			m.cached = b
		case "SReclaimable":
			m.reclaimable = b
		case "SwapTotal":
			m.swapTotal = b
		case "SwapFree":
			m.swapFree = b
		}
	}
	return m
}

func parseLoadavg(r io.Reader) float64 {
	b, err := io.ReadAll(io.LimitReader(r, 256))
	if err != nil {
		return na
	}
	f := strings.Fields(string(b))
	if len(f) == 0 {
		return na
	}
	v, err := strconv.ParseFloat(f[0], 64)
	if err != nil {
		return na
	}
	return v
}

func isWholeDisk(name string) bool {
	switch {
	case strings.HasPrefix(name, "nvme"):
		return !strings.Contains(name[len("nvme"):], "p")
	case strings.HasPrefix(name, "mmcblk"):
		return !strings.Contains(name, "p")
	}
	for _, p := range []string{"sd", "vd", "xvd", "hd"} {
		if rest, ok := strings.CutPrefix(name, p); ok && rest != "" {
			return strings.Trim(rest, "abcdefghijklmnopqrstuvwxyz") == ""
		}
	}
	return false
}

func parseDiskstats(r io.Reader) (readBytes, writeBytes uint64) {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 10 || !isWholeDisk(f[2]) {
			continue
		}
		rs, _ := strconv.ParseUint(f[5], 10, 64)
		ws, _ := strconv.ParseUint(f[9], 10, 64)
		readBytes += rs * 512
		writeBytes += ws * 512
	}
	return readBytes, writeBytes
}

func isVirtualInterface(name string) bool {
	if name == "lo" {
		return true
	}
	for _, p := range []string{"docker", "veth", "br-", "virbr", "cni", "flannel", "cali"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

func parseNetDev(r io.Reader) (rx, tx uint64) {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		name, rest, ok := strings.Cut(sc.Text(), ":")
		if !ok {
			continue
		}
		if isVirtualInterface(strings.TrimSpace(name)) {
			continue
		}
		f := strings.Fields(rest)
		if len(f) < 9 {
			continue
		}
		a, _ := strconv.ParseUint(f[0], 10, 64)
		b, _ := strconv.ParseUint(f[8], 10, 64)
		rx += a
		tx += b
	}
	return rx, tx
}

func parsePSI(r io.Reader) float64 {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 2 || f[0] != "some" {
			continue
		}
		for _, kv := range f[1:] {
			if v, ok := strings.CutPrefix(kv, "avg10="); ok {
				x, err := strconv.ParseFloat(v, 64)
				if err != nil {
					return na
				}
				return x
			}
		}
	}
	return na
}

func parseCounter(r io.Reader, key string) (uint64, bool) {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), " ")
		if !ok || k != key {
			continue
		}
		n, err := strconv.ParseUint(strings.TrimSpace(v), 10, 64)
		return n, err == nil
	}
	return 0, false
}

type procStat struct {
	comm  string
	ticks uint64
	rss   uint64
}

func parseProcStat(b []byte, pageSize uint64) (procStat, bool) {
	open := bytes.IndexByte(b, '(')
	end := bytes.LastIndexByte(b, ')')
	if open < 0 || end < open {
		return procStat{}, false
	}
	f := bytes.Fields(b[end+1:])
	if len(f) < 22 {
		return procStat{}, false
	}
	ut, err1 := strconv.ParseUint(string(f[11]), 10, 64)
	st, err2 := strconv.ParseUint(string(f[12]), 10, 64)
	rss, err3 := strconv.ParseInt(string(f[21]), 10, 64)
	if err1 != nil || err2 != nil || err3 != nil {
		return procStat{}, false
	}
	if rss < 0 {
		rss = 0
	}
	return procStat{comm: string(b[open+1 : end]), ticks: ut + st, rss: uint64(rss) * pageSize}, true
}

func parseCPUModel(r io.Reader) string {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), ":")
		if ok && strings.TrimSpace(k) == "model name" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

type cpuRates struct {
	busy, user, system, iowait, steal float64
}

func monotonic(cur, prev uint64) float64 {
	if cur < prev {
		return 0
	}
	return float64(cur - prev)
}

func cpuDelta(prev, cur cpuTimes) (cpuRates, bool) {
	user, nice, system := monotonic(cur.user, prev.user), monotonic(cur.nice, prev.nice), monotonic(cur.system, prev.system)
	idle, iowait := monotonic(cur.idle, prev.idle), monotonic(cur.iowait, prev.iowait)
	irq, softirq, steal := monotonic(cur.irq, prev.irq), monotonic(cur.softirq, prev.softirq), monotonic(cur.steal, prev.steal)
	total := user + nice + system + idle + iowait + irq + softirq + steal
	if total <= 0 {
		return cpuRates{}, false
	}
	return cpuRates{
		busy:   pct(total-idle-iowait, total),
		user:   pct(user+nice, total),
		system: pct(system+irq+softirq, total),
		iowait: pct(iowait, total),
		steal:  pct(steal, total),
	}, true
}

type procIO struct{ read, write uint64 }

func parseProcIO(b []byte) (procIO, bool) {
	var out procIO
	found := 0
	for _, line := range bytes.Split(b, []byte{'\n'}) {
		k, v, ok := bytes.Cut(line, []byte{':'})
		if !ok {
			continue
		}
		var dst *uint64
		switch string(k) {
		case "read_bytes":
			dst = &out.read
		case "write_bytes":
			dst = &out.write
		default:
			continue
		}
		n, err := strconv.ParseUint(string(bytes.TrimSpace(v)), 10, 64)
		if err != nil {
			return procIO{}, false
		}
		*dst = n
		found++
	}
	return out, found == 2
}
