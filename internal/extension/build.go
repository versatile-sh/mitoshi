package extension

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/notify"
	"github.com/versatile-sh/mitoshi/internal/program"
	"github.com/versatile-sh/mitoshi/internal/secret"
)

type version struct {
	name     string
	digest   string
	manifest *config.Manifest
	programs bool
	parts    []Part

	detectors []model.Detector
	detects   []Detector
	readers   []*reader
	sinks     []notify.Spec
	links     []Link
	secrets   []string
	from      string
	home      *copied
}

type builder struct {
	name    string
	secrets string
	work    string
	getenv  func(string) string
	act     *activity
	now     func() time.Time
	trial   bool

	im       *image
	problems []Problem
	notes    []string
}

func (b *builder) wrong(line int, format string, args ...any) {
	b.problems = append(b.problems, Problem{File: config.ManifestName, Line: line, Message: fmt.Sprintf(format, args...)})
}

func (b *builder) read(im *image) *version {
	b.im = im
	f, ok := im.file(config.ManifestName)
	if !ok {
		b.problems = append(b.problems, Problem{Message: "there is no " + config.ManifestName + " in the folder"})
		return nil
	}
	m, err := config.ParseManifest(config.ManifestName, f.data)
	if err != nil {
		b.problems = append(b.problems, problemsOf(err)...)
		return nil
	}
	if m.Name != b.name {
		b.wrong(m.Lines["name"], "the name is %q and the folder is called %q; they must be the same", m.Name, b.name)
	}
	v := &version{name: b.name, digest: im.digest, manifest: m, from: b.secrets, secrets: b.secretFiles(m)}
	for _, r := range m.Rules {
		v.parts = append(v.parts, Part{Kind: KindDetector, ID: r.Spec.ID, Title: r.Spec.Title})
	}
	for _, d := range m.Detectors {
		v.parts = append(v.parts, Part{Kind: KindDetector, ID: d.ID, Program: true})
	}
	for _, r := range m.Readers {
		v.parts = append(v.parts, Part{Kind: KindReader, ID: r.ID, Title: strings.Join(r.Files, ", "), Program: r.Exec != ""})
	}
	for _, s := range m.Sinks {
		v.parts = append(v.parts, Part{Kind: KindSink, ID: s.ID, Title: strings.Join(eventsOf(s), ", ")})
	}
	for _, p := range m.Panels {
		v.parts = append(v.parts, Part{Kind: KindPanel, ID: p.ID, Title: p.Title})
	}
	if len(m.Prices) > 0 {
		v.parts = append(v.parts, Part{Kind: KindPrices, ID: "prices", Title: strings.Join(sortedKeys(m.Prices), ", ")})
	}
	for _, l := range m.Links {
		v.parts = append(v.parts, Part{Kind: KindLink, ID: l.ID, Title: l.Title})
	}
	if len(v.parts) == 0 && len(b.problems) == 0 {
		b.wrong(1, "the extension adds nothing; it needs rules, detectors, readers, sinks, panels, links or prices")
	}
	v.programs = slices.ContainsFunc(v.parts, func(p Part) bool { return p.Program })
	return v
}

func problemsOf(err error) []Problem {
	var list config.Errors
	if !errors.As(err, &list) {
		return []Problem{{File: config.ManifestName, Message: err.Error()}}
	}
	out := make([]Problem, 0, len(list))
	for _, e := range list {
		out = append(out, Problem{File: e.File, Line: e.Line, Message: e.Msg})
	}
	return out
}

func eventsOf(s config.ManifestSink) []string {
	if len(s.On) == 0 {
		return []string{notify.EventFailure}
	}
	return s.On
}

func (b *builder) finish(v *version) {
	if v.programs {
		if b.im.open != "" {
			b.problems = append(b.problems, Problem{Message: "every user of this machine may write to " + filepath.Base(b.im.open) + "; an extension with programs must not be open to all"})
			return
		}
		home, err := b.im.copyTo(b.work, v.name)
		if err != nil {
			b.problems = append(b.problems, Problem{Message: err.Error()})
			return
		}
		v.home = home
	}
	b.detectors(v)
	b.readers(v)
	b.sinks(v)
	b.panels(v)
	b.links(v)
}

func (b *builder) program(line int, exec string) bool {
	name := path.Clean(exec)
	f, ok := b.im.file(name)
	switch {
	case path.IsAbs(exec) || strings.Contains(exec, `\`) || name == ".." || strings.HasPrefix(name, "../"):
		b.wrong(line, "exec %q must be a file of the extension, such as ./check.sh", exec)
	case !ok:
		b.wrong(line, "exec %q is not in the folder of the extension", exec)
	case needsBit && !f.runs():
		b.wrong(line, "%s cannot be executed; run chmod +x on it", name)
	default:
		return true
	}
	return false
}

func inside(dir, name string) string {
	return filepath.Join(dir, filepath.FromSlash(path.Clean(name)))
}

func (b *builder) detectors(v *version) {
	for _, r := range v.manifest.Rules {
		d, err := detect.CompileRule(r.Spec)
		if err != nil {
			b.wrong(r.Line, "rule %s: %v", r.Spec.ID, err)
			continue
		}
		id := v.name + ":" + r.Spec.ID
		v.detectors = append(v.detectors, detect.Named(id, &detector{Detector: d, act: b.act, now: b.now}))
		v.detects = append(v.detects, Detector{Extension: v.name, ID: id, Rule: &r.Spec})
	}
	for _, m := range v.manifest.Detectors {
		if !b.program(m.Line, m.Exec) {
			continue
		}
		x, err := detect.NewExternal(m.ID, inside(v.home.dir, m.Exec), m.Args, b.getenv)
		if err != nil {
			b.wrong(m.Line, "detector %s: %v", m.ID, err)
			continue
		}
		id := v.name + ":" + m.ID
		v.detectors = append(v.detectors, detect.Named(id, &detector{Detector: x, program: x.In(v.home.dir), home: v.home, act: b.act, now: b.now}))
		v.detects = append(v.detects, Detector{Extension: v.name, ID: id, Program: path.Base(m.Exec)})
	}
}

type detector struct {
	model.Detector
	program *detect.External
	home    *copied
	act     *activity
	now     func() time.Time
}

func (d *detector) Detect(in model.Input) []model.Finding {
	start := d.now()
	fs, err := d.look(in)
	if err != nil {
		fs = d.program.Failed(in, err.Error())
	}
	deed := Deed{At: detect.Clock(in), Kind: KindDetector, Part: d.ID(), Repo: in.Run.Repo, RunID: in.Run.ID, What: in.Run.Workflow, Count: len(fs)}
	if err != nil {
		deed.Count, deed.Error = 0, saidBy(err)
	}
	if in.Run.Status != model.StatusCompleted {
		deed.Kind = ""
	}
	d.act.add(deed, d.now().Sub(start), fmt.Sprintf("%s|%s|%d|%d", d.ID(), in.Run.Repo, in.Run.ID, in.Run.Attempt))
	return fs
}

func (d *detector) look(in model.Input) ([]model.Finding, error) {
	if d.program == nil {
		return d.Detector.Detect(in), nil
	}
	_, done, ok := d.home.use()
	if !ok {
		return nil, errGone
	}
	defer done()
	return d.program.Try(context.Background(), in)
}

func saidBy(err error) string {
	var bad *program.Failure
	if errors.As(err, &bad) && strings.TrimSpace(bad.Stderr) != "" {
		lines := strings.Split(strings.TrimSpace(bad.Stderr), "\n")
		return bad.Why + ": " + strings.TrimSpace(lines[len(lines)-1])
	}
	return err.Error()
}

type reader struct {
	ext, id   string
	files     []string
	artifacts []string
	digest    string
	m         *mapping
	p         *readerProgram
	act       *activity
	now       func() time.Time
}

func (b *builder) readers(v *version) {
	for _, r := range v.manifest.Readers {
		out := &reader{ext: v.name, id: r.ID, files: r.Files, artifacts: r.Artifacts, digest: v.digest, act: b.act, now: b.now}
		err := errors.Join(checkPatterns("files", r.Files), checkPatterns("artifacts", r.Artifacts))
		if err == nil && r.Exec == "" {
			out.m, err = newMapping(r)
		}
		if err != nil {
			b.wrong(r.Line, "reader %s: %v", r.ID, err)
			continue
		}
		if r.Exec != "" {
			if !b.program(r.Line, r.Exec) {
				continue
			}
			out.p = &readerProgram{home: v.home, path: r.Exec, args: r.Args, env: program.Env(b.getenv)}
		}
		v.readers = append(v.readers, out)
	}
}

func (r *reader) read(ctx context.Context, f model.ReportFile) ([]model.TestCase, error) {
	start := r.now()
	cases, notes, err := r.results(ctx, f)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	deed := Deed{At: start, Kind: KindReader, Part: r.id, Repo: f.Repo, RunID: f.RunID, What: path.Base(f.Name), Count: len(cases)}
	switch {
	case err != nil:
		deed.Error = saidBy(err)
	case notes.Unknown > 0:
		deed.Error = fmt.Sprintf("%d results have a status that the reader does not list: %s", notes.Unknown, strings.Join(notes.Words, ", "))
	case notes.Nameless > 0:
		deed.Error = fmt.Sprintf("%d results have no name", notes.Nameless)
	}
	r.act.add(deed, r.now().Sub(start), "")
	for i := range cases {
		cases[i].Source = model.SourceExtension + r.ext
	}
	return cases, err
}

func (r *reader) results(ctx context.Context, f model.ReportFile) ([]model.TestCase, Notes, error) {
	if len(f.Content) > maxReport {
		return nil, Notes{}, errReportSize
	}
	if r.p != nil {
		cases, err := r.p.read(ctx, f.Name, f.Content)
		return cases, Notes{}, err
	}
	return r.m.read(f.Content)
}

func (b *builder) secret(line int, what string, ref secret.Ref) (secret.Ref, bool) {
	switch {
	case ref.Env != "" && !strings.HasPrefix(ref.Env, EnvPrefix):
		b.wrong(line, "%s: an extension reads only variables whose name starts with %s, not %s", what, EnvPrefix, ref.Env)
		return ref, false
	case ref.File == "":
		return ref, true
	case ref.File != filepath.Base(ref.File) || strings.ContainsAny(ref.File, `/\`) || strings.HasPrefix(ref.File, "."):
		b.wrong(line, "%s: name a file of the secrets folder without a path, not %q", what, ref.File)
		return ref, false
	case b.secrets == "" && b.trial:
		return ref, true
	case b.secrets == "":
		b.wrong(line, "%s: this server has no secrets folder for extensions; set extensions.secrets", what)
		return ref, false
	}
	ref.File = filepath.Join(b.secrets, ref.File)
	return ref, true
}

func (b *builder) secretFiles(m *config.Manifest) []string {
	var out []string
	add := func(file string) {
		if file != "" && b.secrets != "" && file == filepath.Base(file) {
			out = append(out, filepath.Join(b.secrets, file))
		}
	}
	for _, s := range m.Sinks {
		add(s.URLFile)
		for _, h := range s.Headers {
			add(h.File)
		}
	}
	return out
}

func (b *builder) sinks(v *version) {
	for _, m := range v.manifest.Sinks {
		before := len(b.problems)
		at, ok := b.secret(m.Line, "sink "+m.ID, secret.Ref{Env: m.URLEnv, File: m.URLFile})
		content := ""
		headers := slices.Clone(m.Headers)
		for i, h := range headers {
			ref, fine := b.secret(m.Line, "sink "+m.ID+" header "+h.Name, secret.Ref{Env: h.Env, File: h.File})
			headers[i].Env, headers[i].File, ok = ref.Env, ref.File, ok && fine
			if http.CanonicalHeaderKey(h.Name) == "Content-Type" {
				content = h.Value
			}
		}
		body := b.message(m, content)
		if !ok || len(b.problems) > before {
			continue
		}
		spec := notify.Spec{
			Type: notify.TypeHTTP, Name: v.name + ":" + m.ID, Extension: v.name, URLEnv: at.Env, URLFile: at.File, On: m.On, Repos: m.Repos,
			HTTP: &notify.HTTP{Digest: digestText(fmt.Sprintf("%q %q", m.Method, m.Headers), body.source()), Method: m.Method, Headers: headers, Body: body.write},
		}
		if err := spec.Validate(); err != nil {
			b.wrong(m.Line, "sink %s: %v", m.ID, err)
			continue
		}
		if err := spec.Ready(b.getenv); err != nil && b.trial {
			b.notes = append(b.notes, fmt.Sprintf("sink %s: %v; the server needs it", m.ID, err))
		} else if err != nil {
			b.wrong(m.Line, "sink %s: %v", m.ID, err)
			continue
		}
		v.sinks = append(v.sinks, spec)
	}
}

type message struct{ t *template }

func (m message) source() string {
	if m.t == nil {
		return ""
	}
	return m.t.content + "\x00" + m.t.text
}

func (m message) write(p notify.Payload) ([]byte, error) {
	out, err := m.t.render(dataOf(reflect.ValueOf(p)))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", notify.ErrBody, err)
	}
	return out, nil
}

func (b *builder) message(m config.ManifestSink, content string) message {
	text, file, line := m.Body, config.ManifestName, m.BodyLine
	if m.BodyFile != "" {
		f, ok := b.im.file(path.Clean(m.BodyFile))
		if !ok {
			b.wrong(m.Line, "sink %s: the file %q is not in the folder of the extension", m.ID, m.BodyFile)
			return message{}
		}
		text, file, line = string(f.data), f.name, 0
	}
	if text == "" {
		b.wrong(m.Line, "sink %s needs body or body_file, the message that it sends", m.ID)
		return message{}
	}
	fail := func(err error) message {
		at := line
		var bad *badTemplate
		if errors.As(err, &bad) && line == 0 {
			at = bad.line
		}
		b.problems = append(b.problems, Problem{File: file, Line: at, Message: "sink " + m.ID + ": " + err.Error()})
		return message{}
	}
	t, err := parseTemplate(text, content)
	if err != nil {
		return fail(err)
	}
	for _, p := range samplePayloads(eventsOf(m)) {
		if _, err := t.render(dataOf(reflect.ValueOf(p))); err != nil {
			return fail(err)
		}
	}
	return message{t}
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.SortFunc(out, cmp.Compare[string])
	return out
}
