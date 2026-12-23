package model

import (
	"context"
	"fmt"
	"sort"
	"strings"
)

// WorkflowJob is one job as declared in the workflow file.
type WorkflowJob struct {
	ID             string
	Name           string
	Needs          []string
	Reusable       bool
	TimeoutMinutes int
}

// WorkflowSource returns the jobs declared in the workflow file of a run at its commit.
type WorkflowSource interface {
	WorkflowJobs(ctx context.Context, run Run) ([]WorkflowJob, error)
}

// MatrixInfo places a node inside the expansion of one workflow job.
type MatrixInfo struct {
	Group string `json:"group"`
	Index int    `json:"index"`
	Total int    `json:"total"`
}

// GraphNode is one job, or one matrix expansion of a job, in the pipeline graph; a kept one ran in an earlier attempt and has no figures here.
type GraphNode struct {
	ID         string      `json:"id"`
	Label      string      `json:"label"`
	JobIDs     []int64     `json:"job_ids"`
	Status     Status      `json:"status"`
	Conclusion Conclusion  `json:"conclusion,omitempty"`
	Kept       bool        `json:"kept,omitempty"`
	Pct        *float64    `json:"pct"`
	DurationS  float64     `json:"duration_s"`
	QueueS     float64     `json:"queue_s"`
	CPUAvg     *float64    `json:"cpu_avg"`
	MemPeakPct *float64    `json:"mem_peak_pct"`
	Findings   int         `json:"findings"`
	TopSev     string      `json:"top_severity,omitempty"`
	Lane       string      `json:"lane"`
	Matrix     *MatrixInfo `json:"matrix,omitempty"`
}

// GraphEdge says that node To waits for node From.
type GraphEdge struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// GraphLane is one stage of the pipeline.
type GraphLane struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// Graph is the body of GET /api/run/graph.
type Graph struct {
	Nodes []GraphNode `json:"nodes"`
	Edges []GraphEdge `json:"edges"`
	Lanes []GraphLane `json:"lanes"`
}

func baseName(name string) string {
	if i := strings.Index(name, " ("); i > 0 && strings.HasSuffix(name, ")") {
		return name[:i]
	}
	return name
}

// MatchWorkflowJob finds the declaration a job name comes from: by name, by id, by a templated name prefix, then by the caller of a reusable workflow.
func MatchWorkflowJob(defs []WorkflowJob, jobName string) *WorkflowJob {
	base := baseName(jobName)
	for i := range defs {
		if defs[i].Name == jobName || defs[i].Name == base {
			return &defs[i]
		}
	}
	for i := range defs {
		if defs[i].ID == jobName || defs[i].ID == base {
			return &defs[i]
		}
	}
	var best *WorkflowJob
	bestLen := 0
	for i := range defs {
		pre, _, ok := strings.Cut(defs[i].Name, "${{")
		if !ok || strings.TrimSpace(pre) == "" {
			continue
		}
		if strings.HasPrefix(jobName, pre) && len(pre) > bestLen {
			best, bestLen = &defs[i], len(pre)
		}
	}
	if best != nil {
		return best
	}
	if caller, _, ok := strings.Cut(jobName, " / "); ok {
		for i := range defs {
			if defs[i].Reusable && (defs[i].ID == caller || defs[i].Name == caller) {
				return &defs[i]
			}
		}
	}
	return nil
}

// SeverityRank orders a severity from info (1) to critical (5); an unknown value ranks 0.
func SeverityRank(s string) int {
	switch s {
	case SeverityCritical:
		return 5
	case SeverityHigh:
		return 4
	case SeverityMedium:
		return 3
	case SeverityLow:
		return 2
	case SeverityInfo:
		return 1
	}
	return 0
}

type jobFindings struct {
	n   int
	top string
}

func findingsByJob(a Analysis) map[int64]jobFindings {
	out := map[int64]jobFindings{}
	for _, f := range a.Findings {
		if f.JobID == 0 {
			continue
		}
		jf := out[f.JobID]
		jf.n++
		if SeverityRank(f.Severity) > SeverityRank(jf.top) {
			jf.top = f.Severity
		}
		out[f.JobID] = jf
	}
	return out
}

func nodeOf(jv JobView, fs map[int64]jobFindings) GraphNode {
	n := GraphNode{
		Label: jv.Name, JobIDs: []int64{jv.ID}, Status: jv.Status, Conclusion: jv.Conclusion, Kept: jv.Kept,
		DurationS: jv.DurationS, QueueS: jv.QueueS,
	}
	switch {
	case jv.Status == StatusCompleted:
		p := 100.0
		n.Pct = &p
	case jv.Progress != nil:
		p := jv.Progress.Pct
		n.Pct = &p
	}
	if fp := jv.Footprint; fp != nil && fp.Samples > 0 {
		cpu, mem := fp.CPUAvg, fp.MemPeakPct
		n.CPUAvg, n.MemPeakPct = &cpu, &mem
	}
	n.Findings, n.TopSev = fs[jv.ID].n, fs[jv.ID].top
	return n
}

type placed struct {
	def *WorkflowJob
}

// BuildGraph lays the jobs of v out as nodes, expands matrices and draws one edge per needs relation of defs; with no defs there are no edges and one lane.
func BuildGraph(v RunView, defs []WorkflowJob) Graph {
	fs := findingsByJob(v.Analysis)
	count := map[string]int{}
	pl := make([]placed, len(v.Jobs))
	for i, jv := range v.Jobs {
		pl[i].def = MatchWorkflowJob(defs, jv.Name)
		key := jv.Group
		if pl[i].def != nil {
			key = "def:" + pl[i].def.ID
		}
		if key != "" {
			count[key]++
		}
	}
	used := map[string]bool{}
	next := map[string]int{}
	nodes := make([]GraphNode, len(v.Jobs))
	byDef := map[string][]string{}
	nodeDef := make([]string, len(v.Jobs))
	for i, jv := range v.Jobs {
		n := nodeOf(jv, fs)
		group, key := jv.Group, jv.Group
		if d := pl[i].def; d != nil {
			group, key = d.ID, "def:"+d.ID
			nodeDef[i] = d.ID
		}
		id := jv.Name
		if group != "" {
			id = group
		}
		if group != "" && count[key] > 1 {
			idx := next[key]
			if jv.Group != "" && !used[fmt.Sprintf("%s#%d", group, jv.Index)] {
				idx = jv.Index
			}
			for used[fmt.Sprintf("%s#%d", group, idx)] {
				idx++
			}
			next[key] = idx + 1
			id = fmt.Sprintf("%s#%d", group, idx)
			n.Matrix = &MatrixInfo{Group: group, Index: idx, Total: count[key]}
		}
		if used[id] {
			id = fmt.Sprintf("%s#j%d", id, jv.ID)
		}
		used[id] = true
		n.ID = id
		nodes[i] = n
		if nodeDef[i] != "" {
			byDef[nodeDef[i]] = append(byDef[nodeDef[i]], id)
		}
	}
	depth := map[string]int{}
	var depthOf func(id string, seen map[string]bool) int
	declared := map[string]*WorkflowJob{}
	for i := range defs {
		declared[defs[i].ID] = &defs[i]
	}
	depthOf = func(id string, seen map[string]bool) int {
		if d, ok := depth[id]; ok {
			return d
		}
		if seen[id] || declared[id] == nil {
			return 0
		}
		seen[id] = true
		d := 0
		for _, need := range declared[id].Needs {
			if len(byDef[need]) > 0 {
				d = max(d, depthOf(need, seen)+1)
			}
		}
		depth[id] = d
		return d
	}
	var edges []GraphEdge
	seenEdge := map[GraphEdge]bool{}
	top := 0
	for i := range nodes {
		d := 0
		if def := nodeDef[i]; def != "" {
			d = depthOf(def, map[string]bool{})
			for _, need := range declared[def].Needs {
				for _, from := range byDef[need] {
					e := GraphEdge{From: from, To: nodes[i].ID}
					if !seenEdge[e] {
						seenEdge[e] = true
						edges = append(edges, e)
					}
				}
			}
		}
		nodes[i].Lane = fmt.Sprintf("stage-%d", d+1)
		top = max(top, d)
	}
	sort.Slice(edges, func(a, b int) bool {
		if edges[a].From != edges[b].From {
			return edges[a].From < edges[b].From
		}
		return edges[a].To < edges[b].To
	})
	lanes := make([]GraphLane, 0, top+1)
	for d := 0; d <= top; d++ {
		lanes = append(lanes, GraphLane{ID: fmt.Sprintf("stage-%d", d+1), Label: fmt.Sprintf("Stage %d", d+1)})
	}
	if edges == nil {
		edges = []GraphEdge{}
	}
	return Graph{Nodes: nodes, Edges: edges, Lanes: lanes}
}
