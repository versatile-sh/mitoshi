// Package e2e reads, keeps and annotates the browser test results of runs, and serves their media from the artifacts on demand.
package e2e

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/e2ebase"
	"github.com/versatile-sh/mitoshi/internal/e2estats"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/sources"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

const (
	liveTTL     = 30 * time.Second
	settledTTL  = 10 * time.Minute
	retryWindow = 24 * time.Hour
	readTimeout = 5 * time.Minute
	readSlots   = 4
	workers     = 2
	backlog     = 256
	compareRuns = 50
	compareIDs  = 500
	openSuffix  = "#open"
)

// ErrReading means the reports of the run are still being read; the same request answers from the result a moment later.
var ErrReading = errors.New("e2e: the reports are still being read")

var errPanicked = errors.New("e2e: reading the reports failed")

// Config carries the collaborators of a Service; Store may lack a browser result store, and then nothing outlives the process. Readers is the digest of the test readers in force.
// Alerts hears of no run that ended before AlertsSince, which is set when the store forgets at a restart; PublicURL is where a message links to.
type Config struct {
	Source   model.Source
	Store    model.Store
	Branches *model.BranchBook
	Globs    func() []string
	Readers  func() string
	Media    func() bool
	MediaDir string
	Log      *slog.Logger
	Now      func() time.Time

	Alerts      Alerts
	AlertsSince time.Time
	PublicURL   string
}

// Service answers browser test questions from the store, reading the artifacts of a run once when it has nothing stored.
type Service struct {
	cfg     Config
	store   model.E2EStore
	recent  *recent
	asked   answers
	queue   chan model.Run
	slots   chan struct{}
	media   *mediaCache
	replays *replays
	then    []func(context.Context, model.Run)

	mu      sync.Mutex
	reading map[string]*reading
}

type reading struct {
	by    string
	again bool

	done chan struct{}
	rec  *model.E2ERecord
	err  error
	made trail.Made
}

// New builds a Service from cfg.
func New(cfg Config) *Service {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	st, _ := cfg.Store.(model.E2EStore)
	return &Service{
		cfg: cfg, store: st, recent: newRecent(cfg.Now), asked: newAnswers(cfg.Now), queue: make(chan model.Run, backlog), slots: make(chan struct{}, readSlots),
		media: newMediaCache(cfg.MediaDir), replays: newReplays(cfg.Log), reading: map[string]*reading{},
	}
}

// Stored reports whether results outlive the process and feed the history pages.
func (s *Service) Stored() bool { return s != nil && s.store != nil }

func (s *Service) source(repo string) model.E2ESource {
	d, ok := sources.DiagFor(s.cfg.Source, repo)
	if !ok {
		return nil
	}
	src, _ := d.(model.E2ESource)
	return src
}

func keyOf(ref model.RunRef) string {
	return strings.ToLower(ref.Repo) + "#" + strconv.FormatInt(ref.ID, 10) + "#" + strconv.Itoa(ref.Attempt)
}

func startOf(run model.Run) time.Time {
	if run.StartedAt != nil {
		return *run.StartedAt
	}
	return run.CreatedAt
}

func unread(notes []model.CoverageNote) bool {
	return slices.ContainsFunc(notes, func(n model.CoverageNote) bool {
		return n.Reason == model.SkipFailed || (n.Reason == model.SkipOtherAttempt && n.Artifact != "")
	})
}

func readBy(rep model.E2ERunReport) string {
	if len(rep.Runs) == 0 {
		return ""
	}
	return rep.Runs[0].Readers
}

func gone(rec model.E2ERecord) bool {
	return rec.Artifacts == 0 || slices.ContainsFunc(rec.Coverage, func(n model.CoverageNote) bool { return n.Reason == model.SkipExpired })
}

func (s *Service) load(ctx context.Context, run model.Run) (*model.E2ERecord, error) {
	key, done, by, again := keyOf(run.RunRef), run.Status == model.StatusCompleted, "", false
	if s.cfg.Readers != nil {
		by = s.cfg.Readers()
	}
	if !done {
		key += openSuffix
	}
	if rec, ok := s.recent.get(ctx, key, by); ok {
		return rec, nil
	}
	if s.store != nil && done {
		rep, ok, err := s.store.E2ERun(ctx, run.RunRef)
		if err != nil {
			return nil, err
		}
		again = ok && readBy(rep) != by
		if ok && !again && (!unread(rep.Coverage) || s.cfg.Now().Sub(startOf(run)) > retryWindow) {
			return nil, nil
		}
	}
	if ahead.Is(ctx) {
		return s.readAhead(ctx, run, by, again)
	}
	s.mu.Lock()
	r := s.reading[key+"#"+by]
	if r == nil {
		r = &reading{by: by, again: again, done: make(chan struct{})}
		s.reading[key+"#"+by] = r
		go s.read(context.WithoutCancel(ctx), key, run, r)
	}
	s.mu.Unlock()
	select {
	case <-r.done:
		r.made.Note(ctx)
		return r.rec, r.err
	case <-ctx.Done():
		return nil, ErrReading
	}
}

func (s *Service) readAhead(ctx context.Context, run model.Run, by string, again bool) (*model.E2ERecord, error) {
	if again {
		ahead.Miss(ctx)
		return nil, ahead.ErrNotHeld
	}
	rec, err := s.gather(ctx, run, by)
	if err != nil {
		return nil, err
	}
	if s.store != nil && run.Status == model.StatusCompleted && len(rec.Runs) > 0 {
		ahead.Miss(ctx)
		return nil, ahead.ErrNotHeld
	}
	return &rec, nil
}

func (s *Service) gather(ctx context.Context, run model.Run, by string) (rec model.E2ERecord, err error) {
	defer func() {
		if recover() != nil {
			rec, err = model.E2ERecord{}, errPanicked
			s.cfg.Log.Error("browser test reports panicked", "repo", run.Repo, "run", run.ID)
		}
	}()
	rec = model.E2ERecord{Ref: run.RunRef, Runs: []model.E2ERunRecord{}, Coverage: []model.CoverageNote{}}
	if src := s.source(run.Repo); src != nil {
		if rec, err = src.E2EReport(ctx, run, s.cfg.Globs()); err != nil {
			return rec, err
		}
	}
	rec.RefClass, rec.Actor, rec.OS = model.RefClassOf(run, s.cfg.Branches.Get(run.Repo)), run.Actor, model.SystemsOf(run.Jobs)
	for i := range rec.Runs {
		rec.Runs[i].Run.Readers = by
	}
	return rec, nil
}

func (s *Service) read(ctx context.Context, key string, run model.Run, r *reading) {
	ctx, made := trail.Making(ctx)
	defer func() {
		if recover() != nil {
			r.rec, r.err = nil, errPanicked
			s.cfg.Log.Error("browser test reports panicked", "repo", run.Repo, "run", run.ID)
		}
		r.made = made()
		if r.again && r.err != nil {
			s.cfg.Log.Warn("browser test reports not read again", "repo", run.Repo, "run", run.ID, "err", r.err.Error())
			s.recent.put(key, r.by, nil, liveTTL, r.made)
			r.rec, r.err = nil, nil
		}
		s.mu.Lock()
		delete(s.reading, key+"#"+r.by)
		s.mu.Unlock()
		close(r.done)
	}()
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	case <-ctx.Done():
		r.err = ctx.Err()
		return
	}
	rec, err := s.gather(ctx, run, r.by)
	if r.err = err; err != nil {
		return
	}
	if run.Status != model.StatusCompleted {
		s.recent.put(key, r.by, &rec, liveTTL, made())
		r.rec = &rec
		return
	}
	if r.again && gone(rec) {
		s.recent.put(key, r.by, nil, settledTTL, made())
		return
	}
	settled := len(rec.Runs) > 0
	if r.again {
		settled = !unread(rec.Coverage)
	}
	if settled && s.store != nil {
		err := s.keep(ctx, run, rec, r.again)
		if err == nil && len(rec.Runs) > 0 {
			if unread(rec.Coverage) {
				s.recent.put(key, r.by, nil, settledTTL, made())
			}
			return
		}
		if err != nil {
			s.cfg.Log.Warn("browser test results not stored", "repo", run.Repo, "run", run.ID, "err", err.Error())
		}
	}
	s.recent.put(key, r.by, &rec, settledTTL, made())
	r.rec = &rec
}

// Report returns the browser tests of a run with their failure states filled in from the history.
func (s *Service) Report(ctx context.Context, run model.Run) (model.E2ERunReport, error) {
	rep, _, err := s.report(ctx, run)
	return rep, err
}

func (s *Service) report(ctx context.Context, run model.Run) (model.E2ERunReport, *model.E2ERecord, error) {
	rep, rec, err := s.recorded(ctx, run)
	if err != nil {
		return model.E2ERunReport{}, nil, err
	}
	rep.BaseBranch, err = s.annotate(ctx, run, nil, e2ebase.TestsOf(rep))
	return rep, rec, err
}

func (s *Service) raw(ctx context.Context, run model.Run) (model.E2ERunReport, error) {
	rep, _, err := s.recorded(ctx, run)
	return rep, err
}

func (s *Service) recorded(ctx context.Context, run model.Run) (model.E2ERunReport, *model.E2ERecord, error) {
	rec, err := s.load(ctx, run)
	if err != nil {
		return model.E2ERunReport{}, nil, err
	}
	var rep model.E2ERunReport
	if rec != nil {
		rep = rec.Report()
		for i := range rep.Runs {
			rep.Runs[i].Tests = slices.Clone(rep.Runs[i].Tests)
			rep.Runs[i].FailureGroups = slices.Clone(rep.Runs[i].FailureGroups)
		}
	} else if rep, _, err = s.store.E2ERun(ctx, run.RunRef); err != nil {
		return model.E2ERunReport{}, nil, err
	}
	for _, r := range rep.Runs {
		for i, g := range r.FailureGroups {
			r.FailureGroups[i].Message = g.Text()
		}
	}
	rep.Repo, rep.RunID, rep.RunAttempt = run.Repo, run.ID, run.Attempt
	if rep.Runs == nil {
		rep.Runs = []model.E2ERun{}
	}
	if rep.Coverage == nil {
		rep.Coverage = []model.CoverageNote{}
	}
	return rep, rec, nil
}

func (s *Service) annotate(ctx context.Context, run model.Run, to *e2ebase.Target, tests []*model.E2ETest) (branch string, err error) {
	var failed, all []string
	for _, t := range tests {
		all = append(all, t.ID)
		if t.Outcome == model.E2EFailed {
			failed = append(failed, t.ID)
		}
	}
	var base, commit []model.E2ETestFact
	if s.store != nil && len(failed) > 0 {
		if to == nil {
			to = new(s.target(ctx, run))
		}
		if base, err = s.earlier(ctx, run, *to, failed); err != nil {
			return "", err
		}
		if branch, err = s.comparedWith(ctx, run, *to, base); err != nil {
			return "", err
		}
	}
	if s.store != nil && len(all) > 0 && run.SHA != "" {
		w := model.E2EWindow{SHA: run.SHA, Runs: compareRuns}
		if len(all) <= compareIDs {
			w.Tests = all
		}
		if commit, _, err = s.store.E2EFacts(ctx, run.Repo, w); err != nil {
			return "", err
		}
	}
	e2estats.Annotate(run.RunRef, tests, base, commit)
	s.quarantine(ctx, run.Repo).Mark(tests)
	return branch, nil
}

func (s *Service) detail(ctx context.Context, run model.Run, id string) (model.E2ETestDetail, bool, error) {
	rec, err := s.load(ctx, run)
	if err != nil {
		return model.E2ETestDetail{}, false, err
	}
	if rec != nil {
		d, ok := rec.FindTest(id)
		return d, ok, nil
	}
	return s.store.E2ETest(ctx, run.RunRef, id)
}

// Test returns one test of a run with its attempts; false when the run has no such test.
func (s *Service) Test(ctx context.Context, run model.Run, id string) (model.E2ETestDetail, bool, error) {
	d, ok, err := s.detail(ctx, run, id)
	if err != nil || !ok {
		return model.E2ETestDetail{}, false, err
	}
	if _, err := s.annotate(ctx, run, nil, []*model.E2ETest{&d.Test}); err != nil {
		return model.E2ETestDetail{}, false, err
	}
	d.Attempts, d.SpecMedia = slices.Clone(d.Attempts), s.present(d.SpecMedia)
	for i := range d.Attempts {
		d.Attempts[i].Media = s.present(d.Attempts[i].Media)
	}
	return d, true, nil
}

// Causes returns why the tests of a run failed, each cause with the text of one failure.
func (s *Service) Causes(ctx context.Context, run model.Run) (model.E2ECauses, error) {
	rep, rec, err := s.report(ctx, run)
	if err != nil {
		return model.E2ECauses{}, err
	}
	var details []model.E2ETestDetail
	switch {
	case rec != nil:
		details = rec.Details()
	case slices.ContainsFunc(rep.Runs, func(r model.E2ERun) bool { return len(r.FailureGroups) > 0 }):
		if details, err = s.store.E2EAttempts(ctx, run.RunRef); err != nil {
			return model.E2ECauses{}, err
		}
	}
	return e2estats.Causes(rep, details), nil
}

func (s *Service) present(list []model.E2EMedia) []model.E2EMedia {
	out := make([]model.E2EMedia, len(list))
	for i, m := range list {
		if m.Reason == "" {
			m.Reason = s.refusal(m)
			m.Available = m.Reason == ""
		}
		m.Replay = replayable(m)
		out[i] = m
	}
	return out
}

// Timeline returns the lanes of a run and, once it is over, what another number of machines would change.
func (s *Service) Timeline(ctx context.Context, run model.Run) (model.E2ETimeline, error) {
	rec, err := s.load(ctx, run)
	if err != nil {
		return model.E2ETimeline{}, err
	}
	if rec != nil {
		return timeline(run, rec.Report(), rec.Details()), nil
	}
	rep, _, err := s.store.E2ERun(ctx, run.RunRef)
	if err != nil {
		return model.E2ETimeline{}, err
	}
	details, err := s.store.E2EAttempts(ctx, run.RunRef)
	if err != nil {
		return model.E2ETimeline{}, err
	}
	return timeline(run, rep, details), nil
}

func timeline(run model.Run, rep model.E2ERunReport, details []model.E2ETestDetail) model.E2ETimeline {
	t := e2estats.Timeline(rep, details)
	if t.Machines = []model.E2EMachines{}; run.Status == model.StatusCompleted {
		t.Machines = e2estats.Forecasts(rep, details, run.Jobs)
	}
	return t
}

// Runs lists the stored results of one repository.
func (s *Service) Runs(ctx context.Context, repo string, w model.E2EWindow) ([]model.E2ERunSummary, bool, error) {
	if s.store == nil {
		return nil, false, nil
	}
	return s.store.E2ERuns(ctx, repo, w)
}

// Facts lists the stored test results of one repository.
func (s *Service) Facts(ctx context.Context, repo string, w model.E2EWindow) ([]model.E2ETestFact, bool, error) {
	if s.store == nil {
		return nil, false, nil
	}
	return s.store.E2EFacts(ctx, repo, w)
}

// Completed chains base with a background read of the run that just completed; when the backlog is full the run is read at its first view.
func (s *Service) Completed(base func(model.RunView)) func(model.RunView) {
	return func(v model.RunView) {
		if base != nil {
			base(v)
		}
		if s.store == nil || v.Run.Status != model.StatusCompleted || len(v.Run.Jobs) == 0 || s.source(v.Run.Repo) == nil {
			return
		}
		select {
		case s.queue <- v.Run:
		default:
		}
	}
}

// Work reads completed runs until ctx ends.
func (s *Service) Work(ctx context.Context) {
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for {
				select {
				case <-ctx.Done():
					return
				case run := <-s.queue:
					if _, err := s.load(ctx, run); err != nil && ctx.Err() == nil {
						s.cfg.Log.Warn("browser test reports unavailable", "repo", run.Repo, "run", run.ID, "err", err.Error())
					}
					for _, next := range s.then {
						next(ctx, run)
					}
				}
			}
		})
	}
	wg.Wait()
}

// Close closes the recordings held open and removes the media kept on disk.
func (s *Service) Close() {
	s.replays.close()
	s.media.close()
}
