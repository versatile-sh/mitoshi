package e2ereport

import (
	"cmp"
	"math"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type naming int

const (
	snapNames naming = iota
	folderNames
	countedNames
	namings
)

const (
	compositeFolder = "__diff_output__"
	countedFolder   = "__image_snapshots__"
	maxEffort       = 20_000_000
)

var (
	folderRole = map[string]string{
		"base": model.E2ERoleExpected, "baseline": model.E2ERoleExpected,
		"actual": model.E2ERoleActual, "comparison": model.E2ERoleActual, "diff": model.E2ERoleDiff,
	}
	countedName = regexp.MustCompile(`^(.+)[ _]#(\d{1,4})(?:\.(actual|diff))?$`)
	namesASpec  = regexp.MustCompile(`\.[cm]?[jt]sx?$|\.(?:cy|spec|test)(?:$|-)`)
)

type piece struct {
	role      string
	attempt   int
	composite bool
	entry     Entry
}

type comparison struct {
	naming naming
	place  string
	name   string
	title  string
	file   string
	specs  []string
	pieces []piece
	from   *Artifact
}

func (c *comparison) has(role string) bool {
	return slices.ContainsFunc(c.pieces, func(p piece) bool { return p.role == role })
}

func (c *comparison) rank() int {
	switch {
	case c.has(model.E2ERoleDiff):
		return 2
	case c.has(model.E2ERoleActual):
		return 1
	}
	return 0
}

func split(pieces []piece) (baseline, rest []piece) {
	for _, p := range pieces {
		if p.role == model.E2ERoleExpected {
			baseline = append(baseline, p)
		} else {
			rest = append(rest, p)
		}
	}
	return baseline, rest
}

func newest(pieces []piece) (out []piece) {
	for _, role := range []string{model.E2ERoleExpected, model.E2ERoleActual, model.E2ERoleDiff} {
		best := piece{attempt: -1}
		for _, p := range pieces {
			if p.role == role && p.attempt > best.attempt {
				best = p
			}
		}
		if best.role != "" {
			out = append(out, best)
		}
	}
	return out
}

type reading struct {
	naming    naming
	role      string
	composite bool
	attempt   int
	root      string
	spec      string
	specs     []string
	folder    []string
	title     string
	count     string
	file      string
}

type specNames struct {
	folder map[string][]string
	file   map[string][]string
	short  map[string][]string
	inside map[string][]string
	effort budget
}

func (m *merger) specNames() *specNames {
	x := &specNames{
		folder: map[string][]string{}, file: map[string][]string{}, short: map[string][]string{}, inside: map[string][]string{}, effort: budget{maxEffort},
	}
	for i := range m.tests {
		spec := m.tests[i].Test.Spec
		if _, seen := x.folder[spec]; seen {
			continue
		}
		dir, file := path.Split(spec)
		short := strings.TrimSuffix(file, path.Ext(file))
		x.folder[spec], x.file[file], x.short[short] = segments(dir), append(x.file[file], spec), append(x.short[short], spec)
	}
	return x
}

func segments(dir string) []string {
	if dir = strings.Trim(dir, "/"); dir == "" || dir == "." {
		return nil
	}
	return strings.Split(dir, "/")
}

func endsWith(all, tail []string) bool {
	return len(tail) <= len(all) && slices.Equal(all[len(all)-len(tail):], tail)
}

func alikeAt(own, at []string) (unlike, tail int) {
	for tail < min(len(own), len(at)) && own[len(own)-1-tail] == at[len(at)-1-tail] {
		tail++
	}
	head := 0
	for head < min(len(own), len(at))-tail && own[head] == at[head] {
		head++
	}
	return len(own) - head - tail, tail
}

func (x *specNames) nearest(file string, at []string) (best []string) {
	least, most := math.MaxInt, 0
	if !x.effort.take(len(x.file[file])) {
		return nil
	}
	for _, spec := range x.file[file] {
		unlike, tail := alikeAt(x.folder[spec], at)
		switch cmp.Or(cmp.Compare(unlike, least), cmp.Compare(most, tail)) {
		case -1:
			best, least, most = []string{spec}, unlike, tail
		case 0:
			best = append(best, spec)
		}
	}
	return best
}

func (x *specNames) in(at []string) []string {
	key := strings.Join(at, "/")
	if list, seen := x.inside[key]; seen || !x.effort.take(len(x.folder)) {
		return list
	}
	var list []string
	for _, spec := range sortedKeys(x.folder) {
		if own := x.folder[spec]; endsWith(own, at) || endsWith(at, own) {
			list = append(list, spec)
		}
	}
	x.inside[key] = list
	return list
}

func (x *specNames) specAt(at []string) int {
	for i, name := range slices.Backward(at) {
		if x.file[name] != nil {
			return i
		}
	}
	return -1
}

func (x *specNames) read(file string) (r reading, ok bool) {
	dir, base := path.Split(file)
	stem, isPNG := strings.CutSuffix(base, ".png")
	at := segments(dir)
	switch {
	case !isPNG, len(file) > maxPath:
		return r, false
	case slices.Contains(at, compositeFolder), strings.HasSuffix(stem, ".snap"):
		r, ok = x.snap(at, stem)
	case slices.Contains(at, countedFolder):
		r, ok = x.counted(at, stem)
	default:
		if r, ok = x.inRoleFolder(at, stem); !ok {
			r, ok = x.counted(at, stem)
		}
	}
	if m := attemptSuffix.FindStringSubmatch(r.title); m != nil {
		r.attempt, _ = strconv.Atoi(m[1])
		r.title, r.file = strings.TrimSuffix(r.title, m[0]), strings.TrimSuffix(r.file, m[0])
	}
	return r, ok && r.title != ""
}

func (x *specNames) snap(at []string, stem string) (r reading, ok bool) {
	r.naming = snapNames
	if i := slices.Index(at, compositeFolder); i >= 0 {
		at = slices.Concat(at[:i], at[i+1:])
		r.role, r.composite, r.title = model.E2ERoleDiff, true, strings.TrimSuffix(stem, ".diff")
	} else {
		r.role, r.title = model.E2ERoleExpected, strings.TrimSuffix(stem, ".snap")
	}
	r.file = r.title
	i := x.specAt(at)
	if i < 0 {
		r.root = strings.Join(at, "/")
		return r, !slices.ContainsFunc(at, namesASpec.MatchString)
	}
	r.root, r.spec, r.specs, r.folder = strings.Join(at[:i], "/"), at[i], x.nearest(at[i], at[:i]), at[i+1:]
	return r, r.specs != nil
}

func (x *specNames) inRoleFolder(at []string, stem string) (r reading, ok bool) {
	r.naming, r.title, r.file = folderNames, stem, stem
	if spec := x.specAt(at); spec >= 0 {
		for i, folder := range at[:spec] {
			if folderRole[folder] == "" {
				continue
			}
			between := at[i+1 : spec]
			if specs := x.nearest(at[spec], between); specs != nil && endsWith(x.folder[specs[0]], between) {
				r.role, r.root, r.spec, r.specs, r.folder = folderRole[folder], strings.Join(at[:i], "/"), strings.Join(at[i+1:spec+1], "/"), specs, at[spec+1:]
				return r, true
			}
		}
		return r, false
	}
	for i, folder := range slices.Backward(at) {
		if folderRole[folder] == "" {
			continue
		}
		r.role, r.root, r.folder = folderRole[folder], strings.Join(at[:i], "/"), at[i+1:]
		for end := len(stem) - 1; end > 0 && r.specs == nil; end-- {
			if stem[end] == '-' && x.short[stem[:end]] != nil {
				r.spec, r.specs, r.title = stem[:end], x.short[stem[:end]], stem[end+1:]
			}
		}
		for _, name := range r.folder {
			if r.specs == nil {
				r.spec, r.specs = name, x.short[name]
			}
		}
		return r, r.specs != nil || !namesASpec.MatchString(stem) && !slices.ContainsFunc(r.folder, namesASpec.MatchString)
	}
	return r, false
}

func (x *specNames) counted(at []string, stem string) (r reading, ok bool) {
	m := countedName.FindStringSubmatch(stem)
	if m == nil {
		return r, false
	}
	r = reading{naming: countedNames, role: cmp.Or(m[3], model.E2ERoleExpected), root: strings.Join(at, "/"), title: m[1], count: " #" + m[2], file: m[1]}
	i := slices.Index(at, countedFolder)
	if i < 0 {
		return r, true
	}
	r.root, r.folder = strings.Join(at[:i], "/"), at[i+1:]
	if i == 0 {
		return r, true
	}
	r.specs = x.in(at[:i])
	return r, r.specs != nil
}

func (x *specNames) comparisons(a *Artifact) (out []*comparison) {
	index := map[string]*comparison{}
	for _, e := range a.Files {
		r, ok := x.read(e.Name)
		if !ok {
			continue
		}
		place := strings.Join([]string{strconv.Itoa(int(r.naming)), r.root, r.spec}, "\x00")
		name := strings.Join(append(slices.Clone(r.folder), r.title+r.count), "/")
		c := index[place+"\x00"+name]
		if c == nil {
			c = &comparison{naming: r.naming, place: place, name: name, title: r.title, file: r.file, specs: r.specs, from: a}
			index[place+"\x00"+name], out = c, append(out, c)
		}
		c.pieces = append(c.pieces, piece{r.role, r.attempt, r.composite, e})
	}
	return out
}
