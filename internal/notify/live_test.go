package notify_test

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/notify"
)

func slack(name, env string, on ...string) notify.Spec {
	return notify.Spec{Type: notify.TypeSlack, Name: name, URLEnv: env, On: on}
}

func finishedAt(v model.RunView, at time.Time) model.RunView {
	v.Run.CompletedAt, v.Run.UpdatedAt = &at, at
	return v
}

func TestReconfigureMovesTheAlertsWhileRunsComplete(t *testing.T) {
	t.Parallel()
	a, b := newRecorder(t), newRecorder(t)
	vars := map[string]string{"A_URL": a.srv.URL, "B_URL": b.srv.URL}
	n, _ := start(t, []notify.Spec{slack("ops", "A_URL")}, vars, notify.Options{})
	n.Observe(view(1, model.ConclusionFailure))
	a.next(t)

	var bad *notify.SinkError
	err := n.Reconfigure([]notify.Spec{slack("ops", "B_URL"), slack("dev", "EMPTY_URL")})
	if !errors.As(err, &bad) || bad.Index != 1 || !strings.Contains(err.Error(), "EMPTY_URL is empty") {
		t.Fatalf("err = %v", err)
	}
	n.Observe(view(2, model.ConclusionFailure))
	a.next(t)
	b.none(t)

	if err := n.Reconfigure([]notify.Spec{slack("ops", "B_URL")}); err != nil {
		t.Fatal(err)
	}
	n.Observe(view(3, model.ConclusionFailure))
	b.next(t)
	a.none(t)
	if err := n.Reconfigure(nil); err != nil {
		t.Fatal(err)
	}
	n.Observe(view(4, model.ConclusionFailure))
	b.none(t)
}

func TestASinkThatDidNotChangeIsNotReadAgain(t *testing.T) {
	t.Parallel()
	rec := newRecorder(t)
	path := filepath.Join(t.TempDir(), "url")
	if err := os.WriteFile(path, []byte(rec.srv.URL+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	spec := notify.Spec{Type: notify.TypeSlack, URLFile: path}
	n, _ := start(t, []notify.Spec{spec}, nil, notify.Options{})
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := n.Reconfigure([]notify.Spec{spec, {Type: notify.TypeHTTP, Name: "chat:post", Extension: "chat", URLEnv: "GONE", HTTP: &notify.HTTP{Digest: "1"}}}); err != nil {
		t.Fatalf("an unchanged sink stopped another change: %v", err)
	}
	n.Observe(view(1, model.ConclusionFailure))
	wait(t, func() bool { return len(n.Recent()) == 2 })
	for _, d := range n.Recent() {
		if d.Outcome != notify.OutcomeFailed || !strings.Contains(d.Error, "cannot be read") && !strings.Contains(d.Error, "GONE is empty") {
			t.Errorf("delivery = %+v", d)
		}
	}
}

func TestANewSinkHearsOnlyOfWhatEndsAfterIt(t *testing.T) {
	t.Parallel()
	rec := newRecorder(t)
	n, _ := start(t, nil, map[string]string{"A_URL": rec.srv.URL}, notify.Options{})
	if err := n.Reconfigure([]notify.Spec{slack("ops", "A_URL")}); err != nil {
		t.Fatal(err)
	}
	old := finishedAt(view(1, model.ConclusionFailure), now.Add(-time.Hour))
	if n.Wants(old.Run) {
		t.Error("the sink wants a run that ended before it was there")
	}
	n.Observe(old)
	rec.none(t)
	n.Observe(view(2, model.ConclusionFailure))
	rec.next(t)

	if err := n.Reconfigure([]notify.Spec{slack("ops", "A_URL", "failure", "finding:high")}); err != nil {
		t.Fatal(err)
	}
	n.Observe(finishedAt(view(3, model.ConclusionSuccess, finding("PAR001", "high")), now.Add(-time.Hour)))
	rec.none(t)
	n.Observe(view(4, model.ConclusionSuccess, finding("PAR001", "high")))
	rec.next(t)
}

func TestAnOpenAlertIsClosedBySinkThatChanged(t *testing.T) {
	t.Parallel()
	rec := newRecorder(t)
	vars := map[string]string{"PD_URL": rec.srv.URL, "PD_KEY": "one", "PD_NEXT": "two"}
	spec := notify.Spec{Type: notify.TypePagerDuty, Name: "page", URLEnv: "PD_URL", RoutingKeyEnv: "PD_KEY", On: []string{"failure"}}
	n, _ := start(t, []notify.Spec{spec}, vars, notify.Options{})
	n.Observe(view(1, model.ConclusionFailure))
	key := decode(t, rec.next(t))["dedup_key"]
	spec.RoutingKeyEnv = "PD_NEXT"
	if err := n.Reconfigure([]notify.Spec{spec}); err != nil {
		t.Fatal(err)
	}
	n.Observe(view(2, model.ConclusionSuccess))
	if got := decode(t, rec.next(t)); got["event_action"] != "resolve" || got["dedup_key"] != key || got["routing_key"] != "two" {
		t.Fatalf("resolve = %v", got)
	}
}

func TestASecretFileIsReadAtEachDelivery(t *testing.T) {
	t.Parallel()
	a, b := newRecorder(t), newRecorder(t)
	path := filepath.Join(t.TempDir(), "url")
	write := func(v string) {
		if err := os.WriteFile(path, []byte(v), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(a.srv.URL)
	n, _ := start(t, []notify.Spec{{Type: notify.TypeSlack, URLFile: path}}, nil, notify.Options{})
	n.Observe(view(1, model.ConclusionFailure))
	a.next(t)
	write(b.srv.URL + "\n")
	n.Observe(view(2, model.ConclusionFailure))
	b.next(t)
}

func TestAnHTTPSinkSendsItsOwnHeadersAndBody(t *testing.T) {
	t.Parallel()
	rec := newRecorder(t)
	spec := notify.Spec{Type: notify.TypeHTTP, Name: "chat:post", URLEnv: "CHAT_URL", HTTP: &notify.HTTP{
		Digest: "1", Method: http.MethodPut, Headers: []notify.Header{{Name: "X-Token", Prefix: "Key ", Env: "CHAT_KEY"}, {Name: "Content-Type", Value: "text/plain"}},
		Body: func(p notify.Payload) ([]byte, error) {
			if p.Run.ID == 2 {
				return nil, errors.New("line 3: there is no field color")
			}
			return []byte("failed: " + p.Run.Workflow), nil
		},
	}}
	n, sl := start(t, []notify.Spec{spec}, map[string]string{"CHAT_URL": rec.srv.URL, "CHAT_KEY": "abc"}, notify.Options{})
	n.Observe(view(1, model.ConclusionFailure))
	if d := rec.next(t); string(d.body) != "failed: ci" || d.header.Get("X-Token") != "Key abc" || d.header.Get("Content-Type") != "text/plain" {
		t.Fatalf("%q %v", d.body, d.header)
	}
	n.Observe(view(2, model.ConclusionFailure))
	wait(t, func() bool { return len(n.Recent()) == 2 })
	if d := n.Recent()[0]; d.Outcome != notify.OutcomeFailed || d.Tries != 0 || !strings.Contains(d.Error, "no field color") || len(sl.d) != 0 {
		t.Fatalf("delivery = %+v, waits %v", d, sl.d)
	}
	for _, h := range []notify.Header{{Name: "Host", Value: "x"}, {Name: "bad name", Value: "x"}, {Name: "X-A", Value: "a\r\nX-B: b"}, {Name: "X-A", Value: "a", Env: "B"}} {
		spec.HTTP = &notify.HTTP{Headers: []notify.Header{h}}
		if err := spec.Validate(); err == nil {
			t.Errorf("header %+v is accepted", h)
		}
	}
}

func TestATestMessageSaysWhatCameOfIt(t *testing.T) {
	t.Parallel()
	good, broken := newRecorder(t), newRecorder(t, http.StatusForbidden)
	n, _ := start(t, []notify.Spec{slack("ops", "A_URL"), slack("dev", "B_URL")}, map[string]string{"A_URL": good.srv.URL, "B_URL": broken.srv.URL + "/secret-path"}, notify.Options{})
	d, err := n.Test(context.Background(), "ops")
	if err != nil || d.Outcome != notify.OutcomeSent || d.Event != notify.EventTest || d.Tries != 1 {
		t.Fatalf("%+v %v", d, err)
	}
	if body := string(good.next(t).body); !strings.Contains(body, "test message") {
		t.Errorf("body = %s", body)
	}
	d, err = n.Test(context.Background(), "dev")
	if err != nil || d.Outcome != notify.OutcomeFailed || d.Status != http.StatusForbidden || strings.Contains(d.Error, "secret-path") {
		t.Fatalf("%+v %v", d, err)
	}
	if _, err := n.Test(context.Background(), "nobody"); !errors.Is(err, notify.ErrNoSink) {
		t.Errorf("err = %v", err)
	}
	if got := n.Recent(); len(got) != 2 || got[0].Sink != "dev" || got[1].Sink != "ops" {
		t.Errorf("recent = %+v", got)
	}
}

func TestReconfigureDuringDeliveriesIsSafe(t *testing.T) {
	t.Parallel()
	rec := newRecorder(t)
	go func() {
		for range rec.got {
		}
	}()
	vars := map[string]string{"A_URL": rec.srv.URL, "B_URL": rec.srv.URL}
	n, _ := start(t, []notify.Spec{slack("a", "A_URL")}, vars, notify.Options{})
	var wg sync.WaitGroup
	for i := range 4 {
		wg.Go(func() {
			for j := range 20 {
				n.Observe(view(int64(i*100+j+1), model.ConclusionFailure))
			}
		})
		wg.Go(func() {
			for j := range 10 {
				specs := []notify.Spec{slack("a", "A_URL"), slack("b", "B_URL")}
				if err := n.Reconfigure(specs[:1+(i+j)%2]); err != nil {
					t.Error(err)
				}
				_ = n.Recent()
			}
		})
	}
	wg.Wait()
}

func wait(t *testing.T, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatal("not reached within 5 s")
}
