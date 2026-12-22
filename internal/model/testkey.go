package model

import (
	"bytes"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"
)

var sourceFiles = map[string]bool{
	".py": true, ".rb": true, ".js": true, ".jsx": true, ".ts": true, ".tsx": true, ".mjs": true, ".cjs": true, ".mts": true, ".cts": true,
	".php": true, ".exs": true, ".ex": true, ".bats": true, ".java": true, ".kt": true, ".cs": true, ".rs": true, ".swift": true,
}

// TestKey names a test alike in every report format, which write one test as a path and its titles, as a class and a method or as one text:
// the words of its file, class or package and of its titles, without the file extension and without a class that the title repeats.
func TestKey(suite string, titles ...string) string {
	if ext := path.Ext(suite); sourceFiles[ext] {
		suite = strings.TrimSuffix(suite, ext)
	}
	key, name := appendWords(make([]byte, 0, len(suite)+64), suite), []byte(nil)
	for _, t := range titles {
		name = appendWords(name, t)
	}
	if rest, ok := bytes.CutPrefix(name, key); ok && len(key) > 0 && len(rest) > 1 && rest[0] == '.' {
		name = rest[1:]
	}
	if len(key) > 0 && len(name) > 0 {
		key = append(key, '.')
	}
	return string(append(key, name...))
}

func appendWords(out []byte, s string) []byte {
	apart := len(out) > 0
	for i, r := range s {
		if splits(s, i, r) {
			apart = len(out) > 0
			continue
		}
		if apart {
			out, apart = append(out, '.'), false
		}
		out = utf8.AppendRune(out, r)
	}
	return out
}

func splits(s string, at int, r rune) bool {
	switch r {
	case '/', '\\', '.', ':', '$', '+', '›':
		return true
	case '>':
		return at > 0 && s[at-1] == ' ' && at+1 < len(s) && s[at+1] == ' '
	}
	return unicode.IsSpace(r)
}
