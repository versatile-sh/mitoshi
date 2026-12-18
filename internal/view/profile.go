package view

import (
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

const (
	topProcGroups = 8
	maxStepTasks  = 25
	otherGroup    = "other"
)

var (
	goToolchain = map[string]bool{"compile": true, "link": true, "asm": true, "cgo": true, "vet": true, "cover": true, "pack": true, "buildid": true}
	nodeNames   = map[string]bool{"node": true, "nodejs": true}
	buildkit    = map[string]bool{"buildkitd": true, "buildctl": true, "docker-buildx": true, "buildx": true}
	dockerNames = map[string]bool{"dockerd": true, "containerd": true, "runc": true, "docker": true, "docker-proxy": true}
	pythonName  = regexp.MustCompile(`^python[0-9.]*$`)
)

// GroupProc normalizes an executable name into the group a step profile aggregates under.
func GroupProc(comm string) string {
	n := strings.ToLower(strings.TrimSpace(comm))
	switch {
	case n == "":
		return "unknown"
	case goToolchain[n]:
		return "go build: " + n
	case strings.HasSuffix(n, ".test"):
		return "go test binary"
	case strings.HasPrefix(n, "jest") || strings.HasPrefix(n, "vitest"):
		return "node: test workers"
	case nodeNames[n]:
		return "node"
	case buildkit[n] || strings.HasPrefix(n, "buildkit"):
		return "docker buildkit"
	case dockerNames[n] || strings.HasPrefix(n, "containerd"):
		return "docker"
	case pythonName.MatchString(n) || n == "pytest":
		return "python"
	}
	return n
}

type procAcc struct {
	cpuS     float64
	rssPeak  uint64
	ioR, ioW float64
	cmd      string
	cmdCPU   float64
}

func stepProfile(all []model.Sample, from, to time.Time) *model.StepProfile {
	groups := map[string]*procAcc{}
	tasks := map[string]model.StepTask{}
	var machine, attributed float64
	seenProc := false
	for i, s := range all {
		if !from.IsZero() && s.T.Before(from) || !to.IsZero() && !s.T.Before(to) {
			continue
		}
		if s.Progress != nil {
			for _, t := range s.Progress.Tasks {
				key := t.Kind + "\x00" + t.Name
				if cur, ok := tasks[key]; !ok || t.DurationS > cur.DurationS {
					tasks[key] = model.StepTask(t)
				}
			}
		}
		if i == 0 {
			continue
		}
		dt := s.T.Sub(all[i-1].T).Seconds()
		if dt <= 0 {
			continue
		}
		if s.CPUPct >= 0 && s.Cores > 0 {
			machine += s.CPUPct / 100 * float64(s.Cores) * dt
		}
		per := map[string]*procAcc{}
		for _, p := range s.Top {
			seenProc = true
			g := GroupProc(p.Name)
			a := per[g]
			if a == nil {
				a = &procAcc{}
				per[g] = a
			}
			cpu := max(p.CPUPct, 0) / 100 * dt
			a.cpuS += cpu
			a.rssPeak += p.RSS
			a.ioR += max(p.IOReadBps, 0) * dt
			a.ioW += max(p.IOWriteBps, 0) * dt
			if cpu >= a.cmdCPU {
				a.cmd, a.cmdCPU = strings.ToLower(p.Name), cpu
			}
		}
		for g, p := range per {
			a := groups[g]
			if a == nil {
				a = &procAcc{}
				groups[g] = a
			}
			a.cpuS += p.cpuS
			a.rssPeak = max(a.rssPeak, p.rssPeak)
			a.ioR += p.ioR
			a.ioW += p.ioW
			if p.cmdCPU >= a.cmdCPU {
				a.cmd, a.cmdCPU = p.cmd, p.cmdCPU
			}
			attributed += p.cpuS
		}
	}
	if !seenProc && len(tasks) == 0 {
		return nil
	}
	return &model.StepProfile{Procs: procRows(groups, machine, attributed), Tasks: taskRows(tasks)}
}

func procRows(groups map[string]*procAcc, machine, attributed float64) []model.ProcProfile {
	names := make([]string, 0, len(groups))
	for g := range groups {
		names = append(names, g)
	}
	sort.Slice(names, func(i, j int) bool {
		a, b := groups[names[i]], groups[names[j]]
		if a.cpuS != b.cpuS {
			return a.cpuS > b.cpuS
		}
		return names[i] < names[j]
	})
	denom := machine
	if denom < attributed {
		denom = attributed
	}
	share := func(v float64) float64 {
		if denom <= 0 {
			return 0
		}
		return v / denom * 100
	}
	rows := make([]model.ProcProfile, 0, topProcGroups+1)
	var topSum float64
	for i, g := range names {
		if i == topProcGroups {
			break
		}
		a := groups[g]
		topSum += a.cpuS
		rows = append(rows, model.ProcProfile{
			Name: g, CmdShort: a.cmd, CPUS: a.cpuS, CPUSharePct: share(a.cpuS),
			RSSPeak: a.rssPeak, IORead: uint64(a.ioR), IOWrite: uint64(a.ioW),
		})
	}
	other := model.ProcProfile{Name: otherGroup, CPUS: max(denom-topSum, 0)}
	for _, g := range names[min(len(names), topProcGroups):] {
		a := groups[g]
		other.RSSPeak += a.rssPeak
		other.IORead += uint64(a.ioR)
		other.IOWrite += uint64(a.ioW)
	}
	other.CPUSharePct = share(other.CPUS)
	if other.CPUS > 0 || len(names) > topProcGroups {
		rows = append(rows, other)
	}
	return rows
}

func taskRows(m map[string]model.StepTask) []model.StepTask {
	out := make([]model.StepTask, 0, len(m))
	for _, t := range m {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].DurationS != out[j].DurationS {
			return out[i].DurationS > out[j].DurationS
		}
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].Name < out[j].Name
	})
	if len(out) > maxStepTasks {
		out = out[:maxStepTasks]
	}
	return out
}

func stepStats(sv *model.StepView, all []model.Sample, from, to time.Time) {
	fp := sv.Footprint
	if fp == nil {
		return
	}
	sv.CPUAvg, sv.MemPeak = fp.CPUAvg, fp.MemPeak
	sv.DiskRead, sv.DiskWrite, sv.Saturation = fp.ReadBytes, fp.WriteBytes, fp.Saturation
	var sum float64
	var n int
	for _, s := range all {
		if !from.IsZero() && s.T.Before(from) || !to.IsZero() && !s.T.Before(to) || s.MemTotal == 0 {
			continue
		}
		sum += float64(s.MemUsed) / float64(s.MemTotal) * 100
		n++
	}
	if n > 0 {
		sv.MemAvgPct = sum / float64(n)
	}
	sv.Profile = stepProfile(all, from, to)
}
