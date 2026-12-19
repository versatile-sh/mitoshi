package vtcrun

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	timingSchema = 2
	timingKeep   = 5
)

type timingSample struct {
	MS   int64     `json:"ms"`
	At   time.Time `json:"at"`
	Pass bool      `json:"pass"`
}

type timingUnit struct {
	Samples []timingSample `json:"samples"`
}

type observed struct {
	ms   int64
	at   time.Time
	pass bool
}

// Timings renders the timing file vtc reads (schema 2, `--times .vtc/times.json`) from the units of vtc records: one sample per package or test,
// the median of its measured runs. Cached units carry no time and are left out; step, when set, keeps the records of that task and names it in the file.
func Timings(runs []model.VTCRun, step string) []byte {
	seen := map[string][]observed{}
	for _, r := range runs {
		if step != "" && r.Task != step {
			continue
		}
		for _, u := range r.Units {
			if u.Cached || u.Key == "" {
				continue
			}
			seen[u.Key] = append(seen[u.Key], observed{ms: u.MS, at: r.Start, pass: u.Pass})
		}
	}
	units := make(map[string]timingUnit, len(seen))
	for key, obs := range seen {
		units[key] = timingUnit{Samples: []timingSample{sampleOf(obs)}}
	}
	return encodeTimings(step, units)
}

func sampleOf(obs []observed) timingSample {
	use := slices.DeleteFunc(slices.Clone(obs), func(o observed) bool { return !o.pass })
	pass := true
	if len(use) == 0 {
		use, pass = obs, false
	}
	ms := make([]int64, len(use))
	var at time.Time
	for i, o := range use {
		ms[i] = o.ms
		if o.at.After(at) {
			at = o.at
		}
	}
	slices.Sort(ms)
	mid := ms[len(ms)/2]
	if len(ms)%2 == 0 {
		mid = (ms[len(ms)/2-1] + ms[len(ms)/2]) / 2
	}
	return timingSample{MS: mid, At: at.UTC(), Pass: pass}
}

func encodeTimings(step string, units map[string]timingUnit) []byte {
	var buf bytes.Buffer
	put := func(v any) {
		var one bytes.Buffer
		enc := json.NewEncoder(&one)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(v)
		buf.Write(bytes.TrimSuffix(one.Bytes(), []byte("\n")))
	}
	fmt.Fprintf(&buf, "{\n  \"schema\": %d,\n  \"keep\": %d", timingSchema, timingKeep)
	if step != "" {
		buf.WriteString(",\n  \"step\": ")
		put(step)
	}
	buf.WriteString(",\n  \"units\": {")
	sep := "\n    "
	for _, name := range slices.Sorted(maps.Keys(units)) {
		buf.WriteString(sep)
		sep = ",\n    "
		put(name)
		buf.WriteString(": ")
		put(units[name])
	}
	if sep == "\n    " {
		buf.WriteString("}")
	} else {
		buf.WriteString("\n  }")
	}
	buf.WriteString("\n}\n")
	return buf.Bytes()
}
