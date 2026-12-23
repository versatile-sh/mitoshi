package github

import (
	"net/http"
	"testing"
	"testing/synctest"
	"time"
)

type neverAnswers struct{ asked int }

func (n *neverAnswers) RoundTrip(req *http.Request) (*http.Response, error) {
	n.asked++
	<-req.Context().Done()
	return nil, req.Context().Err()
}

func TestAStartWithoutGitHubWaitsOnceForTheAccount(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		gh := &neverAnswers{}
		c := NewClient("t", "https://github.test")
		c.hc.Transport = gh
		began := time.Now()
		name, err := c.Login(WithStale(t.Context()))
		if waited := time.Since(began); err == nil || name != "" || gh.asked != 1 || waited != loginAskIn {
			t.Errorf("account %q, %v: asked %d times in %s, want once in %s", name, err, gh.asked, waited, loginAskIn)
		}
	})
}
