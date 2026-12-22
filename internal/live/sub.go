package live

import (
	"slices"
	"strconv"
	"sync"

	"github.com/versatile-sh/mitoshi/internal/model"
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
	s := quietSub(repo, id)
	go s.pump()
	return s
}

func quietSub(repo string, id int64) *sub {
	return &sub{
		repo: repo,
		id:   id,
		out:  make(chan model.Event, outBuffer),
		wake: make(chan struct{}, 1),
		done: make(chan struct{}),
	}
}

func eventKey(e model.Event) string {
	if e.Run == nil {
		return e.Type
	}
	if b, ok := e.Data.(model.TestBatch); ok {
		return e.Type + "/" + strconv.FormatInt(b.JobID, 10) + "/" + strconv.FormatInt(b.Seq, 10)
	}
	return e.Type + "/" + e.Run.Repo + "/" + strconv.FormatInt(e.Run.ID, 10) + "/" + strconv.FormatInt(int64(e.Run.Attempt), 10)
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

func (s *sub) waits(e model.Event) bool {
	k := eventKey(e)
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.ContainsFunc(s.q, func(q model.Event) bool { return eventKey(q) == k })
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
