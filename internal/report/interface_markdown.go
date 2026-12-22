package report

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func total(severities map[string]int) int {
	n := 0
	for _, v := range severities {
		n += v
	}
	return n
}

func (t interfaceTests) headline() string {
	var said []string
	switch c := t.cover; {
	case c.Change != nil && c.Change.Untested > 0:
		said = append(said, plural(c.Change.Untested, "new control", "new controls")+" without a test")
	case c.Change != nil && c.Change.New > 0:
		said = append(said, plural(c.Change.New, "new control", "new controls")+", each with a test")
	case c.Change != nil:
		said = append(said, "no new control")
	case c.Total != nil:
		said = append(said, fmt.Sprintf("tests used %d of %s", c.Total.Used, plural(c.Total.Controls, "control", "controls")))
	}
	switch a := t.access; {
	case a.Change != nil && a.Change.New+a.Change.Unknown > 0:
		n := a.Change.New + a.Change.Unknown
		said = append(said, plural(n, "new accessibility problem", "new accessibility problems"))
	case a.Change != nil:
		said = append(said, "no new accessibility problem")
	case a.Total != nil:
		said = append(said, plural(total(a.Total), "accessibility problem", "accessibility problems"))
	}
	return strings.Join(said, ", ")
}

func interfaceRow(b *strings.Builder, run string, c *model.UICount, problems *int) {
	controls, used, share := "n/a", "n/a", "n/a"
	if c != nil {
		controls, used, share = strconv.Itoa(c.Controls), strconv.Itoa(c.Used), percentText(rounded(percent(*c)))
	}
	fmt.Fprintf(b, "| %s | %s | %s | %s | %s |\n", run, controls, used, share, orNA(problems))
}

func (t interfaceTests) table(b *strings.Builder, runURL string) {
	b.WriteString("| Run | Controls | Used by tests | Share | Accessibility problems |\n| --- | --: | --: | --: | --: |\n")
	var problems *int
	if t.access.Total != nil {
		problems = new(total(t.access.Total))
	}
	interfaceRow(b, runLink("this run", runURL, t.cover.RunID, t.cover.RunAttempt), t.cover.Total, problems)
	name := func(base *model.UIBase) string {
		text := esc(t.branch, nameCap)
		if base.RunNumber > 0 {
			text += ", run " + strconv.Itoa(base.RunNumber)
		}
		return runLink(text, runURL, base.RunID, base.RunAttempt)
	}
	cover, access := t.cover.Base, t.access.Base
	switch {
	case cover != nil && access != nil && cover.RunID == access.RunID && cover.RunAttempt == access.RunAttempt:
		interfaceRow(b, name(cover), cover.Total, access.Problems)
	default:
		if cover != nil {
			interfaceRow(b, name(cover), cover.Total, nil)
		}
		if access != nil {
			interfaceRow(b, name(access), nil, access.Problems)
		}
	}
	b.WriteString("\n")
}

func elementName(role, name, selector string) string {
	if name == "" {
		name = selector
	}
	switch {
	case role == "":
		return code(name, testCap)
	case name == "":
		return esc(role, nameCap) + " without a name"
	}
	return esc(role, nameCap) + " " + code(name, testCap)
}

func controlLine(c model.UIControlRow) string {
	name := elementName(c.Role, c.Name, c.TestID)
	if c.Name == "" && c.TestID == "" {
		name = elementName(c.Role, "", c.Selector)
	}
	if c.View == "" {
		return name + " on " + plural(c.Views, "view", "views")
	}
	return name + " on " + code(c.View, testCap)
}

func (t interfaceTests) problemLine(p model.A11yProblemRow) string {
	text := code(p.Rule, nameCap)
	for _, r := range t.access.Rules {
		if r.ID == p.Rule && r.Tool == p.Tool && strings.HasPrefix(r.HelpURL, "https://") && !strings.ContainsAny(r.HelpURL, " ()<>\"'`\\") {
			text = "[" + text + "](" + r.HelpURL + ")"
		}
	}
	if p.Severity != "" {
		text += " (" + esc(p.Severity, nameCap) + ")"
	}
	text += ": " + elementName(p.Role, p.Name, p.Selector)
	if len(p.Places) > 0 {
		text += " on " + code(p.Places[0].View, testCap)
	}
	if more := len(p.Places) - 1; more > 0 {
		text += " and " + plural(more, "more view", "more views")
	}
	return text
}

type itemList struct {
	title string
	lines []string
	count int
}

func (l *itemList) add(text func() string) {
	if l.count++; len(l.lines) < maxTestRows {
		l.lines = append(l.lines, text())
	}
}

func (l itemList) write(b *strings.Builder, folded bool) {
	if l.count == 0 {
		return
	}
	if folded {
		fmt.Fprintf(b, "<details><summary>%s (%d)</summary>\n\n", l.title, l.count)
	} else {
		fmt.Fprintf(b, "**%s (%d)**\n\n", l.title, l.count)
	}
	for _, line := range l.lines {
		b.WriteString("- " + line + "\n")
	}
	if more := l.count - len(l.lines); more > 0 {
		fmt.Fprintf(b, "- and %d more\n", more)
	}
	b.WriteString("\n")
	if folded {
		b.WriteString("</details>\n\n")
	}
}

func (t interfaceTests) lists(b *strings.Builder) {
	untested, lost := itemList{title: "New controls without a test"}, itemList{title: "Controls that no test uses any more"}
	for _, c := range t.cover.Controls {
		switch {
		case c.State == model.UINew && c.Tests == 0:
			untested.add(func() string { return controlLine(c) })
		case c.Lost:
			lost.add(func() string { return controlLine(c) })
		}
	}
	fresh, fixed := itemList{title: "New accessibility problems"}, itemList{title: "Fixed accessibility problems"}
	for _, p := range t.access.Problems {
		if !p.Review && (p.State == model.UINew || p.State == model.UIUnknown) {
			fresh.add(func() string { return t.problemLine(p) })
		}
	}
	for _, p := range t.access.Fixed {
		fixed.add(func() string { return t.problemLine(p) })
	}
	untested.write(b, false)
	fresh.write(b, false)
	lost.write(b, true)
	fixed.write(b, true)
}

func (t interfaceTests) remarks(b *strings.Builder) {
	parts := t.missing()
	for _, gap := range t.cover.Gaps {
		switch gap {
		case model.UIGapRunning:
			parts = append(parts, gapText(gap, nil, ""))
		case model.UIGapFailed:
			parts = append(parts, "a test that failed may have stopped before it used a control")
		}
	}
	if len(parts) > 0 {
		b.WriteString("**Something may be missing:** " + strings.Join(parts, "; ") + ".\n\n")
	}
	if t.cover.Total != nil && t.cover.Change == nil {
		fmt.Fprintf(b, "Nothing to compare the controls with: %s.\n\n", t.noBase(t.cover.NoBase))
	}
	if t.access.Total != nil && t.access.Change == nil {
		fmt.Fprintf(b, "Nothing to compare the accessibility problems with: %s.\n\n", t.noBase(t.access.NoBase))
	}
	if n := t.access.Review; n > 0 {
		fmt.Fprintf(b, "The accessibility tool leaves %s for a person to judge, which no number here counts.\n\n", plural(n, "element", "elements"))
	}
}

func (t interfaceTests) section(runURL string) string {
	switch {
	case t.err != nil:
		return "### Interface: not available\n\nThe files about the interface of this run could not be read.\n\n"
	case !t.found():
		return ""
	}
	var b strings.Builder
	b.WriteString("### Interface: " + t.headline() + "\n\n")
	t.table(&b, runURL)
	t.lists(&b)
	t.remarks(&b)
	return b.String()
}
