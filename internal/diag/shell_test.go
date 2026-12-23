package diag

import (
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func stepOf(name string, lines ...string) Segment {
	return Segment{Step: 1, Name: name, First: 1, Lines: lines, Raw: lines, Failed: true, Conclusion: model.ConclusionFailure}
}

func scriptOf(commands ...string) []string {
	return append(append([]string{"##[group]Run " + commands[0]}, commands...), "shell: /usr/bin/bash -e {0}", "##[endgroup]")
}

func TestALineOfTheGoFormHasTheNameOfWhatWroteIt(t *testing.T) {
	t.Parallel()
	const line = "cmd/main.go:12:3: clock-seam: time.Now: read time through the injected clock port"
	named := func(name, file string) Segment {
		s := segOf(t, file)
		s.Name = name
		return s
	}
	tests := []struct {
		name string
		seg  Segment
		want []want
		hint string
	}{
		{"a step whose script is a linter", named("Lint", "lint-script.txt"), []want{
			{model.FailLint, "", "", "e2e/interface/proof_test.go", 39, "noskipenv: silent test skip"},
			{model.FailLint, "", "", "e2e/replay/proof_test.go", 24, "noskipenv"},
			{model.FailLint, "", "", "internal/engine/diagnose.go", 255, "clock-seam"},
			{model.FailLint, "", "", "internal/follow/service.go", 60, "clock-seam"},
			{model.FailLint, "", "", "internal/github/jobpages.go", 82, "doc-comment"},
		}, "Run `tools/gate/lint.sh` locally"},
		{"go build", named("Compile", "go-build-step.txt"), []want{
			{model.FailBuild, "go build", "", "store/store.go", 3, "imported and not used"},
			{model.FailBuild, "go build", "", "store/store.go", 6, "declared and not used: total"},
			{model.FailBuild, "go build", "", "store/store.go", 8, "undefined: ErrMissing"},
		}, "Remove the unused variable or import"},
		{"go vet, which also compiles", named("Run go vet ./...", "go-vet-step.txt"), []want{
			{model.FailBuild, "go vet", "", "store/store.go", 8, "undefined: ErrMissing"},
			{model.FailLint, "go vet", "", "log/log.go", 6, "fmt.Printf format %d"},
		}, "A name is used but not defined"},
		{"go test, which also vets", named("Run go test ./...", "go-test-vet.txt"), []want{
			{model.FailBuild, "go build", "", "store/store.go", 3, "imported and not used"},
			{model.FailBuild, "go build", "", "store/store.go", 6, "declared and not used"},
			{model.FailBuild, "go build", "", "store/store.go", 8, "undefined"},
			{model.FailLint, "go vet", "", "log/log.go", 6, "fmt.Printf format %d"},
		}, "Remove the unused variable or import"},
		{"a linter named by its command", stepOf("Checks", append(scriptOf("vxlint ./..."), line)...), []want{
			{model.FailLint, "vxlint", "", "cmd/main.go", 12, "clock-seam"},
		}, "Run `vxlint ./...` locally"},
		{"the last command that a script shows", stepOf("Checks", append(scriptOf("make check"), "go build ./...", "staticcheck ./...", line)...), []want{
			{model.FailLint, "staticcheck", "", "cmd/main.go", 12, "clock-seam"},
		}, "Run `staticcheck ./...` locally"},
		{"a script that builds before it lints", stepOf("Lint", append(scriptOf("go build ./...", "tools/lint.sh"), "# acme/cmd", "cmd/main.go:12:3: main redeclared in this block")...), []want{
			{model.FailBuild, "go build", "", "cmd/main.go", 12, "main redeclared"},
		}, "Run `go build ./...` locally"},
		{"a linter that is an action", stepOf("Run acme/semgrep-action@v1", "##[group]Run acme/semgrep-action@v1", "with:", "  config: auto", "##[endgroup]", line), []want{
			{model.FailLint, "semgrep", "", "cmd/main.go", 12, "clock-seam"},
		}, "Run the command of this step locally"},
		{"a step that only compiles", stepOf("Generate", append(scriptOf("tools/generate.sh"), "cmd/main.go:12:3: main redeclared in this block")...), []want{
			{model.FailBuild, "go build", "", "cmd/main.go", 12, "main redeclared"},
		}, "Run `go build ./...` locally"},
		{"a rule in a step whose name says nothing", stepOf("Checks", append(scriptOf("tools/check.sh"), line)...), []want{
			{model.FailLint, "", "", "cmd/main.go", 12, "clock-seam"},
		}, "Run `tools/check.sh` locally"},
		{"a rule under the header of a package", stepOf("Checks", append(scriptOf("tools/check.sh"), "# acme/cmd", line)...), []want{
			{model.FailLint, "", "", "cmd/main.go", 12, "clock-seam"},
		}, "Run `tools/check.sh` locally"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := diagnoseSegment(tt.seg)
			check(t, got, tt.want)
			if !strings.HasPrefix(got[0].Hint, tt.hint) {
				t.Errorf("hint = %q, want %q", got[0].Hint, tt.hint)
			}
		})
	}
}

func TestALinterThatNamesItsRuleKeepsItsOwnName(t *testing.T) {
	t.Parallel()
	const line = "cart/cart.go:9:2: this value of err is never used (SA4006)"
	for command, tool := range map[string]string{"staticcheck ./...": "staticcheck", "golangci-lint run": golangci, "tools/check.sh": golangci} {
		check(t, parseGolangci(stepOf("Checks", append(scriptOf(command), line)...)), []want{{model.FailLint, tool, "", "cart/cart.go", 9, "SA4006"}})
	}
}

func TestMoreIssuesOfALinterAreCounted(t *testing.T) {
	t.Parallel()
	lines := scriptOf("tools/lint.sh")
	for range maxPerTool + 4 {
		lines = append(lines, "a.go:1:1: no-globals: a package variable")
	}
	got := parseGoBuild(stepOf("Lint", lines...))
	if len(got) != maxPerTool+1 || got[maxPerTool].Title != "and 4 more lint issues" || got[maxPerTool].Hint != got[0].Hint {
		t.Errorf("%d failures, the last is %+v", len(got), got[len(got)-1])
	}
}

func TestAFailureOfALinterNamesTheRuleThatFoundIt(t *testing.T) {
	t.Parallel()
	for file, rules := range map[string][]string{
		"golangci.txt":       {"staticcheck", "errcheck", ""},
		"eslint-stylish.txt": {"@typescript-eslint/no-unused-vars", "@typescript-eslint/explicit-function-return-type", ""},
		"eslint-unix.txt":    {"no-unused-vars"},
		"oxlint.txt":         {"eslint(no-unused-vars)", "eslint(no-debugger)"},
		"oxlint-plain.txt":   {"eslint(no-unused-vars)", "typescript-eslint(no-floating-promises)"},
		"lint-script.txt":    {"noskipenv", "noskipenv", "clock-seam", "clock-seam", "doc-comment"},
		"go-vet-step.txt":    {"", ""},
	} {
		var got []string
		for _, f := range diagnoseSegment(segOf(t, file)) {
			got = append(got, f.Rule)
		}
		if !slices.Equal(got, rules) {
			t.Errorf("%s: rules = %q, want %q", file, got, rules)
		}
	}
}

func TestAWordOfTheCompilerIsNoRule(t *testing.T) {
	t.Parallel()
	for _, said := range []string{
		"undefined: ErrMissing",
		"usage: //go:embed pattern...",
		"go:wasmimport: unsupported parameter type string",
		"append: len-only update",
		"convert: using global for interface value: x",
		"slice: omit slice operation",
		"error: unknown type name 'size'",
		"warning: implicit declaration of function 'size'",
		"note: declared here",
	} {
		got := parseGoBuild(stepOf("Checks", append(scriptOf("tools/check.sh"), "a.go:3:7: "+said)...))
		if len(got) != 1 || got[0].Kind != model.FailBuild || got[0].Rule != "" {
			t.Errorf("%q is read as %+v", said, got)
		}
	}
}
