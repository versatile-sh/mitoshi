package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github/githubtest"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func (c *client) blocks(name, args string) []string {
	c.t.Helper()
	m := c.rpc(fmt.Sprintf(`{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, name, args))
	var out []string
	for _, raw := range m["result"].(map[string]any)["content"].([]any) {
		out = append(out, raw.(map[string]any)["text"].(string))
	}
	return out
}

func TestStdioFindsTheRunThatIsMeant(t *testing.T) {
	c := startGitHub(t, githubtest.Clone(t))
	for args, lookedUp := range map[string]bool{
		`{}`:                                  true,
		`{"url":""}`:                          true,
		`{"url":"#12"}`:                       true,
		`{"url":"o/calc"}`:                    true,
		`{"url":"71"}`:                        false,
		`{"url":"` + githubtest.RunURL + `"}`: false,
		`{"url":"` + githubtest.RunURL + `/attempts/1"}`:            false,
		`{"url":"http://127.0.0.1:7788/run/o/calc/71"}`:             false,
		`{"url":"https://github.com/o/calc/pull/12"}`:               true,
		`{"url":"https://github.com/o/calc/actions/runs/71/job/3"}`: false,
	} {
		got := c.blocks("get_diagnosis", args)
		if !strings.Contains(got[0], githubtest.FailedFor) || !strings.Contains(got[0], `"id":71`) {
			t.Errorf("%s: %s", args, got[0])
			continue
		}
		if len(got) == 2 != lookedUp || lookedUp && !strings.Contains(got[1], githubtest.RunURL) {
			t.Errorf("%s says of the run it took: %q", args, got[1:])
		}
	}
}

func TestARunIsNamedAtTheGitHubThatIsAsked(t *testing.T) {
	t.Parallel()
	const own = "https://github.example.com"
	for api, web := range map[string]string{"": "https://github.com", own + "/api/v3": own} {
		got, _, err := (&githubBackend{apiURL: api}).Locate(t.Context(), "http://127.0.0.1:7788/run/o/calc/71")
		if want := web + "/o/calc/actions/runs/71"; err != nil || got != want {
			t.Errorf("%q: %s, %v, want %s", api, got, err, want)
		}
	}
}

func TestStdioReadsTheFolderForTheRepository(t *testing.T) {
	c := startGitHub(t, githubtest.Clone(t))
	for _, args := range []string{`{}`, `{"workflow":"CI"}`, `{"workflow":"ci.yml"}`, `{"workflow":".github/workflows/ci.yml","repo":"o/calc"}`} {
		out, isErr := c.call(1, "list_runs", args)
		if isErr || out["repo"] != githubtest.Repo || len(out["runs"].([]any)) != 2 {
			t.Errorf("%s: %v", args, out)
		}
	}
	out, isErr := c.call(2, "list_runs", `{"workflow":"release"}`)
	if !isErr || !strings.Contains(fmt.Sprint(out["error"]), `no workflow "release"`) || fmt.Sprint(out["untrusted"]) != "map[names:[CI]]" {
		t.Errorf("a workflow that does not exist: %v", out)
	}
}

func TestStdioSaysWhatIsMissing(t *testing.T) {
	c := startGitHub(t, t.TempDir())
	for _, tc := range []struct{ tool, args, want string }{
		{"get_run", `{}`, "this folder is no git repository; give the address or the number of a run"},
		{"list_runs", `{}`, "give repo as owner/name"},
		{"get_findings", `{"url":"hello"}`, `"hello" names no run`},
		{"get_run", `{"url":"https://github.com/o/secret/actions/runs/1"}`, "GitHub knows no such run or repository"},
		{"get_diagnosis", `{"url":"o/secret#1"}`, "GitHub knows no such run or repository"},
		{"compare_runs", `{"url_a":"o/calc"}`, "url_b"},
	} {
		out, isErr := c.call(1, tc.tool, tc.args)
		if said := fmt.Sprint(out["error"]); !isErr || !strings.Contains(said, tc.want) {
			t.Errorf("%s %s answers %q, want %q", tc.tool, tc.args, said, tc.want)
		}
	}
}

func TestStdioWithoutATokenSaysHowToGetOne(t *testing.T) {
	for _, name := range []string{"MITOSHI_TOKEN", "GH_TOKEN", "GITHUB_TOKEN"} {
		t.Setenv(name, "")
	}
	t.Setenv("PATH", t.TempDir())
	t.Setenv("GH_CONFIG_DIR", t.TempDir())
	out, isErr := start(t, &githubBackend{dir: "."}).call(1, "get_run", `{"url":"`+githubtest.RunURL+`"}`)
	if said := fmt.Sprint(out["error"]); !isErr || !strings.Contains(said, "no GitHub token found") || !strings.Contains(said, "gh auth login") {
		t.Errorf("without a token: %v", out)
	}
}

func TestStdioListsWhatTheFolderMakesOptional(t *testing.T) {
	t.Parallel()
	for _, d := range NewCore(&githubBackend{}, "test").Tools() {
		required := d.InputSchema["required"].([]string)
		if slices.Contains(required, "url") || slices.Contains(required, "repo") {
			t.Errorf("%s requires %v, which the folder answers", d.Name, required)
		}
		raw, _ := json.Marshal(d.InputSchema)
		if d.Name != "compare_runs" && !strings.Contains(string(raw), "folder where this server was started") {
			t.Errorf("%s does not say what happens without a name: %s", d.Name, raw)
		}
	}
	for _, d := range NewCore(newBackend(), "test").Tools() {
		if raw, _ := json.Marshal(d.InputSchema); strings.Contains(string(raw), "folder") {
			t.Errorf("%s speaks of a folder on a server that has none: %s", d.Name, raw)
		}
	}
}

func TestStdioReadsOneRunOnceForSeveralQuestions(t *testing.T) {
	t.Setenv("MITOSHI_TOKEN", "test-token")
	target, err := url.Parse(githubtest.Serve(t).URL)
	if err != nil {
		t.Fatal(err)
	}
	var read atomic.Int32
	proxy := httputil.NewSingleHostReverseProxy(target)
	counted := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/jobs") {
			read.Add(1)
		}
		proxy.ServeHTTP(w, r)
	}))
	t.Cleanup(counted.Close)
	c := start(t, &githubBackend{apiURL: counted.URL, dir: "."})
	ask := func(tools ...string) int32 {
		before := read.Load()
		for _, tool := range tools {
			if out, isErr := c.call(1, tool, `{"url":"`+githubtest.RunURL+`"}`); isErr {
				t.Fatalf("%s: %v", tool, out)
			}
		}
		return read.Load() - before
	}
	if first, rest := ask("get_run"), ask("get_diagnosis", "get_findings", "get_fix_prompt"); first == 0 || rest != 0 {
		t.Errorf("the jobs were read %d times for the first question and %d times for three more", first, rest)
	}
}

func TestARunIsReadAgainWhenItMayHaveChanged(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		status model.Status
		url    string
		after  time.Duration
		want   bool
	}{
		"a run that is over":           {model.StatusCompleted, "a", 50 * time.Second, true},
		"a run that is over, later":    {model.StatusCompleted, "a", 2 * time.Minute, false},
		"a run that goes, in one call": {model.StatusInProgress, "a", time.Second, true},
		"a run that goes, asked again": {model.StatusInProgress, "a", 10 * time.Second, false},
		"another run":                  {model.StatusCompleted, "b", 0, false},
	} {
		synctest.Test(t, func(t *testing.T) {
			var last lastView
			last.keep("a", model.RunView{Run: model.Run{Status: tc.status}})
			time.Sleep(tc.after)
			synctest.Wait()
			if _, got := last.of(tc.url); got != tc.want {
				t.Errorf("%s: %v", name, got)
			}
		})
	}
	synctest.Test(t, func(t *testing.T) {
		var last lastView
		if _, ok := last.of(""); ok {
			t.Error("a run was there before one was read")
		}
		last.keep("a", model.RunView{Run: model.Run{Status: model.StatusInProgress}})
		time.Sleep(2 * time.Second)
		last.keep("a", model.RunView{Run: model.Run{Status: model.StatusCompleted}})
		time.Sleep(30 * time.Second)
		synctest.Wait()
		if v, ok := last.of("a"); !ok || v.Run.Status != model.StatusCompleted {
			t.Error("the end of an older reading took the newer one with it")
		}
	})
}

func TestTheServerSaysWhichToolComesFirst(t *testing.T) {
	t.Parallel()
	word := regexp.MustCompile(`\b(?:get|list|search|compare|analyze)_\w+`)
	for name, b := range map[string]Backend{"stdio": &githubBackend{}, "a server": insightBackend{newBackend()}, "a list only": listOnly{newBackend()}} {
		c := NewCore(b, "test")
		var m struct {
			Result struct {
				Instructions string `json:"instructions"`
			} `json:"result"`
		}
		if err := json.Unmarshal(c.Handle(context.Background(), []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`), nil), &m); err != nil {
			t.Fatal(err)
		}
		said := m.Result.Instructions
		offered := map[string]bool{}
		for _, d := range c.Tools() {
			offered[d.Name] = true
		}
		for _, tool := range word.FindAllString(said, -1) {
			if !offered[tool] {
				t.Errorf("%s: the instructions send an agent to %s, which is not offered", name, tool)
			}
		}
		if !strings.Contains(said, UntrustedNotice) || offered["get_diagnosis"] != strings.Contains(said, "Why a run failed: get_diagnosis") {
			t.Errorf("%s: %s", name, said)
		}
		if _, folder := b.(Locator); folder != strings.Contains(said, "checked out") {
			t.Errorf("%s: the folder is wrong in %s", name, said)
		}
	}
}

func TestTheCommandEndsQuietlyWhenItIsStopped(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		err  error
		code int
		said string
	}{
		{nil, 0, ""},
		{fmt.Errorf("read: %w", context.Canceled), 0, ""},
		{errors.New("broken pipe"), 1, "mitoshi mcp: broken pipe\n"},
	} {
		var out bytes.Buffer
		if code := ended(&out, tc.err); code != tc.code || out.String() != tc.said {
			t.Errorf("%v: exit %d, %q", tc.err, code, out.String())
		}
	}
}
