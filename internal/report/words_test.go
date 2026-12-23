package report

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/github/githubtest"
)

func analyzeIn(t *testing.T, dir, api string, words ...string) (code int, out, errs string) {
	t.Helper()
	t.Setenv("MITOSHI_TOKEN", "test-token")
	t.Chdir(dir)
	var stdout, stderr strings.Builder
	code = Main(t.Context(), append(words, "--api-url", api), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestAnalyzeTakesWhatAPersonHasAtHand(t *testing.T) {
	const found = "mitoshi analyze: CI of o/calc on main (027eb08), run 71.\n"
	api, clone, elsewhere := githubtest.Serve(t).URL, githubtest.Clone(t), t.TempDir()
	for _, tc := range []struct{ word, dir, says string }{
		{"", clone, found},
		{"#12", clone, found},
		{"71", clone, ""},
		{"o/calc", elsewhere, found},
		{"o/calc#12", elsewhere, found},
		{"https://github.com/o/calc/pull/12", elsewhere, found},
		{"https://github.com/o/calc/actions/runs/71/job/710", elsewhere, ""},
		{"http://127.0.0.1:7788/run/o/calc/71/1", elsewhere, ""},
	} {
		code, out, errs := analyzeIn(t, tc.dir, api, strings.Fields(tc.word)...)
		var doc document
		if err := json.Unmarshal([]byte(out), &doc); code != 0 || err != nil || doc.Run.ID != githubtest.RunID || len(doc.Failures) != 1 {
			t.Errorf("%q: exit %d, %v, run %d, %d failures", tc.word, code, err, doc.Run.ID, len(doc.Failures))
		}
		if errs != tc.says {
			t.Errorf("%q says %q, want %q", tc.word, errs, tc.says)
		}
	}
}

func TestAnalyzeSaysWhereARunOfThisMachineIs(t *testing.T) {
	api := githubtest.Serve(t).URL
	for _, word := range []string{"local/calc", "http://127.0.0.1:7788/run/local/calc/71/1"} {
		code, _, errs := analyzeIn(t, t.TempDir(), api, word)
		if want := "mitoshi analyze: local/calc is a run of this machine, and GitHub does not know it; mitoshi serve --open shows it, under Runs, Local\n"; code != 1 || errs != want {
			t.Errorf("%s: exit %d, %q", word, code, errs)
		}
	}
}

func TestAnalyzeSaysWhatIsWrongWithTheWord(t *testing.T) {
	api, clone, elsewhere := githubtest.Serve(t).URL, githubtest.Clone(t), t.TempDir()
	for _, tc := range []struct {
		words, dir string
		code       int
		says       string
	}{
		{"", elsewhere, 2, "mitoshi analyze: this folder is no git repository; give the address or the number of a run, a pull request (owner/name#12), owner/name for its newest run"},
		{"71", elsewhere, 2, "mitoshi analyze: 71 of which repository?"},
		{"nope", clone, 2, `mitoshi analyze: "nope" names no run; give the address`},
		{"71 70", clone, 2, "mitoshi analyze: it takes one run, and there are 2 words"},
		{"o/secret", clone, 1, "mitoshi analyze: GitHub knows no such run or repository, or this token may not see it."},
		{"https://github.com/o/secret/actions/runs/5", clone, 1, "mitoshi analyze: GitHub knows no such run or repository, or this token may not see it."},
		{"#99", clone, 1, "mitoshi analyze: GitHub knows no such run or repository"},
	} {
		code, out, errs := analyzeIn(t, tc.dir, api, strings.Fields(tc.words)...)
		if code != tc.code || out != "" || !strings.HasPrefix(errs, tc.says) {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", tc.words, code, out, errs)
		}
		if help := strings.Contains(errs, "Run mitoshi analyze --help"); help != (tc.code == 2) {
			t.Errorf("%q: the way to the help belongs to a wrong command only: %q", tc.words, errs)
		}
	}
}

func TestAnalyzeSaysWhichTokenWasRefused(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"message":"Bad credentials"}`)
	}))
	t.Cleanup(srv.Close)
	code, _, errs := analyzeIn(t, t.TempDir(), srv.URL, githubtest.RunURL)
	if code != 1 || !strings.HasPrefix(errs, "mitoshi analyze: GitHub refused the token from MITOSHI_TOKEN (Bad credentials). Set a valid one there, or take MITOSHI_TOKEN away and sign in with gh auth login.") {
		t.Errorf("exit %d, %q", code, errs)
	}
}
