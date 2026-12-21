package flaky

type artifactKey struct {
	run  int64
	name string
	id   int64
}

type sides struct{ failed, passed bool }

// Tally collects the results of one test on one commit and tells whether separate executions of it disagree.
// Two artifacts of one run with different names are two shards or machines, so they are never compared with each other.
type Tally struct {
	runs      map[int64]sides
	artifacts map[artifactKey]bool
}

// Add records one result with the run and the artifact it came from; an unknown artifact has an empty name.
func (t *Tally) Add(run int64, artifact string, artifactID int64, failed bool) {
	if t.runs == nil {
		t.runs, t.artifacts = map[int64]sides{}, map[artifactKey]bool{}
	}
	r := t.runs[run]
	r.failed, r.passed = r.failed || failed, r.passed || !failed
	t.runs[run] = r
	if artifact != "" {
		k := artifactKey{run, artifact, artifactID}
		t.artifacts[k] = t.artifacts[k] || failed
	}
}

// Mixed reports whether one run failed and another passed, or an artifact uploaded again by a rerun changed the result.
func (t *Tally) Mixed() bool {
	if t == nil {
		return false
	}
	var all sides
	for _, r := range t.runs {
		if r.failed {
			all.failed = true
		} else {
			all.passed = true
		}
	}
	if all.failed && all.passed {
		return true
	}
	again := map[artifactKey]sides{}
	for k, failed := range t.artifacts {
		k.id = 0
		s := again[k]
		s.failed, s.passed = s.failed || failed, s.passed || !failed
		again[k] = s
		if s.failed && s.passed {
			return true
		}
	}
	return false
}
