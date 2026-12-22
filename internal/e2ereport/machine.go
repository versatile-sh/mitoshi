package e2ereport

import (
	"cmp"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/textx"
)

const (
	maxMachine = 200
	machineTag = 8
)

var perSpecFile = regexp.MustCompile(`^(\d{1,9}-[^-]{1,64})-(\d{1,9})-[0-9a-f]{16}\.json$`)

func partOf(r *Report, entry string) string {
	if r.Source != model.E2ESourceCypress || r.Whole {
		return entry
	}
	dir, file := path.Split(entry)
	if m := perSpecFile.FindStringSubmatch(file); m != nil {
		return dir + m[1] + "/" + m[2]
	}
	return strings.TrimSuffix(dir, "/")
}

type located struct {
	report *Report
	rest   string
}

func machines(name string, reports []*Report) map[*Report]string {
	type kind struct {
		framework, source string
		whole             bool
	}
	kinds := map[kind][]located{}
	for _, r := range reports {
		k := kind{r.Framework, r.Source, r.Whole}
		kinds[k] = append(kinds[k], located{r, r.Part})
	}
	out := make(map[*Report]string, len(reports))
	for _, list := range kinds {
		tellApart(list, name, out)
	}
	return out
}

func tellApart(list []located, name string, out map[*Report]string) {
	for more := !oneMachine(list); more; {
		more = false
		only, heads := "", map[string][]located{}
		for _, l := range list {
			head, rest, _ := strings.Cut(l.rest, "/")
			only, more = head, more || l.rest != ""
			heads[head] = append(heads[head], located{l.report, rest})
		}
		if len(heads) == 1 {
			list = heads[only]
			continue
		}
		for head, group := range heads {
			tellApart(group, strings.TrimSuffix(name+"/"+head, "/"), out)
		}
		return
	}
	short := machineName(name)
	for _, l := range list {
		out[l.report] = short
	}
}

func oneMachine(list []located) bool {
	type span struct{ from, to int64 }
	spans := make([]span, 0, len(list))
	for _, l := range list {
		r := l.report
		if r.Shard != list[0].report.Shard || r.Shards != list[0].report.Shards {
			return false
		}
		if from, to := r.period(); !from.IsZero() {
			spans = append(spans, span{from.UnixMilli(), to.UnixMilli()})
		}
	}
	slices.SortFunc(spans, func(a, b span) int { return cmp.Or(cmp.Compare(a.from, b.from), cmp.Compare(a.to, b.to)) })
	spans = slices.Compact(spans)
	for i := 1; i < len(spans); i++ {
		if spans[i].from < spans[i-1].to {
			return false
		}
	}
	return true
}

func (r *Report) period() (from, to time.Time) {
	if r.StartedAt != nil && r.DurationMS != nil {
		return *r.StartedAt, r.StartedAt.Add(time.Duration(*r.DurationMS) * time.Millisecond)
	}
	for _, t := range r.Tests {
		for _, a := range t.Attempts {
			if a.StartedAt == nil || a.DurationMS == nil {
				continue
			}
			if from.IsZero() || a.StartedAt.Before(from) {
				from = *a.StartedAt
			}
			if end := a.StartedAt.Add(time.Duration(*a.DurationMS) * time.Millisecond); end.After(to) {
				to = end
			}
		}
	}
	return from, to
}

func machineName(full string) string {
	name := line(full)
	if name == full && len(name) <= maxMachine {
		return name
	}
	return textx.Clip(name, maxMachine-machineTag-1) + "~" + hash(machineTag, full)
}
