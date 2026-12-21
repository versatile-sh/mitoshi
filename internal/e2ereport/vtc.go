package e2ereport

import (
	"encoding/json"
	"io"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const vtcResultsVersion = 1

var vtcHead = regexp.MustCompile(`^\s*\{\s*"schema"\s*:\s*\d+\s*,\s*"runner"\s*:\s*"`)

type vtcFile struct {
	Schema  int    `json:"schema"`
	Runner  string `json:"runner"`
	Version string `json:"runner_version"`
	Browser struct {
		Name string `json:"name"`
	} `json:"browser"`
	Shard    *int              `json:"shard"`
	Of       *int              `json:"of"`
	Problems []json.RawMessage `json:"problems"`
	Specs    []struct {
		Path        string `json:"path"`
		Start       string `json:"started_at"`
		End         string `json:"ended_at"`
		Error       string `json:"error"`
		Video       string `json:"video"`
		Screenshots []struct {
			Path string `json:"path"`
		} `json:"screenshots"`
		Tests []struct {
			Name     string   `json:"name"`
			Title    []string `json:"title"`
			Result   string   `json:"result"`
			State    string   `json:"state"`
			MS       *float64 `json:"ms"`
			Attempts []string `json:"attempts"`
			Message  string   `json:"message"`
		} `json:"tests"`
	} `json:"specs"`
}

var vtcStates = map[string]string{"pass": "passed", "fail": "failed", "skip": "pending"}

// DecodeVTC reads the vtc.spec.results document of one Cypress shard, which lies in the folder dir of its artifact.
// Its media paths are relative to that folder and its shards count from zero.
func DecodeVTC(r io.Reader, dir string) (*Report, error) {
	var in vtcFile
	if err := json.NewDecoder(elide(r, false)).Decode(&in); err != nil {
		return nil, err
	}
	if in.Runner != model.E2ECypress {
		return nil, ErrNotAReport
	}
	out := &Report{
		Framework: model.E2ECypress, Source: model.E2ESourceCypress, Version: line(in.Version), GlobalErrors: len(in.Problems),
		Unavailable: []string{
			model.E2ELacksAttemptErrors, model.E2ELacksAttemptDurations, model.E2ELacksSteps, model.E2ELacksStepTimes,
			model.E2ELacksWorkers, model.E2ELacksRunStatus,
		},
	}
	if in.Schema != vtcResultsVersion {
		out.note(model.SkipUnknownVersion, 1)
		return out, nil
	}
	if in.Shard != nil && in.Of != nil && *in.Shard >= 0 && *in.Shard < *in.Of {
		out.setShard(&pwShard{Current: *in.Shard + 1, Total: *in.Of})
	}
	if out.Shard == 0 {
		out.Unavailable = append(out.Unavailable, model.E2ELacksShards)
	}
	project := line(in.Browser.Name)
	if project != "" {
		out.Browsers = map[string]string{project: project}
	}
	seen := map[string]bool{}
	for _, s := range in.Specs {
		spec := slashed(s.Path)
		if spec == "" {
			out.note(model.SkipFailed, 1)
			continue
		}
		f := cypressFile{Start: s.Start, End: s.End, Error: s.Error, Video: inFolder(dir, s.Video)}
		for _, shot := range s.Screenshots {
			shot.Path = inFolder(dir, shot.Path)
			f.Screenshots = append(f.Screenshots, shot)
		}
		for _, t := range s.Tests {
			c := cypressTest{Title: t.Title, State: t.State, Duration: t.MS, Error: t.Message}
			if len(c.Title) == 0 {
				c.Title = []string{t.Name}
			}
			if c.State == "" {
				c.State = vtcStates[t.Result]
			}
			for _, a := range t.Attempts {
				c.Attempts = append(c.Attempts, struct {
					State string `json:"state"`
				}{a})
			}
			f.Tests = append(f.Tests, c)
		}
		out.cypressSpec(f, spec, project, seen)
	}
	out.span(len(in.Specs))
	return out, nil
}

// span sets the time of the report from its first spec to its last one, only when every spec tells its own.
func (r *Report) span(specs int) {
	if specs == 0 || len(r.SpecTimes) != specs {
		return
	}
	var from, to time.Time
	for _, t := range r.SpecTimes {
		end := t.StartedAt.Add(time.Duration(t.DurationMS) * time.Millisecond)
		if from.IsZero() || t.StartedAt.Before(from) {
			from = *t.StartedAt
		}
		to = slices.MaxFunc([]time.Time{to, end}, time.Time.Compare)
	}
	r.StartedAt, r.DurationMS = &from, ptr(to.Sub(from).Milliseconds())
}

func inFolder(dir, p string) string {
	p = strings.ReplaceAll(p, `\`, "/")
	if p == "" || dir == "" || path.IsAbs(p) {
		return p
	}
	return path.Join(dir, p)
}
