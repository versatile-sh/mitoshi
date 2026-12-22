package e2ereport

import (
	"regexp"
	"slices"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func (d *cypressDecoder) asUnits() {
	r := d.out
	r.Framework, r.Source = splitStack(r.Tests), model.E2ESourceVTC
	r.Unavailable = slices.DeleteFunc(r.Unavailable, func(fact string) bool { return fact == model.E2ELacksRunStatus })
	r.Unavailable = append(r.Unavailable, model.E2ELacksMedia, model.E2ELacksNotRun, model.E2ELacksRunStatus, model.E2ELacksProjects)
	if !slices.ContainsFunc(d.specs, func(s ranSpec) bool { return s.start != nil }) {
		r.Unavailable = append(r.Unavailable, model.E2ELacksStartTimes)
	}
	for i := range r.Tests {
		rec := &r.Tests[i]
		rec.Test.TitlePath = titlesOf(strings.Split(strings.Join(rec.Test.TitlePath, titleSep), titleSep))
		r.driven(&rec.Test)
		for j := range rec.Attempts {
			for k := range rec.Attempts[j].Errors {
				e := &rec.Attempts[j].Errors[k]
				got := r.explain(unitFault(e.Message+"\n"+e.Stack), rec.Test.Spec)
				e.Message, e.Stack, e.File, e.Line = got.message, got.stack, slashed(got.file), got.line
			}
		}
		if len(rec.Attempts) == 1 && (rec.Test.Outcome == model.E2EPassed || rec.Test.Outcome == model.E2ESkipped) {
			rec.Test.DurationMS, rec.Attempts = rec.Attempts[0].DurationMS, nil
		}
	}
	r.joinRetries()
}

func (r *Report) driven(t *model.E2ETest) {
	if r.Framework == model.StackWebdriverIO && len(t.TitlePath) > 1 {
		t.Project, t.TitlePath[0] = webdriverProject(t.TitlePath[0], "")
	}
}

var numbered = regexp.MustCompile(`^(.*) #([2-9]|1\d)$`)

func (r *Report) joinRetries() {
	if r.Framework != model.StackWebdriverIO {
		return
	}
	first, kept := map[digest]int{}, r.Tests[:0]
	for _, rec := range r.Tests {
		last := len(rec.Test.TitlePath) - 1
		if last < 0 {
			continue
		}
		own := func(title string) digest {
			return digestOf(append(append([]string{rec.Test.Project, rec.Test.Spec}, rec.Test.TitlePath[:last]...), title)...)
		}
		if m := numbered.FindStringSubmatch(rec.Test.TitlePath[last]); m != nil {
			if at, ok := first[own(m[1])]; ok && kept[at].Test.Outcome != model.E2EPassed {
				retried(&kept[at], rec)
				continue
			}
		}
		first[own(rec.Test.TitlePath[last])] = len(kept)
		kept = append(kept, rec)
	}
	clear(r.Tests[len(kept):])
	r.Tests = kept
}

func splitStack(tests []model.E2ETestRecord) string {
	votes := map[string]int{}
	for _, t := range tests[:min(len(tests), 200)] {
		votes[specStack(t.Test.Spec, strings.Join(t.Test.TitlePath, titleSep))]++
	}
	best := model.StackJUnit
	for _, s := range sortedKeys(votes) {
		if s != model.StackJUnit && votes[s] > votes[best] || best == model.StackJUnit && s != best {
			best = s
		}
	}
	return best
}

func specStack(spec, name string) string {
	for ext, s := range byExtension {
		if strings.HasSuffix(strings.ToLower(spec), ext) {
			return s
		}
	}
	switch {
	case scriptFile.MatchString(spec) && capabilities.MatchString(name):
		return model.StackWebdriverIO
	case jvmClass.MatchString(spec), strings.HasSuffix(name, "()"):
		return model.StackJava
	case strings.Contains(name, "::"), strings.Contains(spec, "::"):
		return model.StackRust
	case dotnetClass.MatchString(spec):
		return model.StackDotnet
	}
	return model.StackJUnit
}
