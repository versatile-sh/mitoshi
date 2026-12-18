package main

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

func (s *suite) runQuery(id int64, attempt int) url.Values {
	return url.Values{
		"repo":    {s.cfg.repo},
		"id":      {strconv.FormatInt(id, 10)},
		"attempt": {strconv.Itoa(attempt)},
	}
}

func (s *suite) fetchView(ctx context.Context, id int64, attempt int) (*viewDoc, error) {
	var v viewDoc
	if err := s.t.getJSON(ctx, "/api/run", s.runQuery(id, attempt), &v); err != nil {
		return nil, err
	}
	return &v, nil
}

func (s *suite) view(ctx context.Context, id int64, attempt int) (*viewDoc, error) {
	key := fmt.Sprintf("%d/%d", id, attempt)
	if v, ok := s.views[key]; ok {
		return v, nil
	}
	v, err := s.fetchView(ctx, id, attempt)
	if err != nil {
		return nil, err
	}
	s.views[key] = v
	return v, nil
}

func (s *suite) diag(ctx context.Context, id int64, attempt int) (*diagnosis, error) {
	key := fmt.Sprintf("%d/%d", id, attempt)
	if d, ok := s.diags[key]; ok {
		return d, nil
	}
	var d diagnosis
	if err := s.t.getJSON(ctx, "/api/run/diagnosis", s.runQuery(id, attempt), &d); err != nil {
		return nil, err
	}
	s.diags[key] = &d
	return &d, nil
}

func (s *suite) mainView(ctx context.Context) (*viewDoc, error) {
	return s.view(ctx, s.cfg.run, s.cfg.attempt)
}

func (v *viewDoc) job(name string) *jobView {
	for i := range v.Jobs {
		if v.Jobs[i].Name == name {
			return &v.Jobs[i]
		}
	}
	return nil
}

func (j *jobView) step(name string) *stepView {
	for i := range j.StepViews {
		if j.StepViews[i].Name == name {
			return &j.StepViews[i]
		}
	}
	return nil
}

func (v *viewDoc) step(job, step string) (*jobView, *stepView, error) {
	j := v.job(job)
	if j == nil {
		return nil, nil, fmt.Errorf("job %q not in the run", job)
	}
	st := j.step(step)
	if st == nil {
		return j, nil, fmt.Errorf("step %q not in job %q", step, job)
	}
	return j, st, nil
}

func (v *viewDoc) byDetector(id string) []finding {
	var out []finding
	for _, f := range v.Analysis.Findings {
		if f.Detector == id {
			out = append(out, f)
		}
	}
	return out
}

func (f failure) onJob(id int64) bool {
	if f.JobID == id {
		return true
	}
	for _, j := range f.JobIDs {
		if j == id {
			return true
		}
	}
	return false
}

func (f failure) text() string {
	return strings.ToLower(f.Title + " " + f.Message + " " + f.Test + " " + f.File)
}
