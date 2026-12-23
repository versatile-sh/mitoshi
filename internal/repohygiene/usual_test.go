package repohygiene

import (
	"encoding/json"
	"go/scanner"
	"go/token"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"
)

var (
	statistic   = regexp.MustCompile(`(?i)(?:^|[^\w.$-])(p(?:50|90|95|99)|(?:50|90|95|99)th|median[oa]?s?|percentiles?|percenti[ls]|percentis)(?:$|[^\w(-])`)
	explanation = regexp.MustCompile(`\([^()]*\)`)
	sample      = regexp.MustCompile("(?ms)^[ >]*```.*?^[ >]*```|`[^`\n]*`")
	remark      = regexp.MustCompile(`(?s)/\*.*?\*/|(?m)(?:^|\s)//.*$`)
	betweenTags = regexp.MustCompile(`[>}]([^<>{}=;]*)[<{]`)
	givesAName  = regexp.MustCompile(`\b(?:about|head|help|hint|info|label|meta|name|none|sub|text|tip|title|top)\s*[:=]\s*\{?\s*$`)
)

var statistical = []string{"docs/CONTRACT.md", "docs/E2E.md", "docs/pt-br/E2E.md", "web/src/features/help/glossary.ts"}

var renaming = map[string]int{
	"web/src/features/repos/RepoList.tsx": 1,
}

func isPhrase(s string) bool {
	return strings.ContainsFunc(s, unicode.IsSpace) || s != "" && unicode.IsUpper(rune(s[0]))
}

func closing(code string, i int) int {
	for j := i + 1; j < len(code) && code[j] != '\n'; j++ {
		if code[j] == '\\' {
			j++
		} else if code[j] == code[i] {
			return j
		}
	}
	return i
}

func scriptWords(code string) []string {
	code = remark.ReplaceAllString(code, " ")
	var said []string
	var rest, text strings.Builder
	var outer []int
	depth, template := 0, false
	for i := 0; i < len(code); i++ {
		c := code[i]
		switch {
		case template && c == '\\':
			i++
		case template && (c == '`' || strings.HasPrefix(code[i:], "${")):
			said, template = append(said, text.String()), false
			text.Reset()
			if c == '$' {
				outer = append(outer, depth)
				i++
			}
		case template:
			text.WriteByte(c)
		case c == '`':
			template = true
			rest.WriteByte('~')
		case c == '}' && len(outer) > 0 && outer[len(outer)-1] == depth:
			outer, template = outer[:len(outer)-1], true
		case (c == '\'' || c == '"') && closing(code, i) > i:
			end := closing(code, i)
			if s := code[i+1 : end]; isPhrase(s) || givesAName.MatchString(rest.String()[max(0, rest.Len()-20):]) {
				said = append(said, s)
			}
			rest.WriteByte('~')
			i = end
		default:
			switch c {
			case '{':
				depth++
			case '}':
				depth--
			}
			rest.WriteByte(c)
		}
	}
	for _, m := range betweenTags.FindAllStringSubmatch(rest.String(), -1) {
		said = append(said, m[1])
	}
	return said
}

func programWords(name string, data []byte) []string {
	var s scanner.Scanner
	var said []string
	s.Init(token.NewFileSet().AddFile(name, -1, len(data)), data, nil, 0)
	for {
		_, tok, lit := s.Scan()
		if tok == token.EOF {
			return said
		}
		if tok != token.STRING {
			continue
		}
		if text, err := strconv.Unquote(lit); err == nil && isPhrase(text) {
			said = append(said, text)
		}
	}
}

func boardWords(v any) []string {
	var said []string
	switch v := v.(type) {
	case string:
		said = append(said, v)
	case []any:
		for _, one := range v {
			said = append(said, boardWords(one)...)
		}
	case map[string]any:
		for _, key := range slices.Sorted(maps.Keys(v)) {
			said = append(said, boardWords(v[key])...)
		}
	}
	return said
}

func wordsOf(name string, data []byte) []string {
	switch path.Ext(name) {
	case ".css", ".csv":
		return nil
	case ".go":
		return programWords(name, data)
	case ".ts", ".tsx":
		return scriptWords(string(data))
	case ".json":
		var v any
		if err := json.Unmarshal(data, &v); err == nil {
			return boardWords(v)
		}
	}
	return []string{sample.ReplaceAllString(string(data), "")}
}

func TestTheUsualAndTheSlowestHaveOneName(t *testing.T) {
	t.Parallel()
	all, err := published()
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range all {
		if name == refusedWords || slices.Contains(statistical, name) || strings.HasPrefix(name, "web/public/demo/") || strings.HasPrefix(name, "e2e/") {
			continue
		}
		var found []string
		for _, text := range wordsOf(name, data) {
			for _, m := range statistic.FindAllString(explanation.ReplaceAllString(text, ""), -1) {
				found = append(found, strings.TrimSpace(m))
			}
		}
		if len(found) > renaming[name] {
			t.Errorf("%s says %q, at most %d allowed: the median is the usual time, and the 95th percentile is what the slowest 5%% reach. The word of a specialist stands in brackets behind the plain one", name, found, renaming[name])
		}
	}
}
