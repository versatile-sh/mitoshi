package e2ereport

import (
	"encoding/json"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// CypressSchema names the per-spec file the documented after:spec snippet writes.
const CypressSchema = "mitoshi.cypress/1"

type cypressTest struct {
	Title    []string `json:"title"`
	State    string   `json:"state"`
	Duration *float64 `json:"duration_ms"`
	Error    string   `json:"error"`
	Attempts []struct {
		State string `json:"state"`
	} `json:"attempts"`
}

type cypressFile struct {
	Schema      string        `json:"schema"`
	Version     string        `json:"cypress"`
	Browser     string        `json:"browser"`
	Spec        string        `json:"spec"`
	Start       string        `json:"started_at"`
	End         string        `json:"ended_at"`
	Tests       []cypressTest `json:"tests"`
	Screenshots []struct {
		Path string `json:"path"`
	} `json:"screenshots"`
	Video string `json:"video"`
	Error string `json:"error"`
}

// DecodeCypress reads one per-spec Cypress result file.
func DecodeCypress(r io.Reader) (*Report, error) {
	var in cypressFile
	if err := json.NewDecoder(elide(r, false)).Decode(&in); err != nil {
		return nil, err
	}
	out := &Report{
		Framework: model.E2ECypress, Source: model.E2ESourceCypress, Version: line(in.Version),
		Unavailable: []string{
			model.E2ELacksAttemptErrors, model.E2ELacksAttemptDurations, model.E2ELacksSteps, model.E2ELacksStepTimes,
			model.E2ELacksWorkers, model.E2ELacksShards, model.E2ELacksRunStatus,
		},
	}
	if in.Schema != CypressSchema {
		if !strings.HasPrefix(in.Schema, "mitoshi.cypress/") {
			return nil, ErrNotAReport
		}
		out.note(model.SkipUnknownVersion, 1)
		return out, nil
	}
	spec, project := slashed(in.Spec), line(in.Browser)
	if spec == "" {
		return nil, ErrNotAReport
	}
	if project != "" {
		out.Browsers = map[string]string{project: project}
	}
	out.cypressSpec(in, spec, project, map[string]bool{})
	if t, ok := out.SpecTimes[SpecKey(project, spec)]; ok {
		out.StartedAt, out.DurationMS = t.StartedAt, ptr(t.DurationMS)
	} else {
		out.StartedAt = parseTime(in.Start)
	}
	return out, nil
}

// cypressSpec adds the tests, the times and the media of one spec; seen holds the ids of the tests the report already has.
func (r *Report) cypressSpec(in cypressFile, spec, project string, seen map[string]bool) {
	key, start := SpecKey(project, spec), parseTime(in.Start)
	if end := parseTime(in.End); end != nil && start != nil && !end.Before(*start) {
		if r.SpecTimes == nil {
			r.SpecTimes = map[string]SpecTime{}
		}
		r.SpecTimes[key] = SpecTime{StartedAt: start, DurationMS: end.Sub(*start).Milliseconds()}
	}
	if in.Error != "" {
		r.GlobalErrors++
	}
	shots := &shots{}
	for _, s := range in.Screenshots {
		shots.paths = append(shots.paths, strings.ReplaceAll(s.Path, `\`, "/"))
	}
	shots.taken = make([]bool, len(shots.paths))
	for _, t := range in.Tests {
		rec := cypressRecord(t, spec, project)
		shots.give(rec.Attempts, t.Title)
		r.seal(&rec)
		if t.Duration != nil {
			rec.Test.DurationMS = millis(*t.Duration)
		}
		switch {
		case seen[rec.Test.ID]:
			r.note(model.SkipDuplicateTest, 1)
		case len(r.Tests) >= maxTests:
			r.note(model.SkipTruncated, 1)
		default:
			seen[rec.Test.ID] = true
			r.Tests = append(r.Tests, rec)
		}
	}
	media := shots.rest()
	if in.Video != "" {
		media = append([]model.E2EMedia{newMedia("video", "video/mp4", in.Video, false)}, media...)
	}
	if len(media) > 0 {
		if r.SpecMedia == nil {
			r.SpecMedia = map[string][]model.E2EMedia{}
		}
		r.SpecMedia[key] = media
	}
}

func cypressRecord(t cypressTest, spec, project string) model.E2ETestRecord {
	rec := model.E2ETestRecord{Test: model.E2ETest{Spec: spec, Project: project, TitlePath: titlesOf(t.Title), Expected: model.E2EAttemptPassed}}
	states := make([]string, 0, len(t.Attempts))
	for _, a := range t.Attempts {
		states = append(states, a.State)
	}
	if len(states) == 0 {
		states = []string{t.State}
	}
	for i, s := range states {
		a := model.E2EAttempt{Retry: i, Status: attemptStatus(s)}
		if s == "pending" {
			a.Status = model.E2EAttemptSkipped
		}
		if i == len(states)-1 && t.Error != "" && a.Status == model.E2EAttemptFailed {
			a.Errors = []model.E2EError{newError(t.Error, "", "", "", 0)}
		}
		if len(states) == 1 && t.Duration != nil {
			a.DurationMS = ptr(millis(*t.Duration))
		}
		rec.Attempts = append(rec.Attempts, a)
	}
	switch t.State {
	case "pending":
		rec.Test.Outcome, rec.Test.Expected = model.E2ESkipped, model.E2EAttemptSkipped
	case "skipped":
		rec.Test.Outcome = model.E2ENotRun
	default:
		rec.Test.Outcome = outcomeOf(rec.Attempts, model.E2EAttemptPassed)
	}
	return rec
}

type shots struct {
	paths []string
	taken []bool
}

var (
	unsafeName    = regexp.MustCompile("[^\\pL\\pN]+")
	attemptSuffix = regexp.MustCompile(` \(attempt (\d{1,3})\)$`)
)

// give hands each screenshot named after the test to the attempt its suffix names; letters and digits alone are compared.
func (s *shots) give(attempts []model.E2EAttempt, title []string) {
	want := unsafeName.ReplaceAllString(strings.Join(title, ""), "")
	if want == "" {
		return
	}
	for i, p := range s.paths {
		if s.taken[i] {
			continue
		}
		base := p[strings.LastIndexByte(p, '/')+1:]
		stem, n := strings.TrimSuffix(base, ".png"), 1
		if m := attemptSuffix.FindStringSubmatch(stem); m != nil {
			n, _ = strconv.Atoi(m[1])
			stem = strings.TrimSuffix(stem, m[0])
		}
		stem = strings.TrimSuffix(stem, " (failed)")
		if unsafeName.ReplaceAllString(stem, "") != want || n < 1 || n > len(attempts) {
			continue
		}
		s.taken[i] = true
		attempts[n-1].Media = append(attempts[n-1].Media, newMedia(base, "", p, false))
	}
}

func (s *shots) rest() []model.E2EMedia {
	var out []model.E2EMedia
	for i, p := range s.paths {
		if !s.taken[i] && len(out) < maxMedia {
			out = append(out, newMedia("", "", p, false))
		}
	}
	return out
}
