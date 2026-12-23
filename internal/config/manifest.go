package config

import (
	"regexp"
	"slices"
	"time"

	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/notify"
)

const (
	// ManifestSchema is the value of the schema key of an extension.
	ManifestSchema = "mitoshi.extension/1"
	// ManifestName is the file that makes a folder an extension.
	ManifestName = "extension.yaml"

	maxPerKind     = 50
	maxDescription = 300
)

var (
	partID     = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)
	versionRow = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z.+-]{0,39}$`)
	sinceValue = regexp.MustCompile(`^([1-9][0-9]{0,3})([hd])$`)
)

// Manifest is the decoded extension.yaml of one extension. Each part knows its line; what only running it can tell is checked by the package extension.
type Manifest struct {
	Name        string
	Version     string
	Description string
	Rules       []ManifestRule
	Detectors   []ManifestDetector
	Readers     []ManifestReader
	Sinks       []ManifestSink
	Panels      []ManifestPanel
	Links       []ManifestLink
	Prices      map[string]float64

	Lines map[string]int
}

// ManifestRule is a rule, with the keys that a rule of the configuration has.
type ManifestRule struct {
	Line int
	Spec detect.RuleSpec
}

// ManifestDetector is a program that speaks mitoshi/external/1.
type ManifestDetector struct {
	Line int
	ID   string
	Exec string
	Args []string
}

// ManifestReader turns a report into test results: the paths in Tests, Where, Fields and From and the status Words map a JSON, NDJSON or XML document, or
// Exec names a program that does. Artifacts names the artifacts that it looks in, next to the ones of the configuration.
type ManifestReader struct {
	Line      int
	ID        string
	Files     []string
	Artifacts []string
	Format    string
	Tests     string
	Where     map[string][]string
	Fields    map[string]string
	From      string
	Words     map[string][]string
	Exec      string
	Args      []string
}

// ManifestSink is one HTTP request that is sent when a run matches On. Body is the template, or BodyFile the file of the extension that holds it.
type ManifestSink struct {
	Line     int
	ID       string
	URLEnv   string
	URLFile  string
	Method   string
	Headers  []notify.Header
	Body     string
	BodyFile string
	BodyLine int
	On       []string
	Repos    []string
}

// ManifestPanel is a panel: where it stands, what it asks of the runs, and the chart that draws the answer.
type ManifestPanel struct {
	Line    int
	ID      string
	Title   string
	On      []string
	From    string
	Measure string
	By      []string
	Where   map[string][]string
	Since   time.Duration
	Limit   int
	Chart   string
}

// ManifestLink is a link that the pages of the things in On show.
type ManifestLink struct {
	Line  int
	ID    string
	Title string
	On    []string
	URL   string
}

// ParseManifest decodes the extension.yaml called name, or returns Errors with the line of every problem.
func ParseManifest(name string, src []byte) (*Manifest, error) {
	d := &decoder{file: name}
	root, err := parseDocument(src)
	if err != nil {
		d.syntax(err)
		return nil, d.errs
	}
	m := &Manifest{Lines: map[string]int{}}
	d.manifest(root, m)
	if len(d.errs) > 0 {
		d.sorted()
		return nil, d.errs
	}
	return m, nil
}

func (d *decoder) manifest(root *node, m *Manifest) {
	f := d.fields(root, "the extension", "schema", "name", "version", "description", "rules", "detectors", "readers", "sinks", "panels", "links", "prices")
	for key, p := range f {
		m.Lines[key] = p.line
	}
	head := func(key string) string {
		p, ok := f[key]
		if !ok {
			d.fail(1, "an extension needs %s", key)
			return ""
		}
		v, _ := d.text(p, key)
		return v
	}
	if v := head("schema"); v != "" && v != ManifestSchema {
		d.fail(f["schema"].line, "schema must be %s, got %q", ManifestSchema, v)
	}
	if m.Name = head("name"); m.Name != "" && !ExtensionName(m.Name) {
		d.fail(f["name"].line, "name %q must be a lower-case letter and then at most 31 letters, digits or dashes", m.Name)
	}
	if m.Version = head("version"); m.Version != "" && !versionRow.MatchString(m.Version) {
		d.fail(f["version"].line, "version must be 1 to 40 letters, digits, dots, plus signs or dashes")
	}
	if m.Description = head("description"); len(m.Description) > maxDescription {
		d.fail(f["description"].line, "description must hold at most %d characters", maxDescription)
	}
	for _, k := range []struct {
		key  string
		read func(*node, *Manifest)
	}{{"rules", d.manifestRule}, {"detectors", d.manifestDetector}, {"readers", d.manifestReader}, {"sinks", d.manifestSink}, {"panels", d.manifestPanel}, {"links", d.manifestLink}} {
		if p, ok := f[k.key]; ok {
			d.each(p, k.key, func(it *node) { k.read(it, m) })
		}
	}
	if p, ok := f["prices"]; ok {
		m.Prices = d.priceTable(p, "prices")
	}
}

func (d *decoder) each(p pair, ctx string, read func(*node)) {
	items, ok := d.list(p, ctx)
	if !ok {
		return
	}
	if len(items) > maxPerKind {
		d.fail(p.line, "%s holds %d entries, the limit is %d", ctx, len(items), maxPerKind)
		return
	}
	for _, it := range items {
		if it.kind != kindMap {
			d.fail(it.line, "%s must hold entries with settings of their own, got %s", ctx, it.given())
			continue
		}
		read(it)
	}
}

func (d *decoder) optional(f map[string]pair, key, ctx string) string {
	p, ok := f[key]
	if !ok {
		return ""
	}
	v, _ := d.text(p, ctx+" "+key)
	return v
}

func (d *decoder) partName(f map[string]pair, it *node, ctx string, taken func(id string) bool) (string, bool) {
	p, ok := f["id"]
	if !ok {
		d.fail(it.line, "%s needs id", ctx)
		return "", false
	}
	id, ok := d.text(p, ctx+" id")
	switch {
	case !ok:
		return "", false
	case !partID.MatchString(id):
		d.fail(p.line, "%s id %q must be a lower-case letter and then at most 31 letters, digits or dashes", ctx, id)
	case taken(id):
		d.fail(p.line, "%s id %q is used twice", ctx, id)
	default:
		return id, true
	}
	return "", false
}

func (d *decoder) manifestRule(it *node, m *Manifest) {
	spec := d.ruleSpec(it)
	if slices.ContainsFunc(m.Rules, func(r ManifestRule) bool { return r.Spec.ID == spec.ID }) {
		d.fail(it.line, "rule id %q is used twice", spec.ID)
		return
	}
	if _, err := detect.CompileRule(spec); err != nil {
		d.fail(it.line, "rule %s: %v", spec.ID, err)
		return
	}
	m.Rules = append(m.Rules, ManifestRule{Line: it.line, Spec: spec})
}

func (d *decoder) manifestDetector(it *node, m *Manifest) {
	f := d.fields(it, "a detector", "id", "exec", "args")
	id, ok := d.partName(f, it, "a detector", func(id string) bool {
		return slices.ContainsFunc(m.Detectors, func(x ManifestDetector) bool { return x.ID == id })
	})
	exec, args := d.program(f, it, "a detector")
	if ok && exec != "" {
		m.Detectors = append(m.Detectors, ManifestDetector{Line: it.line, ID: id, Exec: exec, Args: args})
	}
}

func (d *decoder) program(f map[string]pair, it *node, ctx string) (path string, args []string) {
	p, ok := f["exec"]
	if !ok {
		d.fail(it.line, "%s needs exec, a program of the extension", ctx)
		return "", nil
	}
	if path, ok = d.text(p, ctx+" exec"); !ok {
		return "", nil
	}
	if ap, ok := f["args"]; ok {
		args = d.texts(ap, ctx+" args")
	}
	return path, args
}

var (
	readerFields = []string{"name", "suite", "file", "project", "duration_s", "duration_ms", "duration_ns", "message"}
	readerWords  = []string{"passed", "failed", "error", "skipped", "flaky"}
)

func (d *decoder) manifestReader(it *node, m *Manifest) {
	f := d.fields(it, "a reader", "id", "files", "artifacts", "format", "tests", "where", "fields", "status", "exec", "args")
	id, ok := d.partName(f, it, "a reader", func(id string) bool {
		return slices.ContainsFunc(m.Readers, func(x ManifestReader) bool { return x.ID == id })
	})
	before := len(d.errs)
	r := ManifestReader{Line: it.line, ID: id, Format: d.optional(f, "format", "a reader"), Tests: d.optional(f, "tests", "a reader")}
	if p, ok := f["files"]; ok {
		r.Files = d.oneOrMore(p, "a reader files")
	}
	if p, ok := f["artifacts"]; ok {
		r.Artifacts = d.oneOrMore(p, "a reader artifacts")
	}
	if len(r.Files) == 0 {
		d.fail(it.line, "a reader needs files, the names of the reports it reads")
	}
	if _, ok := f["exec"]; ok {
		for _, key := range []string{"format", "tests", "where", "fields", "status"} {
			if p, ok := f[key]; ok {
				d.fail(p.line, "a reader with exec does not take %s: the program writes the results", key)
			}
		}
		r.Exec, r.Args = d.program(f, it, "a reader")
	} else {
		d.readerMapping(f, it, &r)
	}
	if ok && len(d.errs) == before {
		m.Readers = append(m.Readers, r)
	}
}

func (d *decoder) readerMapping(f map[string]pair, it *node, r *ManifestReader) {
	if !slices.Contains([]string{"json", "ndjson", "xml"}, r.Format) {
		d.fail(it.line, "a reader needs format json, ndjson or xml, or exec with a program")
	}
	if p, ok := f["where"]; ok {
		r.Where = d.wordLists(p, "where")
	}
	fp, ok := f["fields"]
	if !ok {
		d.fail(it.line, "a reader needs fields, with at least name")
	} else {
		r.Fields = map[string]string{}
		for key, p := range d.fields(fp.val, "fields", readerFields...) {
			if v, ok := d.text(p, "fields."+key); ok {
				r.Fields[key] = v
			}
		}
		if r.Fields["name"] == "" {
			d.fail(fp.line, "fields needs name, where the name of a test is")
		}
	}
	sp, ok := f["status"]
	if !ok {
		d.fail(it.line, "a reader needs status, with the words that mean passed, failed and skipped")
		return
	}
	sf := d.fields(sp.val, "status", append([]string{"from"}, readerWords...)...)
	r.From, r.Words = d.optional(sf, "from", "status"), map[string][]string{}
	for _, key := range readerWords {
		if p, ok := sf[key]; ok {
			r.Words[key] = d.oneOrMore(p, "status."+key)
		}
	}
	if len(r.Words["passed"]) == 0 || len(r.Words["failed"]) == 0 {
		d.fail(sp.line, "status needs passed and failed, each a word or a list of words")
	}
}

func (d *decoder) oneOrMore(p pair, ctx string) []string {
	if p.val.kind == kindSeq {
		return d.texts(p, ctx)
	}
	if v, ok := d.text(p, ctx); ok {
		return []string{v}
	}
	return nil
}

func (d *decoder) wordLists(p pair, ctx string) map[string][]string {
	out := map[string][]string{}
	for key, vp := range d.fields(p.val, ctx, keysOf(p.val)...) {
		out[key] = d.oneOrMore(vp, ctx+"."+key)
	}
	return out
}

func (d *decoder) manifestSink(it *node, m *Manifest) {
	f := d.fields(it, "a sink", "id", "url_env", "url_file", "method", "headers", "body", "body_file", "on", "repos")
	id, ok := d.partName(f, it, "a sink", func(id string) bool {
		return slices.ContainsFunc(m.Sinks, func(x ManifestSink) bool { return x.ID == id })
	})
	before := len(d.errs)
	s := ManifestSink{Line: it.line, ID: id, BodyLine: it.line}
	for key, dst := range map[string]*string{"url_env": &s.URLEnv, "url_file": &s.URLFile, "method": &s.Method, "body": &s.Body, "body_file": &s.BodyFile} {
		*dst = d.optional(f, key, "a sink")
	}
	if p, ok := f["body"]; ok {
		s.BodyLine = p.line
	}
	if s.Body != "" && s.BodyFile != "" {
		d.fail(s.BodyLine, "a sink takes body or body_file, not both")
	}
	if p, ok := f["headers"]; ok {
		s.Headers = d.headers(p)
	}
	if p, ok := f["on"]; ok {
		s.On = d.oneOrMore(p, "a sink on")
	}
	if p, ok := f["repos"]; ok {
		if s.Repos = d.oneOrMore(p, "a sink repos"); len(s.Repos) == 0 {
			d.fail(p.line, "a sink: repos must list at least one owner/name or owner/*")
		}
	}
	if ok && len(d.errs) == before {
		m.Sinks = append(m.Sinks, s)
	}
}

func (d *decoder) headers(p pair) []notify.Header {
	var out []notify.Header
	if p.val.kind != kindMap {
		d.fail(p.line, "headers must hold one line for each header, got %s", p.val.given())
		return nil
	}
	for _, hp := range p.val.pairs {
		h := notify.Header{Name: hp.key}
		if hp.val.kind == kindScalar {
			h.Value, _ = d.text(hp, "header "+hp.key)
		} else {
			hf := d.fields(hp.val, "header "+hp.key, "prefix", "value", "env", "file")
			for key, dst := range map[string]*string{"prefix": &h.Prefix, "value": &h.Value, "env": &h.Env, "file": &h.File} {
				*dst = d.optional(hf, key, "header "+hp.key)
			}
		}
		out = append(out, h)
	}
	return out
}

func (d *decoder) manifestPanel(it *node, m *Manifest) {
	f := d.fields(it, "a panel", "id", "title", "on", "query", "chart")
	id, ok := d.partName(f, it, "a panel", func(id string) bool {
		return slices.ContainsFunc(m.Panels, func(x ManifestPanel) bool { return x.ID == id })
	})
	before := len(d.errs)
	p := ManifestPanel{Line: it.line, ID: id, Title: d.needed(f, it, "title", "a panel"), Chart: d.needed(f, it, "chart", "a panel")}
	if op, ok := f["on"]; ok {
		p.On = d.oneOrMore(op, "a panel on")
	}
	if qp, ok := f["query"]; !ok {
		d.fail(it.line, "a panel needs query, what it asks of the runs")
	} else {
		d.panelQuery(qp, &p)
	}
	if ok && len(d.errs) == before {
		m.Panels = append(m.Panels, p)
	}
}

func (d *decoder) needed(f map[string]pair, it *node, key, ctx string) string {
	if _, ok := f[key]; !ok {
		d.fail(it.line, "%s needs %s", ctx, key)
	}
	return d.optional(f, key, ctx)
}

func (d *decoder) panelQuery(qp pair, p *ManifestPanel) {
	f := d.fields(qp.val, "query", "from", "measure", "by", "where", "since", "limit")
	p.From, p.Measure = d.optional(f, "from", "query"), d.optional(f, "measure", "query")
	if bp, ok := f["by"]; ok {
		p.By = d.oneOrMore(bp, "query.by")
	}
	if wp, ok := f["where"]; ok {
		p.Where = d.wordLists(wp, "query.where")
	}
	if sp, ok := f["since"]; ok {
		if v, ok := d.text(sp, "query.since"); ok {
			parts := sinceValue.FindStringSubmatch(v)
			if parts == nil {
				d.mustBe(sp, "query.since", "a number of hours or days, such as 24h or 7d")
			} else {
				n, _ := parseNumber(parts[1])
				p.Since = time.Duration(n) * time.Hour
				if parts[2] == "d" {
					p.Since *= 24
				}
			}
		}
	}
	if lp, ok := f["limit"]; ok {
		p.Limit, _ = d.integer(lp, "query.limit")
	}
}

func (d *decoder) manifestLink(it *node, m *Manifest) {
	f := d.fields(it, "a link", "id", "title", "on", "url")
	id, ok := d.partName(f, it, "a link", func(id string) bool {
		return slices.ContainsFunc(m.Links, func(x ManifestLink) bool { return x.ID == id })
	})
	before := len(d.errs)
	l := ManifestLink{Line: it.line, ID: id, Title: d.needed(f, it, "title", "a link"), URL: d.needed(f, it, "url", "a link")}
	if op, ok := f["on"]; ok {
		l.On = d.oneOrMore(op, "a link on")
	}
	if len(l.On) == 0 {
		d.fail(it.line, "a link needs on, the things it is shown at")
	}
	if ok && len(d.errs) == before {
		m.Links = append(m.Links, l)
	}
}
