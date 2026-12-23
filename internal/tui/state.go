package tui

import (
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type screen int

const (
	screenRuns screen = iota
	screenRun
	screenPRs
)

type pane int

const (
	paneJobs pane = iota
	paneFindings
	paneDiagnosis
	paneCount
)

type statusFilter int

const (
	filterAll statusFilter = iota
	filterRunning
	filterFailed
	filterSuccess
)

var filterNames = []string{"all", "running", "failed", "success"}

type actionKind int

const (
	actNone actionKind = iota
	actQuit
	actOpen
	actBack
	actCopy
	actPRs
)

type action struct {
	kind actionKind
	ref  model.RunRef
}

type state struct {
	th        theme
	repos     []string
	runs      map[string][]model.RunSummary
	filter    statusFilter
	query     string
	searching bool
	cursor    int
	screen    screen
	ref       model.RunRef
	view      model.RunView
	loaded    bool
	unopened  string
	polled    map[string]bool
	unread    map[string]string
	pane      pane
	job       int
	finding   int
	failure   int
	prs       map[string][]model.PRSummary
	prCursor  int
	help      bool
	now       time.Time
	frame     int
	note      string
	err       string
}

func newState(th theme, repos []string) state {
	return state{th: th, repos: repos, runs: map[string][]model.RunSummary{}, prs: map[string][]model.PRSummary{}, polled: map[string]bool{}, unread: map[string]string{}}
}

func (s *state) matches(r model.RunSummary) bool {
	switch s.filter {
	case filterRunning:
		if r.Status == model.StatusCompleted {
			return false
		}
	case filterFailed:
		if r.Status != model.StatusCompleted || (r.Conclusion != model.ConclusionFailure && r.Conclusion != model.ConclusionTimedOut) {
			return false
		}
	case filterSuccess:
		if r.Conclusion != model.ConclusionSuccess {
			return false
		}
	}
	if s.query == "" {
		return true
	}
	q := strings.ToLower(s.query)
	hay := strings.ToLower(strings.Join([]string{model.WorkflowOf(r.Workflow), model.TitleOf(r.Title), r.Branch, r.Actor, r.Repo, r.Event}, "\x00"))
	return strings.Contains(hay, q)
}

func (s *state) visible() []model.RunSummary {
	var out []model.RunSummary
	for _, repo := range s.repos {
		for _, r := range s.runs[repo] {
			if s.matches(r) {
				out = append(out, r)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

func (s *state) clamp() {
	n := len(s.visible())
	if s.cursor >= n {
		s.cursor = n - 1
	}
	if s.cursor < 0 {
		s.cursor = 0
	}
	if len(s.view.Jobs) > 0 {
		s.job = min(max(s.job, 0), len(s.view.Jobs)-1)
	} else {
		s.job = 0
	}
	if f := len(s.view.Analysis.Findings); f > 0 {
		s.finding = min(max(s.finding, 0), f-1)
	} else {
		s.finding = 0
	}
	s.failure = min(max(s.failure, 0), max(len(s.failures())-1, 0))
	s.prCursor = min(max(s.prCursor, 0), max(len(s.visiblePRs())-1, 0))
}

func (s *state) failures() []model.Failure {
	if s.view.Diagnosis == nil {
		return nil
	}
	return s.view.Diagnosis.Failures
}

func (s *state) visiblePRs() []model.PRSummary {
	var out []model.PRSummary
	for _, repo := range s.repos {
		out = append(out, s.prs[repo]...)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	return out
}

func (s *state) setPRs(rows map[string][]model.PRSummary) {
	for repo, r := range rows {
		s.prs[repo] = r
	}
	s.clamp()
}

const maxQuery = 80

func (s *state) setRuns(repo string, rows []model.RunSummary) {
	s.runs[repo] = rows
	s.polled[repo] = true
	delete(s.unread, repo)
	s.clamp()
}

func (s *state) problem() string {
	for _, repo := range s.repos {
		if why := s.unread[repo]; why != "" {
			return repo + ": " + why
		}
	}
	return ""
}

func (s *state) openRun(ref model.RunRef) {
	s.screen = screenRun
	s.ref = ref
	s.view = model.RunView{}
	s.loaded, s.unopened = false, ""
	s.pane = paneJobs
	s.job, s.finding, s.failure = 0, 0, 0
	s.err = ""
}

func (s *state) notOpened(ref model.RunRef, why string) {
	switch {
	case s.screen != screenRun || ref != s.ref:
	case s.loaded:
		s.err = why
	default:
		s.unopened = why
	}
}

func (s *state) setView(v model.RunView) {
	if s.screen != screenRun || v.Run.ID != s.ref.ID || v.Run.Repo != s.ref.Repo {
		return
	}
	first := !s.loaded
	s.view = v
	s.loaded, s.unopened = true, ""
	if first && len(s.failures()) > 0 {
		s.pane = paneDiagnosis
		s.followFailure()
	}
	s.clamp()
}

func (s *state) followFailure() {
	fs := s.failures()
	if s.failure < 0 || s.failure >= len(fs) {
		return
	}
	for i, j := range s.view.Jobs {
		if j.ID == fs[s.failure].JobID {
			s.job = i
		}
	}
}

func (s *state) why() {
	if s.job >= len(s.view.Jobs) {
		return
	}
	id := s.view.Jobs[s.job].ID
	for i, f := range s.failures() {
		if f.JobID == id || slices.Contains(f.JobIDs, id) {
			s.failure, s.pane = i, paneDiagnosis
			return
		}
	}
	s.note = "this job has no failure to explain"
}

func (s *state) handleKey(k string) action {
	if k == "ctrl+c" {
		return action{kind: actQuit}
	}
	if s.help {
		if k == "?" || k == "esc" || k == "q" || k == "enter" {
			s.help = false
		}
		return action{}
	}
	s.note = ""
	switch s.screen {
	case screenRuns:
		return s.keyRuns(k)
	case screenPRs:
		return s.keyPRs(k)
	}
	return s.keyRun(k)
}

func (s *state) keyRuns(k string) action {
	if s.searching {
		switch k {
		case "enter":
			s.searching = false
		case "esc":
			s.searching, s.query = false, ""
		case "backspace":
			if r := []rune(s.query); len(r) > 0 {
				s.query = string(r[:len(r)-1])
			}
		default:
			if r := []rune(k); len(r) == 1 && len([]rune(s.query)) < maxQuery {
				s.query += k
			}
		}
		s.cursor = 0
		s.clamp()
		return action{}
	}
	rows := s.visible()
	switch k {
	case "q":
		return action{kind: actQuit}
	case "?":
		s.help = true
	case "p":
		s.screen, s.prCursor = screenPRs, 0
		return action{kind: actPRs}
	case "/":
		s.searching = true
	case "esc":
		s.query = ""
	case "j", "down":
		s.cursor++
	case "k", "up":
		s.cursor--
	case "g", "home":
		s.cursor = 0
	case "G", "end":
		s.cursor = len(rows) - 1
	case "a":
		s.filter, s.cursor = filterAll, 0
	case "r":
		s.filter, s.cursor = filterRunning, 0
	case "f":
		s.filter, s.cursor = filterFailed, 0
	case "s":
		s.filter, s.cursor = filterSuccess, 0
	case "enter":
		if s.cursor >= 0 && s.cursor < len(rows) {
			return action{kind: actOpen, ref: rows[s.cursor].RunRef}
		}
	}
	s.clamp()
	return action{}
}

func (s *state) keyRun(k string) action {
	switch k {
	case "q", "esc", "backspace":
		s.screen = screenRuns
		return action{kind: actBack}
	case "?":
		s.help = true
	case "tab":
		s.pane = (s.pane + 1) % paneCount
	case "shift+tab":
		s.pane = (s.pane + paneCount - 1) % paneCount
	case "j", "down":
		s.move(1)
	case "k", "up":
		s.move(-1)
	case "enter":
		if s.pane == paneJobs {
			s.why()
		}
	case "c":
		return action{kind: actCopy}
	}
	return action{}
}

func (s *state) keyPRs(k string) action {
	switch k {
	case "q", "esc", "backspace", "p":
		s.screen = screenRuns
	case "?":
		s.help = true
	case "r":
		return action{kind: actPRs}
	case "j", "down":
		s.prCursor++
	case "k", "up":
		s.prCursor--
	case "g", "home":
		s.prCursor = 0
	case "G", "end":
		s.prCursor = len(s.visiblePRs()) - 1
	}
	s.clamp()
	return action{}
}

func (s *state) move(d int) {
	switch s.pane {
	case paneJobs:
		s.job += d
	case paneFindings:
		s.finding += d
	case paneDiagnosis:
		s.failure += d
		s.clamp()
		s.followFailure()
	}
	s.clamp()
}
