package main

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	browserBegin = 2.6
	browserClose = 2.2
	unitBegin    = 1.9
	unitClose    = 0.9
	unitWorkers  = 3
	apiBegin     = 1.4
	apiClose     = 0.8

	checkout = "/home/runner/work/web-shop/web-shop/"

	toldNumber = 3406
	lateEvery  = 6
	addedTest  = "Checkout › pays with another card"
)

type testTry struct {
	at     float64
	took   float64
	failed bool
}

type testCase struct {
	title  string
	line   int
	tries  []testTry
	broken *brokenTest
}

type testFile struct {
	path  string
	suite string
	tests []testCase
	at    float64
	took  float64
}

var spelled = map[string][]string{
	"{country}":  {"Austria", "Belgium", "Denmark", "Finland", "France", "Germany", "Ireland", "Italy", "Luxembourg", "Norway", "Poland", "Portugal", "Spain", "Sweden", "Switzerland", "the Netherlands"},
	"{language}": {"Danish", "Dutch", "English", "Finnish", "French", "German", "Italian", "Norwegian", "Polish", "Portuguese", "Spanish", "Swedish"},
	"{currency}": {"British pounds", "Danish kroner", "euros", "Norwegian kroner", "Polish zloty", "Swedish kronor", "Swiss francs", "US dollars"},
	"{size}":     {"XS", "S", "M", "L", "XL", "XXL"},
	"{weekday}":  {"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"},
	"{region}":   {"Japan", "the UK", "the US"},
}

func spellOut(title string) []string {
	for _, word := range []string{"{country}", "{language}", "{currency}", "{size}", "{weekday}", "{region}"} {
		if !strings.Contains(title, word) {
			continue
		}
		var out []string
		for _, value := range spelled[word] {
			out = append(out, spellOut(strings.Replace(title, word, value, 1))...)
		}
		return out
	}
	return []string{title}
}

func readTests(name string) []testFile {
	var out []testFile
	for _, block := range strings.Split(strings.TrimSpace(shopText("tests/"+name+".txt")), "\n\n") {
		lines := strings.Split(block, "\n")
		path, suite, _ := strings.Cut(lines[0], " | ")
		f := testFile{path: path, suite: suite}
		at := 9
		for _, title := range lines[1:] {
			if text, number, ok := strings.Cut(title, " @"); ok {
				if n, err := strconv.Atoi(number); err == nil {
					title, at = text, n
				}
			}
			for _, one := range spellOut(title) {
				f.tests = append(f.tests, testCase{title: one, line: at})
			}
			at += 8
		}
		out = append(out, f)
	}
	return out
}

var (
	browserList = sync.OnceValue(func() []testFile { return readTests("browser") })
	unitList    = sync.OnceValue(func() []testFile { return readTests("unit") })
	apiList     = sync.OnceValue(func() []testFile { return readTests("api") })
)

func copyOf(files []testFile) []testFile {
	out := slices.Clone(files)
	for i := range out {
		out[i].tests = slices.Clone(out[i].tests)
	}
	return out
}

func countTests(files []testFile) int {
	n := 0
	for _, f := range files {
		n += len(f.tests)
	}
	return n
}

func (t testCase) shown(f testFile) string {
	return f.path + ":" + strconv.Itoa(t.line) + ":3 › " + f.suite + " › " + t.title
}

func milli(seconds float64) float64 { return math.Round(seconds*1000) / 1000 }

func weight(parts ...string) float64 {
	return 0.7 + math.Exp(0.9+0.5*rngOf(parts...).NormFloat64())
}

func searchIsLate(number int) bool {
	return number == toldNumber || number%lateEvery == (toldNumber-1)%lateEvery
}

func browserRun(run model.Run, seconds float64, cause *causeSpec) []testFile {
	files := copyOf(browserList())
	if run.Branch != savedCard {
		for i, f := range files {
			files[i].tests = slices.DeleteFunc(f.tests, func(t testCase) bool { return f.suite+" › "+t.title == addedTest })
		}
	}
	left := seconds - browserBegin - browserClose
	total := 0.0
	for i, f := range files {
		for k := range f.tests {
			t := &files[i].tests[k]
			name := f.suite + " › " + t.title
			switch {
			case cause != nil && cause.browser.test == name:
				t.tries, t.broken = []testTry{{took: 11.9, failed: true}, {took: 11.6, failed: true}}, cause.browser
			case searchIsLate(run.Number) && name == lateSearch.test:
				t.tries, t.broken = []testTry{{took: 8.4, failed: true}, {took: 3.1}}, lateSearch
			default:
				total += weight(f.path, t.title)
				continue
			}
			for _, try := range t.tries {
				left -= try.took
			}
		}
	}
	at := browserBegin
	for i, f := range files {
		for k := range f.tests {
			t := &files[i].tests[k]
			if t.tries == nil {
				t.tries = []testTry{{took: milli(weight(f.path, t.title) * left / total)}}
			}
			for n := range t.tries {
				t.tries[n].at = milli(at)
				at += t.tries[n].took
			}
		}
	}
	return files
}

func unitRun(seconds float64) []testFile {
	files := copyOf(unitList())
	weights, total := make([]float64, len(files)), 0.0
	for i, f := range files {
		weights[i] = 1.2 + 0.11*float64(len(f.tests)) + weight(f.path)
		if strings.HasSuffix(f.path, ".tsx") {
			weights[i] += 5
		}
		total += weights[i]
	}
	order := make([]int, len(files))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return int(1e6 * (weights[b] - weights[a])) })
	free := make([]float64, unitWorkers)
	for _, i := range order {
		w := slices.Index(free, slices.Min(free))
		files[i].at, files[i].took = free[w], weights[i]
		free[w] += weights[i]
	}
	pace := (seconds - unitBegin - unitClose) / slices.Max(free)
	for i := range files {
		f := &files[i]
		f.at, f.took = milli(unitBegin+f.at*pace), milli(f.took*pace)
		share(f, 0.55)
	}
	return files
}

func apiRun(seconds float64) []testFile {
	files := copyOf(apiList())
	total := 0.0
	for _, f := range files {
		total += weight(f.path) + 4
	}
	at, left := apiBegin, seconds-apiBegin-apiClose
	for i := range files {
		f := &files[i]
		f.at, f.took = milli(at), milli((weight(f.path)+4)*left/total)
		at += f.took
		share(f, 0.94)
	}
	return files
}

func share(f *testFile, part float64) {
	total := 0.0
	for _, t := range f.tests {
		total += weight(f.path, t.title)
	}
	at := f.at + f.took*(1-part)
	for i := range f.tests {
		t := &f.tests[i]
		d := milli(weight(f.path, t.title) * f.took * part / total)
		t.tries = []testTry{{at: milli(at), took: d}}
		at += d
	}
}
