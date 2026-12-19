//go:build unix

package local

import (
	"context"
	"testing"
)

func TestExecuteMapsASignalExitTo128PlusSignal(t *testing.T) {
	t.Parallel()
	d, _, _ := helperDeps(t)
	p := Plan{Name: "sig", Dir: t.TempDir(), Steps: []StepSpec{{Name: "kill", Argv: []string{"sh", "-c", "kill -9 $$"}}}}
	if _, code := Execute(context.Background(), p, d); code != 137 {
		t.Fatalf("code = %d, want 137", code)
	}
}
