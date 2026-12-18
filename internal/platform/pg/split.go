package pg

import "strings"

func isIdentByte(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c >= 0x80
}

func dollarTag(s string, at int) (string, bool) {
	if at > 0 && (isIdentByte(s[at-1]) || s[at-1] == '$') {
		return "", false
	}
	j := at + 1
	for j < len(s) && isIdentByte(s[j]) && !(j == at+1 && s[j] >= '0' && s[j] <= '9') {
		j++
	}
	if j < len(s) && s[j] == '$' {
		return s[at : j+1], true
	}
	return "", false
}

func skipQuoted(s string, at int, quote byte, backslash bool) int {
	i := at + 1
	for i < len(s) {
		switch {
		case backslash && s[i] == '\\':
			i += 2
			continue
		case s[i] == quote && i+1 < len(s) && s[i+1] == quote:
			i += 2
			continue
		case s[i] == quote:
			return i + 1
		}
		i++
	}
	return len(s)
}

func skipBlockComment(s string, at int) int {
	depth, i := 0, at
	for i < len(s) {
		switch {
		case strings.HasPrefix(s[i:], "/*"):
			depth++
			i += 2
		case strings.HasPrefix(s[i:], "*/"):
			depth--
			i += 2
			if depth == 0 {
				return i
			}
		default:
			i++
		}
	}
	return len(s)
}

// SplitStatements cuts a SQL script at top-level semicolons, honouring quotes, dollar-quoted bodies and comments, and drops the comments.
func SplitStatements(src string) []string {
	var out []string
	var cur strings.Builder
	token := false
	flush := func() {
		if s := strings.TrimSpace(cur.String()); token && s != "" {
			out = append(out, s)
		}
		cur.Reset()
		token = false
	}
	for i := 0; i < len(src); {
		c := src[i]
		switch {
		case c == '-' && strings.HasPrefix(src[i:], "--"):
			for i < len(src) && src[i] != '\n' {
				i++
			}
		case c == '/' && strings.HasPrefix(src[i:], "/*"):
			i = skipBlockComment(src, i)
			cur.WriteByte(' ')
		case c == '\'':
			escaped := i > 0 && (src[i-1] == 'e' || src[i-1] == 'E') && (i == 1 || !isIdentByte(src[i-2]))
			end := skipQuoted(src, i, '\'', escaped)
			cur.WriteString(src[i:end])
			token = true
			i = end
		case c == '"':
			end := skipQuoted(src, i, '"', false)
			cur.WriteString(src[i:end])
			token = true
			i = end
		case c == '$':
			tag, ok := dollarTag(src, i)
			if !ok {
				cur.WriteByte(c)
				token = true
				i++
				continue
			}
			end := len(src)
			if k := strings.Index(src[i+len(tag):], tag); k >= 0 {
				end = i + len(tag) + k + len(tag)
			}
			cur.WriteString(src[i:end])
			token = true
			i = end
		case c == ';':
			flush()
			i++
		default:
			cur.WriteByte(c)
			if c != ' ' && c != '\n' && c != '\t' && c != '\r' {
				token = true
			}
			i++
		}
	}
	flush()
	return out
}
