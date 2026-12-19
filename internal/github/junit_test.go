package github

import "testing"

func TestMatchArtifactIgnoresCaseAndHonoursGlobs(t *testing.T) {
	t.Parallel()
	globs := []string{"*junit*", "*test-results*"}
	for name, want := range map[string]bool{"JUnit-report": true, "go-test-results-1": true, "coverage": false, "": false} {
		if got := MatchArtifact(globs, name); got != want {
			t.Errorf("%q = %v, want %v", name, got, want)
		}
	}
}
