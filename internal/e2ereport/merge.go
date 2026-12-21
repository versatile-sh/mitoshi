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
)

const maxRunSteps = 100000

var richness = map[string]int{
	model.E2ESourcePlaywrightBlob: 4, model.E2ESourcePlaywrightJSON: 3, model.E2ESourceCypress: 2, model.E2ESourceJUnit: 1,
}

// rank orders the reports that may hold the same test; of two files with Cypress results the one that names its shard wins.
func (r *Report) rank() int {
	n := 2 * richness[r.Source]
	if r.Source == model.E2ESourceCypress && r.Shard > 0 {
		n++
	}
	return n
}

func sortedKeys[V any](m map[string]V) []string { return slices.Sorted(maps.Keys(m)) }

type source struct {
	report *Report
	from   *Artifact
}

// Build merges the reports of one run attempt into one record per tool. A test found in several formats counts once, from the richest;
// one that several machines ran is marked as a duplicate and takes its worst result, which is not flakiness.
func Build(runKey string, artifacts []*Artifact) ([]model.E2ERunRecord, []model.CoverageNote) {
	var notes []model.CoverageNote
	byTool := map[string][]source{}
	for _, a := range artifacts {
		for _, n := range a.Notes {
			n.Artifact = a.Name
			notes = append(notes, n)
		}
		for _, r := range a.Reports {
			byTool[r.Framework] = append(byTool[r.Framework], source{r, a})
		}
	}
	files := indexFiles(artifacts)
	out := []model.E2ERunRecord{}
	for _, tool := range sortedKeys(byTool) {
		list := byTool[tool]
		slices.SortStableFunc(list, func(a, b source) int { return cmp.Compare(b.report.rank(), a.report.rank()) })
		m := merger{runKey: runKey, files: files, index: map[string]int{}, loose: map[string][]int{}, media: map[string][]model.E2EMedia{}}
		for _, s := range list {
			m.add(s)
		}
		rec := m.finish(tool)
		notes = append(notes, m.notes...)
		out = append(out, rec)
	}
	return out, notes
}

type held struct {
	model.E2ETestRecord
	from *Report
}

type merger struct {
	runKey string
	files  fileIndex
	tests  []held
	index  map[string]int
	loose  map[string][]int
	media  map[string][]model.E2EMedia
	used   []*Report
	notes  []model.CoverageNote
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

func looseKey(t model.E2ETest) string { return t.Spec + "\x00" + strings.Join(t.TitlePath, " ") }

// covered reports whether a richer format already gave this test; a report without projects matches the test under any project.
func (m *merger) covered(t model.E2ETest, r *Report) bool {
	for _, i := range m.loose[looseKey(t)] {
		h := &m.tests[i]
		if h.from.rank() > r.rank() && (h.Test.Project == t.Project || t.Project == "") {
			return true
		}
	}
	return false
}

func (m *merger) add(s source) {
	r, used := s.report, len(s.report.Tests) == 0
	for _, t := range r.Tests {
		if m.covered(t.Test, r) {
			continue
		}
		used = true
		t.Attempts = slices.Clone(t.Attempts)
		for i := range t.Attempts {
			a := &t.Attempts[i]
			a.Media = m.resolve(a.Media, s.from, t.Test.ID+"\x00"+strconv.Itoa(a.Repeat)+"\x00"+strconv.Itoa(a.Retry))
		}
		i, seen := m.index[t.Test.ID]
		if !seen {
			m.index[t.Test.ID] = len(m.tests)
			m.loose[looseKey(t.Test)] = append(m.loose[looseKey(t.Test)], len(m.tests))
			m.tests = append(m.tests, held{t, r})
			continue
		}
		m.join(i, t, r)
	}
	if !used {
		return
	}
	m.used = append(m.used, r)
	for _, key := range sortedKeys(r.SpecMedia) {
		m.media[key] = append(m.media[key], m.resolve(r.SpecMedia[key], s.from, "spec\x00"+key)...)
	}
}

func (m *merger) join(i int, t model.E2ETestRecord, r *Report) {
	h := &m.tests[i]
	if h.from != r && !h.Test.Duplicate {
		h.Test.Duplicate = true
		m.note(model.SkipDuplicateTest, 0)
	}
	h.Test.Outcome = worse(h.Test.Outcome, t.Test.Outcome)
	h.Test.FlakyReasons = nil
	if h.Test.Outcome == model.E2EFlaky {
		h.Test.FlakyReasons = []string{model.E2EFlakyRetry}
	}
	h.Test.DurationMS += t.Test.DurationMS
	h.Test.MediaCount += t.Test.MediaCount
	if h.Test.Retries == nil || t.Test.Retries == nil {
		h.Test.Retries = nil
	} else {
		h.Test.Retries = ptr(max(*h.Test.Retries, *t.Test.Retries))
	}
	for _, s := range t.Test.Shards {
		if !slices.Contains(h.Test.Shards, s) {
			h.Test.Shards = append(slices.Clone(h.Test.Shards), s)
		}
	}
	slices.Sort(h.Test.Shards)
	if len(h.Attempts)+len(t.Attempts) <= maxAttempts*4 {
		h.Attempts = append(h.Attempts, t.Attempts...)
	} else {
		m.note(model.SkipTruncated, 0)
	}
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

// find matches the path a report wrote on its runner with an uploaded file: the longest entry that is a whole suffix of it.
// The artifact of the report wins; otherwise only one artifact may hold such a file, because two would be a guess.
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
	for i, h := range m.tests {
		records[i] = h.E2ETestRecord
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
	browsers, times := map[string]string{}, map[string]SpecTime{}
	for _, r := range m.used {
		maps.Copy(browsers, r.Browsers)
		maps.Copy(times, r.SpecTimes)
	}
	run.Totals = totals()
	projects, specs := map[string]*model.E2EProject{}, map[string]*model.E2ESpec{}
	for i := range records {
		t := &records[i].Test
		run.Tests = append(run.Tests, *t)
		addOutcome(&run.Totals, t.Outcome)
		p := projects[t.Project]
		if p == nil {
			p = &model.E2EProject{Name: t.Project, Browser: browsers[t.Project], Totals: totals()}
			projects[t.Project] = p
		}
		p.DurationMS += t.DurationMS
		addOutcome(&p.Totals, t.Outcome)
		key := SpecKey(t.Project, t.Spec)
		s := specs[key]
		if s == nil {
			s = &model.E2ESpec{Path: t.Spec, Project: t.Project, Totals: totals()}
			specs[key] = s
		}
		s.DurationMS += t.DurationMS
		addOutcome(&s.Totals, t.Outcome)
		for _, n := range t.Shards {
			if !slices.Contains(s.Shards, n) {
				s.Shards = append(s.Shards, n)
			}
		}
		for _, a := range records[i].Attempts {
			if a.StartedAt != nil && (s.StartedAt == nil || a.StartedAt.Before(*s.StartedAt)) {
				s.StartedAt = a.StartedAt
			}
		}
	}
	for _, name := range sortedKeys(projects) {
		run.Projects = append(run.Projects, *projects[name])
	}
	for _, s := range specs {
		if t, ok := times[SpecKey(s.Project, s.Path)]; ok && s.StartedAt == nil {
			s.StartedAt, s.DurationMS = t.StartedAt, t.DurationMS
		}
		slices.Sort(s.Shards)
		run.Specs = append(run.Specs, *s)
	}
	slices.SortFunc(run.Specs, func(a, b model.E2ESpec) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Project, b.Project))
	})
	run.FailureGroups = groups(records)
	return model.E2ERunRecord{Run: run, Tests: records, SpecMedia: m.media}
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

func (m *merger) facts(run *model.E2ERun) {
	shards := model.E2EShards{Reported: []int{}, Missing: []int{}}
	var from, to time.Time
	timed, status := true, true
	best := 0
	for _, r := range m.used {
		if n := richness[r.Source]*1e6 + len(r.Tests); run.Source == "" || (len(r.Tests) > 0 && n > best) {
			run.Source, best = r.Source, n
		}
		run.Version = cmp.Or(run.Version, r.Version)
		run.Errors += r.GlobalErrors
		for _, u := range r.Unavailable {
			if !slices.Contains(run.Unavailable, u) {
				run.Unavailable = append(run.Unavailable, u)
			}
		}
		status = status && r.Status != ""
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
		if r.Shard > 0 {
			shards.Total = max(shards.Total, r.Shards)
			if !slices.Contains(shards.Reported, r.Shard) {
				shards.Reported = append(shards.Reported, r.Shard)
			}
		}
	}
	slices.Sort(run.Unavailable)
	if timed && !from.IsZero() {
		run.StartedAt, run.DurationMS = &from, ptr(to.Sub(from).Milliseconds())
	}
	if shards.Total > 0 {
		slices.Sort(shards.Reported)
		for n := 1; n <= shards.Total; n++ {
			if !slices.Contains(shards.Reported, n) {
				shards.Missing = append(shards.Missing, n)
				m.note(model.SkipMissingShard, n)
			}
		}
		run.Shards = &shards
	}
	run.Status = m.status(status && len(shards.Missing) == 0)
}

// status is the worst status the reports gave; passed needs every report and every shard to have said so.
func (m *merger) status(complete bool) string {
	order := []string{model.E2EAttemptFailed, model.E2EAttemptTimedOut, model.E2EAttemptInterrupted}
	for _, want := range order {
		for _, r := range m.used {
			if r.Status == want {
				return want
			}
		}
	}
	if complete && len(m.used) > 0 {
		return model.E2EAttemptPassed
	}
	return ""
}

func groups(records []model.E2ETestRecord) []model.E2EFailureGroup {
	index := map[string]*model.E2EFailureGroup{}
	for _, t := range records {
		for _, a := range t.Attempts {
			if a.Fingerprint == "" {
				continue
			}
			g := index[a.Fingerprint]
			if g == nil {
				g = &model.E2EFailureGroup{ID: a.Fingerprint, Rule: FingerprintRule, Message: normalise(a.Errors[0].Message)}
				index[a.Fingerprint] = g
			}
			g.Count++
			if !slices.Contains(g.Tests, t.Test.ID) {
				g.Tests = append(g.Tests, t.Test.ID)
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

// Cases projects the tests of one artifact onto the plain test model, so a run without JUnit still feeds the test and flaky rankings.
// Tests known only from JUnit are left to the JUnit reader, which already gives them.
func Cases(a *Artifact) []model.TestCase {
	rich := *a
	rich.Reports = nil
	for _, r := range a.Reports {
		if r.Source != model.E2ESourceJUnit {
			rich.Reports = append(rich.Reports, r)
		}
	}
	runs, _ := Build("", []*Artifact{&rich})
	var out []model.TestCase
	for _, r := range runs {
		for _, t := range r.Run.Tests {
			c := model.TestCase{
				Suite: t.Spec, Project: t.Project, Name: strings.Join(t.TitlePath, titleSep), DurationS: float64(t.DurationMS) / 1000,
				Status: model.TestPassed, Flaky: t.Outcome == model.E2EFlaky,
			}
			switch t.Outcome {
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
