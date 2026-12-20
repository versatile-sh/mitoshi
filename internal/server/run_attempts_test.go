package server

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/core"
)

type attemptSource struct {
	model.Source
	latest int
	fail   map[int]bool
}

func (a attemptSource) GetRun(_ context.Context, repo string, id int64, attempt int) (model.Run, error) {
	if attempt == 0 {
		attempt = a.latest
	}
	if a.fail[attempt] {
		return model.Run{}, errors.New("gone")
	}
	at := time.Date(2026, 12, 20, attempt, 0, 0, 0, time.UTC)
	r := model.Run{RunRef: model.RunRef{Provider: "github", Repo: repo, ID: id, Attempt: attempt}, Status: model.StatusCompleted, Conclusion: "success", CreatedAt: at, Actor: "someone"}
	if attempt == a.latest {
		r.Status, r.Conclusion = model.StatusInProgress, ""
		r.StartedAt = &at
	}
	return r, nil
}

func attemptsServer(t *testing.T, src model.Source) http.Handler {
	t.Helper()
	return New(Deps{Hub: newFakeHub(), Source: src, UI: testUI, Now: func() time.Time { return time.Unix(1700000000, 0) }},
		Options{Mode: core.ModeLocal, Repos: []string{"o/r"}}).Handler()
}

func TestRunAttemptsListsNewestFirst(t *testing.T) {
	t.Parallel()
	got := getJSON[model.RunAttempts](t, attemptsServer(t, attemptSource{latest: 3}), "/api/run/attempts?repo=o/r&id=7")
	if len(got.Attempts) != 3 || got.Attempts[0].Attempt != 3 || got.Attempts[1].Attempt != 2 || got.Attempts[2].Attempt != 1 {
		t.Fatalf("%+v", got)
	}
	a := got.Attempts[0]
	if a.Status != model.StatusInProgress || a.Conclusion != "" || a.StartedAt == nil || a.Actor != "someone" || got.Attempts[2].Conclusion != "success" {
		t.Fatalf("%+v", got.Attempts)
	}
}

func TestRunAttemptsSkipsAnUnreadableEarlierAttempt(t *testing.T) {
	t.Parallel()
	got := getJSON[model.RunAttempts](t, attemptsServer(t, attemptSource{latest: 3, fail: map[int]bool{2: true}}), "/api/run/attempts?repo=o/r&id=7")
	if len(got.Attempts) != 2 || got.Attempts[0].Attempt != 3 || got.Attempts[1].Attempt != 1 {
		t.Fatalf("%+v", got)
	}
}

func TestRunAttemptsSingleAttempt(t *testing.T) {
	t.Parallel()
	got := getJSON[model.RunAttempts](t, attemptsServer(t, attemptSource{latest: 1}), "/api/run/attempts?repo=o/r&id=7")
	if len(got.Attempts) != 1 || got.Attempts[0].Attempt != 1 {
		t.Fatalf("%+v", got)
	}
}

func TestRunAttemptsCapsAtTwenty(t *testing.T) {
	t.Parallel()
	got := getJSON[model.RunAttempts](t, attemptsServer(t, attemptSource{latest: 30}), "/api/run/attempts?repo=o/r&id=7")
	if len(got.Attempts) != 20 || got.Attempts[0].Attempt != 30 || got.Attempts[19].Attempt != 11 {
		t.Fatalf("%d %+v", len(got.Attempts), got.Attempts)
	}
}

func TestRunAttemptsWithoutSourceIsEmptyList(t *testing.T) {
	t.Parallel()
	rec := do(attemptsServer(t, nil), http.MethodGet, "/api/run/attempts?repo=o/r&id=7", nil)
	if rec.Code != http.StatusOK || rec.Body.String() != "{\"attempts\":[]}\n" {
		t.Fatalf("%d %q", rec.Code, rec.Body.String())
	}
}

func TestRunAttemptsRejectsLikeRun(t *testing.T) {
	t.Parallel()
	h := attemptsServer(t, attemptSource{latest: 2})
	for _, target := range []string{"/api/run?repo=x/y&id=7", "/api/run/attempts?repo=x/y&id=7"} {
		if rec := do(h, http.MethodGet, target, nil); rec.Code != http.StatusNotFound {
			t.Fatalf("%s: %d", target, rec.Code)
		}
	}
	if rec := do(h, http.MethodGet, "/api/run/attempts?repo=o/r&id=0", nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("%d", rec.Code)
	}
}
