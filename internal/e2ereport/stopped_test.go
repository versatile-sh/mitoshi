package e2ereport

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const why = "stopped after 1 failed spec, as max-failures says"

func stopped(t testing.TB, doc string, specs ...string) string {
	t.Helper()
	list, err := json.Marshal(specs)
	if err != nil {
		t.Fatal(err)
	}
	at := strings.LastIndex(doc, "]")
	doc = doc[:at+1] + `, "not_run": {"reason": "` + why + `", "specs": ` + string(list) + `, "saved_ms": 4200}` + doc[at+1:]
	if !json.Valid([]byte(doc)) {
		t.Fatalf("bad document: %s", doc)
	}
	return doc
}

func neverStarted(run model.E2ERun) (out []string) {
	for _, s := range run.Specs {
		if s.NotRunReason != "" {
			out = append(out, fmt.Sprintf("%s [%s] on %v: %s", s.Path, s.Project, s.Shards, s.NotRunReason))
		}
	}
	return out
}

func TestSpecsAShardNeverStartedAreShownAsNotRun(t *testing.T) {
	t.Parallel()
	whole := golden(t, "vtc/rerun/shard-1/results.json")
	before, _ := run(t, collect(t, 1, "rerun-shard-1", archive(t, map[string]string{"results.json": whole})))
	a := collect(t, 1, "rerun-shard-1", archive(t, map[string]string{"results.json": stopped(t, whole, "once/third.cy.js", "once/fourth.cy.js", "once/third.cy.js", "")}))
	got, notes := run(t, a)
	if want := []string{"once/fourth.cy.js [electron] on [2]: " + why, "once/third.cy.js [electron] on [2]: " + why}; !slices.Equal(neverStarted(got.Run), want) {
		t.Errorf("never started = %q, want %q", neverStarted(got.Run), want)
	}
	if !slices.ContainsFunc(notes, func(n model.CoverageNote) bool {
		return n.Reason == model.SkipNeverStarted && n.Shard == 2 && n.Count == 2 && n.Framework == model.E2ECypress
	}) {
		t.Errorf("notes = %+v", notes)
	}
	for _, s := range got.Run.Specs {
		if s.NotRunReason != "" && (s.Totals.Tests != 0 || s.StartedAt != nil || s.DurationMS != 0 || len(s.Runs) != 0) {
			t.Errorf("a spec that never started has results: %+v", s)
		}
	}
	got.Run.Specs = slices.DeleteFunc(got.Run.Specs, func(s model.E2ESpec) bool { return s.NotRunReason != "" })
	if !reflect.DeepEqual(got.Run, before.Run) {
		t.Errorf("the rest of the run changed:\n%+v\n%+v", got.Run, before.Run)
	}
	if n := len(Cases(a, false)); n != 2 {
		t.Errorf("%d cases for the rankings, want the 2 tests that ran", n)
	}
}

func TestASpecThatAnyMachineRanIsNotShownAsNotRun(t *testing.T) {
	t.Parallel()
	first, second := golden(t, "vtc/rerun/shard-0/results.json"), golden(t, "vtc/rerun/shard-1/results.json")
	on := func(id int64, name, doc string) *Artifact {
		return collect(t, id, name, archive(t, map[string]string{"results.json": doc}))
	}
	for name, in := range map[string][]*Artifact{
		"itself":                    {on(1, "one", stopped(t, first, "once/other.cy.js"))},
		"another machine":           {on(1, "one", first), on(2, "two", stopped(t, second, "once/other.cy.js"))},
		"another, before":           {on(2, "two", stopped(t, second, "once/other.cy.js")), on(1, "one", first)},
		"one of an unknown browser": {on(1, "one", first), on(2, "two", stopped(t, `{"schema": 1, "runner": "cypress", "shard": 1, "of": 2, "specs": []}`, "once/other.cy.js"))},
	} {
		got, notes := run(t, in...)
		if n := neverStarted(got.Run); len(n) != 0 || !slices.ContainsFunc(notes, func(n model.CoverageNote) bool { return n.Reason == model.SkipNeverStarted && n.Count == 1 }) {
			t.Errorf("%s: never started = %q, notes %+v", name, n, notes)
		}
	}
	got, _ := run(t, on(1, "one", first), on(2, "two", stopped(t, strings.ReplaceAll(second, `"electron"`, `"chrome"`), "once/other.cy.js")))
	if want := []string{"once/other.cy.js [chrome] on [2]: " + why}; !slices.Equal(neverStarted(got.Run), want) {
		t.Errorf("in another browser: %q, want %q", neverStarted(got.Run), want)
	}
}

func TestALaterAttemptThatStartsASpecReplacesTheReason(t *testing.T) {
	t.Parallel()
	first := collect(t, 2, "rerun-shard-1-attempt-1", archive(t, map[string]string{
		"results.json": stopped(t, golden(t, "vtc/rerun/shard-1/results.json"), "once/third.cy.js"), "record.json": golden(t, "vtc/rerun/shard-1/record.json"),
	}))
	first.Attempt = 1
	if got, notes := run(t, before(first), shardOf(t, 1, 2, "shard-1-again")); len(neverStarted(got.Run)) != 0 || hasNote(notes, model.SkipNeverStarted, 2) {
		t.Errorf("never started = %q, notes %+v", neverStarted(got.Run), notes)
	}
	got, _ := run(t, before(first))
	i := slices.IndexFunc(got.Run.Specs, func(s model.E2ESpec) bool { return s.NotRunReason != "" })
	if i < 0 || got.Run.Specs[i].FromAttempt != 1 || got.Run.Carried[0].Specs != 2 {
		t.Errorf("specs = %+v, carried %+v", got.Run.Specs, got.Run.Carried)
	}
}

func TestAShardThatStartedNothingKeepsItsList(t *testing.T) {
	t.Parallel()
	doc := stopped(t, `{"schema": 1, "runner": "cypress", "shard": 0, "of": 1, "specs": []}`, `once\a.cy.js`, "./once/b.cy.js")
	got, _ := run(t, collect(t, 1, "cypress", archive(t, map[string]string{"results.json": strings.Replace(doc, why, " ", 1)})))
	if want := []string{"once/a.cy.js [] on [1]: the report gives no reason", "once/b.cy.js [] on [1]: the report gives no reason"}; !slices.Equal(neverStarted(got.Run), want) {
		t.Errorf("never started = %q, want %q", neverStarted(got.Run), want)
	}
	for _, odd := range []string{`null`, `{}`, `{"specs": null}`, `{"specs": [], "more": {"a": [1]}}`} {
		doc := `{"schema": 1, "runner": "cypress", "shard": 0, "of": 1, "specs": [], "not_run": ` + odd + `}`
		if got, notes := run(t, collect(t, 1, "cypress", archive(t, map[string]string{"results.json": doc}))); len(neverStarted(got.Run)) != 0 || len(notes) != 0 {
			t.Errorf("%s: never started = %q, notes %+v", odd, neverStarted(got.Run), notes)
		}
	}
}

func TestTheListOfSpecsThatNeverStartedIsBounded(t *testing.T) {
	t.Parallel()
	specs := make([]string, 12000)
	for i := range specs {
		specs[i] = fmt.Sprintf("%d%s.cy.js", i, strings.Repeat("/0", 240))
	}
	a := collect(t, 1, "cypress", archive(t, map[string]string{"results.json": stopped(t, golden(t, "vtc/rerun/shard-1/results.json"), specs...)}))
	size := 0
	for _, key := range a.Reports[0].NotStarted.Specs {
		size += len(key)
	}
	if size == 0 || size > maxKept {
		t.Errorf("one artifact keeps %d MB of names", size>>20)
	}
	held := NewRun()
	held.Add(a, true)
	size = 0
	for _, key := range held.Artifacts[0].Reports[0].NotStarted.Specs {
		size += len(key)
	}
	if size > maxRunResults || held.Weight() < size {
		t.Errorf("a run keeps %d MB of names and counts %d MB", size>>20, held.Weight()>>20)
	}
	if _, notes := run(t, held.Artifacts...); !slices.ContainsFunc(notes, func(n model.CoverageNote) bool { return n.Reason == model.SkipTruncated }) {
		t.Errorf("notes = %+v", notes)
	}
}
