package httpx

import "strings"

// CSVCell neutralises a cell that a spreadsheet would run as a formula by prefixing it with an apostrophe.
func CSVCell(v string) string {
	if v != "" && strings.ContainsRune("=+-@\t\r\n", rune(v[0])) {
		return "'" + v
	}
	return v
}
