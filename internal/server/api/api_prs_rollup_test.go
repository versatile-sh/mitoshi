package api

import (
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func summaryAt(id int64, attempt int, sha string, status model.Status, conclusion model.Conclusion) model.RunSummary {
	return model.RunSummary{
		RunRef:     model.RunRef{ID: id, Attempt: attempt},
		Workflow:   "ci",
		SHA:        sha,
		Status:     status,
		Conclusion: conclusion,
	}
}

func TestRollupFromRunsFillsAnEmptyRollup(t *testing.T) {
	list := []model.PRSummary{{Number: 1, HeadSHA: "abc", Checks: model.Rollup(nil)}}
	rollupFromRuns(list, []model.RunSummary{
		summaryAt(10, 1, "abc", model.StatusCompleted, model.ConclusionFailure),
		summaryAt(10, 2, "abc", model.StatusCompleted, model.ConclusionSuccess),
		summaryAt(11, 1, "abc", model.StatusInProgress, ""),
		summaryAt(12, 1, "other", model.StatusCompleted, model.ConclusionFailure),
	})
	got := list[0].Checks
	if got.Total != 2 || got.Success != 1 || got.Running != 1 || got.Failure != 0 {
		t.Fatalf("rollup = %+v, want 2 checks (1 success at the latest attempt, 1 running)", got)
	}
	if got.State != model.RollupRunning {
		t.Fatalf("state = %q, want %q", got.State, model.RollupRunning)
	}
}

func TestRollupFromRunsLeavesWhatIsKnown(t *testing.T) {
	known := model.Rollup([]model.Check{{Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess}})
	list := []model.PRSummary{
		{Number: 1, HeadSHA: "abc", Checks: known},
		{Number: 2, HeadSHA: "none", Checks: model.Rollup(nil)},
		{Number: 3, Checks: model.Rollup(nil)},
	}
	rollupFromRuns(list, []model.RunSummary{summaryAt(10, 1, "abc", model.StatusCompleted, model.ConclusionFailure)})
	if list[0].Checks.Total != 1 || list[0].Checks.Failure != 0 {
		t.Fatalf("a rollup the provider reported was replaced: %+v", list[0].Checks)
	}
	if list[1].Checks.Total != 0 || list[2].Checks.Total != 0 {
		t.Fatalf("a pull request with no stored run was given checks: %+v %+v", list[1].Checks, list[2].Checks)
	}
}
