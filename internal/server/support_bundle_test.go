package server

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/versatile-sh/mitoshi/internal/server/srvconfig"
	"github.com/versatile-sh/mitoshi/internal/store"
	"github.com/versatile-sh/mitoshi/internal/support"
)

const canary = "zq7canary"

func fill(v reflect.Value, n *int) {
	switch v.Kind() {
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		fill(v.Elem(), n)
	case reflect.String:
		*n++
		v.SetString(fmt.Sprintf("%s%d", canary, *n))
	case reflect.Int, reflect.Int32, reflect.Int64:
		v.SetInt(3)
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		fill(v.Index(0), n)
	case reflect.Map:
		v.Set(reflect.MakeMap(v.Type()))
		key, value := reflect.New(v.Type().Key()).Elem(), reflect.New(v.Type().Elem()).Elem()
		fill(key, n)
		fill(value, n)
		v.SetMapIndex(key, value)
	case reflect.Struct:
		for i := range v.NumField() {
			if v.Type().Field(i).IsExported() {
				fill(v.Field(i), n)
			}
		}
	}
}

func unzip(t *testing.T, raw []byte) map[string]string {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		out[f.Name] = string(body)
	}
	return out
}

func TestNoSettingOfTheServerReachesTheBundle(t *testing.T) {
	t.Parallel()
	var cfg srvconfig.Config
	filled := 0
	fill(reflect.ValueOf(&cfg).Elem(), &filled)
	if filled < 80 {
		t.Fatalf("only %d settings were filled", filled)
	}
	log := fmt.Sprintf(`{"level":"WARN","msg":"%[1]s1 closed","err":"%[1]s2: refused","repo":"%[1]s3"}`+"\n", canary)
	figures := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w, "mitoshi_ci_runs_total{repo=%q} 1\nmitoshi_sse_clients 1\n", canary+"4")
	}))
	t.Cleanup(figures.Close)
	var out bytes.Buffer
	if _, err := support.Write(context.Background(), &out, support.Input{Config: cfg, Log: strings.NewReader(log), Address: figures.URL}); err != nil {
		t.Fatal(err)
	}
	for name, body := range unzip(t, out.Bytes()) {
		if i := strings.Index(body, canary); i >= 0 {
			t.Errorf("%s holds a setting: %q", name, body[max(0, i-60):min(len(body), i+40)])
		}
	}
}

func supportConfig(t *testing.T, storeAddress, listen string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "server.json")
	body, err := json.Marshal(map[string]any{
		"listen": listen, "public_url": "https://ci.acme.example", "store": storeAddress, "repos": []string{"acme/shop"}, "session_key_env": "SUPPORT_TEST_SESSION_KEY",
		"github": map[string]any{"client_id": "Iv1.acme", "client_secret_env": "SUPPORT_TEST_CLIENT_SECRET", "webhook_secret_env": "SUPPORT_TEST_WEBHOOK_SECRET", "app_id": 4711, "installation_id": 4712, "private_key_file": "/nowhere/key.pem"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestTheCommandWritesOneNewPrivateFile(t *testing.T) {
	t.Setenv("SUPPORT_TEST_SESSION_KEY", strings.Repeat("session-key-", 4))
	t.Setenv("SUPPORT_TEST_CLIENT_SECRET", "client-secret-of-the-test")
	t.Setenv("SUPPORT_TEST_WEBHOOK_SECRET", "webhook-secret-of-the-test")
	run := func(args ...string) (int, string, string) {
		var out, errs bytes.Buffer
		code := MainSupportBundle(context.Background(), args, &out, &errs)
		return code, out.String(), errs.String()
	}
	config, file := supportConfig(t, "memory", "127.0.0.1:1"), filepath.Join(t.TempDir(), "bundle.zip")
	code, out, errs := run("--config", config, "--out", file)
	if code != 0 || !strings.Contains(out, "bundle written to "+file) || !strings.Contains(errs, "MITOSHI_METRICS_TOKEN") {
		t.Fatalf("exit %d\n%s\n%s", code, out, errs)
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(file); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v, %v", info.Mode(), err)
	}
	parts := unzip(t, raw)
	for _, name := range []string{"README.txt", "about.json", "config.json", "checks.json"} {
		if parts[name] == "" {
			t.Errorf("%s is missing", name)
		}
		for _, word := range []string{"acme", "4711", "secret-of-the-test", "session-key-session", "/nowhere"} {
			if strings.Contains(parts[name], word) {
				t.Errorf("%s holds %q", name, word)
			}
		}
	}
	if !strings.Contains(parts["checks.json"], `"found": "every one the configuration names could be read"`) {
		t.Errorf("checks:\n%s", parts["checks.json"])
	}
	if code, _, errs = run("--config", config, "--out", file); code != 1 || !strings.Contains(errs, "support-bundle: "+file+" is there already; give --out another name\n") {
		t.Fatalf("a file that exists: exit %d, %s", code, errs)
	}
	if code, out, errs = run("--config", config, "--out", "-"); code != 0 || !strings.HasPrefix(out, "PK") || !strings.Contains(errs, "configuration") {
		t.Fatalf("to the standard output: exit %d, %s", code, errs)
	}
	t.Setenv("SUPPORT_TEST_WEBHOOK_SECRET", "")
	if code, out, errs = run("--config", config, "--out", "-"); code != 0 || !strings.Contains(errs, "secrets        problem") {
		t.Fatalf("a secret that is missing: exit %d, %s", code, errs)
	}
	for want, args := range map[string][]string{
		"it needs --config <file> and --out <file>.": {},
		"it needs --out <file>.":                     {"--config", config},
		"it needs --config <file>.":                  {"--out", file},
		`it takes only flags, and "more" is none.`:   {"--config", config, "--out", file, "more"},
	} {
		if code, _, errs = run(args...); code != 2 || !strings.Contains(errs, want) {
			t.Errorf("%q: exit %d, %s", args, code, errs)
		}
	}
}

func TestTheBundleDescribesTheDatabase(t *testing.T) {
	dsn := freshDatabase(t)
	schema, err := store.ReadSchema()
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	conn, err := pgx.Connect(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	if _, err := conn.Exec(context.Background(), "CREATE TABLE acme_private (id int)"); err != nil {
		t.Fatal(err)
	}
	read := func(in support.Input) (string, string) {
		in.Database, in.Optional, in.Tables = dsn+"&mitoshi_role=mitoshi_app", schema.Optional, schema.Tables
		var out bytes.Buffer
		if _, err := support.Write(context.Background(), &out, in); err != nil {
			t.Fatal(err)
		}
		parts := unzip(t, out.Bytes())
		return parts["database.json"], parts["checks.json"]
	}
	body, checks := read(support.Input{Needed: schema.Needed})
	var d struct {
		Applied int      `json:"migrations_applied"`
		Missing []string `json:"migrations_missing"`
		Newer   int      `json:"migrations_this_version_does_not_know"`
		Other   int      `json:"other_tables"`
		Bypass  bool     `json:"role_ignores_row_security"`
		Tables  []struct {
			Name       string `json:"name"`
			Partitions int    `json:"partitions"`
			RowPolicy  bool   `json:"row_security_forced"`
		} `json:"tables"`
	}
	if err := json.Unmarshal([]byte(body), &d); err != nil {
		t.Fatal(err)
	}
	if d.Applied != len(schema.Needed) || len(d.Missing) != 0 || d.Newer != 0 || d.Other != 1 || d.Bypass || strings.Contains(body, "acme") {
		t.Fatalf("%d of %d migrations, missing %v, newer %d, %d other tables\n%s", d.Applied, len(schema.Needed), d.Missing, d.Newer, d.Other, checks)
	}
	seen := map[string]bool{}
	for _, table := range d.Tables {
		seen[table.Name] = true
		if table.Name == "samples" && (table.Partitions == 0 || !table.RowPolicy) {
			t.Errorf("samples: %+v", table)
		}
	}
	for _, name := range []string{"runs", "samples", "audit", "sessions"} {
		if !seen[name] {
			t.Errorf("the table %s is missing", name)
		}
	}
	if _, checks = read(support.Input{Needed: append(schema.Needed, "9999_later")}); !strings.Contains(checks, "1 migrations are missing") {
		t.Errorf("a database that is behind:\n%s", checks)
	}
	if _, checks = read(support.Input{Needed: schema.Needed[1:]}); !strings.Contains(checks, "a newer version of Mitoshi changed it") {
		t.Errorf("a database that is ahead:\n%s", checks)
	}
}
