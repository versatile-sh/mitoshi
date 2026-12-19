package server

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestStreamCarriesRunTestsBatches(t *testing.T) {
	t.Parallel()
	hub := newFakeHub()
	hub.view = model.RunView{Rev: 1, Run: model.Run{RunRef: model.RunRef{Repo: "o/r", ID: 5, Attempt: 1}}}
	s := newTestServer(t, hub, nil, Options{PingEvery: time.Hour})
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	rd, _, _ := openStream(t, ts, "/api/stream?repo=o/r&id=5&attempt=1", nil)
	rd.next(t)
	ref := model.RunRef{Repo: "o/r", ID: 5, Attempt: 1}
	hub.events <- model.Event{Seq: 7, Type: model.EventRunTests, Run: &ref, Data: model.TestBatch{
		JobID: 3, Seq: 9, Running: []model.LiveTest{{Pkg: "p", Name: "TestA", ElapsedS: 1.5}},
	}}
	for range 20 {
		got := rd.next(t)
		if len(got) > 0 && strings.Contains(strings.Join(got, ""), `"type":"run.tests"`) {
			joined := strings.Join(got, "")
			if !strings.Contains(joined, `"name":"TestA"`) || !strings.Contains(joined, `"elapsed_s":1.5`) {
				t.Fatalf("payload %s", joined)
			}
			return
		}
	}
	t.Fatal("run.tests event never reached the stream")
}
