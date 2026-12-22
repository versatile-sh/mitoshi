package uicover

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/a11y"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const maxFrom = 20

// Build returns the coverage of everything that was added, nil when there was nothing.
func (b *Builder) Build() *model.UICoverage {
	out := b.Part()
	if out == nil {
		return nil
	}
	in := map[string]int{}
	for _, v := range out.Views {
		for _, c := range v.Controls {
			if isFrame(c.In) || c.Role == "tab" {
				in[keyOf(c)]++
			}
		}
	}
	shared := map[string]int{}
	out.Shared = []model.UIControl{}
	for i := range out.Views {
		v := &out.Views[i]
		own := []model.UIControl{}
		v.Shared = []model.UIShared{}
		for _, c := range v.Controls {
			key := keyOf(c)
			c.Tests, c.Places = append([]int{}, c.Tests...), append([]model.UIPlace{}, c.Places...)
			if in[key] < 2 {
				c.ID = idOf(v.View, key)
				own = append(own, c)
				continue
			}
			at, seen := shared[key]
			if !seen {
				at = len(out.Shared)
				shared[key] = at
				c.ID = idOf("", key)
				out.Shared = append(out.Shared, c)
				out.Shared[at].Places = []model.UIPlace{}
			}
			out.Shared[at] = join(out.Shared[at], c)
			v.Shared = append(v.Shared, model.UIShared{Control: at, Places: c.Places})
		}
		v.Controls, v.Tests = own, append([]int{}, v.Tests...)
	}
	if s := out.Shards; s != nil {
		s.Missing = []int{}
		for i := range s.Total {
			if !slices.Contains(s.Reported, i+1) {
				s.Missing = append(s.Missing, i+1)
			}
		}
	}
	slices.Sort(out.Tools)
	slices.SortFunc(out.Views, func(a, b model.UIView) int { return cmp.Compare(a.View, b.View) })
	out.Unopened = unopened(out)
	return out
}

func join(a, b model.UIControl) model.UIControl {
	a.Count, a.Off = max(a.Count, b.Count), a.Off && b.Off
	for _, t := range b.Tests {
		a.Tests = addTo(a.Tests, t)
	}
	return a
}

func idOf(view, key string) string {
	sum := sha256.Sum256([]byte(view + "\x01" + key))
	return hex.EncodeToString(sum[:8])
}

func unopened(c *model.UICoverage) []model.UIUnopened {
	opened := map[string]bool{}
	for _, v := range c.Views {
		opened[v.View] = true
	}
	from := map[string][]string{}
	add := func(to, view string) {
		if to == "" || opened[to] || document.MatchString(to) {
			return
		}
		if list := from[to]; len(list) < maxFrom && !slices.Contains(list, view) {
			from[to] = append(list, view)
		}
	}
	for _, v := range c.Views {
		for _, own := range v.Controls {
			add(own.To, v.View)
		}
		for _, s := range v.Shared {
			add(c.Shared[s.Control].To, v.View)
		}
	}
	out := make([]model.UIUnopened, 0, len(from))
	for to, views := range from {
		out = append(out, model.UIUnopened{View: to, From: views})
	}
	slices.SortFunc(out, func(a, b model.UIUnopened) int { return cmp.Compare(a.View, b.View) })
	return out
}

// Report joins what the artifacts of a run held and points each accessibility problem at the control it is about.
func Report(parts []*Artifact) model.UIReport {
	b, notes := NewBuilder(), []model.CoverageNote{}
	var checks []a11y.Check
	sources := []string{}
	for _, p := range parts {
		b.Merge(p.Coverage)
		checks = append(checks, p.Checks...)
		if (p.Coverage != nil || len(p.Checks) > 0) && !slices.Contains(sources, p.Name) {
			sources = append(sources, p.Name)
		}
		for _, n := range p.Notes {
			n.Artifact = p.Name
			notes = append(notes, n)
		}
	}
	slices.Sort(sources)
	out := model.UIReport{Coverage: b.Build(), Sources: sources}
	var views []string
	if out.Coverage != nil {
		for _, v := range out.Coverage.Views {
			views = append(views, v.View)
		}
	}
	cut := 0
	for i, c := range checks {
		checks[i].View = viewAt(views, c.Host, c.View)
	}
	out.Access, cut = a11y.Join(checks)
	b.note(model.SkipTruncated, cut)
	out.Notes = append(notes, b.Notes...)
	point(out.Coverage, out.Access)
	return out
}

func point(c *model.UICoverage, scan *model.A11yScan) {
	if c == nil || scan == nil {
		return
	}
	place := map[string]int{}
	for i, v := range c.Views {
		place[v.View] = i
	}
	for i := range scan.Problems {
		p := &scan.Problems[i]
		n, ok := place[p.View]
		if !ok || p.Role == "" {
			continue
		}
		best := 0
		see := func(o model.UIControl) {
			if score := matches(o, *p); score > best {
				best, p.Control = score, o.ID
			}
		}
		for _, o := range c.Views[n].Controls {
			see(o)
		}
		for _, s := range c.Views[n].Shared {
			see(c.Shared[s.Control])
		}
	}
}

func matches(c model.UIControl, p model.A11yProblem) int {
	switch {
	case c.Role != p.Role:
		return 0
	case p.Name != "" && c.Name == p.Name:
		return 3
	case p.Name != "":
		before, after, folded := strings.Cut(c.Name, "…")
		if folded && len(p.Name) > len(before)+len(after) && strings.HasPrefix(p.Name, before) && strings.HasSuffix(p.Name, after) {
			return 2
		}
	case c.Name == "" && c.Selector != "" && p.Selector != "" && (c.Selector == p.Selector || strings.HasSuffix(c.Selector, " > "+p.Selector)):
		return 1
	}
	return 0
}

// Weight estimates the memory a report takes, in bytes.
func Weight(r *model.UIReport) int {
	if r == nil {
		return sizeView
	}
	n := sizeView
	controls := func(list []model.UIControl) {
		for _, c := range list {
			n += sizeControl + len(c.Name) + len(c.To) + len(c.Selector) + sizeRef*len(c.Tests) + sizePlace*len(c.Places)
		}
	}
	tests := func(list []model.UITest) {
		for _, t := range list {
			n += sizeTest + len(t.Spec) + len(strings.Join(t.TitlePath, ""))
		}
	}
	if c := r.Coverage; c != nil {
		tests(c.Tests)
		controls(c.Shared)
		for _, v := range c.Views {
			n += sizeView + sizeRef*(len(v.Tests)+len(v.Shared))
			for _, s := range v.Shared {
				n += sizePlace * len(s.Places)
			}
			controls(v.Controls)
		}
	}
	if s := r.Access; s != nil {
		tests(s.Tests)
		n += sizeControl * (len(s.Rules) + len(s.Checks))
		for _, p := range s.Problems {
			n += sizeControl + len(p.Name) + len(p.Selector) + len(p.Message) + sizeRef*len(p.Tests)
		}
	}
	return n
}
