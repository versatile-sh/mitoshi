package e2ereport

import (
	"cmp"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/textx"
)

const (
	maxRunSteps = 100000
	maxSpecRuns = 200
	noReason    = "the report gives no reason"
)

var richness = map[string]int{
	model.E2ESourcePlaywrightBlob: 4, model.E2ESourcePlaywrightJSON: 3, model.E2ESourceCypress: 2, model.E2ESourceJUnit: 1,
	model.E2ESourceVTC: 4, model.E2ESourceGoJSON: 3, model.E2ESourceTRX: 3, model.E2ESourceJest: 3, model.E2ESourceLibtest: 2, model.E2ESourceTAP: 0,
}

func (r *Report) rank() int {
	n := 2 * richness[r.Source]
	if r.Whole {
		n++
	}
	return n
}

func sortedKeys[V any](m map[string]V) []string { return slices.Sorted(maps.Keys(m)) }

type source struct {
	report  *Report
	from    *Artifact
	machine string
}

func (r *Report) ranked() bool {
	switch r.Source {
	case model.E2ESourcePlaywrightBlob, model.E2ESourcePlaywrightJSON, model.E2ESourceCypress, model.E2ESourceGoJSON:
		return true
	}
	return false
}

// Browser reports whether the artifact held a report of a browser suite, which package junit reads no better than this one.
func (a *Artifact) Browser() bool {
	return slices.ContainsFunc(a.Reports, func(r *Report) bool { return !unitReport(r) })
}

// Build merges the reports of one run attempt into one record per tool. A test found in several formats counts once, from the richest;
// one that several machines ran is marked as a duplicate and takes its worst result, and what an earlier attempt ran says so.
func Build(runKey string, artifacts []*Artifact) ([]model.E2ERunRecord, []model.CoverageNote) {
	var notes []model.CoverageNote
	byTool, named := map[string][]source{}, map[string]int{}
	last := lastAttempts(artifacts)
	for _, a := range artifacts {
		named[a.Name]++
	}
	for _, a := range artifacts {
		for _, n := range a.Notes {
			n.Artifact, n.Framework = a.Name, a.tool()
			notes = append(notes, n)
		}
		name := a.Name
		if named[name] > 1 {
			name += " #" + strconv.FormatInt(a.ID, 10)
		}
		names := machines(name, a.Reports)
		for _, r := range a.Reports {
			if r.Attempt == last[r.Split] || r.Split == "" {
				byTool[r.Framework] = append(byTool[r.Framework], source{r, a, names[r]})
			}
		}
	}
	files := indexFiles(artifacts)
	out := []model.E2ERunRecord{}
	for _, tool := range sortedKeys(byTool) {
		list := byTool[tool]
		slices.SortStableFunc(list, func(a, b source) int { return cmp.Compare(b.report.rank(), a.report.rank()) })
		m := merger{
			runKey: runKey, files: files, index: map[string]int{}, best: map[string]int{}, media: map[string][]model.E2EMedia{},
			alike: newAlike(tool),
		}
		for _, s := range list {
			m.add(s)
		}
		if tool == model.E2ECypress {
			m.compare(artifacts)
		}
		rec := m.finish(tool)
		for _, n := range m.notes {
			n.Framework = tool
			notes = append(notes, n)
		}
		out = append(out, rec)
	}
	return out, notes
}

func (a *Artifact) tool() string {
	name := ""
	for _, r := range a.Reports {
		if name != "" && r.Framework != name {
			return ""
		}
		name = r.Framework
	}
	return name
}

type part struct {
	report   *Report
	from, to int
	took     *int64

	attempt int
	outcome model.E2EOutcome
	retries *int
}

type held struct {
	model.E2ETestRecord
	parts []part
}

func same[T comparable](a, b *T) bool { return a == b || (a != nil && b != nil && *a == *b) }

func sameAttempt(a, b model.E2EAttempt) bool {
	return a.Status == b.Status && a.Retry == b.Retry && a.Repeat == b.Repeat && same(a.StartedAt, b.StartedAt) && same(a.DurationMS, b.DurationMS)
}

func (h *held) has(t model.E2ETestRecord, r *Report) bool {
	return slices.ContainsFunc(h.parts, func(p part) bool {
		return p.report != r && p.report.Shard == r.Shard && p.report.Shards == r.Shards && same(p.took, t.Test.DurationMS) &&
			slices.EqualFunc(h.Attempts[p.from:p.to], t.Attempts, sameAttempt)
	})
}

func longest(parts []part) (most *int64) {
	var sum *int64
	for i, p := range parts {
		if i > 0 && p.report != parts[i-1].report {
			sum = nil
		}
		if sum = plus(sum, p.took); most == nil || known(sum) > *most {
			most = sum
		}
	}
	return most
}

type merger struct {
	runKey string
	files  fileIndex
	tests  []held
	index  map[string]int
	best   map[string]int
	media  map[string][]model.E2EMedia
	used   []source
	notes  []model.CoverageNote
	alike  *alike
}

func (m *merger) note(reason string, shard int) {
	for i, n := range m.notes {
		if n.Reason == reason && n.Shard == shard {
			m.notes[i].Count++
			return
		}
	}
	m.notes = append(m.notes, model.CoverageNote{Reason: reason, Shard: shard, Count: 1})
}

func looseKey(t model.E2ETest, project string) string {
	name := strings.ReplaceAll(strings.Join(t.TitlePath, " "), titleSep, " ")
	return hash(32, t.Spec, strings.Join(strings.Fields(name), " "), project)
}

func (m *merger) covered(t model.E2ETest, r *Report) bool {
	return m.best[looseKey(t, t.Project)] > r.rank()
}

func (m *merger) find(t model.E2ETestRecord, r *Report) (at int, seen, counted bool) {
	at, seen = m.index[t.Test.ID]
	if m.alike != nil {
		return m.alike.find(m.tests, t.Test, r, at, seen)
	}
	return at, seen, m.covered(t.Test, r) || (seen && m.tests[at].has(t, r))
}

func ownerOf(test string, a *model.E2EAttempt) string {
	return test + "\x00" + strconv.Itoa(a.Repeat) + "\x00" + strconv.Itoa(a.Retry)
}

func (m *merger) add(s source) {
	r, used := s.report, len(s.report.Tests) == 0
	if m.alike != nil && m.copied(r) {
		return
	}
	for _, t := range r.Tests {
		i, seen, counted := m.find(t, r)
		if counted {
			continue
		}
		used = true
		t.Test.FromAttempt = s.origin(t.Test.FromAttempt)
		t.Attempts = slices.Clone(t.Attempts)
		for i := range t.Attempts {
			a := &t.Attempts[i]
			a.Machine, a.FromAttempt = s.machine, t.Test.FromAttempt
			a.Media = m.resolve(a.Media, s.from, ownerOf(t.Test.ID, a))
		}
		if !seen {
			m.index[t.Test.ID] = len(m.tests)
			if m.alike != nil {
				m.alike.add(t.Test, r, len(m.tests))
			} else {
				for _, project := range []string{"", t.Test.Project} {
					key := looseKey(t.Test, project)
					m.best[key] = max(m.best[key], r.rank())
				}
			}
			m.tests = append(m.tests, held{t, []part{partFrom(r, t.Test, 0, len(t.Attempts))}})
			continue
		}
		m.join(i, t, r)
	}
	if !used {
		return
	}
	m.used = append(m.used, s)
	for _, key := range sortedKeys(r.SpecMedia) {
		m.media[key] = append(m.media[key], m.resolve(r.SpecMedia[key], s.from, "spec\x00"+key)...)
	}
}

func (m *merger) join(i int, t model.E2ETestRecord, r *Report) {
	h := &m.tests[i]
	if h.parts[0].report != r && !h.Test.Duplicate {
		h.Test.Duplicate = true
		m.note(model.SkipDuplicateTest, 0)
	}
	h.Test.Outcome = worse(h.Test.Outcome, t.Test.Outcome)
	h.Test.FlakyReasons = nil
	if h.Test.Outcome == model.E2EFlaky {
		h.Test.FlakyReasons = []string{model.E2EFlakyRetry}
	}
	h.Test.MediaCount += t.Test.MediaCount
	h.Test.Pictures += t.Test.Pictures
	h.Test.Retries = mostRetries(h.Test.Retries, t.Test.Retries)
	for _, s := range t.Test.Shards {
		if !slices.Contains(h.Test.Shards, s) {
			h.Test.Shards = append(slices.Clone(h.Test.Shards), s)
		}
	}
	slices.Sort(h.Test.Shards)
	p := partFrom(r, t.Test, len(h.Attempts), len(h.Attempts))
	if len(h.Attempts)+len(t.Attempts) <= maxAttempts*4 {
		h.Attempts = append(h.Attempts, t.Attempts...)
		p.to = len(h.Attempts)
	} else {
		m.note(model.SkipTruncated, 0)
	}
	if last := &h.parts[len(h.parts)-1]; last.report == r && len(h.parts) >= maxAttempts*4 {
		last.took, last.outcome, last.retries = plus(last.took, p.took), worse(last.outcome, p.outcome), mostRetries(last.retries, p.retries)
		return
	}
	h.parts = append(h.parts, p)
}

type fileRef struct {
	artifact *Artifact
	entry    Entry
}

type fileIndex map[string][]fileRef

func indexFiles(artifacts []*Artifact) fileIndex {
	x := fileIndex{}
	for _, a := range artifacts {
		for _, e := range a.Files {
			b := path.Base(e.Name)
			x[b] = append(x[b], fileRef{a, e})
		}
	}
	return x
}

func (x fileIndex) find(p string, own *Artifact) (fileRef, string) {
	p = "/" + strings.TrimPrefix(path.Clean(p), "/")
	var best, other []fileRef
	for _, f := range x[path.Base(p)] {
		if !strings.HasSuffix(p, "/"+f.entry.Name) {
			continue
		}
		list := &other
		if f.artifact == own {
			list = &best
		}
		switch {
		case len(*list) == 0 || len(f.entry.Name) == len((*list)[0].entry.Name):
			*list = append(*list, f)
		case len(f.entry.Name) > len((*list)[0].entry.Name):
			*list = []fileRef{f}
		}
	}
	if len(best) == 0 {
		best = other
	}
	switch len(best) {
	case 0:
		return fileRef{}, model.E2EMediaMissing
	case 1:
		return best[0], ""
	}
	return fileRef{}, model.E2EMediaAmbiguous
}

func (m *merger) resolve(in []model.E2EMedia, own *Artifact, owner string) []model.E2EMedia {
	out := make([]model.E2EMedia, len(in))
	for i, md := range in {
		from := own
		if md.Reason == "" && !md.Available {
			ref, reason := m.files.find(md.Loc.Entry, own)
			if reason != "" {
				md.Reason = reason
			} else {
				from = ref.artifact
				md.Available, md.SizeBytes = true, ref.entry.Size
				md.Loc = model.E2EMediaLoc{ArtifactID: from.ID, ArtifactSize: from.Size, Entry: ref.entry.Name}
			}
		}
		if md.Available {
			md.ExpiresAt = from.ExpiresAt
		} else {
			md.Loc = model.E2EMediaLoc{}
		}
		md.ID = hash(32, m.runKey, owner, strconv.FormatInt(own.ID, 10), strconv.Itoa(i), md.Name, md.Loc.Entry, md.Loc.Inner)
		out[i] = md
	}
	return out
}

func addOutcome(t *model.E2ETotals, o model.E2EOutcome) {
	t.Tests++
	switch o {
	case model.E2EPassed:
		t.Passed++
	case model.E2EFailed:
		t.Failed++
	case model.E2EFlaky:
		if t.Flaky != nil {
			*t.Flaky++
		} else {
			t.Passed++
		}
	case model.E2ESkipped:
		t.Skipped++
	case model.E2ENotRun:
		if t.NotRun != nil {
			*t.NotRun++
		}
	}
}

func (m *merger) finish(tool string) model.E2ERunRecord {
	records := make([]model.E2ETestRecord, len(m.tests))
	m.tellWhere()
	for i, h := range m.tests {
		records[i] = h.E2ETestRecord
		records[i].Test.DurationMS = longest(h.parts)
		records[i].Test.FromAttempt, records[i].Test.Ran = h.origin()
	}
	sortTests(records)
	m.trimSteps(records)
	run := model.E2ERun{Framework: tool, Unavailable: []string{}, Projects: []model.E2EProject{}, Specs: []model.E2ESpec{}, Tests: []model.E2ETest{}}
	m.facts(&run)
	lacks := func(fact string) bool { return slices.Contains(run.Unavailable, fact) }
	run.Limited = lacks(model.E2ELacksAttempts)
	totals := func() model.E2ETotals {
		var t model.E2ETotals
		if !lacks(model.E2ELacksAttempts) {
			t.Flaky = new(int)
		}
		if !lacks(model.E2ELacksNotRun) {
			t.NotRun = new(int)
		}
		return t
	}
	browsers, runs := map[string]string{}, m.specRuns()
	for _, s := range m.used {
		maps.Copy(browsers, s.report.Browsers)
	}
	run.Totals = totals()
	ran := totals()
	projects, specs := map[string]*model.E2EProject{}, map[string]*model.E2ESpec{}
	began := map[string]*time.Time{}
	for i := range records {
		t := &records[i].Test
		run.Tests = append(run.Tests, *t)
		addOutcome(&run.Totals, t.Outcome)
		if own, ok := t.Own(); ok {
			addOutcome(&ran, own.Outcome)
		}
		p := projects[t.Project]
		if p == nil {
			p = &model.E2EProject{Name: t.Project, Browser: browsers[t.Project], Totals: totals()}
			projects[t.Project] = p
		}
		p.DurationMS += known(t.DurationMS)
		addOutcome(&p.Totals, t.Outcome)
		key := SpecKey(t.Project, t.Spec)
		s := specs[key]
		if s == nil {
			s = &model.E2ESpec{Path: t.Spec, Project: t.Project, Totals: totals(), FromAttempt: t.FromAttempt}
			specs[key] = s
		}
		s.FromAttempt = bothFrom(s.FromAttempt, t.FromAttempt)
		s.DurationMS += known(t.DurationMS)
		addOutcome(&s.Totals, t.Outcome)
		for _, n := range t.Shards {
			if !slices.Contains(s.Shards, n) {
				s.Shards = append(s.Shards, n)
			}
		}
		for _, a := range records[i].Attempts {
			if a.FromAttempt > 0 {
				began[key] = earlier(began[key], a.StartedAt)
			} else {
				s.StartedAt = earlier(s.StartedAt, a.StartedAt)
			}
		}
	}
	m.neverStarted(specs, totals)
	for _, name := range sortedKeys(projects) {
		run.Projects = append(run.Projects, *projects[name])
	}
	for key, s := range specs {
		s.StartedAt = cmp.Or(s.StartedAt, began[key])
		if list := runs[key]; len(list) > 0 && s.StartedAt == nil {
			s.Runs = list
			for _, r := range list {
				if (r.FromAttempt > 0) != (s.FromAttempt > 0) {
					continue
				}
				if s.StartedAt == nil {
					s.StartedAt, s.DurationMS = ptr(r.StartedAt), 0
				}
				s.DurationMS = max(s.DurationMS, r.DurationMS)
			}
		}
		slices.Sort(s.Shards)
		run.Specs = append(run.Specs, *s)
	}
	slices.SortFunc(run.Specs, func(a, b model.E2ESpec) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Project, b.Project))
	})
	run.FailureGroups = groups(records)
	if run.Carried = m.carried(run, records); run.Carried != nil {
		run.Ran = &ran
	}
	return model.E2ERunRecord{Run: run, Tests: records, SpecMedia: m.media}
}

func (m *merger) neverStarted(specs map[string]*model.E2ESpec, totals func() model.E2ETotals) {
	ran := map[string]bool{}
	for _, s := range specs {
		ran[s.Path] = true
	}
	for _, s := range m.used {
		r, seen := s.report, map[string]bool{}
		for _, key := range r.NotStarted.Specs {
			if seen[key] {
				continue
			}
			seen[key] = true
			m.note(model.SkipNeverStarted, r.Shard)
			project, file, _ := strings.Cut(key, "\x00")
			spec := specs[key]
			switch {
			case spec == nil && project == "" && ran[file]:
				continue
			case spec == nil:
				spec = &model.E2ESpec{Path: file, Project: project, Totals: totals(), FromAttempt: s.origin(0), NotRunReason: cmp.Or(r.NotStarted.Reason, noReason)}
				specs[key] = spec
			case spec.NotRunReason == "":
				continue
			}
			if r.Shard > 0 && !slices.Contains(spec.Shards, r.Shard) {
				spec.Shards = append(spec.Shards, r.Shard)
			}
			spec.FromAttempt = bothFrom(spec.FromAttempt, s.origin(0))
		}
	}
}

func (m *merger) specRuns() map[string][]model.E2ESpecRun {
	out := map[string][]model.E2ESpecRun{}
	for _, s := range m.used {
		r := s.report
		if len(r.SpecTimes) == 0 {
			continue
		}
		failed := map[string]bool{}
		for _, t := range r.Tests {
			if t.Test.Outcome == model.E2EFailed {
				failed[SpecKey(t.Test.Project, t.Test.Spec)] = true
			}
		}
		for _, key := range sortedKeys(r.SpecTimes) {
			at := r.SpecTimes[key]
			run := model.E2ESpecRun{
				Machine: s.machine, Shard: r.Shard, StartedAt: *at.StartedAt, DurationMS: at.DurationMS, Failed: failed[key], FromAttempt: s.origin(at.FromAttempt),
			}
			switch {
			case slices.ContainsFunc(out[key], func(o model.E2ESpecRun) bool {
				return o.StartedAt.Equal(run.StartedAt) && o.DurationMS == run.DurationMS
			}):
			case len(out[key]) == maxSpecRuns:
				m.note(model.SkipTruncated, 0)
			default:
				out[key] = append(out[key], run)
			}
		}
	}
	for _, list := range out {
		slices.SortStableFunc(list, func(a, b model.E2ESpecRun) int { return a.StartedAt.Compare(b.StartedAt) })
	}
	return out
}

func (m *merger) trimSteps(records []model.E2ETestRecord) {
	left := maxRunSteps
	for _, failed := range []bool{true, false} {
		for i := range records {
			for j := range records[i].Attempts {
				a := &records[i].Attempts[j]
				if (a.Fingerprint != "" || unexpected(a.Status, records[i].Test.Expected)) != failed {
					continue
				}
				if left -= len(a.Steps); left < 0 {
					a.StepsCut += len(a.Steps)
					a.Steps = []model.E2EStep{}
				}
			}
		}
	}
}

func (r *Report) idle() bool {
	return len(r.Tests) == 0 && len(r.SpecMedia) == 0 && r.StartedAt == nil && r.Status == "" && r.GlobalErrors == 0
}

func (m *merger) onlyInJUnit() (tests int, failed bool) {
	for _, h := range m.tests {
		if h.parts[0].report.Source == model.E2ESourceJUnit {
			tests++
			failed = failed || h.Test.Outcome == model.E2EFailed
		}
	}
	return tests, failed
}

func (m *merger) facts(run *model.E2ERun) {
	var from, to time.Time
	timed, status := true, true
	best := 0
	plain, failed := m.onlyInJUnit()
	rich := plain < len(m.tests) && m.alike == nil
	for _, s := range m.used {
		r := s.report
		if rich && r.Source == model.E2ESourceJUnit {
			continue
		}
		if n := richness[r.Source]*1e6 + len(r.Tests); run.Source == "" || (len(r.Tests) > 0 && n > best) {
			run.Source, best = r.Source, n
		}
		run.Version = cmp.Or(run.Version, r.Version)
		if r.idle() {
			continue
		}
		run.Errors += r.GlobalErrors
		for _, u := range r.Unavailable {
			if !slices.Contains(run.Unavailable, u) {
				run.Unavailable = append(run.Unavailable, u)
			}
		}
		status = status && r.Status != ""
		if !s.ran() {
			continue
		}
		if r.StartedAt == nil || r.DurationMS == nil {
			timed = false
		} else {
			end := r.StartedAt.Add(time.Duration(*r.DurationMS) * time.Millisecond)
			if from.IsZero() || r.StartedAt.Before(from) {
				from = *r.StartedAt
			}
			if end.After(to) {
				to = end
			}
		}
	}
	slices.Sort(run.Unavailable)
	if timed && !from.IsZero() {
		run.StartedAt, run.DurationMS = &from, ptr(to.Sub(from).Milliseconds())
	}
	run.Shards = m.shards()
	run.Status = m.status(status && (run.Shards == nil || len(run.Shards.Missing) == 0))
	if !rich || plain == 0 {
		return
	}
	m.notes = append(m.notes, model.CoverageNote{Reason: model.SkipJUnitOnly, Count: plain})
	if failed && run.Status == model.E2EAttemptPassed {
		run.Status = model.E2EAttemptFailed
	}
}

type execution struct{ start, took int64 }

type tally struct {
	timed map[execution]bool
	other int
}

func (m *merger) shards() *model.E2EShards {
	totals := map[int]map[int]*tally{}
	for _, s := range m.used {
		r := s.report
		if r.Shard == 0 {
			continue
		}
		if totals[r.Shards] == nil {
			totals[r.Shards] = map[int]*tally{}
		}
		t := totals[r.Shards][r.Shard]
		if t == nil {
			t = &tally{timed: map[execution]bool{}}
			totals[r.Shards][r.Shard] = t
		}
		if r.StartedAt != nil && r.DurationMS != nil {
			t.timed[execution{r.StartedAt.UnixMilli(), *r.DurationMS}] = true
		} else {
			t.other++
		}
	}
	if len(totals) == 0 {
		return nil
	}
	reported, missing := map[int]bool{}, map[int]int{}
	for total, by := range totals {
		expected := 1
		for n, t := range by {
			reported[n] = true
			expected = max(expected, len(t.timed))
		}
		for n := 1; n <= total; n++ {
			got := 0
			if t := by[n]; t != nil {
				got = len(t.timed) + t.other
			}
			if got < expected {
				missing[n] += expected - got
			}
		}
	}
	out := &model.E2EShards{Total: slices.Max(slices.Collect(maps.Keys(totals))), Reported: orEmpty(slices.Sorted(maps.Keys(reported))), Missing: orEmpty(slices.Sorted(maps.Keys(missing)))}
	for _, n := range out.Missing {
		m.note(model.SkipMissingShard, n)
		m.notes[len(m.notes)-1].Count = missing[n]
	}
	return out
}

func (m *merger) status(complete bool) string {
	order := []string{model.E2EAttemptFailed, model.E2EAttemptTimedOut, model.E2EAttemptInterrupted}
	for _, want := range order {
		for _, s := range m.used {
			if s.report.Status == want {
				return want
			}
		}
	}
	if complete && len(m.used) > 0 {
		return model.E2EAttemptPassed
	}
	return ""
}

func once(text string) string {
	first, rest, _ := strings.Cut(text, "\n")
	if again, left, _ := strings.Cut(rest, "\n"); again == first {
		return strings.TrimSuffix(first+"\n"+left, "\n")
	}
	return text
}

func groups(records []model.E2ETestRecord) []model.E2EFailureGroup {
	index := map[string]*model.E2EFailureGroup{}
	others := 0
	for _, t := range records {
		for _, a := range slices.Backward(t.Attempts) {
			if a.Fingerprint == "" {
				continue
			}
			g := index[a.Fingerprint]
			if g == nil {
				g = &model.E2EFailureGroup{ID: a.Fingerprint, Rule: FingerprintRule}
				index[a.Fingerprint] = g
			}
			g.Count++
			g.DurationMS = plus(g.DurationMS, a.DurationMS)
			if n := len(g.Tests); n > 0 && g.Tests[n-1] == t.Test.ID {
				continue
			}
			g.Tests = append(g.Tests, t.Test.ID)
			switch text := textOf(a); {
			case g.Message == "":
				g.Message = text
			case text != g.Message && others < maxOthers:
				if g.Others == nil {
					g.Others = map[string]string{}
				}
				g.Others[t.Test.ID] = textx.Clip(text, maxOtherText)
				others++
			}
		}
	}
	out := make([]model.E2EFailureGroup, 0, len(index))
	for _, g := range index {
		out = append(out, *g)
	}
	slices.SortFunc(out, func(a, b model.E2EFailureGroup) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(a.ID, b.ID))
	})
	return out
}

// Cases projects the tests that one artifact ran onto the plain test model, so a run without JUnit still feeds the test and flaky rankings.
// The formats package junit reads are left to it unless every is set, and the tests of an earlier attempt to the artifact of that attempt.
func Cases(a *Artifact, every bool) []model.TestCase {
	rich := *a
	rich.Reports = nil
	for _, r := range a.Reports {
		if every || r.ranked() {
			rich.Reports = append(rich.Reports, r)
		}
	}
	runs, _ := Build("", []*Artifact{&rich})
	var out []model.TestCase
	for _, r := range runs {
		for _, t := range r.Run.Tests {
			own, ran := t.Own()
			if !ran {
				continue
			}
			c := model.TestCase{
				Suite: t.Spec, Project: t.Project, Name: strings.Join(t.TitlePath, titleSep), DurationS: float64(known(own.DurationMS)) / 1000,
				Status: model.TestPassed, Flaky: own.Outcome == model.E2EFlaky,
			}
			switch own.Outcome {
			case model.E2EFailed:
				c.Status = model.TestFailed
			case model.E2ESkipped, model.E2ENotRun:
				c.Status = model.TestSkipped
			}
			out = append(out, c)
		}
	}
	return out
}

const titleSep = " › "

// MergeCases joins browser cases with the plain ones of the same run and drops a plain case that a browser report already gave.
func MergeCases(browser, plain []model.TestCase) []model.TestCase {
	if len(browser) == 0 {
		return plain
	}
	flat := func(name string) string { return strings.ReplaceAll(name, titleSep, " ") }
	index := map[string][]model.TestCase{}
	for _, c := range browser {
		index[flat(c.Name)] = append(index[flat(c.Name)], c)
	}
	out := slices.Clone(browser)
	for _, c := range plain {
		name := c.Name
		if c.Project != "" {
			name = strings.TrimPrefix(name, "["+c.Project+"] ")
		}
		if !slices.ContainsFunc(index[flat(name)], func(b model.TestCase) bool {
			last := b.Name[strings.LastIndex(b.Name, titleSep)+1:]
			return (b.Suite == c.Suite && (c.Project == "" || c.Project == b.Project)) || strings.TrimPrefix(last, titleSep[1:]) == c.Suite
		}) {
			out = append(out, c)
		}
	}
	return out
}
