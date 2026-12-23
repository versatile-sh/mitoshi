package repohygiene

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"slices"
	"strings"
	"testing"
)

var (
	// measuring are the functions and fields that say how long a job ran or waited, or what it costs.
	measuring = []string{"BilledMin", "BilledMinutes", "Charge", "DurationS", "JobDurationS", "Minutes", "QueueS"}

	// everyJob are the functions that measure each job a run lists on purpose, with the reason; none of them adds anything up.
	everyJob = map[string]string{
		"internal/detect/reg.go historyIndex":   "how long a job takes, one value for each run before: a job of an earlier attempt took that long",
		"internal/server/api/api.go trendPoint": "how long each job of a run took, one value for each job, whichever attempt ran it",
		"internal/server/cards/pulls.go jobsOf": "the card of a pull request shows each job once, whichever attempt ran it",
		"internal/tuning/fit.go observe":        "it learns only from runs that passed at the first attempt",
	}
)

func nameOf(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.SelectorExpr:
		return e.Sel.Name
	case *ast.CallExpr:
		return nameOf(e.Fun)
	}
	return ""
}

func isNamed(e ast.Expr, name string) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == name && name != "_"
}

func measured(body ast.Node, job string) bool {
	found, reads := false, map[string]bool{}
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			found = found || slices.Contains(measuring, nameOf(n.Fun)) && slices.ContainsFunc(n.Args, func(a ast.Expr) bool { return isNamed(a, job) })
		case *ast.SelectorExpr:
			if isNamed(n.X, job) {
				found, reads[n.Sel.Name] = found || slices.Contains(measuring, n.Sel.Name), true
			}
		}
		return !found
	})
	return found || reads["StartedAt"] && (reads["CompletedAt"] || reads["CreatedAt"])
}

// rawSums names the functions of a file that measure the jobs of the list as GitHub gives it, in which an attempt has the jobs of the one before it too.
func rawSums(t *testing.T, name string, src []byte) (found []string) {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), name, src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		var attempts []string
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			loop, ok := n.(*ast.RangeStmt)
			if !ok || loop.Value == nil {
				return true
			}
			if nameOf(loop.X) == "Attempts" {
				attempts = append(attempts, nameOf(loop.Value))
			}
			list, ok := loop.X.(*ast.SelectorExpr)
			if ok && list.Sel.Name == "Jobs" && !slices.Contains(attempts, nameOf(list.X)) && measured(loop.Body, nameOf(loop.Value)) {
				found = append(found, name+" "+fn.Name.Name)
			}
			return true
		})
	}
	return found
}

func TestWhatAddsUpJobsAsksForThoseThatRan(t *testing.T) {
	t.Parallel()
	all, err := published()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for name, src := range all {
		if path.Ext(name) != ".go" || !strings.HasPrefix(name, "internal/") && !strings.HasPrefix(name, "cmd/") {
			continue
		}
		for _, at := range rawSums(t, name, src) {
			if seen[at] = true; everyJob[at] == "" {
				t.Errorf("%s measures every job that GitHub lists, also those of an earlier attempt: go through Ran() for one attempt or Executions() for the whole run", at)
			}
		}
	}
	for at, why := range everyJob {
		if !seen[at] {
			t.Errorf("%s no longer measures every job (%s): take it out of the list", at, why)
		}
	}
}

func TestTheSearchForRawSumsFindsThem(t *testing.T) {
	t.Parallel()
	for src, want := range map[string]bool{
		`for _, j := range run.Jobs { s += detect.JobDurationS(j, now) }`:                                 true,
		`for _, jv := range v.Jobs { s += jv.DurationS }`:                                                 true,
		`for _, j := range run.Jobs { if j.Status == "" { n += p.Charge(j, now).Minutes } }`:              true,
		`for _, j := range run.Jobs { s += model.Span(j.StartedAt, j.CompletedAt, now) }`:                 true,
		`for _, j := range run.Jobs { s += j.StartedAt.Sub(j.CreatedAt).Seconds() }`:                      true,
		`for _, j := range run.Jobs { end = later(end, j.CompletedAt) }`:                                  false,
		`for _, j := range run.Ran() { s += detect.JobDurationS(j, now) }`:                                false,
		`for _, a := range run.Attempts() { for _, j := range a.Jobs { s += p.Charge(j, now).Minutes } }`: false,
		`for _, j := range run.Jobs { names[j.ID] = j.Name }`:                                             false,
	} {
		if got := len(rawSums(t, "sum.go", []byte("package p\nfunc sum() { "+src+" }"))) == 1; got != want {
			t.Errorf("%s: found = %t", src, got)
		}
	}
}
