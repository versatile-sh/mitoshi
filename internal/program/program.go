// Package program runs a program of the user with bounds on its time, its input, its output and how many run at once.
// There is no shell, and the program sees no variable of the server but where programs are, the language and the time zone.
package program

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os/exec"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/versatile-sh/mitoshi/internal/textx"
)

const (
	parallel  = 4
	maxStderr = 2 << 10
	waitDelay = 200 * time.Millisecond
)

var slots = make(chan struct{}, parallel)

// Spec is one run of a program: Dir is its working folder, MaxOutput the most bytes it may print.
type Spec struct {
	Path      string
	Args      []string
	Dir       string
	Env       []string
	Timeout   time.Duration
	MaxOutput int
}

// Failure says why a run gave no answer; Stderr is the end of what the program wrote there, which may hold text of a run.
type Failure struct {
	Why    string
	Stderr string
}

// Error returns the reason without what the program wrote.
func (f *Failure) Error() string { return f.Why }

// Env returns the environment of a program: a mark, and the few variables that find an interpreter and format text.
func Env(get func(string) string) []string {
	env := []string{"MITOSHI_EXTERNAL=1"}
	for _, k := range []string{"PATH", "LANG", "LC_ALL", "TZ", "SYSTEMROOT"} {
		if v := get(k); v != "" {
			env = append(env, k+"="+v)
		}
	}
	return env
}

type limited struct {
	buf     bytes.Buffer
	max     int
	hit     atomic.Bool
	onLimit func()
}

func (l *limited) Write(p []byte) (int, error) {
	if l.buf.Len()+len(p) > l.max {
		l.hit.Store(true)
		l.onLimit()
		return 0, errors.New("output limit")
	}
	return l.buf.Write(p)
}

type tail struct{ buf []byte }

func (t *tail) Write(p []byte) (int, error) {
	t.buf = append(t.buf, p...)
	if over := len(t.buf) - maxStderr; over > 0 {
		t.buf = append(t.buf[:0], t.buf[over:]...)
	}
	return len(p), nil
}

// Run starts the program, writes stdin to it and returns what it printed; every error is a *Failure unless ctx ended first. No child of the program outlives it.
func Run(ctx context.Context, s Spec, stdin io.Reader) ([]byte, error) {
	select {
	case slots <- struct{}{}:
		defer func() { <-slots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	cmd := exec.Command(s.Path, s.Args...)
	cmd.Env, cmd.Dir = s.Env, s.Dir
	setProcessGroup(cmd)
	cmd.Stdin = stdin
	out := &limited{max: s.MaxOutput, onLimit: func() { killProcess(cmd) }}
	said := &tail{}
	cmd.Stdout, cmd.Stderr = out, said
	cmd.WaitDelay = waitDelay
	if err := cmd.Start(); err != nil {
		return nil, &Failure{Why: "could not start"}
	}
	var late atomic.Bool
	timer := time.AfterFunc(s.Timeout, func() {
		late.Store(true)
		killProcess(cmd)
	})
	stop := context.AfterFunc(ctx, func() { killProcess(cmd) })
	err := cmd.Wait()
	timer.Stop()
	stop()
	killChildren(cmd)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	fail := func(why string) ([]byte, error) {
		return nil, &Failure{Why: why, Stderr: textx.Clip(string(bytes.ToValidUTF8(said.buf, nil)), maxStderr)}
	}
	var ee *exec.ExitError
	switch {
	case late.Load():
		return fail("no answer within " + strconv.FormatFloat(s.Timeout.Seconds(), 'f', 0, 64) + " s")
	case out.hit.Load():
		return fail("output above " + strconv.Itoa(s.MaxOutput) + " bytes")
	case errors.As(err, &ee):
		return fail("exit status " + strconv.Itoa(ee.ExitCode()))
	case err != nil:
		return fail("did not finish cleanly")
	}
	return out.buf.Bytes(), nil
}
