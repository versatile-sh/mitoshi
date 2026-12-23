package github

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

type slowAnswers struct {
	mu    sync.Mutex
	asked []string
	place string
}

func (s *slowAnswers) RoundTrip(req *http.Request) (*http.Response, error) {
	s.mu.Lock()
	s.asked = append(s.asked, req.URL.Path)
	s.mu.Unlock()
	select {
	case <-time.After(time.Second):
	case <-req.Context().Done():
		return nil, req.Context().Err()
	}
	resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"id":7}`)), Request: req}
	if s.place != "" {
		resp.StatusCode = http.StatusFound
		resp.Header.Set("Location", s.place)
	}
	return resp, nil
}

func (s *slowAnswers) take() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := len(s.asked)
	s.asked = nil
	return n
}

func slowClient(s *slowAnswers) *Client {
	c := NewClient("t", "https://github.test")
	c.hc.Transport = s
	return c
}

func readRun(ctx context.Context, t *testing.T, c *Client) error {
	t.Helper()
	var run struct {
		ID int `json:"id"`
	}
	err := c.GetJSON(ctx, "/repos/o/r/actions/runs/7", &run)
	if err == nil && run.ID != 7 {
		t.Errorf("read run %d", run.ID)
	}
	return err
}

func TestReadersOfANewAddressShareOneRequest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &slowAnswers{}
		c := slowClient(s)
		var all sync.WaitGroup
		for _, as := range []func(context.Context) context.Context{Waiting, WithStale, WithHeld} {
			for range 2 {
				all.Go(func() {
					if err := readRun(as(t.Context()), t, c); err != nil {
						t.Error(err)
					}
				})
			}
		}
		all.Wait()
		if n := s.take(); n != 1 {
			t.Errorf("a poller, pages and pages that were told asked %d times at the same moment, want once", n)
		}
	})
}

func TestAReaderWhoLeavesCostsTheOthersOneRequest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &slowAnswers{}
		c := slowClient(s)
		leaving, leave := context.WithCancel(t.Context())
		var all sync.WaitGroup
		all.Go(func() {
			if err := readRun(WithStale(leaving), t, c); err == nil {
				t.Error("the reader who left got an answer")
			}
		})
		synctest.Wait()
		for range 5 {
			all.Go(func() {
				if err := readRun(Waiting(t.Context()), t, c); err != nil {
					t.Error(err)
				}
			})
		}
		synctest.Wait()
		leave()
		all.Wait()
		if n := s.take(); n != 2 {
			t.Errorf("GitHub was asked %d times, want the request that was given up and one for the five who stayed", n)
		}
	})
}

func TestAPersonWhoPressesRefreshIsNotAnsweredByAnOlderRequest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &slowAnswers{}
		c := slowClient(s)
		var all sync.WaitGroup
		for _, as := range []func(context.Context) context.Context{Waiting, WithAsk, WithAsk} {
			all.Go(func() {
				if err := readRun(as(t.Context()), t, c); err != nil {
					t.Error(err)
				}
			})
			synctest.Wait()
			time.Sleep(100 * time.Millisecond)
		}
		all.Wait()
		if n := s.take(); n != 2 {
			t.Errorf("GitHub was asked %d times, want once for the poller and once for the two who pressed refresh", n)
		}
	})
}

func TestReadersOfOneArtifactAskForItsPlaceOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &slowAnswers{place: "https://storage.example/zip"}
		d := NewDiagSource(nopSource{}, slowClient(s), nil)
		var all sync.WaitGroup
		for range 4 {
			all.Go(func() {
				got, err := d.store.signed(t.Context(), "/repos/o/r/actions/artifacts/5/zip", false)
				if err != nil || got != s.place {
					t.Errorf("place %q, %v", got, err)
				}
			})
		}
		all.Wait()
		if n := s.take(); n != 1 {
			t.Errorf("four readers asked for the place of one artifact %d times", n)
		}
	})
}
