package local

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cli"
	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/store"
)

type stepFlags []string

func (s *stepFlags) String() string     { return strings.Join(*s, "; ") }
func (s *stepFlags) Set(v string) error { *s = append(*s, v); return nil }

type options struct {
	name     string
	steps    stepFlags
	workflow string
	job      string
	store    string
	server   string
	token    string
	fromAct  string
	interval time.Duration
	command  []string
}

// StateDir returns $XDG_STATE_HOME/mitoshi, or ~/.local/state/mitoshi.
func StateDir(getenv func(string) string, home func() (string, error)) string {
	if d := getenv("XDG_STATE_HOME"); d != "" {
		return filepath.Join(d, "mitoshi")
	}
	h, err := home()
	if err != nil {
		return filepath.Join(os.TempDir(), "mitoshi")
	}
	return filepath.Join(h, ".local", "state", "mitoshi")
}

func parseOptions(args []string, stdout, stderr io.Writer) (o options, code int, ok bool) {
	fs := cli.New("run", "[-- <command>...]", "Runs commands or a job of a workflow on this machine and records them like a run of GitHub Actions.").
		Example("mitoshi run -- go test ./...", "one command").
		Example(`mitoshi run --step lint="make lint" --step test="make test"`, "two steps of one job").
		Example("mitoshi run --workflow .github/workflows/ci.yml --job unit", "the run: steps of a job of a workflow").First("step", "workflow", "job").Leading()
	fs.StringVar(&o.name, "name", "", "`name` of the job in the dashboard")
	fs.Var(&o.steps, "step", "one step as `name=command`; repeatable")
	fs.StringVar(&o.workflow, "workflow", "", "run the run: steps of this GitHub workflow `file`")
	fs.StringVar(&o.job, "job", "", "the `id` of the job inside --workflow")
	fs.StringVar(&o.store, "store", "", "store `DSN` (default file:$XDG_STATE_HOME/mitoshi)")
	fs.StringVar(&o.server, "server", "", "`URL` of the local server that shows the run live (default "+DefaultServer+")")
	fs.StringVar(&o.token, "ingest-token", "", "ingest `token` of that server (default: the one it left in its token file)")
	fs.StringVar(&o.fromAct, "from-act", "", "record the output of act --json from this `file`, or from - for stdin")
	fs.DurationVar(&o.interval, "interval", defaultInterval, "time between two samples of the machine")
	if o.command, code, ok = fs.Read(args, stdout, stderr); !ok {
		return o, code, false
	}
	o.interval = max(o.interval, 250*time.Millisecond)
	return o, 0, true
}

func parseStep(v string) StepSpec {
	name, cmd, ok := strings.Cut(v, "=")
	if !ok || strings.TrimSpace(name) == "" {
		return StepSpec{Name: strings.TrimSpace(v), Command: v}
	}
	return StepSpec{Name: strings.TrimSpace(name), Command: cmd}
}

func inFile(name string, err error) error {
	if at, ok := errors.AsType[*config.Error](err); ok {
		at.File = name
		return at
	}
	return fmt.Errorf("%s: %w", name, err)
}

func buildPlan(o options, dir string, readFile func(string) ([]byte, error)) (Plan, error) {
	switch {
	case o.job != "" && o.workflow == "":
		return Plan{}, errors.New("--job is a job of a workflow, so it needs the file: --workflow " + fileOf(o.job, dir))
	case o.workflow != "":
		if len(o.steps) > 0 || len(o.command) > 0 {
			return Plan{}, errors.New("--workflow cannot be combined with --step or a trailing command")
		}
		src, err := readFile(o.workflow)
		if err != nil {
			return Plan{}, cli.Unread(o.workflow, err, workflows(dir)...)
		}
		p, err := LoadWorkflowJob(src, o.job)
		if err != nil {
			return Plan{}, inFile(o.workflow, err)
		}
		if o.name != "" {
			p.Name = o.name
		}
		p.Dir = dir
		return p, nil
	case len(o.steps) > 0 && len(o.command) > 0:
		return Plan{}, errors.New("use --step or a trailing command, not both")
	case len(o.steps) > 0:
		p := Plan{Name: o.name, Dir: dir}
		for _, s := range o.steps {
			p.Steps = append(p.Steps, parseStep(s))
		}
		if p.Name == "" {
			p.Name = p.Steps[0].Name
		}
		return p, nil
	case len(o.command) > 0:
		text := strings.Join(o.command, " ")
		return Plan{Name: firstNonEmpty(o.name, text), Dir: dir, Steps: []StepSpec{{Name: text, Argv: o.command}}}, nil
	}
	return Plan{}, errors.New("nothing to run: write a command behind --, as in mitoshi run -- go test ./..., or give --step, --workflow or --from-act")
}

func workflows(dir string) []string {
	var files []string
	for _, end := range []string{"*.yml", "*.yaml"} {
		found, _ := filepath.Glob(filepath.Join(dir, ".github", "workflows", end))
		files = append(files, found...)
	}
	for i, file := range files {
		if short, err := filepath.Rel(dir, file); err == nil {
			files[i] = short
		}
	}
	return files
}

func fileOf(job, dir string) string {
	for _, file := range workflows(dir) {
		src, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			continue
		}
		if _, err := LoadWorkflowJob(src, job); err == nil {
			return file
		}
	}
	return ".github/workflows/<file>.yml"
}

// Main runs the run command and returns the exit code of the failing step, 0 on success and 2 on a usage error.
func Main(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	o, code, ok := parseOptions(args, stdout, stderr)
	if !ok {
		return code
	}
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(stderr, "mitoshi: cannot read the working directory: %v\n", err)
		return 1
	}
	dsn := o.store
	if dsn == "" {
		dsn = "file:" + StateDir(os.Getenv, os.UserHomeDir)
	}
	st, err := store.Open(dsn)
	if err != nil {
		fmt.Fprintf(stderr, "mitoshi: %v\n", err)
		return 1
	}
	defer st.Close()
	git := DetectGit(dir)
	if o.fromAct != "" {
		return importAct(ctx, o, st, git, os.Stdin, stderr)
	}
	plan, err := buildPlan(o, dir, os.ReadFile)
	if err != nil {
		fmt.Fprintf(stderr, "mitoshi: %v\n", err)
		return 2
	}
	for _, w := range plan.Warnings {
		fmt.Fprintf(stderr, "mitoshi: %s\n", w)
	}
	d := Deps{Store: st, Now: time.Now, Env: stepEnv(os.Environ()), Interval: o.interval, Git: git, Stdin: os.Stdin, Stdout: stdout, Stderr: stderr}
	pusher, warn, err := buildPusher(o, os.Getenv)
	if err != nil {
		fmt.Fprintf(stderr, "mitoshi: %v\n", err)
		return 2
	}
	shown := &shownBy{Pusher: pusher}
	if pusher != nil {
		d.Pusher, d.PushWarn = shown, warn
	}
	run, code := Execute(ctx, plan, d)
	summarize(stderr, run)
	fmt.Fprintln(stderr, "mitoshi: "+shown.where(cmp.Or(o.server, DefaultServer), run.RunRef))
	return code
}

type shownBy struct {
	Pusher
	took atomic.Bool
}

func (s *shownBy) Push(ctx context.Context, ref model.RunRef, samples []model.Sample) error {
	err := s.Pusher.Push(ctx, ref, samples)
	if err == nil {
		s.took.Store(true)
	}
	return err
}

func (s *shownBy) where(server string, ref model.RunRef) string {
	if !s.took.Load() {
		return "mitoshi serve --open shows it, under Runs, Local"
	}
	return "see it at " + strings.TrimRight(server, "/") + "/run/" + ref.Repo + "/" + strconv.FormatInt(ref.ID, 10) + "/" + strconv.Itoa(ref.Attempt)
}

func buildPusher(o options, getenv func(string) string) (Pusher, bool, error) {
	explicit := o.server != ""
	endpoint := DefaultServer
	if explicit {
		v, err := ValidateServer(o.server)
		if err != nil {
			return nil, false, err
		}
		endpoint = v
	}
	token := ResolveToken(o.token, endpoint, getenv, osReadFile)
	if token == "" {
		return nil, explicit, nil
	}
	return NewPusher(endpoint, token, nil), explicit, nil
}

func importAct(ctx context.Context, o options, st model.Store, git GitInfo, stdin io.Reader, stderr io.Writer) int {
	in := stdin
	if o.fromAct != "-" {
		f, err := os.Open(o.fromAct)
		if err != nil {
			fmt.Fprintf(stderr, "mitoshi: --from-act: %v\n", cli.Unread(o.fromAct, err))
			return 2
		}
		defer f.Close()
		in = f
	}
	run, err := ParseAct(in, git.Repo)
	if err != nil {
		fmt.Fprintf(stderr, "mitoshi: %v\n", err)
		return 2
	}
	run.Branch, run.SHA = git.Branch, git.SHA
	if err := st.PutRun(context.WithoutCancel(ctx), run); err != nil {
		fmt.Fprintf(stderr, "mitoshi: cannot record run: %v\n", err)
		return 1
	}
	summarize(stderr, run)
	if run.Conclusion == model.ConclusionFailure {
		return 1
	}
	return 0
}

func summarize(w io.Writer, run model.Run) {
	var dur time.Duration
	if run.StartedAt != nil && run.CompletedAt != nil {
		dur = run.CompletedAt.Sub(*run.StartedAt).Round(time.Millisecond)
	}
	fmt.Fprintf(w, "mitoshi: local run %d %s in %s (%s)\n", run.ID, run.Conclusion, dur, run.Repo)
}

func stepEnv(env []string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		if !strings.HasPrefix(kv, "MITOSHI_") {
			out = append(out, kv)
		}
	}
	return out
}
