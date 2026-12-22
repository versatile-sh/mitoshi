package replay

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	maxSheet     = 8 << 20
	maxOpenCalls = 1000
	maxScheme    = 100
	lostAddress  = "about:invalid"
	colourScheme = "prefers-color-scheme"
)

type cssLoads struct {
	picture func(address string) string
	sheet   func(address string) (string, bool)
	dark    bool
}

var liveStates = map[string]string{"modal": "[data-replay-modal]", "popover-open": "[data-replay-popover]", "defined": ":is(*)"}

type cssRewriter struct {
	in    string
	at    int
	out   strings.Builder
	calls []bool
	stop  int
	rules bool
	loads cssLoads
}

var newlines = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\f", "\n", "\x00", "\uFFFD")

func rewriteCSS(text string, loads cssLoads) string {
	if len(text) > maxSheet {
		return ""
	}
	r := &cssRewriter{in: newlines.Replace(text), loads: loads, stop: -1}
	r.out.Grow(len(text))
	for r.at < len(r.in) {
		r.next()
	}
	return r.out.String()
}

func (r *cssRewriter) rest() string { return r.in[r.at:] }

func (r *cssRewriter) sees(c byte) bool { return r.at < len(r.in) && r.in[r.at] == c }

func (r *cssRewriter) copy(n int) {
	r.out.WriteString(r.in[r.at : r.at+n])
	r.at += n
}

func (r *cssRewriter) next() {
	switch c := r.in[r.at]; {
	case strings.HasPrefix(r.rest(), "/*"):
		r.comment()
		r.out.WriteString("/**/")
	case c == '"' || c == '\'':
		text := r.quoted()
		if len(r.calls) > 0 && r.calls[len(r.calls)-1] {
			r.address(text)
		} else {
			r.out.WriteString(quoteCSS(text))
		}
	case c == '@':
		r.rule()
	case c == ':':
		r.colon()
	case nameStart(r.rest()):
		r.name()
	case digit(c):
		r.number()
	case c == '(':
		r.open(false)
	case c == ')':
		r.calls = r.calls[:max(len(r.calls)-1, 0)]
		r.copy(1)
	case c == '{':
		r.rules = true
		r.copy(1)
	case c == '<':
		r.less()
	default:
		r.copy(1)
	}
}

func (r *cssRewriter) open(addresses bool) {
	if len(r.calls) < maxOpenCalls {
		r.calls = append(r.calls, addresses)
	}
	r.copy(1)
}

func (r *cssRewriter) less() {
	switch {
	case strings.HasPrefix(r.rest(), "<!--"):
		r.at += len("<!--")
	case strings.HasPrefix(r.rest(), "<="):
		r.copy(2)
	default:
		r.copy(1)
		r.out.WriteByte(' ')
	}
}

func (r *cssRewriter) colon() {
	from := r.at
	r.at++
	if r.at < len(r.in) && nameStart(r.rest()) {
		stand := liveStates[strings.ToLower(r.ident())]
		if end := r.ends(); stand != "" && !r.sees('(') && end < len(r.in) && r.in[end] == '{' {
			r.out.WriteString(stand)
			return
		}
		r.at = from + 1
	}
	r.out.WriteByte(':')
}

func (r *cssRewriter) ends() int {
	if r.stop < r.at {
		if i := strings.IndexAny(r.rest(), "{};"); i >= 0 {
			r.stop = r.at + i
		} else {
			r.stop = len(r.in)
		}
	}
	return r.stop
}

func (r *cssRewriter) number() {
	from := r.at
	for r.at < len(r.in) && (digit(r.in[r.at]) || r.in[r.at] == '.' && r.at+1 < len(r.in) && digit(r.in[r.at+1])) {
		r.at++
	}
	if r.at < len(r.in) && nameStart(r.rest()) {
		r.ident()
	}
	r.out.WriteString(rawName(r.in[from:r.at]))
}

func (r *cssRewriter) name() {
	from := r.at
	name := strings.ToLower(r.ident())
	switch {
	case r.sees('(') && (name == "url" || name == "src"):
		r.address(r.link())
		return
	case name == colourScheme && len(r.calls) > 0 && r.scheme():
		return
	case name == "color-scheme" && len(r.calls) == 0 && r.sees(':'):
		text := r.in[r.at:r.ends()]
		text = text[:min(len(text), maxScheme)]
		if strings.Contains(strings.ToLower(text), "dark") {
			r.at = r.ends()
			r.out.WriteString("color-scheme:" + palette(text, r.loads.dark))
			return
		}
	}
	r.out.WriteString(rawName(r.in[from:r.at]))
	if r.sees('(') {
		r.open(name == "image-set" || name == "-webkit-image-set" || name == "image")
	}
}

func palette(words string, dark bool) string {
	words = strings.ToLower(words)
	if strings.Contains(words, "dark") && (dark || !strings.Contains(words, "light")) {
		return "dark"
	}
	return "light"
}

func (r *cssRewriter) scheme() bool {
	back := r.at
	if r.space(); r.sees(':') {
		r.at++
		r.space()
		if want := strings.ToLower(r.ident()); want == "dark" || want == "light" {
			if (want == "dark") == r.loads.dark {
				r.out.WriteString("min-width:0px")
			} else {
				r.out.WriteString("max-width:0px")
			}
			return true
		}
	}
	r.at = back
	return false
}

func (r *cssRewriter) link() string {
	r.at++
	r.space()
	text := ""
	if r.sees('"') || r.sees('\'') {
		text = r.quoted()
		for r.at < len(r.in) && !r.sees(')') {
			r.at++
		}
	} else {
		text = r.bare()
	}
	r.at = min(r.at+1, len(r.in))
	return text
}

func (r *cssRewriter) bare() string {
	var b strings.Builder
	for r.at < len(r.in) && !r.sees(')') {
		if r.sees('\\') {
			r.escape(&b)
			continue
		}
		b.WriteByte(r.in[r.at])
		r.at++
	}
	return strings.TrimRight(b.String(), " \t\n")
}

func (r *cssRewriter) address(text string) {
	if !strings.HasPrefix(text, "#") {
		found := ""
		if r.loads.picture != nil {
			found = r.loads.picture(text)
		}
		if text = found; text == "" {
			text = lostAddress
		}
	}
	r.out.WriteString("url(" + quoteCSS(text) + ")")
}

func (r *cssRewriter) rule() {
	from := r.at
	r.at++
	switch strings.ToLower(r.ident()) {
	case "charset", "namespace":
		r.prelude()
	case "import":
		r.imported()
	default:
		r.out.WriteString(rawName(r.in[from:r.at]))
	}
}

func (r *cssRewriter) prelude() string {
	from := r.at
	for r.at < len(r.in) && !r.sees('{') && !r.sees('}') {
		switch {
		case r.sees(';'):
			r.at++
			return r.in[from : r.at-1]
		case r.sees('"') || r.sees('\''):
			r.quoted()
		case strings.HasPrefix(r.rest(), "/*"):
			r.comment()
		default:
			r.at++
		}
	}
	return r.in[from:r.at]
}

func (r *cssRewriter) imported() {
	r.space()
	address := ""
	if r.sees('"') || r.sees('\'') {
		address = r.quoted()
	} else if r.at < len(r.in) && strings.EqualFold(r.ident(), "url") && r.sees('(') {
		address = r.link()
	}
	query := strings.TrimSpace(r.prelude())
	if address == "" || r.rules || r.loads.sheet == nil {
		return
	}
	text, ok := r.loads.sheet(address)
	if !ok {
		return
	}
	conditions, plain := importConditions(query), cssLoads{dark: r.loads.dark}
	for _, c := range conditions {
		r.out.WriteString(strings.NewReplacer("{", "", "}", "", ";", "").Replace(rewriteCSS(c, plain)) + "{")
	}
	r.out.WriteString(text)
	r.out.WriteString(strings.Repeat("}", len(conditions)))
}

func importConditions(query string) []string {
	var out []string
	if rest, ok := cutWord(query, "layer"); ok {
		name := ""
		if strings.HasPrefix(rest, "(") {
			end := closingParen(rest)
			name, rest = strings.Trim(rest[:end], "()"), rest[end:]
		}
		out, query = append(out, "@layer "+name), strings.TrimSpace(rest)
	}
	if rest, ok := cutWord(query, "supports"); ok && strings.HasPrefix(rest, "(") {
		end := closingParen(rest)
		out, query = append(out, "@supports "+rest[:end]), strings.TrimSpace(rest[end:])
	}
	if query != "" {
		out = append(out, "@media "+query)
	}
	return out
}

func cutWord(s, word string) (string, bool) {
	if len(s) < len(word) || !strings.EqualFold(s[:len(word)], word) || len(s) > len(word) && nameByte(s[len(word)]) {
		return s, false
	}
	return s[len(word):], true
}

func closingParen(s string) int {
	open := 0
	for i := range len(s) {
		switch s[i] {
		case '(':
			open++
		case ')':
			if open--; open == 0 {
				return i + 1
			}
		}
	}
	return len(s)
}

func (r *cssRewriter) comment() {
	if end := strings.Index(r.in[r.at+2:], "*/"); end >= 0 {
		r.at += end + 4
		return
	}
	r.at = len(r.in)
}

func (r *cssRewriter) space() {
	for r.at < len(r.in) {
		switch {
		case strings.HasPrefix(r.rest(), "/*"):
			r.comment()
		case blank(r.in[r.at]):
			r.at++
		default:
			return
		}
	}
}

func (r *cssRewriter) quoted() string {
	quote := r.in[r.at]
	r.at++
	var b strings.Builder
	for r.at < len(r.in) && !r.sees('\n') {
		switch c := r.in[r.at]; c {
		case quote:
			r.at++
			return b.String()
		case '\\':
			r.escape(&b)
		default:
			b.WriteByte(c)
			r.at++
		}
	}
	return b.String()
}

func (r *cssRewriter) escape(b *strings.Builder) {
	r.at++
	if r.at >= len(r.in) {
		return
	}
	if r.sees('\n') {
		r.at++
		return
	}
	from := r.at
	for r.at < len(r.in) && r.at-from < 6 && hexDigit(r.in[r.at]) {
		r.at++
	}
	if r.at == from {
		_, n := utf8.DecodeRuneInString(r.rest())
		b.WriteString(r.in[r.at : r.at+n])
		r.at += n
		return
	}
	v, _ := strconv.ParseUint(r.in[from:r.at], 16, 32)
	if v == 0 || !utf8.ValidRune(rune(v)) {
		v = utf8.RuneError
	}
	b.WriteRune(rune(v))
	if r.at < len(r.in) && blank(r.in[r.at]) {
		r.at++
	}
}

func (r *cssRewriter) ident() string {
	var b strings.Builder
	for r.at < len(r.in) {
		switch c := r.in[r.at]; {
		case nameByte(c):
			b.WriteByte(c)
			r.at++
		case c == '\\' && r.at+1 < len(r.in) && r.in[r.at+1] != '\n':
			r.escape(&b)
		default:
			return b.String()
		}
	}
	return b.String()
}

func rawName(s string) string { return strings.ReplaceAll(s, `\<`, `\3c `) }

func quoteCSS(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 2)
	b.WriteByte('"')
	for _, c := range s {
		switch {
		case c == '"' || c == '\\':
			b.WriteByte('\\')
			b.WriteRune(c)
		case c == '<' || c < ' ' || c == 0x7f:
			b.WriteString(`\` + strconv.FormatInt(int64(c), 16) + " ")
		default:
			b.WriteRune(c)
		}
	}
	b.WriteByte('"')
	return b.String()
}

func blank(c byte) bool { return c == ' ' || c == '\t' || c == '\n' }

func digit(c byte) bool { return '0' <= c && c <= '9' }

func hexDigit(c byte) bool { return digit(c) || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F' }

func nameByte(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || digit(c) || c == '-' || c == '_' || c >= utf8.RuneSelf
}

func nameStart(s string) bool {
	switch c := s[0]; {
	case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', c == '_', c >= utf8.RuneSelf:
		return true
	case c == '-':
		return len(s) > 1 && (s[1] == '-' || nameStart(s[1:]))
	case c == '\\':
		return len(s) > 1 && s[1] != '\n'
	}
	return false
}
