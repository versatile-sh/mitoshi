package server

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/reach"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/store"
)

func TestARouteThatForgetsItsCheckGetsNothing(t *testing.T) {
	t.Parallel()
	f, cookie := tokenViewer(t)
	st, err := store.Open("memory")
	if err != nil {
		t.Fatal(err)
	}
	for _, repo := range []string{"o/web", "o/other"} {
		if err := st.PutRun(t.Context(), model.Run{RunRef: model.RunRef{Provider: "github", Repo: repo, ID: 1, Attempt: 1}}); err != nil {
			t.Fatal(err)
		}
	}
	var logs bytes.Buffer
	s := New(Deps{Hub: newFakeHub(), Store: f.st, UI: testUI, Now: func() time.Time { return f.now }, Logger: slog.New(slog.NewTextHandler(&logs, nil))}, f.srv.opt)
	read := func(r *http.Request, repo string) (int, error) {
		runs, err := st.ListRuns(r.Context(), repo, model.ListOptions{})
		return len(runs), err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /forgets", func(_ http.ResponseWriter, r *http.Request) {
		if n, err := read(r, "o/web"); n != 0 || !errors.Is(err, reach.ErrOutside) {
			t.Errorf("a route without a check read %d runs: %v", n, err)
		}
	})
	mux.HandleFunc("GET /checks", func(_ http.ResponseWriter, r *http.Request) {
		if code, why := s.guard.Check(r, "o/web", rbac.ActionReadRuns); code != 0 {
			t.Errorf("the check: %d %s", code, why)
		}
		if n, err := read(r, "o/web"); n != 1 || err != nil {
			t.Errorf("after its check a route read %d runs: %v", n, err)
		}
		if n, err := read(r, "o/other"); n != 0 || !errors.Is(err, reach.ErrOutside) {
			t.Errorf("one check opened another repository: %d %v", n, err)
		}
	})
	h := s.guard.BindReach(mux)
	do(h, http.MethodGet, "/forgets", nil)
	do(h, http.MethodGet, "/checks", func(r *http.Request) { r.AddCookie(cookie) })
	if n := s.metrics.OutOfReach.Load(); n != 2 {
		t.Errorf("counted %d", n)
	}
	if text := logs.String(); strings.Count(text, "no check had allowed") != 2 || !strings.Contains(text, "GET /forgets") {
		t.Errorf("log: %s", text)
	}
}

func TestTheAppReadsOnlyWhatTheRequestReaches(t *testing.T) {
	t.Parallel()
	src := &rotating{token: func(context.Context) (string, error) {
		t.Error("asked for the token of the App before the reach of the request")
		return "", errors.New("no")
	}}
	ctx, held := reach.Bind(context.Background())
	reach.AddRepo(ctx, "o/mine")
	server := map[string]bool{"Provider": true, "Deliveries": true}
	v, asked := reflect.ValueOf(src), 0
	for i := range v.NumMethod() {
		name, m := v.Type().Method(i).Name, v.Method(i)
		if server[name] {
			continue
		}
		in := make([]reflect.Value, m.Type().NumIn())
		for j := range in {
			switch at := m.Type().In(j); at {
			case reflect.TypeFor[context.Context]():
				in[j] = reflect.ValueOf(ctx)
			case reflect.TypeFor[string]():
				in[j] = reflect.ValueOf("o/r")
			case reflect.TypeFor[model.Run]():
				in[j] = reflect.ValueOf(model.Run{RunRef: model.RunRef{Provider: "github", Repo: "o/r", ID: 1, Attempt: 1}})
			default:
				in[j] = reflect.Zero(at)
			}
		}
		asked++
		before := held.Refused()
		if err, _ := m.Call(in)[m.Type().NumOut()-1].Interface().(error); !errors.Is(err, reach.ErrOutside) || held.Refused() == before {
			t.Errorf("%s reads a repository that no check had allowed: %v", name, err)
		}
	}
	if asked < 20 {
		t.Errorf("only %d methods were asked", asked)
	}
}

func TestARequestWithATokenIsCountedOnItsRoute(t *testing.T) {
	t.Parallel()
	f, cookie := tokenViewer(t)
	token := createToken(t, f, cookie, `{"name":"laptop","scopes":["read"]}`)
	if rec := bearerCall(f, token.Secret, http.MethodGet, "/api/runs?repo=o/web", ""); rec.Code != http.StatusOK {
		t.Fatalf("read with the token: %d", rec.Code)
	}
	var out bytes.Buffer
	f.srv.metrics.Write(&out, -1)
	if text := out.String(); !strings.Contains(text, `mitoshi_http_requests_total{route="GET /api/runs",code="200"} 1`) || strings.Contains(text, `route="unmatched"`) {
		t.Error(text)
	}
}
