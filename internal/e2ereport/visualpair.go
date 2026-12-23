package e2ereport

import (
	"cmp"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const maxShared = 5 * maxMedia

var (
	nthShot      = regexp.MustCompile(` \(\d{1,3}\)$`)
	visualErrors = []struct {
		naming naming
		text   *regexp.Regexp
	}{
		{snapNames, regexp.MustCompile(`different (?:from|than) saved snapshot`)},
		{snapNames, regexp.MustCompile(compositeFolder + `[/\\]([^\n]+?)\.diff\.png`)},
		{folderNames, regexp.MustCompile(`'([^\n]{1,500})' image is different`)},
		{folderNames, regexp.MustCompile(`Image difference greater than threshold`)},
		{countedNames, regexp.MustCompile(`Image diff factor \([^)\n]{1,40}\) is bigger than maximum threshold`)},
	}
)

type verdict struct {
	failed, told bool
	visual       [namings]bool
	names        string
}

func verdictOf(a *model.E2EAttempt) verdict {
	v := verdict{failed: a.Status == model.E2EAttemptFailed, told: len(a.Errors) > 0}
	for _, e := range a.Errors {
		for _, known := range visualErrors {
			if m := known.text.FindStringSubmatch(e.Message); m != nil {
				v.visual[known.naming] = true
				if len(m) > 1 {
					v.names = path.Base(slashes(m[1]))
				}
			}
		}
	}
	return v
}

type trial struct {
	test     int
	from     *Artifact
	attempts []model.E2EAttempt
	verdicts []verdict
	sets     []*comparison
}

func (t *trial) any(is func(v verdict) bool) bool { return slices.ContainsFunc(t.verdicts, is) }

func (t *trial) failed() bool { return t.any(func(v verdict) bool { return v.failed }) }

func (t *trial) explained() bool {
	return slices.ContainsFunc(t.sets, func(c *comparison) bool { return c.has(model.E2ERoleDiff) })
}

func (t *trial) unexplained(by naming) bool {
	return !t.explained() && t.any(func(v verdict) bool { return v.failed && v.visual[by] && v.names == "" })
}

func (t *trial) silent() bool {
	return !t.explained() && t.failed() && !t.any(func(v verdict) bool { return v.failed && v.told })
}

func (t *trial) lastOf(by naming) int {
	for i, v := range slices.Backward(t.verdicts) {
		if v.failed && (!v.told || v.visual[by]) {
			return i
		}
	}
	return len(t.attempts) - 1
}

func (t *trial) spread(c *comparison) [][]piece {
	out, last := make([][]piece, len(t.attempts)), t.lastOf(c.naming)
	baseline, rest := split(c.pieces)
	for _, p := range rest {
		at := last
		if slices.ContainsFunc(rest, func(o piece) bool { return o.role == p.role && o.attempt > 1 }) {
			at = min(max(p.attempt, 1), len(out)) - 1
		}
		out[at] = append(out[at], p)
	}
	for i, pieces := range out {
		differs := slices.ContainsFunc(pieces, func(p piece) bool { return p.role == model.E2ERoleDiff })
		if out[i] = nil; differs || t.verdicts[i].visual[c.naming] && (len(pieces) > 0 || i == last) {
			out[i] = newest(append(slices.Clone(baseline), pieces...))
		}
	}
	return out
}

type titleIndex map[digest][]int

func (x titleIndex) put(title string, trial int) {
	key := stemOf(title)
	if list := x[key]; key != (digest{}) && (len(list) == 0 || list[len(list)-1] != trial) {
		x[key] = append(list, trial)
	}
}

type pairing struct {
	*merger
	trials        []trial
	bySpec        map[string][]int
	whole, ending titleIndex
	inError       titleIndex
	open          map[string][]*comparison
	taken         map[model.E2EMediaLoc]bool
	names         map[digest]bool
	effort        budget
}

func (m *merger) pairing() *pairing {
	x := &pairing{
		merger: m, bySpec: map[string][]int{}, whole: titleIndex{}, ending: titleIndex{}, inError: titleIndex{},
		open: map[string][]*comparison{}, taken: map[model.E2EMediaLoc]bool{}, names: map[digest]bool{}, effort: budget{maxEffort},
	}
	from := map[*Report]*Artifact{}
	for _, s := range m.used {
		from[s.report] = s.from
	}
	for i := range m.tests {
		h := &m.tests[i]
		for _, p := range h.parts {
			if a := from[p.report]; a != nil && p.from < p.to {
				x.add(trial{test: i, from: a, attempts: h.Attempts[p.from:p.to]}, h.Test)
			}
		}
	}
	return x
}

func (x *pairing) add(t trial, test model.E2ETest) {
	at := len(x.trials)
	for i := range t.attempts {
		v := verdictOf(&t.attempts[i])
		if t.verdicts = append(t.verdicts, v); v.failed {
			x.inError.put(v.names, at)
		}
	}
	x.trials = append(x.trials, t)
	x.bySpec[test.Spec] = append(x.bySpec[test.Spec], at)
	for outer := range test.TitlePath {
		index, title := x.ending, strings.Join(test.TitlePath[outer:], " ")
		if outer == 0 {
			index = x.whole
		}
		index.put(title, at)
		index.put(nthShot.ReplaceAllString(title, ""), at)
	}
}

func (x *pairing) spec(trial int) string { return x.tests[x.trials[trial].test].Test.Spec }

func (x *pairing) near(list []int, c *comparison) []int {
	if !x.effort.take(len(list)) {
		return nil
	}
	var by [3][]int
	for _, i := range list {
		far := 2
		switch from := x.trials[i].from; {
		case from == c.from:
			far = 0
		case from.Attempt == c.from.Attempt:
			far = 1
		}
		by[far] = append(by[far], i)
	}
	for _, list := range by {
		if len(list) > 0 {
			return list
		}
	}
	return nil
}

func (x *pairing) known(index titleIndex, title string, c *comparison) []int {
	list := index[stemOf(title)]
	if len(c.specs) > 0 {
		if !x.effort.take(len(list) * len(c.specs)) {
			return nil
		}
		list = slices.DeleteFunc(slices.Clone(list), func(i int) bool { return !slices.Contains(c.specs, x.spec(i)) })
	}
	return x.near(list, c)
}

func (x *pairing) inSpecs(c *comparison) []int {
	var all []int
	if len(c.specs) == 0 {
		for i := range x.trials {
			all = append(all, i)
		}
	}
	for _, spec := range c.specs {
		all = append(all, x.bySpec[spec]...)
	}
	return x.near(all, c)
}

func (x *pairing) which(list []int, is func(t *trial) bool) (out []int) {
	for _, i := range list {
		if is(&x.trials[i]) {
			out = append(out, i)
		}
	}
	return out
}

func (x *pairing) titled(c *comparison, is func(t *trial) bool) []int {
	for _, index := range []titleIndex{x.whole, x.ending} {
		for _, title := range []string{c.title, nthShot.ReplaceAllString(c.title, ""), c.name} {
			if who := x.which(x.known(index, title, c), is); len(who) > 0 {
				return who
			}
		}
	}
	return nil
}

func (x *pairing) pair(sets []*comparison) {
	left := map[string][]*comparison{}
	for _, c := range sets {
		x.names[stemOf(c.title)], x.names[stemOf(c.file)] = true, true
		who := x.known(x.inError, c.title, c)
		if len(who) == 0 {
			who = x.titled(c, (*trial).failed)
		}
		if len(who) == 0 && c.has(model.E2ERoleDiff) {
			left[c.place] = append(left[c.place], c)
		}
		x.give(who, len(who) == 1, c)
	}
	for _, place := range sortedKeys(left) {
		x.eliminate(left[place])
	}
}

func (x *pairing) eliminate(sets []*comparison) {
	all := x.inSpecs(sets[0])
	seen := x.which(all, func(t *trial) bool { return t.unexplained(sets[0].naming) })
	silent := x.which(all, (*trial).silent)
	if len(seen) == 1 && (len(silent) == 0 || len(sets) == 1) {
		x.give(seen, true, sets...)
		return
	}
	for _, c := range sets {
		who := x.titled(c, func(*trial) bool { return true })
		switch {
		case len(seen) == 0 && len(who) == 1:
			x.give(who, true, c)
		case len(c.specs) == 0:
			x.give(seen, false, c)
		default:
			x.give(slices.Concat(seen, silent), false, c)
		}
	}
}

func (x *pairing) give(who []int, sure bool, sets ...*comparison) {
	for _, i := range who {
		t := &x.trials[i]
		if sure {
			t.sets = append(t.sets, sets[:min(len(sets), max(maxShared-len(t.sets), 0))]...)
			continue
		}
		key := SpecKey(x.tests[t.test].Test.Project, x.tests[t.test].Test.Spec)
		for _, c := range sets {
			if c.rank() > 0 && len(x.open[key]) < maxShared && !slices.Contains(x.open[key], c) {
				x.open[key] = append(x.open[key], c)
			}
		}
	}
}

type choice struct {
	comparison
	clash bool
}

func alikePieces(a, b piece) bool { return a.role == b.role && a.entry.Size == b.entry.Size }

func choose(sets []*comparison, own *Artifact) (out []choice) {
	value := func(c *comparison) int {
		if c.from == own {
			return 2*c.rank() + 1
		}
		return 2 * c.rank()
	}
	sets = slices.Clone(sets)
	slices.SortStableFunc(sets, func(a, b *comparison) int { return cmp.Compare(value(b), value(a)) })
	for _, c := range sets {
		i := slices.IndexFunc(out, func(o choice) bool { return o.name == c.name })
		if i < 0 {
			out = append(out, choice{comparison: *c})
			continue
		}
		held := &out[i]
		more := slices.DeleteFunc(slices.Clone(c.pieces), func(p piece) bool { return c.from != held.from || held.has(p.role) })
		if len(more) == 0 && value(c) == value(&held.comparison) && !slices.EqualFunc(held.pieces, c.pieces, alikePieces) {
			held.clash = true
		}
		held.pieces = slices.Concat(held.pieces, more)
	}
	return out
}

func (x *pairing) media(c *choice, pieces []piece, owner string) (out []model.E2EMedia) {
	for _, p := range pieces {
		at := model.E2EMediaLoc{ArtifactID: c.from.ID, ArtifactSize: c.from.Size, Entry: p.entry.Name}
		md := newMedia("", "", p.entry.Name, false)
		if md.Group, md.Role, md.Composite = line(c.name), p.role, p.composite; c.clash {
			md.Reason = model.E2EMediaAmbiguous
		} else {
			md.Available, md.SizeBytes, md.Loc = true, p.entry.Size, at
		}
		x.taken[at] = true
		out = append(out, x.resolve([]model.E2EMedia{md}, c.from, owner+"\x00"+md.Group+"\x00"+md.Role)...)
	}
	return out
}

func (x *pairing) attached(t *trial) [][]model.E2EMedia {
	out := make([][]model.E2EMedia, len(t.attempts))
	for _, c := range choose(t.sets, t.from) {
		for i, pieces := range t.spread(&c.comparison) {
			if a := &t.attempts[i]; len(out[i])+len(pieces) > maxMedia {
				x.note(model.SkipTruncated, a.Shard)
			} else {
				out[i] = append(out[i], x.media(&c, pieces, ownerOf(x.tests[t.test].Test.ID, a))...)
			}
		}
	}
	return out
}

func (x *pairing) shared() map[string][]model.E2EMedia {
	out := map[string][]model.E2EMedia{}
	for _, key := range sortedKeys(x.open) {
		for _, c := range choose(x.open[key], nil) {
			if pieces := newest(c.pieces); len(out[key])+len(pieces) <= maxShared {
				out[key] = append(out[key], x.media(&c, pieces, "spec\x00"+key)...)
			}
		}
	}
	return out
}

func (x *pairing) plain(list []model.E2EMedia) []model.E2EMedia {
	return slices.DeleteFunc(list, func(md model.E2EMedia) bool {
		moved := md.Reason == model.E2EMediaMissing && x.names[testShot(md.Name).stem]
		return md.Role == "" && (moved || md.Available && x.taken[md.Loc])
	})
}

func (m *merger) compare(artifacts []*Artifact) {
	names := m.specNames()
	var found [][]*comparison
	for _, a := range artifacts {
		if sets := names.comparisons(a); len(sets) > 0 {
			found = append(found, sets)
		}
	}
	if len(found) == 0 {
		return
	}
	x := m.pairing()
	for _, sets := range found {
		x.pair(sets)
	}
	added := make([][][]model.E2EMedia, len(x.trials))
	for i := range x.trials {
		added[i] = x.attached(&x.trials[i])
	}
	shared := x.shared()
	for i, t := range x.trials {
		test := &x.tests[t.test].Test
		for j := range t.attempts {
			a := &t.attempts[j]
			count, seen := len(a.Media), pictures(a.Media)
			a.Media = append(x.plain(a.Media), added[i][j]...)
			test.MediaCount += len(a.Media) - count
			test.Pictures += pictures(a.Media) - seen
		}
	}
	for key, list := range m.media {
		if list = x.plain(list); len(list) == 0 {
			delete(m.media, key)
		} else {
			m.media[key] = list
		}
	}
	for key, list := range shared {
		m.media[key] = append(m.media[key], list...)
	}
}
