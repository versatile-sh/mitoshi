package live

import (
	"sync"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

const outBuffer = 8

type sub struct {
	repo string
	id   int64
	out  chan model.Event
	wake chan struct{}
	done chan struct{}
	once sync.Once

	mu sync.Mutex
	q  []model.Event
}

func newSub(repo string, id int64) *sub {
	s := &sub{
		repo: repo,
		id:   id,
		out:  make(chan model.Event, outBuffer),
		wake: make(chan struct{}, 1),
		done: make(chan struct{}),
	}
	go s.pump()
	return s
}

func eventKey(e model.Event) string {
	if e.Run == nil {
		return e.Type
	}
	return e.Type + "/" + e.Run.Repo + "/" + itoa(e.Run.ID) + "/" + itoa(int64(e.Run.Attempt))
}

func (s *sub) push(e model.Event) {
	k := eventKey(e)
	s.mu.Lock()
	for i := range s.q {
		if eventKey(s.q[i]) == k {
			s.q = append(s.q[:i], s.q[i+1:]...)
			break
		}
	}
	s.q = append(s.q, e)
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *sub) pop() (model.Event, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.q) == 0 {
		return model.Event{}, false
	}
	e := s.q[0]
	s.q = s.q[1:]
	return e, true
}

func (s *sub) pump() {
	defer close(s.out)
	for {
		e, ok := s.pop()
		if !ok {
			select {
			case <-s.wake:
				continue
			case <-s.done:
				return
			}
		}
		select {
		case s.out <- e:
		case <-s.done:
			return
		}
	}
}

func (s *sub) close() { s.once.Do(func() { close(s.done) }) }

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
