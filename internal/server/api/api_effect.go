package api

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

const (
	effectRuns     = 30
	effectOlder    = 60
	effectJobs     = 20_000
	effectExamples = 5
	effectAtOnce   = 2
	effectPatience = 5 * time.Second
	effectBody     = 16 << 10
)

type effectRunsView struct {
	Runs    []model.RunSummary `json:"runs"`
	Pending int                `json:"pending"`
	Failed  int                `json:"failed"`
	Cut     bool               `json:"cut,omitempty"`
}

type effectView struct {
	effectRunsView
	Detectors map[string][]*int `json:"detectors"`
}

type effectExample struct {
	Run      int    `json:"run"`
	JobID    int64  `json:"job_id,omitempty"`
	Job      string `json:"job,omitempty"`
	Step     string `json:"step,omitempty"`
	Title    string `json:"title"`
	Severity string `json:"severity"`
}

type draftEffect struct {
	effectRunsView
	Now      []*int          `json:"now,omitempty"`
	Draft    []*int          `json:"draft"`
	Examples []effectExample `json:"examples"`
}

type alertDraft struct {
	Detector   string              `json:"detector"`
	Thresholds map[string]*float64 `json:"thresholds"`
	Rule       *detect.RuleSpec    `json:"rule"`
}

type judgement struct {
	detector model.Detector
	config   model.Config
}

type lastRuns struct {
	effectRunsView
	runs  []model.Run
	older []model.Run
	said  []*model.Analysis
}

func (s *Handlers) heldView(ref scanRef) (model.RunView, bool) {
	h, ok := s.deps.Hub.(interface {
		Held(repo string, id int64, attempt int) (model.RunView, bool)
	})
	if !ok {
		return model.RunView{}, false
	}
	return h.Held(ref.repo, ref.rs.ID, ref.rs.Attempt)
}

func newestFirst(a, b scanRef) int {
	return cmp.Or(b.rs.CreatedAt.Compare(a.rs.CreatedAt), cmp.Compare(b.rs.ID, a.rs.ID))
}

func lineOf(rs model.RunSummary) string { return rs.Repo + "\x00" + rs.Workflow + "\x00" + rs.Branch }

func (s *Handlers) lastRunsOf(ctx context.Context, repos []string) lastRuns {
	var refs []scanRef
	for _, repo := range repos {
		n := 0
		for _, rs := range s.deps.Hub.Runs(repo) {
			if rs.Status != model.StatusCompleted || rs.Conclusion == model.ConclusionSkipped {
				continue
			}
			refs = append(refs, scanRef{repo: repo, rs: rs})
			if n++; n == effectRuns {
				break
			}
		}
	}
	slices.SortStableFunc(refs, newestFirst)
	refs = refs[:min(len(refs), effectRuns)]
	out := lastRuns{effectRunsView: effectRunsView{Runs: []model.RunSummary{}}}
	var views []model.RunView
	views, out.Failed, out.Pending = s.loader.gather(ctx, refs, s.lightWait)
	read := map[model.RunRef]model.Run{}
	for _, v := range views {
		read[v.Run.RunRef] = v.Run
	}
	jobs, lines, taken := 0, map[string]bool{}, map[model.RunRef]bool{}
	for _, ref := range refs {
		run, ok := read[ref.rs.RunRef]
		if !ok {
			continue
		}
		if jobs += len(run.Jobs); jobs > effectJobs {
			out.Cut = true
			break
		}
		var said *model.Analysis
		if v, ok := s.heldView(ref); ok && !v.Analysis.Unread() {
			said = &v.Analysis
		}
		out.Runs, out.runs, out.said = append(out.Runs, ref.rs), append(out.runs, run), append(out.said, said)
		lines[lineOf(ref.rs)], taken[run.RunRef] = true, true
	}
	out.older = s.olderRuns(ctx, repos, lines, taken, effectJobs-min(jobs, effectJobs))
	return out
}

func (s *Handlers) olderRuns(ctx context.Context, repos []string, lines map[string]bool, taken map[model.RunRef]bool, jobs int) []model.Run {
	var refs []scanRef
	for _, repo := range repos {
		n := 0
		for _, rs := range s.deps.Hub.Runs(repo) {
			if rs.Conclusion != model.ConclusionSuccess || taken[rs.RunRef] || !lines[lineOf(rs)] {
				continue
			}
			refs = append(refs, scanRef{repo: repo, rs: rs})
			if n++; n == effectOlder {
				break
			}
		}
	}
	slices.SortStableFunc(refs, newestFirst)
	var out []model.Run
	for _, ref := range refs[:min(len(refs), effectOlder)] {
		if ctx.Err() != nil {
			break
		}
		v, ok := s.heldView(ref)
		if !ok {
			continue
		}
		if jobs -= len(v.Run.Jobs); jobs < 0 {
			break
		}
		out = append(out, v.Run)
	}
	return out
}

func (l *lastRuns) input(i int, cfg model.Config, now time.Time) model.Input {
	in := model.Input{Run: l.runs[i], Now: now, Config: cfg}
	for _, of := range [][]model.Run{l.runs[i+1:], l.older} {
		for _, r := range of {
			if len(in.History) >= cfg.HistoryRuns {
				return in
			}
			if r.Repo == in.Run.Repo && r.WorkflowPath == in.Run.WorkflowPath && r.Branch == in.Run.Branch && r.Conclusion == model.ConclusionSuccess && r.CreatedAt.Before(in.Run.CreatedAt) {
				in.History = append(in.History, r)
			}
		}
	}
	return in
}

func saidBy(a *model.Analysis, id string) *int {
	if slices.ContainsFunc(a.Coverage.Skipped, func(sk model.Skipped) bool { return sk.ID == id }) {
		return nil
	}
	n := 0
	for _, f := range a.Findings {
		if f.Detector == id && detect.Flags(f) {
			n++
		}
	}
	return &n
}

func judged(in model.Input, d model.Detector) (*int, []model.Finding) {
	fs, ok := detect.Judge(in, d)
	if !ok {
		return nil, nil
	}
	n := len(fs)
	return &n, fs
}

func (s *Handlers) effectTurn(ctx context.Context) (func(), bool) {
	select {
	case s.effects <- struct{}{}:
		return func() { <-s.effects }, true
	case <-ctx.Done():
		return nil, false
	}
}

func judges(ac *config.Config, added map[string]detect.RuleSpec) ([]model.Detector, error) {
	spec := detect.BuildSpec{Thresholds: ac.Thresholds}
	for _, r := range ac.Rules {
		d, err := detect.CompileRule(r)
		if err != nil {
			return nil, err
		}
		spec.Extra = append(spec.Extra, d)
	}
	for _, id := range slices.Sorted(maps.Keys(added)) {
		d, err := detect.CompileRule(added[id])
		if err != nil {
			return nil, err
		}
		spec.Extra = append(spec.Extra, detect.Named(id, d))
	}
	return detect.Build(spec)
}

// AlertEffect serves what each detector says about the last runs that the caller may read: how many findings per run, null where it could not judge.
// A run that was analysed answers with its analysis, another one is judged again from its jobs; a program is never started for this.
func (s *Handlers) AlertEffect(w http.ResponseWriter, r *http.Request) {
	if !s.requireLinked(w, r) {
		return
	}
	org, ok := orgParam(w, r)
	if !ok {
		return
	}
	repos, ok := s.readableRepos(w, r, org, rbac.ActionReadRuns, rbac.ActionReadAnalysis)
	if !ok {
		return
	}
	ac := s.actions()
	if ac == nil {
		ac = config.Default()
	}
	rules, programs := map[string]detect.RuleSpec{}, []string{}
	for _, e := range ac.Detectors {
		programs = append(programs, e.ID)
	}
	for _, d := range s.extensions().Detectors {
		if d.Rule != nil {
			rules[d.ID] = *d.Rule
		} else {
			programs = append(programs, d.ID)
		}
	}
	ds, err := judges(ac, rules)
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "the rules cannot be read")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), effectPatience)
	defer cancel()
	done, ok := s.effectTurn(ctx)
	if !ok {
		httpx.WriteProblem(w, r, http.StatusServiceUnavailable, "the server is busy with other previews; try again in a moment")
		return
	}
	defer done()
	last := s.lastRunsOf(ctx, repos)
	out := effectView{Detectors: map[string][]*int{}}
	for _, d := range ds {
		out.Detectors[d.ID()] = make([]*int, len(last.runs))
	}
	for _, id := range programs {
		out.Detectors[id] = make([]*int, len(last.runs))
	}
	cfg, digest, now := ac.Apply(detect.DefaultConfig()), ac.AnalysisDigest(), s.now()
	cfg.PricePerMinute = ac.Prices()
	for i := range last.runs {
		said := last.said[i]
		if said != nil && said.Config != digest {
			said = nil
		}
		in := last.input(i, cfg, now)
		for _, d := range ds {
			switch id := d.ID(); {
			case said != nil && !slices.Contains(ac.Disable, id):
				out.Detectors[id][i] = saidBy(said, id)
			case ctx.Err() != nil:
				last.Cut = true
			case detect.Repeats(d):
				out.Detectors[id][i], _ = judged(in, d)
			}
		}
		for _, id := range programs {
			if said != nil && !slices.Contains(ac.Disable, id) {
				out.Detectors[id][i] = saidBy(said, id)
			}
		}
	}
	out.effectRunsView = last.effectRunsView
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, out)
}

func draftOf(ac *config.Config, body alertDraft) (now *judgement, draft judgement, wrong []httpx.FieldError) {
	bad := func(field, msg string) (*judgement, judgement, []httpx.FieldError) {
		return nil, judgement{}, []httpx.FieldError{{Field: field, Message: msg}}
	}
	pick := func(of *config.Config) (*judgement, error) {
		ds, err := judges(of, nil)
		if err != nil {
			return nil, err
		}
		i := slices.IndexFunc(ds, func(d model.Detector) bool { return d.ID() == body.Detector })
		if i < 0 || !detect.Repeats(ds[i]) {
			return nil, nil
		}
		cfg := of.Apply(detect.DefaultConfig())
		cfg.PricePerMinute = of.Prices()
		return &judgement{ds[i], cfg}, nil
	}
	now, err := pick(ac)
	if err != nil {
		return bad("", "the rules cannot be read")
	}
	if body.Rule != nil {
		spec := *body.Rule
		spec.ID = cmp.Or(spec.ID, "DRAFT")
		spec.Title = cmp.Or(strings.TrimSpace(spec.Title), spec.ID)
		spec.Severity = cmp.Or(spec.Severity, model.SeverityMedium)
		d, err := detect.CompileRule(spec)
		if err != nil {
			field := "rule"
			var f *detect.FieldError
			if errors.As(err, &f) {
				field += "." + f.Field
			}
			return bad(field, err.Error())
		}
		cfg := ac.Apply(detect.DefaultConfig())
		return now, judgement{d, cfg}, nil
	}
	if now == nil {
		return bad("detector", "there is no detector with this id that can judge a stored run again")
	}
	next := *ac
	next.Thresholds = maps.Clone(ac.Thresholds)
	if next.Thresholds == nil {
		next.Thresholds = map[string]map[string]float64{}
	}
	set := maps.Clone(next.Thresholds[body.Detector])
	if set == nil {
		set = map[string]float64{}
	}
	for _, key := range slices.Sorted(maps.Keys(body.Thresholds)) {
		v := body.Thresholds[key]
		if v == nil {
			delete(set, key)
			continue
		}
		if err := detect.CheckThreshold(body.Detector, key, *v); err != nil {
			wrong = append(wrong, httpx.FieldError{Field: "thresholds." + key, Message: err.Error()})
			continue
		}
		set[key] = *v
	}
	if len(wrong) > 0 {
		return nil, judgement{}, wrong
	}
	next.Thresholds[body.Detector] = set
	then, err := pick(&next)
	if err != nil || then == nil {
		return bad("thresholds", "these numbers cannot be used")
	}
	return now, *then, nil
}

// TryAlert serves what a rule or the thresholds of a detector would say about the last runs beside what is in force says, before anything is saved.
func (s *Handlers) TryAlert(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.G.SettingsActor(w, r)
	if !ok || !s.G.MutationAllowed(w, r) {
		return
	}
	if !s.tries.Allow(actor) {
		httpx.WriteProblem(w, r, http.StatusTooManyRequests, "that was a lot of previews; wait a moment")
		return
	}
	var body alertDraft
	if !httpx.DecodeJSON(w, r, effectBody, true, &body, "the body is not a valid draft") {
		return
	}
	org, ok := orgParam(w, r)
	if !ok {
		return
	}
	repos, ok := s.readableRepos(w, r, org, rbac.ActionReadRuns, rbac.ActionReadAnalysis)
	if !ok {
		return
	}
	ac := s.actions()
	if ac == nil {
		ac = config.Default()
	}
	before, draft, wrong := draftOf(ac, body)
	if len(wrong) > 0 {
		httpx.WriteValidation(w, r, "this draft is not valid", wrong)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), effectPatience)
	defer cancel()
	done, ok := s.effectTurn(ctx)
	if !ok {
		httpx.WriteProblem(w, r, http.StatusServiceUnavailable, "the server is busy with other previews; try again in a moment")
		return
	}
	defer done()
	last := s.lastRunsOf(ctx, repos)
	now := s.now()
	out := draftEffect{Draft: make([]*int, len(last.runs)), Examples: []effectExample{}}
	if before != nil {
		out.Now = make([]*int, len(last.runs))
	}
	needs := draft.detector.Needs()
	if before != nil {
		needs = append(slices.Clone(needs), before.detector.Needs()...)
	}
	for i := range last.runs {
		if ctx.Err() != nil {
			last.Cut = true
			break
		}
		in := last.input(i, draft.config, now)
		if said := last.said[i]; said != nil && slices.Contains(needs, "samples") && slices.Contains(said.Coverage.Sources, "samples") {
			in.Samples = s.loadSamples(ctx, in.Run)
		}
		var fs []model.Finding
		out.Draft[i], fs = judged(in, draft.detector)
		for _, f := range fs {
			if len(out.Examples) < effectExamples {
				out.Examples = append(out.Examples, effectExample{Run: i, JobID: f.JobID, Job: f.Untrusted["job"], Step: f.Untrusted["step"], Title: f.Title, Severity: f.Severity})
			}
		}
		if before != nil {
			samples := in.Samples
			in = last.input(i, before.config, now)
			in.Samples = samples
			out.Now[i], _ = judged(in, before.detector)
		}
	}
	out.effectRunsView = last.effectRunsView
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, out)
}
