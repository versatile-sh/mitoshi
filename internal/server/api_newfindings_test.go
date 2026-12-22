package server

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func (h *heldHub) addAt(repo, workflow string, id int64, age time.Duration, titles ...string) {
	at := failNow.Add(-age)
	findings := make([]model.Finding, 0, len(titles))
	for _, title := range titles {
		findings = append(findings, model.Finding{Detector: "PAR001", Target: title, Title: title, Severity: model.SeverityLow, Confidence: "high"})
	}
	v := failedView(repo, id, "Run tests", findings...)
	v.Run.Workflow, v.Run.CreatedAt, v.Run.Conclusion = workflow, at, model.ConclusionSuccess
	h.addUnread(repo, workflow, id, age)
	h.held[heldKey(repo, id)] = v
}

func (h *heldHub) addUnread(repo, workflow string, id int64, age time.Duration) {
	h.runs[repo] = append(h.runs[repo], model.RunSummary{
		RunRef: model.RunRef{Repo: repo, ID: id, Attempt: 1}, Workflow: workflow, Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess,
		CreatedAt: failNow.Add(-age),
	})
}

func findingsOf(t *testing.T, h http.Handler, query string) model.FindingsReport {
	t.Helper()
	rec := do(h, http.MethodGet, "/api/findings"+query, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	var rep model.FindingsReport
	if err := json.Unmarshal(rec.Body.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	return rep
}

func newOnes(rep model.FindingsReport) []string {
	var out []string
	for _, g := range rep.Groups {
		if g.New {
			out = append(out, g.Repo+" "+g.Workflow+" "+g.Title)
		}
	}
	slices.Sort(out)
	return out
}

func TestFindingsSayWhatTheWeekBeforeDidNotHave(t *testing.T) {
	t.Parallel()
	const day = 24 * time.Hour
	hub := newHeldHub()
	hub.addAt("o/a", "ci", 1, 10*day, "old")
	hub.addAt("o/a", "ci", 2, 3*day, "old", "this week")
	hub.addAt("o/a", "ci", 3, time.Hour, "old", "this week", "today")
	hub.addAt("o/a", "born", 4, time.Hour, "first")
	hub.addAt("o/a", "nightly", 5, time.Hour, "nobody can tell")
	hub.addUnread("o/a", "nightly", 6, 9*day)
	hub.addAt("o/b", "ci", 7, time.Hour, "nothing older")
	h := failServer(t, hub)

	want := []string{"o/a born first", "o/a ci this week", "o/a ci today"}
	day1 := findingsOf(t, h, "?since=24h")
	if got := newOnes(day1); !slices.Equal(got, want) {
		t.Errorf("new in a day = %q, want %q", got, want)
	}
	if c := day1.Coverage; c.Compared != 1 || c.Comparing != 0 {
		t.Errorf("coverage = %+v, want one run to compare with", c)
	}
	if got := day1.Coverage.Repos; len(got) != 2 || got[0].Compared != 1 || got[1].Compared != 0 {
		t.Errorf("repos = %+v, want o/a compared and o/b not", got)
	}
	if got := newOnes(findingsOf(t, h, "?since=30d")); !slices.Equal(got, want) {
		t.Errorf("new in a month = %q, want the same %q", got, want)
	}
	if len(hub.asked) != 0 {
		t.Errorf("the comparison read %q, want nothing", hub.asked)
	}
}
