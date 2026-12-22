package a11y

import (
	"cmp"
	"html"
	"regexp"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/e2ereport"
	"github.com/versatile-sh/mitoshi/internal/textx"
)

var (
	openTag    = regexp.MustCompile(`^\s*<([a-zA-Z][a-zA-Z0-9-]*)((?:\s+[^\s"'=<>` + "`" + `/]+(?:\s*=\s*(?:"[^"]*"|'[^']*'|[^\s"'=<>` + "`" + `]+))?)*)\s*/?>`)
	attribute  = regexp.MustCompile(`([^\s"'=<>` + "`" + `/]+)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>` + "`" + `]+)))?`)
	anyTag     = regexp.MustCompile(`<[^>]*>`)
	place      = regexp.MustCompile(`:nth-(?:child|of-type)\(\d+\)`)
	generated  = regexp.MustCompile(`_r_[0-9a-z]+_|\\?:r[0-9a-z]+\\?:|«r[0-9a-z]+»`)
	spaced     = regexp.MustCompile(` +([,.;:!?])`)
	number     = regexp.MustCompile(`\d+(?:[.,:/-]\d+)*`)
	inSelector = regexp.MustCompile(`\bh[1-6]\b|\d+\pL|\d+(?:[.,:/-]\d+)*`)
	mail       = regexp.MustCompile(`\S+@\S+`)
	hexWord    = regexp.MustCompile(`^[0-9a-fA-F-]{7,}$`)
	htmlCode   = regexp.MustCompile(`^WCAG2A{1,3}\.Principle\d\.Guideline\d_\d+\.(\d)_(\d+)_(\d+)\.([A-Za-z0-9,]+)`)
	criterion  = regexp.MustCompile(`^wcag(\d)(\d)(\d{1,2})$`)
	inputRoles = map[string]string{
		"button": "button", "submit": "button", "reset": "button", "image": "button", "file": "button", "color": "button", "checkbox": "checkbox",
		"radio": "radio", "range": "slider", "number": "spinbutton", "search": "searchbox", "hidden": "",
	}
	controlRoles = map[string]bool{
		"button": true, "link": true, "textbox": true, "searchbox": true, "combobox": true, "listbox": true, "tree": true, "checkbox": true, "radio": true,
		"switch": true, "slider": true, "spinbutton": true, "tab": true, "menuitem": true, "menuitemcheckbox": true, "menuitemradio": true,
	}
)

func text(s string, limit int) string { return textx.Clip(e2ereport.Line(s), limit) }

func selector(parts []string) string {
	stable := generated.ReplaceAllString(place.ReplaceAllString(strings.Join(parts, " >>> "), ""), "#")
	return text(inSelector.ReplaceAllStringFunc(stable, func(found string) string {
		if strings.Trim(found, "0123456789.,:/-") != "" {
			return found
		}
		return "#"
	}), 300)
}

func summary(s string) string {
	var out []string
	for line := range strings.Lines(s) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "Fix a") {
			out = append(out, line)
		}
	}
	return text(strings.Join(out, ". "), maxText)
}

// Name folds what changes from one run to the next out of the name of a control, as the collectors of the interface do.
func Name(s string) string {
	words := strings.Fields(mail.ReplaceAllString(s, "…"))
	for i, w := range words {
		if hexWord.MatchString(w) && strings.ContainsAny(w, "0123456789") {
			words[i] = "#"
		}
	}
	return text(number.ReplaceAllString(spaced.ReplaceAllString(strings.Join(words, " "), "$1"), "#"), 120)
}

func nodeOf(markup string) Node {
	tag := openTag.FindStringSubmatch(markup)
	if tag == nil {
		return Node{}
	}
	attrs := map[string]string{}
	for _, a := range attribute.FindAllStringSubmatch(tag[2], 40) {
		attrs[strings.ToLower(a[1])] = html.UnescapeString(cmp.Or(a[2], a[3], a[4]))
	}
	name, role := strings.ToLower(tag[1]), strings.ToLower(attrs["role"])
	if !controlRoles[role] {
		role = roleOf(name, attrs)
	}
	if role == "" {
		return Node{}
	}
	inner := ""
	if rest := markup[len(tag[0]):]; strings.Contains(rest, "</"+tag[1]) {
		inner = html.UnescapeString(anyTag.ReplaceAllString(rest, " "))
	}
	if role != "button" && role != "link" && role != "tab" && !strings.HasPrefix(role, "menuitem") {
		inner = ""
	}
	return Node{Role: role, Name: Name(cmp.Or(attrs["aria-label"], strings.TrimSpace(inner), attrs["alt"], attrs["title"], attrs["placeholder"]))}
}

func roleOf(tag string, attrs map[string]string) string {
	switch tag {
	case "button", "summary":
		return "button"
	case "a", "area":
		if _, ok := attrs["href"]; ok {
			return "link"
		}
	case "select":
		return "combobox"
	case "textarea":
		return "textbox"
	case "input":
		if role, ok := inputRoles[strings.ToLower(attrs["type"])]; ok {
			return role
		}
		return "textbox"
	}
	return ""
}

func criterionOf(code string) (number, technique string) {
	m := htmlCode.FindStringSubmatch(code)
	if m == nil {
		return "", ""
	}
	return m[1] + "." + m[2] + "." + m[3], strings.ReplaceAll(m[4], ",", " or ")
}

func criteriaOf(tags []string) []string {
	var out []string
	for _, tag := range tags {
		if m := criterion.FindStringSubmatch(tag); m != nil {
			out = append(out, m[1]+"."+m[2]+"."+m[3])
		}
	}
	return out
}
