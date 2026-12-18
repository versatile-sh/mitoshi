package detect

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"regexp"
	"sync"
	"sync/atomic"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// External limits: the time one run of the subprocess may take, and the bytes and findings it may print.
const (
	ExternalBudget      = 5 * time.Second
	externalMaxOutput   = 1 << 20
	externalMaxLine     = 64 << 10
	externalMaxFindings = 500
	externalMaxField    = 400
	externalCacheCap    = 64
	externalMaxInput    = 8 << 20
	externalMaxParallel = 4
)

var externalSlots = make(chan struct{}, externalMaxParallel)

var (
	externalDetectorID = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.:-]{0,39}$`)
	unsafeIDChars      = regexp.MustCompile(`[^A-Za-z0-9_.-]`)
)

// ExternalInput is the one JSON line an external detector reads on stdin.
type ExternalInput struct {
	Schema  string                   `json:"schema"`
	Run     model.Run                `json:"run"`
	History []model.Run              `json:"history,omitempty"`
	Samples map[int64][]model.Sample `json:"samples,omitempty"`
	Now     time.Time                `json:"now"`
	Config  model.Config             `json:"config"`
}

// ExternalSchema is the value of ExternalInput.Schema.
const ExternalSchema = "mitoshi/external/1"

// External runs a program as a detector: ExternalInput on stdin, one Finding JSON per stdout line, no shell.
type External struct {
	id     string
	path   string
	args   []string
	budget time.Duration
	env    []string

	mu    sync.Mutex
	cache map[string][]model.Finding
	order []string
}

// NewExternal returns the detector for the program at path; id names it in coverage and in failure findings.
// getenv supplies the few variables the program may see; nil gives it none.
func NewExternal(id, path string, args []string, getenv func(string) string) (*External, error) {
	if !externalDetectorID.MatchString(id) {
		return nil, fmt.Errorf("id %q must match %s", id, externalDetectorID)
	}
	if path == "" {
		return nil, errors.New("exec is empty")
	}
	if getenv == nil {
		getenv = func(string) string { return "" }
	}
	return &External{
		id: id, path: path, args: append([]string(nil), args...), budget: ExternalBudget,
		env:   scrubbedEnv(getenv),
		cache: map[string][]model.Finding{},
	}, nil
}

// ExternalID derives the detector ID of a program path.
func ExternalID(path string) string {
	base := filepath.Base(path)
	clean := unsafeIDChars.ReplaceAllString(base, "_")
	if len(clean) > 30 {
		clean = clean[:30]
	}
	return "EXT:" + clean
}

func scrubbedEnv(get func(string) string) []string {
	env := []string{"MITOSHI_EXTERNAL=1"}
	for _, k := range []string{"PATH", "LANG", "LC_ALL", "TZ", "SYSTEMROOT"} {
		if v := get(k); v != "" {
			env = append(env, k+"="+v)
		}
	}
	return env
}

// WithBudget sets how long one run of the program may take and returns e.
func (e *External) WithBudget(d time.Duration) *External {
	e.budget = d
	return e
}

// ID returns the detector ID.
func (e *External) ID() string { return e.id }

// Needs returns the inputs the program needs: only the jobs.
func (e *External) Needs() []string { return []string{"jobs"} }

type limitedBuffer struct {
	buf     bytes.Buffer
	max     int
	hit     atomic.Bool
	onLimit func()
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	if l.buf.Len()+len(p) > l.max {
		l.hit.Store(true)
		l.onLimit()
		return 0, errors.New("output limit")
	}
	return l.buf.Write(p)
}

func (e *External) failure(in model.Input, why string) []model.Finding {
	f := newFinding(in, e.id, "detector", "External detector "+e.id+" failed: "+why, model.SeverityInfo, "high")
	f.Source = "external"
	f.Vs = "external detector"
	f.Action = model.Action{Kind: "fix_external_detector", Text: "Run the program by hand with the JSON line it receives and fix its output."}
	return []model.Finding{f}
}

func (e *External) key(in model.Input) (string, error) {
	stable := ExternalInput{Schema: ExternalSchema, Run: in.Run, History: in.History, Samples: in.Samples, Config: in.Config}
	stable.Run.ObservedAt = time.Time{}
	h := sha256.New()
	if err := json.NewEncoder(h).Encode(stable); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (e *External) remember(k string, fs []model.Finding) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if _, ok := e.cache[k]; !ok {
		if len(e.order) >= externalCacheCap {
			delete(e.cache, e.order[0])
			e.order = e.order[1:]
		}
		e.order = append(e.order, k)
	}
	e.cache[k] = fs
}

func (e *External) recall(k string) ([]model.Finding, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	fs, ok := e.cache[k]
	return append([]model.Finding(nil), fs...), ok
}

// Detect runs the program once per distinct input; a timeout, a failed exit or invalid output yields one info finding and nothing else.
func (e *External) Detect(in model.Input) []model.Finding {
	payload, err := json.Marshal(ExternalInput{Schema: ExternalSchema, Run: in.Run, History: in.History, Samples: in.Samples, Now: in.Now, Config: in.Config})
	if err != nil {
		return e.failure(in, "input could not be encoded")
	}
	if len(payload) > externalMaxInput {
		return e.failure(in, "input above "+itoa(externalMaxInput)+" bytes")
	}
	k, err := e.key(in)
	if err != nil {
		return e.failure(in, "input could not be encoded")
	}
	if fs, ok := e.recall(k); ok {
		return fs
	}
	fs := e.run(in, append(payload, '\n'))
	e.remember(k, fs)
	return append([]model.Finding(nil), fs...)
}

func (e *External) run(in model.Input, payload []byte) []model.Finding {
	cmd := exec.Command(e.path, e.args...)
	cmd.Env = e.env
	setProcessGroup(cmd)
	cmd.Stdin = bytes.NewReader(payload)
	out := &limitedBuffer{max: externalMaxOutput, onLimit: func() { killProcess(cmd) }}
	cmd.Stdout = out
	cmd.Stderr = io.Discard
	cmd.WaitDelay = 200 * time.Millisecond
	externalSlots <- struct{}{}
	defer func() { <-externalSlots }()
	if err := cmd.Start(); err != nil {
		return e.failure(in, "could not start")
	}
	var late atomic.Bool
	timer := time.AfterFunc(e.budget, func() {
		late.Store(true)
		killProcess(cmd)
	})
	err := cmd.Wait()
	timer.Stop()
	switch {
	case late.Load():
		return e.failure(in, "no answer within "+f0(e.budget.Seconds())+" s")
	case out.hit.Load():
		return e.failure(in, "output above "+itoa(externalMaxOutput)+" bytes")
	case err != nil:
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return e.failure(in, "exit status "+itoa(ee.ExitCode()))
		}
		return e.failure(in, "did not finish cleanly")
	}
	fs, line, err := e.parse(in, out.buf.Bytes())
	if err != nil {
		return e.failure(in, fmt.Sprintf("invalid output at line %d: %v", line, err))
	}
	return fs
}

func clip(s string) string {
	if len(s) > externalMaxField {
		return s[:externalMaxField]
	}
	return s
}

func (e *External) parse(in model.Input, b []byte) ([]model.Finding, int, error) {
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(make([]byte, 0, 4096), externalMaxLine)
	var out []model.Finding
	n := 0
	for sc.Scan() {
		n++
		raw := bytes.TrimSpace(sc.Bytes())
		if len(raw) == 0 {
			continue
		}
		if len(out) >= externalMaxFindings {
			return nil, n, fmt.Errorf("more than %d findings", externalMaxFindings)
		}
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		var f model.Finding
		if err := dec.Decode(&f); err != nil {
			return nil, n, errors.New("not a finding object")
		}
		if f.Title == "" || f.Target == "" {
			return nil, n, errors.New("title and target are required")
		}
		if model.SeverityRank(f.Severity) == 0 {
			return nil, n, fmt.Errorf("severity %q is not known", f.Severity)
		}
		out = append(out, e.sanitize(in, f))
	}
	if err := sc.Err(); err != nil {
		return nil, n + 1, errors.New("line too long")
	}
	return out, n, nil
}

func (e *External) sanitize(in model.Input, f model.Finding) model.Finding {
	if !externalDetectorID.MatchString(f.Detector) {
		f.Detector = e.id
	}
	f.Title, f.Target, f.Vs = clip(f.Title), clip(f.Target), clip(f.Vs)
	f.ID = findingID(f.Detector, f.Target)
	f.Source = "external"
	f.Provisional = provisional(in)
	if f.Evidence == nil {
		f.Evidence = map[string]model.Metric{}
	}
	if f.Confidence == "" {
		f.Confidence = "low"
	}
	f.Action.Kind, f.Action.Text = clip(f.Action.Kind), clip(f.Action.Text)
	f.Action.Params = nil
	f.Links = nil
	u := map[string]string{}
	for k, v := range f.Untrusted {
		u[clip(k)] = clip(v)
	}
	f.Untrusted = u
	return f
}
