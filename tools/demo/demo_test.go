package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const committed = "../../web/public/demo"

var (
	simulated = sync.OnceValues(func() (*world, error) { return simulate(committed) })
	written   = sync.OnceValues(write)
	rewritten = sync.OnceValues(writeOver)
)

func writeOver() (map[string][]byte, error) {
	dir, err := os.MkdirTemp("", "demo")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	if err := os.CopyFS(dir, os.DirFS(committed)); err != nil {
		return nil, err
	}
	if err := run(dir, "", io.Discard); err != nil {
		return nil, err
	}
	return filesUnder(dir)
}

const sameAddressLive = "run-live.json"

func toldNames() ([]string, error) {
	patterns := []string{"run.json", "run-live.json", "run/e2e-live.json", "run/e2e/test/*.json", "logs.json", "diagnosis.json", "alerting.json", "run/annotations.json", "media/shop/*", "flaky/vtc.json", "tests/profile.json", "interface.json"}
	for _, n := range toldByHand {
		patterns = append(patterns, fmt.Sprintf("pr/context-%d.json", n))
	}
	var recorded model.RunView
	if err := readJSON(filepath.Join(committed, "run.json"), &recorded); err != nil {
		return nil, err
	}
	for _, j := range recorded.Jobs {
		patterns = append(patterns, fmt.Sprintf("samples/%d.json", j.ID))
	}
	for _, id := range toldLogs {
		patterns = append(patterns, fmt.Sprintf("logs/%d.txt", id))
	}
	var names []string
	for _, pattern := range patterns {
		found, err := fs.Glob(os.DirFS(committed), pattern)
		if err != nil || len(found) == 0 {
			return nil, errors.Join(err, fmt.Errorf("the sample has no %s", pattern))
		}
		names = append(names, found...)
	}
	return names, nil
}

func write() (map[string][]byte, error) {
	dir, err := os.MkdirTemp("", "demo")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	names, err := toldNames()
	if err != nil {
		return nil, err
	}
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(committed, name))
		if err != nil {
			return nil, err
		}
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return nil, err
		}
	}
	if err := run(dir, "", io.Discard); err != nil {
		return nil, err
	}
	return filesUnder(dir)
}

func TestEveryJobThatRanHasItsLog(t *testing.T) {
	t.Parallel()
	files, err := filesUnder(committed)
	if err != nil {
		t.Fatal(err)
	}
	pages, jobs := 0, 0
	for name, data := range files {
		var page model.RunView
		if path.Ext(name) != ".json" || json.Unmarshal(data, &page) != nil || page.Run.ID == 0 || len(page.Jobs) == 0 {
			continue
		}
		pages++
		for _, j := range page.Jobs {
			if j.Status != model.StatusCompleted || j.StartedAt == nil || j.Conclusion == model.ConclusionSkipped {
				continue
			}
			jobs++
			if len(files[fmt.Sprintf("logs/%d.txt", j.ID)]) == 0 {
				t.Errorf("%s: the job %q of run %d ran and has no log", name, j.Name, page.Run.ID)
			}
		}
	}
	if pages < 10 || jobs < 70 {
		t.Errorf("only %d run pages with %d jobs were looked at", pages, jobs)
	}
}

func TestTwoRunsWriteTheSameFiles(t *testing.T) {
	t.Parallel()
	first, err := written()
	if err != nil {
		t.Fatal(err)
	}
	second, err := rewritten()
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range first {
		if !bytes.Equal(data, second[name]) {
			t.Errorf("%s differs between two runs", name)
		}
	}
}

func TestTheSampleIsWhatTheGeneratorWrites(t *testing.T) {
	t.Parallel()
	kept, err := filesUnder(committed)
	if err != nil {
		t.Fatal(err)
	}
	now, err := rewritten()
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range kept {
		if again, ok := now[name]; !ok {
			t.Errorf("%s is left over: go run ./tools/demo removes it", name)
		} else if !bytes.Equal(again, data) {
			t.Errorf("%s is not what go run ./tools/demo writes: run it, or let it leave the file alone", name)
		}
	}
	for name := range now {
		if _, ok := kept[name]; !ok {
			t.Errorf("%s is missing: go run ./tools/demo writes it", name)
		}
	}
}

func TestSweepRemovesOnlyWhatAnEarlierRunLeft(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for _, name := range []string{"fleet/gone/runs.json", "fleet/kept/runs.json", "logs/5031808634500.txt", "logs/155229212801.txt", "samples/5031808634500.json", "browser/left.json"} {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	g := &writer{dir: dir, names: map[string]bool{"fleet/kept/runs.json": true}}
	if g.sweep("fleet", "logs", "samples"); g.err != nil {
		t.Fatal(g.err)
	}
	left, err := filepath.Glob(filepath.Join(dir, "*", "*.*"))
	if err != nil || len(left) != 2 || filepath.Base(left[0]) != "left.json" || filepath.Base(left[1]) != "155229212801.txt" {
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
	w, err := simulated()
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
	w, err := simulated()
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]int{}
	for id, s := range w.runs {
		if s.recording != nil || s.cause == nil {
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

func everyObject(v any, see func(map[string]any)) {
	switch v := v.(type) {
	case map[string]any:
		see(v)
		for _, x := range v {
			everyObject(x, see)
		}
	case []any:
		for _, x := range v {
			everyObject(x, see)
		}
	}
}

func runPages(t *testing.T, files map[string][]byte) []model.RunView {
	t.Helper()
	var out []model.RunView
	for name, data := range files {
		if path.Base(name) != "run.json" {
			continue
		}
		var v model.RunView
		if err := json.Unmarshal(data, &v); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		out = append(out, v)
	}
	return out
}

func TestEveryListTellsARunAsItsOwnPageDoes(t *testing.T) {
	t.Parallel()
	files, err := filesUnder(committed)
	if err != nil {
		t.Fatal(err)
	}
	pages, said := map[float64]map[string]any{}, map[float64]int{}
	for _, v := range runPages(t, files) {
		done := 0.0
		for _, j := range v.Jobs {
			if j.Status == model.StatusCompleted {
				done++
			}
		}
		pages[float64(v.Run.ID)] = map[string]any{
			"repo": v.Run.Repo, "number": float64(v.Run.Number), "title": v.Run.Title, "status": string(v.Run.Status), "conclusion": string(v.Run.Conclusion),
			"workflow": v.Run.Workflow, "branch": v.Run.Branch, "sha": v.Run.SHA, "actor": v.Run.Actor,
			"created_at": v.Run.CreatedAt.Format(time.RFC3339), "started_at": v.Run.StartedAt.Format(time.RFC3339), "duration_s": v.ElapsedS, "jobs_total": float64(len(v.Jobs)), "jobs_done": done,
		}
	}
	for name, data := range files {
		if path.Ext(name) != ".json" || path.Base(name) == "run.json" || name == "run-live.json" {
			continue
		}
		var body any
		if err := json.Unmarshal(data, &body); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		ofSomethingElse := map[string]string{"tests/history": "duration_s", "flaky/history": "status", "alerting": "status"}[path.Dir(name)]
		everyObject(body, func(o map[string]any) {
			id, _ := cmp.Or(o["id"], o["run_id"]).(float64)
			page := pages[id]
			if page == nil || page["repo"] != cmp.Or(o["repo"], page["repo"]) {
				return
			}
			for key, want := range page {
				got, says := o[key]
				if !says || key == ofSomethingElse {
					continue
				}
				if said[id]++; got != want {
					t.Errorf("%s: run %.0f has %s = %v, its own page says %v", name, id, key, got, want)
				}
			}
		})
	}
	for id, page := range pages {
		if said[id] < len(page) {
			t.Errorf("run %.0f of %v is in no list", id, page["repo"])
		}
	}
}

func listsFirst(a, b string) int {
	if first, second := path.Base(a) == "runs.json", path.Base(b) == "runs.json"; first != second {
		if first {
			return -1
		}
		return 1
	}
	return strings.Compare(a, b)
}

func factsOf(o map[string]any) (id float64, facts map[string]any) {
	keys := map[string]string{"number": "run_number", "workflow": "workflow", "branch": "branch", "sha": "sha"}
	if id, _ = o["run_id"].(float64); id == 0 {
		if id, _ = o["id"].(float64); o["number"] == nil || o["workflow"] == nil || o["created_at"] == nil {
			return 0, nil
		}
		keys = map[string]string{"number": "number", "workflow": "workflow", "branch": "branch", "sha": "sha", "title": "title", "created_at": "created_at", "conclusion": "conclusion"}
	}
	facts = map[string]any{}
	for name, key := range keys {
		if v := o[key]; v != nil && v != "" {
			facts[name] = v
		}
	}
	return id, facts
}

func TestOneRunIsTheSameInEveryFile(t *testing.T) {
	t.Parallel()
	files, err := filesUnder(committed)
	if err != nil {
		t.Fatal(err)
	}
	names := slices.SortedFunc(maps.Keys(files), listsFirst)
	type said struct {
		what any
		in   string
	}
	known, again := map[float64]map[string]said{}, 0
	for _, name := range names {
		if path.Ext(name) != ".json" || name == sameAddressLive {
			continue
		}
		var body any
		if err := json.Unmarshal(files[name], &body); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		everyObject(body, func(o map[string]any) {
			id, facts := factsOf(o)
			if known[id] == nil {
				known[id] = map[string]said{}
			}
			for key, what := range facts {
				before, ok := known[id][key]
				if !ok {
					known[id][key] = said{what, name}
					continue
				}
				if again++; before.what != what {
					t.Errorf("run %.0f has the %s %v in %s and %v in %s", id, key, before.what, before.in, what, name)
				}
			}
		})
	}
	if again < 5000 {
		t.Errorf("only %d facts are told twice", again)
	}
}

func TestEveryFileOfAPullRequestStandsAtTheSameCommit(t *testing.T) {
	t.Parallel()
	files, err := filesUnder(committed)
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range files {
		if ok, _ := path.Match("pr/[0-9]*.json", name); !ok {
			continue
		}
		var d model.PRDetail
		if err := json.Unmarshal(data, &d); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, of := range []string{"files", "e2e", "interface", "runs"} {
			about := "pr/" + of + "-" + path.Base(name)
			var v struct {
				Head    string `json:"head_sha"`
				SHA     string `json:"sha"`
				Commits []struct {
					SHA string `json:"sha"`
				} `json:"commits"`
			}
			if err := json.Unmarshal(files[about], &v); err != nil {
				t.Errorf("%s: %v", about, err)
				continue
			}
			sha := cmp.Or(v.Head, v.SHA)
			if len(v.Commits) > 0 {
				sha = v.Commits[0].SHA
			}
			if sha != d.PR.HeadSHA {
				t.Errorf("%s stands at %q, the page of the pull request at %s", about, sha, d.PR.HeadSHA)
			}
		}
	}
}

func TestAPullRequestTellsTheJobsOfItsRunAsTheRunDoes(t *testing.T) {
	t.Parallel()
	files, err := filesUnder(committed)
	if err != nil {
		t.Fatal(err)
	}
	jobs, runs := map[int64]model.Job{}, map[int64]model.Run{}
	for _, v := range runPages(t, files) {
		runs[v.Run.ID] = v.Run
		for _, j := range v.Jobs {
			jobs[j.ID] = j.Job
		}
	}
	told := 0
	for name, data := range files {
		var d model.PRDetail
		if ok, _ := path.Match("pr/[0-9]*.json", name); !ok {
			continue
		}
		if err := json.Unmarshal(data, &d); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, r := range d.Runs[:min(1, len(d.Runs))] {
			if run, ok := runs[r.ID]; ok && d.PR.HeadSHA != run.SHA {
				t.Errorf("%s stands at %s, its run %d ran on %s", name, d.PR.HeadSHA, run.ID, run.SHA)
			}
		}
		for _, c := range d.Checks {
			j, ok := jobs[c.JobID]
			if !ok {
				continue
			}
			told++
			if c.Name != j.Name || c.Status != j.Status || c.Conclusion != j.Conclusion || !sameMoment(c.StartedAt, j.StartedAt) || !sameMoment(c.CompletedAt, j.CompletedAt) {
				t.Errorf("%s says %s is %s %s, %v to %v; the run says %s %s, %v to %v", name, c.Name, c.Status, c.Conclusion, c.StartedAt, c.CompletedAt, j.Status, j.Conclusion, j.StartedAt, j.CompletedAt)
			}
		}
	}
	if told < 40 {
		t.Errorf("only %d checks belong to a run with a page of its own", told)
	}
}

func TestAJobIsPartOfAGroupAsTheServerReadsItsName(t *testing.T) {
	t.Parallel()
	files, err := filesUnder(committed)
	if err != nil {
		t.Fatal(err)
	}
	split := 0
	for _, v := range runPages(t, files) {
		for _, j := range v.Jobs {
			group, number := model.PartOf(j.Name)
			if j.Group != group || j.Index != number {
				t.Errorf("%s run %d: %q is number %d of %q, the server reads number %d of %q", v.Run.Repo, v.Run.ID, j.Name, j.Index, j.Group, number, group)
			}
			if group != "" {
				split++
			}
		}
	}
	if split == 0 {
		t.Error("no sample run has a job that is split into parts")
	}
}

func sameMoment(a, b *time.Time) bool { return a == b || a != nil && b != nil && a.Equal(*b) }

var goesOn = regexp.MustCompile(`"still_running"|"running": ?true`)

func TestOnlyARunThatGoesOnHasTestsThatGoOn(t *testing.T) {
	t.Parallel()
	files, err := filesUnder(committed)
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range files {
		if found := goesOn.Find(data); found != nil && !strings.HasSuffix(name, "-live.json") && !strings.Contains(name, "/running/") {
			t.Errorf("%s says %s, and its run ended", name, found)
		}
	}
}

func TestEveryPersonOfTheSampleIsMadeUp(t *testing.T) {
	t.Parallel()
	files, err := filesUnder(committed)
	if err != nil {
		t.Fatal(err)
	}
	people := []string{"ana", "ana-dev", "bot-lint", "bruno", "dee", "dependabot[bot]", "dev", "idris", "ines", "kim", "lee", "maintainer", "maria", "mei", "noor", "omar", "rafael-k", "rui", "sam", "tom"}
	for name, data := range files {
		if path.Ext(name) != ".json" || strings.HasPrefix(name, "admin/audit") || strings.HasPrefix(name, "settings/orgs") {
			continue
		}
		var body any
		if err := json.Unmarshal(data, &body); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		everyObject(body, func(o map[string]any) {
			for _, key := range []string{"actor", "author", "login"} {
				if who, _ := o[key].(string); who != "" && !slices.Contains(people, who) {
					t.Errorf("%s names %q, who is nobody of the sample", name, who)
				}
			}
		})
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
	files, err := written()
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range files {
		if strings.HasPrefix(name, "pr/7") || name == "run.json" || name == "interface.json" {
			continue
		}
		for _, bad := range []string{"acme/", "-private"} {
			if bytes.Contains(data, []byte(bad)) {
				t.Errorf("%s names %q", name, bad)
			}
		}
	}
}
