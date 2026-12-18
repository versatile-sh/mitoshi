package sampler

import (
	"os"
	"strings"
	"unicode/utf8"
)

const maxMarkRunes = 128

func cleanMark(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f {
			return ' '
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if utf8.RuneCountInString(name) > maxMarkRunes {
		name = string([]rune(name)[:maxMarkRunes])
	}
	return name
}

func writeMark(path, name string) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(cleanMark(name)), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func readMark(path string) string {
	if path == "" {
		return ""
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return cleanMark(string(b))
}
