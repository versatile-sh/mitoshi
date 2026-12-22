package model

// Why nobody can say what another number of machines would change for a run; E2EMachines.Reason holds one of them.
const (
	E2EMachinesNoTimes  = "no_times"
	E2EMachinesPartial  = "partial"
	E2EMachinesRerun    = "rerun"
	E2EMachinesUnclear  = "unclear"
	E2EMachinesNoJobs   = "no_jobs"
	E2EMachinesOffTruth = "off_truth"
)

// E2EMachines says what another number of machines would change for one tool of a run; Forecast is nil when that cannot be told, and Reason says why.
type E2EMachines struct {
	Framework string              `json:"framework"`
	Reason    string              `json:"reason,omitempty"`
	Forecast  *E2EMachineForecast `json:"forecast"`
}

// E2EMachineForecast holds what the run took on Machines machines, start-up included, and each Choice with the files divided by their times.
// Idle of them had nothing to run. OverheadMS is the mean time of the others outside their tests; ModelMS is the same arithmetic for the run as it was.
type E2EMachineForecast struct {
	Machines   int                `json:"machines"`
	Idle       int                `json:"idle,omitempty"`
	Workers    int                `json:"workers"`
	Others     int                `json:"others,omitempty"`
	DurationMS int64              `json:"duration_ms"`
	MachineMS  int64              `json:"machine_ms"`
	OverheadMS int64              `json:"overhead_ms"`
	ModelMS    int64              `json:"model_ms"`
	Best       int                `json:"best"`
	Limit      *E2EMachineLimit   `json:"limit"`
	Choices    []E2EMachineChoice `json:"choices"`
}

// E2EMachineChoice is one number of machines with the duration of the run and the time of all its machines together.
type E2EMachineChoice struct {
	Machines   int   `json:"machines"`
	DurationMS int64 `json:"duration_ms"`
	MachineMS  int64 `json:"machine_ms"`
}

// E2EMachineLimit is what alone keeps the run from being shorter on Machines machines or more: Job, which runs beside them and ends DurationMS
// after the start, or a file that takes DurationMS; Title is set when only part of the file cannot be divided, and names its first test.
type E2EMachineLimit struct {
	Machines   int    `json:"machines"`
	DurationMS int64  `json:"duration_ms"`
	Job        string `json:"job,omitempty"`
	Spec       string `json:"spec,omitempty"`
	Project    string `json:"project,omitempty"`
	Title      string `json:"title,omitempty"`
	Tests      int    `json:"tests,omitempty"`
}
