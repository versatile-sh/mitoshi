package sampler

import (
	"bufio"
	"io"
	"path"
	"strconv"
	"strings"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

type vmStat struct {
	pageSize                                                          uint64
	free, active, inactive, speculative, wired, compressed, purgeable uint64
}

func parseVMStat(r io.Reader) vmStat {
	var v vmStat
	v.pageSize = 4096
	sc := bufio.NewScanner(r)
	first := true
	for sc.Scan() {
		line := sc.Text()
		if first {
			first = false
			if i := strings.Index(line, "page size of "); i >= 0 {
				f := strings.Fields(line[i+len("page size of "):])
				if len(f) > 0 {
					if n, err := strconv.ParseUint(f[0], 10, 64); err == nil && n > 0 {
						v.pageSize = n
					}
				}
			}
			continue
		}
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		n, err := strconv.ParseUint(strings.TrimSuffix(strings.TrimSpace(val), "."), 10, 64)
		if err != nil {
			continue
		}
		switch strings.TrimSpace(key) {
		case "Pages free":
			v.free = n
		case "Pages active":
			v.active = n
		case "Pages inactive":
			v.inactive = n
		case "Pages speculative":
			v.speculative = n
		case "Pages wired down":
			v.wired = n
		case "Pages occupied by compressor":
			v.compressed = n
		case "Pages purgeable":
			v.purgeable = n
		}
	}
	return v
}

func (v vmStat) availableBytes() uint64 {
	return (v.free + v.inactive + v.speculative + v.purgeable) * v.pageSize
}

func parseSysctlLoad(r io.Reader) float64 {
	b, err := io.ReadAll(io.LimitReader(r, 512))
	if err != nil {
		return na
	}
	for _, f := range strings.Fields(strings.NewReplacer("{", " ", "}", " ").Replace(string(b))) {
		if v, err := strconv.ParseFloat(f, 64); err == nil {
			return v
		}
	}
	return na
}

func parsePS(r io.Reader) []model.Proc {
	var out []model.Proc
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 3 {
			continue
		}
		cpu, err1 := strconv.ParseFloat(f[0], 64)
		rssKB, err2 := strconv.ParseUint(f[1], 10, 64)
		if err1 != nil || err2 != nil {
			continue
		}
		cmd := strings.Join(f[2:], " ")
		out = append(out, model.Proc{Name: path.Base(cmd), CPUPct: cpu, RSS: rssKB * 1024})
	}
	return out
}

func topProcs(all []model.Proc, n int) []model.Proc {
	top := make([]model.Proc, 0, n)
	for _, p := range all {
		i := len(top)
		if i == n {
			if !(p.CPUPct > top[n-1].CPUPct || (p.CPUPct == top[n-1].CPUPct && p.RSS > top[n-1].RSS)) {
				continue
			}
			i = n - 1
			top[i] = p
		} else {
			top = append(top, p)
		}
		for i > 0 && (top[i].CPUPct > top[i-1].CPUPct || (top[i].CPUPct == top[i-1].CPUPct && top[i].RSS > top[i-1].RSS)) {
			top[i], top[i-1] = top[i-1], top[i]
			i--
		}
	}
	return top
}

func parseNetstat(r io.Reader) (rx, tx uint64) {
	sc := bufio.NewScanner(r)
	in, out := -1, -1
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 0 {
			continue
		}
		if f[0] == "Name" {
			for i, h := range f {
				switch h {
				case "Ibytes":
					in = len(f) - i
				case "Obytes":
					out = len(f) - i
				}
			}
			continue
		}
		if in < 0 || out < 0 || len(f) < 3 || len(f) < in || len(f) < out || strings.HasPrefix(f[0], "lo") || !strings.HasPrefix(f[2], "<Link#") {
			continue
		}
		a, err1 := strconv.ParseUint(f[len(f)-in], 10, 64)
		b, err2 := strconv.ParseUint(f[len(f)-out], 10, 64)
		if err1 != nil || err2 != nil {
			continue
		}
		rx += a
		tx += b
	}
	return rx, tx
}
