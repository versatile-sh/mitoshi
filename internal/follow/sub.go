package follow

// Sub hears that something changed in what one person follows. A nil Sub never hears anything.
type Sub struct {
	s      *Service
	person string
	ready  chan struct{}
}

// Subscribe returns a Sub for person; Close ends it.
func (s *Service) Subscribe(person string) *Sub {
	b := &Sub{s: s, person: person, ready: make(chan struct{}, 1)}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.subs[b] = struct{}{}
	return b
}

// Ready receives once after any number of changes.
func (b *Sub) Ready() <-chan struct{} {
	if b == nil {
		return nil
	}
	return b.ready
}

// Close ends the Sub; a second call does nothing.
func (b *Sub) Close() {
	if b == nil {
		return
	}
	b.s.mu.Lock()
	defer b.s.mu.Unlock()
	delete(b.s.subs, b)
}

func (s *Service) changedForLocked(person string) {
	for b := range s.subs {
		if b.person != person {
			continue
		}
		select {
		case b.ready <- struct{}{}:
		default:
		}
	}
}

func (s *Service) changedLocked(t *tracked) {
	for person := range t.rows {
		s.changedForLocked(person)
	}
}
