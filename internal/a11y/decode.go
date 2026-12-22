// Package a11y reads the results of accessibility tools from the artifacts of a run, joins them and compares them with those of another run.
package a11y

import (
	"cmp"
	"errors"
	"io"
	"net/url"
	"regexp"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/bounded"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	maxNodes   = 5000
	maxRules   = 1000
	maxChecks  = 5000
	maxTags    = 40
	maxFrames  = 8
	maxHTML    = 2 << 10
	maxAddress = 4 << 10
	maxText    = 512
	helpHost   = "dequeuniversity.com"
	axe        = "axe"
	pa11y      = "pa11y"
)

// ErrNotAResult reports a JSON document that no accessibility tool wrote.
var ErrNotAResult = errors.New("a11y: not an accessibility result")

// Check is what one tool said about one page. URL is the address as the tool wrote it, never kept; Broken says that the page could not be checked.
type Check struct {
	Tool    string    `json:"tool"`
	Version string    `json:"version,omitempty"`
	URL     string    `json:"-"`
	Host    string    `json:"host,omitempty"`
	View    string    `json:"view"`
	Broken  bool      `json:"broken,omitempty"`
	Found   []Finding `json:"found,omitempty"`

	Test *model.UITest `json:"test,omitempty"`
}

// Finding is one rule that a page breaks; Review says that the tool could not decide by itself.
type Finding struct {
	Rule     string   `json:"rule"`
	Title    string   `json:"title,omitempty"`
	Severity string   `json:"severity,omitempty"`
	WCAG     []string `json:"wcag,omitempty"`
	HelpURL  string   `json:"help_url,omitempty"`
	Review   bool     `json:"review,omitempty"`
	Nodes    []Node   `json:"nodes"`
}

// Node is one element that breaks a rule, by its selector and, for a control, its role and name.
type Node struct {
	Selector string `json:"selector,omitempty"`
	Role     string `json:"role,omitempty"`
	Name     string `json:"name,omitempty"`
	Message  string `json:"message,omitempty"`
}

type decoder struct {
	*bounded.JSON
	left int
	cut  bool
}

type document struct {
	Check
	id, impact, help, helpURL, kind, runner string
	tags                                    []string
	nodes                                   []Node

	axe, engine, issue, listed bool
	pages                      []Check
}

var (
	likeResult = regexp.MustCompile(`"(?:testEngine|violations|helpUrl|typeCode|runnerExtras)"\s*:`)
	likePa11y  = regexp.MustCompile(`^\s*\{\s*"total"\s*:\s*\d+\s*,\s*"passes"\s*:`)
)

// Sniff reports whether a JSON document with this beginning may be a result that Decode reads.
func Sniff(head []byte) bool { return likeResult.Match(head) || likePa11y.Match(head) }

// Decode reads one JSON document of axe or pa11y: a result of axe, a list of them, the violations alone or with the address of the page, the
// report of pa11y-ci, or the issues of pa11y. Cut says that it had more than is kept. Anything else is ErrNotAResult.
func Decode(r io.Reader, values *int64) (checks []Check, cut bool, err error) {
	d := decoder{JSON: bounded.NewJSON(r, false, values), left: maxNodes}
	switch {
	case d.IsObject():
		doc := d.document()
		checks = doc.checks()
	case d.IsList():
		var bare Check
		d.List(func() {
			if !d.IsObject() || len(checks) >= maxChecks {
				d.cut = d.cut || len(checks) >= maxChecks
				return
			}
			doc := d.document()
			switch {
			case doc.id != "" && (doc.impact != "" || doc.helpURL != "" || len(doc.nodes) > 0):
				bare.Tool = axe
				bare.Found = append(bare.Found, doc.finding(false))
			case doc.issue:
				bare.Tool = pa11y
				bare.Found = addIssue(bare.Found, doc)
			default:
				checks = append(checks, doc.checks()...)
			}
		})
		if bare.Tool != "" {
			checks = append(checks, bare)
		}
	}
	if d.Err != nil {
		return nil, false, d.Err
	}
	if len(checks) == 0 {
		return nil, false, ErrNotAResult
	}
	return checks, d.cut, nil
}

func (doc *document) checks() []Check {
	if doc.listed {
		return doc.pages
	}
	if !doc.axe || (!doc.engine && doc.URL == "") {
		return nil
	}
	doc.Tool = cmp.Or(doc.Tool, axe)
	return []Check{doc.Check}
}

func (d *decoder) document() document {
	var doc document
	d.Object(func(name []byte) {
		switch string(name) {
		case "testEngine":
			doc.engine = true
			d.Object(func(name []byte) {
				switch string(name) {
				case "name":
					doc.Tool = toolName(d.Text(maxText))
				case "version":
					doc.Version = text(d.Text(maxText), 40)
				}
			})
		case "url", "pageUrl":
			doc.URL = d.Text(maxAddress)
		case "violations":
			doc.axe = !d.Null()
			doc.Found = append(doc.Found, d.findings(false)...)
		case "incomplete":
			doc.Found = append(doc.Found, d.findings(true)...)
		case "issues":
			doc.listed = true
			page := Check{Tool: pa11y}
			d.List(func() { page.Found = addIssue(page.Found, d.document()) })
			doc.pages = []Check{page}
		case "results":
			d.pages(&doc)
		case "id":
			doc.id = d.Text(maxText)
		case "impact":
			doc.impact = severity(d.Text(maxText))
		case "help", "message":
			doc.help = d.Text(maxText)
		case "helpUrl":
			doc.helpURL = helpAddress(d.Text(maxAddress))
		case "tags":
			d.List(func() {
				if len(doc.tags) < maxTags {
					doc.tags = append(doc.tags, d.Text(maxText))
				}
			})
		case "nodes":
			doc.nodes = d.nodes()
		case "code":
			doc.id, doc.issue = d.Text(maxText), true
		case "type":
			doc.kind = severity(d.Text(maxText))
		case "runner":
			doc.runner = d.Text(maxText)
		case "context":
			doc.nodes = append(doc.nodes, nodeOf(d.Text(maxHTML)))
		case "selector":
			doc.nodes = append(doc.nodes, Node{Selector: d.Text(maxHTML)})
		case "runnerExtras":
			extra := d.document()
			doc.impact, doc.helpURL = extra.impact, extra.helpURL
		}
	})
	if doc.listed && len(doc.pages) == 1 && doc.pages[0].URL == "" {
		doc.pages[0].URL = doc.URL
	}
	return doc
}

func (d *decoder) pages(doc *document) {
	d.Object(func(name []byte) {
		doc.listed = true
		if len(doc.pages) >= maxChecks {
			d.cut = true
			return
		}
		page := Check{Tool: pa11y, URL: strings.Clone(string(name[:min(len(name), maxAddress)]))}
		d.List(func() {
			issue := d.document()
			if !issue.issue {
				page.Broken = true
				return
			}
			page.Found = addIssue(page.Found, issue)
		})
		doc.pages = append(doc.pages, page)
	})
}

func (d *decoder) findings(review bool) (out []Finding) {
	d.List(func() {
		if len(out) >= maxRules {
			d.cut = true
			return
		}
		if doc := d.document(); doc.id != "" {
			out = append(out, doc.finding(review))
		}
	})
	return out
}

func (doc *document) finding(review bool) Finding {
	return Finding{
		Rule: text(doc.id, 120), Title: text(doc.help, 200), Severity: doc.impact, WCAG: criteriaOf(doc.tags), HelpURL: doc.helpURL, Review: review, Nodes: doc.nodes,
	}
}

func (d *decoder) nodes() (out []Node) {
	d.List(func() {
		if d.left--; d.left < 0 {
			d.cut = true
			return
		}
		var n Node
		d.Object(func(name []byte) {
			switch string(name) {
			case "html":
				at := nodeOf(d.Text(maxHTML))
				n.Role, n.Name = at.Role, at.Name
			case "target":
				n.Selector = selector(d.target())
			case "failureSummary":
				n.Message = summary(d.Text(4 * maxText))
			}
		})
		out = append(out, n)
	})
	return out
}

func (d *decoder) target() []string {
	var parts []string
	add := func() {
		if len(parts) < maxFrames {
			parts = append(parts, d.Text(maxHTML))
		}
	}
	d.List(func() {
		if d.IsList() {
			d.List(add)
			return
		}
		add()
	})
	return parts
}

func addIssue(list []Finding, doc document) []Finding {
	if !doc.issue || doc.id == "" {
		return list
	}
	f := Finding{Rule: text(doc.id, 120), Severity: cmp.Or(doc.impact, doc.kind), HelpURL: doc.helpURL, Title: text(doc.help, 200)}
	n := Node{Message: text(doc.help, maxText)}
	for _, part := range doc.nodes {
		n.Role, n.Name, n.Selector = cmp.Or(n.Role, part.Role), cmp.Or(n.Name, part.Name), cmp.Or(n.Selector, part.Selector)
	}
	n.Selector = selector([]string{n.Selector})
	if number, technique := criterionOf(doc.id); number != "" {
		f.WCAG = []string{number}
		f.Title = strings.TrimSuffix(cmp.Or(criteria[number].name, "Success criterion "+number)+", technique "+technique, ", technique ")
	}
	for i := range list {
		if list[i].Rule == f.Rule && list[i].Severity == f.Severity {
			list[i].Nodes = append(list[i].Nodes, n)
			return list
		}
	}
	f.Nodes = []Node{n}
	return append(list, f)
}

func severity(s string) string {
	switch s = strings.ToLower(s); s {
	case model.A11yCritical, model.A11ySerious, model.A11yModerate, model.A11yMinor, model.A11yError, model.A11yWarning, model.A11yNotice:
		return s
	}
	return ""
}

func toolName(s string) string {
	if strings.HasPrefix(s, "axe") {
		return axe
	}
	return text(s, 40)
}

func helpAddress(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host != helpHost || u.User != nil || !strings.HasPrefix(u.Path, "/rules/") || strings.Contains(u.Path, "..") {
		return ""
	}
	return "https://" + helpHost + text(u.EscapedPath(), 200)
}
