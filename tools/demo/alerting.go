package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/engine"
	"github.com/versatile-sh/mitoshi/internal/extension"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/notify"
	"github.com/versatile-sh/mitoshi/internal/server"
)

const triedRule = `{"detector":"PAR001","thresholds":{"ratio":1.25}}`

var serverStart = time.Date(2026, 12, 18, 14, 41, 0, 0, time.UTC)

type inForce struct {
	Detectors []struct {
		ID         string `json:"id"`
		Enabled    bool   `json:"enabled"`
		Thresholds []struct {
			Key    string  `json:"key"`
			Value  float64 `json:"value"`
			Custom bool    `json:"custom"`
		} `json:"thresholds"`
	} `json:"detectors"`
	Rules []struct {
		ID        string          `json:"id"`
		Extension string          `json:"extension"`
		Rule      detect.RuleSpec `json:"rule"`
	} `json:"rules"`
	External []struct {
		ID        string `json:"id"`
		Program   string `json:"program"`
		Extension string `json:"extension"`
	} `json:"external"`
	Sinks []struct {
		ID        string   `json:"id"`
		Kind      string   `json:"kind"`
		On        []string `json:"on"`
		Extension string   `json:"extension"`
	} `json:"sinks"`
}

func (f inForce) rules() (*config.Config, *extension.Set) {
	c, set := config.Default(), &extension.Set{}
	c.Thresholds = map[string]map[string]float64{}
	for _, d := range f.Detectors {
		if !d.Enabled {
			c.Disable = append(c.Disable, d.ID)
		}
		for _, t := range d.Thresholds {
			if !t.Custom {
				continue
			}
			if c.Thresholds[d.ID] == nil {
				c.Thresholds[d.ID] = map[string]float64{}
			}
			c.Thresholds[d.ID][t.Key] = t.Value
		}
	}
	for _, r := range f.Rules {
		if r.Extension == "" {
			c.Rules = append(c.Rules, r.Rule)
			continue
		}
		set.Detectors = append(set.Detectors, extension.Detector{Extension: r.Extension, ID: r.ID, Rule: &r.Rule})
	}
	for _, e := range f.External {
		if e.Extension == "" {
			c.Detectors = append(c.Detectors, config.External{ID: e.ID, Exec: e.Program})
			continue
		}
		set.Detectors = append(set.Detectors, extension.Detector{Extension: e.Extension, ID: e.ID, Program: e.Program})
	}
	return c, set
}

type judgedBy struct {
	*world
	engine *engine.Engine
	mu     sync.Mutex
	views  map[int64]model.RunView
}

func (w *world) under(c *config.Config, set *extension.Set) (*judgedBy, error) {
	spec := detect.BuildSpec{Disable: c.Disable, Thresholds: c.Thresholds}
	for _, r := range c.Rules {
		d, err := detect.CompileRule(r)
		if err != nil {
			return nil, err
		}
		spec.Extra = append(spec.Extra, d)
	}
	for _, e := range set.Detectors {
		if e.Rule == nil {
			continue
		}
		d, err := detect.CompileRule(*e.Rule)
		if err != nil {
			return nil, err
		}
		spec.Extra = append(spec.Extra, detect.Named(e.ID, d))
	}
	ds, err := detect.Build(spec)
	if err != nil {
		return nil, err
	}
	e := engine.New(w, w)
	e.Now, e.DefaultBranch = w.engine.Now, w.engine.DefaultBranch
	e.Reconfigure(ds, c.Apply(detect.DefaultConfig()))
	return &judgedBy{world: w, engine: e, views: map[int64]model.RunView{}}, nil
}

func (r *judgedBy) Held(repo string, id int64, attempt int) (model.RunView, bool) {
	v, ok := r.world.Held(repo, id, attempt)
	if !ok {
		return v, false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if kept, ok := r.views[id]; ok {
		return kept, true
	}
	v, err := r.engine.View(noHurry, v.Run)
	if err != nil {
		return v, false
	}
	r.views[id] = v
	return v, true
}

func (g *writer) alerting() {
	if g.err != nil {
		return
	}
	var f inForce
	if g.err = readJSON(filepath.Join(g.dir, "alerting.json"), &f); g.err != nil {
		return
	}
	c, set := f.rules()
	hub, err := g.w.under(c, set)
	if err != nil {
		g.err = err
		return
	}
	deps, opt := depsOf(g.w), optionsOf(g.w)
	deps.Hub, opt.Actions, opt.Extensions = hub, c, func() *extension.Set { return set }
	h := server.New(deps, opt).Handler()
	g.json("alerting/effect.json", g.effect(h, http.MethodGet, ""))
	g.json("alerting/draft.json", g.effect(h, http.MethodPost, triedRule))
	g.value("alerting/recent.json", map[string]any{"since": serverStart, "deliveries": g.w.messages(f)})
}

func (g *writer) effect(h http.Handler, method, body string) []byte {
	for n := range mostAsks {
		beforeAsk(n)
		rec := asked(h, method, "alerting/effect", body)
		if rec.Code != http.StatusOK {
			g.err = cmp.Or(g.err, fmt.Errorf("%s alerting/effect: HTTP %d %s", method, rec.Code, bytes.TrimSpace(rec.Body.Bytes())))
			return nil
		}
		var read struct {
			Pending int  `json:"pending"`
			Cut     bool `json:"cut"`
		}
		if json.Unmarshal(rec.Body.Bytes(), &read) == nil && read.Pending == 0 && !read.Cut {
			return rec.Body.Bytes()
		}
	}
	g.err = cmp.Or(g.err, fmt.Errorf("%s alerting/effect: never whole", method))
	return nil
}

func (w *world) messages(f inForce) []notify.Delivery {
	out := []notify.Delivery{}
	for _, r := range w.repos {
		for _, s := range r.runs {
			end := detect.RunEnd(s.run, now)
			if s.run.Status != model.StatusCompleted || end.Before(serverStart) {
				continue
			}
			for _, sink := range f.Sinks {
				event := w.eventFor(s, sink.On)
				if event == "" {
					continue
				}
				rng := rngOf("message", sink.ID, strconv.FormatInt(s.run.ID, 10))
				d := notify.Delivery{
					At: end.Add(time.Duration(2+rng.IntN(5)) * time.Second), Sink: sink.ID, Type: sink.Kind, Extension: sink.Extension, Event: event,
					Repo: s.run.Repo, RunID: s.run.ID, Attempt: s.run.Attempt, Workflow: s.run.Workflow, Outcome: notify.OutcomeSent, Status: http.StatusOK, Tries: 1, Millis: tookMillis(rng),
				}
				if sink.Kind == notify.TypeTeams {
					d.Outcome, d.Status, d.Tries, d.Error = notify.OutcomeFailed, http.StatusBadGateway, 4, "the endpoint answered 502"
				}
				out = append(out, d)
			}
		}
	}
	slices.SortStableFunc(out, func(a, b notify.Delivery) int { return b.At.Compare(a.At) })
	return out
}

func tookMillis(rng *rand.Rand) int64 { return int64(60 + rng.IntN(240)) }

func (w *world) eventFor(s *simRun, on []string) string {
	broken := s.cause != nil && s.cause.browser != nil
	for _, event := range on {
		name, level, _ := strings.Cut(event, ":")
		switch name {
		case notify.EventFailure:
			if s.run.Conclusion == model.ConclusionFailure {
				return name
			}
		case notify.EventBrokenTest:
			if broken {
				return name
			}
		case notify.EventRegression:
			if slices.ContainsFunc(w.views[s.run.ID].Analysis.Findings, func(f model.Finding) bool { return f.Detector == "REG001" }) {
				return name
			}
		case notify.EventFinding:
			if slices.ContainsFunc(w.views[s.run.ID].Analysis.Findings, func(f model.Finding) bool {
				return model.SeverityRank(f.Severity) >= model.SeverityRank(level)
			}) {
				return name
			}
		}
	}
	return ""
}
