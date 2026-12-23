package main

import (
	"strconv"
	"strings"
)

type testFault struct {
	text  string
	code  string
	file  string
	line  int
	col   int
	where string
}

type testMedia struct {
	name string
	file string
}

type brokenTest struct {
	test   string
	faults []testFault
	files  []string
	media  []testMedia
}

func brokenBy(name, test string, media ...testMedia) *brokenTest {
	out := &brokenTest{test: test, media: media}
	for _, section := range strings.Split("\n"+shopText("faults/"+name+".txt"), "\n== ")[1:] {
		where, body, _ := strings.Cut(strings.TrimRight(section, "\n"), "\n")
		if where == "files" {
			out.files = strings.Split(body, "\n")
			continue
		}
		f := testFault{where: where}
		f.text, f.code, _ = strings.Cut(body, "\n--\n")
		at := strings.Split(where, ":")
		f.file = at[0]
		f.line, _ = strconv.Atoi(at[1])
		f.col, _ = strconv.Atoi(at[2])
		out.faults = append(out.faults, f)
	}
	return out
}

func (b *brokenTest) said(retry int) []string {
	again := ""
	if retry > 0 {
		again = "-retry" + strconv.Itoa(retry)
	}
	var out []string
	for _, f := range b.faults {
		out = append(out, indented(f.text, "    ")...)
		out = append(out, "", "")
		out = append(out, indented(f.code, "    ")...)
		out = append(out, "        at "+checkout+f.where, "")
	}
	open := false
	shut := func() {
		if open {
			out = append(out, "    "+strings.Repeat("─", 96), "")
		}
		open = false
	}
	for _, l := range b.files {
		switch {
		case strings.HasPrefix(l, "attachment #"):
			shut()
			out, open = append(out, ruled("    "+l)), true
		case l != "":
			out = append(out, "    "+strings.ReplaceAll(l, "{again}", again))
		}
	}
	shut()
	return out
}

func indented(text, by string) []string {
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = by + l
		}
	}
	return lines
}

var (
	declinedCard = brokenBy("declined-card", "Checkout › pays with a saved card",
		testMedia{"order-confirmed-expected.png", "order-confirmed-expected.png"},
		testMedia{"order-confirmed-actual.png", "order-confirmed-actual.png"},
		testMedia{"order-confirmed-diff.png", "order-confirmed-diff.png"},
		testMedia{"screenshot", "card-declined.png"},
		testMedia{"video", "card-declined.webm"},
	)
	lateSearch = brokenBy("search-by-name", "Search › finds a product by its name",
		testMedia{"screenshot", "search-empty.png"},
	)
)
