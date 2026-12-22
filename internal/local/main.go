package local

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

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

func parseOptions(args []string, stderr io.Writer) (options, error) {
	var o options
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&o.name, "name", "", "job name shown in the dashboard")
	fs.Var(&o.steps, "step", `step as "name=command"; repeatable`)
	fs.StringVar(&o.workflow, "workflow", "", "GitHub workflow file whose run: steps are executed")
	fs.StringVar(&o.job, "job", "", "job id inside --workflow")
	fs.StringVar(&o.store, "store", "", "store DSN; default file:$XDG_STATE_HOME/mitoshi")
	fs.StringVar(&o.server, "server", "", "local server to push live samples to; default "+DefaultServer)
	fs.StringVar(&o.token, "ingest-token", "", "ingest token of the local server; default read from the runtime token file")
	fs.StringVar(&o.fromAct, "from-act", "", "file or - with the output of act --json")
	fs.DurationVar(&o.interval, "interval", defaultInterval, "time between runner samples")
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	o.command = fs.Args()
	if o.interval < 250*time.Millisecond {
		o.interval = 250 * time.Millisecond
	}
	return o, nil
}

func parseStep(v string) StepSpec {
	name, cmd, ok := strings.Cut(v, "=")
	if !ok || strings.TrimSpace(name) == "" {
		return StepSpec{Name: strings.TrimSpace(v), Command: v}
	}
	return StepSpec{Name: strings.TrimSpace(name), Command: cmd}
}

func buildPlan(o options, dir string, readFile func(string) ([]byte, error)) (Plan, error) {
	switch {
	case o.workflow != "":
		if len(o.steps) > 0 || len(o.command) > 0 {
			return Plan{}, errors.New("--workflow cannot be combined with --step or a trailing command")
		}
		src, err := readFile(o.workflow)
		if err != nil {
			return Plan{}, err
		}
		p, err := LoadWorkflowJob(src, o.job)
		if err != nil {
			return Plan{}, err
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
	return Plan{}, errors.New("nothing to run: give a command after --, --step, --workflow or --from-act")
}

// Main runs the run command and returns the exit code of the failing step, 0 on success and 2 on a usage error.
func Main(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	o, err := parseOptions(args, stderr)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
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
	d.Pusher, d.PushWarn = pusher, warn
	run, code := Execute(ctx, plan, d)
	summarize(stderr, run)
	return code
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
			fmt.Fprintf(stderr, "mitoshi: %v\n", err)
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
