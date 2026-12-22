package tuning

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	gib         = 1 << 30
	memHeadroom = 1.25
	slowerAtMax = 1.10
	hotCPUPct   = 90
	hotShare    = 0.5
	memTightPct = 90
	minCheaper  = 0.10
	maxPoints   = 200
	// MinSamples is the fewest readings of the sampler a runner size is judged on.
	MinSamples = 10
)

// Size is a hosted runner class with its cores and memory.
type Size struct {
	Class string `json:"class"`
	Cores int    `json:"cores"`
	MemGB int    `json:"mem_gb"`
}

// SizesSource is the page the sizes of the hosted runners come from, and SizesAsOf the date they were read.
const (
	SizesSource = "https://docs.github.com/en/actions/reference/runners/larger-runners"
	SizesAsOf   = "2026-12-22"
)

var families = []struct {
	name  string
	sizes []Size
}{
	{"linux-arm", ladder("linux-arm", 2, 4, 8, 16, 32, 64)},
	{"linux", ladder("linux", 2, 4, 8, 16, 32, 64, 96)},
	{"windows", ladder("windows", 2, 4, 8, 16, 32, 64, 96)},
}

func ladder(family string, cores ...int) []Size {
	out := make([]Size, len(cores))
	for i, c := range cores {
		out[i] = Size{Class: family + "-" + strconv.Itoa(c) + "-cores", Cores: c, MemGB: 4 * c}
	}
	out[0].Class = family
	if family == "linux-arm" {
		out[len(out)-1].MemGB = 208
	}
	return out
}

// SizesOf lists the runner classes a job of this class can move to without changing its system, smallest first; none for macOS and self-hosted runners.
func SizesOf(class string) []Size {
	for _, f := range families {
		if class == f.name || strings.HasPrefix(class, f.name+"-") {
			return slices.Clone(f.sizes)
		}
	}
	return nil
}

func sizeOf(class string) (Size, bool) {
	sizes := SizesOf(class)
	i := slices.IndexFunc(sizes, func(s Size) bool { return s.Class == class })
	if i < 0 {
		return Size{}, false
	}
	return sizes[i], true
}

// Usage is what the sampler saw of a job over its runs: the machine it had and how much of it was in use.
type Usage struct {
	Runs       int     `json:"runs"`
	Samples    int     `json:"samples"`
	Cores      int     `json:"cores"`
	MemTotal   uint64  `json:"mem_total"`
	MemPeak    uint64  `json:"mem_peak"`
	CPUAvgPct  float64 `json:"cpu_avg_pct"`
	CPUP95Pct  float64 `json:"cpu_p95_pct"`
	CPUHotPct  float64 `json:"cpu_hot_pct"`
	MemPeakPct float64 `json:"mem_peak_pct"`
	Saturation string  `json:"saturation,omitempty"`
	used       []usePoint
}

// Reading is what the samples of one machine come down to. Its processor use is kept at a limited number of even points, so that many runs fit in memory.
type Reading struct {
	Samples    int
	Cores      int
	MemTotal   uint64
	MemPeak    uint64
	MemPeakPct float64
	Saturation string
	cpu        []float32
}

// Read sums up the samples of one machine; it reports false when none of them has a processor figure.
func Read(all []model.Sample) (Reading, bool) {
	all = detect.OrderedSamples(all)
	var r Reading
	if fp := detect.WindowFootprint(all, time.Time{}, time.Time{}); fp != nil {
		r.MemPeak, r.MemPeakPct, r.Saturation = fp.MemPeak, fp.MemPeakPct, fp.Saturation
	}
	var cpu []float32
	for _, s := range all {
		if s.CPUPct < 0 || s.Cores <= 0 {
			continue
		}
		r.Samples++
		r.Cores = max(r.Cores, s.Cores)
		r.MemTotal = max(r.MemTotal, s.MemTotal)
		cpu = append(cpu, float32(s.CPUPct))
	}
	keep := min(len(cpu), maxPoints)
	r.cpu = make([]float32, keep)
	for i := range r.cpu {
		r.cpu[i] = cpu[i*len(cpu)/keep]
	}
	return r, r.Samples > 0
}

// UsageOf adds up the readings of one job over this many runs, each machine by how long it was sampled; nil when there is none.
func UsageOf(machines []Reading, runs int) *Usage {
	u := Usage{Runs: runs}
	var points []usePoint
	total, sum, hot := 0.0, 0.0, 0.0
	for _, r := range machines {
		u.Samples += r.Samples
		u.Cores = max(u.Cores, r.Cores)
		u.MemTotal = max(u.MemTotal, r.MemTotal)
		u.MemPeak = max(u.MemPeak, r.MemPeak)
		u.MemPeakPct = math.Max(u.MemPeakPct, r.MemPeakPct)
		if r.Saturation != "" && u.Saturation != "memory" {
			u.Saturation = r.Saturation
		}
		for _, v := range r.cpu {
			pct, w := float64(v), float64(r.Samples)/float64(len(r.cpu))
			points = append(points, usePoint{pct: pct, w: w})
			u.used = append(u.used, usePoint{pct: pct / 100 * float64(r.Cores), w: w})
			total += w
			sum += w * pct
			if pct >= hotCPUPct {
				hot += w
			}
		}
	}
	if total == 0 {
		return nil
	}
	u.CPUAvgPct = round1(sum / total)
	u.CPUP95Pct = round1(weighted(points, total, 0.95))
	u.CPUHotPct = round1(100 * hot / total)
	u.MemPeakPct = round1(u.MemPeakPct)
	return &u
}

type usePoint struct{ pct, w float64 }

func weighted(points []usePoint, total, share float64) float64 {
	slices.SortFunc(points, func(a, b usePoint) int { return cmpFloat(a.pct, b.pct) })
	seen := 0.0
	for _, p := range points {
		if seen += p.w; seen >= share*total-1e-9 {
			return p.pct
		}
	}
	return points[len(points)-1].pct
}

// Stretch is how much longer the job takes on a machine with this many cores. Fewer cores stretch every moment that used more than they give;
// more cores can only shorten the moments the CPU was full, so that figure is the best case.
func (u *Usage) Stretch(cores int) float64 {
	if u == nil || cores <= 0 || cores == u.Cores || len(u.used) == 0 {
		return 1
	}
	if cores > u.Cores {
		hot := u.CPUHotPct / 100
		return 1 - hot + hot*float64(u.Cores)/float64(cores)
	}
	sum, total := 0.0, 0.0
	for _, v := range u.used {
		sum += v.w * math.Max(1, v.pct/float64(cores))
		total += v.w
	}
	return sum / total
}

func (u *Usage) needGB() float64 { return float64(u.MemPeak) / gib * memHeadroom }

func (u *Usage) fits(s Size) bool { return float64(s.MemGB) >= u.needGB() }

// Verdicts of a runner size.
const (
	VerdictNoSamples = "no_samples"
	VerdictRight     = "right"
	VerdictSmaller   = "smaller"
	VerdictLarger    = "larger"
	VerdictMemory    = "memory"
)

// Sizing says which runner a job needs. Class is the runner to move to, empty when the one it has is right or no list price exists;
// NeedCores and NeedMemGB are the smallest machine that runs it at most a tenth slower. BestCase marks a time that is the most a larger runner could give.
type Sizing struct {
	Verdict    string  `json:"verdict"`
	Class      string  `json:"class,omitempty"`
	NeedCores  int     `json:"need_cores,omitempty"`
	NeedMemGB  int     `json:"need_mem_gb,omitempty"`
	DurationS  float64 `json:"duration_s"`
	AfterS     float64 `json:"after_s"`
	CostMicros int64   `json:"cost_micros"`
	AfterCost  int64   `json:"after_cost_micros"`
	BestCase   bool    `json:"best_case,omitempty"`
}

func price(p cost.Prices, class string, s float64) int64 { return int64(minutes(s)) * rateOf(p, class) }

// Judge picks the runner for a job of this class that takes durationS on one machine and was sampled as u.
func Judge(u *Usage, class string, durationS float64, p cost.Prices) Sizing {
	out := Sizing{Verdict: VerdictNoSamples, DurationS: durationS, AfterS: durationS, CostMicros: price(p, class, durationS)}
	out.AfterCost = out.CostMicros
	if u == nil || u.Samples < MinSamples {
		return out
	}
	out.Verdict = VerdictRight
	out.NeedCores, out.NeedMemGB = u.need()
	sizes := SizesOf(class)
	move := func(verdict string, s Size) Sizing {
		out.Verdict, out.Class = verdict, s.Class
		out.AfterS = durationS * u.Stretch(s.Cores)
		out.AfterCost = price(p, s.Class, out.AfterS)
		out.BestCase = s.Cores > u.Cores
		return out
	}
	larger := slices.IndexFunc(sizes, func(s Size) bool { return s.Cores > u.Cores && u.fits(s) })
	if u.MemPeakPct >= memTightPct {
		if larger >= 0 {
			return move(VerdictMemory, sizes[larger])
		}
		out.Verdict = VerdictMemory
		return out
	}
	best := -1
	for i, s := range sizes {
		if s.Cores >= u.Cores || !u.fits(s) || u.Stretch(s.Cores) > slowerAtMax {
			continue
		}
		if best < 0 || price(p, s.Class, durationS*u.Stretch(s.Cores)) < price(p, sizes[best].Class, durationS*u.Stretch(sizes[best].Cores)) {
			best = i
		}
	}
	if best >= 0 {
		after := price(p, sizes[best].Class, durationS*u.Stretch(sizes[best].Cores))
		if float64(after) <= float64(out.CostMicros)*(1-minCheaper) {
			return move(VerdictSmaller, sizes[best])
		}
	}
	if u.CPUHotPct >= 100*hotShare && larger >= 0 {
		return move(VerdictLarger, sizes[larger])
	}
	if len(sizes) == 0 && out.NeedCores*2 <= u.Cores {
		out.Verdict = VerdictSmaller
	}
	return out
}

func (u *Usage) need() (cores, memGB int) {
	cores = u.Cores
	for c := 1; c < u.Cores; c++ {
		if u.Stretch(c) <= slowerAtMax {
			cores = c
			break
		}
	}
	return cores, max(1, int(math.Ceil(u.needGB())))
}
