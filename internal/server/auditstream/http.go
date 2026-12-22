package auditstream

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	otlpPath     = "/v1/logs"
	maxAnswer    = 16 << 10
	maxRetryWait = 5 * time.Minute
)

type answerError struct {
	code  int
	after time.Duration
}

func (e answerError) Error() string { return "the other side answered HTTP " + strconv.Itoa(e.code) }

func (e answerError) tooLarge() bool { return e.code == http.StatusRequestEntityTooLarge }

type refusedError struct{ n int64 }

func (e refusedError) Error() string {
	return fmt.Sprintf("the other side refused %d of the records and asks not to send them again", e.n)
}

type httpSink struct {
	url    string
	scheme string
	token  func() string
	client *http.Client
	kind   string
	encode func([]Record) ([]byte, error)
	read   func([]byte) error
}

func newHTTPSink(s Spec, token func() string, transport http.RoundTripper) *httpSink {
	out := &httpSink{
		url: s.Address, scheme: s.Scheme, token: token, kind: "application/json", encode: collectorBody,
		client: &http.Client{Timeout: sendTimeout, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}
	if out.scheme == "" {
		out.scheme = "Bearer"
	}
	if s.Kind == KindOTLP {
		if !strings.HasSuffix(s.Address, otlpPath) {
			out.url = strings.TrimRight(s.Address, "/") + otlpPath
		}
		out.encode, out.read = otlpBody, otlpAnswer
	}
	return out
}

func (h *httpSink) Send(ctx context.Context, batch []Record) error {
	body, err := h.encode(batch)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.url, bytes.NewReader(body))
	if err != nil {
		return errors.New("the request could not be built")
	}
	req.Header.Set("Content-Type", h.kind)
	req.Header.Set("User-Agent", "mitoshi")
	if t := h.token(); t != "" {
		req.Header.Set("Authorization", h.scheme+" "+t)
	}
	resp, err := h.client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return fmt.Errorf("the request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	answer, _ := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		e := answerError{code: resp.StatusCode}
		if secs, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && secs > 0 {
			e.after = min(time.Duration(secs)*time.Second, maxRetryWait)
		}
		return e
	}
	if h.read != nil {
		return h.read(answer)
	}
	return nil
}

func (h *httpSink) Close() { h.client.CloseIdleConnections() }

func collectorBody(batch []Record) ([]byte, error) {
	var out bytes.Buffer
	for _, r := range batch {
		line, err := json.Marshal(struct {
			Time       json.Number     `json:"time"`
			Host       string          `json:"host,omitempty"`
			Source     string          `json:"source"`
			SourceType string          `json:"sourcetype"`
			Event      json.RawMessage `json:"event"`
		}{json.Number(fmt.Sprintf("%d.%06d", r.T.Unix(), r.T.Nanosecond()/1000)), r.Server, "mitoshi", "mitoshi:audit", r.text()})
		if err != nil {
			return nil, err
		}
		out.Write(line)
		out.WriteByte('\n')
	}
	return out.Bytes(), nil
}

type otlpValue struct {
	String *string `json:"stringValue,omitempty"`
	Int    string  `json:"intValue,omitempty"`
}

type otlpAttr struct {
	Key   string    `json:"key"`
	Value otlpValue `json:"value"`
}

type otlpRecord struct {
	Time     string     `json:"timeUnixNano"`
	Observed string     `json:"observedTimeUnixNano"`
	Severity int        `json:"severityNumber"`
	Level    string     `json:"severityText"`
	Event    string     `json:"eventName"`
	Body     otlpValue  `json:"body"`
	Attrs    []otlpAttr `json:"attributes"`
}

func textAttrs(pairs ...string) []otlpAttr {
	var out []otlpAttr
	for i := 0; i+1 < len(pairs); i += 2 {
		if v := pairs[i+1]; v != "" {
			out = append(out, otlpAttr{pairs[i], otlpValue{String: &v}})
		}
	}
	return out
}

func otlpBody(batch []Record) ([]byte, error) {
	now := strconv.FormatInt(time.Now().UnixNano(), 10)
	list := make([]otlpRecord, 0, len(batch))
	server := ""
	for _, r := range batch {
		body, severity, level := string(r.text()), 9, "INFO"
		if r.refused() {
			severity, level = 13, "WARN"
		}
		attrs := textAttrs("mitoshi.audit.tenant", r.Tenant, "mitoshi.audit.actor", r.Actor, "mitoshi.audit.action", r.Action, "mitoshi.audit.target", r.Target,
			"mitoshi.audit.decision", r.Decision, "mitoshi.audit.prev", r.Prev, "mitoshi.audit.hash", r.Hash)
		if r.Seq > 0 {
			attrs = append(attrs, otlpAttr{"mitoshi.audit.seq", otlpValue{Int: strconv.FormatInt(r.Seq, 10)}})
		}
		server = r.Server
		list = append(list, otlpRecord{
			Time: strconv.FormatInt(r.T.UnixNano(), 10), Observed: now, Severity: severity, Level: level, Event: "mitoshi.audit", Body: otlpValue{String: &body}, Attrs: attrs,
		})
	}
	return json.Marshal(map[string]any{"resourceLogs": []any{map[string]any{
		"resource":  map[string]any{"attributes": textAttrs("service.name", "mitoshi", "server.address", server)},
		"scopeLogs": []any{map[string]any{"scope": map[string]any{"name": "mitoshi.audit"}, "logRecords": list}},
	}}})
}

func otlpAnswer(body []byte) error {
	var doc struct {
		Partial struct {
			Rejected json.Number `json:"rejectedLogRecords"`
		} `json:"partialSuccess"`
	}
	if json.Unmarshal(body, &doc) != nil {
		return nil
	}
	if n, err := doc.Partial.Rejected.Int64(); err == nil && n > 0 {
		return refusedError{n}
	}
	return nil
}
