package local

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/sampler"
)

const (
	defaultInterval = 2 * time.Second
	exitNotFound    = 127
	exitInterrupted = 130
	killWait        = 2 * time.Second
)

// Deps are the collaborators of Execute; Now is required, Env nil means an empty environment and the rest has defaults.
type Deps struct {
	Store     model.Store
	Pusher    Pusher
	PushWarn  bool
	Collector sampler.Collector
	Interval  time.Duration
	Now       func() time.Time
	Shell     []string
	Env       []string
	Git       GitInfo
	Stdin     io.Reader
	Stdout    io.Writer
	Stderr    io.Writer
}

func (d Deps) withDefaults(dir string) Deps {
	if d.Interval <= 0 {
		d.Interval = defaultInterval
	}
	if d.Collector == nil {
		d.Collector = sampler.NewCollector(dir)
	}
	if d.Stdout == nil {
		d.Stdout = io.Discard
	}
	if d.Stderr == nil {
		d.Stderr = io.Discard
	}
	if d.Git.Repo == "" {
		d.Git.Repo = Provider + "/workspace"
	}
	return d
}

type recorder struct {
	d      Deps
	run    model.Run
	job    model.Job
	log    *logSink
	logs   model.LogStore
	bad    bool
	badLog bool
}

func (r *recorder) saveLog(ctx context.Context) {
	if r.logs == nil {
		return
	}
	ref := model.RunRef{Provider: Provider, Repo: r.run.Repo, ID: r.job.ID, Attempt: 1}
	if err := r.logs.PutJobLog(ctx, ref, r.job.ID, r.log.text()); err != nil && !r.badLog {
		r.badLog = true
		fmt.Fprintf(r.d.Stderr, "mitoshi: cannot record job log: %v\n", err)
	}
}

func (r *recorder) save(ctx context.Context) {
	r.run.Jobs = []model.Job{r.job}
	r.run.UpdatedAt = r.d.Now()
	if r.d.Store == nil {
		return
	}
	if err := r.d.Store.PutRun(ctx, r.run); err != nil && !r.bad {
		r.bad = true
		fmt.Fprintf(r.d.Stderr, "mitoshi: cannot record run: %v\n", err)
	}
}

func shellFor(spec StepSpec, d Deps) ([]string, bool) {
	if d.Shell != nil {
		return d.Shell, true
	}
	switch spec.Shell {
	case "":
		if runtime.GOOS == "windows" {
			return []string{"cmd", "/C"}, true
		}
		return []string{"sh", "-c"}, true
	case "bash":
		return []string{"bash", "--noprofile", "--norc", "-eo", "pipefail", "-c"}, true
	case "sh":
		return []string{"sh", "-e", "-c"}, true
	}
	return nil, false
}

func stepDir(base, dir string) string {
	switch {
	case dir == "":
		return base
	case filepath.IsAbs(dir):
		return dir
	}
	return filepath.Join(base, dir)
}

func runStep(ctx context.Context, p Plan, spec StepSpec, shell []string, d Deps) (int, bool) {
	var argv []string
	if len(spec.Argv) > 0 {
		argv = spec.Argv
	} else {
		argv = append(append([]string{}, shell...), spec.Command)
	}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = stepDir(p.Dir, spec.Dir)
	cmd.Env = append(append([]string{}, d.Env...), envList(p.Env)...)
	cmd.Env = append(cmd.Env, envList(spec.Env)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = d.Stdin, d.Stdout, d.Stderr
	cmd.WaitDelay = killWait
	isolateGroup(cmd, d.Stdin)
	err := cmd.Run()
	if err == nil {
		return 0, false
	}
	if ctx.Err() != nil {
		return exitInterrupted, true
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		if code := ee.ExitCode(); code > 0 {
			return code, false
		}
		if ws, ok := ee.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			return 128 + int(ws.Signal()), false
		}
		return 1, false
	}
	fmt.Fprintf(d.Stderr, "mitoshi: cannot start step %q: %v\n", spec.Name, err)
	return exitNotFound, false
}

func planSecrets(p Plan, d Deps) []string {
	sources := [][]string{d.Env, envList(p.Env)}
	for _, s := range p.Steps {
		sources = append(sources, envList(s.Env))
	}
	return secretValues(sources...)
}

func envList(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for _, k := range sortedStringKeys(m) {
		out = append(out, k+"="+m[k])
	}
	return out
}

// Execute runs the steps of p one after another, records the run and its runner samples, and returns the exit code of the first failing step.
func Execute(ctx context.Context, p Plan, d Deps) (model.Run, int) {
	d = d.withDefaults(p.Dir)
	start := d.Now()
	bctx := context.WithoutCancel(ctx)
	rec := &recorder{d: d, log: newLogSink(planSecrets(p, d), 0)}
	rec.logs, _ = d.Store.(model.LogStore)
	rec.run = model.Run{
		RunRef:   model.RunRef{Provider: Provider, Repo: d.Git.Repo, ID: start.UnixMilli(), Attempt: 1},
		Workflow: firstNonEmpty(p.Workflow, p.Name), Event: "local", Branch: d.Git.Branch, SHA: d.Git.SHA, Title: p.Name,
		Status: model.StatusInProgress, CreatedAt: start, StartedAt: &start, UpdatedAt: start, ObservedAt: start,
	}
	rec.job = model.Job{
		ID: start.UnixMilli(), Name: p.Name, Status: model.StatusInProgress, Labels: []string{Provider}, OS: runtime.GOOS,
		CreatedAt: start, StartedAt: &start,
	}
	for i, s := range p.Steps {
		rec.job.Steps = append(rec.job.Steps, model.Step{Number: i + 1, Name: s.Name, Status: model.StatusPending})
	}
	rec.save(bctx)
	sm := startSampling(bctx, d, rec.run.RunRef, rec.job.ID)

	exit, failed, cancelled := 0, false, false
	for i, spec := range p.Steps {
		st := &rec.job.Steps[i]
		shell, shellOK := shellFor(spec, d)
		reason := spec.SkipReason
		if reason == "" && !shellOK {
			reason = "shell: " + spec.Shell + " is not supported locally"
		}
		if failed || reason != "" {
			if reason != "" && !failed {
				fmt.Fprintf(d.Stderr, "mitoshi: skipped %q (%s)\n", spec.Name, reason)
			}
			st.Status, st.Conclusion = model.StatusCompleted, model.ConclusionSkipped
			rec.save(bctx)
			continue
		}
		t := d.Now()
		st.Status, st.StartedAt = model.StatusInProgress, &t
		rec.save(bctx)
		rec.log.beginStep(spec.Name, stepCommand(spec))
		rec.saveLog(bctx)
		sd := d
		sd.Stdout, sd.Stderr = io.MultiWriter(d.Stdout, rec.log), io.MultiWriter(d.Stderr, rec.log)
		code, wasCancelled := runStep(ctx, p, spec, shell, sd)
		rec.saveLog(bctx)
		e := d.Now()
		st.Status, st.CompletedAt = model.StatusCompleted, &e
		switch {
		case wasCancelled:
			st.Conclusion, cancelled = model.ConclusionCancelled, true
		case code == 0:
			st.Conclusion = model.ConclusionSuccess
		default:
			st.Conclusion = model.ConclusionFailure
		}
		if code != 0 {
			failed, exit = true, code
		}
		rec.save(bctx)
	}
	sm.finish(bctx)

	end := d.Now()
	conclusion := model.ConclusionSuccess
	switch {
	case cancelled:
		conclusion = model.ConclusionCancelled
	case failed:
		conclusion = model.ConclusionFailure
	}
	rec.job.Status, rec.job.Conclusion, rec.job.CompletedAt = model.StatusCompleted, conclusion, &end
	rec.run.Status, rec.run.Conclusion, rec.run.CompletedAt = model.StatusCompleted, conclusion, &end
	rec.save(bctx)
	return rec.run, exit
}
