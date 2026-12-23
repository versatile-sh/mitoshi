package server

import (
	"testing"
	"time"
)

func TestTwoOpenWindowsAndAFollowedRunFitInTheShareOfTheServer(t *testing.T) {
	watchRuns(t, scene{jobs: halfAnHour(), pages: []pageKind{runPage, listPage}, followed: twinRun}, func(w watching) {
		took := w.hub.lasts()
		hourly := func(n int) int { return int(float64(n) * float64(time.Hour) / float64(took)) }
		asked, counted := hourly(sum(w.asked)), hourly(sum(w.counted))
		t.Logf("%v: %d requests %v, %d counted %v; %d an hour, %d of them counted", took, sum(w.asked), w.asked, sum(w.counted), w.counted, asked, counted)
		if counted > 700 || asked > 1700 {
			t.Errorf("a run on screen, a list on screen and a followed run cost %d requests an hour, %d of them counted; want at most 700 of the 1,000 that the server may use", asked, counted)
		}
	})
}
