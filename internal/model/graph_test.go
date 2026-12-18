package model

import (
	"reflect"
	"testing"
)

func jobView(id int64, name, group string, index int, st Status) JobView {
	return JobView{Job: Job{ID: id, Name: name, Group: group, Index: index, Status: st}}
}

func nodeIDs(g Graph) []string {
	ids := make([]string, len(g.Nodes))
	for i, n := range g.Nodes {
		ids[i] = n.ID
	}
	return ids
}

func TestBuildGraphEdgesFromNeeds(t *testing.T) {
	t.Parallel()
	v := RunView{Jobs: []JobView{
		jobView(1, "lint", "", 0, StatusCompleted), jobView(2, "build", "", 0, StatusCompleted),
		jobView(3, "test", "", 0, StatusInProgress), jobView(4, "deploy", "", 0, StatusQueued),
	}}
	defs := []WorkflowJob{
		{ID: "lint"}, {ID: "build"}, {ID: "test", Needs: []string{"build", "lint"}}, {ID: "deploy", Needs: []string{"test", "build"}},
	}
	g := BuildGraph(v, defs)
	wantEdges := []GraphEdge{{"build", "deploy"}, {"build", "test"}, {"lint", "test"}, {"test", "deploy"}}
	if !reflect.DeepEqual(g.Edges, wantEdges) {
		t.Fatalf("edges = %+v", g.Edges)
	}
	lanes := map[string]string{}
	for _, n := range g.Nodes {
		lanes[n.ID] = n.Lane
	}
	if lanes["lint"] != "stage-1" || lanes["test"] != "stage-2" || lanes["deploy"] != "stage-3" || len(g.Lanes) != 3 {
		t.Fatalf("lanes = %v %+v", lanes, g.Lanes)
	}
}

func TestBuildGraphMatrixExpansion(t *testing.T) {
	t.Parallel()
	v := RunView{Jobs: []JobView{
		jobView(1, "build", "", 0, StatusCompleted),
		jobView(2, "test (1, 2)", "test (1)", 2, StatusCompleted),
		jobView(3, "test (1, 1)", "test (1)", 1, StatusCompleted),
		jobView(4, "deploy", "", 0, StatusCompleted),
	}}
	defs := []WorkflowJob{
		{ID: "build"}, {ID: "test", Name: "test (${{ matrix.n }}, ${{ matrix.total }})", Needs: []string{"build"}},
		{ID: "deploy", Needs: []string{"test"}},
	}
	g := BuildGraph(v, defs)
	if got, want := nodeIDs(g), []string{"build", "test#2", "test#1", "deploy"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("ids = %v", got)
	}
	m := g.Nodes[1].Matrix
	if m == nil || m.Group != "test" || m.Index != 2 || m.Total != 2 || g.Nodes[0].Matrix != nil {
		t.Fatalf("matrix = %+v", m)
	}
	wantEdges := []GraphEdge{{"build", "test#1"}, {"build", "test#2"}, {"test#1", "deploy"}, {"test#2", "deploy"}}
	if !reflect.DeepEqual(g.Edges, wantEdges) {
		t.Fatalf("edges = %+v", g.Edges)
	}
}

func TestBuildGraphWithoutWorkflowFile(t *testing.T) {
	t.Parallel()
	v := RunView{Jobs: []JobView{
		jobView(1, "build", "", 0, StatusCompleted), jobView(2, "shard (1)", "shard", 1, StatusCompleted),
		jobView(3, "shard (2)", "shard", 2, StatusCompleted),
	}}
	g := BuildGraph(v, nil)
	if len(g.Edges) != 0 || g.Edges == nil || len(g.Lanes) != 1 || g.Lanes[0].ID != "stage-1" {
		t.Fatalf("edges=%v lanes=%v", g.Edges, g.Lanes)
	}
	if got, want := nodeIDs(g), []string{"build", "shard#1", "shard#2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("ids = %v", got)
	}
	for _, n := range g.Nodes {
		if n.Lane != "stage-1" {
			t.Errorf("%s on %s", n.ID, n.Lane)
		}
	}
}

func TestBuildGraphNoNeedsIsOneStage(t *testing.T) {
	t.Parallel()
	v := RunView{Jobs: []JobView{jobView(1, "a", "", 0, StatusCompleted), jobView(2, "b", "", 0, StatusCompleted)}}
	g := BuildGraph(v, []WorkflowJob{{ID: "a"}, {ID: "b"}})
	if len(g.Edges) != 0 || len(g.Lanes) != 1 {
		t.Fatalf("graph = %+v", g)
	}
}

func TestBuildGraphIgnoresMissingAndCyclicNeeds(t *testing.T) {
	t.Parallel()
	v := RunView{Jobs: []JobView{jobView(1, "a", "", 0, StatusCompleted), jobView(2, "b", "", 0, StatusCompleted)}}
	g := BuildGraph(v, []WorkflowJob{{ID: "a", Needs: []string{"b", "ghost"}}, {ID: "b", Needs: []string{"a"}}})
	if len(g.Nodes) != 2 || len(g.Lanes) == 0 {
		t.Fatalf("graph = %+v", g)
	}
}

func TestBuildGraphNodeNumbers(t *testing.T) {
	t.Parallel()
	done := jobView(1, "a", "", 0, StatusCompleted)
	done.DurationS, done.QueueS = 90, 4
	done.Footprint = &Footprint{Samples: 5, CPUAvg: 61.5, MemPeakPct: 42}
	running := jobView(2, "b", "", 0, StatusInProgress)
	running.Progress = &StepProgress{Level: ProgressMeasured, Pct: 37}
	queued := jobView(3, "c", "", 0, StatusQueued)
	v := RunView{Jobs: []JobView{done, running, queued}, Analysis: Analysis{Findings: []Finding{
		{JobID: 1, Severity: SeverityLow}, {JobID: 1, Severity: SeverityHigh}, {JobID: 9, Severity: SeverityCritical},
	}}}
	g := BuildGraph(v, nil)
	a, b, c := g.Nodes[0], g.Nodes[1], g.Nodes[2]
	if a.Pct == nil || *a.Pct != 100 || a.DurationS != 90 || a.QueueS != 4 || a.CPUAvg == nil || *a.CPUAvg != 61.5 || *a.MemPeakPct != 42 {
		t.Fatalf("done node = %+v", a)
	}
	if a.Findings != 2 || a.TopSev != SeverityHigh || !reflect.DeepEqual(a.JobIDs, []int64{1}) {
		t.Fatalf("findings = %d %s %v", a.Findings, a.TopSev, a.JobIDs)
	}
	if b.Pct == nil || *b.Pct != 37 || b.CPUAvg != nil || c.Pct != nil || c.Findings != 0 {
		t.Fatalf("b = %+v c = %+v", b, c)
	}
}

func TestMatchWorkflowJob(t *testing.T) {
	t.Parallel()
	defs := []WorkflowJob{
		{ID: "lint"}, {ID: "named", Name: "Friendly name"}, {ID: "port", Name: "portability (${{ matrix.os }})"},
		{ID: "caller", Reusable: true},
	}
	tests := map[string]string{
		"lint": "lint", "lint (shard 1)": "lint", "Friendly name": "named", "portability (macos)": "port",
		"caller / inner": "caller", "unknown": "",
	}
	for name, want := range tests {
		got := MatchWorkflowJob(defs, name)
		switch {
		case want == "" && got != nil, want != "" && (got == nil || got.ID != want):
			t.Errorf("%q: got %+v want %s", name, got, want)
		}
	}
}
