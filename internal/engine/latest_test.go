package engine

import (
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestLatestSummariesStayBounded(t *testing.T) {
	t.Parallel()
	var l latestSummaries
	for i := 0; i < latestCap+10; i++ {
		l.put(model.RunRef{Repo: "o/r", ID: int64(i + 1)}, model.Analysis{Findings: []model.Finding{{Severity: model.SeverityHigh}}}, nil, nil)
	}
	if len(l.byRun) != latestCap || len(l.order) != latestCap {
		t.Fatalf("size = %d/%d, want %d", len(l.byRun), len(l.order), latestCap)
	}
	if _, ok := l.get(model.RunRef{Repo: "o/r", ID: 1}); ok {
		t.Fatal("oldest entry was not evicted")
	}
	if v, ok := l.get(model.RunRef{Repo: "o/r", ID: latestCap + 10}); !ok || v.findings != 1 || v.top != model.SeverityHigh {
		t.Fatalf("newest = %+v %v", v, ok)
	}
}
