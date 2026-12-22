package api

import "github.com/versatile-sh/mitoshi/internal/model"

func (s *Handlers) analysisDigest() string {
	if ac := s.actions(); ac != nil {
		return ac.AnalysisDigest()
	}
	return ""
}

func (s *Handlers) forgetOutdated() string {
	digest := s.analysisDigest()
	s.viewLoader.drop(func(v model.RunView) bool { return !v.Analysis.Unread() && v.Analysis.Config != digest })
	s.facts.drop(func(f runFacts) bool { return f.asked != digest })
	return digest
}

func (l *loader[V]) drop(old func(V) bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for key, e := range l.done {
		if e.err == nil && old(e.val) {
			e.until = l.now()
			l.done[key] = e
		}
	}
}
