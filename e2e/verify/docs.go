package main

type progress struct {
	Level string  `json:"level"`
	Pct   float64 `json:"pct"`
	Basis string  `json:"basis"`
	ETAS  float64 `json:"eta_s"`
}

type footprint struct {
	Samples    int     `json:"samples"`
	CPUAvg     float64 `json:"cpu_avg"`
	CPUP95     float64 `json:"cpu_p95"`
	MemPeakPct float64 `json:"mem_peak_pct"`
	WriteBytes float64 `json:"write_bytes"`
	Saturation string  `json:"saturation"`
}

type trend struct {
	N       int     `json:"n"`
	DeltaS  float64 `json:"delta_s"`
	Verdict string  `json:"verdict"`
}

type procRow struct {
	Name   string  `json:"name"`
	CPUS   float64 `json:"cpu_s"`
	RSSMax uint64  `json:"rss_peak"`
}

type taskRow struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
}

type profile struct {
	Procs []procRow `json:"procs"`
	Tasks []taskRow `json:"tasks"`
}

type stepView struct {
	Number     int        `json:"number"`
	Name       string     `json:"name"`
	Status     string     `json:"status"`
	Conclusion string     `json:"conclusion"`
	DurationS  float64    `json:"duration_s"`
	PctOfJob   float64    `json:"pct_of_job"`
	Progress   *progress  `json:"progress"`
	Trend      *trend     `json:"trend"`
	Footprint  *footprint `json:"footprint"`
	Profile    *profile   `json:"profile"`
	CPUAvg     float64    `json:"cpu_avg"`
	DiskWrite  float64    `json:"disk_write"`
	Saturation string     `json:"saturation"`
	Findings   []string   `json:"findings"`
}

type jobView struct {
	ID         int64      `json:"id"`
	Name       string     `json:"name"`
	Group      string     `json:"group"`
	Status     string     `json:"status"`
	Conclusion string     `json:"conclusion"`
	DurationS  float64    `json:"duration_s"`
	Progress   *progress  `json:"progress"`
	Footprint  *footprint `json:"footprint"`
	StepViews  []stepView `json:"step_views"`
}

type shardSet struct {
	Group    string  `json:"group"`
	JobIDs   []int64 `json:"job_ids"`
	MeanS    float64 `json:"mean_s"`
	MaxS     float64 `json:"max_s"`
	Ratio    float64 `json:"ratio"`
	IdealS   float64 `json:"ideal_s"`
	Balanced bool    `json:"balanced"`
}

type savings struct {
	Seconds *float64 `json:"seconds"`
}

type finding struct {
	ID          string  `json:"id"`
	Detector    string  `json:"detector"`
	Target      string  `json:"target"`
	JobID       int64   `json:"job_id"`
	Step        int     `json:"step"`
	Title       string  `json:"title"`
	Severity    string  `json:"severity"`
	Provisional bool    `json:"provisional"`
	Source      string  `json:"source"`
	Savings     savings `json:"savings"`
}

type analysis struct {
	Findings []finding `json:"findings"`
}

type viewDoc struct {
	Run struct {
		Status     string `json:"status"`
		Conclusion string `json:"conclusion"`
	} `json:"run"`
	Jobs      []jobView  `json:"jobs"`
	Shards    []shardSet `json:"shards"`
	Analysis  analysis   `json:"analysis"`
	ETAS      float64    `json:"eta_s"`
	HasSample bool       `json:"has_samples"`
}

type failure struct {
	ID       string   `json:"id"`
	JobID    int64    `json:"job_id"`
	JobIDs   []int64  `json:"job_ids"`
	Kind     string   `json:"kind"`
	Tool     string   `json:"tool"`
	Title    string   `json:"title"`
	Test     string   `json:"test"`
	File     string   `json:"file"`
	Message  string   `json:"message"`
	Flaky    bool     `json:"flaky"`
	Upstream []string `json:"upstream"`
}

type deliveryIssue struct {
	Kind     string `json:"kind"`
	Inferred bool   `json:"inferred"`
}

type diagnosis struct {
	Failures []failure       `json:"failures"`
	Delivery []deliveryIssue `json:"delivery"`
}

type graphNode struct {
	ID    string `json:"id"`
	Lane  string `json:"lane"`
	Label string `json:"label"`
}

type graphEdge struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type graphDoc struct {
	Nodes []graphNode `json:"nodes"`
	Edges []graphEdge `json:"edges"`
	Lanes []struct {
		ID string `json:"id"`
	} `json:"lanes"`
}

type runSummary struct {
	ID          int64  `json:"id"`
	Attempt     int    `json:"attempt"`
	Workflow    string `json:"workflow"`
	Status      string `json:"status"`
	Conclusion  string `json:"conclusion"`
	JobsTotal   int    `json:"jobs_total"`
	Findings    int    `json:"findings"`
	TopSeverity string `json:"top_severity"`
}

type trendPoint struct {
	RunID int64              `json:"run_id"`
	Steps map[string]float64 `json:"steps"`
}

type rollup struct {
	Total   int    `json:"total"`
	Success int    `json:"success"`
	Failure int    `json:"failure"`
	State   string `json:"state"`
}

type prSummary struct {
	Number int    `json:"number"`
	Checks rollup `json:"checks"`
}

type prCheck struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
}

type prDetail struct {
	PR     prSummary `json:"pr"`
	Checks []prCheck `json:"checks"`
}

type repoCard struct {
	Repo    string      `json:"repo"`
	Health  string      `json:"health"`
	LastRun *runSummary `json:"last_run"`
}

type overviewDoc struct {
	Repos   []repoCard `json:"repos"`
	Summary struct {
		QueueP50S float64 `json:"queue_p50_s"`
	} `json:"summary"`
}

type overhead struct {
	CPUS    float64 `json:"cpu_s"`
	RSSPeak uint64  `json:"rss_peak"`
}

type topProc struct {
	Name string `json:"name"`
}

type sample struct {
	Seq      int64     `json:"seq"`
	MemTotal uint64    `json:"mem_total"`
	DiskFree uint64    `json:"disk_free"`
	Top      []topProc `json:"top"`
	Overhead *overhead `json:"overhead"`
}

type sinkView struct {
	ID      string   `json:"id"`
	Kind    string   `json:"kind"`
	Target  string   `json:"target"`
	On      []string `json:"on"`
	Enabled bool     `json:"enabled"`
}

type configDoc struct {
	Mode     string          `json:"mode"`
	Features map[string]bool `json:"features"`
	Sinks    []sinkView      `json:"sinks"`
}
