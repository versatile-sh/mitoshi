package extension

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/notify"
)

const (
	samplesFolder = "samples/"
	failedKind    = "fix_external_detector"
)

// CheckOptions say how to check an extension: Report is a file for its test readers, which else read the files in the folder samples.
type CheckOptions struct {
	Report  string
	Secrets string
	Getenv  func(string) string
	Run     bool
}

// Report says what is wrong with an extension, or what it would do: with a run that is made up, with its samples and with the messages of its events.
type Report struct {
	Name        string          `json:"name"`
	Version     string          `json:"version,omitempty"`
	Description string          `json:"description,omitempty"`
	Digest      string          `json:"digest,omitempty"`
	Programs    bool            `json:"programs"`
	Adds        []Part          `json:"adds"`
	Problems    []Problem       `json:"problems"`
	Notes       []string        `json:"notes,omitempty"`
	Findings    []model.Finding `json:"findings,omitempty"`
	Results     []SampleResults `json:"results,omitempty"`
	Messages    []SampleMessage `json:"messages,omitempty"`
	Links       []SampleLink    `json:"links,omitempty"`
	Panels      []SamplePanel   `json:"panels,omitempty"`
	Prices      []SamplePrice   `json:"prices,omitempty"`
}

// SampleResults is what one test reader found in one file.
type SampleResults struct {
	Reader string           `json:"reader"`
	File   string           `json:"file"`
	Cases  []model.TestCase `json:"cases"`
}

// SampleMessage is the request that a sink would send for one event, without its secrets.
type SampleMessage struct {
	Sink    string   `json:"sink"`
	Event   string   `json:"event"`
	Method  string   `json:"method"`
	To      string   `json:"to"`
	Headers []string `json:"headers,omitempty"`
	Body    string   `json:"body"`
}

// SampleLink is the address that a link would have.
type SampleLink struct {
	Link string `json:"link"`
	On   string `json:"on"`
	URL  string `json:"url"`
}

// SamplePanel says in words what a panel draws.
type SamplePanel struct {
	Panel string   `json:"panel"`
	On    []string `json:"on"`
	Draws string   `json:"draws"`
}

// SamplePrice is what a minute on one kind of runner costs, in dollars.
type SamplePrice struct {
	Runner string  `json:"runner"`
	Minute float64 `json:"minute"`
}

// Check reads the extension in dir as a server does and, when o.Run is set, runs each part of it once. Nothing is sent, and nothing stays behind.
func Check(ctx context.Context, dir string, o CheckOptions) Report {
	dir, err := filepath.Abs(dir)
	out := Report{Name: filepath.Base(dir), Adds: []Part{}, Problems: []Problem{}}
	fail := func(err error) Report {
		out.Problems = append(out.Problems, Problem{Message: err.Error()})
		return out
	}
	if err != nil {
		return fail(errors.New("the folder cannot be read"))
	}
	im, err := read(dir)
	if err != nil {
		return fail(err)
	}
	out.Digest = im.digest
	if o.Getenv == nil {
		o.Getenv = func(string) string { return "" }
	}
	work, err := os.MkdirTemp("", "mitoshi-extension-check-")
	if err != nil {
		return fail(errors.New("there is no place for a copy of its programs"))
	}
	defer func() { _ = os.RemoveAll(work) }()
	b := &builder{name: out.Name, secrets: o.Secrets, work: work, getenv: o.Getenv, act: &activity{}, now: func() time.Time { return time.Time{} }, trial: true}
	v := b.read(im)
	if v != nil {
		out.Version, out.Description, out.Adds, out.Programs = v.manifest.Version, v.manifest.Description, v.parts, v.programs
	}
	if len(b.problems) == 0 {
		b.finish(v)
	}
	out.Problems, out.Notes = append(out.Problems, b.problems...), b.notes
	if len(out.Problems) > 0 || !o.Run {
		return out
	}
	out.look(v)
	if err := out.readSamples(ctx, v, im, o.Report); err != nil {
		return fail(err)
	}
	out.write(v)
	out.describe(v)
	return out
}

func (r *Report) look(v *version) {
	for _, d := range v.detectors {
		fs := d.Detect(Sample())
		if len(fs) == 0 {
			r.Notes = append(r.Notes, "detector "+d.ID()+" finds nothing in the sample run")
		}
		for _, f := range fs {
			if f.Action.Kind == failedKind {
				r.Problems = append(r.Problems, Problem{Message: f.Title})
				continue
			}
			r.Findings = append(r.Findings, f)
		}
	}
}

func (r *Report) readSamples(ctx context.Context, v *version, im *image, report string) error {
	if len(v.readers) == 0 {
		return nil
	}
	samples := slices.DeleteFunc(slices.Clone(im.files), func(f file) bool { return !strings.HasPrefix(f.name, samplesFolder) })
	if report != "" {
		data, err := readLimited(report)
		if err != nil {
			return err
		}
		samples = []file{{name: samplesFolder + filepath.Base(report), data: data}}
	}
	for _, x := range v.readers {
		used := false
		for _, f := range samples {
			name := strings.TrimPrefix(f.name, samplesFolder)
			if report == "" && !matches(x.files, name) {
				continue
			}
			used = true
			cases, notes, err := x.results(ctx, model.ReportFile{Repo: sampleRepo, Name: name, Content: f.data})
			if err != nil {
				r.Problems = append(r.Problems, Problem{Message: "reader " + x.id + ": " + name + ": " + saidBy(err)})
				continue
			}
			if len(notes.Words) > 0 {
				r.Notes = append(r.Notes, fmt.Sprintf("reader %s: %s: %d results have a status that the reader does not list: %s", x.id, name, notes.Unknown, strings.Join(notes.Words, ", ")))
			}
			if notes.Nameless > 0 {
				r.Notes = append(r.Notes, fmt.Sprintf("reader %s: %s: %d results have no name", x.id, name, notes.Nameless))
			}
			r.Results = append(r.Results, SampleResults{Reader: x.id, File: name, Cases: cases})
		}
		if !used {
			r.Notes = append(r.Notes, "reader "+x.id+" has no file to read: put a report in the folder samples, or name one")
		}
	}
	return nil
}

func readLimited(name string) ([]byte, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, fmt.Errorf("the report %s cannot be read", name)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxReport+1))
	if err != nil || len(data) > maxReport {
		return nil, fmt.Errorf("the report %s cannot be read, or it holds more than %d MiB", name, maxReport>>20)
	}
	return data, nil
}

func (r *Report) write(v *version) {
	for i, s := range v.sinks {
		m := v.manifest.Sinks[i]
		for _, p := range samplePayloads(eventsOf(m)) {
			if p.Event == notify.EventTest || p.Event == notify.EventFollowed {
				continue
			}
			body, err := s.HTTP.Body(p)
			if err != nil {
				r.Problems = append(r.Problems, Problem{Message: "sink " + m.ID + ": " + err.Error()})
				continue
			}
			out := SampleMessage{Sink: m.ID, Event: p.Event, Method: cmp.Or(s.HTTP.Method, "POST"), To: "the address in " + cmp.Or(m.URLEnv, m.URLFile), Body: string(body)}
			for _, h := range m.Headers {
				out.Headers = append(out.Headers, headerText(h))
			}
			r.Messages = append(r.Messages, out)
		}
	}
	for _, l := range v.links {
		for _, on := range l.On {
			r.Links = append(r.Links, SampleLink{Link: strings.TrimPrefix(l.ID, v.name+":"), On: on, URL: l.Fill(samplePlaces())})
		}
	}
}

func (r *Report) describe(v *version) {
	for _, p := range v.manifest.Panels {
		text := p.Measure + " of " + p.From
		if len(p.By) > 0 {
			text += " by " + strings.Join(p.By, " and ")
		}
		if !slices.Contains(p.On, OnRun) {
			text += " over " + spanWords(p.Since)
		}
		r.Panels = append(r.Panels, SamplePanel{Panel: p.ID, On: p.On, Draws: text + ", as " + p.Chart})
	}
	for _, name := range sortedKeys(v.manifest.Prices) {
		r.Prices = append(r.Prices, SamplePrice{Runner: name, Minute: v.manifest.Prices[name]})
	}
}

func spanWords(d time.Duration) string {
	n, unit := int(d.Hours()), "hour"
	if d%day == 0 {
		n, unit = n/24, "day"
	}
	if n != 1 {
		unit += "s"
	}
	return fmt.Sprintf("%d %s", n, unit)
}

func headerText(h notify.Header) string {
	out := h.Name + ": " + h.Prefix + h.Value
	if from := cmp.Or(h.Env, h.File); from != "" {
		out += "(the value in " + from + ")"
	}
	return out
}

func samplePlaces() map[string]string {
	run := Sample().Run
	job := run.Jobs[1]
	owner, name, _ := strings.Cut(run.Repo, "/")
	ms := func(t *time.Time) string { return itoa(int(t.UnixMilli())) }
	return map[string]string{
		"repo": run.Repo, "owner": owner, "name": name, "run_id": itoa(int(run.ID)), "attempt": itoa(run.Attempt), "workflow": run.Workflow, "branch": run.Branch, "sha": run.SHA, "event": run.Event,
		"started_at": run.StartedAt.Format(time.RFC3339), "completed_at": run.CompletedAt.Format(time.RFC3339), "started_ms": ms(run.StartedAt), "completed_ms": ms(run.CompletedAt),
		"job_id": itoa(int(job.ID)), "job": job.Name, "runner": "runner-7", "test": "adds up the total", "suite": "cart", "file": "tests/cart.test", "number": "812",
	}
}

// List checks every extension in dir without running anything of it.
func List(ctx context.Context, dir string, o CheckOptions) ([]Report, error) {
	names, err := folders(dir)
	if err != nil {
		return nil, err
	}
	o.Run = false
	out := []Report{}
	for _, name := range names[:min(len(names), maxFolders)] {
		out = append(out, Check(ctx, filepath.Join(dir, name), o))
	}
	return out, nil
}

var _ model.ReportReaders = (*Set)(nil)
