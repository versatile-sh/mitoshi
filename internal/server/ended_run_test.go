package server

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestARunThatEndedSinceItWasReadNeverOpensAsRunning(t *testing.T) {
	ownFolders(t)
	for name, blocked := range map[string]bool{"GitHub answers": false, "GitHub does not answer": true} {
		t.Run(name, func(t *testing.T) {
			gh, dir := newPageGitHub(t), t.TempDir()
			open := func(s *localServer) model.RunView {
				t.Helper()
				var v model.RunView
				code, body := s.get(t, "/api/run?repo=o/r&id=100&attempt=1", "")
				if err := json.Unmarshal([]byte(body), &v); err != nil || code != http.StatusOK {
					t.Fatalf("run = %d %.300s", code, body)
				}
				return v
			}
			gh.goOn(true)
			first := serveFor(t, gh.URL, dir)
			first.refresh(t, "repo=o/r")
			if v := open(first); v.Run.Status != model.StatusInProgress || v.Jobs[0].Status != model.StatusInProgress {
				t.Fatalf("a run that goes on = %s", v.Run.Status)
			}
			first.stop()

			gh.goOn(false)
			anHourLater(t, dir)
			s := serveFor(t, gh.URL, dir)
			s.refresh(t, "repo=o/r")
			if blocked {
				gh.block()
			}
			v := open(s)
			if v.Run.Status != model.StatusCompleted || v.Run.Conclusion != model.ConclusionFailure || v.Jobs[0].Status != model.StatusCompleted {
				t.Errorf("the page opens with a run %s %q whose job is %s, want what the list of runs says", v.Run.Status, v.Run.Conclusion, v.Jobs[0].Status)
			}
			if v.ElapsedS != 300 {
				t.Errorf("it took %.0f s, want the 5 minutes of the list", v.ElapsedS)
			}
			if !blocked && v.Jobs[0].Conclusion != model.ConclusionFailure {
				t.Errorf("its job ended with %q, want what GitHub says", v.Jobs[0].Conclusion)
			}
			gh.open()
		})
	}
}

func TestTheRequestsOfTheLastHourAreNotMoreThanGitHubGot(t *testing.T) {
	ownFolders(t)
	gh := newPageGitHub(t)
	s := serveFor(t, gh.URL, t.TempDir())
	s.refresh(t, "repo=o/r")
	openEveryPage(t, s, "first view")
	var doc struct {
		Sources []struct {
			Repo   string `json:"repo"`
			Billed int    `json:"billed_calls_per_hour"`
			Free   int    `json:"conditional_hits_per_hour"`
			All    int    `json:"api_calls_per_hour"`
		} `json:"sources"`
	}
	code, body := s.get(t, "/api/integrations", "")
	if err := json.Unmarshal([]byte(body), &doc); err != nil || code != http.StatusOK || len(doc.Sources) != 1 {
		t.Fatalf("integrations = %d %.300s", code, body)
	}
	got, sent := doc.Sources[0], len(gh.askedOf("o/r"))+gh.times("/graphql")
	if got.Billed == 0 || got.Billed+got.Free != got.All || got.All > sent {
		t.Errorf("a minute after the start %+v, want no more than the %d requests that were sent", got, sent)
	}
}
