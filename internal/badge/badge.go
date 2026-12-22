// Package badge draws the small picture that says how the browser tests of a repository ended.
package badge

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"math"
	"strconv"
)

const (
	label    = "browser tests"
	fontSize = 11
	emUnits  = 2048
	padding  = 6

	ink     = "#ffffff"
	neutral = "#6a737d"
	good    = "#1d853b"
	bad     = "#d83440"
)

var advances = map[rune]int{
	'a': 1230, 'b': 1276, 'd': 1276, 'e': 1220, 'f': 720, 'i': 562, 'k': 1212, 'l': 562, 'n': 1296,
	'o': 1243, 'p': 1276, 'r': 874, 's': 1067, 't': 807, 'u': 1296, 'w': 1676, ' ': 720,
}

const digitAdvance = 1302

// SVG draws how the tests ended: how many failed, else that they passed, else that nobody can tell.
// The text and its colours read at 4.5 to 1, and the shape stands out on a light and on a dark page.
func SVG(passed bool, failed int) []byte {
	switch {
	case failed > 0:
		return draw(label, strconv.Itoa(failed)+" failed", bad)
	case passed:
		return draw(label, "passed", good)
	}
	return draw(label, "unknown", neutral)
}

func textWidth(s string) float64 {
	units := 0
	for _, r := range s {
		n, ok := advances[r]
		if !ok {
			n = digitAdvance
		}
		units += n
	}
	return float64(units) * fontSize / emUnits
}

func escaped(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func draw(name, value, colour string) []byte {
	nameText, valueText := textWidth(name), textWidth(value)
	left := int(math.Ceil(nameText)) + 2*padding
	right := int(math.Ceil(valueText)) + 2*padding
	all, name, value := escaped(name+": "+value), escaped(name), escaped(value)
	return fmt.Appendf(nil, `<svg xmlns="http://www.w3.org/2000/svg" width="%[1]d" height="20" viewBox="0 0 %[1]d 20" role="img" aria-label="%[2]s"><title>%[2]s</title>`+
		`<path fill="%[3]s" d="M3 0h%[4]dv20H3a3 3 0 0 1-3-3V3a3 3 0 0 1 3-3z"/><path fill="%[5]s" d="M%[6]d 0h%[7]da3 3 0 0 1 3 3v14a3 3 0 0 1-3 3h-%[7]dz"/>`+
		`<path fill="%[8]s" fill-opacity=".4" d="M%[6]d 0h1v20h-1z"/>`+
		`<g fill="%[8]s" font-family="Verdana,Geneva,'DejaVu Sans',sans-serif" font-size="%[9]d">`+
		`<text x="%[10]d" y="14" textLength="%.1[11]f" lengthAdjust="spacingAndGlyphs">%[12]s</text>`+
		`<text x="%[13]d" y="14" textLength="%.1[14]f" lengthAdjust="spacingAndGlyphs">%[15]s</text></g></svg>`+"\n",
		left+right, all, neutral, left-3, colour, left, right-3, ink, fontSize, padding, nameText, name, left+padding, valueText, value)
}
