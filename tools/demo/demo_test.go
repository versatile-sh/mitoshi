package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const committed = "../../web/public/demo"

func written(t *testing.T) map[string][]byte {
	t.Helper()
	dir := t.TempDir()
	pictures, err := filepath.Glob(filepath.Join(committed, "media/shop/*"))
	if err != nil || len(pictures) == 0 {
		t.Fatalf("%d pictures of the shop, %v", len(pictures), err)
	}
	names := []string{"run.json", "logs.json", "pr/712.json", "pr/709.json", "pr/704.json"}
	for _, picture := range pictures {
		names = append(names, "media/shop/"+filepath.Base(picture))
	}
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(committed, name))
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := run(dir, "", io.Discard); err != nil {
		t.Fatal(err)
	}
	return filesUnder(t, dir)
}

func TestTwoRunsWriteTheSameFiles(t *testing.T) {
	t.Parallel()
	first, second := written(t), written(t)
	if len(first) != len(second) {
		t.Fatalf("%d files, then %d", len(first), len(second))
	}
	for name, data := range first {
		if !bytes.Equal(data, second[name]) {
			t.Errorf("%s differs between two runs", name)
		}
	}
}

func TestSweepRemovesOnlyWhatAnEarlierRunLeft(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for _, name := range []string{"fleet/gone/runs.json", "fleet/kept/runs.json", "logs/5031808634500.txt", "logs/155229212801.txt", "samples/5031808634500.json"} {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	g := &writer{dir: dir, names: map[string]bool{"fleet/kept/runs.json": true}}
	if g.sweep(); g.err != nil {
		t.Fatal(g.err)
	}
	left, err := filepath.Glob(filepath.Join(dir, "*", "*.*"))
	if err != nil || len(left) != 1 || filepath.Base(left[0]) != "155229212801.txt" {
		t.Errorf("left %v, %v", left, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "fleet/kept/runs.json")); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "fleet/gone/runs.json")); err == nil {
		t.Error("the file of a repository that left the fleet is still there")
	}
}

func TestTheFleetIsWholeAndInsideTheWindow(t *testing.T) {
	t.Parallel()
	w, err := simulate(committed)
	if err != nil {
		t.Fatal(err)
	}
	if len(w.repos) != 9 {
		t.Fatalf("%d repositories, want 9", len(w.repos))
	}
	health := map[string]bool{}
	numbers := map[int]string{}
	for _, r := range w.repos {
		rows := w.rows[r.full]
		if len(rows) == 0 || len(rows) > rowsPerRepo {
			t.Errorf("%s has %d rows", r.full, len(rows))
		}
		for _, row := range rows {
			if row.CreatedAt.Before(start) || row.CreatedAt.After(now) {
				t.Errorf("%s run %d is of %v, outside the window", r.full, row.ID, row.CreatedAt)
			}
			if row.Conclusion == model.ConclusionFailure && row.Findings == 0 {
				t.Errorf("%s run %d failed and nothing was found", r.full, row.ID)
			}
			health[string(row.Conclusion)] = true
		}
		for _, p := range r.pulls() {
			if other := numbers[p.number]; other != "" {
				t.Errorf("pull request #%d is of %s and of %s: their files would share a name", p.number, other, r.full)
			}
			numbers[p.number] = r.full
		}
	}
	for _, want := range []string{"success", "failure", "cancelled", ""} {
		if !health[want] {
			t.Errorf("no run ended as %q", want)
		}
	}
}

func TestEveryFailureIsDiagnosed(t *testing.T) {
	t.Parallel()
	w, err := simulate(committed)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]int{}
	for id, s := range w.runs {
		if id == newestID || s.cause == nil {
			continue
		}
		d := w.views[id].Diagnosis
		if d == nil || len(d.Failures) == 0 {
			t.Errorf("%s run %d: %s was not diagnosed", s.run.Repo, id, s.cause.id)
			continue
		}
		f := d.Failures[0]
		if f.Flaky != s.cause.flaky {
			t.Errorf("%s run %d: %s flaky = %v", s.run.Repo, id, s.cause.id, f.Flaky)
		}
		kinds[f.Kind]++
	}
	for _, kind := range []string{model.FailTest, model.FailBuild, model.FailLint, model.FailInfra, model.FailDependency, model.FailPermission} {
		if kinds[kind] == 0 {
			t.Errorf("no failure of kind %s in %v", kind, kinds)
		}
	}
}

func TestEveryPullRequestCountsTheFilesItLists(t *testing.T) {
	t.Parallel()
	lists, err := filepath.Glob(filepath.Join(committed, "pr/files-*.json"))
	if err != nil || len(lists) == 0 {
		t.Fatalf("%d lists of files, %v", len(lists), err)
	}
	for _, path := range lists {
		var list model.PRFiles
		var counts model.PRContext
		number := strings.TrimPrefix(filepath.Base(path), "files-")
		if err := errors.Join(readJSON(path, &list), readJSON(filepath.Join(committed, "pr/context-"+number), &counts)); err != nil {
			t.Fatal(err)
		}
		added, removed := 0, 0
		for _, f := range list.Files {
			added, removed = added+f.Additions, removed+f.Deletions
		}
		if counts.ChangedFiles != len(list.Files) || counts.Additions != added || counts.Deletions != removed {
			t.Errorf("%s says %d files, +%d -%d and lists %d files, +%d -%d", number, counts.ChangedFiles, counts.Additions, counts.Deletions, len(list.Files), added, removed)
		}
	}
}

func TestRowsJSONPutsOneItemOnEachLine(t *testing.T) {
	t.Parallel()
	got, err := rowsJSON([]byte(`{"b":[{"x":1},{"x":[1,2]}],"a":{"z":0},"e":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	want := "{\n \"b\": [\n  {\"x\":1},\n  {\"x\":[1,2]}\n ],\n \"a\": {\"z\":0},\n \"e\": []\n}\n"
	if string(got) != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
	if list, err := rowsJSON([]byte(`[{"a":1},[2]]`)); err != nil || string(list) != "[\n {\"a\":1},\n [\n  2\n ]\n]\n" {
		t.Fatalf("list = %q, %v", list, err)
	}
	if _, err := rowsJSON([]byte(`{"a":`)); err == nil {
		t.Fatal("a cut document was accepted")
	}
}

func TestWorkMovesToTheWeek(t *testing.T) {
	t.Parallel()
	rng := rngOf("test")
	weekend := 0
	for range 200 {
		at := tidy(time.Date(2026, 12, 12, 23, 0, 0, 0, time.UTC), rng)
		if at.Weekday() == time.Saturday || at.Weekday() == time.Sunday {
			weekend++
		}
		if at.Hour() < 7 || at.Hour() > 19 {
			t.Fatalf("work at %v", at)
		}
	}
	if weekend == 0 || weekend > 60 {
		t.Errorf("%d of 200 runs stayed on the weekend, want a few", weekend)
	}
}

func TestNoNameLeavesTheOrganization(t *testing.T) {
	t.Parallel()
	for name, data := range written(t) {
		if strings.HasPrefix(name, "pr/7") || strings.HasPrefix(name, "run.json") {
			continue
		}
		for _, bad := range []string{"acme/", "-private"} {
			if bytes.Contains(data, []byte(bad)) {
				t.Errorf("%s names %q", name, bad)
			}
		}
	}
}
