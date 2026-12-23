package main

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type recording struct {
	samples  map[int64][]model.Sample
	notes    map[int64][]model.Annotation
	profiles map[int64]map[int]*model.StepProfile
}

func (s *simRun) record(dir string, v model.RunView) error {
	rec := &recording{samples: map[int64][]model.Sample{}, notes: map[int64][]model.Annotation{}, profiles: map[int64]map[int]*model.StepProfile{}}
	s.run, s.logs, s.recording = v.Run, map[int64]string{}, rec
	s.run.Jobs = make([]model.Job, len(v.Jobs))
	for i, j := range v.Jobs {
		s.run.Jobs[i] = j.Job
		name := strconv.FormatInt(j.ID, 10)
		if slices.Contains(toldLogs, j.ID) {
			text, err := os.ReadFile(filepath.Join(dir, "logs", name+".txt"))
			if err != nil {
				return err
			}
			s.logs[j.ID] = string(text)
		} else {
			s.logs[j.ID] = logOf(v.Run.Repo, v.Run, j.Job, &causeSpec{})
		}
		var samples []model.Sample
		if err := readJSON(filepath.Join(dir, "samples", name+".json"), &samples); err != nil {
			return err
		}
		rec.samples[j.ID], rec.profiles[j.ID] = samples, map[int]*model.StepProfile{}
		for _, step := range j.StepViews {
			rec.profiles[j.ID][step.Number] = step.Profile
		}
	}
	var said model.RunAnnotations
	if err := readJSON(filepath.Join(dir, "run", "annotations.json"), &said); err != nil {
		return err
	}
	for _, j := range said.Jobs {
		for i := range j.Annotations {
			j.Annotations[i].URL = ""
		}
		rec.notes[j.JobID] = j.Annotations
	}
	return nil
}

func (rec *recording) keepRicherProfiles(v *model.RunView) {
	if rec == nil {
		return
	}
	for i := range v.Jobs {
		steps := v.Jobs[i].StepViews
		for k := range steps {
			if recorded := rec.profiles[v.Jobs[i].ID][steps[k].Number]; richer(recorded, steps[k].Profile) {
				steps[k].Profile = recorded
			}
		}
	}
}

func richer(recorded, computed *model.StepProfile) bool {
	if recorded == nil || computed == nil {
		return recorded != nil
	}
	return len(recorded.Tasks) > len(computed.Tasks) || len(recorded.Procs) > len(computed.Procs)
}

func (g *writer) recorded(s *simRun) {
	ask := asking(s.run)
	var told, now model.Diagnosis
	g.fail(readJSON(filepath.Join(g.dir, "diagnosis.json"), &told))
	g.read(g.get("run/diagnosis", ask...), &now)
	for _, d := range told.Delivery {
		if d.Kind == model.DeliveryWebhookFailed {
			now.Delivery = append(now.Delivery, d)
		}
	}
	g.value("diagnosis.json", now)
	g.json("run.json", g.get("run", ask...))
	g.json("graph.json", g.get("run/graph", ask...))
	for _, j := range s.run.Jobs {
		if text := s.logs[j.ID]; text != "" && !slices.Contains(toldLogs, j.ID) {
			g.put("logs/"+strconv.FormatInt(j.ID, 10)+".txt", []byte(text))
		}
	}
	for _, part := range []string{"attempts", "annotations", "workflow"} {
		g.json("run/"+part+".json", g.get("run/"+part, ask...))
	}
	caches := &writer{handler: handlerOf(g.w, toldCaches{g.w}, nil)}
	g.json("run/cache.json", caches.get("run/cache", ask...))
	g.fail(caches.err)
}

func (g *writer) fail(err error) {
	if g.err == nil {
		g.err = err
	}
}
