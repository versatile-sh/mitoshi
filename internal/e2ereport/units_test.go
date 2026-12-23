package e2ereport

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const unitsGolden = "units.golden"

func filesUnder(t testing.TB, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		raw, err := os.ReadFile(p)
		rel, _ := filepath.Rel(dir, p)
		files[filepath.ToSlash(rel)] = string(raw)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func realUnits(t testing.TB, name string, only ...string) []*Artifact {
	t.Helper()
	uploads := map[string]map[string]string{}
	for file, body := range filesUnder(t, filepath.Join("testdata", "units", filepath.FromSlash(name))) {
		shard, rest, nested := strings.Cut(file, "/")
		if !nested {
			shard, rest = "0", file
		}
		if len(only) > 0 && !slices.Contains(only, rest) {
			continue
		}
		if uploads[shard] == nil {
			uploads[shard] = map[string]string{}
		}
		uploads[shard][rest] = body
	}
	var out []*Artifact
	for i, shard := range sortedKeys(uploads) {
		out = append(out, collect(t, int64(i+1), "results-"+shard, archive(t, uploads[shard])))
	}
	return out
}

func optional(n *int) string {
	if n == nil {
		return "?"
	}
	return strconv.Itoa(*n)
}

func took(ms *int64) string {
	if ms == nil {
		return "?"
	}
	return strconv.FormatInt(*ms, 10) + " ms"
}

func describe(b *strings.Builder, got model.E2ERunRecord) {
	r, start := got.Run, "?"
	if r.StartedAt != nil {
		start = r.StartedAt.Format("2006-01-02T15:04:05.000Z07:00")
	}
	fmt.Fprintf(b, "%s from %s, status %q, start %s, %s\n", r.Framework, r.Source, r.Status, start, took(r.DurationMS))
	fmt.Fprintf(b, "  %d tests: %d passed, %d failed, %s flaky, %d skipped, %s not run\n", r.Totals.Tests, r.Totals.Passed, r.Totals.Failed, optional(r.Totals.Flaky), r.Totals.Skipped, optional(r.Totals.NotRun))
	fmt.Fprintf(b, "  cannot tell: %s\n", strings.Join(r.Unavailable, ", "))
	if r.Shards != nil {
		fmt.Fprintf(b, "  shards %v of %d, missing %v\n", r.Shards.Reported, r.Shards.Total, r.Shards.Missing)
	}
	for _, s := range r.Specs {
		fmt.Fprintf(b, "  %s %q %s\n", model.StackOf(r.Framework).Unit, s.Path, strings.TrimSpace(s.Project+" "+took(&s.DurationMS)))
		for _, x := range s.Runs {
			fmt.Fprintf(b, "    on %s at %s for %d ms, failed %t\n", x.Machine, x.StartedAt.Format("15:04:05.000"), x.DurationMS, x.Failed)
		}
		for _, x := range got.Tests {
			if x.Test.Spec == s.Path && x.Test.Project == s.Project {
				describeTest(b, x)
			}
		}
	}
	for _, g := range r.FailureGroups {
		fmt.Fprintf(b, "  cause %s of %d: %q\n", g.ID, g.Count, g.Message)
	}
}

func describeTest(b *strings.Builder, x model.E2ETestRecord) {
	fmt.Fprintf(b, "    %-7s %q", x.Test.Outcome, x.Test.TitlePath)
	if len(x.Test.Tags) > 0 {
		fmt.Fprintf(b, " tags %q", x.Test.Tags)
	}
	if x.Test.Line > 0 {
		fmt.Fprintf(b, " line %d", x.Test.Line)
	}
	fmt.Fprintf(b, " %s\n", took(x.Test.DurationMS))
	for _, a := range x.Attempts {
		fmt.Fprintf(b, "      retry %d repeat %d %s on %s, %s\n", a.Retry, a.Repeat, a.Status, a.Machine, took(a.DurationMS))
		for _, e := range a.Errors {
			fmt.Fprintf(b, "        %s:%d %q and %d bytes of stack\n", e.File, e.Line, e.Message, len(e.Stack))
		}
	}
}

func TestReportsOfRealToolsAreReadAsTheyRan(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	show := func(name string, arts []*Artifact) {
		runs, notes := Build("run", arts)
		fmt.Fprintf(&b, "== %s\n", name)
		for _, r := range runs {
			describe(&b, r)
		}
		for _, n := range notes {
			fmt.Fprintf(&b, "  note %+v\n", n)
		}
	}
	sets, err := os.ReadDir(filepath.Join("testdata", "units"))
	if err != nil {
		t.Fatal(err)
	}
	for _, set := range sets {
		if !set.IsDir() {
			show(set.Name(), []*Artifact{collect(t, 1, set.Name(), []byte(golden(t, "units/"+set.Name())))})
			continue
		}
		formats := []string{}
		for file := range filesUnder(t, filepath.Join("testdata", "units", set.Name())) {
			if !strings.Contains(file, "/") {
				formats = append(formats, file)
			}
		}
		if slices.Sort(formats); len(formats) == 0 {
			show(set.Name(), realUnits(t, set.Name()))
		}
		for _, f := range formats {
			show(set.Name()+"/"+f, realUnits(t, set.Name(), f))
		}
	}
	for _, name := range []string{"jest.json", "nextest.xml", "sample.trx", "tap14.tap"} {
		show(name, []*Artifact{collect(t, 1, name, []byte(golden(t, "../../junit/testdata/"+name)))})
	}
	got, at := b.String(), filepath.Join("testdata", unitsGolden)
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.WriteFile(at, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want := strings.Split(golden(t, unitsGolden), "\n")
	for i, l := range strings.Split(got, "\n") {
		if i >= len(want) || want[i] != l {
			t.Fatalf("line %d of %s:\n got %s\nwant %s", i+1, at, l, want[min(i, len(want)-1)])
		}
	}
}

func renamed(arts []*Artifact, prefix string, from int64) []*Artifact {
	for i, a := range arts {
		a.ID, a.Name = from+int64(i), prefix+a.Name
	}
	return arts
}

func TestOneSuiteInTwoFormatsCountsOnce(t *testing.T) {
	t.Parallel()
	alone := func(arts []*Artifact) model.E2ERun {
		got, _ := run(t, arts...)
		return got.Run
	}
	for name, c := range map[string]struct {
		rich  []*Artifact
		plain func() []*Artifact
	}{
		"go":            {realUnits(t, "go", "test.jsonl"), func() []*Artifact { return realUnits(t, "go", "junit.xml") }},
		"go with rerun": {realUnits(t, "go-rerun", "test.jsonl"), func() []*Artifact { return realUnits(t, "go-rerun", "junit.xml") }},
		"node":          {realUnits(t, "node", "junit.xml"), func() []*Artifact { return realUnits(t, "node", "results.tap") }},
		"vitest":        {realUnits(t, "vitest", "results.json"), func() []*Artifact { return realUnits(t, "vitest", "junit.xml") }},
		"pytest":        {realUnits(t, "vtc-pytest-failing"), func() []*Artifact { return realUnits(t, "pytest-failing") }},
		"rspec":         {realUnits(t, "vtc-rspec-failing"), func() []*Artifact { return realUnits(t, "rspec-failing") }},
		"java":          {realUnits(t, "vtc-gradle-failing"), func() []*Artifact { return realUnits(t, "gradle-failing") }},
		"dotnet":        {realUnits(t, "vtc-dotnet-failing"), func() []*Artifact { return realUnits(t, "dotnet-failing") }},
		"rust":          {realUnits(t, "vtc-nextest-flaky"), func() []*Artifact { return realUnits(t, "nextest-flaky") }},
		"webdriverio":   {realUnits(t, "vtc-wdio-failing"), func() []*Artifact { return realUnits(t, "wdio-failing") }},
	} {
		want := alone(c.rich)
		for _, order := range []string{"rich first", "plain first"} {
			plain := renamed(c.plain(), "plain-", 100)
			all := append(slices.Clone(c.rich), plain...)
			if order == "plain first" {
				all = append(plain, c.rich...)
			}
			got, notes := run(t, all...)
			if !reflect.DeepEqual(got.Run.Totals, want.Totals) || got.Run.Source != want.Source || len(notes) != 0 {
				t.Errorf("%s, %s: %+v from %s, want %+v from %s, notes %+v", name, order, got.Run.Totals, got.Run.Source, want.Totals, want.Source, notes)
			}
			if !reflect.DeepEqual(got.Run.FailureGroups, want.FailureGroups) || !reflect.DeepEqual(got.Run.Specs, want.Specs) {
				t.Errorf("%s, %s: the causes or the %ss changed", name, order, model.StackOf(want.Framework).Unit)
			}
		}
	}
}

func unitJUnit(class string, cases ...string) string {
	return `<testsuites><testsuite name="` + class + `" timestamp="2026-12-20T10:00:00Z" time="1.5">` + strings.Join(cases, "") + `</testsuite></testsuites>`
}

func passes(class, name string) string {
	return `<testcase classname="` + class + `" name="` + name + `" time="0.5"/>`
}

func fails(class, name, why string) string {
	return `<testcase classname="` + class + `" name="` + name + `" time="0.5"><failure message="` + why + `">` + why + `</failure></testcase>`
}

func TestAFailureOfThePoorerFormatIsNotHidden(t *testing.T) {
	t.Parallel()
	class := "example.com/shop/price"
	doc := strings.Replace(unitJUnit(class, fails(class, "TestRound", "boom"), passes(class, "TestAgain"), passes(class, "TestOnlyHere")), "<testcase", `<properties><property name="go.version" value="go1.27"/></properties><testcase`, 1)
	got, _ := run(t, append(realUnits(t, "go", "test.jsonl"), collect(t, 9, "junit", archive(t, map[string]string{"junit.xml": doc})))...)
	totals := got.Run.Totals
	if totals.Tests != 15 || totals.Failed != 5 || totals.Flaky != nil {
		t.Errorf("totals = %+v, want the test the JUnit file alone knows and its failure", totals)
	}
	round := find(t, got, "", "TestRound")
	if round.Test.Outcome != model.E2EFailed || !round.Test.Duplicate || len(round.Attempts) != 2 {
		t.Errorf("TestRound = %+v with %d attempts", round.Test, len(round.Attempts))
	}
}

func TestAMatrixShowsWhereATestFailed(t *testing.T) {
	t.Parallel()
	class := "shop.CartTest"
	leg := func(id int64, os string, adds string) *Artifact {
		return collect(t, id, "junit-"+os, archive(t, map[string]string{"TEST-shop.CartTest.xml": strings.Replace(unitJUnit(class, adds, passes(class, "removes")), "10:00:00", "10:00:0"+strconv.Itoa(int(id)), 1)}))
	}
	got, notes := run(t, leg(1, "linux", passes(class, "adds")), leg(2, "windows", fails(class, "adds", "boom")), leg(3, "macos", passes(class, "adds")))
	adds := find(t, got, "", "adds")
	if got.Run.Totals.Tests != 2 || got.Run.Totals.Failed != 1 || adds.Test.Outcome != model.E2EFailed {
		t.Fatalf("run = %+v, adds = %+v", got.Run.Totals, adds.Test)
	}
	var on []string
	for _, a := range adds.Attempts {
		on = append(on, a.Machine+" "+a.Status)
	}
	if want := []string{"junit-linux passed", "junit-windows failed", "junit-macos passed"}; !slices.Equal(on, want) {
		t.Errorf("attempts on %v, want %v", on, want)
	}
	if removes := find(t, got, "", "removes"); !removes.Test.Duplicate || len(removes.Attempts) != 0 {
		t.Errorf("a test that passed everywhere = %+v with %d attempts", removes.Test, len(removes.Attempts))
	}
	if len(notes) != 1 || notes[0].Reason != model.SkipDuplicateTest {
		t.Errorf("notes = %+v", notes)
	}
	same, notes := run(t, leg(1, "linux", passes(class, "adds")), renamed([]*Artifact{leg(1, "linux", passes(class, "adds"))}, "copy-of-", 7)[0])
	if x := find(t, same, "", "adds"); x.Test.Duplicate || len(notes) != 0 {
		t.Errorf("one file uploaded twice = %+v, notes %+v", x.Test, notes)
	}
}

func TestTheFilesOfOneSuiteAreOneReport(t *testing.T) {
	t.Parallel()
	files := map[string]string{}
	for i := range 40 {
		class := fmt.Sprintf("shop.part%d.CartTest", i%2)
		name := fmt.Sprintf("module-%d/build/test-results/test/TEST-%s.%d.xml", i%2, class, i)
		files[name] = strings.Replace(unitJUnit(class, passes(class, fmt.Sprintf("test%d", i))), "10:00:00", fmt.Sprintf("10:00:%02d", i), 1)
	}
	a := collect(t, 1, "test-results", archive(t, files))
	if len(a.Reports) != 1 || len(a.Reports[0].Tests) != 40 || a.Reports[0].Framework != model.StackJava {
		t.Fatalf("%d reports, first of %d tests in %s", len(a.Reports), len(a.Reports[0].Tests), a.Reports[0].Framework)
	}
	got, _ := run(t, a)
	if at := got.Run.StartedAt; at == nil || at.Second() != 0 || *got.Run.DurationMS != 40500 || len(got.Run.Specs) != 2 || got.Run.Specs[0].Runs[0].Machine != "test-results" {
		t.Errorf("run from %v for %d ms, specs %+v", at, known(got.Run.DurationMS), got.Run.Specs)
	}
}

func TestAPlainFileTakesTheStackOfItsNeighbours(t *testing.T) {
	t.Parallel()
	plain, trx := unitJUnit("Calc", passes("Calc", "Adds")), golden(t, "../../junit/testdata/sample.trx")
	for name, c := range map[string]struct {
		files map[string]string
		want  []string
	}{
		"alone":              {map[string]string{"a.xml": plain}, []string{model.StackJUnit}},
		"one neighbour":      {map[string]string{"a.xml": plain, "out/b.trx": trx}, []string{model.StackDotnet}},
		"several, one near":  {map[string]string{"x/a.xml": plain, "x/b.trx": trx, "y/c.tap": golden(t, "units/node/results.tap")}, []string{model.StackDotnet, model.StackNode}},
		"several, none near": {map[string]string{"a.xml": plain, "x/b.trx": trx, "y/c.tap": golden(t, "units/node/results.tap")}, []string{model.StackDotnet, model.StackJUnit, model.StackNode}},
	} {
		runs, _ := Build("run", []*Artifact{collect(t, 1, "results", archive(t, c.files))})
		var got []string
		for _, r := range runs {
			got = append(got, r.Run.Framework)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

func TestAShardOfVTCNamesItself(t *testing.T) {
	t.Parallel()
	shard := func(i int) *Artifact {
		stream := golden(t, "units/go/test.jsonl")
		if i == 1 {
			stream = strings.ReplaceAll(stream, "example.com/shop/", "example.com/shop/other/")
		}
		record := fmt.Sprintf(`{"schema":1,"plan":"p","task":"test","shard":%d,"of":3,"packages":[%s{"name":"a","result":"pass"}]}`, i, strings.Repeat(`{"name":"a","result":"pass"},`, 2000))
		return collect(t, int64(i+1), fmt.Sprintf("test-shard-%d", i), archive(t, map[string]string{"record.json": record, "test.json": stream}))
	}
	got, notes := run(t, shard(0), shard(1))
	if s := got.Run.Shards; s == nil || s.Total != 3 || !slices.Equal(s.Reported, []int{1, 2}) || !hasNote(notes, model.SkipMissingShard, 3) {
		t.Errorf("shards = %+v, notes = %+v", s, notes)
	}
	if got.Run.Totals.Tests != 28 || slices.Contains(got.Run.Unavailable, model.E2ELacksShards) || !slices.Equal(got.Run.Tests[0].Shards, []int{1}) {
		t.Errorf("%d tests, first on %v, cannot tell %v", got.Run.Totals.Tests, got.Run.Tests[0].Shards, got.Run.Unavailable)
	}
}

func bigUnits(tests int, failed func(i int) bool) string {
	var b strings.Builder
	b.WriteString(`<testsuites>`)
	for i := range tests {
		if i%100 == 0 {
			if i > 0 {
				b.WriteString(`</testsuite>`)
			}
			fmt.Fprintf(&b, `<testsuite name="com.shop.part%d.CartTest" timestamp="2026-12-20T10:00:00Z" time="1">`, i/100)
		}
		class, name := fmt.Sprintf("com.shop.part%d.CartTest", i/100), fmt.Sprintf("addsTheItemNumber%dToTheCart", i)
		if failed(i) {
			b.WriteString(fails(class, name, "expected 1 but was "+strconv.Itoa(i%5)))
		} else {
			b.WriteString(passes(class, name))
		}
	}
	b.WriteString(`</testsuite></testsuites>`)
	return b.String()
}

// TestFiftyThousandTestsAreKeptAndEveryFailureAfterThem reads one report as large as a real one may be. What is cut after that is a rule
// about the limit, whatever it is, so an eighth of it shows the same.
func TestFiftyThousandTestsAreKeptAndEveryFailureAfterThem(t *testing.T) {
	t.Parallel()
	const units, more, most = maxUnits / eighth, 500 / eighth, moreFailed / eighth
	for name, c := range map[string]struct {
		part, tests, kept, failed int
		fails                     func(i int) bool
	}{
		"some of them failed": {1, maxUnits, maxUnits, 50, func(i int) bool { return i%1000 == 7 }},
		"the last failed":     {eighth, units + 2*more, units + more, more, func(i int) bool { return i >= units+more }},
		"all of them failed":  {eighth, units + 2*most, units + most, units + most, func(int) bool { return true }},
	} {
		a := collectPart(t, c.part, 1, "junit", archive(t, map[string]string{"junit.xml": bigUnits(c.tests, c.fails)}))
		held := runPart(c.part)
		held.Add(throughCache(t, a), false)
		runs, _ := Build("run", held.Artifacts)
		if name == "all of them failed" {
			if n := runs[0].Run.Totals.Failed; n < 15_000/eighth || n > c.kept || !hasNote(held.Artifacts[0].Notes, model.SkipTruncated, 0) {
				t.Errorf("%s: %d kept, notes %+v", name, n, held.Artifacts[0].Notes)
			}
			continue
		}
		if n := len(runs[0].Tests); n != c.kept || runs[0].Run.Totals.Failed != c.failed {
			t.Errorf("%s: %d tests kept, %+v", name, n, runs[0].Run.Totals)
		}
		if cut := hasNote(held.Artifacts[0].Notes, model.SkipTruncated, 0); cut != (c.tests > c.kept) {
			t.Errorf("%s: notes %+v", name, held.Artifacts[0].Notes)
		}
		explained := 0
		for _, g := range runs[0].Run.FailureGroups {
			explained += g.Count
		}
		if explained != c.failed {
			t.Errorf("%s: %d of %d failures have a cause", name, explained, c.failed)
		}
	}
}

func TestThreeMachinesOfALargeSuiteFitInOneRun(t *testing.T) {
	t.Parallel()
	const units = maxUnits / eighth
	held := runPart(eighth)
	for i, os := range []string{"linux", "macos", "windows"} {
		doc := bigUnits(units, func(n int) bool { return i == 2 && n == units-1 })
		held.Add(collectPart(t, eighth, int64(i+1), "junit-"+os, archive(t, map[string]string{"junit.xml": strings.ReplaceAll(doc, "10:00:00", "10:00:0"+strconv.Itoa(i))})), i < 2)
	}
	runs, _ := Build("run", held.Artifacts)
	if got := runs[0].Run.Totals; got.Tests != units || got.Failed != 1 {
		t.Errorf("totals = %+v", got)
	}
	if last := runs[0].Tests[slices.IndexFunc(runs[0].Tests, func(r model.E2ETestRecord) bool { return r.Test.Outcome == model.E2EFailed })]; len(last.Attempts) != 3 {
		t.Errorf("the test that failed on one machine has %d attempts", len(last.Attempts))
	}
}
