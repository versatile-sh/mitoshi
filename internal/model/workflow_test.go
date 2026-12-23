package model

import "testing"

func TestOfWorkflow(t *testing.T) {
	t.Parallel()
	const update = "npm_and_yarn in /web for vite - Update #12"
	for _, c := range []struct {
		name, asked string
		want        bool
	}{
		{"ci", "", true},
		{"CI", "ci", true},
		{"ci", "release", false},
		{update, "", true},
		{update, Dependabot, true},
		{update, "go_modules in / - Update #9", true},
		{update, "ci", false},
		{"ci", Dependabot, false},
	} {
		if got := OfWorkflow(c.name, c.asked); got != c.want {
			t.Errorf("OfWorkflow(%q, %q) = %v", c.name, c.asked, got)
		}
	}
}

func TestAnUpdateOfDependabotIsNamedInWords(t *testing.T) {
	t.Parallel()
	const update = "npm_and_yarn in /web for vite - Update #12"
	for _, c := range [][2]string{
		{WorkflowInWords(update), "Dependabot: npm in /web for vite"},
		{WorkflowInWords("ci"), "ci"},
		{WorkflowInWords(""), ""},
		{TitleOf(update), "npm in /web for vite"},
		{TitleOf("fix: the cart"), "fix: the cart"},
	} {
		if c[0] != c[1] {
			t.Errorf("%q, want %q", c[0], c[1])
		}
	}
}
