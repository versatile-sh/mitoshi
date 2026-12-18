package local

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

type actLine struct {
	Job        string          `json:"job"`
	JobID      string          `json:"jobID"`
	JobResult  string          `json:"jobResult"`
	Step       string          `json:"step"`
	StepID     json.RawMessage `json:"stepID"`
	StepResult string          `json:"stepResult"`
	Stage      string          `json:"stage"`
	Time       string          `json:"time"`
}

type actStep struct {
	key    string
	name   string
	start  time.Time
	end    time.Time
	result string
}

type actJob struct {
	name   string
	start  time.Time
	end    time.Time
	result string
	steps  []*actStep
	index  map[string]*actStep
}

func stepKey(raw json.RawMessage, name string) string {
	var ids []string
	if json.Unmarshal(raw, &ids) == nil && len(ids) > 0 {
		return strings.Join(ids, "/")
	}
	var one string
	if json.Unmarshal(raw, &one) == nil && one != "" {
		return one
	}
	return name
}

func conclusionOf(result string) model.Conclusion {
	switch strings.ToLower(result) {
	case "success":
		return model.ConclusionSuccess
	case "failure":
		return model.ConclusionFailure
	case "skipped":
		return model.ConclusionSkipped
	case "cancelled":
		return model.ConclusionCancelled
	}
	return model.ConclusionNeutral
}

// ParseAct turns the lines of `act --json` into one local run of repo; lines that are not act job events are ignored.
func ParseAct(r io.Reader, repo string) (model.Run, error) {
	var order []string
	jobs := map[string]*actJob{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64<<10), 8<<20)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 || line[0] != '{' {
			continue
		}
		var l actLine
		if json.Unmarshal(line, &l) != nil {
			continue
		}
		key := firstNonEmpty(l.JobID, l.Job)
		t, err := time.Parse(time.RFC3339Nano, l.Time)
		if key == "" || err != nil {
			continue
		}
		j := jobs[key]
		if j == nil {
			j = &actJob{name: firstNonEmpty(l.Job, l.JobID), start: t, index: map[string]*actStep{}}
			jobs[key] = j
			order = append(order, key)
		}
		j.end = t
		if l.JobResult != "" {
			j.result = l.JobResult
		}
		if l.Step == "" && len(l.StepID) == 0 {
			continue
		}
		if l.Stage != "" && l.Stage != "Main" {
			continue
		}
		sk := stepKey(l.StepID, l.Step)
		s := j.index[sk]
		if s == nil {
			s = &actStep{key: sk, name: firstNonEmpty(l.Step, sk), start: t}
			j.index[sk] = s
			j.steps = append(j.steps, s)
		}
		if s.result == "" {
			s.end = t
			s.result = l.StepResult
		}
	}
	if err := sc.Err(); err != nil {
		return model.Run{}, err
	}
	if len(order) == 0 {
		return model.Run{}, errors.New("no act job events found; run act with --json")
	}
	return buildActRun(repo, order, jobs), nil
}

func buildActRun(repo string, order []string, jobs map[string]*actJob) model.Run {
	var first, last time.Time
	run := model.Run{
		RunRef:   model.RunRef{Provider: Provider, Repo: repo, Attempt: 1},
		Workflow: "act", Event: "act", Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess,
	}
	for i, key := range order {
		j := jobs[key]
		if first.IsZero() || j.start.Before(first) {
			first = j.start
		}
		if j.end.After(last) {
			last = j.end
		}
		out := model.Job{
			ID: int64(i + 1), Name: j.name, Status: model.StatusCompleted, Labels: []string{Provider, "act"},
			CreatedAt: j.start, StartedAt: ptr(j.start), CompletedAt: ptr(j.end), Conclusion: model.ConclusionSuccess,
		}
		for n, s := range j.steps {
			c := conclusionOf(s.result)
			if s.result == "" {
				c = model.ConclusionNeutral
			}
			out.Steps = append(out.Steps, model.Step{
				Number: n + 1, Name: s.name, Status: model.StatusCompleted, Conclusion: c,
				StartedAt: ptr(s.start), CompletedAt: ptr(s.end),
			})
			if c == model.ConclusionFailure {
				out.Conclusion = model.ConclusionFailure
			}
		}
		if j.result != "" {
			out.Conclusion = conclusionOf(j.result)
		}
		if out.Conclusion == model.ConclusionFailure {
			run.Conclusion = model.ConclusionFailure
		}
		run.Jobs = append(run.Jobs, out)
	}
	run.ID = first.UnixMilli()
	run.CreatedAt, run.StartedAt, run.CompletedAt = first, ptr(first), ptr(last)
	run.UpdatedAt, run.ObservedAt = last, last
	return run
}

func ptr(t time.Time) *time.Time { return &t }
