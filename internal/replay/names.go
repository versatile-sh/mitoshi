package replay

import (
	"cmp"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

var plumbing = setOf(`browserType.launch browserType.launchPersistentContext browserType.connect browserType.connectOverCDP browser.newContext browser.close
	browserContext.newPage browserContext.close tracing.start tracing.startChunk tracing.stop tracing.stopChunk apiResponse.json apiResponse.text apiResponse.body
	BrowserType.launch BrowserType.launchPersistentContext BrowserType.connectOverCDP Browser.newContext Browser.close BrowserContext.newPage BrowserContext.close
	Tracing.tracingStart Tracing.tracingStartChunk Tracing.tracingStop Tracing.tracingStopChunk APIRequestContext.fetchResponseBody APIRequestContext.fetchLog
	APIRequestContext.disposeAPIResponse`)

var plumbingTitles = map[string]bool{"Launch browser": true, "Create context": true, "Create page": true, "Close context": true, "Close browser": true}

func (c *call) category() string {
	if c.library {
		if c.method == "expect" {
			return "expect"
		}
		return "pw:api"
	}
	if c.method != "step" {
		return c.method
	}
	kind, _, _ := strings.Cut(c.id, "@")
	if kind == "attach" {
		return "test.attach"
	}
	return kind
}

func (c *call) kind() string {
	if c.named != nil {
		return c.named.kind
	}
	switch c.category() {
	case "hook":
		return KindHook
	case "expect":
		return KindAssert
	case "pw:api":
		return KindAction
	}
	return KindGroup
}

func (c *call) noise() bool {
	name := cmp.Or(c.title, c.api)
	switch {
	case c.named != nil:
		return false
	case c.category() == "fixture", c.group == "configuration", c.group == "internal":
		return true
	case c.category() == "test.attach":
		return strings.HasPrefix(name, `Attach "_`) || strings.HasPrefix(name, `attach "_`) || strings.HasSuffix(name, `"error-context"`)
	case c.category() == "pw:api":
		return plumbingTitles[name] || plumbing[name] || c.library && plumbing[c.class+"."+c.method]
	}
	return false
}

var verbs = map[string]string{
	"goto": "Navigate", "dblclick": "Double click", "evaluateExpression": "Evaluate", "evalOnSelector": "Evaluate", "fetch": "Request", "setInputFiles": "Set input files",
	"keyboardPress": "Press", "keyboardType": "Type", "keyboardInsertText": "Insert text", "mouseClick": "Click", "mouseMove": "Move mouse", "waitForTimeout": "Wait for timeout",
	"pressSequentially": "Type", "setContent": "Set content",
}

var quotedTarget = regexp.MustCompile(`^(Navigate|[A-Z]{3,7}) (?:to )?"(.*)"$`)

func (c *call) label(other *call) (name, target string) {
	if c.named != nil {
		return title(c.named.name), title(c.named.target)
	}
	given := c.given
	if other != nil {
		given.selector = cmp.Or(given.selector, other.given.selector)
		given.url = cmp.Or(given.url, other.given.url)
	}
	target = cmp.Or(given.locator, locatorOf(given.selector))
	name = cmp.Or(c.title, c.api)
	switch {
	case c.subtitle != "":
		target = c.subtitle
	case name == "":
		name = verbOf(c.method, given)
	case c.title == "" && (c.category() == "pw:api" || c.category() == "expect"):
		owner, method, _ := strings.Cut(name, ".")
		switch {
		case owner == "expect":
			name = "Expect " + strconv.Quote(method)
		case owner == "apiRequestContext" && method != "fetch":
			name = strings.ToUpper(method)
		default:
			name = verbOf(method, given)
		}
	default:
		if m := quotedTarget.FindStringSubmatch(name); m != nil && c.category() == "pw:api" {
			name, target = m[1], m[2]
		} else if cut, ok := strings.CutSuffix(name, " "+target); ok && target != "" {
			name = cut
		}
	}
	if target == "" && given.url != "" && c.category() == "pw:api" && !strings.Contains(name, `"`) {
		target = address(given.url)
	}
	return title(name), title(target)
}

func verbOf(method string, given params) string {
	name := verbs[method]
	if name == "" {
		var b strings.Builder
		for i, r := range method {
			switch {
			case i == 0:
				b.WriteRune(unicode.ToUpper(r))
			case unicode.IsUpper(r):
				b.WriteString(" " + string(unicode.ToLower(r)))
			default:
				b.WriteRune(r)
			}
		}
		name = b.String()
	}
	switch name {
	case "Fill", "Type", "Insert text", "Press":
		if value := cmp.Or(given.value, given.text, given.key); value != "" {
			name += ` "` + value + `"`
		}
	}
	return name
}

func hideTyped(name string) string {
	if i := strings.IndexByte(name, '"'); i >= 0 {
		return name[:i] + `"•••"`
	}
	return name
}

var (
	rolePart = regexp.MustCompile(`^internal:role=([a-zA-Z]+)(.*)$`)
	namePart = regexp.MustCompile(`^\[name=("(?:[^"\\]|\\.)*")([is])?\]$`)
	attrPart = regexp.MustCompile(`^internal:(?:attr|testid)=\[([a-zA-Z0-9_-]+)=("(?:[^"\\]|\\.)*")([is])?\]$`)
	textPart = regexp.MustCompile(`^internal:(text|label|has-text)=("(?:[^"\\]|\\.)*")([is])?$`)
	byAttr   = map[string]string{"placeholder": "getByPlaceholder", "alt": "getByAltText", "title": "getByTitle"}
	byText   = map[string]string{"text": "getByText", "label": "getByLabel"}
)

func locatorOf(selector string) string {
	if selector == "" {
		return ""
	}
	var out []string
	for _, p := range splitSelector(selector) {
		text, ok := locatorPart(p)
		if !ok {
			return selector
		}
		out = append(out, text)
	}
	return strings.Join(out, ".")
}

func splitSelector(s string) []string {
	var out []string
	var quote byte
	from := 0
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\\':
			i++
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'' || c == '`':
			quote = c
		case strings.HasPrefix(s[i:], " >> "):
			out, from = append(out, s[from:i]), i+len(" >> ")
			i = from - 1
		}
	}
	return append(out, s[from:])
}

func locatorPart(p string) (string, bool) {
	exact := func(flag string) string {
		if flag == "s" {
			return ", { exact: true }"
		}
		return ""
	}
	if m := rolePart.FindStringSubmatch(p); m != nil {
		if m[2] == "" {
			return "getByRole(" + singleQuote(m[1]) + ")", true
		}
		n := namePart.FindStringSubmatch(m[2])
		if n == nil {
			return "", false
		}
		more := ""
		if n[2] == "s" {
			more = ", exact: true"
		}
		return "getByRole(" + singleQuote(m[1]) + ", { name: " + requote(n[1]) + more + " })", true
	}
	if m := attrPart.FindStringSubmatch(p); m != nil {
		if by := byAttr[m[1]]; by != "" {
			return by + "(" + requote(m[2]) + exact(m[3]) + ")", true
		}
		return "getByTestId(" + requote(m[2]) + ")", true
	}
	if m := textPart.FindStringSubmatch(p); m != nil {
		if by := byText[m[1]]; by != "" {
			return by + "(" + requote(m[2]) + exact(m[3]) + ")", true
		}
		return "filter({ hasText: " + requote(m[2]) + " })", true
	}
	if at, ok := strings.CutPrefix(p, "nth="); ok {
		switch at {
		case "0":
			return "first()", true
		case "-1":
			return "last()", true
		}
		return "nth(" + at + ")", true
	}
	if p == "internal:control=enter-frame" {
		return "contentFrame()", true
	}
	if strings.HasPrefix(p, "internal:") {
		return "", false
	}
	return "locator(" + singleQuote(p) + ")", true
}

func requote(s string) string {
	if plain, err := strconv.Unquote(s); err == nil {
		return singleQuote(plain)
	}
	return s
}

func singleQuote(s string) string {
	return "'" + strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), "'", `\'`) + "'"
}
