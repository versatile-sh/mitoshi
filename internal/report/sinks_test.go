package report

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/cli"
	"github.com/versatile-sh/mitoshi/internal/github/githubtest"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/notify"
)

func TestOnlyAJobOrTheFlagTellsTheSinks(t *testing.T) {
	for name, tc := range map[string]struct {
		runner, address string
		args            []string
		told, code      int
		says            string
	}{
		"a job of GitHub Actions":                 {runner: "true", told: 1},
		"a job that wants quiet":                  {runner: "true", args: []string{"--notify=false"}},
		"typed by hand":                           {},
		"typed by hand, with the flag":            {args: []string{"--notify"}, told: 1},
		"typed by hand, the address is unknown":   {address: "none"},
		"a job that has no address, as of a fork": {runner: "true", address: "none", says: "mitoshi.yaml:2: sink generic-1: environment variable TEAM_CHAT_URL is empty, so it is not told of this run."},
		"told to, and the address is unknown":     {address: "none", args: []string{"--notify"}, code: 2, says: "mitoshi.yaml:2: sink generic-1: environment variable TEAM_CHAT_URL is empty"},
		"a word that is neither true nor false":   {args: []string{"--notify=maybe"}, code: 2, says: "say true or false"},
		"a team server tells its own":             {args: []string{"--notify", "--server", "https://ci.example"}, code: 2, says: "a team server tells its own destinations"},
	} {
		t.Run(name, func(t *testing.T) {
			var told atomic.Int32
			sink := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { told.Add(1) }))
			t.Cleanup(sink.Close)
			t.Setenv("GITHUB_ACTIONS", tc.runner)
			t.Setenv("TEAM_CHAT_URL", sink.URL)
			if tc.address == "none" {
				t.Setenv("TEAM_CHAT_URL", "")
			}
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "mitoshi.yaml"), []byte("sinks:\n  - { type: generic, url_env: TEAM_CHAT_URL }\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			code, out, errs := analyzeIn(t, dir, githubtest.Serve(t).URL, append([]string{githubtest.RunURL}, tc.args...)...)
			if code != tc.code || int(told.Load()) != tc.told || (out == "") != (code != 0) || (errs == "") != (tc.says == "") || !strings.Contains(errs, tc.says) {
				t.Errorf("exit %d, want %d; %d messages, want %d; stderr %q, want %q", code, tc.code, told.Load(), tc.told, errs, tc.says)
			}
		})
	}
}

func TestAnAlertIsClosedByTheNextRunThatPasses(t *testing.T) {
	const red, green = githubtest.RunURL, "https://github.com/o/calc/actions/runs/70"
	for name, tc := range map[string]struct {
		runner    string
		runs, did []string
	}{
		"a red run, then a green one": {"true", []string{red, green}, []string{"trigger", "resolve"}},
		"a green run alone":           {"true", []string{green}, []string{"resolve"}},
		"typed by hand":               {"", []string{red, green}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			var did []string
			tool := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				var sent struct {
					Action string `json:"event_action"`
					Key    string `json:"dedup_key"`
				}
				if err := json.NewDecoder(r.Body).Decode(&sent); err != nil || sent.Key != "mitoshi:o/calc:CI:failure" {
					t.Errorf("key %q, %v", sent.Key, err)
				}
				did = append(did, sent.Action)
			}))
			t.Setenv("GITHUB_ACTIONS", tc.runner)
			t.Setenv("PAGER_URL", tool.URL)
			t.Setenv("PAGER_KEY", "route")
			dir, api := t.TempDir(), githubtest.Serve(t).URL
			if err := os.WriteFile(filepath.Join(dir, "mitoshi.yaml"), []byte("sinks:\n  - { type: pagerduty, url_env: PAGER_URL, routing_key_env: PAGER_KEY }\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			for _, run := range tc.runs {
				if code, _, errs := analyzeIn(t, dir, api, run, "--config", "mitoshi.yaml"); code != 0 || errs != "" {
					t.Fatalf("exit %d, %q", code, errs)
				}
			}
			tool.Close()
			if !slices.Equal(did, tc.did) {
				t.Errorf("the tool was told %q, want %q", did, tc.did)
			}
		})
	}
}

func TestAPersonHearsThatNobodyWasTold(t *testing.T) {
	t.Parallel()
	here, elsewhere := notify.Spec{Type: notify.TypeSlack, URLEnv: "A"}, notify.Spec{Type: notify.TypeSlack, URLEnv: "B", Repos: []string{"other/one"}}
	incident := notify.Spec{Type: notify.TypePagerDuty, RoutingKeyEnv: "C"}
	regression := notify.Spec{Type: notify.TypeSlack, URLEnv: "D", On: []string{notify.EventRegression}}
	findings := notify.Spec{Type: notify.TypeSlack, URLEnv: "E", On: []string{"finding:info"}}
	terminal := cli.Screen{Terminal: true, Width: 80}
	const goesOn = "the run has not ended, so the destinations were not told how it ended. Analyze it again when it has, for example in a workflow that starts with workflow_run."
	ended := syntheticView().Run
	passed, open := ended, ended
	passed.Conclusion = model.ConclusionSuccess
	open.Status, open.Conclusion = model.StatusInProgress, ""
	for name, tc := range map[string]struct {
		screen cli.Screen
		format string
		notify telling
		want   string
		run    model.Run
	}{
		"two sinks":                {terminal, formatText, telling{sinks: []notify.Spec{here, incident, elsewhere, regression}}, "2 destinations are set up for this run and were not told. Add --notify to tell them.", ended},
		"one sink":                 {terminal, formatMD, telling{sinks: []notify.Spec{elsewhere, here}}, "1 destination is set up for this run and was not told. Add --notify to tell it.", ended},
		"none for this run":        {terminal, formatText, telling{sinks: []notify.Spec{elsewhere, regression}}, "", ended},
		"none for it, and told to": {terminal, formatText, telling{on: true, asked: true, sinks: []notify.Spec{elsewhere}}, "no destination is set up for this run, so nobody was told.", ended},
		"told to":                  {terminal, formatText, telling{on: true, asked: true, sinks: []notify.Spec{here}}, "", ended},
		"told not to":              {terminal, formatText, telling{asked: true, sinks: []notify.Spec{here}}, "", ended},
		"data for a program":       {terminal, formatJSON, telling{sinks: []notify.Spec{here}}, "", ended},
		"a pipe":                   {cli.Screen{Width: 80}, formatText, telling{sinks: []notify.Spec{here}}, "", ended},
		"it passed":                {terminal, formatText, telling{sinks: []notify.Spec{here, incident}}, "1 destination is set up for this run and was not told. Add --notify to tell it.", passed},
		"it goes on":               {terminal, formatText, telling{sinks: []notify.Spec{here}}, "", open},
		"it goes on, and told to":  {terminal, formatText, telling{on: true, asked: true, sinks: []notify.Spec{here}}, goesOn, open},
		"a job inside its own run": {cli.Screen{Width: 80}, formatJSON, telling{on: true, sinks: []notify.Spec{incident}}, goesOn, open},
		"a sink for findings only": {cli.Screen{Width: 80}, formatJSON, telling{on: true, sinks: []notify.Spec{findings}}, "", open},
	} {
		var said strings.Builder
		o := options{format: tc.format, screen: tc.screen, notify: tc.notify, say: func(text string) { said.WriteString(text) }}
		v := syntheticView()
		v.Run = tc.run
		if err := execute(t.Context(), o, "o/r", 1, 1, fakeViewer{view: v}, nil, "", io.Discard); err != nil {
			t.Fatal(err)
		}
		if said.String() != tc.want {
			t.Errorf("%s: %q, want %q", name, said.String(), tc.want)
		}
	}
}
