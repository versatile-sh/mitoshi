package textx

import "strings"

// Rows breaks a long line into at most most rows of width characters, at a space when one is near; the last row ends in … when text is left over.
func Rows(line string, width, most int) []string {
	width = max(width, 10)
	var rows []string
	rest := []rune(strings.TrimRight(line, " \t"))
	for len(rest) > width && len(rows)+1 < most {
		at := width
		for i := width; i >= width*2/3; i-- {
			if rest[i] == ' ' {
				at = i
				break
			}
		}
		rows = append(rows, strings.TrimRight(string(rest[:at]), " "))
		rest = []rune(strings.TrimLeft(string(rest[at:]), " "))
	}
	if len(rest) > width {
		rest = append(rest[:width-1:width-1], '…')
	}
	return append(rows, string(rest))
}
