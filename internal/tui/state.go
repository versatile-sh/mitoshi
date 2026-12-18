package tui

import (
	"sort"
	"strings"
	"time"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

type screen int

const (
	screenRuns screen = iota
	screenRun
)

type pane int

const (
	paneJobs pane = iota
	paneFindings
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
	pane      pane
	job       int
	finding   int
	help      bool
	now       time.Time
	frame     int
	note      string
	err       string
}

func newState(th theme, repos []string) state {
	return state{th: th, repos: repos, runs: map[string][]model.RunSummary{}}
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
	hay := strings.ToLower(strings.Join([]string{r.Workflow, r.Title, r.Branch, r.Actor, r.Repo, r.Event}, "\x00"))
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
}

func (s *state) setRuns(repo string, rows []model.RunSummary) {
	s.runs[repo] = rows
	s.clamp()
}

func (s *state) openRun(ref model.RunRef) {
	s.screen = screenRun
	s.ref = ref
	s.view = model.RunView{}
	s.loaded = false
	s.pane = paneJobs
	s.job, s.finding = 0, 0
	s.err = ""
}

func (s *state) setView(v model.RunView) {
	if s.screen != screenRun || v.Run.ID != s.ref.ID || v.Run.Repo != s.ref.Repo {
		return
	}
	s.view = v
	s.loaded = true
	s.clamp()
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
	if s.screen == screenRuns {
		return s.keyRuns(k)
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
			if r := []rune(k); len(r) == 1 {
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
	case "c":
		return action{kind: actCopy}
	}
	return action{}
}

func (s *state) move(d int) {
	if s.pane == paneJobs {
		s.job += d
	} else {
		s.finding += d
	}
	s.clamp()
}
