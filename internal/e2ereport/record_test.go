package e2ereport

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func splitRecordOf(shard, of int, more string) string {
	return fmt.Sprintf(`{"schema":1,"plan":"0126","task":"e2e","shard":%d,"of":%d,"version":"1.65.2","exit_code":0,"wall_ms":1%s}`, shard, of, more)
}

func TestTheShardOfASplitPlaywrightSuiteIsInTheRecordNextToIt(t *testing.T) {
	t.Parallel()
	const emptyReport = `{"suites":[]}` + "\n"
	report := func(spec string) string { return strings.ReplaceAll(playwrightJSON, "a.spec.ts", spec) }
	shards := []map[string]string{
		{"report.json": report("a.spec.ts"), "record.json": splitRecordOf(0, 3, "")},
		{"record.json": splitRecordOf(1, 3, ""), "report.json": report("b.spec.ts")},
		{"report.json": emptyReport, "record.json": splitRecordOf(2, 3, `,"empty":true`)},
	}
	together := map[string]string{}
	for i, files := range shards {
		for name, body := range files {
			together[fmt.Sprintf(".vtc/playwright/%d/%s", i, name)] = body
		}
	}
	upload := func(files ...map[string]string) (out []*Artifact) {
		for i, f := range files {
			out = append(out, collect(t, int64(i+1), fmt.Sprintf("playwright-%d", i), archive(t, f)))
		}
		return out
	}
	with := func(files map[string]string, name, body string) map[string]string {
		files = maps.Clone(files)
		files[name] = body
		return files
	}
	for name, c := range map[string]struct {
		in                 []*Artifact
		reported, missing  []int
		tests, firstTestOn int
	}{
		"each shard":                   {upload(shards...), []int{1, 2, 3}, []int{}, 6, 1},
		"all shards in one artifact":   {upload(together), []int{1, 2, 3}, []int{}, 6, 1},
		"the empty shard left none":    {upload(shards[:2]...), []int{1, 2}, []int{3}, 6, 1},
		"a shard with tests left none": {upload(shards[1:]...), []int{2, 3}, []int{1}, 3, 2},
		"an empty report of a shard that is not empty": {
			upload(shards[0], shards[1], with(shards[2], "record.json", splitRecordOf(2, 3, ""))), []int{1, 2}, []int{3}, 6, 1,
		},
		"the report names its own": {
			upload(with(shards[0], "report.json", strings.Replace(playwrightJSON, `"shard":null`, `"shard":{"current":2,"total":2}`, 1))), []int{2}, []int{1}, 3, 2,
		},
		"a blob report next to it": {
			upload(map[string]string{"0/blob.zip": string(archive(t, map[string]string{BlobEntry: unsharded(t)})), "0/record.json": splitRecordOf(1, 2, "")}), []int{2}, []int{1}, 6, 2,
		},
		"no record":              {upload(map[string]string{"report.json": playwrightJSON}), nil, nil, 3, 0},
		"a record elsewhere":     {upload(map[string]string{"a/report.json": playwrightJSON, "b/record.json": splitRecordOf(0, 3, "")}), nil, nil, 3, 0},
		"a later record":         {upload(with(shards[0], "record.json", strings.Replace(splitRecordOf(0, 3, ""), `"schema":1`, `"schema":2`, 1))), nil, nil, 3, 0},
		"a shard out of range":   {upload(with(shards[0], "record.json", splitRecordOf(3, 3, ""))), nil, nil, 3, 0},
		"a record without shard": {upload(with(shards[0], "record.json", `{"schema":1,"of":3}`)), nil, nil, 3, 0},
		"a record of other work": {upload(with(shards[0], "record.json", splitRecordOf(0, 3, `,"packages":["`+strings.Repeat("a", sniffBytes)+`"]`))), nil, nil, 3, 0},
	} {
		got, notes := run(t, c.in...)
		if got.Run.Totals.Tests != c.tests {
			t.Errorf("%s: totals = %+v", name, got.Run.Totals)
		}
		lacks := slices.Contains(got.Run.Unavailable, model.E2ELacksShards)
		if s := got.Run.Shards; (s != nil) != (c.reported != nil) || lacks != (s == nil) || s != nil && (!slices.Equal(s.Reported, c.reported) || !slices.Equal(s.Missing, c.missing)) {
			t.Errorf("%s: shards = %+v, unavailable %v", name, s, got.Run.Unavailable)
		}
		if hasNote(notes, model.SkipMissingShard, 1) != slices.Contains(c.missing, 1) || hasNote(notes, model.SkipMissingShard, 3) != slices.Contains(c.missing, 3) {
			t.Errorf("%s: notes = %+v", name, notes)
		}
		first := got.Tests[0]
		if first.Attempts[0].Shard != c.firstTestOn || (len(first.Test.Shards) == 1) != (c.firstTestOn > 0) {
			t.Errorf("%s: test on %v, attempt on %d", name, first.Test.Shards, first.Attempts[0].Shard)
		}
		if got.Run.DurationMS == nil {
			t.Errorf("%s: an empty shard hides the times of the others", name)
		}
	}
	if got, _ := run(t, upload(map[string]string{"junit.xml": playwrightJUnit, "record.json": splitRecordOf(0, 3, "")})...); got.Run.Shards != nil || !got.Run.Limited {
		t.Errorf("a JUnit file alone stays as it was: %+v", got.Run)
	}
	if runs, _ := Build("run", upload(map[string]string{"report.json": emptyReport})); len(runs) != 0 {
		t.Errorf("an empty report alone is no run: %+v", runs)
	}
}
