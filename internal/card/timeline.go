package card

import (
	"cmp"
	"image/color"
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	mostNamed  = 5
	mostLanes  = 56
	mostRows   = 1000
	mostPieces = 60
	steps      = 9
	eternity   = 1e8
)

type tone int

const (
	toneIdle tone = iota
	toneWork
	toneHit
	toneWait
	toneFail
	toneLive
)

var inks = [...]color.RGBA{
	toneIdle: hex24(0x5b5c63), toneWork: hex24(0x4c82f7), toneHit: hex24(0x3fd6c0), toneWait: hex24(0xe5ab3a), toneFail: hex24(0xf7616c), toneLive: hex24(0xa9d3ff),
}

type piece struct {
	from, to float64
	tone     tone
}

type row struct {
	name     string
	queued   float64
	from, to float64
	pieces   []piece
	failed   bool
	lane     int
}

func (r row) long() float64 { return r.to - r.from }

func (r *row) add(p piece) {
	if n := len(r.pieces); n > 0 {
		last := &r.pieces[n-1]
		last.to = p.from
		if last.tone == p.tone || n == mostPieces {
			last.to = p.to
			return
		}
	}
	r.pieces = append(r.pieces, p)
}

func toneOf(s model.StepView) tone {
	switch {
	case s.Status == model.StatusInProgress:
		return toneLive
	case broke(s.Conclusion):
		return toneFail
	case s.Kind == "build" || s.Kind == "test" || s.Kind == "lint" || s.Kind == "other":
		return toneWork
	}
	return toneIdle
}

func ofJob(j model.JobView) tone {
	switch {
	case j.Status == model.StatusInProgress:
		return toneLive
	case broke(j.Conclusion):
		return toneFail
	}
	return toneWork
}

func did(s model.StepView) bool { return s.StartedAt != nil && s.Conclusion != model.ConclusionSkipped }

func within(v, low, high float64) float64 {
	if v > low {
		return math.Min(v, high)
	}
	return low
}

func jobRow(j model.JobView) row {
	r := row{name: j.Name, queued: j.OffsetS - j.QueueS, from: j.OffsetS, to: j.OffsetS + j.DurationS, failed: broke(j.Conclusion)}
	at := r.from
	for _, s := range j.StepViews {
		if !did(s) {
			continue
		}
		from := within(r.from+s.StartedAt.Sub(*j.StartedAt).Seconds(), at, r.to)
		at = within(from+s.DurationS, from, r.to)
		r.add(piece{from, at, toneOf(s)})
	}
	if len(r.pieces) == 0 {
		r.pieces = []piece{{r.from, r.to, ofJob(j)}}
	}
	r.pieces[0].from, r.pieces[len(r.pieces)-1].to = r.from, r.to
	return r
}

var (
	settings = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*=("[^"]*"|'[^']*'|\S*)\s+)+`)
	options  = regexp.MustCompile(`\s(-|&&|\||;|>|<<).*$`)
	pinned   = regexp.MustCompile(`^([\w.-]+/[\w./-]+)@[0-9a-f]{40}\b.*$`)
)

func stepName(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	line = short(line, longest)
	command, ran := strings.CutPrefix(line, "Run ")
	if !ran {
		return line
	}
	command = settings.ReplaceAllString(command, "")
	command = pinned.ReplaceAllString(command, "$1")
	return options.ReplaceAllString(command, "")
}

func stepRows(j model.JobView, least float64) (rows []row) {
	for _, s := range j.StepViews {
		if !did(s) || s.DurationS < least && !broke(s.Conclusion) && s.Status != model.StatusInProgress {
			continue
		}
		from := j.OffsetS + math.Max(0, s.StartedAt.Sub(*j.StartedAt).Seconds())
		to := from + s.DurationS
		rows = append(rows, row{name: stepName(s.Name), queued: from, from: from, to: to, pieces: []piece{{from, to, toneOf(s)}}, failed: broke(s.Conclusion)})
	}
	if len(rows) > 0 && j.QueueS >= least {
		from := j.OffsetS - j.QueueS
		rows = append(rows, row{name: "Waited for a runner", queued: from, from: from, to: j.OffsetS, pieces: []piece{{from, j.OffsetS, toneWait}}})
	}
	return rows
}

func timelineOf(v model.RunView, s state) (rows []row, total float64) {
	total = within(v.ElapsedS, 1, eternity)
	var ran, wait []model.JobView
	for _, j := range v.Ran() {
		switch {
		case j.Conclusion == model.ConclusionSkipped:
		case j.StartedAt != nil:
			ran = append(ran, j)
			total = within(j.OffsetS+j.DurationS, total, eternity)
		case j.Status != model.StatusCompleted:
			wait = append(wait, j)
		}
	}
	if len(ran)+len(wait) <= 2 {
		for _, j := range ran {
			rows = append(rows, stepRows(j, math.Max(1, total/150))...)
		}
	}
	if len(rows) == 0 {
		for _, j := range ran {
			rows = append(rows, jobRow(j))
		}
	} else {
		rows = foremost(rows, mostNamed-len(wait))
	}
	for _, j := range wait {
		rows = append(rows, row{name: j.Name, queued: total - j.QueueS, from: total, to: total})
	}
	if len(rows) == 0 {
		rows = s.wholeRun(total)
	}
	return placed(foremost(rows, mostRows), total), total
}

func (s state) tone() tone {
	switch s {
	case queued, waiting, shaky:
		return toneWait
	case failed, expired, failing:
		return toneFail
	case running:
		return toneLive
	case stopped, skipped, closed, draft, opened, unknown:
		return toneIdle
	}
	return toneWork
}

func (s state) wholeRun(total float64) []row {
	return []row{{to: total, pieces: []piece{{0, total, s.tone()}}}}
}

func foremost(rows []row, most int) []row {
	if len(rows) <= most {
		return rows
	}
	rows = slices.Clone(rows)
	slices.SortStableFunc(rows, func(a, b row) int {
		if a.failed != b.failed {
			if a.failed {
				return -1
			}
			return 1
		}
		return cmp.Compare(b.long(), a.long())
	})
	return rows[:most]
}

func placed(rows []row, total float64) []row {
	near := math.Max(1, total/72)
	slices.SortStableFunc(rows, func(a, b row) int {
		if len(rows) <= mostNamed {
			return cmp.Or(cmp.Compare(a.from, b.from), cmp.Compare(a.to, b.to))
		}
		return cmp.Or(cmp.Compare(math.Round(a.from/near), math.Round(b.from/near)), cmp.Compare(b.to, a.to))
	})
	for i := range rows {
		rows[i].lane = i
	}
	if len(rows) <= mostLanes {
		return rows
	}
	var ends []float64
	for i := range rows {
		rows[i].queued = rows[i].from
		lane := slices.IndexFunc(ends, func(end float64) bool { return end+total/200 <= rows[i].from })
		if lane < 0 {
			lane, ends = len(ends), append(ends, 0)
		}
		rows[i].lane, ends[lane] = lane, rows[i].to
	}
	if len(ends) <= mostLanes {
		return rows
	}
	return placed(foremost(rows, mostLanes), total)
}

func lanesOf(rows []row) (n int) {
	for _, r := range rows {
		n = max(n, r.lane+1)
	}
	return n
}

func stepOf(total float64) float64 {
	for _, s := range []float64{5, 10, 15, 30, 60, 120, 300, 600, 900, 1800, 3600, 7200, 14400, 21600, 43200, 86400} {
		if total/s <= steps {
			return s
		}
	}
	return total / steps
}

type field struct {
	left, top, right, bottom float64
	total                    float64
}

func (f field) at(second float64) float64 {
	return f.left + within(second/f.total, 0, 1)*(f.right-f.left)
}

func (c *canvas) timeline(f field, rows []row) {
	for s, step := 0.0, stepOf(f.total); s <= f.total; s += step {
		if x := math.Round(f.at(s)); f.right-x >= 12 {
			c.box(x, f.top, x+1, f.bottom, hairline)
		}
	}
	lanes := lanesOf(rows)
	if lanes == 0 {
		return
	}
	if lanes <= mostNamed {
		c.namedRows(f, rows)
		return
	}
	pitch := math.Min(26, (f.bottom-f.top)/float64(lanes))
	thick := math.Max(1.5, pitch*0.7)
	top := f.bottom - pitch*float64(lanes) + pitch - thick
	for _, r := range rows {
		c.row(f, r, top+pitch*float64(r.lane), thick)
	}
}

func (c *canvas) namedRows(f field, rows []row) {
	n := float64(len(rows))
	pitch := math.Min(92, (f.bottom-f.top)/n)
	size, thick := math.Min(28, pitch*0.52), math.Min(24, pitch*0.3)
	y := f.top + (f.bottom-f.top-pitch*n)/2
	for _, r := range rows {
		room := f.right - f.left - 30
		name := plain().cut(clean(r.name), size, room)
		if len(r.pieces) == 0 {
			r.from, r.pieces = r.queued, []piece{{r.queued, r.to, toneWait}}
		}
		wide, base := plain().width(name, size), y+pitch-thick-size*0.42
		x := math.Max(f.left, math.Min(f.at(r.from), f.right-22-wide))
		c.box(x, base-size*0.8, x+wide+8, base+size*0.3, ground)
		c.flush(plain(), size, x, base, soft, name)
		c.row(f, r, y+pitch-thick, thick)
		y += pitch
	}
}

func (c *canvas) row(f field, r row, y, thick float64) {
	if from, to := f.at(r.queued), f.at(r.from); to-from >= 2 {
		q := within(thick*0.2, 1, 3)
		c.box(from, y+thick/2-q/2, math.Max(from+1, to-1), y+thick/2+q/2, inks[toneWait])
	}
	for i, p := range r.pieces {
		from, to := f.at(p.from), f.at(p.to)
		last := i == len(r.pieces)-1
		if p.tone == toneFail {
			from = math.Max(f.left, math.Min(from, to-14))
			to = math.Max(to, from+14)
		} else if last {
			to = math.Max(to, from+3)
		}
		c.bar(from, y, to, y+thick, math.Min(3, thick*0.4), i == 0, last && p.tone != toneLive, inks[p.tone])
	}
}
