package diag

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func read(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func segOf(t *testing.T, name string) Segment {
	t.Helper()
	lines := strings.Split(strings.TrimSuffix(read(t, name), "\n"), "\n")
	return Segment{Step: 1, Name: "step", First: 1, Lines: lines, Raw: lines, Failed: true, Conclusion: model.ConclusionFailure}
}

type want struct {
	kind  string
	tool  string
	test  string
	file  string
	line  int
	title string
}

func check(t *testing.T, got []model.Failure, wants []want) {
	t.Helper()
	if len(got) != len(wants) {
		t.Fatalf("got %d failures, want %d: %+v", len(got), len(wants), got)
	}
	for i, w := range wants {
		g := got[i]
		if g.Kind != w.kind || g.Tool != w.tool {
			t.Errorf("[%d] kind/tool = %s/%s, want %s/%s", i, g.Kind, g.Tool, w.kind, w.tool)
		}
		if w.test != "" && g.Test != w.test {
			t.Errorf("[%d] test = %q, want %q", i, g.Test, w.test)
		}
		if w.file != "" && g.File != w.file {
			t.Errorf("[%d] file = %q, want %q", i, g.File, w.file)
		}
		if w.line != 0 && g.Line != w.line {
			t.Errorf("[%d] line = %d, want %d", i, g.Line, w.line)
		}
		if w.title != "" && !strings.Contains(g.Title, w.title) {
			t.Errorf("[%d] title = %q, want it to contain %q", i, g.Title, w.title)
		}
		if g.Hint == "" || g.Message == "" || g.Title == "" {
			t.Errorf("[%d] missing hint, message or title: %+v", i, g)
		}
	}
}

func TestParsers(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		file  string
		parse parser
		want  []want
	}{
		{"go test subtests", "go-test.txt", parseGoTest, []want{
			{model.FailTest, "go test", "TestRetry", "retry_test.go", 42, "TestRetry failed in github.com/acme/svc/internal/cache"},
			{model.FailTest, "go test", "TestCache/evicts_oldest", "cache_test.go", 77, ""},
		}},
		{"go test panic merges into the failing test", "go-test-panic.txt", parseGoTest, []want{
			{model.FailTest, "go test", "TestHandler", "/home/runner/work/svc/svc/internal/api/handler.go", 58, ""},
		}},
		{"go test timeout", "go-test-timeout.txt", parseGoTest, []want{
			{model.FailTimeout, "go test", "TestSlowSync", "", 0, "timed out after 10m0s"},
		}},
		{"go test race", "go-test-race.txt", parseGoTest, []want{
			{model.FailTest, "go test", "TestCounter", "testing.go", 1398, ""},
			{model.FailTest, "go test", "", "/home/runner/work/svc/svc/internal/counter/counter.go", 17, "data race"},
		}},
		{"go test json", "go-test-json.txt", parseGoTest, []want{
			{model.FailTest, "go test", "TestSum", "sum_test.go", 15, ""},
		}},
		{"go build", "go-build.txt", parseGoBuild, []want{
			{model.FailBuild, "go build", "", "internal/store/store.go", 41, "declared and not used"},
			{model.FailBuild, "go build", "", "internal/store/store.go", 57, "undefined"},
		}},
		{"go vet", "go-vet.txt", parseGoBuild, []want{
			{model.FailLint, "go vet", "", "internal/log/log.go", 19, "fmt.Printf"},
		}},
		{"go modules", "go-deps.txt", parseGoBuild, []want{
			{model.FailDependency, "go", "", "", 0, "missing go.sum entry"},
		}},
		{"jest", "jest.txt", parseJest, []want{
			{model.FailTest, "jest", "Cart › applies coupon", "src/cart/cart.test.ts", 23, ""},
			{model.FailTest, "jest", "Cart › removes item", "src/cart/cart.ts", 31, ""},
		}},
		{"jest suite failed to run", "jest-suite.txt", parseJest, []want{
			{model.FailBuild, "jest", "", "src/legacy/old.test.js", 1, "failed to run"},
		}},
		{"vitest", "vitest.txt", parseJest, []want{
			{model.FailTest, "vitest", "sum > adds negatives", "src/math/sum.test.ts", 12, ""},
		}},
		{"pytest", "pytest.txt", parsePytest, []want{
			{model.FailTest, "pytest", "test_invoice_total", "tests/test_billing.py", 9, ""},
			{model.FailDependency, "pytest", "", "tests/test_ledger.py", 0, ""},
		}},
		{"golangci-lint", "golangci.txt", parseGolangci, []want{
			{model.FailLint, "golangci-lint", "", "internal/api/handler.go", 31, "staticcheck"},
			{model.FailLint, "golangci-lint", "", "internal/api/handler.go", 88, "errcheck"},
			{model.FailBuild, "golangci-lint", "", "internal/api/model.go", 12, "typecheck"},
		}},
		{"eslint stylish", "eslint-stylish.txt", parseESLint, []want{
			{model.FailLint, "eslint", "", "/home/runner/work/web/web/src/components/Cart.tsx", 14, "no-unused-vars"},
			{model.FailLint, "eslint", "", "/home/runner/work/web/web/src/components/Cart.tsx", 58, "explicit-function-return-type"},
			{model.FailLint, "eslint", "", "/home/runner/work/web/web/src/lib/api.ts", 7, "Parsing error"},
		}},
		{"eslint unix", "eslint-unix.txt", parseESLint, []want{
			{model.FailLint, "eslint", "", "/home/runner/work/web/web/src/a.js", 3, "no-unused-vars"},
		}},
		{"oxlint", "oxlint.txt", parseESLint, []want{
			{model.FailLint, "oxlint", "", "src/util.ts", 3, ""},
			{model.FailLint, "oxlint", "", "src/util.ts", 8, "debugger"},
		}},
		{"oxlint in a log that is no terminal", "oxlint-plain.txt", parseESLint, []want{
			{model.FailLint, "oxlint", "", "src/util.ts", 3, "eslint(no-unused-vars): Variable 'x'"},
			{model.FailLint, "oxlint", "", "src/copy.ts", 8, "typescript-eslint(no-floating-promises)"},
		}},
		{"tsc plain", "tsc.txt", parseTSC, []want{
			{model.FailBuild, "tsc", "", "src/index.ts", 12, "TS2322"},
			{model.FailBuild, "tsc", "", "src/lib/util.ts", 40, "TS2345"},
		}},
		{"tsc pretty", "tsc-pretty.txt", parseTSC, []want{
			{model.FailBuild, "tsc", "", "src/a.ts", 5, "TS2304"},
		}},
		{"npm eresolve", "npm-eresolve.txt", parseNPM, []want{
			{model.FailDependency, "npm", "", "", 0, "ERESOLVE"},
		}},
		{"npm timeout and lifecycle", "npm-timeout.txt", parseNPM, []want{
			{model.FailDependency, "npm", "", "", 0, "ETIMEDOUT"},
			{model.FailUnknown, "npm", "", "", 0, "ELIFECYCLE"},
		}},
		{"pnpm lockfile", "pnpm.txt", parseNPM, []want{
			{model.FailDependency, "pnpm", "", "", 0, "ERR_PNPM_OUTDATED_LOCKFILE"},
		}},
		{"docker build", "docker.txt", parseDocker, []want{
			{model.FailBuild, "docker", "", "Dockerfile", 12, "`npm ci` exited 1"},
		}},
		{"out of memory", "infra-oom.txt", parseInfra, []want{
			{model.FailInfra, "runner", "", "", 0, "out of memory"},
		}},
		{"disk full", "infra-disk.txt", parseInfra, []want{
			{model.FailInfra, "runner", "", "", 0, "disk"},
		}},
		{"runner shutdown", "infra-shutdown.txt", parseInfra, []want{
			{model.FailInfra, "runner", "", "", 0, "shutdown"},
		}},
		{"permission", "perm.txt", parsePermission, []want{
			{model.FailPermission, "github", "", "", 0, "permission"},
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			check(t, tc.parse(segOf(t, tc.file)), tc.want)
		})
	}
}

func TestParsersIgnoreUnrelatedOutput(t *testing.T) {
	t.Parallel()
	seg := segOf(t, "docker.txt")
	for name, p := range map[string]parser{"gotest": parseGoTest, "jest": parseJest, "pytest": parsePytest, "golangci": parseGolangci, "eslint": parseESLint, "tsc": parseTSC, "npm": parseNPM, "perm": parsePermission} {
		if got := p(seg); len(got) != 0 {
			t.Errorf("%s parsed docker output: %+v", name, got)
		}
	}
}

func TestGoCompileLinesOfLintersAreNotBuildErrors(t *testing.T) {
	t.Parallel()
	if got := parseGoBuild(segOf(t, "golangci.txt")); len(got) != 0 {
		t.Fatalf("golangci issues parsed as build errors: %+v", got)
	}
}

func TestGoTestJSONReportsBuildFailedPackage(t *testing.T) {
	t.Parallel()
	log := `{"Action":"output","Package":"p/q","Output":"# p/q [p/q.test]\n"}` + "\n" +
		`{"Action":"output","Package":"p/q","Output":"./q_test.go:5:2: undefined: x\n"}` + "\n" +
		`{"Action":"output","Package":"p/q","Output":"FAIL\tp/q [build failed]\n"}` + "\n" +
		`{"Action":"fail","Package":"p/q","Elapsed":0}` + "\n"
	lines := strings.Split(strings.TrimSuffix(log, "\n"), "\n")
	got := parseGoTest(Segment{First: 1, Lines: lines, Raw: lines})
	check(t, got, []want{{model.FailBuild, "go test", "", "", 0, "failed to build"}})
}

func TestJUnit(t *testing.T) {
	t.Parallel()
	got := ParseJUnit([]byte(read(t, "junit.xml")))
	check(t, got, []want{
		{model.FailTest, "junit", "tests.test_billing.test_invoice_total", "tests/test_billing.py", 9, ""},
		{model.FailTest, "junit", "A.b", "", 0, ""},
	})
	if got[0].Message != "assert 15 == 16" || got[1].Message != "boom" {
		t.Errorf("messages = %q, %q", got[0].Message, got[1].Message)
	}
	if len(got[0].Excerpt) != 3 {
		t.Errorf("excerpt = %v", got[0].Excerpt)
	}
}

func TestJUnitRejectsGarbageAndSingleSuiteRoot(t *testing.T) {
	t.Parallel()
	if got := ParseJUnit([]byte("not xml")); len(got) != 0 {
		t.Errorf("garbage parsed: %+v", got)
	}
	if got := ParseJUnit(make([]byte, maxJUnitBytes+1)); len(got) != 0 {
		t.Errorf("oversized parsed: %+v", got)
	}
	single := `<testsuite name="s"><testcase classname="C" name="n"><failure message="m"/></testcase></testsuite>`
	check(t, ParseJUnit([]byte(single)), []want{{model.FailTest, "junit", "C.n", "", 0, ""}})
}

func TestExcerptIsCapped(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	b.WriteString("npm error code ERESOLVE\n")
	for i := 0; i < 100; i++ {
		b.WriteString("npm error line\n")
	}
	lines := strings.Split(strings.TrimSuffix(b.String(), "\n"), "\n")
	got := finalize(model.Job{ID: 1}, parseNPM(Segment{First: 1, Lines: lines, Raw: lines}))
	if len(got) != 1 || len(got[0].Excerpt) > maxExcerpt {
		t.Fatalf("excerpt length = %d", len(got[0].Excerpt))
	}
}

func TestLintOverflowIsSummarized(t *testing.T) {
	t.Parallel()
	var lines []string
	for i := 0; i < maxPerTool+7; i++ {
		lines = append(lines, "pkg/a.go:1:1: problem (errcheck)")
	}
	got := parseGolangci(Segment{First: 1, Lines: lines, Raw: lines})
	if len(got) != maxPerTool+1 || !strings.Contains(got[len(got)-1].Title, "7 more") {
		t.Fatalf("got %d failures, last %q", len(got), got[len(got)-1].Title)
	}
}
