package auditstream

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

type collector struct {
	inbox
	*httptest.Server
	t      *testing.T
	before func(w http.ResponseWriter, r *http.Request, n int) bool
	after  func(w http.ResponseWriter, n int) bool
	calls  atomic.Int32
}

func newCollector(t *testing.T, ca *authority) *collector {
	t.Helper()
	c := &collector{t: t}
	c.Server = httptest.NewUnstartedServer(c)
	_, _, pair := ca.issue(t, "collector")
	c.TLS = newServerTLS(pair, nil)
	c.StartTLS()
	t.Cleanup(c.Close)
	return c
}

func (c *collector) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	n := int(c.calls.Add(1))
	body, _ := io.ReadAll(r.Body)
	if c.before != nil && !c.before(w, r, n) {
		return
	}
	var list []Record
	lines := bufio.NewScanner(bytes.NewReader(body))
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		var line struct {
			Time       json.Number `json:"time"`
			Host       string      `json:"host"`
			Source     string      `json:"source"`
			SourceType string      `json:"sourcetype"`
			Event      Record      `json:"event"`
		}
		if err := json.Unmarshal(lines.Bytes(), &line); err != nil || line.Host != "mitoshi.example.org" || line.Source != "mitoshi" || line.SourceType != "mitoshi:audit" || !strings.Contains(string(line.Time), ".") {
			c.t.Errorf("line %q: %v", lines.Text(), err)
		}
		list = append(list, line.Event)
	}
	c.add(list...)
	if c.after != nil {
		c.after(w, n)
	}
}

func collectorSpec(c *collector, ca *authority) Spec {
	return Spec{ID: "siem", Kind: KindHTTPS, Address: c.URL + "/services/collector/event", TokenEnv: "AUDIT_TOKEN", Scheme: "Splunk", CAFile: ca.file, From: FromStart}
}

func TestEveryRowArrivesInOrderOverHTTPS(t *testing.T) {
	t.Parallel()
	ca := newAuthority(t)
	c := newCollector(t, ca)
	c.before = func(_ http.ResponseWriter, r *http.Request, _ int) bool {
		if got := r.Header.Get("Authorization"); got != "Splunk secret-token" || r.URL.Path != "/services/collector/event" || r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("%s with %q", r.URL.Path, got)
		}
		return true
	}
	s, tail := openStore(t, "memory")
	write(t, s, "acme", 0, 250)
	write(t, s, "beta", 0, 30)
	start(t, tail, "secret-token", collectorSpec(c, ca))
	until(t, "everything arrives", func() bool { return len(c.of("acme")) == 250 && len(c.of("beta")) == 30 })
	write(t, s, "acme", 250, 260)
	write(t, s, "gamma", 0, 5)
	until(t, "what is written later arrives too", func() bool { return len(c.of("acme")) == 260 && len(c.of("gamma")) == 5 })
	assertChain(t, "acme", c.of("acme"), 260)
	assertChain(t, "beta", c.of("beta"), 30)
	assertChain(t, "gamma", c.of("gamma"), 5)
}

func TestNothingIsLostWhileTheOtherSideIsDown(t *testing.T) {
	t.Parallel()
	ca := newAuthority(t)
	c := newCollector(t, ca)
	c.before = func(w http.ResponseWriter, _ *http.Request, n int) bool {
		if n%3 == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return false
		}
		return true
	}
	c.after = func(w http.ResponseWriter, n int) bool {
		if n%5 == 0 {
			panic(http.ErrAbortHandler)
		}
		return true
	}
	c.Config.ErrorLog = nil
	s, tail := openStore(t, "file:"+t.TempDir())
	write(t, s, "acme", 0, 420)
	first := start(t, tail, "t", collectorSpec(c, ca))
	until(t, "some arrive", func() bool { return len(c.of("acme")) > 150 })
	write(t, s, "acme", 420, 500)
	until(t, "all arrive", func() bool { return len(distinct(c.of("acme"))) == 500 })
	assertChain(t, "acme", c.of("acme"), 500)
	until(t, "the stream is on time", func() bool {
		list, err := first.Look(t.Context())
		return err == nil && list[0].State == StateOnTime && list[0].Rows == 0 && list[0].LastSent != nil
	})
}

func TestTwoSendersAtOnceLoseNothing(t *testing.T) {
	t.Parallel()
	ca := newAuthority(t)
	c := newCollector(t, ca)
	s, tail := openStore(t, "memory")
	write(t, s, "acme", 0, 300)
	start(t, tail, "t", collectorSpec(c, ca))
	start(t, tail, "t", collectorSpec(c, ca))
	write(t, s, "acme", 300, 700)
	until(t, "all arrive", func() bool { return len(distinct(c.of("acme"))) == 700 })
	assertChain(t, "acme", c.of("acme"), 700)
}

func TestABatchThatIsTooLargeIsHalved(t *testing.T) {
	t.Parallel()
	ca := newAuthority(t)
	c := newCollector(t, ca)
	c.Config.MaxHeaderBytes = 1 << 16
	c.before = func(w http.ResponseWriter, r *http.Request, _ int) bool {
		if r.ContentLength > 8000 {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			return false
		}
		return true
	}
	s, tail := openStore(t, "memory")
	write(t, s, "acme", 0, 120)
	start(t, tail, "t", collectorSpec(c, ca))
	until(t, "all arrive", func() bool { return len(c.of("acme")) == 120 })
	assertChain(t, "acme", c.of("acme"), 120)
}

func TestTheTokenNeverFollowsARedirect(t *testing.T) {
	t.Parallel()
	ca := newAuthority(t)
	other, c := newCollector(t, ca), newCollector(t, ca)
	c.before = func(w http.ResponseWriter, r *http.Request, _ int) bool {
		http.Redirect(w, r, other.URL+"/elsewhere", http.StatusTemporaryRedirect)
		return false
	}
	s, tail := openStore(t, "memory")
	write(t, s, "acme", 0, 3)
	st := start(t, tail, "t", collectorSpec(c, ca))
	until(t, "the stream says that it waits", func() bool {
		list, _ := st.Look(t.Context())
		return len(list) == 1 && list[0].State == StateFailing && strings.Contains(list[0].Error, "HTTP 307")
	})
	if n := other.calls.Load(); n != 0 {
		t.Fatalf("the redirect was followed %d times", n)
	}
}

func TestOnlyATrustedServerGetsRecords(t *testing.T) {
	t.Parallel()
	c := newCollector(t, newAuthority(t))
	s, tail := openStore(t, "memory")
	write(t, s, "acme", 0, 3)
	st := start(t, tail, "t", collectorSpec(c, newAuthority(t)))
	until(t, "the stream says that it waits", func() bool {
		list, _ := st.Look(t.Context())
		return len(list) == 1 && list[0].State == StateFailing && list[0].Rows == 3 && list[0].Seconds > 3000 && strings.Contains(list[0].Error, "certificate")
	})
	if n := c.calls.Load(); n != 0 {
		t.Fatalf("%d requests reached a server that nobody vouches for", n)
	}
}

func TestOTLPCarriesTheChain(t *testing.T) {
	t.Parallel()
	ca := newAuthority(t)
	got := make(chan map[string]any, 4)
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var doc map[string]any
		if err := json.NewDecoder(r.Body).Decode(&doc); err != nil || r.URL.Path != "/v1/logs" || r.Header.Get("Authorization") != "Bearer t" {
			t.Errorf("%s %v", r.URL.Path, err)
		}
		got <- doc
		_, _ = io.WriteString(w, `{"partialSuccess":{"rejectedLogRecords":"1","errorMessage":"too old"}}`)
	}))
	_, _, pair := ca.issue(t, "otel")
	srv.TLS = newServerTLS(pair, nil)
	srv.StartTLS()
	t.Cleanup(srv.Close)
	s, tail := openStore(t, "memory")
	write(t, s, "acme", 0, 2)
	st := start(t, tail, "t", Spec{ID: "otel", Kind: KindOTLP, Address: srv.URL, TokenEnv: "T", CAFile: ca.file, From: FromStart})
	doc := <-got
	at := func(v any, path ...any) any {
		for _, p := range path {
			switch k := p.(type) {
			case string:
				v = v.(map[string]any)[k]
			case int:
				v = v.([]any)[k]
			}
		}
		return v
	}
	record := at(doc, "resourceLogs", 0, "scopeLogs", 0, "logRecords", 1)
	attrs := map[string]any{}
	for _, a := range at(record, "attributes").([]any) {
		attrs[at(a, "key").(string)] = at(a, "value")
	}
	rows, _ := tail.ScanAudit(t.Context(), "acme", 0, false, 5)
	if at(attrs["mitoshi.audit.prev"], "stringValue") != rows[0].Hash || at(attrs["mitoshi.audit.hash"], "stringValue") != rows[1].Hash || at(attrs["mitoshi.audit.seq"], "intValue") != "2" ||
		at(record, "severityText") != "INFO" || at(record, "timeUnixNano") != "1797940801000000000" || at(record, "eventName") != "mitoshi.audit" {
		t.Errorf("record = %v", record)
	}
	until(t, "a refusal for good is counted and not sent again", func() bool {
		var text strings.Builder
		_, _ = st.Look(t.Context())
		st.WriteMetrics(&text)
		return strings.Contains(text.String(), `mitoshi_audit_stream_refused_total{stream="otel"} 1`) && strings.Contains(text.String(), `mitoshi_audit_stream_behind_rows{stream="otel"} 0`)
	})
	if len(got) != 0 {
		t.Error("the refused records were sent again")
	}
}
