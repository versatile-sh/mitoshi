package server

import (
	"net/http"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestTheSuitesAreRankedPagedAndNarrowed(t *testing.T) {
	t.Parallel()
	st, use := withMemory(t)
	other := failedRun("o/r", 102, 3*time.Hour)
	other.Runs[0].Run.Framework, other.Actor = "go", "ana"
	putAll(t, st, failedRun("o/r", 100, time.Hour), failedRun("o/r", 101, 2*time.Hour), other)
	h := browserServer(t, newBrowserFake(t), use)
	first := browserJSON[model.E2ESuites](t, h, "/api/e2e/suites?limit=1")
	if first.Total != 2 || len(first.Suites) != 1 || first.Suites[0].Framework != "playwright" || first.Suites[0].Runs != 2 || first.Suites[0].Failed != 2 || first.Coverage.Runs != 3 || first.Next == "" {
		t.Errorf("first page = %+v", first)
	}
	second := browserJSON[model.E2ESuites](t, h, "/api/e2e/suites?limit=1&cursor="+first.Next)
	if len(second.Suites) != 1 || second.Suites[0].Framework != "go" || second.Suites[0].LastRunID != 102 || second.Next != "" {
		t.Errorf("second page = %+v", second)
	}
	if ana := browserJSON[model.E2ESuites](t, h, "/api/e2e/suites?actor=ana"); ana.Total != 1 || ana.Suites[0].Framework != "go" || ana.Coverage.Runs != 1 {
		t.Errorf("of one author = %+v", ana)
	}
	if none := browserJSON[model.E2ESuites](t, h, "/api/e2e/suites?branch=none"); none.Total != 0 || none.Suites == nil {
		t.Errorf("nothing left = %+v", none)
	}
	for _, bad := range []string{"cursor=eA", "sort=x", "format=xml", "os=plan9"} {
		if code := do(h, http.MethodGet, "/api/e2e/suites?"+bad, nil).Code; code != http.StatusBadRequest {
			t.Errorf("%s: %d", bad, code)
		}
	}
}
