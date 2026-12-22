package api

func (s *Handlers) analysisDigest() string {
	if ac := s.actions(); ac != nil {
		return ac.AnalysisDigest()
	}
	return ""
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
