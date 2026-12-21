package vtcrun

import (
	"bytes"
	"errors"
	"time"

	"github.com/versatile-sh/mitoshi/internal/bounded"
)

const (
	maxName = 2 << 10
	maxWord = 64
)

type wireUnit struct {
	Name    string
	Package string
	Outcome string
	MS      int64
	Cached  bool
	Retries int
	Flaky   string
}

type wireHint struct {
	Kind     string
	Subject  string
	ImpactMS int64
	Detail   string
}

type wireRecord struct {
	Schema, ID, Kind, Gate, Task string
	Commit, Branch, Status       string
	Shard, Of                    int
	Start                        time.Time
	WallMS, CPUMS, PeakRSSKiB    int64
	Packages, Tests              []wireUnit
	Units, Hits                  int64
	SavedMS                      int64
	Labels                       map[string]string
	Hints                        []wireHint
}

type decoder struct {
	*bounded.JSON
	out wireRecord
}

func decodeWire(data []byte) (wireRecord, error) {
	d := decoder{JSON: bounded.NewJSON(bytes.NewReader(data), false, nil), out: wireRecord{Labels: map[string]string{}}}
	d.Object(d.field)
	switch {
	case errors.Is(d.Err, bounded.ErrTooLarge):
		return wireRecord{}, ErrTooLarge
	case d.Err != nil:
		return wireRecord{}, d.Err
	case d.out.Schema != schemaCurrent && d.out.Schema != schemaLegacy:
		return wireRecord{}, ErrSchema
	}
	return d.out, d.Failure()
}

func (d *decoder) field(name []byte) {
	w := &d.out
	switch string(name) {
	case "schema":
		w.Schema = d.Text(maxWord)
	case "id":
		w.ID = d.Text(maxText)
	case "kind":
		w.Kind = d.Text(maxText)
	case "gate":
		w.Gate = d.Text(maxText)
	case "task":
		w.Task = d.Text(maxText)
	case "status":
		w.Status = d.Text(maxText)
	case "shard":
		d.members(func(name string) {
			switch name {
			case "index":
				w.Shard = d.Integer()
			case "of":
				w.Of = d.Integer()
			}
		})
	case "git":
		d.members(func(name string) {
			switch name {
			case "commit":
				w.Commit = d.Text(maxText)
			case "branch":
				w.Branch = d.Text(maxText)
			}
		})
	case "start":
		if !d.Null() {
			w.Start = d.time()
		}
	case "wall_ms":
		w.WallMS = d.count()
	case "cpu_ms":
		w.CPUMS = d.count()
	case "peak_rss_kib":
		w.PeakRSSKiB = d.count()
	case "packages":
		w.Packages = d.units()
	case "tests":
		w.Tests = d.units()
	case "cache":
		d.members(func(name string) {
			switch name {
			case "units":
				w.Units = d.count()
			case "hits":
				w.Hits = d.count()
			case "saved_ms_est":
				w.SavedMS = d.count()
			}
		})
	case "flaky":
		d.List(d.label)
	case "hints":
		d.List(d.hint)
	}
}

func (d *decoder) members(visit func(name string)) {
	d.Object(func(name []byte) { visit(string(name)) })
}

func (d *decoder) count() int64 { return int64(max(d.Integer(), 0)) }

func (d *decoder) time() time.Time {
	at, err := time.Parse(time.RFC3339Nano, d.Text(maxWord))
	if err != nil && d.Err == nil {
		d.Err = err
	}
	return at
}

func (d *decoder) units() (out []wireUnit) {
	d.List(func() {
		if len(out) == MaxUnits {
			return
		}
		var u wireUnit
		d.members(func(name string) {
			switch name {
			case "name":
				u.Name = d.Text(maxName)
			case "package":
				u.Package = d.Text(maxText)
			case "outcome":
				u.Outcome = d.Text(maxWord)
			case "ms":
				u.MS = d.count()
			case "cached":
				u.Cached = d.Bool()
			case "retries":
				u.Retries = int(d.count())
			case "flaky":
				u.Flaky = d.Text(maxWord)
			}
		})
		out = append(out, u)
	})
	return out
}

func (d *decoder) label() {
	pkg, name, label := "", "", ""
	d.members(func(field string) {
		switch field {
		case "name":
			name = d.Text(maxName)
		case "package":
			pkg = d.Text(maxText)
		case "label":
			label = d.Text(maxWord)
		}
	})
	if len(d.out.Labels) < MaxUnits {
		d.out.Labels[pkg+"."+name] = label
	}
}

func (d *decoder) hint() {
	if len(d.out.Hints) == maxHints {
		return
	}
	var h wireHint
	d.members(func(name string) {
		switch name {
		case "kind":
			h.Kind = d.Text(maxText)
		case "subject":
			h.Subject = d.Text(maxText)
		case "impact_ms":
			h.ImpactMS = d.count()
		case "detail":
			h.Detail = d.Text(maxText)
		}
	})
	d.out.Hints = append(d.out.Hints, h)
}
