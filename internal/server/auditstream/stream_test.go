package auditstream

import (
	"context"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/store"
)

func TestSpecValidate(t *testing.T) {
	t.Parallel()
	ok := Spec{ID: "siem", Kind: KindSyslog, Address: "siem.example.org:6514"}
	web := Spec{ID: "web", Kind: KindHTTPS, Address: "https://collector.example.org/services/collector/event", TokenEnv: "AUDIT_TOKEN"}
	tests := []struct {
		name string
		base Spec
		edit func(*Spec)
		want string
	}{
		{"syslog", ok, func(*Spec) {}, ""},
		{"https", web, func(*Spec) {}, ""},
		{"https with a scheme", web, func(s *Spec) { s.Scheme = "Splunk" }, ""},
		{"otlp on this machine", web, func(s *Spec) { s.Kind, s.Address, s.TokenEnv = KindOTLP, "http://127.0.0.1:4318", "" }, ""},
		{"an id with a space", ok, func(s *Spec) { s.ID = "my siem" }, "id must be"},
		{"another kind", ok, func(s *Spec) { s.Kind = "kafka" }, "kind must be"},
		{"syslog without a port", ok, func(s *Spec) { s.Address = "siem.example.org" }, "host:port"},
		{"syslog with a URL", ok, func(s *Spec) { s.Address = "tls://siem.example.org:6514" }, "host:port"},
		{"syslog with a token", ok, func(s *Spec) { s.TokenEnv = "T" }, "no token"},
		{"plain http", web, func(s *Spec) { s.Address = "http://collector.example.org/" }, "https URL"},
		{"a password in the address", web, func(s *Spec) { s.Address = "https://user:pw@collector.example.org/" }, "without credentials"},
		{"a token in the query", web, func(s *Spec) { s.Address += "?token=x" }, "query"},
		{"https without a token", web, func(s *Spec) { s.TokenEnv = "" }, "needs token_env"},
		{"a scheme with a header", web, func(s *Spec) { s.Scheme = "Bearer x\r\nY: z" }, "one word"},
		{"a certificate without its key", ok, func(s *Spec) { s.CertFile = "a.pem" }, "together"},
		{"another start", ok, func(s *Spec) { s.From = "yesterday" }, "from must be"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s := tc.base
			tc.edit(&s)
			err := s.Validate()
			if (tc.want == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), tc.want)) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
	if err := ValidateAll([]Spec{ok, web, ok}); err == nil || !strings.Contains(err.Error(), "taken") {
		t.Errorf("two streams with one id: %v", err)
	}
	if err := ValidateAll(make([]Spec, MaxStreams+1)); err == nil {
		t.Error("too many streams are accepted")
	}
	if got := web.Target(); got != "collector.example.org" {
		t.Errorf("target = %q", got)
	}
}

func TestANewStreamBeginsNow(t *testing.T) {
	t.Parallel()
	ca := newAuthority(t)
	c := newCollector(t, ca)
	s, tail := openStore(t, "memory")
	write(t, s, "acme", 0, 20)
	spec := collectorSpec(c, ca)
	spec.From = ""
	st := start(t, tail, "t", spec)
	until(t, "the stream began", func() bool {
		list, _ := st.Look(t.Context())
		return len(list) == 1 && list[0].State == StateOnTime
	})
	write(t, s, "acme", 20, 23)
	write(t, s, "beta", 0, 4)
	until(t, "the new rows arrive", func() bool { return len(c.of("acme")) == 3 && len(c.of("beta")) == 4 })
	if got := c.of("acme")[0]; got.Seq != 21 || got.Prev == "" {
		t.Errorf("the first record is %+v", got)
	}
}

func TestMissingRowsAreAnnounced(t *testing.T) {
	t.Parallel()
	ca := newAuthority(t)
	c := newCollector(t, ca)
	var down atomic.Bool
	c.before = func(w http.ResponseWriter, _ *http.Request, _ int) bool {
		if down.Load() {
			w.WriteHeader(http.StatusBadGateway)
		}
		return !down.Load()
	}
	s, tail := openStore(t, "memory")
	write(t, s, "acme", 0, 10)
	st := start(t, tail, "t", collectorSpec(c, ca))
	until(t, "the first rows arrive", func() bool { return len(c.of("acme")) == 10 })
	last := c.of("acme")[9].Hash
	waiting := func(rows int) {
		t.Helper()
		until(t, "the stream says that it waits", func() bool {
			list, _ := st.Look(t.Context())
			return list[0].State == StateFailing && list[0].Rows == rows && list[0].Error == "the other side answered HTTP 502" && list[0].Since != nil
		})
	}
	prune := func(before int) {
		t.Helper()
		if _, err := s.(store.AuditPruner).PruneAudit(t.Context(), noon.Add(time.Duration(before)*time.Second)); err != nil {
			t.Fatal(err)
		}
		tries := c.calls.Load()
		until(t, "the stream reads the rows again", func() bool { return c.calls.Load() > tries+1 })
	}
	down.Store(true)
	write(t, s, "acme", 10, 40)
	waiting(30)
	prune(25)
	down.Store(false)
	until(t, "the rest arrives", func() bool { return len(c.of("acme")) == 26 })
	gap := c.of("acme")[10]
	if gap.Action != GapAction || gap.Prev != last || gap.Seq != 0 || gap.Hash != "" || gap.Detail != "the rows between 10 and 26 are missing" {
		t.Errorf("gap = %+v", gap)
	}
	assertChain(t, "acme", c.of("acme")[11:], 15)

	down.Store(true)
	write(t, s, "acme", 40, 45)
	waiting(5)
	prune(60)
	down.Store(false)
	until(t, "the loss of all the rest is announced", func() bool {
		got := c.of("acme")
		return len(got) == 27 && got[26].Detail == "the rows after 40 up to 45 were removed before they were sent"
	})
	until(t, "both gaps are counted", func() bool {
		var text strings.Builder
		st.WriteMetrics(&text)
		return strings.Contains(text.String(), "mitoshi_audit_stream_gaps_total{stream=\"siem\"} 2")
	})
}

func TestAChainThatStartsAgainIsSentFromItsStart(t *testing.T) {
	t.Parallel()
	ca := newAuthority(t)
	c := newCollector(t, ca)
	s, tail := openStore(t, "memory")
	if _, err := tail.MarkAudit(t.Context(), "siem", stateRow, 0, store.AuditMark{}); err != nil {
		t.Fatal(err)
	}
	if _, err := tail.MarkAudit(t.Context(), "siem", "acme", 0, store.AuditMark{Seq: 900, Hash: "another chain"}); err != nil {
		t.Fatal(err)
	}
	write(t, s, "acme", 0, 6)
	start(t, tail, "t", collectorSpec(c, ca))
	until(t, "all arrive", func() bool { return len(c.of("acme")) == 7 })
	got := c.of("acme")
	if got[0].Action != GapAction || got[0].Prev != "another chain" {
		t.Errorf("the first record is %+v", got[0])
	}
	assertChain(t, "acme", got[1:], 6)
}

func TestAStreamSaysInTheAuditLogThatItBegan(t *testing.T) {
	t.Parallel()
	ca := newAuthority(t)
	c := newCollector(t, ca)
	_, tail := openStore(t, "memory")
	notes := make(chan string, 4)
	for range 2 {
		s, err := New(Options{
			Tail: tail, Specs: []Spec{collectorSpec(c, ca)}, Token: func(string) string { return "t" }, Log: newLog(),
			Note: func(_ context.Context, action, detail string) { notes <- action + " " + detail },
		})
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
		_ = s.Run(ctx)
		cancel()
	}
	if len(notes) != 1 {
		t.Fatalf("%d notes; a restart is no new stream", len(notes))
	}
	if got := <-notes; got != "audit.stream.added stream=siem kind=https target="+strings.TrimPrefix(c.URL, "https://")+" from=start" {
		t.Errorf("note = %q", got)
	}
}
