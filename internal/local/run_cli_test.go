package local

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func runHere(t *testing.T, args ...string) (code int, errs string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "calc")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	for _, name := range []string{"XDG_STATE_HOME", "XDG_RUNTIME_DIR"} {
		t.Setenv(name, t.TempDir())
	}
	t.Setenv("MITOSHI_INGEST_TOKEN", "")
	if err := os.WriteFile("wrong.yml", []byte("jobs:\n  unit:\n    steps:\n      - { run }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, said strings.Builder
	code = Main(t.Context(), args, &out, &said)
	return code, said.String()
}

func TestRunSaysWhereToSeeIt(t *testing.T) {
	const later = `mitoshi: mitoshi serve --open shows it, under Runs, Local\n$`
	for name, tc := range map[string]struct {
		status int
		token  string
		want   string
	}{
		"a dashboard takes it":   {http.StatusOK, "t", `mitoshi: see it at SERVER/run/local/calc/\d+/1\n$`},
		"a dashboard refuses it": {http.StatusUnauthorized, "t", later},
		"no dashboard runs":      {http.StatusOK, "", later},
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(tc.status) }))
			t.Cleanup(srv.Close)
			code, errs := runHere(t, "--server", srv.URL, "--ingest-token", tc.token, "--", os.Args[0], "-test.run=NONE")
			want := strings.ReplaceAll(tc.want, "SERVER", regexp.QuoteMeta(srv.URL))
			if code != 0 || !regexp.MustCompile(want).MatchString(errs) {
				t.Errorf("exit %d, %q, want %s", code, errs, want)
			}
		})
	}
}

func TestAMistakeInAWorkflowNamesItsFileAndLine(t *testing.T) {
	for name, tc := range map[string]struct {
		args []string
		want string
	}{
		"a wrong line": {[]string{"--workflow", "wrong.yml"}, "mitoshi: wrong.yml:4: key \"run\" has no value (expected \":\")\n"},
		"no such file": {[]string{"--workflow", "none.yml"}, "mitoshi: there is no file none.yml in HERE\n"},
	} {
		t.Run(name, func(t *testing.T) {
			code, errs := runHere(t, tc.args...)
			here, err := os.Getwd()
			if err != nil {
				t.Fatal(err)
			}
			if want := strings.ReplaceAll(tc.want, "HERE", here); code != 2 || errs != want {
				t.Errorf("exit %d, %q, want %q", code, errs, want)
			}
		})
	}
}
