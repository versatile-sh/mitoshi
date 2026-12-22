package support

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

type options struct {
	Listen string   `json:"listen"`
	Store  string   `json:"store"`
	Repos  []string `json:"repos"`
	Key    string   `json:"session_key_env"`
	File   string   `json:"token_file"`
	Mode   string   `json:"mode"`
	AppID  int64    `json:"app_id"`
	Days   int      `json:"days"`
	Quotas map[string]int
	Rules  []rule `json:"rules"`
	hidden string
}

type rule struct {
	Group string `json:"group"`
	Role  string `json:"role"`
}

func bundle(t *testing.T, in Input) (map[string]string, []Check) {
	t.Helper()
	var out bytes.Buffer
	checks, err := Write(context.Background(), &out, in)
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	parts := map[string]string{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		parts[f.Name] = string(body)
	}
	return parts, checks
}

func state(checks []Check, name string) Check {
	i := slices.IndexFunc(checks, func(c Check) bool { return c.Name == name })
	if i < 0 {
		return Check{}
	}
	return checks[i]
}

func TestTheSettingsKeepTheirShapeAndLoseTheirValues(t *testing.T) {
	t.Parallel()
	parts, _ := bundle(t, Input{Config: options{
		Listen: "10.1.2.3:8443", Store: "postgres://mitoshi@db.acme.example/ci", Repos: []string{"acme/shop", "acme/pay"}, Key: "ACME_SESSION_KEY", File: "/etc/acme/token",
		Mode: "ha", AppID: 4711, Days: 30, Quotas: map[string]int{"acme": 3}, Rules: []rule{{Group: "acme-admins", Role: "admin"}}, hidden: "acme",
	}})
	var got map[string]any
	if err := json.Unmarshal([]byte(parts["config.json"]), &got); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]any{
		"listen": "set", "store": "postgres address", "repos": "2 entries", "session_key_env": "a variable", "token_file": "a path", "mode": "ha", "app_id": "set", "days": 30.0, "Quotas": "1 entries",
	} {
		if got[name] != want {
			t.Errorf("%s is %v, want %v", name, got[name], want)
		}
	}
	if r := got["rules"].([]any)[0].(map[string]any); r["group"] != "set" || r["role"] != "admin" {
		t.Errorf("rule %v", r)
	}
	for name, body := range parts {
		if strings.Contains(strings.ToLower(body), "acme") || strings.Contains(body, "4711") || strings.Contains(body, "10.1.2.3") {
			t.Errorf("%s holds a chosen name:\n%s", name, body)
		}
	}
}

func TestEveryChoiceOfTheSettingsIsShown(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("../../deploy/config/server.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var schema any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	var walk func(node any)
	walk = func(node any) {
		switch v := node.(type) {
		case []any:
			for _, x := range v {
				walk(x)
			}
		case map[string]any:
			if list, ok := v["enum"].([]any); ok {
				for _, x := range list {
					if text, ok := x.(string); ok && text != "" && !known[text] {
						t.Errorf("the settings can hold the choice %q, which the bundle would hide", text)
					}
				}
			}
			for _, x := range v {
				walk(x)
			}
		}
	}
	walk(schema)
}

func TestALogLineKeepsWhatIsOursAndLosesTheRest(t *testing.T) {
	t.Parallel()
	c := &collector{names: map[string]bool{"acme": true, "shop": true}}
	for in, want := range map[string]string{
		`{"time":"2099-01-02T03:04:05Z","level":"INFO","msg":"request","route":"GET /api/run/{id}","status":"200","ms":12}`:          `{"level":"INFO","ms":12,"msg":"request","route":"GET /api/run/{id}","status":"200","time":"2099-01-02T03:04:05Z"}`,
		`{"level":"WARN","msg":"retention failed","err":"dial tcp 10.1.2.3:5432: connect: connection refused","repo":"acme/shop"}`:   `{"err":"dial tcp … connect: connection refused","level":"WARN","msg":"retention failed","repo":"…"}`,
		`{"level":"WARN","msg":"sign-in of maria@acme.example refused","sub":"maria","user_id":42,"ok":false}`:                       `{"level":"WARN","msg":"sign-in of … refused","ok":false,"sub":"…","user_id":"…"}`,
		`{"level":"ERROR","msg":"store failed","err":"ERROR: relation \"acme_things\" does not exist (SQLSTATE 42P01)"}`:             `{"err":"ERROR: relation … does not exist (SQLSTATE 42P01)","level":"ERROR","msg":"store failed"}`,
		`{"level":"WARN","msg":"Shop closed","err":"Post \"https://hooks.example/T0/B1/abc?token=xyz\": context deadline exceeded"}`: `{"err":"Post … context deadline exceeded","level":"WARN","msg":"… closed"}`,
		`{"level":"INFO","msg":"request","route":"GET /api/x y","acme":1,"time":"yesterday"}`:                                        `{"level":"INFO","msg":"request","route":"…","time":"…"}`,
	} {
		got, ok := c.line([]byte(in))
		if !ok || string(got) != want {
			t.Errorf("line\n%s\nbecame\n%s\nwant\n%s", in, got, want)
		}
	}
	for _, in := range []string{"2099/01/02 http: TLS handshake error from 10.1.2.3", `{"level":"INFO"}`, `[1]`, "{"} {
		if got, ok := c.line([]byte(in)); ok {
			t.Errorf("%s was kept as %s", in, got)
		}
	}
}

func TestTheLogKeepsItsLastLines(t *testing.T) {
	t.Parallel()
	text := strings.Repeat("{\"msg\":\"old\"}\n", 3*maxLines) + strings.Repeat("{\"msg\":\"new\"}\n", maxLines) + "not json\n" + `{"msg":"` + strings.Repeat("x", 2*maxLineSize) + `"}` + "\n"
	parts, checks := bundle(t, Input{Log: strings.NewReader(text)})
	if n := strings.Count(parts["log.jsonl"], "\n"); n != maxLines || strings.Contains(parts["log.jsonl"], "old") {
		t.Fatalf("%d lines, of which some are old: %v", n, strings.Contains(parts["log.jsonl"], "old"))
	}
	if c := state(checks, "log"); c.State != stateOK || !strings.HasPrefix(c.Found, "5000 lines kept") {
		t.Fatalf("check %+v", c)
	}
}

func TestTheFiguresAboutRepositoriesAreLeftOut(t *testing.T) {
	t.Parallel()
	text, kept, gone := metrics(strings.Join([]string{
		"# HELP mitoshi_x About acme.",
		`mitoshi_http_requests_total{route="GET /api/run/{id}",code="200"} 7`,
		`mitoshi_audit_stream_behind_rows{stream="acme-siem"} 3`,
		`mitoshi_audit_stream_failing{stream="acme-siem"} 1`,
		`mitoshi_ci_runs_total{org="acme",repo="shop",workflow="ci",conclusion="success"} 9`,
		`mitoshi_ci_rate_limit_remaining{identity="acme-app (7) @acme"} 4000`,
		`mitoshi_requests_refused_total{reason="caller_at_once"} 6`,
		`mitoshi_sse_clients 2`,
		`go_info{version="acme"} 1`,
		`mitoshi_odd{kind="acme/shop"} 1`,
	}, "\n"))
	want := `mitoshi_http_requests_total{route="GET /api/run/{id}",code="200"} 7
mitoshi_audit_stream_behind_rows{stream="1"} 3
mitoshi_audit_stream_failing{stream="1"} 1
mitoshi_ci_rate_limit_remaining{identity="2"} 4000
mitoshi_requests_refused_total{reason="caller_at_once"} 6
mitoshi_sse_clients 2
`
	if text != want || kept != 6 || gone != 2 {
		t.Fatalf("%d kept, %d left out:\n%s", kept, gone, text)
	}
}

func TestTheServerIsAskedOnceAndARedirectIsNotFollowed(t *testing.T) {
	t.Parallel()
	const token = "mts_metrics-token-of-the-test"
	stolen := make(chan string, 1)
	other := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { stolen <- r.Header.Get("Authorization") }))
	t.Cleanup(other.Close)
	ready, figures := http.StatusOK, http.StatusOK
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case readyPath:
			w.WriteHeader(ready)
		case metricsPath:
			if r.Header.Get("Authorization") != "Bearer "+token {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			if figures == http.StatusFound {
				http.Redirect(w, r, other.URL, figures)
				return
			}
			_, _ = io.WriteString(w, "mitoshi_sse_clients 2\n")
		}
	}))
	t.Cleanup(s.Close)

	parts, checks := bundle(t, Input{Address: s.URL + "/", Token: token, Environ: []string{"MITOSHI_METRICS_TOKEN=" + token}})
	if parts["metrics.txt"] != "mitoshi_sse_clients 2\n" || state(checks, "server").State != stateOK || !strings.Contains(parts["server.json"], `"path": "/healthz"`) {
		t.Fatalf("checks %+v\n%s", checks, parts["server.json"])
	}
	if _, checks = bundle(t, Input{Address: s.URL}); !strings.Contains(state(checks, "metrics").Found, "answered 401") {
		t.Fatalf("without a token: %+v", checks)
	}
	ready, figures = http.StatusServiceUnavailable, http.StatusFound
	parts, checks = bundle(t, Input{Address: s.URL, Token: token})
	if c := state(checks, "server"); c.State != stateProblem || !strings.Contains(c.Found, "/readyz answered 503") || parts["metrics.txt"] != "" {
		t.Fatalf("checks %+v", checks)
	}
	select {
	case header := <-stolen:
		t.Fatalf("the token followed a redirect to another server: %q", header)
	case <-time.After(50 * time.Millisecond):
	}
	if _, checks = bundle(t, Input{Address: "http://127.0.0.1:1"}); state(checks, "server").State != stateProblem {
		t.Fatalf("a server that does not answer: %+v", checks)
	}
}

func TestASecretInAPartStopsTheBundle(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write := func(name, text string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	key := "-----BEGIN PRIVATE KEY-----\nMIIEvQIBADANBg\n-----END PRIVATE KEY-----\n"
	for name, in := range map[string]Input{
		"a variable the settings name":   {Version: "horse-battery-staple", Config: options{Key: "ACME_THING"}, Environ: []string{"ACME_THING=horse-battery-staple"}},
		"a variable with a telling name": {Version: "horse-battery-staple", Environ: []string{"ACME_PASSWORD=horse-battery-staple"}},
		"a file the settings name":       {Version: "MIIEvQIBADANBg", Config: options{File: write("key.pem", key)}},
		"a password in an address":       {Version: "horse-battery-staple", Config: options{Store: "postgres://u:horse-battery-staple@db/ci"}},
		"a password file of Postgres":    {Version: "horse-battery-staple", Environ: []string{"PGPASSFILE=" + write("pgpass", "db:5432:ci:u:horse-battery-staple\n")}},
		"a value that JSON escapes":      {Version: `horse"battery\staple`, Environ: []string{`ACME_TOKEN=horse"battery\staple`}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var out bytes.Buffer
			_, err := Write(context.Background(), &out, in)
			if !errors.Is(err, ErrSecret) || out.Len() != 0 || strings.Contains(err.Error(), "horse") {
				t.Fatalf("error %v, %d bytes written", err, out.Len())
			}
		})
	}
}

func TestABrokenConfigurationIsExplainedWithoutItsValues(t *testing.T) {
	t.Parallel()
	parts, checks := bundle(t, Input{ConfigErr: errors.New(`config: json: unknown field "acme_password_hunter2"`), Now: time.Unix(4070908800, 0)})
	if c := state(checks, "configuration"); c.State != stateProblem || c.Found != "config: json: unknown field …" {
		t.Fatalf("check %+v", c)
	}
	if parts["config.json"] != "" || !strings.Contains(parts["about.json"], `"created": "2099-01-01T00:00:00Z"`) || !strings.Contains(parts["README.txt"], "configuration    problem") {
		t.Fatalf("parts %v", parts)
	}
}
