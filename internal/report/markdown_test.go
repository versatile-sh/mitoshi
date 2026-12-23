package report

import (
	"os"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func ptr(v float64) *float64 { return &v }

func syntheticView() model.RunView {
	return model.RunView{
		Run: model.Run{
			RunRef:     model.RunRef{Provider: "github", Repo: "o/r", ID: 1, Attempt: 1},
			Workflow:   "CI",
			SHA:        "abc123",
			Status:     model.StatusCompleted,
			Conclusion: model.ConclusionFailure,
		},
		Jobs: []model.JobView{
			{Job: model.Job{Name: "build"}, StepViews: []model.StepView{
				{Step: model.Step{Number: 1, Name: "Run tests"}, DurationS: 200, PctOfJob: 80, Trend: &model.Trend{Verdict: model.TrendWorse, DeltaS: 30}},
				{Step: model.Step{Number: 2, Name: "Checkout"}, DurationS: 5, PctOfJob: 2},
			}},
			{Job: model.Job{Name: "lint"}, StepViews: []model.StepView{
				{Step: model.Step{Number: 1, Name: "Lint"}, DurationS: 50, PctOfJob: 100, Trend: &model.Trend{Verdict: model.TrendBetter, DeltaS: -10}},
				{Step: model.Step{Number: 2, Name: "Idle"}, DurationS: 0},
			}},
		},
		Shards: []model.ShardSet{{Group: "portability (windows)", DurationS: []float64{822, 301}, Ratio: 2.7, IdealS: 305}},
		Analysis: model.Analysis{
			Totals: model.Totals{WallS: 723, RunnerS: 2460, CostUSD: ptr(1.2), SavedS: ptr(180), SavedUSD: ptr(0.4)},
			Coverage: model.Coverage{
				Sources: []string{"github", "samples"},
				Skipped: []model.Skipped{{ID: "RES001", Reason: "no samples"}},
			},
			Findings: []model.Finding{{
				Detector: "PAR001", Target: "portability (windows)", Severity: model.SeverityHigh, Vs: "the 2 jobs took 9m 22s on average",
				Title: "One of 2 jobs runs 2.7 times as long as the other", Happened: "It ran 13m 42s, the other 5m 01s, and the run waits for the slowest one (shards of one matrix).",
				Action:    model.Action{Kind: "rebalance_shards", Text: "Split the work by how long it takes, not by the number of files."},
				Untrusted: map[string]string{"group": "portability (windows)", "slowest_job": "portability (windows, 1)"},
				Evidence:  map[string]model.Metric{"ratio": {V: 2.7, U: "ratio"}, "max": {V: 822, U: "s"}, "extra": {V: 1, U: "count"}},
				Savings:   model.Savings{Seconds: ptr(120), USD: ptr(0.1)},
			}},
		},
	}
}

func TestMarkdownGolden(t *testing.T) {
	t.Parallel()
	want, err := os.ReadFile("testdata/summary.golden.md")
	if err != nil {
		t.Fatal(err)
	}
	if got := Markdown(syntheticView()); got != string(want) {
		t.Fatalf("markdown differs from golden\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}

func TestMarkdownNoFindings(t *testing.T) {
	t.Parallel()
	got := Markdown(model.RunView{Run: model.Run{Workflow: "CI", Status: model.StatusInProgress}})
	for _, want := range []string{"### **CI** · in\\_progress · duration 0s · machine time 0s", "Nothing to improve was found.", "Read from: nothing yet."} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
}

func TestMarkdownEscapesHostileText(t *testing.T) {
	t.Parallel()
	v := syntheticView()
	v.Run.Workflow = "x\n# @org `rm`"
	v.Jobs[0].StepViews[0].Name = "a|b\n| fake | row |"
	v.Analysis.Findings[0].Untrusted = map[string]string{"job": "@everyone fixes #12"}
	got := Markdown(v)
	for _, bad := range []string{"\n# @org", "a|b", "`rm`", "@everyone", "#12"} {
		if strings.Contains(got, bad) {
			t.Errorf("unescaped %q in\n%s", bad, got)
		}
	}
	for _, line := range strings.Split(got, "\n") {
		if strings.HasPrefix(line, "| fake") {
			t.Errorf("injected table row: %q", line)
		}
	}
}

func TestEsc(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		in    string
		limit int
		want  string
	}{
		{"pipe", "a|b", 50, `a\|b`},
		{"backtick", "`x`", 50, "'x'"},
		{"newline", "line1\nline2", 50, "line1 line2"},
		{"mention", "@team", 50, "@\u200bteam"},
		{"issue ref", "fix #12", 50, "fix #\u200b12"},
		{"html", "<script>", 50, "&lt;script&gt;"},
		{"emphasis", "a_b*c", 50, `a\_b\*c`},
		{"link", "[x](y)", 50, `\[x\](y)`},
		{"autolink", "see https://evil.example/x", 50, "see https:\u200b//evil.example/x"},
		{"bidi", "\u202eevil", 50, "evil"},
		{"control", "a\x00b", 50, "ab"},
		{"cap", "aaaaaaaaaa", 5, "aaaaa…"},
		{"cap multibyte", "ááááááá", 3, "ááá…"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := esc(tc.in, tc.limit); got != tc.want {
				t.Errorf("esc(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
