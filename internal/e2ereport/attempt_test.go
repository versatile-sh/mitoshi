package e2ereport

import (
	"encoding/json"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func shardOf(t testing.TB, id int64, attempt int, dir string) *Artifact {
	t.Helper()
	files := map[string]string{}
	for _, name := range []string{"results.json", "record.json"} {
		files[name] = golden(t, "vtc/rerun/"+dir+"/"+name)
	}
	a := collect(t, id, "rerun-"+dir, archive(t, files))
	a.Attempt = attempt
	return a
}

func before(a *Artifact) *Artifact {
	a.Earlier = true
	return a
}

func TestARealRerunTellsWhatItRanFromWhatItKept(t *testing.T) {
	t.Parallel()
	got, notes := run(t, before(shardOf(t, 3, 1, "shard-0")), shardOf(t, 1, 2, "shard-1-again"))
	r := got.Run
	if r.Totals.Tests != 4 || r.Totals.Passed != 4 || r.Ran == nil || r.Ran.Tests != 1 || r.Ran.Passed != 1 {
		t.Errorf("totals = %+v, of which this attempt ran %+v", r.Totals, r.Ran)
	}
	if want := []model.E2ECarried{{FromAttempt: 1, Shards: []int{1}, Specs: 2, Tests: 3}}; !reflect.DeepEqual(r.Carried, want) {
		t.Errorf("carried = %+v, want %+v", r.Carried, want)
	}
	if r.StartedAt == nil || !r.StartedAt.Equal(time.Date(2026, 12, 22, 2, 13, 23, 37e6, time.UTC)) || *r.DurationMS != 121 {
		t.Errorf("the run started at %v and took %v ms, want the one spec this attempt ran", r.StartedAt, known(r.DurationMS))
	}
	if r.Shards == nil || !slices.Equal(r.Shards.Reported, []int{1, 2}) || len(r.Shards.Missing) != 0 || len(notes) != 0 {
		t.Errorf("shards = %+v, notes = %+v", r.Shards, notes)
	}
	type spec struct {
		path        string
		fromAttempt int
		start       string
		took        int64
	}
	var specs []spec
	for _, s := range r.Specs {
		specs = append(specs, spec{s.Path, s.FromAttempt, s.StartedAt.Format("15:04:05.000"), s.DurationMS})
		if len(s.Runs) != 1 || s.Runs[0].FromAttempt != s.FromAttempt {
			t.Errorf("%s: machines = %+v", s.Path, s.Runs)
		}
	}
	if want := []spec{{"once/once.cy.js", 0, "02:13:23.037", 121}, {"once/other.cy.js", 1, "02:10:07.475", 64}, {"once/steady.cy.js", 1, "02:10:10.361", 348}}; !slices.Equal(specs, want) {
		t.Errorf("specs = %+v, want %+v", specs, want)
	}
	for _, x := range got.Tests {
		if ran := x.Test.Spec == "once/once.cy.js"; (x.Test.FromAttempt == 0) != ran || x.Test.Ran != nil || x.Attempts[0].FromAttempt != x.Test.FromAttempt {
			t.Errorf("%v is from attempt %d, its retries from %d", x.Test.TitlePath, x.Test.FromAttempt, x.Attempts[0].FromAttempt)
		}
	}
}

func TestTheFirstAttemptOfARunIsAsItWas(t *testing.T) {
	t.Parallel()
	got, _ := run(t, shardOf(t, 3, 1, "shard-0"), shardOf(t, 2, 1, "shard-1"))
	raw, err := json.Marshal(got.Run)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"from_attempt", `"ran"`, "carried"} {
		if strings.Contains(string(raw), field) {
			t.Errorf("the report of a first attempt has %s: %s", field, raw)
		}
	}
	if got.Run.Totals.Tests != 4 || got.Run.Totals.Failed != 1 || !got.Run.StartedAt.Equal(time.Date(2026, 12, 22, 2, 10, 7, 475e6, time.UTC)) || *got.Run.DurationMS != 3234 {
		t.Errorf("run = %s", raw)
	}
}

func TestTheLastRecordOfAShardCounts(t *testing.T) {
	t.Parallel()
	together := func(dirs ...string) *Artifact {
		files := map[string]string{}
		for i, dir := range dirs {
			for _, name := range []string{"results.json", "record.json"} {
				files[strconv.Itoa(i)+"/"+name] = golden(t, "vtc/rerun/"+dir+"/"+name)
			}
		}
		a := collect(t, 9, "all-shards", archive(t, files))
		a.Attempt = 2
		return a
	}
	for name, in := range map[string][]*Artifact{
		"names that tell nothing":        {before(shardOf(t, 3, 1, "shard-0")), before(shardOf(t, 2, 1, "shard-1")), shardOf(t, 1, 2, "shard-1-again")},
		"one upload of all attempts":     {together("shard-0", "shard-1", "shard-1-again")},
		"one upload in another order":    {together("shard-1-again", "shard-1", "shard-0")},
		"the shards and one of them all": {before(shardOf(t, 3, 1, "shard-0")), shardOf(t, 1, 2, "shard-1-again"), together("shard-0", "shard-1-again")},
	} {
		got, notes := run(t, in...)
		r := got.Run
		if r.Totals.Tests != 4 || r.Totals.Passed != 4 || r.Ran == nil || r.Ran.Tests != 1 || len(r.Carried) != 1 || r.Carried[0].Tests != 3 || !slices.Equal(r.Carried[0].Shards, []int{1}) {
			t.Errorf("%s: totals %+v, ran %+v, carried %+v", name, r.Totals, r.Ran, r.Carried)
		}
		if *r.DurationMS != 121 || len(r.Shards.Missing) != 0 || len(notes) != 0 {
			t.Errorf("%s: %d ms, shards %+v, notes %+v", name, *r.DurationMS, r.Shards, notes)
		}
	}
}

func TestATestThatOneOfItsMachinesRanAgain(t *testing.T) {
	t.Parallel()
	on := func(name string, attempt int, status, start string, took int) *Artifact {
		a := collect(t, int64(attempt), name, archive(t, map[string]string{"report.json": `{"config":{"rootDir":"/w","version":"1.66.1"},"suites":[{"title":"a.spec.ts","file":"a.spec.ts","specs":[
{"title":"adds","tests":[{"expectedStatus":"passed","projectName":"chromium","results":[{"status":"` + status + `","retry":0,"duration":` + strconv.Itoa(took) + `,"startTime":"` + start + `","errors":[]}]}]}]}],
"errors":[],"stats":{"startTime":"` + start + `","duration":` + strconv.Itoa(took) + `}}`}))
		a.Attempt = attempt
		return a
	}
	linux, windows := before(on("playwright-linux", 1, "failed", "2026-12-20T10:00:00Z", 9000)), on("playwright-windows", 2, "passed", "2026-12-20T11:00:00Z", 700)
	got, _ := run(t, linux, windows)
	x := got.Tests[0]
	if x.Test.Outcome != model.E2EFailed || x.Test.FromAttempt != 0 || !reflect.DeepEqual(x.Test.Ran, &model.E2ERan{Outcome: model.E2EPassed, DurationMS: ptr(int64(700)), Retries: ptr(0)}) {
		t.Errorf("test = %+v, this attempt = %+v", x.Test, x.Test.Ran)
	}
	r := got.Run
	if r.Totals.Failed != 1 || r.Ran == nil || r.Ran.Passed != 1 || r.Ran.Failed != 0 || !reflect.DeepEqual(r.Carried, []model.E2ECarried{{FromAttempt: 1, Shards: []int{}}}) {
		t.Errorf("totals %+v, ran %+v, carried %+v", r.Totals, r.Ran, r.Carried)
	}
	if *r.DurationMS != 700 || r.Specs[0].FromAttempt != 0 || !r.Specs[0].StartedAt.Equal(*r.StartedAt) {
		t.Errorf("the run took %d ms, its spec started at %v", *r.DurationMS, r.Specs[0].StartedAt)
	}
	from := []int{}
	for _, a := range x.Attempts {
		from = append(from, a.FromAttempt)
	}
	if slices.Sort(from); !slices.Equal(from, []int{0, 1}) {
		t.Errorf("its executions are of the attempts %v", from)
	}
}

func TestAnAttemptThatRanNothingHasNoTimes(t *testing.T) {
	t.Parallel()
	got, _ := run(t, before(shardOf(t, 3, 1, "shard-0")), before(shardOf(t, 1, 2, "shard-1-again")))
	r := got.Run
	if r.StartedAt != nil || r.DurationMS != nil || r.Ran == nil || r.Ran.Tests != 0 || r.Totals.Tests != 4 {
		t.Errorf("started %v, took %v, ran %+v of %+v", r.StartedAt, r.DurationMS, r.Ran, r.Totals)
	}
	if want := []model.E2ECarried{{FromAttempt: 1, Shards: []int{1}, Specs: 2, Tests: 3}, {FromAttempt: 2, Shards: []int{2}, Specs: 1, Tests: 1}}; !reflect.DeepEqual(r.Carried, want) {
		t.Errorf("carried = %+v, want %+v", r.Carried, want)
	}
}

func TestASpecOfNoEarlierAttemptRan(t *testing.T) {
	t.Parallel()
	doc := golden(t, "vtc/rerun/shard-1-again/results.json")
	for _, from := range []string{"0", "-1", "2", "3", "99999999999999999999", "null"} {
		a := collect(t, 1, "rerun", archive(t, map[string]string{"results.json": strings.Replace(doc, `"from_attempt": 1`, `"from_attempt": `+from, 1), "record.json": golden(t, "vtc/rerun/shard-1-again/record.json")}))
		a.Attempt = 2
		if got, _ := run(t, a); got.Run.Totals.Tests != 2 || got.Run.Ran != nil || got.Run.Carried != nil {
			t.Errorf("from_attempt %s: ran %+v, carried %+v", from, got.Run.Ran, got.Run.Carried)
		}
	}
}

func TestTheRankingsReadACarriedResultOnce(t *testing.T) {
	t.Parallel()
	names := map[string]int{}
	for _, a := range []*Artifact{shardOf(t, 3, 0, "shard-0"), shardOf(t, 2, 0, "shard-1"), shardOf(t, 1, 0, "shard-1-again")} {
		for _, c := range Cases(a, false) {
			names[c.Suite+" "+string(c.Status)]++
		}
	}
	if want := map[string]int{"once/other.cy.js passed": 2, "once/once.cy.js failed": 1, "once/once.cy.js passed": 1, "once/steady.cy.js passed": 1}; !reflect.DeepEqual(names, want) {
		t.Errorf("cases = %v, want %v", names, want)
	}
	alone := Cases(collect(t, 4, "no-record", archive(t, map[string]string{"results.json": golden(t, "vtc/rerun/shard-1-again/results.json")})), false)
	if len(alone) != 1 || alone[0].Suite != "once/once.cy.js" {
		t.Errorf("cases of a folder without a record = %+v", alone)
	}
}
