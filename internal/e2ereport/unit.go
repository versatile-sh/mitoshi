package e2ereport

import (
	"cmp"
	"crypto/sha256"
	"encoding/binary"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	maxUnits     = 50000
	moreFailed   = maxUnits / 10
	maxUnitsKept = 36 << 20

	sizeLight  = 340
	forFailed  = 8
	noSuiteRan = "(suite failed to run)"
)

type unitTry struct {
	fault rawError
	took  *int64
}

type unitCase struct {
	spec, project string
	titles, tags  []string
	line          int
	status        string
	took          *int64
	faults        []rawError
	media         []rawMedia
	before        []unitTry
	untold        int
}

type clock struct{ from, to time.Time }

func (c *clock) add(start time.Time, took time.Duration) {
	if start.IsZero() || took < 0 {
		return
	}
	if c.from.IsZero() || start.Before(c.from) {
		c.from = start
	}
	if end := start.Add(took); end.After(c.to) {
		c.to = end
	}
}

type unit struct {
	out    *Report
	room   *room
	index  map[digest]int
	given  map[digest]int
	form   []byte
	specs  map[string]string
	clocks map[string]*clock
	whole  clock
	reruns bool
	apart  bool
	raw    bool
}

func newUnit(out *Report, m *room) *unit {
	return &unit{out: out, room: m, index: map[digest]int{}, given: map[digest]int{}, specs: map[string]string{}, clocks: map[string]*clock{}}
}

func (u *unit) within(use func(*room)) {
	own := room{limit: int64(maxUnitsKept / u.room.part), kept: u.room.kept, part: u.room.part}
	use(&own)
	u.room.kept = own.kept
}

func (u *unit) take(n int, reserve int64) (ok bool) {
	u.within(func(m *room) { ok = m.take(n, reserve) })
	return ok
}

func quiet(status string) bool {
	return status == model.E2EAttemptPassed || status == model.E2EAttemptSkipped
}

func (r *Report) admits(m *room, status string, held int) bool {
	if held < m.units() || !quiet(status) && held < m.units()+moreFailed/m.part {
		return true
	}
	r.note(model.SkipTruncated, 1)
	return false
}

func (u *unit) spec(raw string) (string, bool) {
	s, ok := u.specs[raw]
	if ok {
		return s, true
	}
	if s = line(raw); !u.take(sizeSpec+2*textSize(s), forTests) {
		u.out.note(model.SkipTruncated, 1)
		return "", false
	}
	u.specs[strings.Clone(raw)] = s
	return s, true
}

func (u *unit) asGiven(c unitCase) digest {
	u.form = u.form[:0]
	for _, part := range slices.Concat([]string{c.project, c.spec}, c.titles) {
		u.form = append(binary.AppendUvarint(u.form, uint64(len(part))), part...)
	}
	sum := sha256.Sum256(u.form)
	return digest(sum[:16])
}

func (u *unit) add(c unitCase) {
	spec, ok := u.spec(c.spec)
	if !ok {
		return
	}
	light := len(c.before)+len(c.faults)+len(c.media) == 0 && quiet(c.status)
	var titles, tags []string
	var project string
	var key digest
	given := u.asGiven(c)
	at, seen := u.given[given]
	if !seen {
		titles, project, tags = titlesOf(c.titles), line(c.project), tagsOf(c.tags)
		key = digestOf(append([]string{project, spec}, titles...)...)
		at, seen = u.index[key]
	}
	if !seen && !u.out.admits(u.room, c.status, len(u.out.Tests)) {
		return
	}
	size, reserve := 0, int64(forFailed)
	if !seen {
		size = sizeLight + textSize(titles...) + textSize(tags...)
	}
	if !light || seen {
		size, reserve = size+(len(c.before)+1)*sizeAttempt, forTests
	}
	if !u.take(size, reserve) {
		u.out.note(model.SkipTruncated, 1)
		return
	}
	if !seen {
		at = len(u.out.Tests)
		u.index[key], u.given[given] = at, at
		u.out.Tests = append(u.out.Tests, model.E2ETestRecord{Test: model.E2ETest{
			Spec: spec, Project: project, TitlePath: titles, Tags: tags, Line: max(c.line, 0), Expected: model.E2EAttemptPassed,
		}})
	}
	rec := &u.out.Tests[at]
	if light && !seen {
		rec.Test.Outcome, rec.Test.DurationMS = model.E2EOutcome(c.status), c.took
		if c.status == model.E2EAttemptSkipped {
			rec.Test.Expected = model.E2EAttemptSkipped
		}
		return
	}
	u.attempt(rec, c, seen)
}

func (u *unit) attempt(rec *model.E2ETestRecord, c unitCase, seen bool) {
	retry, repeat := 0, 0
	if seen {
		rec.Attempts = rec.Tries()
		last := rec.Attempts[len(rec.Attempts)-1]
		if retry, repeat = last.Retry+1, last.Repeat; u.apart || quiet(last.Status) {
			retry, repeat = 0, last.Repeat+1
		}
	}
	if len(rec.Attempts)+len(c.before)+1 > 2*maxAttempts {
		u.out.note(model.SkipTruncated, 1)
		if unexpected(c.status, model.E2EAttemptPassed) {
			rec.Test.Outcome, rec.Test.Expected = model.E2EFailed, model.E2EAttemptPassed
		}
		return
	}
	for i, try := range c.before {
		a := model.E2EAttempt{Retry: retry + i, Repeat: repeat, Status: model.E2EAttemptFailed, DurationMS: try.took}
		u.settle(&a, details{errors: faults(try.fault)}, rec.Test.Spec)
		rec.Attempts = append(rec.Attempts, a)
	}
	a := model.E2EAttempt{Retry: retry + len(c.before) + c.untold, Repeat: repeat, Status: c.status, DurationMS: c.took}
	u.settle(&a, details{errors: c.faults, media: c.media}, rec.Test.Spec)
	rec.Attempts = append(rec.Attempts, a)
	u.reruns = u.reruns || a.Retry > 0
	rec.Test.Line = cmp.Or(rec.Test.Line, max(c.line, 0))
	rec.Test.Outcome, rec.Test.Expected = repeated(rec.Attempts)
}

func retried(rec *model.E2ETestRecord, next model.E2ETestRecord) {
	rec.Attempts = rec.Tries()
	for i := range rec.Attempts {
		rec.Attempts[i].Status = model.E2EAttemptFailed
	}
	for _, a := range next.Tries() {
		a.Retry = len(rec.Attempts)
		rec.Attempts = append(rec.Attempts, a)
	}
	rec.Test.Outcome, rec.Test.Expected = repeated(rec.Attempts)
}

func faults(e rawError) []rawError {
	if e.message == "" && e.stack == "" {
		return nil
	}
	return []rawError{e}
}

func (u *unit) settle(a *model.E2EAttempt, got details, spec string) {
	for i := range got.errors {
		got.errors[i] = u.out.explain(got.errors[i], spec)
	}
	u.within(func(m *room) { u.out.settle(m, a, got) })
	a.Errors, a.Steps, a.Media = orEmpty(a.Errors), orEmpty(a.Steps), orEmpty(a.Media)
}

func repeated(attempts []model.E2EAttempt) (out model.E2EOutcome, expected string) {
	for from := 0; from < len(attempts); {
		to := from + 1
		for to < len(attempts) && attempts[to].Repeat == attempts[from].Repeat {
			to++
		}
		want := model.E2EAttemptPassed
		if attempts[to-1].Status == model.E2EAttemptSkipped {
			want = model.E2EAttemptSkipped
		}
		if got := outcomeOf(attempts[from:to], want); out == "" || worse(out, got) != out {
			out, expected = got, want
		}
		from = to
	}
	return out, expected
}

func (u *unit) ran(project, spec string, start time.Time, took time.Duration) {
	if start.IsZero() {
		return
	}
	u.whole.add(start, took)
	spec, ok := u.spec(spec)
	if !ok {
		return
	}
	key := SpecKey(line(project), spec)
	if u.clocks[key] == nil {
		if len(u.clocks) >= u.room.units() {
			return
		}
		u.clocks[key] = &clock{}
	}
	u.clocks[key].add(start, took)
}

func (u *unit) finish(lacks ...string) {
	r, names := u.out, u.names()
	for _, key := range sortedKeys(u.clocks) {
		if c := u.clocks[key]; !c.to.IsZero() {
			if r.SpecTimes == nil {
				r.SpecTimes = map[string]SpecTime{}
			}
			project, spec, _ := strings.Cut(key, "\x00")
			r.SpecTimes[SpecKey(project, names[spec])] = SpecTime{StartedAt: ptr(c.from), DurationMS: c.to.Sub(c.from).Milliseconds()}
		}
	}
	if r.StartedAt == nil && !u.whole.to.IsZero() {
		r.StartedAt, r.DurationMS = ptr(u.whole.from), ptr(u.whole.to.Sub(u.whole.from).Milliseconds())
	}
	project, media := false, false
	for i := range r.Tests {
		t := &r.Tests[i]
		t.Test.Spec = names[t.Test.Spec]
		project = project || t.Test.Project != ""
		media = media || slices.ContainsFunc(t.Attempts, func(a model.E2EAttempt) bool { return len(a.Media) > 0 })
	}
	r.Unavailable = append(r.Unavailable, model.E2ELacksSteps, model.E2ELacksStepTimes, model.E2ELacksWorkers, model.E2ELacksNotRun)
	r.Unavailable = append(r.Unavailable, lacks...)
	for fact, missing := range map[string]bool{
		model.E2ELacksProjects: !project, model.E2ELacksMedia: !media, model.E2ELacksShards: r.Shard == 0,
		model.E2ELacksRunStatus: r.Status == "", model.E2ELacksStartTimes: len(r.SpecTimes) == 0, model.E2ELacksAttempts: !u.reruns && !u.raw,
	} {
		if missing {
			r.Unavailable = append(r.Unavailable, fact)
		}
	}
	slices.Sort(r.Unavailable)
	r.Unavailable = slices.Compact(r.Unavailable)
	for i := range r.Tests {
		r.seal(&r.Tests[i])
	}
}

func (u *unit) names() map[string]string {
	all := slices.Collect(maps.Values(u.specs))
	names := make(map[string]string, len(all))
	root := rootOf(all)
	for _, s := range all {
		names[s] = s
		if p := slashes(s); isAbsolute(p) && looksLikeFile(p) {
			names[s] = strings.TrimPrefix(strings.TrimPrefix(p, workspaceOf(p)), root)
		}
	}
	return names
}

func workspaceOf(p string) string {
	if strings.HasPrefix(p, "/github/workspace/") {
		return "/github/workspace/"
	}
	parts := strings.Split(p, "/")
	for i := 2; i < len(parts)-1; i++ {
		if parts[i] == "" || parts[i] != parts[i-1] {
			continue
		}
		switch parts[i-2] {
		case "work", "_work", "__w", "a":
			return strings.Join(parts[:i+1], "/") + "/"
		}
	}
	return ""
}

func rootOf(files []string) string {
	var common []string
	found := false
	for _, f := range files {
		f = slashes(f)
		if !isAbsolute(f) || !looksLikeFile(f) || workspaceOf(f) != "" {
			continue
		}
		dirs := strings.Split(f, "/")
		dirs = dirs[:len(dirs)-1]
		if !found {
			common, found = dirs, true
			continue
		}
		n := 0
		for n < len(common) && n < len(dirs) && common[n] == dirs[n] {
			n++
		}
		common = common[:n]
	}
	if len(common) == 0 {
		return ""
	}
	return strings.Join(common, "/") + "/"
}

func milliseconds(seconds string) *int64 {
	v, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(seconds), ",", ""), 64)
	if err != nil {
		return nil
	}
	return ptr(millis(v * 1000))
}

func duration(ms *int64) time.Duration { return time.Duration(known(ms)) * time.Millisecond }

func timeOf(s string) time.Time {
	s = strings.TrimSpace(s)
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999", "2006-01-02 15:04:05.999999999", "2006-01-02T15:04:05.999999999Z0700"} {
		if t, err := time.Parse(layout, s); err == nil && t.Year() > 2000 && t.Year() < 2200 {
			return t.UTC()
		}
	}
	return time.Time{}
}
