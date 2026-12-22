package local

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/store"
)

func TestMain(m *testing.M) {
	if os.Getenv("MITOSHI_LOCAL_HELPER") == "1" {
		os.Exit(helper(os.Args[len(os.Args)-1]))
	}
	os.Exit(m.Run())
}

func helper(cmd string) int {
	verb, arg, _ := strings.Cut(cmd, " ")
	switch verb {
	case "echo":
		fmt.Println(arg)
		return 0
	case "exit":
		n, _ := strconv.Atoi(arg)
		return n
	case "sleep":
		d, _ := time.ParseDuration(arg)
		time.Sleep(d)
		return 0
	}
	return 99
}

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(time.Second)
	return c.t
}

type fakeCollector struct {
	mu sync.Mutex
	n  int
}

func (f *fakeCollector) Collect(now time.Time) model.Sample {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.n++
	return model.Sample{T: now, CPUPct: float64(f.n)}
}

func (f *fakeCollector) Close() error { return nil }

type fakePusher struct {
	mu   sync.Mutex
	refs []model.RunRef
	n    int
}

func (p *fakePusher) Push(_ context.Context, ref model.RunRef, s []model.Sample) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.refs = append(p.refs, ref)
	p.n += len(s)
	return nil
}

func helperDeps(t *testing.T) (Deps, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	st, err := store.Open("memory")
	if err != nil {
		t.Fatal(err)
	}
	clock := &fakeClock{t: time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)}
	var out, errb bytes.Buffer
	return Deps{
		Store: st, Pusher: &fakePusher{}, Collector: &fakeCollector{}, Interval: time.Hour, Now: clock.now,
		Shell: []string{os.Args[0], "-test.run=NONE", "--"}, Env: []string{"MITOSHI_LOCAL_HELPER=1"}, Git: GitInfo{Repo: "local/demo", Branch: "main"},
		Stdout: &out, Stderr: &errb,
	}, &out, &errb
}

func TestExecuteRecordsStepsAndExit(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name        string
		cmds        []string
		wantExit    int
		wantSteps   []model.Conclusion
		wantRun     model.Conclusion
		wantStdout  string
		wantSamples bool
	}{
		{"success", []string{"echo hello", "echo world"}, 0, []model.Conclusion{"success", "success"}, "success", "hello\nworld\n", true},
		{"failure skips the rest", []string{"echo a", "exit 3", "echo never"}, 3, []model.Conclusion{"success", "failure", "skipped"}, "failure", "a\n", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			d, out, _ := helperDeps(t)
			p := Plan{Name: "demo", Dir: t.TempDir()}
			for i, c := range tc.cmds {
				p.Steps = append(p.Steps, StepSpec{Name: fmt.Sprintf("s%d", i), Command: c})
			}
			run, code := Execute(context.Background(), p, d)
			if code != tc.wantExit {
				t.Fatalf("exit = %d, want %d", code, tc.wantExit)
			}
			if run.Provider != Provider || run.Repo != "local/demo" || run.Conclusion != tc.wantRun || run.Status != model.StatusCompleted {
				t.Fatalf("run = %+v", run.RunRef)
			}
			if out.String() != tc.wantStdout {
				t.Fatalf("stdout = %q, want %q", out.String(), tc.wantStdout)
			}
			steps := run.Jobs[0].Steps
			for i, want := range tc.wantSteps {
				if steps[i].Conclusion != want || steps[i].Status != model.StatusCompleted {
					t.Fatalf("step %d = %s/%s, want %s", i, steps[i].Status, steps[i].Conclusion, want)
				}
				if want != model.ConclusionSkipped && !steps[i].CompletedAt.After(*steps[i].StartedAt) {
					t.Fatalf("step %d end not after start", i)
				}
			}
			got, ok, err := d.Store.GetRun(context.Background(), run.RunRef)
			if err != nil || !ok || got.Conclusion != tc.wantRun || len(got.Jobs) != 1 {
				t.Fatalf("stored run = %v %v %v", got.Conclusion, ok, err)
			}
			samples, err := d.Store.Samples(context.Background(), run.RunRef)
			if err != nil || len(samples[run.Jobs[0].ID]) < 2 {
				t.Fatalf("stored samples = %d, err %v", len(samples[run.Jobs[0].ID]), err)
			}
			pusher := d.Pusher.(*fakePusher)
			if pusher.n < 2 || pusher.refs[0] != run.RunRef {
				t.Fatalf("pushed %d samples to %v", pusher.n, pusher.refs)
			}
		})
	}
}

func TestExecuteSkipsUsesSteps(t *testing.T) {
	t.Parallel()
	d, _, errb := helperDeps(t)
	p := Plan{Name: "demo", Dir: t.TempDir(), Steps: []StepSpec{
		{Name: "checkout", SkipReason: "uses: actions/checkout@v4"},
		{Name: "run", Command: "echo ok"},
	}}
	run, code := Execute(context.Background(), p, d)
	if code != 0 || run.Jobs[0].Steps[0].Conclusion != model.ConclusionSkipped || run.Jobs[0].Steps[1].Conclusion != model.ConclusionSuccess {
		t.Fatalf("code %d steps %+v", code, run.Jobs[0].Steps)
	}
	if !strings.Contains(errb.String(), "uses: actions/checkout@v4") {
		t.Fatalf("stderr = %q", errb.String())
	}
}

func TestExecuteArgvStepRunsWithoutShell(t *testing.T) {
	t.Parallel()
	d, out, _ := helperDeps(t)
	p := Plan{Name: "argv", Dir: t.TempDir(), Steps: []StepSpec{{Name: "x", Argv: []string{os.Args[0], "-test.run=NONE", "--", "echo direct"}}}}
	if _, code := Execute(context.Background(), p, d); code != 0 || out.String() != "direct\n" {
		t.Fatalf("code %d out %q", code, out.String())
	}
}

func TestExecuteCommandNotFound(t *testing.T) {
	t.Parallel()
	d, _, _ := helperDeps(t)
	p := Plan{Name: "x", Dir: t.TempDir(), Steps: []StepSpec{{Name: "x", Argv: []string{"/nonexistent/mitoshi-binary"}}}}
	run, code := Execute(context.Background(), p, d)
	if code != exitNotFound || run.Conclusion != model.ConclusionFailure {
		t.Fatalf("code %d conclusion %s", code, run.Conclusion)
	}
}

func TestLoadWorkflowJob(t *testing.T) {
	t.Parallel()
	src, err := os.ReadFile("testdata/workflow.yml")
	if err != nil {
		t.Fatal(err)
	}
	p, err := LoadWorkflowJob(src, "test")
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "Unit tests" || p.Workflow != "CI" || len(p.Steps) != 5 {
		t.Fatalf("plan = %+v", p)
	}
	s := p.Steps
	if s[0].SkipReason != "uses: actions/checkout@v4" {
		t.Fatalf("uses step = %+v", s[0])
	}
	if s[1].Name != "Build" || s[1].Command != "go build ./..." || s[1].Dir != "cmd" || s[1].Shell != "bash" {
		t.Fatalf("build step = %+v", s[1])
	}
	if s[2].Command != "echo \"a: b\"\ngo test ./...\n" || s[2].Env["MODE"] != "fast" || s[2].Env["LEVEL"] != "one-job" || s[2].Name != "echo \"a: b\"" {
		t.Fatalf("multi-line step = %+v", s[2])
	}
	if s[3].SkipReason != "if: runner.os == 'Windows'" || s[4].SkipReason != "" {
		t.Fatalf("conditions = %q %q", s[3].SkipReason, s[4].SkipReason)
	}
	if p.Env["TOKEN"] != "" || len(p.Warnings) == 0 || !strings.Contains(p.Warnings[0], "secrets.TOKEN") {
		t.Fatalf("env %v warnings %v", p.Env, p.Warnings)
	}
}

func TestLoadWorkflowJobSelection(t *testing.T) {
	t.Parallel()
	src, _ := os.ReadFile("testdata/workflow.yml")
	if _, err := LoadWorkflowJob(src, ""); err == nil || !strings.Contains(err.Error(), "lint, test") {
		t.Fatalf("ambiguous job error = %v", err)
	}
	if _, err := LoadWorkflowJob(src, "nope"); err == nil {
		t.Fatal("unknown job accepted")
	}
	p, err := LoadWorkflowJob(src, "lint")
	if err != nil || p.Name != "lint" || p.Steps[0].Command != "golangci-lint run" {
		t.Fatalf("lint = %+v %v", p, err)
	}
}

func TestParseAct(t *testing.T) {
	t.Parallel()
	f, err := os.Open("testdata/act.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	run, err := ParseAct(f, "local/demo")
	if err != nil {
		t.Fatal(err)
	}
	if run.Provider != Provider || run.Conclusion != model.ConclusionFailure || len(run.Jobs) != 2 {
		t.Fatalf("run = %+v", run.RunRef)
	}
	build, lint := run.Jobs[0], run.Jobs[1]
	if build.Name != "build" || build.Conclusion != model.ConclusionSuccess || len(build.Steps) != 3 {
		t.Fatalf("build = %+v", build)
	}
	test := build.Steps[2]
	if test.Name != "go test ./..." || test.Conclusion != model.ConclusionSuccess ||
		test.CompletedAt.Sub(*test.StartedAt) != 4600*time.Millisecond {
		t.Fatalf("test step = %+v", test)
	}
	if lint.Conclusion != model.ConclusionFailure || lint.Steps[0].Conclusion != model.ConclusionFailure {
		t.Fatalf("lint = %+v", lint)
	}
	if got := run.CompletedAt.Sub(*run.StartedAt); got != 9*time.Second {
		t.Fatalf("wall = %s", got)
	}
	if run.ID != time.Date(2026, 12, 18, 10, 0, 1, 0, time.UTC).UnixMilli() {
		t.Fatalf("id = %d", run.ID)
	}
}

func TestParseActRejectsOtherInput(t *testing.T) {
	t.Parallel()
	if _, err := ParseAct(strings.NewReader("hello\n{\"msg\":\"x\"}\n"), "local/x"); err == nil {
		t.Fatal("expected an error for non-act input")
	}
}

func seedRun(t *testing.T, st model.Store, id int64, at time.Time, job string, c model.Conclusion) model.Run {
	t.Helper()
	r := model.Run{
		RunRef: model.RunRef{Provider: Provider, Repo: "local/demo", ID: id, Attempt: 1}, Workflow: job, Status: model.StatusCompleted,
		Conclusion: c, CreatedAt: at, UpdatedAt: at, ObservedAt: at, Jobs: []model.Job{{ID: 1, Name: job}},
	}
	if err := st.PutRun(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestSourceListGetHistory(t *testing.T) {
	t.Parallel()
	st, _ := store.Open("memory")
	base := time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
	seedRun(t, st, 1, base, "go test", model.ConclusionSuccess)
	seedRun(t, st, 2, base.Add(time.Hour), "go test", model.ConclusionFailure)
	seedRun(t, st, 3, base.Add(2*time.Hour), "lint", model.ConclusionSuccess)
	seedRun(t, st, 4, base.Add(3*time.Hour), "go test", model.ConclusionSuccess)
	cur := seedRun(t, st, 5, base.Add(4*time.Hour), "go test", model.ConclusionSuccess)
	src := NewSource(st)
	ctx := context.Background()
	if src.Provider() != "local" {
		t.Fatalf("provider = %s", src.Provider())
	}
	runs, err := src.ListRuns(ctx, "local/demo", model.ListOptions{Limit: 10})
	if err != nil || len(runs) != 5 || runs[0].ID != 5 {
		t.Fatalf("list = %d %v", len(runs), err)
	}
	got, err := src.GetRun(ctx, "local/demo", 3, 0)
	if err != nil || got.Jobs[0].Name != "lint" {
		t.Fatalf("get = %+v %v", got.RunRef, err)
	}
	if _, err := src.GetRun(ctx, "local/demo", 99, 1); err == nil {
		t.Fatal("missing run found")
	}
	hist, err := src.History(ctx, cur, 5)
	if err != nil || len(hist) != 2 || hist[0].ID != 4 || hist[1].ID != 1 {
		t.Fatalf("history = %v %v", ids(hist), err)
	}
	if hist, _ = src.History(ctx, cur, 1); len(hist) != 1 {
		t.Fatalf("limited history = %d", len(hist))
	}
}

func ids(rs []model.Run) []int64 {
	out := make([]int64, 0, len(rs))
	for _, r := range rs {
		out = append(out, r.ID)
	}
	return out
}

func TestSampleSourceReadsStoredSamples(t *testing.T) {
	t.Parallel()
	st, _ := store.Open("memory")
	r := seedRun(t, st, 1, time.Now(), "go test", model.ConclusionSuccess)
	if err := st.PutSamples(context.Background(), r.RunRef, []model.Sample{{JobID: 1, Seq: 0, T: time.Now()}}); err != nil {
		t.Fatal(err)
	}
	got, err := NewSampleSource(st).Samples(context.Background(), r)
	if err != nil || len(got[1]) != 1 {
		t.Fatalf("samples = %v %v", got, err)
	}
	other := r
	other.Provider = "github"
	if got, _ := NewSampleSource(st).Samples(context.Background(), other); got != nil {
		t.Fatalf("other provider returned %v", got)
	}
}

func TestDetectGit(t *testing.T) {
	t.Parallel()
	fake := func(dir string, args ...string) (string, error) {
		switch args[len(args)-1] {
		case "--show-toplevel":
			return "/home/dev/My Project", nil
		case "HEAD":
			if args[len(args)-2] == "--abbrev-ref" {
				return "feat/x", nil
			}
			return "abc123", nil
		}
		return "", fmt.Errorf("unexpected")
	}
	got := detectGit("/home/dev/My Project/sub", fake)
	if got.Repo != "local/my-project" || got.Branch != "feat/x" || got.SHA != "abc123" {
		t.Fatalf("git = %+v", got)
	}
	none := detectGit("/tmp/plain", func(string, ...string) (string, error) { return "", fmt.Errorf("not a repo") })
	if none.Repo != "local/plain" {
		t.Fatalf("fallback = %+v", none)
	}
}

func TestValidateServerAndToken(t *testing.T) {
	t.Parallel()
	for _, ok := range []string{"http://127.0.0.1:7788", "http://localhost:1/", "http://[::1]:9"} {
		if _, err := ValidateServer(ok); err != nil {
			t.Fatalf("%s rejected: %v", ok, err)
		}
	}
	for _, bad := range []string{"http://example.com", "http://10.0.0.5:7788", "ftp://127.0.0.1", "127.0.0.1:7788"} {
		if _, err := ValidateServer(bad); err == nil {
			t.Fatalf("%s accepted", bad)
		}
	}
	env := map[string]string{"XDG_RUNTIME_DIR": "/run/user/1"}
	files := map[string]string{"/run/user/1/mitoshi/ingest-token": "filetoken\n", "/run/user/1/mitoshi/ingest-token-9000": "other\n"}
	read := func(p string) ([]byte, error) {
		if files[p] == "" {
			return nil, os.ErrNotExist
		}
		return []byte(files[p]), nil
	}
	getenv := func(k string) string { return env[k] }
	for server, want := range map[string]string{DefaultServer: "filetoken", "http://localhost:7788": "filetoken", "http://127.0.0.1:9000": "other", "http://127.0.0.1:17788": "", "http://127.0.0.1": ""} {
		if got := ResolveToken("", server, getenv, read); got != want {
			t.Fatalf("file token of %s = %q, want %q", server, got, want)
		}
	}
	if got := ResolveToken("flag", DefaultServer, getenv, read); got != "flag" {
		t.Fatalf("flag token = %q", got)
	}
	env["MITOSHI_INGEST_TOKEN"] = "env"
	if got := ResolveToken("", DefaultServer, getenv, read); got != "env" {
		t.Fatalf("env token = %q", got)
	}
}

func TestBuildPlan(t *testing.T) {
	t.Parallel()
	read := func(string) ([]byte, error) { return nil, os.ErrNotExist }
	p, err := buildPlan(options{command: []string{"go", "test", "./..."}}, "/w", read)
	if err != nil || p.Name != "go test ./..." || len(p.Steps[0].Argv) != 3 {
		t.Fatalf("command plan = %+v %v", p, err)
	}
	p, err = buildPlan(options{name: "ci", steps: stepFlags{"lint=make lint", "make test"}}, "/w", read)
	if err != nil || p.Name != "ci" || p.Steps[0].Name != "lint" || p.Steps[0].Command != "make lint" || p.Steps[1].Name != "make test" {
		t.Fatalf("step plan = %+v %v", p, err)
	}
	if _, err := buildPlan(options{steps: stepFlags{"a=b"}, command: []string{"x"}}, "/w", read); err == nil {
		t.Fatal("step plus command accepted")
	}
	if _, err := buildPlan(options{}, "/w", read); err == nil {
		t.Fatal("empty plan accepted")
	}
}

func TestNormalizeRepo(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"local/MyApp": "local/myapp",
		"Local/MyApp": "local/myapp",
		"local/app":   "local/app",
		"Acme/Repo":   "Acme/Repo",
		"localx/Repo": "localx/Repo",
		"":            "",
	} {
		if got := NormalizeRepo(in); got != want {
			t.Errorf("NormalizeRepo(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDetectGitLowercasesName(t *testing.T) {
	t.Parallel()
	got := detectGit("/tmp/MyApp", func(string, ...string) (string, error) { return "", fmt.Errorf("not a repo") })
	if got.Repo != "local/myapp" {
		t.Fatalf("repo = %q", got.Repo)
	}
}

func TestIngestTokenPathFallsBackToTempDir(t *testing.T) {
	t.Parallel()
	none := func(string) string { return "" }
	want := filepath.Join(os.TempDir(), "mitoshi-7", "ingest-token")
	if got := IngestTokenPath(none, 7, "7788"); got != want {
		t.Fatalf("fallback = %q, want %q", got, want)
	}
	xdg := func(k string) string {
		if k == "XDG_RUNTIME_DIR" {
			return "/run/user/7"
		}
		return ""
	}
	for port, want := range map[string]string{"7788": "ingest-token", "9000": "ingest-token-9000", "788": "ingest-token-788"} {
		if got := IngestTokenPath(xdg, 7, port); got != "/run/user/7/mitoshi/"+want {
			t.Fatalf("port %s = %q", port, got)
		}
	}
}

func TestResolveTokenReadsTempFallback(t *testing.T) {
	t.Parallel()
	none := func(string) string { return "" }
	read := func(p string) ([]byte, error) {
		if p != IngestTokenPath(none, os.Getuid(), "7788") {
			return nil, os.ErrNotExist
		}
		return []byte("fallback\n"), nil
	}
	if got := ResolveToken("", DefaultServer, none, read); got != "fallback" {
		t.Fatalf("token = %q", got)
	}
}

type jobLogReader interface {
	JobLog(ctx context.Context, repo string, jobID int64, completed bool) (model.JobLog, error)
}

func TestSourceJobLogServesMaskedStepOutput(t *testing.T) {
	t.Parallel()
	d, _, _ := helperDeps(t)
	d.Env = append(d.Env, "DEPLOY_TOKEN=s3cr3t-value")
	p := Plan{Name: "demo", Dir: t.TempDir(), Steps: []StepSpec{
		{Name: "build", Command: "echo compiling"},
		{Name: "deploy", Command: "echo pushing s3cr3t-value now"},
	}}
	run, code := Execute(context.Background(), p, d)
	if code != 0 {
		t.Fatalf("exit = %d", code)
	}
	src, ok := NewSource(d.Store).(jobLogReader)
	if !ok {
		t.Fatal("local source does not serve job logs")
	}
	jl, err := src.JobLog(context.Background(), run.Repo, run.Jobs[0].ID, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"##[group]Run build", "compiling", "##[group]Run deploy", "pushing *** now", "##[endgroup]"} {
		if !strings.Contains(jl.Text, want) {
			t.Fatalf("log lacks %q:\n%s", want, jl.Text)
		}
	}
	if strings.Contains(jl.Text, "s3cr3t-value") {
		t.Fatalf("secret leaked into the stored log:\n%s", jl.Text)
	}
	first, _, _ := strings.Cut(jl.Text, "\n")
	if len(first) < len("2026-12-18T09:00:00.0000000Z ##[group]") || first[10] != 'T' || !strings.HasSuffix(first, "##[group]Run build") {
		t.Fatalf("first line = %q", first)
	}
}

func TestSourceJobLogStates(t *testing.T) {
	t.Parallel()
	d, _, _ := helperDeps(t)
	src := NewSource(d.Store).(jobLogReader)
	if _, err := src.JobLog(context.Background(), "local/demo", 42, false); !errors.Is(err, model.ErrLogNotReady) {
		t.Fatalf("running job without log: %v", err)
	}
	if _, err := src.JobLog(context.Background(), "local/demo", 42, true); !errors.Is(err, model.ErrLogGone) {
		t.Fatalf("completed job without log: %v", err)
	}
}

func TestLogSinkKeepsTailWithMarker(t *testing.T) {
	t.Parallel()
	l := newLogSink(nil, 256)
	for i := 0; i < 200; i++ {
		fmt.Fprintf(l, "line %03d\n", i)
	}
	text := l.text()
	if !strings.Contains(text, "##[warning]"+truncatedMarker) || !strings.Contains(text, "line 199") || strings.Contains(text, "line 000") {
		t.Fatalf("tail not kept:\n%s", text)
	}
}
