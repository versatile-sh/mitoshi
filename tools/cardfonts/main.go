// Command cardfonts cuts a TrueType font down to what the link cards draw: the outlines, widths and kerning of Latin, Greek and Cyrillic.
package main

import (
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"os"
	"slices"

	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

const (
	wordComponents   = 0x0001
	oneScale         = 0x0008
	moreComponents   = 0x0020
	twoScales        = 0x0040
	fullTransform    = 0x0080
	withInstructions = 0x0100

	headSize     = 54
	tableRecord  = 16
	checksumBase = 0xB1B0AFBA
)

var kept = [][2]rune{
	{' ', '~'}, {0x00A0, 0x017F}, {0x0192, 0x0192}, {0x01CD, 0x01DC}, {0x01E6, 0x01E7}, {0x01FA, 0x021B}, {0x0237, 0x0237}, {0x02C6, 0x02C7}, {0x02D8, 0x02DD},
	{0x0370, 0x03FF}, {0x0400, 0x04FF}, {0x1E00, 0x1EF9}, {0x2010, 0x2027}, {0x2030, 0x203A}, {0x2044, 0x2044}, {0x2070, 0x209C},
	{0x20A0, 0x20BF}, {0x2116, 0x2116}, {0x2122, 0x2122}, {0x2126, 0x2126}, {0x212E, 0x212E}, {0x2190, 0x2195}, {0x2202, 0x2265},
}

type face struct {
	raw    []byte
	font   *sfnt.Font
	tables map[string][]byte
	buf    sfnt.Buffer
}

func open(raw []byte) (*face, error) {
	f, err := sfnt.Parse(raw)
	if err != nil {
		return nil, err
	}
	out := &face{raw: raw, font: f, tables: map[string][]byte{}}
	for i := range int(binary.BigEndian.Uint16(raw[4:])) {
		rec := raw[12+i*tableRecord:]
		at, size := binary.BigEndian.Uint32(rec[8:]), binary.BigEndian.Uint32(rec[12:])
		out.tables[string(rec[:4])] = raw[at : at+size]
	}
	if out.tables["glyf"] == nil {
		return nil, errors.New("only fonts with TrueType outlines are supported")
	}
	return out, nil
}

func (f *face) outline(g sfnt.GlyphIndex) []byte {
	loca := f.tables["loca"]
	at := func(i sfnt.GlyphIndex) uint32 {
		if binary.BigEndian.Uint16(f.tables["head"][50:]) == 0 {
			return 2 * uint32(binary.BigEndian.Uint16(loca[2*int(i):]))
		}
		return binary.BigEndian.Uint32(loca[4*int(i):])
	}
	return f.tables["glyf"][at(g):at(g+1)]
}

func (f *face) width(g sfnt.GlyphIndex) (advance, bearing uint16) {
	metrics, hmtx := int(binary.BigEndian.Uint16(f.tables["hhea"][34:])), f.tables["hmtx"]
	if int(g) < metrics {
		return binary.BigEndian.Uint16(hmtx[4*int(g):]), binary.BigEndian.Uint16(hmtx[4*int(g)+2:])
	}
	return binary.BigEndian.Uint16(hmtx[4*(metrics-1):]), binary.BigEndian.Uint16(hmtx[4*metrics+2*(int(g)-metrics):])
}

func eachComponent(glyph []byte, visit func(at int, flags uint16)) (end int) {
	at := 10
	for {
		flags := binary.BigEndian.Uint16(glyph[at:])
		visit(at, flags)
		at += 6
		if flags&wordComponents != 0 {
			at += 2
		}
		switch {
		case flags&oneScale != 0:
			at += 2
		case flags&twoScales != 0:
			at += 4
		case flags&fullTransform != 0:
			at += 8
		}
		if flags&moreComponents == 0 {
			return at
		}
	}
}

func composite(glyph []byte) bool { return len(glyph) > 0 && int16(binary.BigEndian.Uint16(glyph)) < 0 }

func unhinted(glyph []byte, renumber map[sfnt.GlyphIndex]int) []byte {
	if len(glyph) == 0 {
		return nil
	}
	if composite(glyph) {
		out := slices.Clone(glyph)
		end := eachComponent(glyph, func(at int, flags uint16) {
			binary.BigEndian.PutUint16(out[at:], flags&^withInstructions)
			binary.BigEndian.PutUint16(out[at+2:], uint16(renumber[sfnt.GlyphIndex(binary.BigEndian.Uint16(glyph[at+2:]))]))
		})
		return out[:end]
	}
	head := 10 + 2*int(binary.BigEndian.Uint16(glyph))
	hints := int(binary.BigEndian.Uint16(glyph[head:]))
	out := append(slices.Clone(glyph[:head]), 0, 0)
	return append(out, glyph[head+2+hints:]...)
}

func (f *face) pick() (order []sfnt.GlyphIndex, runes map[rune]sfnt.GlyphIndex, err error) {
	runes = map[rune]sfnt.GlyphIndex{}
	seen := map[sfnt.GlyphIndex]bool{0: true}
	var add func(g sfnt.GlyphIndex)
	add = func(g sfnt.GlyphIndex) {
		if seen[g] {
			return
		}
		seen[g] = true
		if glyph := f.outline(g); composite(glyph) {
			eachComponent(glyph, func(at int, _ uint16) { add(sfnt.GlyphIndex(binary.BigEndian.Uint16(glyph[at+2:]))) })
		}
	}
	for _, span := range kept {
		for r := span[0]; r <= span[1]; r++ {
			g, err := f.font.GlyphIndex(&f.buf, r)
			if err != nil {
				return nil, nil, err
			}
			if g != 0 {
				runes[r] = g
				add(g)
			}
		}
	}
	for g := range seen {
		order = append(order, g)
	}
	slices.Sort(order)
	return order, runes, nil
}

func u16(v ...int) []byte {
	out := make([]byte, 0, 2*len(v))
	for _, n := range v {
		out = binary.BigEndian.AppendUint16(out, uint16(n))
	}
	return out
}

func charMap(runes map[rune]int) []byte {
	type span struct{ from, to, glyph int }
	var spans []span
	codes := make([]int, 0, len(runes))
	for r := range runes {
		codes = append(codes, int(r))
	}
	slices.Sort(codes)
	for _, r := range codes {
		g := runes[rune(r)]
		if n := len(spans); n > 0 && spans[n-1].to == r-1 && spans[n-1].glyph+r-spans[n-1].from == g {
			spans[n-1].to = r
			continue
		}
		spans = append(spans, span{r, r, g})
	}
	spans = append(spans, span{0xFFFF, 0xFFFF, 0})
	n := len(spans)
	step, shift := 1, 0
	for step*2 <= n {
		step, shift = step*2, shift+1
	}
	table := u16(4, 16+8*n, 0, 2*n, 2*step, shift, 2*(n-step))
	var ends, starts, deltas, ranges []byte
	for _, s := range spans {
		ends, starts = append(ends, u16(s.to)...), append(starts, u16(s.from)...)
		delta := s.glyph - s.from
		if s.from == 0xFFFF {
			delta = 1
		}
		deltas, ranges = append(deltas, u16(delta)...), append(ranges, u16(0)...)
	}
	table = slices.Concat(table, ends, u16(0), starts, deltas, ranges)
	return slices.Concat(u16(0, 1, 3, 1, 0, 12), table)
}

func classes(rows [][]int16) (class []int, distinct [][]int16) {
	zero := make([]int16, len(rows[0]))
	known := map[string]int{fmt.Sprint(zero): 0}
	distinct = [][]int16{zero}
	for _, row := range rows {
		key := fmt.Sprint(row)
		n, ok := known[key]
		if !ok {
			n = len(distinct)
			known[key], distinct = n, append(distinct, row)
		}
		class = append(class, n)
	}
	return class, distinct
}

func turned(rows [][]int16) [][]int16 {
	out := make([][]int16, len(rows[0]))
	for i := range out {
		for _, row := range rows {
			out[i] = append(out[i], row[i])
		}
	}
	return out
}

func classTable(class []int) []byte {
	var ranges []byte
	n := 0
	for i := 0; i < len(class); {
		end := i
		for end+1 < len(class) && class[end+1] == class[i] {
			end++
		}
		if class[i] != 0 {
			ranges, n = append(ranges, u16(i, end, class[i])...), n+1
		}
		i = end + 1
	}
	return append(u16(2, n), ranges...)
}

func (f *face) kerning(order []sfnt.GlyphIndex) ([]byte, error) {
	em := fixed.I(int(f.font.UnitsPerEm()))
	rows := make([][]int16, len(order))
	for i, a := range order {
		rows[i] = make([]int16, len(order))
		for j, b := range order {
			k, err := f.font.Kern(&f.buf, a, b, em, font.HintingNone)
			if err != nil && !errors.Is(err, sfnt.ErrNotFound) {
				return nil, err
			}
			rows[i][j] = int16(k.Round())
		}
	}
	left, byLeft := classes(rows)
	right, values := classes(turned(byLeft))
	values = turned(values)
	covered := u16(1, len(order))
	for i := range order {
		covered = append(covered, u16(i)...)
	}
	lefts, rights := classTable(left), classTable(right)
	matrix := 16 + 2*len(values)*len(values[0])
	pairs := u16(2, matrix, 4, 0, matrix+len(covered), matrix+len(covered)+len(lefts), len(values), len(values[0]))
	for _, row := range values {
		for _, v := range row {
			pairs = append(pairs, u16(int(v))...)
		}
	}
	if len(pairs)+len(covered)+len(lefts) > 0xFFFF {
		return nil, errors.New("the kerning is too large for one table")
	}
	scripts := slices.Concat(u16(1), []byte("DFLT"), u16(8), u16(4, 0), u16(0, 0xFFFF, 1, 0))
	features := slices.Concat(u16(1), []byte("kern"), u16(8), u16(0, 1, 0))
	lookups := u16(1, 4, 2, 0, 1, 8)
	head := u16(1, 0, 10, 10+len(scripts), 10+len(scripts)+len(features))
	return slices.Concat(head, scripts, features, lookups, pairs, covered, lefts, rights), nil
}

func sum(b []byte) (total uint32) {
	for len(b) > 0 {
		var word [4]byte
		n := copy(word[:], b)
		total, b = total+binary.BigEndian.Uint32(word[:]), b[n:]
	}
	return total
}

func assemble(tables map[string][]byte) []byte {
	names := make([]string, 0, len(tables))
	for name := range tables {
		names = append(names, name)
	}
	slices.Sort(names)
	step, shift := 1, 0
	for step*2 <= len(names) {
		step, shift = step*2, shift+1
	}
	out := append([]byte{0, 1, 0, 0}, u16(len(names), step*tableRecord, shift, (len(names)-step)*tableRecord)...)
	at, headAt := len(out)+tableRecord*len(names), 0
	var body []byte
	for _, name := range names {
		table := tables[name]
		if name == "head" {
			headAt = at + len(body)
		}
		out = append(out, name...)
		out = binary.BigEndian.AppendUint32(out, sum(table))
		out = binary.BigEndian.AppendUint32(out, uint32(at+len(body)))
		out = binary.BigEndian.AppendUint32(out, uint32(len(table)))
		body = append(body, table...)
		for len(body)%4 != 0 {
			body = append(body, 0)
		}
	}
	out = append(out, body...)
	binary.BigEndian.PutUint32(out[headAt+8:], checksumBase-sum(out))
	return out
}

func cut(raw []byte) ([]byte, error) {
	f, err := open(raw)
	if err != nil {
		return nil, err
	}
	order, runes, err := f.pick()
	if err != nil {
		return nil, err
	}
	renumber := map[sfnt.GlyphIndex]int{}
	for i, g := range order {
		renumber[g] = i
	}
	var glyf, loca, hmtx []byte
	for _, g := range order {
		loca = binary.BigEndian.AppendUint32(loca, uint32(len(glyf)))
		glyf = append(glyf, unhinted(f.outline(g), renumber)...)
		for len(glyf)%4 != 0 {
			glyf = append(glyf, 0)
		}
		advance, bearing := f.width(g)
		hmtx = append(hmtx, u16(int(advance), int(bearing))...)
	}
	loca = binary.BigEndian.AppendUint32(loca, uint32(len(glyf)))
	chars := map[rune]int{}
	for r, g := range runes {
		chars[r] = renumber[g]
	}
	kerning, err := f.kerning(order)
	if err != nil {
		return nil, err
	}
	head, hhea, maxp, post := slices.Clone(f.tables["head"][:headSize]), slices.Clone(f.tables["hhea"]), slices.Clone(f.tables["maxp"]), slices.Clone(f.tables["post"][:32])
	binary.BigEndian.PutUint32(head[8:], 0)
	binary.BigEndian.PutUint16(head[50:], 1)
	binary.BigEndian.PutUint16(hhea[34:], uint16(len(order)))
	binary.BigEndian.PutUint16(maxp[4:], uint16(len(order)))
	binary.BigEndian.PutUint32(post, 0x00030000)
	return assemble(map[string][]byte{
		"OS/2": f.tables["OS/2"], "name": f.tables["name"], "cmap": charMap(chars), "glyf": glyf, "loca": loca, "hmtx": hmtx,
		"head": head, "hhea": hhea, "maxp": maxp, "post": post, "GPOS": kerning,
	}), nil
}

func run(in, out string) error {
	raw, err := os.ReadFile(in)
	if err != nil {
		return err
	}
	small, err := cut(raw)
	if err != nil {
		return fmt.Errorf("%s: %w", in, err)
	}
	return os.WriteFile(out, small, 0o644)
}

func main() {
	in, out := flag.String("in", "", "the full font"), flag.String("out", "", "the font to write")
	flag.Parse()
	if err := run(*in, *out); err != nil {
		fmt.Fprintln(os.Stderr, "cardfonts:", err)
		os.Exit(1)
	}
}
