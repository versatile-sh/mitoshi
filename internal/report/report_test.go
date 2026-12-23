package report

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type fakeViewer struct {
	view model.RunView
	err  error
}

func (f fakeViewer) RunView(context.Context, string, int64, int) (model.RunView, error) {
	return f.view, f.err
}

type call struct{ method, path, body string }

type fakeAPI struct {
	pulls    string
	comments map[string]string
	user     string
	calls    []call
}

func (f *fakeAPI) GetJSON(_ context.Context, path string, v any) error {
	raw := "[]"
	switch {
	case path == "/user":
		if f.user == "" {
			return errors.New("forbidden")
		}
		raw = f.user
	case strings.Contains(path, "/pulls"):
		raw = f.pulls
	case strings.Contains(path, "/comments"):
		if r, ok := f.comments[path]; ok {
			raw = r
		}
	}
	return json.Unmarshal([]byte(raw), v)
}

func (f *fakeAPI) Send(_ context.Context, method, path string, body, _ any) error {
	b, _ := json.Marshal(body)
	f.calls = append(f.calls, call{method, path, string(b)})
	return nil
}

func TestExecuteJSONIsIndentedAndStable(t *testing.T) {
	t.Parallel()
	v := fakeViewer{view: syntheticView()}
	var a, b bytes.Buffer
	for _, out := range []*bytes.Buffer{&a, &b} {
		if err := execute(context.Background(), options{format: "json"}, "o/r", 1, 1, v, nil, "", out); err != nil {
			t.Fatal(err)
		}
	}
	if a.String() != b.String() {
		t.Fatal("output differs between runs")
	}
	if !strings.HasPrefix(a.String(), "{\n  \"schema\"") {
		t.Fatalf("not indented by 2: %q", a.String()[:30])
	}
	var got model.Analysis
	if err := json.Unmarshal(a.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Findings) != 1 {
		t.Fatalf("findings = %d", len(got.Findings))
	}
}

func TestExecuteEmptyAnalysisUsesArrays(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	if err := execute(context.Background(), options{format: "json"}, "o/r", 1, 1, fakeViewer{}, nil, "", &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"findings": []`, `"sources": []`, `"skipped": []`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %s in %s", want, out.String())
		}
	}
}

func TestExecuteMarkdownFormat(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	if err := execute(context.Background(), options{format: "md"}, "o/r", 1, 1, fakeViewer{view: syntheticView()}, nil, "", &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != Markdown(syntheticView()) {
		t.Fatal("md output is not Markdown(view)")
	}
}

func TestExecuteViewError(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	err := execute(context.Background(), options{format: "json"}, "o/r", 1, 1, fakeViewer{err: boom}, nil, "", &bytes.Buffer{})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
}

func TestExecuteFailOn(t *testing.T) {
	t.Parallel()
	cases := []struct {
		failOn  string
		wantErr bool
	}{
		{"", false},
		{"critical", false},
		{"high", true},
		{"medium", true},
		{"info", true},
	}
	for _, tc := range cases {
		t.Run(tc.failOn, func(t *testing.T) {
			t.Parallel()
			err := execute(context.Background(), options{format: "json", failOn: tc.failOn}, "o/r", 1, 1, fakeViewer{view: syntheticView()}, nil, "", &bytes.Buffer{})
			if got := errors.Is(err, errThreshold); got != tc.wantErr {
				t.Fatalf("err = %v, want threshold %v", err, tc.wantErr)
			}
		})
	}
}

func TestExecuteSummaryAppends(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "summary.md")
	if err := os.WriteFile(path, []byte("existing\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := execute(context.Background(), options{format: "json", summary: true}, "o/r", 1, 1, fakeViewer{view: syntheticView()}, nil, path, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	if !strings.HasPrefix(string(got), "existing\n### **CI**") {
		t.Fatalf("summary = %q", got)
	}
}

func TestExecuteSummaryNeedsPath(t *testing.T) {
	t.Parallel()
	err := execute(context.Background(), options{format: "json", summary: true}, "o/r", 1, 1, fakeViewer{view: syntheticView()}, nil, "", &bytes.Buffer{})
	if err == nil {
		t.Fatal("want error without GITHUB_STEP_SUMMARY")
	}
}

func TestCommentCreatesWhenAbsent(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{pulls: `[{"number":7}]`}
	if err := upsertComments(context.Background(), api, "o/r", model.Run{SHA: "abc123"}, "body", nil); err != nil {
		t.Fatal(err)
	}
	if len(api.calls) != 1 {
		t.Fatalf("calls = %v", api.calls)
	}
	c := api.calls[0]
	if c.method != "POST" || c.path != "/repos/o/r/issues/7/comments" {
		t.Fatalf("call = %+v", c)
	}
	var b map[string]string
	_ = json.Unmarshal([]byte(c.body), &b)
	if b["body"] != Marker+"\nbody" {
		t.Fatalf("body = %q", b["body"])
	}
}

func TestCommentEditsExisting(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{
		pulls: `[{"number":7}]`,
		comments: map[string]string{
			"/repos/o/r/issues/7/comments?per_page=100&page=1": fmt.Sprintf(`[{"id":1,"body":"hi"},{"id":42,"body":%q,"user":{"login":"github-actions[bot]","type":"Bot"}}]`, Marker+"\nold"),
		},
	}
	if err := upsertComments(context.Background(), api, "o/r", model.Run{SHA: "abc123"}, "new", nil); err != nil {
		t.Fatal(err)
	}
	if len(api.calls) != 1 || api.calls[0].method != "PATCH" || api.calls[0].path != "/repos/o/r/issues/comments/42" {
		t.Fatalf("calls = %+v", api.calls)
	}
}

func TestCommentNoPullRequests(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{pulls: `[]`}
	if err := upsertComments(context.Background(), api, "o/r", model.Run{SHA: "abc123"}, "x", nil); err != nil {
		t.Fatal(err)
	}
	if len(api.calls) != 0 {
		t.Fatalf("calls = %+v", api.calls)
	}
}

func TestMainRejectsBadInput(t *testing.T) {
	t.Parallel()
	cases := [][]string{
		{"--format", "xml", "https://github.com/o/r/actions/runs/1"},
		{"https://github.com/o/r/actions/runs/1", "--fail-on", "urgent"},
		{"https://github.com/o/r/actions/runs/1", "extra"},
	}
	for _, args := range cases {
		var out, errb bytes.Buffer
		if code := Main(context.Background(), args, &out, &errb); code != 2 {
			t.Errorf("Main(%v) = %d, want 2", args, code)
		}
	}
}

func TestHasAtLeast(t *testing.T) {
	t.Parallel()
	fs := []model.Finding{{Severity: model.SeverityLow}, {Severity: "weird"}}
	if hasAtLeast(fs, model.SeverityMedium) {
		t.Error("low must not meet medium")
	}
	if !hasAtLeast(fs, model.SeverityLow) {
		t.Error("low must meet low")
	}
}

type countNotifier struct{ sent int }

func (c *countNotifier) Send(context.Context, model.RunView) { c.sent++ }

func TestExecuteSendsTheRunToNotifierOnce(t *testing.T) {
	t.Parallel()
	c := &countNotifier{}
	if err := execute(context.Background(), options{format: "json", notify: telling{on: true, by: c}}, "o/r", 1, 1, fakeViewer{view: syntheticView()}, nil, "", &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if c.sent != 1 {
		t.Fatalf("notifier sends = %d, want 1", c.sent)
	}
}

func TestCommentIgnoresAMarkerFromAnotherAuthor(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{
		pulls: `[{"number":7}]`,
		user:  `{"login":"mitoshi-bot"}`,
		comments: map[string]string{
			"/repos/o/r/issues/7/comments?per_page=100&page=1": fmt.Sprintf(`[{"id":1,"body":%q,"user":{"login":"mallory","type":"User"}},{"id":2,"body":%q,"user":{"login":"mitoshi-bot","type":"Bot"}}]`, Marker+"\nspoof", Marker+"\nold"),
		},
	}
	if err := upsertComments(context.Background(), api, "o/r", model.Run{SHA: "abc123"}, "new", nil); err != nil {
		t.Fatal(err)
	}
	if len(api.calls) != 1 || api.calls[0].path != "/repos/o/r/issues/comments/2" {
		t.Fatalf("calls = %+v", api.calls)
	}
}

func TestCommentPostsWhenOnlyAUserOwnsTheMarker(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{
		pulls: `[{"number":7}]`,
		comments: map[string]string{
			"/repos/o/r/issues/7/comments?per_page=100&page=1": fmt.Sprintf(`[{"id":1,"body":%q,"user":{"login":"mallory","type":"User"}}]`, Marker+"\nspoof"),
		},
	}
	if err := upsertComments(context.Background(), api, "o/r", model.Run{SHA: "abc123"}, "new", nil); err != nil {
		t.Fatal(err)
	}
	if len(api.calls) != 1 || api.calls[0].method != "POST" {
		t.Fatalf("calls = %+v", api.calls)
	}
}

func TestCommentBodyIsCapped(t *testing.T) {
	t.Parallel()
	got := capBody(Marker + "\n" + strings.Repeat("row é\n", 30000))
	if len(got) > maxCommentBytes || !utf8.ValidString(got) || !strings.HasSuffix(got, truncationNote) {
		t.Fatalf("len=%d valid=%v", len(got), utf8.ValidString(got))
	}
	if small := Marker + "\nok"; capBody(small) != small {
		t.Fatal("a small body changed")
	}
}

func TestMarkdownCapsTheFindingsTable(t *testing.T) {
	t.Parallel()
	v := syntheticView()
	v.Analysis.Findings = nil
	for i := 0; i < maxFindingRows+10; i++ {
		sev := model.SeverityLow
		if i == maxFindingRows+9 {
			sev = model.SeverityCritical
		}
		v.Analysis.Findings = append(v.Analysis.Findings, model.Finding{Severity: sev, Detector: fmt.Sprintf("d%d", i)})
	}
	md := Markdown(v)
	if !strings.Contains(md, "And 10 more of the least severe.") || !strings.Contains(md, fmt.Sprintf("d%d", maxFindingRows+9)) {
		t.Fatal("the table must keep the highest severity and report the rest")
	}
	if rows := strings.Count(md, "\n| low |"); rows != maxFindingRows-1 {
		t.Fatalf("low rows = %d", rows)
	}
}

func TestExitCodeSeparatesThresholdFromFailure(t *testing.T) {
	t.Parallel()
	if exitCode(fmt.Errorf("x: %w", errThreshold)) != exitThreshold || exitCode(errors.New("boom")) != exitFailure {
		t.Fatal("exit codes mixed up")
	}
	var out, errb bytes.Buffer
	if code := Main(context.Background(), []string{"-h"}, &out, &errb); code != 0 {
		t.Fatalf("-h = %d", code)
	}
}
