package uicover

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func demoOf[T any](t *testing.T, name string) T {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "web", "public", "demo", filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return v
}

func TestTheSamplePullRequestSaysWhatItsRunSays(t *testing.T) {
	t.Parallel()
	cover, access := demoOf[model.UIRunCoverage](t, "run/interface.json"), demoOf[model.A11yRun](t, "run/a11y.json")
	pull := demoOf[model.UIPull](t, "pr/interface-712.json")
	run := model.Run{RunRef: model.RunRef{Repo: cover.Repo, ID: cover.RunID, Attempt: cover.RunAttempt}, Workflow: "ci"}
	if len(pull.Runs) != 1 || !reflect.DeepEqual(pull.Runs[0], Pull(run, cover, access)) {
		t.Errorf("pull request 712 says %+v, its run says %+v", pull.Runs, Pull(run, cover, access))
	}
	if cover.Change == nil || cover.Change.Untested == 0 || access.Change == nil {
		t.Errorf("the sample run shows no change against a base: %+v, %+v", cover.Change, access.Change)
	}
}
