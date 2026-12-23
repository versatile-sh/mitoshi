package server

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/answers"
	"github.com/versatile-sh/mitoshi/internal/store"
)

type listRow = map[string]any

func (s *localServer) rows(t *testing.T) (rows []listRow) {
	t.Helper()
	code, body := s.get(t, "/api/runs?repo=o/r", answers.Held)
	if err := json.Unmarshal([]byte(body), &rows); err != nil || code != http.StatusOK {
		t.Fatalf("%d %.200s: %v", code, body, err)
	}
	return rows
}

func (s *localServer) rowsWhen(t *testing.T, what string, ok func(rows []listRow) bool) []listRow {
	t.Helper()
	for end := time.Now().Add(15 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		rows := s.rows(t)
		if ok(rows) {
			return rows
		}
		if time.Now().After(end) {
			t.Fatalf("not reached: %s: %v\n%s", what, rows, s.log())
		}
	}
}

func sameFields(t *testing.T, when string, got, want []listRow) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: %d rows, want %d", when, len(got), len(want))
	}
	for i := range want {
		for field := range want[i] {
			if !reflect.DeepEqual(got[i][field], want[i][field]) {
				t.Errorf("%s: %s of run %v is %v, want %v", when, field, want[i]["id"], got[i][field], want[i][field])
			}
		}
		if len(got[i]) != len(want[i]) {
			t.Errorf("%s: run %v has %d fields, want %d", when, want[i]["id"], len(got[i]), len(want[i]))
		}
	}
}

func losePrices(t *testing.T, dir string) {
	t.Helper()
	st, err := store.Open("file:" + dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	kept := st.(model.Cache)
	e, ok, err := kept.GetCache(t.Context(), "hub-runs", "o/r")
	var rows []listRow
	if !ok || err != nil || json.Unmarshal(e.Body, &rows) != nil || len(rows) == 0 {
		t.Fatalf("no kept rows: %v %v %.200s", ok, err, e.Body)
	}
	for _, row := range rows {
		delete(row, "billed")
		delete(row, "top_severity")
		row["cost_usd"], row["findings"] = nil, 0
	}
	if e.Body, err = json.Marshal(rows); err != nil {
		t.Fatal(err)
	}
	if err := kept.PutCache(t.Context(), "hub-runs", "o/r", e); err != nil {
		t.Fatal(err)
	}
}

func TestAListOfRunsIsTheSameAfterARestart(t *testing.T) {
	ownFolders(t)
	gh, dir := newCountedGitHub(t), t.TempDir()
	for i, how := range []string{"failure", "success", "failure"} {
		gh.add(i+1, how, time.Now().Add(time.Duration(i-9)*time.Hour))
	}
	priced := func(rows []listRow) bool {
		return len(rows) == 3 && !slices.ContainsFunc(rows, func(row listRow) bool { return row["cost_usd"] == nil })
	}

	first := serveFor(t, gh.URL, dir)
	first.refresh(t, "repo=o/r")
	if code, body := first.get(t, "/api/run?repo=o/r&id=3&attempt=1", ""); code != http.StatusOK {
		t.Fatalf("%d %.200s", code, body)
	}
	before := first.rowsWhen(t, "every run has a price and the opened one its findings", func(rows []listRow) bool {
		return priced(rows) && rows[0]["findings"] != float64(0) && rows[0]["top_severity"] != nil
	})
	first.stop()
	gh.settle(t)

	again := serveFor(t, gh.URL, dir)
	sameFields(t, "at the start", again.rows(t), before)
	again.refresh(t, "repo=o/r")
	sameFields(t, "after the next list", again.rows(t), before)
	again.stop()

	losePrices(t, dir)
	repaired := serveFor(t, gh.URL, dir)
	sameFields(t, "once the prices were found again", repaired.rowsWhen(t, "the prices are back", priced), before)
	repaired.stop()

	file := filepath.Join(t.TempDir(), "mitoshi.yaml")
	if err := os.WriteFile(file, []byte("cost: { prices: { linux: 1 } }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dearer := serveFor(t, gh.URL, dir, "--config", file)
	for _, row := range dearer.rows(t) {
		if row["cost_usd"] != float64(10) {
			t.Errorf("run %v costs %v with other prices, want 10", row["id"], row["cost_usd"])
		}
	}
	dearer.stop()
	if n := gh.settle(t)["jobs"]; n != 0 {
		t.Errorf("GitHub was asked for the jobs of %d runs again", n)
	}
}
