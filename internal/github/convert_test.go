package github

import (
	"os"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestOSFromLabels(t *testing.T) {
	t.Parallel()
	tests := map[string]string{"macos-15-intel": "macos", "windows-latest": "windows", "ubuntu-latest": "linux", "self-hosted": "", "linux-arm64": "linux"}
	for label, want := range tests {
		if got := osFromLabels([]string{label}); got != want {
			t.Errorf("osFromLabels(%q) = %q want %q", label, got, want)
		}
	}
}

func TestConvertRunFixture(t *testing.T) {
	t.Parallel()
	runJSON, err := os.ReadFile("testdata/vtc-50322554217.run.api.json")
	if err != nil {
		t.Fatal(err)
	}
	jobsJSON, err := os.ReadFile("testdata/vtc-50322554217.jobs.api.json")
	if err != nil {
		t.Fatal(err)
	}
	observed := time.Date(2026, 12, 18, 17, 0, 0, 0, time.UTC)
	r, err := ConvertRun(runJSON, jobsJSON, observed)
	if err != nil {
		t.Fatal(err)
	}
	if r.Provider != "github" || r.Repo != "versatile-sh/vtc" || r.ID != 50322554217 || r.Attempt != 2 {
		t.Fatalf("ref = %+v", r.RunRef)
	}
	if r.Number != 1415 {
		t.Fatalf("number = %d", r.Number)
	}
	if r.Workflow != "ci" || r.WorkflowPath != ".github/workflows/ci.yml" || r.Branch != "fix/674-playwright-jest-batch" ||
		r.Event != "pull_request" || r.Actor != "javabetatester" || r.Status != model.StatusCompleted || r.Conclusion != model.ConclusionSuccess {
		t.Fatalf("run = %+v", r)
	}
	if r.CompletedAt == nil || !r.CompletedAt.Equal(r.UpdatedAt) || !r.ObservedAt.Equal(observed) {
		t.Fatalf("times = %v %v %v", r.CompletedAt, r.UpdatedAt, r.ObservedAt)
	}
	if len(r.Jobs) != 56 {
		t.Fatalf("jobs = %d", len(r.Jobs))
	}
	groups := map[string]int{}
	for _, j := range r.Jobs {
		groups[j.Group]++
		if j.Name == "portability (windows-latest, windows, 4, 3)" {
			if j.Group != "portability (windows-latest)" || j.Index != 3 || j.OS != "windows" || len(j.Steps) == 0 || j.StartedAt == nil {
				t.Fatalf("job = %+v", j)
			}
		}
	}
	if groups["portability (windows-latest)"] != 8 || groups["portability (macos-15-intel)"] != 6 {
		t.Fatalf("groups = %v", groups)
	}
}

func TestConvertRunTitleIsWhole(t *testing.T) {
	t.Parallel()
	tests := map[string]struct{ shown, message, want string }{
		"cut by GitHub":          {"ci: prove the shorter walk, and meas…", "ci: prove the shorter walk, and measure it\n\nWhy.", "ci: prove the shorter walk, and measure it"},
		"whole":                  {"fix: a title", "fix: a title\n\nWhy.", "fix: a title"},
		"ends in dots by itself": {"wait for it…", "wait for it…", "wait for it…"},
		"named by the workflow":  {"Nightly run of everything…", "fix: something else", "Nightly run of everything…"},
		"without a commit":       {"ci: prove the shorter walk, and meas…", "", "ci: prove the shorter walk, and meas…"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			run := wireRun{DisplayTitle: tt.shown}
			run.HeadCommit.Message = tt.message
			if got := convertRun(run, time.Time{}).Title; got != tt.want {
				t.Fatalf("title = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestConvertRunErrors(t *testing.T) {
	t.Parallel()
	if _, err := ConvertRun([]byte(`{`), nil, time.Time{}); err == nil {
		t.Error("want decode error")
	}
	if _, err := ConvertRun([]byte(`{}`), nil, time.Time{}); err == nil {
		t.Error("want missing id error")
	}
	if _, err := ConvertRun([]byte(`{"id":1}`), []byte(`{"jobs":5}`), time.Time{}); err == nil {
		t.Error("want jobs decode error")
	}
	r, err := ConvertRun([]byte(`{"id":1,"status":"queued","path":".github/workflows/a.yml@refs/heads/main"}`), nil, time.Time{})
	if err != nil || r.Attempt != 1 || r.WorkflowPath != ".github/workflows/a.yml" || r.CompletedAt != nil || len(r.Jobs) != 0 {
		t.Fatalf("r=%+v err=%v", r, err)
	}
}
